// Package render делает чистую генерацию: по данным шаблона и описанию сервиса
// собирает дерево файлов в памяти. Пакет не обращается к сети, часам и
// рабочему каталогу: результат зависит только от входа.
package render

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v4"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/semver"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
	"github.com/a1exv1/go-platform-template/internal/yamlmerge"
)

const (
	// ConfigFile — общие данные шаблона: переменные и список сгенерированных файлов.
	ConfigFile = "template.yaml"
	// GoMod — файл модуля сервиса: при обновлении версии в нём — нижние границы.
	GoMod = "go.mod"
	// Разделители шаблонов: «{{» занят Taskfile и манифестом инструментов.
	leftDelim, rightDelim = "<%", "%>"
)

// Spec — описание сервиса: то же, что хранит штамп.
type Spec struct {
	Module   string
	Name     string
	CI       string
	Features []string // без base, в любом порядке
	Detached []string
}

// SpecOf возвращает описание сервиса по штампу.
func SpecOf(s *stamp.Stamp) Spec {
	return Spec{Module: s.Module, Name: s.Name, CI: s.CI, Features: s.Names(), Detached: s.Detached()}
}

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	moduleRe = regexp.MustCompile(`^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$`)
)

// Validate проверяет имя сервиса, путь модуля и хостинг CI.
func Validate(spec Spec) error {
	if !moduleRe.MatchString(spec.Module) || strings.Contains(spec.Module, "..") {
		return fmt.Errorf("путь модуля %q: нужен вид github.com/org/service", spec.Module)
	}
	if !nameRe.MatchString(spec.Name) {
		return fmt.Errorf("имя сервиса %q: нужны строчные латинские буквы, цифры и дефис между словами, первая — буква", spec.Name)
	}
	if len(spec.Name) > 63 {
		return fmt.Errorf("имя сервиса %q длиннее 63 символов", spec.Name)
	}
	if spec.CI != "github" && spec.CI != "gitlab" {
		return fmt.Errorf("хостинг CI %q: допустимо github или gitlab", spec.CI)
	}
	return nil
}

// fileData — всё, что видит шаблон файла возможности. Набора возможностей
// здесь нет намеренно: текст файла от него не зависит.
type fileData struct {
	Module   string
	Name     string
	CI       string
	Template string
	Vars     map[string]string
}

// genData — данные шаблонов сгенерированных файлов (списки возможностей, go.mod).
type genData struct {
	fileData
	Features []*feature.Feature
	Modules  []feature.Module
	Tools    []string
}

type config struct {
	Vars      map[string]string `yaml:"vars"`
	Generated []struct {
		Path     string `yaml:"path"`
		Template string `yaml:"template"`
	} `yaml:"generated"`
}

// Result — чистая генерация: дерево и то, что нужно командам помимо файлов.
type Result struct {
	Tree     *tree.Tree
	Stamp    *stamp.Stamp
	Features []*feature.Feature // в порядке сборки, с base
	Modules  []feature.Module   // нижние границы модулей, по пути
	Tools    []string           // пакеты директив tool, по пути
}

// Render собирает дерево сервиса версии version по описанию spec.
func Render(fsys fs.FS, version string, spec Spec) (*Result, error) {
	if err := Validate(spec); err != nil {
		return nil, err
	}
	if !semver.Valid(version) {
		return nil, fmt.Errorf("версия шаблона %q: нужен вид vX.Y.Z", version)
	}
	set, err := feature.Load(fsys)
	if err != nil {
		return nil, err
	}
	feats, err := set.Resolve(spec.Features)
	if err != nil {
		return nil, err
	}
	detached := map[string]bool{}
	for _, d := range spec.Detached {
		if d == stamp.Base || !slices.Contains(spec.Features, d) {
			return nil, fmt.Errorf("отсоединённой возможности %s нет в наборе", d)
		}
		detached[d] = true
	}
	cfg, err := loadConfig(fsys)
	if err != nil {
		return nil, err
	}

	data := fileData{Module: spec.Module, Name: spec.Name, CI: spec.CI, Template: version, Vars: cfg.Vars}
	res := &Result{Tree: tree.New(), Features: feats}

	for _, f := range feats {
		for _, fl := range f.Files {
			if fl.CI != "" && fl.CI != spec.CI {
				continue
			}
			src := fl.Source(f.Dir)
			out, err := execute(fsys, src, data, nil)
			if err != nil {
				return nil, err
			}
			dst := strings.ReplaceAll(fl.Path, feature.NameToken, spec.Name)
			if err := res.Tree.Add(tree.File{Path: dst, Data: out, Class: fl.Owner, Feature: f.Name}); err != nil {
				return nil, err
			}
		}
	}

	if err := assemble(fsys, feats, data, res.Tree); err != nil {
		return nil, err
	}

	res.Modules, res.Tools, err = Bounds(feats, nil)
	if err != nil {
		return nil, err
	}
	gen := genData{fileData: data, Features: feats, Modules: res.Modules, Tools: res.Tools}
	for _, g := range cfg.Generated {
		out, err := execute(fsys, g.Template, gen, genFuncs)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(g.Path, ".go") {
			if out, err = format.Source(out); err != nil {
				return nil, fmt.Errorf("%s: результат не разбирается как Go: %w", g.Template, err)
			}
		}
		class := tree.Platform
		if g.Path == GoMod {
			class = tree.Special
		}
		if err := res.Tree.Add(tree.File{Path: g.Path, Data: out, Class: class}); err != nil {
			return nil, err
		}
	}

	res.Stamp = &stamp.Stamp{
		Template: version, Module: spec.Module, Name: spec.Name, CI: spec.CI,
		PlatformFiles: map[string]string{},
	}
	for _, f := range feats {
		if f.Name != stamp.Base {
			res.Stamp.Features = append(res.Stamp.Features, stamp.Feature{Name: f.Name, Detached: detached[f.Name]})
		}
	}
	for _, p := range res.Tree.Paths() {
		f, _ := res.Tree.Get(p)
		if f.Class == tree.Platform && !detached[f.Feature] {
			res.Stamp.PlatformFiles[p] = stamp.Hash(f.Data)
		}
	}
	if err := res.Tree.Add(tree.File{Path: stamp.File, Data: res.Stamp.Bytes(), Class: tree.Special}); err != nil {
		return nil, err
	}
	return res, nil
}

func loadConfig(fsys fs.FS) (*config, error) {
	data, err := fs.ReadFile(fsys, ConfigFile)
	if err != nil {
		return nil, fmt.Errorf("данные шаблона: %w", err)
	}
	var cfg config
	if err := yaml.Load(data, &cfg, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	for _, g := range cfg.Generated {
		if err := tree.CheckPath(g.Path); err != nil {
			return nil, fmt.Errorf("%s: generated: %w", ConfigFile, err)
		}
	}
	return &cfg, nil
}

// assemble собирает файлы платформы из частей возможностей: порядок частей —
// порядок сборки возможностей, пути — по алфавиту.
func assemble(fsys fs.FS, feats []*feature.Feature, data fileData, t *tree.Tree) error {
	parts := map[string][]yamlmerge.Part{}
	for _, f := range feats {
		for out, src := range f.Parts {
			full := path.Join(f.Dir, src)
			body, err := execute(fsys, full, data, nil)
			if err != nil {
				return err
			}
			parts[out] = append(parts[out], yamlmerge.Part{Source: full, Data: body})
		}
	}
	outs := make([]string, 0, len(parts))
	for out := range parts {
		outs = append(outs, out)
	}
	slices.Sort(outs)
	for _, out := range outs {
		body, err := yamlmerge.Merge(parts[out])
		if err != nil {
			return fmt.Errorf("сборка %s: %w", out, err)
		}
		if body == nil {
			continue
		}
		if err := t.Add(tree.File{Path: out, Data: body, Class: tree.Platform}); err != nil {
			return err
		}
	}
	return nil
}

// Bounds сводит модули и инструменты возможностей: по пути, с наибольшей из
// версий. Возможности из skip пропускаются: у отсоединённой возможности
// версии не поднимаются.
func Bounds(feats []*feature.Feature, skip map[string]bool) ([]feature.Module, []string, error) {
	versions := map[string]string{}
	tools := map[string]bool{}
	for _, f := range feats {
		if skip[f.Name] {
			continue
		}
		for _, m := range f.Modules {
			if old, ok := versions[m.Path]; ok {
				v, err := semver.Max(old, m.Version)
				if err != nil {
					return nil, nil, err
				}
				versions[m.Path] = v
				continue
			}
			versions[m.Path] = m.Version
		}
		for _, tl := range f.Tools {
			tools[tl] = true
		}
	}
	mods := make([]feature.Module, 0, len(versions))
	for p, v := range versions {
		mods = append(mods, feature.Module{Path: p, Version: v})
	}
	slices.SortFunc(mods, func(a, b feature.Module) int { return strings.Compare(a.Path, b.Path) })
	list := make([]string, 0, len(tools))
	for tl := range tools {
		list = append(list, tl)
	}
	slices.Sort(list)
	return mods, list, nil
}

func execute(fsys fs.FS, name string, data any, funcs template.FuncMap) ([]byte, error) {
	src, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("шаблон файла: %w", err)
	}
	t, err := template.New(name).Delims(leftDelim, rightDelim).Option("missingkey=error").Funcs(funcs).Parse(string(src))
	if err != nil {
		return nil, fmt.Errorf("шаблон %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("шаблон %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// importGroups — импорты файла двумя группами, как их ставит gofmt-совместимый
// форматтер: стандартная библиотека, затем остальное.
type importGroups struct {
	Std, Ext []string
}

var majorRe = regexp.MustCompile(`^v[0-9]+$`)

// defaultName — имя пакета, которое Go выводит из пути импорта.
func defaultName(p string) string {
	base := path.Base(p)
	if majorRe.MatchString(base) && path.Dir(p) != "." {
		return path.Base(path.Dir(p))
	}
	return base
}

var genFuncs = template.FuncMap{
	// imports собирает импорты полей вида kind (provides или config) и
	// перечисленных пакетов extra: без повторов, по пути пакета.
	"imports": func(feats []*feature.Feature, kind string, extra ...string) (importGroups, error) {
		names := map[string]string{}
		for _, p := range extra {
			names[p] = defaultName(p)
		}
		for _, f := range feats {
			fields := f.Provides
			if kind == "config" {
				fields = f.Config
			}
			for _, fd := range fields {
				imp := fd.Import
				if imp.Path == "" {
					continue
				}
				if old, ok := names[imp.Path]; ok && old != imp.Name {
					return importGroups{}, fmt.Errorf("пакет %s импортируется под именами %s и %s", imp.Path, old, imp.Name)
				}
				names[imp.Path] = imp.Name
			}
		}
		paths := make([]string, 0, len(names))
		for p := range names {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		var g importGroups
		for _, p := range paths {
			spec := fmt.Sprintf("%q", p)
			if defaultName(p) != names[p] {
				spec = fmt.Sprintf("%s %q", names[p], p)
			}
			// У пакета стандартной библиотеки в первом элементе пути нет точки.
			if first, _, _ := strings.Cut(p, "/"); strings.Contains(first, ".") {
				g.Ext = append(g.Ext, spec)
			} else {
				g.Std = append(g.Std, spec)
			}
		}
		return g, nil
	},
}
