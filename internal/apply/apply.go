// Package apply записывает подготовленные изменения в рабочую копию сервиса.
// Все проверки сделаны до него; если запись всё же сорвалась посередине,
// уже записанное возвращается к исходному.
package apply

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/a1exv1/go-platform-template/internal/tree"
)

// Plan — изменения рабочей копии: пути относительные, через «/».
type Plan struct {
	Writes  map[string][]byte
	Deletes []string
}

type backup struct {
	path    string
	data    []byte
	existed bool
}

// Apply выполняет план в каталоге dir. При ошибке возвращает файлы к
// состоянию до вызова и сообщает об ошибке.
func Apply(dir string, p Plan) (err error) {
	var done []backup
	var madeDirs []string
	defer func() {
		if err == nil {
			return
		}
		if rerr := rollback(done, madeDirs); rerr != nil {
			err = fmt.Errorf("%w; откат не удался, проверьте рабочую копию (git status): %w", err, rerr)
			return
		}
		err = fmt.Errorf("%w; изменения отменены, рабочая копия как была", err)
	}()

	paths := make([]string, 0, len(p.Writes))
	for path := range p.Writes {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	// Все пути проверяются до первой записи.
	for _, rel := range slices.Concat(paths, p.Deletes) {
		if err := tree.CheckPath(rel); err != nil {
			return err //nolint:wrapcheck // ошибка называет путь
		}
		if err := noSymlinks(dir, rel); err != nil {
			return err
		}
	}
	for _, rel := range paths {
		if err := tree.CheckPath(rel); err != nil {
			return err //nolint:wrapcheck // ошибка называет путь
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		b, err := save(dst)
		if err != nil {
			return err
		}
		made, err := mkdirAll(filepath.Dir(dst))
		madeDirs = append(madeDirs, made...)
		if err != nil {
			return fmt.Errorf("создать каталог для %s: %w", rel, err)
		}
		// Запись идёт во временный файл рядом и переименованием: читатель
		// не увидит половину файла.
		tmp, err := os.CreateTemp(filepath.Dir(dst), ".go-platform-*")
		if err != nil {
			return fmt.Errorf("записать %s: %w", rel, err)
		}
		_, werr := tmp.Write(p.Writes[rel])
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), mode(dst))); err != nil { //nolint:gosec // права исходного кода сервиса
			_ = os.Remove(tmp.Name())
			return fmt.Errorf("записать %s: %w", rel, err)
		}
		if err := os.Rename(tmp.Name(), dst); err != nil {
			_ = os.Remove(tmp.Name())
			return fmt.Errorf("записать %s: %w", rel, err)
		}
		done = append(done, b)
	}
	for _, rel := range p.Deletes {
		if err := tree.CheckPath(rel); err != nil {
			return err //nolint:wrapcheck // ошибка называет путь
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		b, err := save(dst)
		if err != nil {
			return err
		}
		if !b.existed {
			continue
		}
		if err := os.Remove(dst); err != nil {
			return fmt.Errorf("удалить %s: %w", rel, err)
		}
		done = append(done, b)
	}
	// Каталоги, опустевшие после удаления, убираются; откату они не нужны.
	for _, rel := range p.Deletes {
		for d := filepath.Dir(filepath.FromSlash(rel)); d != "."; d = filepath.Dir(d) {
			if os.Remove(filepath.Join(dir, d)) != nil {
				break // каталог не пуст
			}
		}
	}
	return nil
}

// noSymlinks отказывает, если каталог на пути к файлу rel или сам файл —
// символическая ссылка: запись ушла бы за пределы каталога сервиса.
func noSymlinks(dir, rel string) error {
	cur := dir
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("проверить %s: %w", rel, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: на пути символическая ссылка %s; генератор пишет только внутри каталога сервиса — замените ссылку обычным файлом или каталогом", rel, cur)
		}
	}
	return nil
}

// mode — права файла: существующего — как были, нового — обычные для исходного кода.
func mode(path string) fs.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return tree.FileMode
}

func save(path string) (backup, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: путь внутри каталога сервиса
	switch {
	case err == nil:
		return backup{path: path, data: data, existed: true}, nil
	case errors.Is(err, fs.ErrNotExist):
		return backup{path: path}, nil
	}
	return backup{}, fmt.Errorf("прочитать %s: %w", path, err)
}

// mkdirAll создаёт каталог и возвращает созданные каталоги, от внешнего к внутреннему.
func mkdirAll(dir string) ([]string, error) {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err //nolint:wrapcheck // вызывающий добавляет путь файла
		}
		missing = append(missing, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	slices.Reverse(missing)
	var made []string
	for _, d := range missing {
		if err := os.Mkdir(d, tree.DirMode); err != nil { //nolint:gosec // права исходного кода сервиса
			return made, err //nolint:wrapcheck // вызывающий добавляет путь файла
		}
		made = append(made, d)
	}
	return made, nil
}

func rollback(done []backup, madeDirs []string) error {
	var errs []error
	for i := len(done) - 1; i >= 0; i-- {
		b := done[i]
		if b.existed {
			errs = append(errs, os.WriteFile(b.path, b.data, mode(b.path))) //nolint:gosec // права как были
			continue
		}
		if err := os.Remove(b.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for i := len(madeDirs) - 1; i >= 0; i-- {
		_ = os.Remove(madeDirs[i]) // непустой каталог остаётся: в нём чужие файлы
	}
	return errors.Join(errs...)
}
