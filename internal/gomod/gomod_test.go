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
	got, err := gomod.Raise(t.Context(), []byte(current), []feature.Module{
		{Path: "example.com/core", Version: "v0.6.0"},     // ниже — поднять
		{Path: "example.com/http", Version: "v0.2.0"},     // выше, чем в шаблоне — не понижать
		{Path: "example.com/pg", Version: "v0.1.1"},       // нет — добавить
		{Path: "example.com/indirect", Version: "v1.0.0"}, // равна — не трогать
	}, []string{"example.com/tool/cmd/a", "example.com/tool/cmd/b"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"example.com/core v0.6.0", "example.com/http v0.3.0", "example.com/pg v0.1.1",
		"example.com/indirect v1.0.0 // indirect", "example.com/tool/cmd/a", "example.com/tool/cmd/b",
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
	got, err := gomod.Raise(t.Context(), []byte(current), []feature.Module{{Path: "example.com/core", Version: "v0.4.0"}}, []string{"example.com/tool/cmd/a"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != current {
		t.Fatalf("go.mod изменён без причины:\n%s", got)
	}
}

func TestRaiseBrokenGoMod(t *testing.T) {
	if _, err := gomod.Raise(t.Context(), []byte("<<<<<<< conflict\n"), nil, nil); err == nil || !strings.Contains(err.Error(), "go mod edit") {
		t.Fatalf("got %v", err)
	}
}
