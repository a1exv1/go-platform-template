package gomod_test

import (
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/gomod"
)

const current = `module github.com/example/orders

go 1.26.0

require (
	example.com/core v0.5.0
	example.com/http v0.3.0
)

require example.com/indirect v1.0.0 // indirect

tool example.com/tool/cmd/a
`

func TestRaise(t *testing.T) {
	got, err := gomod.Raise(t.Context(), []byte(current), "", []feature.Module{
		{Path: "example.com/core", Version: "v0.6.0"},     // ниже — поднять
		{Path: "example.com/http", Version: "v0.2.0"},     // выше, чем в шаблоне — не понижать
		{Path: "example.com/pg", Version: "v0.1.1"},       // нет — добавить
		{Path: "example.com/indirect", Version: "v1.0.0"}, // косвенная — становится прямой
	}, []string{"example.com/tool/cmd/a", "example.com/tool/cmd/b"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"example.com/core v0.6.0", "example.com/http v0.3.0", "example.com/pg v0.1.1",
		"example.com/indirect v1.0.0\n", "example.com/tool/cmd/a", "example.com/tool/cmd/b",
		"module github.com/example/orders", "go 1.26.0",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("нет %q в:\n%s", want, s)
		}
	}
	if strings.Contains(s, "core v0.5.0") || strings.Contains(s, "http v0.2.0") {
		t.Errorf("версия понижена или не поднята:\n%s", s)
	}
}

func TestRaiseNoChangeKeepsBytes(t *testing.T) {
	got, err := gomod.Raise(t.Context(), []byte(current), "", []feature.Module{{Path: "example.com/core", Version: "v0.4.0"}}, []string{"example.com/tool/cmd/a"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != current {
		t.Fatalf("go.mod изменён без причины:\n%s", got)
	}
}

func TestRaiseBrokenGoMod(t *testing.T) {
	if _, err := gomod.Raise(t.Context(), []byte("<<<<<<< conflict\n"), "", nil, nil); err == nil || !strings.Contains(err.Error(), "go mod edit") {
		t.Fatalf("got %v", err)
	}
}

// Новые модули и косвенные, ставшие прямыми, попадают в блок прямых
// зависимостей — как после go mod tidy в новом сервисе.
func TestRaisePutsNewModulesIntoDirectBlock(t *testing.T) {
	const tidy = `module github.com/example/orders

go 1.26.0

require (
	example.com/core v0.5.0
	example.com/http v0.3.0
)

require (
	example.com/pgx v1.5.0 // indirect
	example.com/zap v1.0.0 // indirect
)
`
	got, err := gomod.Raise(t.Context(), []byte(tidy), "", []feature.Module{
		{Path: "example.com/alpha", Version: "v1.0.0"},
		{Path: "example.com/pgx", Version: "v1.4.0"}, // косвенная, выше границы: версия остаётся
		{Path: "example.com/zz", Version: "v0.1.0"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `module github.com/example/orders

go 1.26.0

require (
	example.com/alpha v1.0.0
	example.com/core v0.5.0
	example.com/http v0.3.0
	example.com/pgx v1.5.0
	example.com/zz v0.1.0
)

require example.com/zap v1.0.0 // indirect
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRaiseWithoutDirectBlock(t *testing.T) {
	for name, in := range map[string]string{
		"нет require":      "module m.io/x\n\ngo 1.26.0\n",
		"одна строка":      "module m.io/x\n\ngo 1.26.0\n\nrequire example.com/core v0.5.0\n",
		"только косвенные": "module m.io/x\n\ngo 1.26.0\n\nrequire (\n\texample.com/a v1.0.0 // indirect\n\texample.com/b v1.0.0 // indirect\n)\n",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := gomod.Raise(t.Context(), []byte(in), "", []feature.Module{{Path: "example.com/new", Version: "v1.0.0"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), "example.com/new v1.0.0") || strings.Contains(string(got), "new v1.0.0 // indirect") {
				t.Fatalf("got:\n%s", got)
			}
			// Результат разбирается go.
			if _, err := gomod.Raise(t.Context(), got, "", nil, []string{"example.com/t/cmd/x"}); err != nil {
				t.Fatalf("go.mod после правки не разбирается: %v\n%s", err, got)
			}
		})
	}
}

// Директива go — нижняя граница: поднимается до версии шаблона, не понижается.
func TestRaiseGoDirective(t *testing.T) {
	const mod = "module m.io/x\n\ngo 1.26.0\n"
	for want, floor := range map[string]string{"go 1.27.0": "1.27.0", "go 1.26.0": "1.25.0"} {
		got, err := gomod.Raise(t.Context(), []byte(mod), floor, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), want+"\n") {
			t.Errorf("граница %s: нужно %q:\n%s", floor, want, got)
		}
	}
	if got := gomod.GoVersion([]byte(mod)); got != "1.26.0" {
		t.Errorf("GoVersion = %q", got)
	}
}
