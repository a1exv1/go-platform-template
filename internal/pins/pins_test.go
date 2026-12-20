package pins_test

import (
	"strings"
	"testing"
	"testing/fstest"

	templatedata "github.com/a1exv1/go-platform-template/template"

	"github.com/a1exv1/go-platform-template/internal/pins"
)

func load(t *testing.T) *pins.Set {
	t.Helper()
	s, err := pins.Load(templatedata.FS)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func taskfile(v string) string {
	return "includes:\n  go:\n    taskfile: https://github.com/a1exv1/go-platform-ci.git//taskfiles/go.yml?ref=" + v +
		"\n  service:\n    taskfile: https://github.com/a1exv1/go-platform-ci.git//taskfiles/service.yml?ref=" + v + "\n"
}

func TestAlign(t *testing.T) {
	cases := map[string]struct{ base, next, cur, wantBase, wantNext string }{
		"сервис выше шаблона":   {"v0.6.0", "v0.7.0", "v0.8.0", "v0.8.0", "v0.8.0"},
		"сервис между версиями": {"v0.6.0", "v0.8.0", "v0.7.0", "v0.7.0", "v0.8.0"},
		"сервис не трогал":      {"v0.6.0", "v0.7.0", "v0.6.0", "v0.6.0", "v0.7.0"},
		"сервис ниже базы":      {"v0.6.0", "v0.7.0", "v0.5.0", "v0.5.0", "v0.7.0"},
		"версия не менялась":    {"v0.6.0", "v0.6.0", "v0.10.0", "v0.10.0", "v0.10.0"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b, n, err := load(t).Align([]byte(taskfile(c.base)), []byte(taskfile(c.next)), []byte(taskfile(c.cur)))
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != taskfile(c.wantBase) || string(n) != taskfile(c.wantNext) {
				t.Fatalf("база:\n%s\nновое:\n%s", b, n)
			}
		})
	}
}

// Все формы закрепления общего CI в файлах сервиса распознаются.
func TestPatternForms(t *testing.T) {
	forms := []string{
		"    taskfile: https://github.com/a1exv1/go-platform-ci.git//taskfiles/go.yml?ref=%s\n",
		"    uses: a1exv1/go-platform-ci/.github/workflows/go-service.yml@%s\n",
		"  \"extends\": [\"github>a1exv1/go-platform-ci//renovate/service#%s\"]\n",
		"  - component: gitlab.com/a1exv1/go-platform-ci/go-service@%s\n",
	}
	for _, form := range forms {
		at := func(v string) []byte { return []byte(strings.Replace(form, "%s", v, 1)) }
		b, n, err := load(t).Align(at("v0.6.0"), at("v0.7.0"), at("v0.9.1"))
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != string(at("v0.9.1")) || string(n) != string(at("v0.9.1")) {
			t.Errorf("форма %q не выровнена: %q, %q", form, b, n)
		}
	}
}

func TestAlignLeavesOtherTextAlone(t *testing.T) {
	base := []byte("a: v0.6.0\n# go-platform-ci без версии\n")
	b, n, err := load(t).Align(base, base, []byte("a: v9.9.9\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(base) || string(n) != string(base) {
		t.Fatalf("текст без закреплений изменён: %q %q", b, n)
	}
}

// Разное число вхождений: берётся наибольшая версия сервиса.
func TestAlignDifferentCounts(t *testing.T) {
	one := func(v string) string { return "x: go-platform-ci@" + v + "\n" }
	cur := one("v0.7.0") + one("v0.9.0")
	b, n, err := load(t).Align([]byte(one("v0.6.0")), []byte(one("v0.8.0")), []byte(cur))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != one("v0.9.0") || string(n) != one("v0.9.0") {
		t.Fatalf("got %q %q", b, n)
	}
}

func TestLoadErrors(t *testing.T) {
	for name, data := range map[string]string{
		"нет группы":   "pins:\n  - {name: a, pattern: 'x@v1'}\n",
		"две группы":   "pins:\n  - {name: a, pattern: '(x)@(v1)'}\n",
		"не выражение": "pins:\n  - {name: a, pattern: '('}\n",
		"ключ":         "pins:\n  - {name: a, pattern: '(x)', extra: 1}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := pins.Load(fstest.MapFS{pins.File: &fstest.MapFile{Data: []byte(data)}})
			if err == nil {
				t.Fatal("нет ошибки")
			}
		})
	}
}
