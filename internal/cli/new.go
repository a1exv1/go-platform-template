package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

func (a *app) cmdNew(ctx context.Context, args []string) error {
	var module, name, ci string
	var with listFlag
	var offline, noGit bool
	pos, err := a.flags("new", args, func(f *flag.FlagSet) {
		f.StringVar(&module, "module", "", "")
		f.StringVar(&name, "name", "", "")
		f.Var(&with, "with", "")
		f.StringVar(&ci, "ci", "github", "")
		f.BoolVar(&offline, "offline", false, "")
		f.BoolVar(&noGit, "no-git", false, "")
	})
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("нужен один аргумент — каталог нового сервиса")
	}
	if module == "" {
		return usagef("нужен флаг --module, например --module github.com/org/orders")
	}
	if name == "" {
		name = defaultName(module)
	}
	spec := render.Spec{Module: module, Name: name, CI: ci, Features: with}
	res, err := render.Render(a.fsys, a.version, spec)
	if err != nil {
		var miss *feature.MissingError
		if errors.As(err, &miss) {
			return fmt.Errorf("%w; добавьте их в --with", err)
		}
		return err
	}

	dir := pos[0]
	if err := writeNewDir(dir, res); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "Создан сервис %s в %s: шаблон %s, возможности: %s.\n", name, dir, a.version, featureList(res.Stamp))
	if !noGit {
		if err := a.gitInit(ctx, dir); err != nil {
			return err
		}
	}
	if err := a.postSteps(ctx, dir, offline); err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, "Дальше:")
	for _, step := range []string{
		"cd " + dir,
		"задайте переменные окружения из .env.example (direnv: .envrc; файл не коммитится)",
		"git add -A && git commit -m \"chore: create service from go-platform template\"",
		"task --trusted-hosts github.com lint test",
		fmt.Sprintf("SERVICE_NAME=%s go run ./cmd/%s", name, name),
		"новая возможность: task add -- <имя>; список — task features; новая версия шаблона — task upgrade",
	} {
		fmt.Fprintf(a.stdout, "  %s\n", step)
	}
	a.printNotes(res.Features)
	return nil
}

// listFlag — флаг-список: значения через запятую, флаг можно повторять.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(s string) error {
	*l = append(*l, splitList(s)...)
	return nil
}

// gitInit создаёт репозиторий сервиса (ветка main, без коммита), если каталог
// ещё не внутри репозитория: add и upgrade работают только под git.
func (a *app) gitInit(ctx context.Context, dir string) error {
	if a.insideGit(ctx, dir) {
		return nil
	}
	if out, err := a.run.Run(ctx, dir, nil, "git", "init", "-q", "-b", "main"); err != nil {
		return fmt.Errorf("git init: %w: %s; создайте репозиторий сами или повторите с флагом --no-git", err, strings.TrimSpace(string(out)))
	}
	fmt.Fprintln(a.stdout, "Создан репозиторий git (ветка main), коммита нет.")
	return nil
}

// printNotes печатает подсказки возможностей: что дописать автору.
func (a *app) printNotes(feats []*feature.Feature) {
	for _, f := range feats {
		for _, n := range f.Notes {
			fmt.Fprintf(a.stdout, "  %s: %s\n", f.Name, n)
		}
	}
}

func featureList(s *stamp.Stamp) string {
	if len(s.Features) == 0 {
		return "только база"
	}
	return strings.Join(s.Names(), ", ")
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// writeNewDir записывает дерево в каталог, которого нет или который пуст.
// Дерево собирается рядом и переносится переименованием: при ошибке записи
// на месте сервиса ничего не остаётся.
func writeNewDir(dir string, res *render.Result) error {
	// Абсолютный путь: «.» и «..» не имеют родителя, рядом с которым можно собирать.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("каталог %s: %w", dir, err)
	}
	exists, err := requireEmpty(dir)
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, tree.DirMode); err != nil { //nolint:gosec // права исходного кода сервиса: tree.FileMode, tree.DirMode
		return fmt.Errorf("создать каталог %s: %w", parent, err)
	}
	tmp, err := os.MkdirTemp(parent, ".go-platform-new-*")
	if err != nil {
		return fmt.Errorf("временный каталог: %w", err)
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // после переноса каталога уже нет
	if err := res.Tree.WriteTo(tmp); err != nil {
		return err
	}
	// MkdirTemp создаёт каталог с правами 0700; сервису нужны обычные.
	if err := os.Chmod(tmp, tree.DirMode); err != nil { //nolint:gosec // права исходного кода сервиса: tree.FileMode, tree.DirMode
		return fmt.Errorf("права каталога: %w", err)
	}
	if !exists {
		if err := os.Rename(tmp, dir); err != nil {
			return fmt.Errorf("перенести сервис в %s: %w", dir, err)
		}
		return nil
	}
	// Пустой каталог остаётся на месте (он может быть текущим каталогом
	// оболочки): в него переносится содержимое.
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return fmt.Errorf("временный каталог: %w", err)
	}
	for i, e := range entries {
		if err := os.Rename(filepath.Join(tmp, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			for _, moved := range entries[:i] {
				_ = os.RemoveAll(filepath.Join(dir, moved.Name())) // каталог был пуст: возвращаем как было
			}
			return fmt.Errorf("перенести сервис в %s: %w", dir, err)
		}
	}
	return nil
}

// requireEmpty проверяет, что каталога нет или он пуст, и сообщает, есть ли он.
func requireEmpty(dir string) (exists bool, err error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("каталог %s: %w", dir, err)
	case len(entries) > 0:
		return false, fmt.Errorf("каталог %s не пуст; укажите новый или пустой каталог", dir)
	}
	return true, nil
}

// postSteps выполняет шаги, которым нужна сеть: загрузку модулей, генерацию
// кода и go mod tidy. Порядок важен: tidy до генерации не находит пакеты,
// которые генерация создаёт.
func (a *app) postSteps(ctx context.Context, dir string, offline bool) error {
	steps := []struct {
		env  []string
		name string
		args []string
	}{
		{nil, "go", []string{"mod", "download"}},
		// -mod=mod: до go mod tidy в go.sum нет записей для инструментов генерации.
		{[]string{"GOFLAGS=" + joinFlags(os.Getenv("GOFLAGS"), "-mod=mod")}, "task", []string{"--trusted-hosts", "github.com", "generate"}},
		{nil, "go", []string{"mod", "tidy"}},
	}
	remaining := func(from int) {
		fmt.Fprintf(a.stdout, "Осталось выполнить в %s:\n", dir)
		for _, s := range steps[from:] {
			fmt.Fprintf(a.stdout, "  %s\n", commandLine(s.name, s.args))
		}
	}
	if offline {
		remaining(0)
		return nil
	}
	for i, s := range steps {
		if out, err := a.run.Run(ctx, dir, s.env, s.name, s.args...); err != nil {
			fmt.Fprintf(a.stderr, "%s\nШаг не выполнен: %v\n", strings.TrimRight(string(out), "\n"), err)
			remaining(i)
			return errReported
		}
	}
	return nil
}

func joinFlags(existing, add string) string {
	if existing == "" {
		return add
	}
	return existing + " " + add
}

var majorSuffix = regexp.MustCompile(`^v[0-9]+$`)

// defaultName — имя сервиса по пути модуля: последний элемент, а у модуля с
// суффиксом версии (…/orders/v2) — предпоследний.
func defaultName(module string) string {
	name := path.Base(module)
	if majorSuffix.MatchString(name) && path.Dir(module) != "." {
		name = path.Base(path.Dir(module))
	}
	return name
}
