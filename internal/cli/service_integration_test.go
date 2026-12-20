//go:build integration

package cli

// Проверки раздела 8 дизайна, которым нужны сеть и docker: сгенерированные
// сервисы проходят задачи общего CI. Запуск: task test-integration.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	templatedata "github.com/a1exv1/go-platform-template/template"

	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/stamp"
)

// ciTasks — задачи общего CI, которые проходит каждое сгенерированное дерево.
var ciTasks = []string{"lint", "test", "test-integration", "tidy-check", "generate-check", "arch-lint", "proto-lint", "vuln"}

// sharedAcrossFeatures — модули, которые приходят в сервис и без возможности,
// объявившей их: транзитивно через другие модули.
var sharedAcrossFeatures = []string{
	"google.golang.org/protobuf", // нужен экспортёрам OTLP и testcontainers
}

// newService создаёт сервис настоящим генератором, с сетью, и фиксирует его в git.
func newService(t *testing.T, name string, features ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "мой сервис", name)
	args := []string{"new", dir, "--module", "github.com/example/" + name}
	if len(features) > 0 {
		args = append(args, "--with", strings.Join(features, ","))
	}
	var out bytes.Buffer
	for attempt := 1; ; attempt++ {
		out.Reset()
		code := Main(args, &out, &out)
		if code == 0 {
			break
		}
		if attempt == cloneAttempts || !cloneFailed(out.String()) {
			t.Fatalf("new: код %d\n%s", code, out.String())
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	command(t, dir, nil, "git", args...)
}

// Каталог клонов Task общий для машины; его может удалить чужой процесс task
// (соседний сеанс, другой репозиторий) посреди запуска. Такой сбой не про
// генератор — запуск повторяется.
const cloneAttempts = 4

var cloneFailures = []string{"failed to clone repository", "task-git-repos"}

func cloneFailed(out string) bool {
	for _, f := range cloneFailures {
		if strings.Contains(out, f) {
			return true
		}
	}
	return false
}

func command(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	for attempt := 1; ; attempt++ {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return string(out)
		}
		if attempt == cloneAttempts || !cloneFailed(string(out)) {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		time.Sleep(time.Duration(attempt) * time.Second)
	}
}

func TestGeneratedServicesPassSharedCI(t *testing.T) {
	// Инструменты общего CI ставятся один раз на все деревья.
	tools := filepath.Join(t.TempDir(), "tools")
	combos := []struct {
		name     string
		features []string
	}{
		{"full", []string{"otel", "http", "connect", "postgres"}},
		{"base", nil},
		{"otel", []string{"otel"}},
		{"http", []string{"http"}},
		{"connect", []string{"http", "connect"}},
		{"postgres", []string{"postgres"}},
	}
	set, err := feature.Load(templatedata.FS)
	if err != nil {
		t.Fatal(err)
	}
	// Деревья идут по очереди: Task клонирует удалённые Taskfile в общий для
	// машины каталог и удаляет его после запуска — параллельные процессы task
	// портят его друг другу, и ни --remote-cache-dir, ни --offline этого не
	// меняют.
	for _, c := range combos {
		t.Run(c.name, func(t *testing.T) {
			dir := newService(t, "svc"+c.name, c.features...)
			for _, task := range ciTasks {
				command(t, dir, []string{"PLATFORM_CI_TOOLS_DIR=" + tools}, "task", "--trusted-hosts", "github.com", task)
			}
			// Задачи не оставили изменений в отслеживаемых файлах.
			if out := command(t, dir, nil, "git", "status", "--porcelain"); strings.TrimSpace(out) != "" {
				t.Errorf("после задач CI дерево изменилось:\n%s", out)
			}
			assertNoForeignModules(t, dir, set, c.features)
			env := []string{"PLATFORM_CI_TOOLS_DIR=" + tools}
			// Правила платформы из .golangci.platform.yml действуют: пакет вне
			// стандартной библиотеки в domain роняет lint.
			assertLintRejects(t, dir, env, "internal/domain/forbidden.go",
				"package domain\n\nimport \"github.com/a1exv1/go-platform-core/lifecycle\"\n\nvar _ = lifecycle.NotifyContext\n", "depguard")
			if slices.Contains(c.features, "postgres") {
				assertLintRejects(t, dir, env, "internal/app/forbidden.go",
					"package app\n\nimport pg \"github.com/a1exv1/go-platform-pg\"\n\nvar _ = pg.New\n", "use case не знает о PostgreSQL")
			}
			if slices.Contains(c.features, "postgres") {
				out := command(t, dir, []string{"PLATFORM_CI_TOOLS_DIR=" + tools}, ".bin/platform-ci", "tool", "run", "tern", "--", "version")
				if !strings.Contains(out, "tern v") {
					t.Errorf("tern из манифеста платформы: %s", out)
				}
			}
		})
	}
}

// assertLintRejects: файл с запрещённым импортом роняет task lint, и вывод
// называет правило. Файл после проверки удаляется.
func assertLintRejects(t *testing.T, dir string, env []string, rel, content, want string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path) //nolint:errcheck // временный файл теста
	var out []byte
	var err error
	for attempt := 1; attempt <= cloneAttempts; attempt++ {
		cmd := exec.Command("task", "--trusted-hosts", "github.com", "lint")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		if out, err = cmd.CombinedOutput(); !cloneFailed(string(out)) {
			break
		}
	}
	if err == nil {
		t.Errorf("lint пропустил запрещённый импорт в %s", rel)
		return
	}
	if !strings.Contains(string(out), want) {
		t.Errorf("lint упал на %s, но не назвал %q:\n%s", rel, want, out)
	}
}

// assertNoForeignModules: в графе модулей сервиса нет модулей возможностей,
// которых в нём нет.
func assertNoForeignModules(t *testing.T, dir string, set *feature.Set, selected []string) {
	t.Helper()
	have := map[string]bool{}
	for _, name := range append([]string{stamp.Base}, selected...) {
		f, _ := set.Get(name)
		for _, m := range f.Modules {
			have[m.Path] = true
		}
	}
	graph := map[string]bool{}
	for _, line := range strings.Split(command(t, dir, nil, "go", "list", "-m", "all"), "\n") {
		if mod, _, _ := strings.Cut(line, " "); mod != "" {
			graph[mod] = true
		}
	}
	for _, name := range set.Names() {
		if name == stamp.Base || slices.Contains(selected, name) {
			continue
		}
		f, _ := set.Get(name)
		for _, m := range f.Modules {
			if have[m.Path] || slices.Contains(sharedAcrossFeatures, m.Path) {
				continue
			}
			if graph[m.Path] {
				t.Errorf("в графе модулей есть %s возможности %s, которой нет в сервисе", m.Path, name)
			}
		}
	}
}

// Собранный сервис отвечает на пробы и запросы и по SIGTERM останавливает
// публичный сервер раньше debug-сервера.
func TestGeneratedServiceRuns(t *testing.T) {
	dir := newService(t, "runner", "http")
	bin := filepath.Join(t.TempDir(), "runner")
	command(t, dir, nil, "go", "build", "-o", bin, "./cmd/runner")

	// Запуск сразу после new, без окружения: первая строка называет переменную.
	bare := exec.Command(bin)
	bare.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := bare.CombinedOutput()
	if err == nil {
		t.Fatalf("сервис без SERVICE_NAME запустился:\n%s", out)
	}
	first, _, _ := strings.Cut(string(out), "\n")
	if !strings.Contains(first, `err="config: Service (env SERVICE_NAME): buildinfo: Name is required"`) {
		t.Fatalf("ошибка без SERVICE_NAME не объясняет причину:\n%s", out)
	}

	httpAddr, debugAddr := freeAddr(t), freeAddr(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "SERVICE_NAME=runner", "HTTP_ADDR="+httpAddr, "DEBUG_ADDR="+debugAddr, "LOG_LEVEL=debug")
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill() //nolint:errcheck // процесс уже завершён при успехе

	waitOK(t, "http://"+debugAddr+"/readyz", &logs)
	if body := httpGet(t, "http://"+httpAddr+"/ping"); body != "pong\n" {
		t.Errorf("GET /ping: %q", body)
	}
	if body := httpGet(t, "http://"+debugAddr+"/livez"); !strings.Contains(body, "ok") {
		t.Errorf("GET /livez: %q", body)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("сервис завершился с ошибкой: %v\n%s", err, logs.String())
	}
	stopHTTP, stopDebug := -1, -1
	sc := bufio.NewScanner(&logs)
	for n := 0; sc.Scan(); n++ {
		line := sc.Text()
		if !strings.Contains(line, "stop") {
			continue
		}
		if strings.Contains(line, `"http"`) && stopHTTP < 0 {
			stopHTTP = n
		}
		if strings.Contains(line, `"debug"`) && stopDebug < 0 {
			stopDebug = n
		}
	}
	if stopHTTP < 0 || stopDebug < 0 || stopHTTP > stopDebug {
		t.Errorf("порядок остановки: http на строке %d, debug на строке %d\n%s", stopHTTP, stopDebug, logs.String())
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close() //nolint:errcheck // порт нужен только как номер
	return l.Addr().String()
}

func waitOK(t *testing.T, url string, logs fmt.Stringer) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:noctx // короткий опрос локального сервиса в тесте
		if err == nil {
			resp.Body.Close() //nolint:errcheck // тело не нужно
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s не ответил 200 за 30 секунд\n%s", url, logs)
}

func httpGet(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx // локальный сервис в тесте
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // чтение уже завершено
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", url, fmt.Sprint(resp.StatusCode))
	}
	return string(body)
}
