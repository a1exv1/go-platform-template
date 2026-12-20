package stamp_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/stamp"
)

func sample() *stamp.Stamp {
	return &stamp.Stamp{
		Template: "v0.1.0",
		Module:   "github.com/example/orders",
		Name:     "orders",
		CI:       "github",
		Features: []stamp.Feature{{Name: "http"}, {Name: "postgres", Detached: true}},
		PlatformFiles: map[string]string{
			"internal/bootstrap/features_gen.go": stamp.Hash([]byte("a")),
			"Taskfile.platform.yml":              stamp.Hash([]byte("b")),
			"dir with space/файл.yml":            stamp.Hash([]byte("c")),
		},
	}
}

func TestRoundTrip(t *testing.T) {
	s := sample()
	got, err := stamp.Parse(s.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("\n got %+v\nwant %+v", got, s)
	}
	if !bytes.Equal(got.Bytes(), s.Bytes()) {
		t.Fatal("повторная запись изменила штамп")
	}
}

func TestEmptyRoundTrip(t *testing.T) {
	s := &stamp.Stamp{Template: "v0.1.0", Module: "m", Name: "n", CI: "gitlab"}
	got, err := stamp.Parse(s.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Features) != 0 || len(got.PlatformFiles) != 0 || got.CI != "gitlab" {
		t.Fatalf("got %+v", got)
	}
}

// Контракт с общим CI: строка template: на верхнем уровне, первая после комментария.
func TestTemplateLineFirst(t *testing.T) {
	lines := strings.Split(string(sample().Bytes()), "\n")
	if !strings.HasPrefix(lines[0], "#") || lines[1] != "template: v0.1.0" {
		t.Fatalf("got %q, %q", lines[0], lines[1])
	}
}

func TestParseErrorsNameField(t *testing.T) {
	const ok = "template: v0.1.0\nmodule: m\nname: n\nci: github\n"
	cases := map[string]struct{ in, want string }{
		"нет template": {"module: m\nname: n\nci: github\n", "template"},
		"не версия":    {"template: main\nmodule: m\nname: n\nci: github\n", "template"},
		"нет module":   {"template: v0.1.0\nname: n\nci: github\n", "module"},
		"нет name":     {"template: v0.1.0\nmodule: m\nci: github\n", "name"},
		"ci":           {"template: v0.1.0\nmodule: m\nname: n\nci: jenkins\n", "ci"},
		"дубль":        {ok + "features:\n  - name: http\n  - name: http\n", "http"},
		"base":         {ok + "features:\n  - name: base\n", "base"},
		"без имени":    {ok + "features:\n  - detached: true\n", "features[0]"},
		"неизв. ключ":  {ok + "extra: 1\n", "extra"},
		"плохой хеш":   {ok + "platform_files:\n  a.go: abc\n", "platform_files[a.go]"},
		"не yaml":      {"template: [", stamp.File},
		"пустой":       {"", "template"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := stamp.Parse([]byte(c.in))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("ошибка должна назвать %q: %v", c.want, err)
			}
		})
	}
}

func TestHelpers(t *testing.T) {
	s := sample()
	if !s.Has("http") || s.Has("otel") {
		t.Fatal("Has")
	}
	if got := s.Names(); !reflect.DeepEqual(got, []string{"http", "postgres"}) {
		t.Fatalf("Names: %v", got)
	}
	if got := s.Detached(); !reflect.DeepEqual(got, []string{"postgres"}) {
		t.Fatalf("Detached: %v", got)
	}
}
