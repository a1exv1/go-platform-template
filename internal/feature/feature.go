// Package feature читает описания возможностей шаблона (feature.yaml),
// проверяет их и выстраивает в порядке сборки. О конкретных технологиях пакет
// не знает: новая возможность — новый каталог в данных шаблона.
package feature

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/a1exv1/go-platform-template/internal/semver"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

const (
	// Root — каталог возможностей в данных шаблона.
	Root = "features"
	// Manifest — имя файла описания.
	Manifest = "feature.yaml"
	// FilesDir — каталог дерева файлов возможности.
	FilesDir = "files"
	// Suffix — суффикс файлов-шаблонов. Без него *.go и служебные файлы
	// шаблона подействовали бы на сам репозиторий генератора.
	Suffix = ".tmpl"
	// NameToken — место имени сервиса в пути файла.
	NameToken = "__name__"
)

// Import — импорт Go: путь и имя пакета.
type Import struct {
	Path string `yaml:"path"`
	Name string `yaml:"name"`
}

// Field — поле общей структуры: зависимость (provides) или конфигурация.
type Field struct {
	Name      string `yaml:"name"`
	Type      string `yaml:"type"`
	Import    Import `yaml:"import"`
	EnvPrefix string `yaml:"envPrefix"`
}

// File — файл возможности.
type File struct {
	Path  string     `yaml:"path"`  // путь в сервисе; может содержать NameToken
	Owner tree.Class `yaml:"owner"` // platform, service или merge
	CI    string     `yaml:"ci"`    // github или gitlab: файл только для этого хостинга
}

// Source возвращает путь шаблона файла в данных шаблона.
func (f File) Source(featureDir string) string {
	return path.Join(featureDir, FilesDir, f.Path+Suffix)
}

// Module — модуль Go и его нижняя граница версии.
type Module struct {
	Path, Version string
}

// Feature — описание возможности.
type Feature struct {
	Name      string            `yaml:"name"`
	Summary   string            `yaml:"summary"`
	Requires  []string          `yaml:"requires"`
	After     []string          `yaml:"after"`
	Conflicts []string          `yaml:"conflicts"`
	RawMods   []string          `yaml:"modules"`
	Tools     []string          `yaml:"tools"`
	Add       string            `yaml:"add"`
	Serve     string            `yaml:"serve"`
	Provides  []Field           `yaml:"provides"`
	Config    []Field           `yaml:"config"`
	Files     []File            `yaml:"files"`
	Parts     map[string]string `yaml:"parts"`
	Notes     []string          `yaml:"notes"` // что дописать автору после добавления; печатают new и add

	Modules []Module `yaml:"-"`
	Dir     string   `yaml:"-"` // каталог возможности в данных шаблона
}

// Set — все возможности шаблона.
type Set struct {
	byName map[string]*Feature
}

var (
	nameRe  = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// Load читает и проверяет возможности из fsys (корень данных шаблона).
func Load(fsys fs.FS) (*Set, error) {
	entries, err := fs.ReadDir(fsys, Root)
	if err != nil {
		return nil, fmt.Errorf("каталог возможностей: %w", err)
	}
	s := &Set{byName: map[string]*Feature{}}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		f, err := loadOne(fsys, path.Join(Root, e.Name()))
		if err != nil {
			return nil, err
		}
		if f.Name != e.Name() {
			return nil, fmt.Errorf("%s/%s: name: %q не совпадает с именем каталога", f.Dir, Manifest, f.Name)
		}
		s.byName[f.Name] = f
	}
	if _, ok := s.byName[stamp.Base]; !ok {
		return nil, fmt.Errorf("в шаблоне нет возможности %s", stamp.Base)
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return s, nil
}

func loadOne(fsys fs.FS, dir string) (*Feature, error) {
	file := path.Join(dir, Manifest)
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("возможность без описания: %w", err)
	}
	f := &Feature{Dir: dir}
	if err := yaml.Load(data, f, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	fail := func(format string, args ...any) (*Feature, error) {
		return nil, fmt.Errorf("%s: %s", file, fmt.Sprintf(format, args...))
	}
	if !nameRe.MatchString(f.Name) {
		return fail("name: %q; нужны строчные латинские буквы и цифры, первая — буква", f.Name)
	}
	if f.Summary == "" {
		return fail("нет summary")
	}
	if !identRe.MatchString(f.Add) {
		return fail("add: нужно имя функции первого шага сборки")
	}
	if f.Serve != "" && !identRe.MatchString(f.Serve) {
		return fail("serve: %q — не имя функции", f.Serve)
	}
	for _, m := range f.RawMods {
		p, v, ok := strings.Cut(m, " ")
		if !ok || p == "" || !semver.Valid(v) {
			return fail("modules: %q; нужен вид «путь vX.Y.Z»", m)
		}
		f.Modules = append(f.Modules, Module{Path: p, Version: v})
	}
	for _, fields := range [][]Field{f.Provides, f.Config} {
		for _, fd := range fields {
			if !identRe.MatchString(fd.Name) || fd.Type == "" {
				return fail("поле %q: нужны name и type", fd.Name)
			}
			if (fd.Import.Path == "") != (fd.Import.Name == "") {
				return fail("поле %s: у import нужны и path, и name", fd.Name)
			}
		}
	}
	seen := map[string]bool{}
	for _, fl := range f.Files {
		if err := tree.CheckPath(fl.Path); err != nil {
			return fail("files: %v", err)
		}
		if seen[fl.Path] {
			return fail("files: %s указан дважды", fl.Path)
		}
		seen[fl.Path] = true
		switch fl.Owner {
		case tree.Platform, tree.Service, tree.Merge:
		default:
			return fail("files: %s: owner %q; допустимо platform, service или merge", fl.Path, fl.Owner)
		}
		if fl.CI != "" && fl.CI != "github" && fl.CI != "gitlab" {
			return fail("files: %s: ci %q; допустимо github или gitlab", fl.Path, fl.CI)
		}
	}
	if err := checkFiles(fsys, f, seen); err != nil {
		return nil, err
	}
	for out, src := range f.Parts {
		if err := tree.CheckPath(out); err != nil {
			return fail("parts: %v", err)
		}
		if _, err := fs.Stat(fsys, path.Join(dir, src)); err != nil {
			return fail("parts: %s: нет файла части %s", out, src)
		}
	}
	return f, nil
}

// checkFiles сверяет список files с каталогом FilesDir в обе стороны.
func checkFiles(fsys fs.FS, f *Feature, listed map[string]bool) error {
	file := path.Join(f.Dir, Manifest)
	root := path.Join(f.Dir, FilesDir)
	found := map[string]bool{}
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == root {
				return fs.SkipAll
			}
			return fmt.Errorf("%s: %w", p, err)
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, root+"/")
		name, ok := strings.CutSuffix(rel, Suffix)
		if !ok {
			return fmt.Errorf("%s: у файла шаблона нужен суффикс %s", p, Suffix)
		}
		if !listed[name] {
			return fmt.Errorf("%s: файл %s лежит в каталоге %s, но не описан в списке files", file, name, FilesDir)
		}
		found[name] = true
		return nil
	})
	if err != nil {
		return err //nolint:wrapcheck // ошибка уже с путём: её вернула функция обхода выше
	}
	for name := range listed {
		if !found[name] {
			return fmt.Errorf("%s: файл %s описан в списке files, но шаблона %s нет", file, name, path.Join(root, name+Suffix))
		}
	}
	return nil
}

func (s *Set) validate() error {
	fields := map[string]string{}
	configs := map[string]string{}
	prefixes := map[string]string{}
	for _, name := range s.Names() {
		f := s.byName[name]
		for kind, refs := range map[string][]string{"requires": f.Requires, "after": f.After, "conflicts": f.Conflicts} {
			for _, r := range refs {
				if _, ok := s.byName[r]; !ok {
					return fmt.Errorf("%s/%s: %s: нет возможности %s", f.Dir, Manifest, kind, r)
				}
				if r == f.Name {
					return fmt.Errorf("%s/%s: %s: возможность ссылается на себя", f.Dir, Manifest, kind)
				}
			}
		}
		for _, p := range f.Provides {
			if other, ok := fields[p.Name]; ok {
				return fmt.Errorf("поле %s дают две возможности: %s и %s", p.Name, other, f.Name)
			}
			fields[p.Name] = f.Name
		}
		for _, c := range f.Config {
			if other, ok := configs[c.Name]; ok {
				return fmt.Errorf("поле конфигурации %s дают две возможности: %s и %s", c.Name, other, f.Name)
			}
			configs[c.Name] = f.Name
			if c.EnvPrefix == "" {
				continue
			}
			if other, ok := prefixes[c.EnvPrefix]; ok {
				return fmt.Errorf("префикс окружения %s заняли двое: %s и %s", c.EnvPrefix, other, f.Name)
			}
			prefixes[c.EnvPrefix] = f.Name
		}
	}
	// Цикл в requires и after ловится на полном наборе.
	if _, err := s.order(s.Names()); err != nil {
		return err
	}
	return nil
}

// Names возвращает имена всех возможностей по алфавиту, включая base.
func (s *Set) Names() []string {
	out := make([]string, 0, len(s.byName))
	for n := range s.byName {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// Get возвращает возможность по имени.
func (s *Set) Get(name string) (*Feature, bool) {
	f, ok := s.byName[name]
	return f, ok
}

// MissingError — выбранным возможностям не хватает требуемых.
type MissingError struct {
	Missing []string // чего не хватает, по алфавиту
	For     map[string][]string
}

func (e *MissingError) Error() string {
	var parts []string
	for _, m := range e.Missing {
		parts = append(parts, fmt.Sprintf("%s (нужна для %s)", m, strings.Join(e.For[m], ", ")))
	}
	return "не хватает возможностей: " + strings.Join(parts, "; ")
}

// Resolve проверяет набор и возвращает возможности в порядке сборки: base
// первой, дальше по requires и after, при равенстве — по имени. Имя base в
// names допустимо и ничего не меняет.
func (s *Set) Resolve(names []string) ([]*Feature, error) {
	chosen := map[string]bool{stamp.Base: true}
	for _, n := range names {
		if _, ok := s.byName[n]; !ok {
			return nil, fmt.Errorf("нет возможности %q; доступны: %s", n, strings.Join(s.optional(), ", "))
		}
		if chosen[n] && n != stamp.Base {
			return nil, fmt.Errorf("возможность %s указана дважды", n)
		}
		chosen[n] = true
	}
	list := make([]string, 0, len(chosen))
	for n := range chosen {
		list = append(list, n)
	}
	slices.Sort(list)

	missing := &MissingError{For: map[string][]string{}}
	for _, n := range list {
		f := s.byName[n]
		for _, r := range f.Requires {
			if !chosen[r] {
				missing.For[r] = append(missing.For[r], n)
			}
		}
		for _, c := range f.Conflicts {
			if chosen[c] {
				return nil, fmt.Errorf("возможности %s и %s несовместимы", n, c)
			}
		}
	}
	if len(missing.For) > 0 {
		for m := range missing.For {
			missing.Missing = append(missing.Missing, m)
		}
		slices.Sort(missing.Missing)
		return nil, missing
	}
	order, err := s.order(list)
	if err != nil {
		return nil, err
	}
	out := make([]*Feature, 0, len(order))
	for _, n := range order {
		out = append(out, s.byName[n])
	}
	return out, nil
}

// Closure добавляет к names всё, что они требуют (транзитивно).
func (s *Set) Closure(names []string) []string {
	seen := map[string]bool{}
	var out []string
	var visit func(string)
	visit = func(n string) {
		f, ok := s.byName[n]
		if seen[n] || !ok {
			return
		}
		seen[n] = true
		for _, r := range f.Requires {
			visit(r)
		}
		out = append(out, n)
	}
	for _, n := range names {
		visit(n)
	}
	return out
}

func (s *Set) optional() []string {
	return slices.DeleteFunc(s.Names(), func(n string) bool { return n == stamp.Base })
}

// order — топологическая сортировка выбранных имён: на каждом шаге берётся
// наименьшее по имени из готовых; base всегда первая.
func (s *Set) order(names []string) ([]string, error) {
	chosen := map[string]bool{}
	for _, n := range names {
		chosen[n] = true
	}
	deps := map[string][]string{}
	for _, n := range names {
		f := s.byName[n]
		for _, d := range slices.Concat(f.Requires, f.After) {
			if chosen[d] {
				deps[n] = append(deps[n], d)
			}
		}
		if n != stamp.Base && chosen[stamp.Base] {
			deps[n] = append(deps[n], stamp.Base)
		}
	}
	done := map[string]bool{}
	var out []string
	for len(out) < len(names) {
		var ready []string
		for _, n := range names {
			if done[n] {
				continue
			}
			if !slices.ContainsFunc(deps[n], func(d string) bool { return !done[d] }) {
				ready = append(ready, n)
			}
		}
		if len(ready) == 0 {
			var rest []string
			for _, n := range names {
				if !done[n] {
					rest = append(rest, n)
				}
			}
			slices.Sort(rest)
			return nil, fmt.Errorf("цикл в requires и after: %s", strings.Join(rest, ", "))
		}
		slices.Sort(ready)
		done[ready[0]] = true
		out = append(out, ready[0])
	}
	return out, nil
}
