package feature_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/a1exv1/go-platform-template/internal/feature"
)

const baseYAML = "name: base\nsummary: база\nadd: addBase\n"

func fsOf(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for p, data := range files {
		m[p] = &fstest.MapFile{Data: []byte(data)}
	}
	return m
}

func withBase(files map[string]string) fstest.MapFS {
	files["features/base/feature.yaml"] = baseYAML
	return fsOf(files)
}

func feat(name, extra string) string {
	return "name: " + name + "\nsummary: s\nadd: add" + strings.ToUpper(name[:1]) + name[1:] + "\n" + extra
}

func names(fs []*feature.Feature) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

func TestResolveOrder(t *testing.T) {
	set, err := feature.Load(withBase(map[string]string{
		"features/otel/feature.yaml":     feat("otel", ""),
		"features/http/feature.yaml":     feat("http", "after: [otel]\n"),
		"features/connect/feature.yaml":  feat("connect", "requires: [http]\nafter: [otel]\n"),
		"features/postgres/feature.yaml": feat("postgres", "after: [otel]\n"),
		"features/alpha/feature.yaml":    feat("alpha", ""),
	}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := set.Resolve([]string{"postgres", "connect", "http", "otel", "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"base", "alpha", "otel", "http", "connect", "postgres"}
	if !reflect.DeepEqual(names(got), want) {
		t.Fatalf("got %v, want %v", names(got), want)
	}
	// after ничего не навязывает: postgres работает без otel.
	got, err = set.Resolve([]string{"postgres"})
	if err != nil || !reflect.DeepEqual(names(got), []string{"base", "postgres"}) {
		t.Fatalf("got %v, %v", names(got), err)
	}
	// Порядок не зависит от порядка аргументов.
	a, _ := set.Resolve([]string{"http", "postgres", "otel"})
	b, _ := set.Resolve([]string{"otel", "postgres", "http"})
	if !reflect.DeepEqual(names(a), names(b)) {
		t.Fatalf("%v != %v", names(a), names(b))
	}
}

func TestResolveErrors(t *testing.T) {
	set, err := feature.Load(withBase(map[string]string{
		"features/http/feature.yaml":    feat("http", ""),
		"features/connect/feature.yaml": feat("connect", "requires: [http]\n"),
		"features/outbox/feature.yaml":  feat("outbox", "requires: [connect, http]\n"),
		"features/rest/feature.yaml":    feat("rest", "conflicts: [connect]\n"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = set.Resolve([]string{"outbox"})
	var miss *feature.MissingError
	if !errors.As(err, &miss) || !reflect.DeepEqual(miss.Missing, []string{"connect", "http"}) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "connect") || !strings.Contains(err.Error(), "outbox") {
		t.Fatalf("текст без списка: %v", err)
	}
	if _, err := set.Resolve([]string{"kafka"}); err == nil || !strings.Contains(err.Error(), "kafka") || !strings.Contains(err.Error(), "connect") {
		t.Fatalf("неизвестная возможность: %v", err)
	}
	if _, err := set.Resolve([]string{"http", "http"}); err == nil {
		t.Fatal("дубль принят")
	}
	if _, err := set.Resolve([]string{"http", "connect", "rest"}); err == nil || !strings.Contains(err.Error(), "несовместимы") {
		t.Fatalf("conflicts: %v", err)
	}
	if got := set.Closure([]string{"outbox"}); !reflect.DeepEqual(got, []string{"http", "connect", "outbox"}) {
		t.Fatalf("Closure: %v", got)
	}
}

func TestLoadErrors(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"цикл": {map[string]string{
			"features/a/feature.yaml": feat("a", "requires: [b]\n"),
			"features/b/feature.yaml": feat("b", "after: [a]\n"),
		}, "цикл"},
		"два поставщика": {map[string]string{
			"features/a/feature.yaml": feat("a", "provides:\n  - {name: DB, type: int}\n"),
			"features/b/feature.yaml": feat("b", "provides:\n  - {name: DB, type: int}\n"),
		}, "DB"},
		"два поля конфигурации": {map[string]string{
			"features/a/feature.yaml": feat("a", "config:\n  - {name: C, type: int}\n"),
			"features/b/feature.yaml": feat("b", "config:\n  - {name: C, type: int}\n"),
		}, "C"},
		"один префикс": {map[string]string{
			"features/a/feature.yaml": feat("a", "config:\n  - {name: A, type: int, envPrefix: X_}\n"),
			"features/b/feature.yaml": feat("b", "config:\n  - {name: B, type: int, envPrefix: X_}\n"),
		}, "X_"},
		"неизвестная ссылка": {map[string]string{
			"features/a/feature.yaml": feat("a", "requires: [nope]\n"),
		}, "nope"},
		"неизвестный ключ": {map[string]string{
			"features/a/feature.yaml": feat("a", "colour: red\n"),
		}, "colour"},
		"owner": {map[string]string{
			"features/a/feature.yaml":    feat("a", "files:\n  - {path: x.go, owner: mine}\n"),
			"features/a/files/x.go.tmpl": "",
		}, "owner"},
		"файл не описан": {map[string]string{
			"features/a/feature.yaml":    feat("a", ""),
			"features/a/files/x.go.tmpl": "",
		}, "x.go"},
		"файла нет": {map[string]string{
			"features/a/feature.yaml": feat("a", "files:\n  - {path: x.go, owner: merge}\n"),
		}, "x.go"},
		"без суффикса": {map[string]string{
			"features/a/feature.yaml": feat("a", "files:\n  - {path: x.go, owner: merge}\n"),
			"features/a/files/x.go":   "",
		}, ".tmpl"},
		"имя": {map[string]string{
			"features/My-Feat/feature.yaml": "name: My-Feat\nsummary: s\nadd: addX\n",
		}, "name"},
		"имя не как каталог": {map[string]string{
			"features/a/feature.yaml": feat("b", ""),
		}, "каталог"},
		"нет add": {map[string]string{
			"features/a/feature.yaml": "name: a\nsummary: s\n",
		}, "add"},
		"модуль": {map[string]string{
			"features/a/feature.yaml": feat("a", "modules: [example.com/x]\n"),
		}, "modules"},
		"нет части": {map[string]string{
			"features/a/feature.yaml": feat("a", "parts:\n  Taskfile.platform.yml: parts/T.yml\n"),
		}, "parts"},
		"ci файла": {map[string]string{
			"features/a/feature.yaml": feat("a", "files:\n  - {path: x, owner: merge, ci: jenkins}\n"),
			"features/a/files/x.tmpl": "",
		}, "ci"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := feature.Load(withBase(c.files))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("ошибка должна назвать %q: %v", c.want, err)
			}
		})
	}
}

func TestLoadRequiresBase(t *testing.T) {
	if _, err := feature.Load(fsOf(map[string]string{"features/a/feature.yaml": feat("a", "")})); err == nil || !strings.Contains(err.Error(), "base") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadParsesModules(t *testing.T) {
	set, err := feature.Load(withBase(map[string]string{
		"features/a/feature.yaml":                    feat("a", "modules:\n  - example.com/x v1.2.3\nfiles:\n  - {path: cmd/__name__/main.go, owner: service}\n"),
		"features/a/files/cmd/__name__/main.go.tmpl": "package main\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := set.Get("a")
	if !reflect.DeepEqual(f.Modules, []feature.Module{{Path: "example.com/x", Version: "v1.2.3"}}) {
		t.Fatalf("got %+v", f.Modules)
	}
	if got := f.Files[0].Source(f.Dir); got != "features/a/files/cmd/__name__/main.go.tmpl" {
		t.Fatalf("Source: %s", got)
	}
}
