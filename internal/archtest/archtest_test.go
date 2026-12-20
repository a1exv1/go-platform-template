// Package archtest проверяет границы генератора: единственная внешняя
// зависимость — разборщик YAML; чистая генерация не запускает программ и не
// ходит в сеть; ядро не зависит от пакета команд.
package archtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

const module = "github.com/a1exv1/go-platform-template"

type pkg struct {
	ImportPath string
	Imports    []string
	Deps       []string
}

// goList выполняет go list один раз на все тесты пакета.
var goList = sync.OnceValues(func() (map[string]pkg, error) {
	cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Imports,Deps", module+"/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}
	pkgs := map[string]pkg{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list: %w", err)
		}
		pkgs[p.ImportPath] = p
	}
	return pkgs, nil
})

func mustPkg(t *testing.T, path string) pkg {
	t.Helper()
	pkgs, err := goList()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := pkgs[path]
	if !ok {
		// Иначе переименование пакета молча отключило бы проверку.
		t.Fatalf("пакет %s не найден: проверка не выполнена", path)
	}
	return p
}

func TestOnlyYAMLDependency(t *testing.T) {
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^(?:require )?\s*([a-z0-9.\-/]+\.[a-z0-9.\-/]+) v`).FindAllSubmatch(data, -1) {
		got = append(got, string(m[1]))
	}
	if !slices.Equal(got, []string{"go.yaml.in/yaml/v4"}) {
		t.Fatalf("зависимости модуля: %v; допустим только go.yaml.in/yaml/v4", got)
	}
}

// Чистая генерация не запускает программ и не открывает соединений.
func TestRenderIsPure(t *testing.T) {
	for _, name := range []string{"render", "feature", "yamlmerge", "stamp", "tree", "semver"} {
		p := mustPkg(t, module+"/internal/"+name)
		for _, forbidden := range []string{"os/exec", "net/http", "net"} {
			if slices.Contains(p.Deps, forbidden) {
				t.Errorf("internal/%s зависит от %s", name, forbidden)
			}
		}
	}
}

// Ядро не знает о командах; данные шаблона не содержат кода.
func TestLayering(t *testing.T) {
	pkgs, err := goList()
	if err != nil {
		t.Fatal(err)
	}
	cli := module + "/internal/cli"
	mustPkg(t, cli)
	for path, p := range pkgs {
		if !strings.HasPrefix(path, module+"/internal/") || path == cli {
			continue
		}
		if slices.Contains(p.Deps, cli) {
			t.Errorf("%s зависит от internal/cli", path)
		}
	}
	if deps := mustPkg(t, module+"/template").Imports; !slices.Equal(deps, []string{"embed"}) {
		t.Errorf("пакет данных шаблона импортирует %v; допустим только embed", deps)
	}
}

// Файлы шаблона встроены в генератор; файл, который git игнорирует, не
// попадёт в коммит, и генератор из чистой копии репозитория не соберёт сервис.
func TestTemplateFilesAreNotIgnored(t *testing.T) {
	cmd := exec.Command("git", "ls-files", "--others", "--ignored", "--exclude-standard", "--", "template", "internal")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Skip("не рабочая копия git:", err)
	}
	if ignored := strings.TrimSpace(string(out)); ignored != "" {
		t.Fatalf("git игнорирует файлы генератора (поправьте .gitignore):\n%s", ignored)
	}
}
