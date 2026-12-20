package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// runner запускает внешние программы; тесты подменяют его.
type runner interface {
	// Run выполняет программу в каталоге dir и возвращает её вывод.
	// Аргументы передаются списком, без оболочки.
	Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: программы и аргументы задаёт сам генератор
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return out.Bytes(), fmt.Errorf("программа %s не найдена в PATH", name)
		}
		return out.Bytes(), fmt.Errorf("%s: %w", commandLine(name, args), err)
	}
	return out.Bytes(), nil
}

// commandLine — команда так, как её можно повторить в оболочке.
func commandLine(name string, args []string) string {
	parts := []string{name}
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t'\"$&|;<>()*?\\") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}
