package render_test

import (
	"bytes"
	"go/format"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	templatedata "github.com/a1exv1/go-platform-template/template"

	"github.com/a1exv1/go-platform-template/internal/pins"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

const version = "v0.1.0"

func spec(features ...string) render.Spec {
	return render.Spec{Module: "github.com/example/orders", Name: "orders", CI: "github", Features: features}
}

// fixture — маленький шаблон: ядро работает с ним так же, как с настоящим.
func fixture(extra map[string]string) fstest.MapFS {
	files := map[string]string{
		"template.yaml": "vars: {go: \"1.26.0\", ci: v0.6.0}\ngenerated:\n" +
			"  - {path: internal/gen.go, template: gen/gen.go.tmpl}\n  - {path: go.mod, template: gen/go.mod.tmpl}\n",
		"gen/gen.go.tmpl": "package x\n\n// <% range .Features %><% .Name %> <% end %>\nvar   X = 1\n",
		"gen/go.mod.tmpl": "module <% .Module %>\n<% range .Modules %><% .Path %> <% .Version %>\n<% end %><% range .Tools %>tool <% . %>\n<% end %>",
		"features/base/feature.yaml": "name: base\nsummary: s\nadd: addBase\nmodules: [example.com/core v1.0.0]\n" +
			"files:\n  - {path: cmd/__name__/main.go, owner: service}\n  - {path: ci.yml, owner: merge, ci: github}\n  - {path: ci-gl.yml, owner: merge, ci: gitlab}\n" +
			"parts: {Tasks.yml: parts/t.yml}\n",
		"features/base/files/cmd/__name__/main.go.tmpl": "package main // <% .Module %> <% .Name %> <% .Vars.ci %> <% .Template %> <% .CI %>\n",
		"features/base/files/ci.yml.tmpl":               "run: ${{ x }}\n",
		"features/base/files/ci-gl.yml.tmpl":            "gl\n",
		"features/base/parts/t.yml":                     "tasks:\n  a: {cmd: \"{{.X}} <% .Name %>\"}\n",
		"features/pg/feature.yaml": "name: pg\nsummary: s\nadd: addPG\nmodules: [example.com/core v1.2.0, example.com/pg v0.1.0]\ntools: [example.com/tool/cmd/t]\n" +
			"files:\n  - {path: pg.go, owner: platform}\nparts: {Tasks.yml: parts/t.yml}\n",
		"features/pg/files/pg.go.tmpl": "package pg\n",
		"features/pg/parts/t.yml":      "tasks:\n  b: {cmd: migrate}\n",
	}
	m := fstest.MapFS{}
	for p, d := range files {
		m[p] = &fstest.MapFile{Data: []byte(d)}
	}
	for p, d := range extra {
		m[p] = &fstest.MapFile{Data: []byte(d)}
	}
	return m
}

func get(t *testing.T, tr *tree.Tree, p string) tree.File {
	t.Helper()
	f, ok := tr.Get(p)
	if !ok {
		t.Fatalf("нет файла %s; есть %v", p, tr.Paths())
	}
	return f
}

func TestRenderFixture(t *testing.T) {
	res, err := render.Render(fixture(nil), version, spec("pg"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".platform.yaml", "Tasks.yml", "ci.yml", "cmd/orders/main.go", "go.mod", "internal/gen.go", "pg.go"}
	if got := res.Tree.Paths(); !slices.Equal(got, want) {
		t.Fatalf("пути: %v", got)
	}
	if got := string(get(t, res.Tree, "cmd/orders/main.go").Data); got != "package main // github.com/example/orders orders v0.6.0 v0.1.0 github\n" {
		t.Fatalf("main.go: %q", got)
	}
	// Сгенерированный Go-файл отформатирован; список возможностей — в порядке сборки.
	if got := string(get(t, res.Tree, "internal/gen.go").Data); got != "package x\n\n// base pg\nvar X = 1\n" {
		t.Fatalf("gen.go: %q", got)
	}
	// Модули сведены по наибольшей версии и отсортированы.
	if got := string(get(t, res.Tree, "go.mod").Data); got != "module github.com/example/orders\nexample.com/core v1.2.0\nexample.com/pg v0.1.0\ntool example.com/tool/cmd/t\n" {
		t.Fatalf("go.mod: %q", got)
	}
	tasks := string(get(t, res.Tree, "Tasks.yml").Data)
	if !strings.Contains(tasks, "{{.X}} orders") || !strings.Contains(tasks, "migrate") {
		t.Fatalf("Tasks.yml:\n%s", tasks)
	}
	classes := map[string]tree.Class{
		".platform.yaml": tree.Special, "go.mod": tree.Special, "Tasks.yml": tree.Platform,
		"internal/gen.go": tree.Platform, "pg.go": tree.Platform, "ci.yml": tree.Merge, "cmd/orders/main.go": tree.Service,
	}
	for p, c := range classes {
		if got := get(t, res.Tree, p).Class; got != c {
			t.Errorf("%s: класс %s, нужен %s", p, got, c)
		}
	}
	// Штамп: хеши только файлов платформы; base не пишется.
	st, err := stamp.Parse(get(t, res.Tree, stamp.File).Data)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Names(); !slices.Equal(got, []string{"pg"}) {
		t.Fatalf("возможности штампа: %v", got)
	}
	if len(st.PlatformFiles) != 3 || st.PlatformFiles["pg.go"] != stamp.Hash([]byte("package pg\n")) {
		t.Fatalf("platform_files: %v", st.PlatformFiles)
	}
}

func TestRenderCIVariant(t *testing.T) {
	s := spec()
	s.CI = "gitlab"
	res, err := render.Render(fixture(nil), version, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Tree.Get("ci.yml"); ok {
		t.Fatal("файл github попал в сервис gitlab")
	}
	get(t, res.Tree, "ci-gl.yml")
}

func TestRenderDetached(t *testing.T) {
	s := spec("pg")
	s.Detached = []string{"pg"}
	res, err := render.Render(fixture(nil), version, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := res.Stamp.PlatformFiles["pg.go"]; ok {
		t.Fatal("хеш файла отсоединённой возможности записан")
	}
	if !res.Stamp.Features[0].Detached {
		t.Fatal("флаг detached потерян")
	}
	s.Detached = []string{"http"}
	if _, err := render.Render(fixture(nil), version, s); err == nil {
		t.Fatal("отсоединена возможность не из набора")
	}
}

// Текст файла возможности не может зависеть от набора возможностей.
func TestFileTemplateCannotSeeFeatures(t *testing.T) {
	fsys := fixture(map[string]string{"features/pg/files/pg.go.tmpl": "package pg // <% .Features %>\n"})
	_, err := render.Render(fsys, version, spec("pg"))
	if err == nil || !strings.Contains(err.Error(), "features/pg/files/pg.go.tmpl") {
		t.Fatalf("got %v", err)
	}
	fsys = fixture(map[string]string{"features/pg/files/pg.go.tmpl": "package pg // <% .Vars.nope %>\n"})
	if _, err := render.Render(fsys, version, spec("pg")); err == nil {
		t.Fatal("неизвестная переменная принята")
	}
}

func TestRenderErrors(t *testing.T) {
	cases := map[string]struct {
		fsys fstest.MapFS
		spec render.Spec
		want string
	}{
		"пересечение файлов": {fixture(map[string]string{
			"features/pg/feature.yaml":      "name: pg\nsummary: s\nadd: addPG\nfiles:\n  - {path: ci.yml, owner: merge}\n  - {path: pg.go, owner: platform}\n",
			"features/pg/files/ci.yml.tmpl": "x\n",
		}), spec("pg"), "ci.yml"},
		"конфликт частей": {fixture(map[string]string{"features/pg/parts/t.yml": "tasks:\n  a: {cmd: other}\n"}), spec("pg"), "tasks.a.cmd"},
		"имя":             {fixture(nil), render.Spec{Module: "m.io/x", Name: "My Service", CI: "github"}, "имя сервиса"},
		"модуль":          {fixture(nil), render.Spec{Module: "has space/x", Name: "x", CI: "github"}, "модуля"},
		"ci":              {fixture(nil), render.Spec{Module: "m.io/x", Name: "x", CI: "jenkins"}, "CI"},
		"возможность":     {fixture(nil), spec("kafka"), "kafka"},
		"не Go":           {fixture(map[string]string{"gen/gen.go.tmpl": "package\n"}), spec(), "gen/gen.go.tmpl"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := render.Render(c.fsys, version, c.spec)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("ошибка должна назвать %q: %v", c.want, err)
			}
		})
	}
	if _, err := render.Render(fixture(nil), "main", spec()); err == nil {
		t.Fatal("версия main принята")
	}
}

// combos — сочетания возможностей настоящего шаблона, которые проверяет CI.
func combos(t *testing.T) [][]string {
	t.Helper()
	return [][]string{
		nil,
		{"otel"},
		{"http"},
		{"http", "connect"},
		{"postgres"},
		{"otel", "http", "connect", "postgres"},
	}
}

func TestRealTemplateDeterministic(t *testing.T) {
	for _, c := range combos(t) {
		a, err := render.Render(templatedata.FS, version, spec(c...))
		if err != nil {
			t.Fatalf("%v: %v", c, err)
		}
		b, err := render.Render(templatedata.FS, version, spec(reversed(c)...))
		if err != nil {
			t.Fatal(err)
		}
		if !a.Tree.Equal(b.Tree) {
			t.Fatalf("%v: две генерации различаются", c)
		}
	}
}

func reversed(s []string) []string {
	out := slices.Clone(s)
	slices.Reverse(out)
	return out
}

// Результат отформатирован, не содержит разделителей шаблона и локальных путей.
func TestRealTemplateOutputClean(t *testing.T) {
	for _, c := range combos(t) {
		res, err := render.Render(templatedata.FS, version, spec(c...))
		if err != nil {
			t.Fatalf("%v: %v", c, err)
		}
		for _, p := range res.Tree.Paths() {
			f, _ := res.Tree.Get(p)
			if bytes.Contains(f.Data, []byte("<%")) || bytes.Contains(f.Data, []byte("%>")) {
				t.Errorf("%s: остался разделитель шаблона", p)
			}
			if len(f.Data) > 0 && !bytes.HasSuffix(f.Data, []byte("\n")) {
				t.Errorf("%s: нет перевода строки в конце", p)
			}
			if bytes.Contains(f.Data, []byte("\r")) {
				t.Errorf("%s: CR в тексте", p)
			}
			if strings.HasSuffix(p, ".go") {
				formatted, err := format.Source(f.Data)
				if err != nil {
					t.Errorf("%s: %v", p, err)
				} else if !bytes.Equal(formatted, f.Data) {
					t.Errorf("%s: не отформатирован gofmt", p)
				}
			}
		}
	}
}

// Независимость текста: файлы возможности побайтно одинаковы в генерации
// «только она и то, что она требует» и в полном наборе.
func TestRealTemplateFeatureTextIndependent(t *testing.T) {
	full, err := render.Render(templatedata.FS, version, spec("otel", "http", "connect", "postgres"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range combos(t) {
		res, err := render.Render(templatedata.FS, version, spec(c...))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range res.Tree.Paths() {
			f, _ := res.Tree.Get(p)
			if f.Feature == "" {
				continue // собираемые и сгенерированные файлы зависят от набора по определению
			}
			g, ok := full.Tree.Get(p)
			if !ok || !bytes.Equal(f.Data, g.Data) {
				t.Errorf("%v: файл %s возможности %s отличается от полного набора", c, p, f.Feature)
			}
		}
	}
}

// В go.mod сервиса без возможности нет её модулей.
func TestRealTemplateGoModHasOnlySelected(t *testing.T) {
	res, err := render.Render(templatedata.FS, version, spec("http"))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := res.Tree.Get(render.GoMod)
	for _, foreign := range []string{"otelx", "go-platform-pg", "go-platform-connect", "pgx", "tern", "protobuf"} {
		if strings.Contains(string(f.Data), foreign) {
			t.Errorf("в go.mod сервиса с http есть %s:\n%s", foreign, f.Data)
		}
	}
	if strings.Contains(string(f.Data), "tool") {
		t.Errorf("директива tool без возможности connect:\n%s", f.Data)
	}
}

// renovateMarker — маркеры, по которым Renovate находит версию в файле.
var renovateMarker = regexp.MustCompile(`(?i)#\s*renovate[-a-z]*:|datasource=`)

// В файлах платформы нет ничего, что обновляет Renovate сервиса: ни маркеров,
// ни закреплений из pins.yaml. Файл платформы перезаписывает генератор, и
// правка бота разошлась бы со штампом (ADR 0014).
func TestRealTemplatePlatformFilesHaveNothingForRenovate(t *testing.T) {
	pinSet, err := pins.Load(templatedata.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, ci := range []string{"github", "gitlab"} {
		s := spec("otel", "http", "connect", "postgres")
		s.CI = ci
		res, err := render.Render(templatedata.FS, version, s)
		if err != nil {
			t.Fatal(err)
		}
		platform := 0
		for _, p := range res.Tree.Paths() {
			f, _ := res.Tree.Get(p)
			if f.Class != tree.Platform {
				continue
			}
			platform++
			if renovateMarker.Match(f.Data) {
				t.Errorf("%s (%s): в файле платформы маркер Renovate", p, ci)
			}
			if names := pinSet.Matches(f.Data); len(names) > 0 {
				t.Errorf("%s (%s): в файле платформы закрепление %v — оно должно жить в файле класса merge", p, ci, names)
			}
		}
		if platform == 0 {
			t.Fatal("в генерации нет файлов платформы: тест ничего не проверил")
		}
	}
}
