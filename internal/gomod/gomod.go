// Package gomod поднимает нижние границы в go.mod сервиса: версии модулей не
// сливаются как текст, а сравниваются; версия сервиса не понижается.
package gomod

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	goversion "go/version"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/semver"
)

type modFile struct {
	Go      string
	Require []struct {
		Path, Version string
		Indirect      bool
	}
	Tool []struct{ Path string }
}

// Raise возвращает go.mod, в котором каждый модуль из requires — прямая
// зависимость не ниже указанной версии и есть все директивы tool. Работает
// без сети: меняется только текст go.mod; go.sum дополняет go mod tidy.
//
// Новые модули попадают в блок прямых зависимостей, как их расставил бы
// go mod tidy в новом сервисе: иначе add и new давали бы разный go.mod.
//
// goVersion — нижняя граница директивы go; пустая строка её не трогает.
func Raise(ctx context.Context, current []byte, goVersion string, requires []feature.Module, tools []string) ([]byte, error) {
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
	type have struct {
		version  string
		indirect bool
	}
	existing := map[string]have{}
	for _, r := range mod.Require {
		existing[r.Path] = have{r.Version, r.Indirect}
	}
	haveTool := map[string]bool{}
	for _, t := range mod.Tool {
		haveTool[t.Path] = true
	}

	var args []string           // правки существующих строк
	var direct []feature.Module // строки для блока прямых зависимостей
	for _, m := range requires {
		old, ok := existing[m.Path]
		if !ok {
			direct = append(direct, m)
			continue
		}
		version, err := semver.Max(old.version, m.Version)
		if err != nil {
			return nil, fmt.Errorf("go.mod: модуль %s: %w", m.Path, err)
		}
		switch {
		case old.indirect:
			// Косвенная зависимость становится прямой: строка переезжает в блок прямых.
			args = append(args, "-droprequire="+m.Path)
			direct = append(direct, feature.Module{Path: m.Path, Version: version})
		case version != old.version:
			args = append(args, "-require="+m.Path+"@"+version)
		}
	}
	if goVersion != "" && (mod.Go == "" || goversion.Compare("go"+mod.Go, "go"+goVersion) < 0) {
		args = append(args, "-go="+goVersion)
	}
	for _, t := range tools {
		if !haveTool[t] {
			args = append(args, "-tool="+t)
		}
	}
	if len(args) == 0 && len(direct) == 0 {
		return current, nil
	}
	if len(args) > 0 {
		if _, err := goModEdit(ctx, dir, append(args, file)...); err != nil {
			return nil, err
		}
	}
	if len(direct) > 0 {
		data, err := os.ReadFile(file) //nolint:gosec // G304: файл во временном каталоге, созданном выше
		if err != nil {
			return nil, fmt.Errorf("временный go.mod: %w", err)
		}
		if err := os.WriteFile(file, insertDirect(data, direct), 0o600); err != nil { //nolint:gosec // G703: файл во временном каталоге, созданном выше
			return nil, fmt.Errorf("временный go.mod: %w", err)
		}
		// -fmt сортирует строки блока.
		if _, err := goModEdit(ctx, dir, "-fmt", file); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(file) //nolint:gosec // G304: файл во временном каталоге, созданном выше
	if err != nil {
		return nil, fmt.Errorf("временный go.mod: %w", err)
	}
	return data, nil
}

// insertDirect дописывает модули в первый блок require без косвенных
// зависимостей; если такого блока нет — создаёт его перед первой директивой
// require или в конце файла.
func insertDirect(data []byte, mods []feature.Module) []byte {
	var add bytes.Buffer
	for _, m := range mods {
		fmt.Fprintf(&add, "\t%s %s\n", m.Path, m.Version)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	firstRequire := -1
	for i := 0; i < len(lines); i++ {
		trimmed := bytes.TrimSpace(lines[i])
		if !bytes.HasPrefix(trimmed, []byte("require")) {
			continue
		}
		if firstRequire < 0 {
			firstRequire = i
		}
		if !bytes.Equal(trimmed, []byte("require (")) {
			continue
		}
		end, indirect := i+1, false
		for ; end < len(lines) && !bytes.Equal(bytes.TrimSpace(lines[end]), []byte(")")); end++ {
			indirect = indirect || bytes.Contains(lines[end], []byte("// indirect"))
		}
		if indirect || end == len(lines) {
			i = end
			continue
		}
		return join(lines[:end], add.Bytes(), lines[end:])
	}
	block := append(append([]byte("require (\n"), add.Bytes()...), []byte(")\n\n")...)
	if firstRequire < 0 {
		if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
			data = append(data, '\n')
		}
		return append(append(data, '\n'), bytes.TrimSuffix(block, []byte("\n"))...)
	}
	return join(lines[:firstRequire], block, lines[firstRequire:])
}

func join(before [][]byte, middle []byte, after [][]byte) []byte {
	var out bytes.Buffer
	for _, l := range before {
		out.Write(l)
	}
	out.Write(middle)
	for _, l := range after {
		out.Write(l)
	}
	return out.Bytes()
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

var goDirective = regexp.MustCompile(`(?m)^go\s+(\S+)\s*$`)

// GoVersion возвращает версию из директивы go файла go.mod или пустую строку.
func GoVersion(gomod []byte) string {
	if m := goDirective.FindSubmatch(gomod); m != nil {
		return string(m[1])
	}
	return ""
}
