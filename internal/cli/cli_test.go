package cli

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	templatedata "github.com/a1exv1/go-platform-template/template"

	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
	"github.com/a1exv1/go-platform-template/internal/version"
)

// tool — генератор в тесте: настоящий шаблон или фикстура, вывод в буфер.
type tool struct {
	strict bool // не добавлять --allow-dirty
	t      *testing.T
	app    *app
	out    bytes.Buffer
}

func realTool(t *testing.T) *tool {
	t.Helper()
	tl := &tool{t: t}
	tl.app = &app{stdout: &tl.out, stderr: &tl.out, fsys: templatedata.FS, version: version.Version, run: execRunner{}, other: renderOther}
	return tl
}

// fixtureFS читает шаблон-фикстуру в память, чтобы тест мог его менять.
func fixtureFS(t *testing.T, name string) fstest.MapFS {
	t.Helper()
	root := filepath.Join("testdata", name)
	m := fstest.MapFS{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		m[filepath.ToSlash(rel)] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const (
	fixtureV1 = "v0.1.0"
	fixtureV2 = "v0.2.0"
)

// fixtureTool — генератор версии ver на шаблоне fsys. Чистую генерацию другой
// версии он получает от генератора фикстуры v1, как upgrade — от go run …@V.
func fixtureTool(t *testing.T, fsys fs.FS, ver string) *tool {
	t.Helper()
	tl := &tool{t: t}
	tl.app = &app{stdout: &tl.out, stderr: &tl.out, fsys: fsys, version: ver, run: execRunner{}}
	tl.app.other = func(_ context.Context, _ *app, v string, stampData []byte) (string, func(), error) {
		if v != fixtureV1 {
			t.Fatalf("запрошена генерация версии %s, в тесте есть только %s", v, fixtureV1)
		}
		st, err := stamp.Parse(stampData)
		if err != nil {
			return "", nil, err
		}
		res, err := render.Render(fixtureFS(t, "template-v1"), v, render.SpecOf(st))
		if err != nil {
			return "", nil, err
		}
		dir := filepath.Join(t.TempDir(), "base tree")
		if err := res.Tree.WriteTo(dir); err != nil {
			return "", nil, err
		}
		if err := writeOwners(ownersFile(dir), res.Tree); err != nil {
			return "", nil, err
		}
		return dir, func() {}, nil
	}
	return tl
}

// run выполняет команду и возвращает код выхода; вывод остаётся в tl.out.
// Командам, меняющим сервис, в каталоге без git добавляется --allow-dirty:
// большинству тестов репозиторий не нужен; отказ вне git проверяет свой тест.
func (tl *tool) run(args ...string) int {
	tl.out.Reset()
	if !tl.strict && len(args) > 0 && slices.Contains([]string{"add", "upgrade", "detach"}, args[0]) {
		if i := slices.Index(args, "--dir"); i >= 0 && i+1 < len(args) {
			if _, err := os.Stat(filepath.Join(args[i+1], ".git")); err != nil {
				args = append(slices.Clone(args), "--allow-dirty")
			}
		}
	}
	return tl.app.main(tl.t.Context(), args)
}

// ok выполняет команду и требует код 0.
func (tl *tool) ok(args ...string) string {
	tl.t.Helper()
	if code := tl.run(args...); code != 0 {
		tl.t.Fatalf("go-platform %s: код %d\n%s", strings.Join(args, " "), code, tl.out.String())
	}
	return tl.out.String()
}

// fails выполняет команду, требует код want и слова в выводе.
func (tl *tool) fails(want int, words []string, args ...string) {
	tl.t.Helper()
	if code := tl.run(args...); code != want {
		tl.t.Fatalf("go-platform %s: код %d, нужен %d\n%s", strings.Join(args, " "), code, want, tl.out.String())
	}
	for _, w := range words {
		if !strings.Contains(tl.out.String(), w) {
			tl.t.Errorf("go-platform %s: в выводе нет %q:\n%s", strings.Join(args, " "), w, tl.out.String())
		}
	}
}

// svcDir — каталог сервиса с пробелом и не-ASCII в пути.
func svcDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "мой сервис", "orders")
}

func newOffline(t *testing.T, tl *tool, features ...string) string {
	t.Helper()
	dir := svcDir(t)
	args := []string{"new", dir, "--module", "github.com/example/orders", "--offline", "--no-git"}
	if len(features) > 0 {
		args = append(args, "--with", strings.Join(features, ","))
	}
	tl.ok(args...)
	return dir
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, dir, rel, data string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func edit(t *testing.T, dir, rel, old, repl string) {
	t.Helper()
	s := readFile(t, dir, rel)
	if !strings.Contains(s, old) {
		t.Fatalf("в %s нет %q", rel, old)
	}
	writeFile(t, dir, rel, strings.Replace(s, old, repl, 1))
}

// snapshot читает все файлы каталога: путь → содержимое.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertSameTree(t *testing.T, got, want map[string]string) {
	t.Helper()
	paths := map[string]bool{}
	for p := range got {
		paths[p] = true
	}
	for p := range want {
		paths[p] = true
	}
	list := make([]string, 0, len(paths))
	for p := range paths {
		list = append(list, p)
	}
	slices.Sort(list)
	for _, p := range list {
		g, inGot := got[p]
		w, inWant := want[p]
		switch {
		case !inGot:
			t.Errorf("нет файла %s", p)
		case !inWant:
			t.Errorf("лишний файл %s", p)
		case g != w:
			t.Errorf("файл %s отличается:\n--- получено\n%s\n--- нужно\n%s", p, g, w)
		}
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// ---------- new, features, version, render

func TestUsage(t *testing.T) {
	tl := realTool(t)
	tl.fails(exitUsage, []string{"Команды:"})
	tl.fails(exitUsage, []string{`нет команды "deploy"`}, "deploy")
	tl.fails(exitUsage, []string{"--module"}, "new", "x")
	tl.fails(exitUsage, []string{"нет флага -colour"}, "new", "x", "--colour", "red")
	tl.fails(exitUsage, []string{"каталог"}, "new", "--module", "m.io/x")
	if out := tl.ok("help"); !strings.Contains(out, "upgrade") {
		t.Fatalf("справка:\n%s", out)
	}
	if out := tl.ok("version"); strings.TrimSpace(out) != version.Version {
		t.Fatalf("version: %q", out)
	}
}

func TestNewOffline(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl, "http", "postgres")
	if out := tl.out.String(); !strings.Contains(out, "go mod tidy") || !strings.Contains(out, "http, postgres") {
		t.Fatalf("вывод new:\n%s", out)
	}
	st, err := stamp.Parse([]byte(readFile(t, dir, stamp.File)))
	if err != nil {
		t.Fatal(err)
	}
	if st.Name != "orders" || !slices.Equal(st.Names(), []string{"http", "postgres"}) {
		t.Fatalf("штамп: %+v", st)
	}
	readFile(t, dir, "cmd/orders/main.go")
	if got := readFile(t, dir, "go.mod"); !strings.Contains(got, "go-platform-pg") || strings.Contains(got, "otelx") {
		t.Fatalf("go.mod:\n%s", got)
	}
	// Рядом с сервисом не осталось временных каталогов.
	entries, _ := os.ReadDir(filepath.Dir(dir))
	if len(entries) != 1 {
		t.Fatalf("рядом с сервисом лишнее: %v", entries)
	}
}

func TestNewRefusals(t *testing.T) {
	tl := realTool(t)
	dir := svcDir(t)
	writeFile(t, dir, "notes.txt", "мои заметки")
	tl.fails(exitFail, []string{"не пуст"}, "new", dir, "--module", "m.io/x", "--offline")
	if got := snapshot(t, dir); len(got) != 1 {
		t.Fatalf("каталог изменён: %v", got)
	}
	empty := svcDir(t)
	tl.fails(exitFail, []string{"connect", "http", "--with"}, "new", empty, "--module", "m.io/x", "--with", "connect", "--offline")
	tl.fails(exitFail, []string{"kafka"}, "new", empty, "--module", "m.io/x", "--with", "kafka", "--offline")
	tl.fails(exitFail, []string{"имя сервиса"}, "new", empty, "--module", "m.io/My_Service", "--offline")
	tl.fails(exitFail, []string{"CI"}, "new", empty, "--module", "m.io/x", "--ci", "jenkins", "--offline")
	if _, err := os.Stat(empty); err == nil {
		t.Fatal("после отказа каталог создан")
	}
	// Пустой существующий каталог годится; имя берётся из флага.
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	tl.ok("new", empty, "--module", "m.io/group/Repo", "--name", "billing", "--ci", "gitlab", "--offline")
	readFile(t, empty, "cmd/billing/main.go")
	readFile(t, empty, ".gitlab-ci.yml")
	if _, err := os.Stat(filepath.Join(empty, ".github")); err == nil {
		t.Fatal("в сервисе gitlab есть .github")
	}
}

func TestDefaultName(t *testing.T) {
	for module, want := range map[string]string{
		"github.com/acme/orders":    "orders",
		"github.com/acme/orders/v2": "orders",
		"orders":                    "orders",
	} {
		if got := defaultName(module); got != want {
			t.Errorf("defaultName(%q) = %q, нужно %q", module, got, want)
		}
	}
}

func TestFeaturesList(t *testing.T) {
	tl := realTool(t)
	out := tl.ok("features", "--dir", t.TempDir())
	for _, w := range []string{"base", "всегда", "connect", "http", "postgres", "otel"} {
		if !strings.Contains(out, w) {
			t.Errorf("нет %q:\n%s", w, out)
		}
	}
	dir := newOffline(t, tl, "http")
	tl.ok("detach", "http", "--dir", dir)
	out = tl.ok("features", "--dir", dir)
	if !strings.Contains(out, "В СЕРВИСЕ") || !strings.Contains(out, "отсоединена") {
		t.Fatalf("состояние:\n%s", out)
	}
}

// render — контракт между версиями: дерево равно результату new.
func TestRenderMatchesNew(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl, "http", "connect")
	out := filepath.Join(t.TempDir(), "out dir")
	tl.ok("render", "--stamp", filepath.Join(dir, stamp.File), "--out", out)
	assertSameTree(t, snapshot(t, out), snapshot(t, dir))

	other := fixtureTool(t, fixtureFS(t, "template-v2"), fixtureV2)
	other.fails(exitFail, []string{version.Version, fixtureV2}, "render", "--stamp", filepath.Join(dir, stamp.File), "--out", filepath.Join(t.TempDir(), "x"))
	tl.fails(exitUsage, []string{"--stamp"}, "render", "--out", out)
}

// ---------- check, detach

func TestCheck(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl, "postgres")
	if out := tl.ok("check", "--dir", dir); !strings.Contains(out, "не изменены") {
		t.Fatalf("check:\n%s", out)
	}
	// Файлы автора и merge check не волнуют.
	edit(t, dir, "internal/bootstrap/feature_postgres.go", "pg.New(", "pg.New( /* моё */ ")
	writeFile(t, dir, "internal/app/orders.go", "package app\n")
	tl.ok("check", "--dir", dir)

	edit(t, dir, "internal/bootstrap/features_gen.go", "DO NOT EDIT", "edited")
	if err := os.Remove(filepath.Join(dir, "Taskfile.platform.yml")); err != nil {
		t.Fatal(err)
	}
	tl.fails(exitFail, []string{"internal/bootstrap/features_gen.go — изменён", "Taskfile.platform.yml — удалён"}, "check", "--dir", dir)

	tl.fails(exitFail, []string{stamp.File, "не сервис"}, "check", "--dir", t.TempDir())
	writeFile(t, dir, stamp.File, "template: v0.1.0\nmodule: m\nname: n\nci: github\nfeatures:\n  - name: http\n  - name: http\n")
	tl.fails(exitFail, []string{"http", "дважды"}, "check", "--dir", dir)
}

func TestDetach(t *testing.T) {
	tl := fixtureTool(t, fixtureFS(t, "template-v1"), fixtureV1)
	dir := newOffline(t, tl, "sample")
	before := snapshot(t, dir)
	tl.ok("detach", "sample", "--dir", dir)
	st, err := stamp.Parse([]byte(readFile(t, dir, stamp.File)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Detached(), []string{"sample"}) {
		t.Fatalf("штамп: %+v", st)
	}
	if _, ok := st.PlatformFiles["sample_gen.go"]; ok {
		t.Fatal("хеш файла отсоединённой возможности остался")
	}
	if _, ok := st.PlatformFiles["infra.go"]; !ok {
		t.Fatal("хеш чужого файла платформы пропал")
	}
	// Кроме штампа ничего не изменилось; правка замороженного файла check не волнует.
	after := snapshot(t, dir)
	delete(before, stamp.File)
	delete(after, stamp.File)
	assertSameTree(t, after, before)
	edit(t, dir, "sample_gen.go", "sample:", "мой sample:")
	tl.ok("check", "--dir", dir)

	tl.fails(exitFail, []string{"уже отсоединена"}, "detach", "sample", "--dir", dir)
	tl.fails(exitFail, []string{"нет"}, "detach", "legacy", "--dir", dir)
	tl.fails(exitFail, []string{"base"}, "detach", "base", "--dir", dir)
	tl.fails(exitUsage, []string{"имя"}, "detach", "--dir", dir)
}

// ---------- add

// Инвариант раздела 6 дизайна: new с F, затем add X — то же, что new с F и X.
func TestAddEqualsNew(t *testing.T) {
	cases := []struct {
		name  string
		start []string
		steps [][]string // аргументы add по шагам
		want  []string
	}{
		{"otel", nil, [][]string{{"otel"}}, []string{"otel"}},
		{"http", nil, [][]string{{"http"}}, []string{"http"}},
		{"postgres", nil, [][]string{{"postgres"}}, []string{"postgres"}},
		{"connect", []string{"http"}, [][]string{{"connect"}}, []string{"http", "connect"}},
		{"connect с требуемым", nil, [][]string{{"connect", "--with-requires"}}, []string{"http", "connect"}},
		{"две сразу", []string{"otel"}, [][]string{{"postgres", "http"}}, []string{"otel", "http", "postgres"}},
		{"по одной до полного набора", nil, [][]string{{"http"}, {"postgres"}, {"connect"}, {"otel"}}, []string{"otel", "http", "connect", "postgres"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tl := realTool(t)
			dir := newOffline(t, tl, c.start...)
			for _, step := range c.steps {
				tl.ok(append(append([]string{"add"}, step...), "--dir", dir, "--offline")...)
			}
			assertSameTree(t, snapshot(t, dir), snapshot(t, newOffline(t, tl, c.want...)))
			tl.ok("check", "--dir", dir)
		})
	}
}

func TestAddKeepsAuthorEdits(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl, "http")
	edit(t, dir, "internal/bootstrap/bootstrap.go", "return nil\n}", "in.HTTP.Handle(\"GET /orders\", nil)\n\treturn nil\n}")
	edit(t, dir, "Taskfile.yml", "tasks: {}", "tasks:\n  mine:\n    cmds: [echo mine]")
	edit(t, dir, "Taskfile.yml", "?ref=v0.8.1", "?ref=v0.9.0")
	writeFile(t, dir, "internal/app/orders.go", "package app\n")
	gitInit(t, dir)

	out := tl.ok("add", "postgres", "--dir", dir, "--offline")
	if !strings.Contains(out, "создано: internal/bootstrap/feature_postgres.go") || !strings.Contains(out, "изменено: internal/bootstrap/features_gen.go") {
		t.Fatalf("вывод add:\n%s", out)
	}
	if got := readFile(t, dir, "internal/bootstrap/bootstrap.go"); !strings.Contains(got, "GET /orders") {
		t.Fatal("правка автора в bootstrap.go потеряна")
	}
	if got := readFile(t, dir, "Taskfile.yml"); !strings.Contains(got, "mine") || !strings.Contains(got, "go.yml?ref=v0.9.0") {
		t.Fatalf("Taskfile.yml:\n%s", got)
	}
	if got := readFile(t, dir, "internal/bootstrap/features_gen.go"); !strings.Contains(got, "addPostgres") {
		t.Fatal("возможность не подключена")
	}
	readFile(t, dir, "internal/app/orders.go")
	tl.ok("check", "--dir", dir)
}

func TestAddRefusals(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl, "http")
	before := snapshot(t, dir)
	tl.fails(exitFail, []string{"уже есть"}, "add", "http", "--dir", dir, "--offline")
	tl.fails(exitFail, []string{"kafka"}, "add", "kafka", "--dir", dir, "--offline")
	tl.fails(exitFail, []string{"base"}, "add", "base", "--dir", dir, "--offline")
	tl.fails(exitUsage, []string{"имя возможности"}, "add", "--dir", dir)
	tl.fails(exitFail, []string{"не сервис"}, "add", "otel", "--dir", t.TempDir())

	bare := newOffline(t, tl)
	tl.fails(exitFail, []string{"не хватает", "http", "--with-requires"}, "add", "connect", "--dir", bare, "--offline")

	// Генератор другой версии не добавляет возможности.
	other := fixtureTool(t, fixtureFS(t, "template-v2"), fixtureV2)
	other.fails(exitFail, []string{version.Version, fixtureV2, "go run", "upgrade"}, "add", "sample", "--dir", dir, "--offline")

	// Файл автора на месте файла шаблона — отказ до записи.
	writeFile(t, dir, "migrations/migrations.go", "package migrations // моё\n")
	tl.fails(exitFail, []string{"migrations/migrations.go", "уже есть"}, "add", "postgres", "--dir", dir, "--offline")
	if err := os.Remove(filepath.Join(dir, "migrations", "migrations.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "migrations")); err != nil {
		t.Fatal(err)
	}
	assertSameTree(t, snapshot(t, dir), before)
}

// В рабочей копии git с изменениями add отказывает: правки автора не смешиваются со слиянием.
func TestAddRequiresCleanGit(t *testing.T) {
	tl := realTool(t)
	dir := newOffline(t, tl)
	gitInit(t, dir)
	writeFile(t, dir, "internal/app/wip.go", "package app\n")
	before := snapshot(t, dir)
	tl.fails(exitFail, []string{"незакоммиченные", "--allow-dirty"}, "add", "otel", "--dir", dir, "--offline")
	assertSameTree(t, snapshot(t, dir), before)
	tl.ok("add", "otel", "--dir", dir, "--offline", "--allow-dirty")
	readFile(t, dir, "internal/bootstrap/feature_otel.go")
}

// ---------- upgrade (шаблоны-фикстуры v1 и v2)

func v1Tool(t *testing.T) *tool { return fixtureTool(t, fixtureFS(t, "template-v1"), fixtureV1) }
func v2Tool(t *testing.T) *tool { return fixtureTool(t, fixtureFS(t, "template-v2"), fixtureV2) }

// Расширяемость: возможность, которой нет в настоящем шаблоне, подключается
// данными шаблона, без правки кода генератора.
func TestFixtureFeatureNeedsNoCode(t *testing.T) {
	tl := v1Tool(t)
	dir := newOffline(t, tl, "sample")
	if got := readFile(t, dir, "features_gen.go"); !strings.Contains(got, "// features: base sample") || !strings.Contains(got, "var _ = addSample") {
		t.Fatalf("features_gen.go:\n%s", got)
	}
	if got := readFile(t, dir, "Taskfile.platform.yml"); !strings.Contains(got, "sample:") || !strings.Contains(got, "generate:") {
		t.Fatalf("Taskfile.platform.yml:\n%s", got)
	}
	if got := readFile(t, dir, "go.mod"); !strings.Contains(got, "example.com/sample v0.1.0") {
		t.Fatalf("go.mod:\n%s", got)
	}
	tl.ok("check", "--dir", dir)
}

// Нетронутый сервис обновляется без конфликтов и становится равен new новой версии.
func TestUpgradeUntouched(t *testing.T) {
	dir := newOffline(t, v1Tool(t), "sample")
	gitInit(t, dir)
	tl := v2Tool(t)
	out := tl.ok("upgrade", "--dir", dir, "--offline")
	for _, w := range []string{"v0.1.0 → v0.2.0", "создано: added.go", "удалено: old.go", "изменено: infra.go"} {
		if !strings.Contains(out, w) {
			t.Errorf("в выводе нет %q:\n%s", w, out)
		}
	}
	assertSameTree(t, snapshot(t, dir), snapshot(t, newOffline(t, tl, "sample")))
	tl.ok("check", "--dir", dir)
	if out := tl.ok("upgrade", "--dir", dir, "--offline"); !strings.Contains(out, "уже на версии") {
		t.Fatalf("повторный upgrade:\n%s", out)
	}
}

// Сервис после Renovate: закрепление общего CI и версии модулей выше шаблона.
// Обновление их не понижает и не даёт конфликтов; правки автора сохраняются.
func TestUpgradeKeepsBoundsAndEdits(t *testing.T) {
	dir := newOffline(t, v1Tool(t), "sample")
	edit(t, dir, "Taskfile.yml", "?ref=v0.6.0", "?ref=v0.9.0")
	edit(t, dir, "Taskfile.yml", "tasks: {}", "tasks:\n  mine: {cmd: echo mine}")
	edit(t, dir, "go.mod", "example.com/core v1.0.0", "example.com/core v1.5.0")
	edit(t, dir, "go.mod", "example.com/sample v0.1.0", "example.com/sample v0.1.0\n\texample.com/own v0.3.0")
	edit(t, dir, "feature_base.go", "// addBase — база.", "// addBase — база сервиса заказов.")
	edit(t, dir, "cmd/orders/main.go", "func main() {}", "func main() { run() }")
	gitInit(t, dir)

	v2Tool(t).ok("upgrade", "--dir", dir, "--offline")
	if got := readFile(t, dir, "Taskfile.yml"); !strings.Contains(got, "?ref=v0.9.0") || !strings.Contains(got, "mine") {
		t.Fatalf("Taskfile.yml:\n%s", got)
	}
	gomod := readFile(t, dir, "go.mod")
	for _, w := range []string{"example.com/core v1.5.0", "example.com/sample v0.2.0", "example.com/own v0.3.0"} {
		if !strings.Contains(gomod, w) {
			t.Errorf("в go.mod нет %q:\n%s", w, gomod)
		}
	}
	if got := readFile(t, dir, "feature_base.go"); !strings.Contains(got, "сервиса заказов") || !strings.Contains(got, "health()") {
		t.Fatalf("feature_base.go:\n%s", got)
	}
	if got := readFile(t, dir, "cmd/orders/main.go"); !strings.Contains(got, "run()") {
		t.Fatal("файл автора перезаписан")
	}
}

// Закрепление ниже нового шаблона поднимается до него.
func TestUpgradeRaisesLowPin(t *testing.T) {
	dir := newOffline(t, v1Tool(t))
	edit(t, dir, "Taskfile.yml", "?ref=v0.6.0", "?ref=v0.6.5")
	v2Tool(t).ok("upgrade", "--dir", dir, "--offline")
	if got := readFile(t, dir, "Taskfile.yml"); !strings.Contains(got, "?ref=v0.7.0") {
		t.Fatalf("Taskfile.yml:\n%s", got)
	}
}

// Конфликт слияния — результат, а не ошибка: файл с маркерами записан, код 1,
// штамп уже новой версии.
func TestUpgradeConflict(t *testing.T) {
	dir := newOffline(t, v1Tool(t))
	edit(t, dir, "feature_base.go", "\tstart()\n}", "\tstart()\n\tmine()\n}")
	edit(t, dir, "old.go", "уйдёт", "нужен автору и")
	tl := v2Tool(t)
	tl.fails(exitFail, []string{"Разберите руками", "feature_base.go", "old.go", "файл оставлен"}, "upgrade", "--dir", dir, "--offline")
	got := readFile(t, dir, "feature_base.go")
	for _, w := range []string{"<<<<<<< сервис", "mine()", "health()", ">>>>>>> шаблон v0.2.0"} {
		if !strings.Contains(got, w) {
			t.Errorf("в feature_base.go нет %q:\n%s", w, got)
		}
	}
	readFile(t, dir, "old.go")
	if got := readFile(t, dir, stamp.File); !strings.Contains(got, "template: v0.2.0") {
		t.Fatalf("штамп:\n%s", got)
	}
}

func TestUpgradeRename(t *testing.T) {
	dir := newOffline(t, v1Tool(t), "legacy")
	tl := v2Tool(t)
	tl.ok("upgrade", "--dir", dir, "--offline")
	st, err := stamp.Parse([]byte(readFile(t, dir, stamp.File)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Names(), []string{"modern"}) {
		t.Fatalf("штамп: %v", st.Names())
	}
	readFile(t, dir, "feature_modern.go")
	if _, err := os.Stat(filepath.Join(dir, "feature_legacy.go")); err == nil {
		t.Fatal("файл старой возможности остался")
	}
	assertSameTree(t, snapshot(t, dir), snapshot(t, newOffline(t, tl, "modern")))
}

// Отсоединённая возможность при обновлении заморожена: файлы и версия модуля.
func TestUpgradeDetached(t *testing.T) {
	v1 := v1Tool(t)
	dir := newOffline(t, v1, "sample")
	edit(t, dir, "go.mod", "example.com/core v1.0.0", "example.com/core v1.0.0 // тронут: не заменять целиком")
	v1.ok("detach", "sample", "--dir", dir)
	edit(t, dir, "sample_gen.go", "sample:", "мой sample:")
	tl := v2Tool(t)
	tl.ok("upgrade", "--dir", dir, "--offline")
	if got := readFile(t, dir, "sample_gen.go"); !strings.Contains(got, "мой sample: v0.1.0") {
		t.Fatalf("замороженный файл изменён:\n%s", got)
	}
	gomod := readFile(t, dir, "go.mod")
	if !strings.Contains(gomod, "example.com/sample v0.1.0") || !strings.Contains(gomod, "example.com/core v1.1.0") {
		t.Fatalf("go.mod:\n%s", gomod)
	}
	// Поле и вызов возможности остаются.
	if got := readFile(t, dir, "features_gen.go"); !strings.Contains(got, "addSample") {
		t.Fatal("отсоединённая возможность выпала из списка")
	}
	tl.ok("check", "--dir", dir)
}

// Файл отсоединённой возможности, которого в новом шаблоне больше нет, остаётся.
func TestUpgradeKeepsRemovedFileOfDetached(t *testing.T) {
	v1 := v1Tool(t)
	dir := newOffline(t, v1, "sample")
	v1.ok("detach", "sample", "--dir", dir)
	fsys := fixtureFS(t, "template-v2")
	delete(fsys, "features/sample/files/feature_sample.go.tmpl")
	y := strings.Replace(string(fsys["features/sample/feature.yaml"].Data), "  - {path: feature_sample.go, owner: merge}\n", "", 1)
	fsys["features/sample/feature.yaml"] = &fstest.MapFile{Data: []byte(y)}
	out := fixtureTool(t, fsys, fixtureV2).ok("upgrade", "--dir", dir, "--offline")
	if strings.Contains(out, "feature_sample.go") {
		t.Fatalf("upgrade тронул файл отсоединённой возможности:\n%s", out)
	}
	readFile(t, dir, "feature_sample.go")
}

// Отсоединённая и переименованная возможность: старые файлы остаются, новые не создаются.
func TestUpgradeDetachedRenamed(t *testing.T) {
	v1 := v1Tool(t)
	dir := newOffline(t, v1, "legacy")
	v1.ok("detach", "legacy", "--dir", dir)
	v2Tool(t).ok("upgrade", "--dir", dir, "--offline")
	readFile(t, dir, "feature_legacy.go")
	if _, err := os.Stat(filepath.Join(dir, "feature_modern.go")); err == nil {
		t.Fatal("создан файл отсоединённой возможности")
	}
	st, err := stamp.Parse([]byte(readFile(t, dir, stamp.File)))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Detached(), []string{"modern"}) {
		t.Fatalf("штамп: %+v", st.Features)
	}
}

// Директива go в тронутом go.mod поднимается до версии шаблона.
func TestUpgradeRaisesGoDirective(t *testing.T) {
	dir := newOffline(t, v1Tool(t))
	edit(t, dir, "go.mod", "go 1.26.0", "go 1.26.0\n\nrequire example.com/own v0.3.0")
	fsys := fixtureFS(t, "template-v2")
	y := strings.Replace(string(fsys["template.yaml"].Data), `go: "1.26.0"`, `go: "1.27.0"`, 1)
	fsys["template.yaml"] = &fstest.MapFile{Data: []byte(y)}
	fixtureTool(t, fsys, fixtureV2).ok("upgrade", "--dir", dir, "--offline")
	if got := readFile(t, dir, "go.mod"); !strings.Contains(got, "go 1.27.0\n") || !strings.Contains(got, "example.com/own v0.3.0") {
		t.Fatalf("go.mod:\n%s", got)
	}
}

// Вне git и в грязной рабочей копии команды, меняющие сервис, отказывают до записи.
func TestChangeRequiresCleanGit(t *testing.T) {
	v1 := v1Tool(t)
	v1.strict = true
	v2 := v2Tool(t)
	v2.strict = true
	dir := newOffline(t, v1, "sample")
	before := snapshot(t, dir)
	for _, c := range []struct {
		tl   *tool
		args []string
	}{
		{v1, []string{"add", "legacy", "--dir", dir, "--offline"}},
		{v1, []string{"detach", "sample", "--dir", dir}},
		{v2, []string{"upgrade", "--dir", dir, "--offline"}},
	} {
		c.tl.fails(exitFail, []string{"не под git", "git init", "--allow-dirty"}, c.args...)
		assertSameTree(t, snapshot(t, dir), before)
	}
	gitInit(t, dir)
	writeFile(t, dir, "wip.go", "package orders\n")
	before = snapshot(t, dir)
	v2.fails(exitFail, []string{"незакоммиченные", "--allow-dirty"}, "upgrade", "--dir", dir, "--offline")
	v1.fails(exitFail, []string{"незакоммиченные"}, "detach", "sample", "--dir", dir)
	assertSameTree(t, snapshot(t, dir), before)

	// Вне git с флагом команда идёт, но каждый раз предупреждает: отката нет.
	bare := newOffline(t, v1, "sample")
	if out := v1.ok("detach", "sample", "--dir", bare, "--allow-dirty"); !strings.Contains(out, "Предупреждение") || !strings.Contains(out, "не отменить") {
		t.Fatalf("нет предупреждения:\n%s", out)
	}
}

// Возможность в штампе, которой шаблон не знает: каждая команда называет её
// и ничего не пишет.
func TestUnknownFeatureInStamp(t *testing.T) {
	v1 := v1Tool(t)
	dir := newOffline(t, v1)
	edit(t, dir, stamp.File, "features: []\n", "features:\n  - name: kafka\n")
	before := snapshot(t, dir)
	v1.fails(exitFail, []string{"kafka"}, "check", "--dir", dir)
	v1.fails(exitFail, []string{"kafka"}, "add", "sample", "--dir", dir, "--offline")
	v2Tool(t).fails(exitFail, []string{"kafka"}, "upgrade", "--dir", dir, "--offline")
	assertSameTree(t, snapshot(t, dir), before)
}

// check сверяет набор файлов платформы со списком возможностей штампа.
func TestCheckFeatureList(t *testing.T) {
	v1 := v1Tool(t)
	dir := newOffline(t, v1)
	edit(t, dir, stamp.File, "features: []\n", "features:\n  - name: sample\n")
	v1.fails(exitFail, []string{"sample_gen.go", "нет в " + stamp.File}, "check", "--dir", dir)
}

// new в существующий пустой каталог, в том числе текущий («.»).
func TestNewIntoEmptyDir(t *testing.T) {
	tl := v1Tool(t)
	dir := filepath.Join(t.TempDir(), "orders")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	tl.ok("new", ".", "--module", "github.com/example/orders", "--offline")
	readFile(t, dir, stamp.File)
	readFile(t, dir, "cmd/orders/main.go")
	left, err := filepath.Glob(filepath.Join(filepath.Dir(dir), ".go-platform-new-*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("остался временный каталог: %v %v", left, err)
	}
	tl.fails(exitFail, []string{"не пуст"}, "new", ".", "--module", "github.com/example/orders", "--offline")
}

// Удалённая возможность и новое требование останавливают upgrade до записи.
func TestUpgradeStopsBeforeWrite(t *testing.T) {
	dir := newOffline(t, v1Tool(t), "sample")
	before := snapshot(t, dir)

	removed := fixtureFS(t, "template-v2")
	for p := range removed {
		if strings.HasPrefix(p, "features/sample/") {
			delete(removed, p)
		}
	}
	fixtureTool(t, removed, fixtureV2).fails(exitFail, []string{"sample", "вручную"}, "upgrade", "--dir", dir, "--offline")
	assertSameTree(t, snapshot(t, dir), before)

	requires := fixtureFS(t, "template-v2")
	data := string(requires["features/sample/feature.yaml"].Data) + "requires: [modern]\n"
	requires["features/sample/feature.yaml"] = &fstest.MapFile{Data: []byte(data)}
	fixtureTool(t, requires, fixtureV2).fails(exitFail, []string{"не хватает", "modern", "add"}, "upgrade", "--dir", dir, "--offline")
	assertSameTree(t, snapshot(t, dir), before)

	// Понижение версии не поддерживается.
	newer := newOffline(t, v2Tool(t))
	v1Tool(t).fails(exitFail, []string{"понижение"}, "upgrade", "--dir", newer, "--offline")
	v1Tool(t).fails(exitUsage, []string{"vX.Y.Z"}, "upgrade", "--to", "latest", "--dir", newer)
}

// upgrade --to другой версии передаёт работу генератору этой версии.
func TestUpgradeDelegates(t *testing.T) {
	dir := newOffline(t, v1Tool(t))
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"делегат: $*\"\n"
	if err := os.WriteFile(filepath.Join(bin, "go-platform@v0.3.0"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(binDirEnv, bin)
	out := v1Tool(t).ok("upgrade", "--to", "v0.3.0", "--dir", dir, "--offline")
	if !strings.Contains(out, "делегат: upgrade --to v0.3.0 --dir "+dir+" --offline") {
		t.Fatalf("вывод:\n%s", out)
	}
}

// Чистую генерацию прошлой версии даёт бинарник из GO_PLATFORM_BIN_DIR.
func TestRenderOtherUsesBinDir(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\n# render --stamp F --out D --owners O\nmkdir -p \"$5\" && cp \"$3\" \"$5/.platform.yaml\" && echo x > \"$5/file.txt\"\n" +
		`echo '{".platform.yaml":{"class":"special"},"file.txt":{"class":"merge","feature":"old"}}' > "$7"` + "\n"
	if err := os.WriteFile(filepath.Join(bin, "go-platform@v0.1.0"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(binDirEnv, bin)
	tl := v1Tool(t)
	st := &stamp.Stamp{Template: "v0.1.0", Module: "m.io/x", Name: "x", CI: "github"}
	dir, cleanup, err := renderOther(t.Context(), tl.app, "v0.1.0", st.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	tr, got, err := loadTree(dir, map[string]string{"old": "new"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Module != "m.io/x" || tr.Len() != 2 {
		t.Fatalf("дерево: %v, штамп %+v", tr.Paths(), got)
	}
	if f, _ := tr.Get("file.txt"); f.Class != tree.Merge || f.Feature != "new" {
		t.Fatalf("владелец файла: %+v", f)
	}
}

// Файл владельцев команды render — замороженный контракт между версиями
// генератора: его читает upgrade следующих версий. Правка формата роняет тест.
func TestRenderOwnersFormat(t *testing.T) {
	tl := v1Tool(t)
	dir := t.TempDir()
	st := &stamp.Stamp{Template: fixtureV1, Module: "m.io/orders", Name: "orders", CI: "github", Features: []stamp.Feature{{Name: "sample"}}}
	stampFile := filepath.Join(dir, "stamp.yaml")
	if err := os.WriteFile(stampFile, st.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	owners := filepath.Join(dir, "owners.json")
	tl.ok("render", "--stamp", stampFile, "--out", filepath.Join(dir, "tree"), "--owners", owners)
	const want = `{
  ".platform.yaml": {
    "class": "special"
  },
  "Taskfile.platform.yml": {
    "class": "platform"
  },
  "Taskfile.yml": {
    "class": "merge",
    "feature": "base"
  },
  "cmd/orders/main.go": {
    "class": "service",
    "feature": "base"
  },
  "feature_base.go": {
    "class": "merge",
    "feature": "base"
  },
  "feature_sample.go": {
    "class": "merge",
    "feature": "sample"
  },
  "features_gen.go": {
    "class": "platform"
  },
  "go.mod": {
    "class": "special"
  },
  "infra.go": {
    "class": "platform",
    "feature": "base"
  },
  "old.go": {
    "class": "merge",
    "feature": "base"
  },
  "sample_gen.go": {
    "class": "platform",
    "feature": "sample"
  }
}
`
	if got := readFile(t, dir, "owners.json"); got != want {
		t.Fatalf("формат файла владельцев изменился:\n%s", got)
	}
}

// tests/service-http — сервис без connect, который CI репозитория прогоняет
// через go-service.yml общего CI. Он обязан совпадать с тем, что создаёт
// генератор; пересоздать — task fixture.
func TestServiceFixtureIsCurrent(t *testing.T) {
	const dir = "../../tests/service-http"
	res, err := render.Render(templatedata.FS, version.Version, render.Spec{
		Module: version.Module + "/tests/service-http", Name: "service-http", CI: "github", Features: []string{"http"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, p := range res.Tree.Paths() {
		f, _ := res.Tree.Get(p)
		want[p] = string(f.Data)
	}
	got := snapshot(t, dir)
	// go.mod и go.sum дополняет go mod tidy.
	delete(want, render.GoMod)
	// Лишние файлы ищутся среди отслеживаемых: .bin и отчёты задач git игнорирует.
	cmd := exec.Command("git", "ls-files", "--", ".")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		for _, p := range strings.Fields(string(out)) {
			if _, ok := want[p]; !ok && p != render.GoMod && p != "go.sum" {
				t.Errorf("лишний файл %s; выполните task fixture", p)
			}
		}
	}
	for p, data := range want {
		if got[p] != data {
			t.Errorf("%s расходится с генератором; выполните task fixture", p)
		}
	}
}

// --with можно повторять и перечислять через запятую; дубль и неизвестная
// возможность — ошибка до записи.
func TestNewWithRepeated(t *testing.T) {
	tl := realTool(t)
	dir := svcDir(t)
	tl.ok("new", dir, "--module", "github.com/example/orders", "--offline", "--no-git", "--with", "http", "--with", "postgres,otel")
	st, err := stamp.Parse([]byte(readFile(t, dir, stamp.File)))
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Names(); !slices.Equal(got, []string{"otel", "http", "postgres"}) {
		t.Fatalf("возможности: %v", got)
	}
	for _, c := range []struct {
		with []string
		word string
	}{
		{[]string{"--with", "http", "--with", "http"}, "дважды"},
		{[]string{"--with", "http,kafka"}, "kafka"},
	} {
		bad := svcDir(t)
		tl.fails(exitFail, []string{c.word}, append([]string{"new", bad, "--module", "github.com/example/orders", "--offline"}, c.with...)...)
		if _, err := os.Stat(bad); err == nil {
			t.Fatalf("%v: каталог создан", c.with)
		}
	}
}

// new создаёт репозиторий (ветка main, без коммита) и говорит, что делать
// дальше; --offline не оставляет следов задач.
func TestNewInitsGitAndPrintsNextSteps(t *testing.T) {
	tl := realTool(t)
	dir := svcDir(t)
	out := tl.ok("new", dir, "--module", "github.com/example/orders", "--offline", "--with", "http,postgres")
	for _, w := range []string{
		"Создан репозиторий git", "Дальше:", ".env.example", "git add -A && git commit",
		"task --trusted-hosts github.com lint test", "SERVICE_NAME=orders go run ./cmd/orders", "task add -- <имя>", "task features", "task upgrade",
		"http: маршруты регистрируйте в wire", "postgres: задайте PG_HOST",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("в выводе нет %q:\n%s", w, out)
		}
	}
	cmd := exec.Command("git", "symbolic-ref", "--short", "HEAD")
	cmd.Dir = dir
	if head, err := cmd.Output(); err != nil || strings.TrimSpace(string(head)) != "main" {
		t.Fatalf("ветка: %q, %v", head, err)
	}
	cmd = exec.Command("git", "rev-parse", "--verify", "-q", "HEAD")
	cmd.Dir = dir
	if err := cmd.Run(); err == nil {
		t.Fatal("new сделал коммит")
	}
	for _, p := range []string{".bin", ".task", ".ci-out"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			t.Errorf("new --offline создал %s", p)
		}
	}
	// Первый коммит — и add работает без флагов.
	gitInit(t, dir)
	tl.strict = true
	if out := tl.ok("add", "connect", "--dir", dir, "--offline"); !strings.Contains(out, "Что дописать:") || !strings.Contains(out, "connect: свои сервисы") {
		t.Fatalf("add не подсказал, что дописать:\n%s", out)
	}

	// Внутри чужого репозитория свой не создаётся; --no-git — тоже.
	inner := filepath.Join(dir, "nested", "svc")
	if out := tl.ok("new", inner, "--module", "github.com/example/svc", "--offline"); strings.Contains(out, "Создан репозиторий") {
		t.Fatalf("репозиторий создан внутри репозитория:\n%s", out)
	}
	plain := svcDir(t)
	tl.ok("new", plain, "--module", "github.com/example/orders", "--offline", "--no-git")
	if _, err := os.Stat(filepath.Join(plain, ".git")); err == nil {
		t.Fatal("--no-git создал репозиторий")
	}
}
