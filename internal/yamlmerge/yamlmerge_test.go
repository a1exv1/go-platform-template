package yamlmerge_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/yamlmerge"
)

func part(src, data string) yamlmerge.Part { return yamlmerge.Part{Source: src, Data: []byte(data)} }

func TestMergeMapsAndLists(t *testing.T) {
	got, err := yamlmerge.Merge([]yamlmerge.Part{
		part("base", "version: 3\ntasks:\n  generate:\n    cmds:\n      - go generate ./...\ndeps:\n  app:\n    mayDependOn: [domain]\n"),
		part("postgres", "version: 3\ntasks:\n  migrate:\n    cmds:\n      - tern migrate\ndeps:\n  app:\n    mayDependOn: [ports]\n  adapter:\n    canUse: [pgx]\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := yamlmerge.Header + `version: 3
tasks:
  generate:
    cmds:
    - go generate ./...
  migrate:
    cmds:
    - tern migrate
deps:
  app:
    mayDependOn: [domain, ports]
  adapter:
    canUse: [pgx]
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMergeDeterministic(t *testing.T) {
	parts := func() []yamlmerge.Part {
		return []yamlmerge.Part{part("a", "x:\n  b: 1\n  a: 2\n"), part("b", "x:\n  c: 3\ny: [1]\n")}
	}
	a, err := yamlmerge.Merge(parts())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := yamlmerge.Merge(parts())
	if !bytes.Equal(a, b) {
		t.Fatal("результат не повторяется")
	}
	if !strings.Contains(string(a), "b: 1\n  a: 2\n  c: 3") {
		t.Fatalf("порядок ключей не сохранён:\n%s", a)
	}
}

func TestMergeScalarConflict(t *testing.T) {
	_, err := yamlmerge.Merge([]yamlmerge.Part{part("features/a", "x:\n  y: 1\n"), part("features/b", "x:\n  y: 2\n")})
	if err == nil {
		t.Fatal("нет ошибки")
	}
	for _, want := range []string{"x.y", "features/a", "features/b"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("в ошибке нет %q: %v", want, err)
		}
	}
}

func TestMergeKindConflict(t *testing.T) {
	if _, err := yamlmerge.Merge([]yamlmerge.Part{part("a", "x: [1]\n"), part("b", "x:\n  y: 2\n")}); err == nil {
		t.Fatal("список и словарь слиты")
	}
}

func TestMergeEmptyParts(t *testing.T) {
	got, err := yamlmerge.Merge([]yamlmerge.Part{part("a", ""), part("b", "# только комментарий\n")})
	if err != nil || got != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	got, err = yamlmerge.Merge([]yamlmerge.Part{part("a", ""), part("b", "k: v\n")})
	if err != nil || string(got) != yamlmerge.Header+"k: v\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestMergeRejectsNonMapping(t *testing.T) {
	if _, err := yamlmerge.Merge([]yamlmerge.Part{part("a", "- 1\n")}); err == nil || !strings.Contains(err.Error(), "a") {
		t.Fatalf("got %v", err)
	}
	if _, err := yamlmerge.Merge([]yamlmerge.Part{part("bad", "k: [")}); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Fatalf("got %v", err)
	}
}
