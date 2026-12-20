package apply_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/apply"
)

func write(t *testing.T, dir, rel, data string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestApply(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "мой сервис")
	write(t, dir, "keep.txt", "keep")
	write(t, dir, "change.txt", "old")
	write(t, dir, "gone.txt", "bye")
	if err := os.Chmod(filepath.Join(dir, "change.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := apply.Apply(dir, apply.Plan{
		Writes:  map[string][]byte{"change.txt": []byte("new"), "a/b/new.txt": []byte("n")},
		Deletes: []string{"gone.txt", "never-existed.txt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, dir, "change.txt") != "new" || read(t, dir, "a/b/new.txt") != "n" || read(t, dir, "keep.txt") != "keep" {
		t.Fatal("содержимое не то")
	}
	if exists(dir, "gone.txt") {
		t.Fatal("файл не удалён")
	}
	// Права существующего файла сохранены, новый — обычный.
	if info, _ := os.Stat(filepath.Join(dir, "change.txt")); info.Mode().Perm() != 0o755 {
		t.Fatalf("права change.txt: %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Join(dir, "a/b/new.txt")); info.Mode().Perm() != 0o644 {
		t.Fatalf("права new.txt: %v", info.Mode().Perm())
	}
	// Временных файлов не осталось.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".go-platform-") {
			t.Fatalf("остался временный файл %s", e.Name())
		}
	}
}

// Сбой посередине: записанное до сбоя возвращается к исходному.
func TestApplyRollsBack(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.txt", "a-old")
	write(t, dir, "b.txt", "b-old")
	write(t, dir, "blocker", "я файл, а не каталог")
	write(t, dir, "z.txt", "z-old")
	err := apply.Apply(dir, apply.Plan{
		Writes: map[string][]byte{
			"a.txt":         []byte("a-new"),
			"b.txt":         []byte("b-new"),
			"blocker/c.txt": []byte("c"), // каталог на месте файла — запись невозможна
			"new/d.txt":     []byte("d"),
			"z.txt":         []byte("z-new"),
		},
	})
	if err == nil {
		t.Fatal("нет ошибки")
	}
	if !strings.Contains(err.Error(), "blocker/c.txt") || !strings.Contains(err.Error(), "отменены") {
		t.Fatalf("ошибка должна назвать файл и сказать об отмене: %v", err)
	}
	for rel, want := range map[string]string{"a.txt": "a-old", "b.txt": "b-old", "z.txt": "z-old", "blocker": "я файл, а не каталог"} {
		if got := read(t, dir, rel); got != want {
			t.Errorf("%s: %q, нужно %q", rel, got, want)
		}
	}
	if exists(dir, "new") {
		t.Error("созданный каталог не убран")
	}
}

// Удалённые файлы тоже возвращаются.
func TestApplyRollsBackDeletes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.txt", "a")
	write(t, dir, "sub/keep.txt", "k")
	err := apply.Apply(dir, apply.Plan{
		Writes:  map[string][]byte{"n.txt": []byte("n")},
		Deletes: []string{"a.txt", "sub"}, // непустой каталог удалить нельзя
	})
	if err == nil {
		t.Fatal("нет ошибки")
	}
	if read(t, dir, "a.txt") != "a" || exists(dir, "n.txt") {
		t.Fatal("откат не вернул состояние")
	}
}

func TestApplyRejectsEscapingPath(t *testing.T) {
	dir := t.TempDir()
	if err := apply.Apply(dir, apply.Plan{Writes: map[string][]byte{"../x": nil}}); err == nil {
		t.Fatal("путь вне каталога принят")
	}
}
