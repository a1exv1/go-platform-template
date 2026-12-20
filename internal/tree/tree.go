// Package tree — дерево файлов сервиса в памяти: путь, содержимое, класс.
package tree

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Class — класс файла: кто им владеет после создания сервиса.
type Class string

const (
	// Platform — файл платформы: перезаписывается при обновлении.
	Platform Class = "platform"
	// Service — файл автора: создаётся один раз.
	Service Class = "service"
	// Merge — трёхстороннее слияние при обновлении.
	Merge Class = "merge"
	// Special — go.mod и штамп: у них свои правила обновления.
	Special Class = "special"
)

// Права файлов и каталогов сервиса: исходный код читают все, как после git clone.
const (
	FileMode fs.FileMode = 0o644
	DirMode  fs.FileMode = 0o755
)

// File — один файл дерева. Path — относительный, через «/».
type File struct {
	Path    string
	Data    []byte
	Class   Class
	Feature string // возможность-владелец; пусто у собираемых и сгенерированных файлов
}

// Tree — набор файлов без повторов пути.
type Tree struct {
	files map[string]File
}

// New создаёт пустое дерево.
func New() *Tree { return &Tree{files: map[string]File{}} }

// Add добавляет файл. Повтор пути — ошибка: возможности не пересекаются по файлам.
func (t *Tree) Add(f File) error {
	if err := CheckPath(f.Path); err != nil {
		return err
	}
	if old, ok := t.files[f.Path]; ok {
		return fmt.Errorf("файл %s создают двое: %s и %s", f.Path, owner(old.Feature), owner(f.Feature))
	}
	// Каталог одного файла не может быть файлом другого.
	for dir := path.Dir(f.Path); dir != "."; dir = path.Dir(dir) {
		if old, ok := t.files[dir]; ok {
			return fmt.Errorf("путь %s проходит через файл %s (%s)", f.Path, dir, owner(old.Feature))
		}
	}
	prefix := f.Path + "/"
	for p, old := range t.files {
		if strings.HasPrefix(p, prefix) {
			return fmt.Errorf("файл %s закрывает каталог файла %s (%s)", f.Path, p, owner(old.Feature))
		}
	}
	t.files[f.Path] = f
	return nil
}

func owner(feature string) string {
	if feature == "" {
		return "генератор"
	}
	return "возможность " + feature
}

// CheckPath проверяет, что путь относительный, чистый и не выходит из дерева.
func CheckPath(p string) error {
	if p == "" || path.IsAbs(p) || strings.Contains(p, `\`) || path.Clean(p) != p ||
		p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return fmt.Errorf("недопустимый путь файла %q", p)
	}
	return nil
}

// Get возвращает файл по пути.
func (t *Tree) Get(p string) (File, bool) {
	f, ok := t.files[p]
	return f, ok
}

// Paths возвращает пути по возрастанию.
func (t *Tree) Paths() []string {
	out := make([]string, 0, len(t.files))
	for p := range t.files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// Len возвращает число файлов.
func (t *Tree) Len() int { return len(t.files) }

// Equal сообщает, совпадают ли деревья по путям, содержимому и классам.
func (t *Tree) Equal(o *Tree) bool {
	if len(t.files) != len(o.files) {
		return false
	}
	for p, f := range t.files {
		g, ok := o.files[p]
		if !ok || f.Class != g.Class || !bytes.Equal(f.Data, g.Data) {
			return false
		}
	}
	return true
}

// WriteTo записывает дерево в каталог dir, создавая каталоги.
func (t *Tree) WriteTo(dir string) error {
	for _, p := range t.Paths() {
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), DirMode); err != nil { //nolint:gosec // права исходного кода сервиса: tree.FileMode, tree.DirMode
			return fmt.Errorf("создать каталог для %s: %w", p, err)
		}
		if err := os.WriteFile(dst, t.files[p].Data, FileMode); err != nil { //nolint:gosec // права исходного кода сервиса: tree.FileMode, tree.DirMode
			return fmt.Errorf("записать %s: %w", p, err)
		}
	}
	return nil
}
