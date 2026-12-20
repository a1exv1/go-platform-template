// Package merge считает изменения рабочей копии сервиса между двумя чистыми
// генерациями: «базой» (то, из чего сервис создан) и «новым» (то, чем он
// должен стать). add и upgrade — один и тот же алгоритм с разными входами.
// Пакет ничего не пишет в сервис: результат — план для пакета apply.
package merge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/a1exv1/go-platform-template/internal/apply"
	"github.com/a1exv1/go-platform-template/internal/gomod"
	"github.com/a1exv1/go-platform-template/internal/pins"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

// Input — вход слияния.
type Input struct {
	Dir       string         // рабочая копия сервиса
	Base      *tree.Tree     // чистая генерация, из которой сервис создан
	BaseStamp *stamp.Stamp   // её штамп: по нему известно, какие файлы были файлами платформы
	Next      *render.Result // чистая генерация, которой сервис должен стать
	Pins      *pins.Set
	BaseLabel string // подписи сторон в маркерах конфликта
	NextLabel string
}

// Conflict — файл, который автору нужно разобрать руками.
type Conflict struct {
	Path   string
	Reason string
}

// Plan — результат слияния.
type Plan struct {
	apply.Plan
	Conflicts []Conflict
	Created   []string // новые файлы
	Updated   []string // изменённые файлы
	Removed   []string // удалённые файлы
}

// CurrentLabel — подпись стороны сервиса в маркерах конфликта.
const CurrentLabel = "сервис"

// Merge считает план. Ошибка означает, что менять сервис нельзя (например, у
// автора уже есть файл, который шаблон хочет создать); конфликты слияния —
// не ошибка, а часть плана.
func Merge(ctx context.Context, in Input) (*Plan, error) {
	detached := map[string]bool{}
	for _, d := range in.Next.Stamp.Detached() {
		detached[d] = true
	}
	plan := &Plan{Plan: apply.Plan{Writes: map[string][]byte{}}}
	var blocked []string

	paths := slices.Concat(in.Base.Paths(), in.Next.Tree.Paths())
	slices.Sort(paths)
	paths = slices.Compact(paths)

	for _, p := range paths {
		base, inBase := in.Base.Get(p)
		next, inNext := in.Next.Tree.Get(p)
		cur, inCur, err := readCurrent(in.Dir, p)
		if err != nil {
			return nil, err
		}
		// Файлы отсоединённой возможности заморожены.
		if (inNext && detached[next.Feature]) || (!inNext && detached[base.Feature]) {
			continue
		}

		switch {
		case p == stamp.File:
			plan.put(p, next.Data, cur, inCur)

		case p == render.GoMod:
			data, err := mergeGoMod(ctx, in, base, inBase, cur, inCur, detached)
			if err != nil {
				return nil, err
			}
			plan.put(p, data, cur, inCur)

		case !inNext:
			// Файл удалён в новой версии шаблона.
			switch {
			case !inCur:
			case bytes.Equal(cur, base.Data):
				plan.Deletes = append(plan.Deletes, p)
				plan.Removed = append(plan.Removed, p)
			default:
				plan.Conflicts = append(plan.Conflicts, Conflict{p, "в шаблоне файла больше нет, а в сервисе он изменён: файл оставлен"})
			}

		case !inBase && inCur && !bytes.Equal(cur, next.Data):
			// Новый файл шаблона любого класса на месте файла автора.
			blocked = append(blocked, p)

		case next.Class == tree.Platform:
			_, wasPlatform := in.BaseStamp.PlatformFiles[p]
			if inBase && !wasPlatform && inCur && !bytes.Equal(cur, base.Data) && !bytes.Equal(cur, next.Data) {
				plan.Conflicts = append(plan.Conflicts, Conflict{p, "файл стал файлом платформы и перезаписан: перенесите свои правки из git в файлы сервиса"})
			}
			plan.put(p, next.Data, cur, inCur)

		case !inBase:
			// Новый файл шаблона: у автора на этом месте пусто или тот же текст.
			plan.put(p, next.Data, cur, inCur)

		case next.Class == tree.Service:
			// Файл автора: создан однажды, больше не трогается.

		default: // tree.Merge
			if !inCur {
				continue // автор удалил файл — он не возвращается
			}
			data, conflict, err := mergeFile(ctx, in, p, base.Data, next.Data, cur)
			if err != nil {
				return nil, err
			}
			if conflict {
				plan.Conflicts = append(plan.Conflicts, Conflict{p, "конфликт слияния: в файле маркеры <<<<<<< и >>>>>>>"})
			}
			plan.put(p, data, cur, inCur)
		}
	}
	if len(blocked) > 0 {
		return nil, fmt.Errorf("шаблон создаёт файлы, которые в сервисе уже есть: %s; переименуйте или удалите их и повторите", strings.Join(blocked, ", "))
	}
	return plan, nil
}

// put добавляет запись в план, если содержимое отличается от текущего.
func (p *Plan) put(path string, data, cur []byte, inCur bool) {
	switch {
	case !inCur:
		p.Created = append(p.Created, path)
	case bytes.Equal(data, cur):
		return
	default:
		p.Updated = append(p.Updated, path)
	}
	p.Writes[path] = data
}

func readCurrent(dir, p string) ([]byte, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))) //nolint:gosec // G304: путь из дерева шаблона внутри каталога сервиса
	switch {
	case err == nil:
		return data, true, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	}
	// Каталог на месте файла и подобное: такой путь для шаблона занят.
	if info, serr := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); serr == nil && info.IsDir() {
		return nil, false, fmt.Errorf("на месте файла %s в сервисе каталог", p)
	}
	return nil, false, fmt.Errorf("прочитать %s: %w", p, err)
}

// mergeGoMod: версии модулей — нижние границы, как текст не сливаются.
func mergeGoMod(ctx context.Context, in Input, base tree.File, inBase bool, cur []byte, inCur bool, detached map[string]bool) ([]byte, error) {
	next, _ := in.Next.Tree.Get(render.GoMod)
	// go.mod, который автор не трогал (сервис создан без сети), заменяется
	// целиком: результат add побайтно равен результату new.
	if !inCur || (inBase && bytes.Equal(cur, base.Data)) {
		return next.Data, nil
	}
	mods, tools, err := render.Bounds(in.Next.Features, detached)
	if err != nil {
		return nil, err //nolint:wrapcheck // ошибка называет версию
	}
	data, err := gomod.Raise(ctx, cur, gomod.GoVersion(next.Data), mods, tools)
	if err != nil {
		return nil, err //nolint:wrapcheck // ошибка называет команду
	}
	return data, nil
}

// mergeFile — трёхстороннее слияние одного файла через git merge-file.
func mergeFile(ctx context.Context, in Input, p string, base, next, cur []byte) (data []byte, conflict bool, err error) {
	if in.Pins != nil {
		if base, next, err = in.Pins.Align(base, next, cur); err != nil {
			return nil, false, fmt.Errorf("%s: %w", p, err)
		}
	}
	switch {
	case bytes.Equal(base, next), bytes.Equal(cur, next):
		return cur, false, nil // шаблон файл не менял, или автор уже внёс то же
	case bytes.Equal(cur, base):
		return next, false, nil // автор файл не менял
	}
	// Файл автора с окончаниями строк CRLF: стороны шаблона приводятся к ним,
	// иначе каждая строка выглядела бы изменённой.
	if crlf(cur) {
		base, next = toCRLF(base), toCRLF(next)
	}
	dir, err := os.MkdirTemp("", "go-platform-merge-*")
	if err != nil {
		return nil, false, fmt.Errorf("временный каталог: %w", err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // временный каталог
	names := [3]string{"current", "base", "next"}
	for i, content := range [3][]byte{cur, base, next} {
		if err := os.WriteFile(filepath.Join(dir, names[i]), content, 0o600); err != nil {
			return nil, false, fmt.Errorf("временный файл: %w", err)
		}
	}
	cmd := exec.CommandContext(ctx, "git", "merge-file", "-p", //nolint:gosec // G204: аргументы собирает сам генератор
		"-L", CurrentLabel, "-L", in.BaseLabel, "-L", in.NextLabel,
		names[0], names[1], names[2])
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out, false, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128:
		return out, true, nil // код выхода — число конфликтов
	case errors.Is(err, exec.ErrNotFound):
		return nil, false, errors.New("для слияния нужен git: программа git не найдена в PATH")
	}
	return nil, false, fmt.Errorf("git merge-file %s: %w: %s", p, err, bytes.TrimSpace(stderr.Bytes()))
}

// crlf сообщает, что все строки файла заканчиваются на CRLF.
func crlf(data []byte) bool {
	n := bytes.Count(data, []byte("\n"))
	return n > 0 && n == bytes.Count(data, []byte("\r\n"))
}

func toCRLF(data []byte) []byte {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
}
