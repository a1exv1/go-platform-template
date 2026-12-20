// Package gomod поднимает нижние границы в go.mod сервиса: версии модулей не
// сливаются как текст, а сравниваются; версия сервиса не понижается.
package gomod

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/semver"
)

type modFile struct {
	Require []struct{ Path, Version string }
	Tool    []struct{ Path string }
}

// Raise возвращает go.mod, в котором каждый модуль из requires не ниже
// указанной версии и есть все директивы tool. Работает без сети: меняется
// только текст go.mod (go mod edit); go.sum дополняет go mod tidy.
func Raise(ctx context.Context, current []byte, requires []feature.Module, tools []string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "go-platform-gomod-*")
	if err != nil {
		return nil, fmt.Errorf("временный каталог: %w", err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // временный каталог
	file := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(file, current, 0o600); err != nil {
		return nil, fmt.Errorf("временный go.mod: %w", err)
	}
	out, err := goModEdit(ctx, dir, "-json", file)
	if err != nil {
		return nil, err
	}
	var mod modFile
	if err := json.Unmarshal(out, &mod); err != nil {
		return nil, fmt.Errorf("разбор go.mod: %w", err)
	}
	have := map[string]string{}
	for _, r := range mod.Require {
		have[r.Path] = r.Version
	}
	haveTool := map[string]bool{}
	for _, t := range mod.Tool {
		haveTool[t.Path] = true
	}

	var args []string
	for _, m := range requires {
		if old, ok := have[m.Path]; ok {
			c, err := semver.Compare(old, m.Version)
			if err != nil {
				return nil, fmt.Errorf("go.mod: модуль %s: %w", m.Path, err)
			}
			if c >= 0 {
				continue
			}
		}
		args = append(args, "-require="+m.Path+"@"+m.Version)
	}
	for _, t := range tools {
		if !haveTool[t] {
			args = append(args, "-tool="+t)
		}
	}
	if len(args) == 0 {
		return current, nil
	}
	if _, err := goModEdit(ctx, dir, append(args, file)...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file) //nolint:gosec // G304: файл во временном каталоге, созданном выше
	if err != nil {
		return nil, fmt.Errorf("временный go.mod: %w", err)
	}
	return data, nil
}

func goModEdit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", append([]string{"mod", "edit"}, args...)...) //nolint:gosec // G204: аргументы собирает сам генератор
	cmd.Dir = dir
	// Рабочее пространство и флаги пользователя на правку текста go.mod не влияют.
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go mod edit: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}
