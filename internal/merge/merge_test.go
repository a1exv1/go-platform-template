package merge_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/merge"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
)

type file struct {
	data    string
	class   tree.Class
	feature string
}

// side строит одну сторону слияния: дерево и штамп с хешами файлов платформы.
func side(t *testing.T, version string, files map[string]file, detached ...string) (*tree.Tree, *stamp.Stamp) {
	t.Helper()
	tr := tree.New()
	st := &stamp.Stamp{Template: version, Module: "m.io/svc", Name: "svc", CI: "github", PlatformFiles: map[string]string{}}
	for _, d := range detached {
		st.Features = append(st.Features, stamp.Feature{Name: d, Detached: true})
	}
	for p, f := range files {
		if err := tr.Add(tree.File{Path: p, Data: []byte(f.data), Class: f.class, Feature: f.feature}); err != nil {
			t.Fatal(err)
		}
		if f.class == tree.Platform && !slices.Contains(detached, f.feature) {
			st.PlatformFiles[p] = stamp.Hash([]byte(f.data))
		}
	}
	if err := tr.Add(tree.File{Path: stamp.File, Data: st.Bytes(), Class: tree.Special}); err != nil {
		t.Fatal(err)
	}
	return tr, st
}

func run(t *testing.T, base, next map[string]file, current map[string]string, detached ...string) (*merge.Plan, error) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "мой сервис")
	for p, data := range current {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bt, bs := side(t, "v0.1.0", base, detached...)
	nt, ns := side(t, "v0.2.0", next, detached...)
	return merge.Merge(t.Context(), merge.Input{
		Dir: dir, Base: bt, BaseStamp: bs, Next: &render.Result{Tree: nt, Stamp: ns},
		BaseLabel: "шаблон v0.1.0", NextLabel: "шаблон v0.2.0",
	})
}

func written(t *testing.T, p *merge.Plan, path string) string {
	t.Helper()
	data, ok := p.Writes[path]
	if !ok {
		t.Fatalf("%s не записывается; записи: %v", path, keys(p.Writes))
	}
	return string(data)
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func untouched(t *testing.T, p *merge.Plan, path string) {
	t.Helper()
	if _, ok := p.Writes[path]; ok {
		t.Fatalf("%s записывается, а не должен", path)
	}
	if slices.Contains(p.Deletes, path) {
		t.Fatalf("%s удаляется, а не должен", path)
	}
}

const three = "one\ntwo\nthree\n"

func plan(t *testing.T, base, next map[string]file, current map[string]string, detached ...string) *merge.Plan {
	t.Helper()
	p, err := run(t, base, next, current, detached...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlatformFile(t *testing.T) {
	base := map[string]file{"gen.go": {"v1\n", tree.Platform, ""}}
	next := map[string]file{"gen.go": {"v2\n", tree.Platform, ""}}
	// Автор правил файл платформы — он перезаписывается, конфликта нет.
	p := plan(t, base, next, map[string]string{"gen.go": "edited\n"})
	if written(t, p, "gen.go") != "v2\n" || len(p.Conflicts) != 0 {
		t.Fatalf("конфликты: %v", p.Conflicts)
	}
	// Автор удалил файл платформы — он возвращается.
	p = plan(t, base, next, map[string]string{})
	if written(t, p, "gen.go") != "v2\n" || !slices.Contains(p.Created, "gen.go") {
		t.Fatal("файл платформы не возвращён")
	}
	// Файл не изменился — записи нет.
	p = plan(t, base, base, map[string]string{"gen.go": "v1\n"})
	untouched(t, p, "gen.go")
}

func TestServiceFile(t *testing.T) {
	base := map[string]file{"main.go": {"v1\n", tree.Service, ""}}
	next := map[string]file{"main.go": {"v2\n", tree.Service, ""}, "new.go": {"n\n", tree.Service, ""}}
	// Существующий файл автора не трогается, даже если шаблон его изменил; новый создаётся.
	p := plan(t, base, next, map[string]string{"main.go": "mine\n"})
	untouched(t, p, "main.go")
	if written(t, p, "new.go") != "n\n" {
		t.Fatal("новый файл не создан")
	}
	// Автор удалил свой файл — он не возвращается.
	p = plan(t, base, next, map[string]string{})
	untouched(t, p, "main.go")
}

func TestMergeFile(t *testing.T) {
	base := map[string]file{"f.go": {three, tree.Merge, ""}}
	next := map[string]file{"f.go": {"one\ntwo\nthree\nfour\n", tree.Merge, ""}}
	// Правка автора и правка шаблона в разных местах — обе сохранены.
	p := plan(t, base, next, map[string]string{"f.go": "ONE\ntwo\nthree\n"})
	if got := written(t, p, "f.go"); got != "ONE\ntwo\nthree\nfour\n" || len(p.Conflicts) != 0 {
		t.Fatalf("got %q, конфликты %v", got, p.Conflicts)
	}
	// Автор не менял — берётся новое.
	p = plan(t, base, next, map[string]string{"f.go": three})
	if written(t, p, "f.go") != "one\ntwo\nthree\nfour\n" {
		t.Fatal("новое не взято")
	}
	// Шаблон не менял — правка автора остаётся, записи нет.
	p = plan(t, base, base, map[string]string{"f.go": "mine\n"})
	untouched(t, p, "f.go")
	// Автор удалил файл — он не возвращается.
	p = plan(t, base, next, map[string]string{})
	untouched(t, p, "f.go")
}

func TestMergeConflict(t *testing.T) {
	base := map[string]file{"f.go": {three, tree.Merge, ""}}
	next := map[string]file{"f.go": {"one\nTEMPLATE\nthree\n", tree.Merge, ""}}
	p := plan(t, base, next, map[string]string{"f.go": "one\nAUTHOR\nthree\n"})
	got := written(t, p, "f.go")
	for _, want := range []string{"<<<<<<< сервис", "AUTHOR", "TEMPLATE", ">>>>>>> шаблон v0.2.0"} {
		if !strings.Contains(got, want) {
			t.Errorf("в файле нет %q:\n%s", want, got)
		}
	}
	if len(p.Conflicts) != 1 || p.Conflicts[0].Path != "f.go" {
		t.Fatalf("конфликты: %v", p.Conflicts)
	}
}

// Файл автора в CRLF или без перевода строки в конце не даёт ложного конфликта.
func TestMergeLineEndings(t *testing.T) {
	base := map[string]file{"f.go": {three, tree.Merge, ""}}
	next := map[string]file{"f.go": {"zero\none\ntwo\nthree\n", tree.Merge, ""}}

	p := plan(t, base, next, map[string]string{"f.go": "one\r\ntwo\r\nTHREE\r\n"})
	if got := written(t, p, "f.go"); got != "zero\r\none\r\ntwo\r\nTHREE\r\n" || len(p.Conflicts) != 0 {
		t.Fatalf("CRLF: %q, конфликты %v", got, p.Conflicts)
	}
	p = plan(t, base, next, map[string]string{"f.go": "one\ntwo\nTHREE"})
	if got := written(t, p, "f.go"); got != "zero\none\ntwo\nTHREE" || len(p.Conflicts) != 0 {
		t.Fatalf("без перевода строки: %q, конфликты %v", got, p.Conflicts)
	}
}

// Новый файл шаблона на месте файла автора — ошибка до записи.
func TestNewFileBlockedByAuthorFile(t *testing.T) {
	for _, class := range []tree.Class{tree.Service, tree.Merge} {
		next := map[string]file{"a.go": {"t\n", class, ""}, "b.go": {"t\n", class, ""}, "ok.go": {"t\n", class, ""}}
		_, err := run(t, nil, next, map[string]string{"a.go": "mine\n", "b.go": "mine\n"})
		if err == nil || !strings.Contains(err.Error(), "a.go") || !strings.Contains(err.Error(), "b.go") {
			t.Fatalf("%s: ошибка должна назвать оба файла: %v", class, err)
		}
		// Тот же текст, что у шаблона, — не помеха.
		p := plan(t, nil, next, map[string]string{"a.go": "t\n"})
		untouched(t, p, "a.go")
	}
	// Новый файл платформы на месте файла автора — тоже отказ: перезапись была бы молчаливой.
	next := map[string]file{"gen.go": {"t\n", tree.Platform, ""}}
	if _, err := run(t, nil, next, map[string]string{"gen.go": "mine\n"}); err == nil || !strings.Contains(err.Error(), "gen.go") {
		t.Fatalf("ошибка должна назвать gen.go: %v", err)
	}
}

func TestFileRemovedFromTemplate(t *testing.T) {
	base := map[string]file{"old.go": {"v1\n", tree.Merge, ""}, "keep.go": {"k\n", tree.Merge, ""}}
	next := map[string]file{"keep.go": {"k\n", tree.Merge, ""}}
	// Не тронут автором — удаляется.
	p := plan(t, base, next, map[string]string{"old.go": "v1\n", "keep.go": "k\n"})
	if !slices.Contains(p.Deletes, "old.go") || len(p.Conflicts) != 0 {
		t.Fatalf("удаления %v, конфликты %v", p.Deletes, p.Conflicts)
	}
	// Изменён автором — остаётся, попадает в список.
	p = plan(t, base, next, map[string]string{"old.go": "mine\n"})
	if slices.Contains(p.Deletes, "old.go") || len(p.Conflicts) != 1 || p.Conflicts[0].Path != "old.go" {
		t.Fatalf("удаления %v, конфликты %v", p.Deletes, p.Conflicts)
	}
	// Уже удалён автором — ничего.
	p = plan(t, base, next, map[string]string{})
	if len(p.Deletes) != 0 || len(p.Conflicts) != 0 {
		t.Fatalf("удаления %v, конфликты %v", p.Deletes, p.Conflicts)
	}
}

// Файл сменил класс: действует класс новой версии.
func TestClassChange(t *testing.T) {
	base := map[string]file{"f.go": {"v1\n", tree.Merge, ""}}
	next := map[string]file{"f.go": {"v2\n", tree.Platform, ""}}
	// Переход в platform с правками автора — перезапись и конфликт.
	p := plan(t, base, next, map[string]string{"f.go": "mine\n"})
	if written(t, p, "f.go") != "v2\n" || len(p.Conflicts) != 1 {
		t.Fatalf("конфликты: %v", p.Conflicts)
	}
	// Без правок автора — без конфликта.
	p = plan(t, base, next, map[string]string{"f.go": "v1\n"})
	if written(t, p, "f.go") != "v2\n" || len(p.Conflicts) != 0 {
		t.Fatalf("конфликты: %v", p.Conflicts)
	}
	// Переход из platform в service: файл остаётся как есть.
	p = plan(t, map[string]file{"g.go": {"v1\n", tree.Platform, ""}}, map[string]file{"g.go": {"v2\n", tree.Service, ""}}, map[string]string{"g.go": "v1\n"})
	untouched(t, p, "g.go")
}

func TestDetachedFeatureFrozen(t *testing.T) {
	base := map[string]file{
		"pg.go":     {"v1\n", tree.Merge, "pg"},
		"pg_gen.go": {"v1\n", tree.Platform, "pg"},
		"pg_old.go": {"v1\n", tree.Merge, "pg"},
		"http.go":   {"v1\n", tree.Merge, "http"},
	}
	next := map[string]file{
		"pg.go":     {"v2\n", tree.Merge, "pg"},
		"pg_gen.go": {"v2\n", tree.Platform, "pg"},
		"pg_new.go": {"v2\n", tree.Merge, "pg"},
		"http.go":   {"v2\n", tree.Merge, "http"},
	}
	cur := map[string]string{"pg.go": "v1\n", "pg_gen.go": "v1\n", "pg_old.go": "v1\n", "http.go": "v1\n"}
	p := plan(t, base, next, cur, "pg")
	for _, path := range []string{"pg.go", "pg_gen.go", "pg_new.go", "pg_old.go"} {
		untouched(t, p, path)
	}
	if written(t, p, "http.go") != "v2\n" {
		t.Fatal("файл другой возможности не обновлён")
	}
}

func TestStampAlwaysWritten(t *testing.T) {
	p := plan(t, nil, nil, map[string]string{stamp.File: "template: v0.1.0\n"})
	if !strings.Contains(written(t, p, stamp.File), "template: v0.2.0") {
		t.Fatal("штамп не обновлён")
	}
}

func TestDirectoryInPlaceOfFile(t *testing.T) {
	_, err := run(t, nil, map[string]file{"a": {"t\n", tree.Merge, ""}}, map[string]string{"a/b.txt": "x"})
	if err == nil || !strings.Contains(err.Error(), "каталог") {
		t.Fatalf("got %v", err)
	}
}
