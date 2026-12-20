package tree_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/tree"
)

func TestAddRejectsDuplicate(t *testing.T) {
	tr := tree.New()
	if err := tr.Add(tree.File{Path: "a/b.go", Feature: "http"}); err != nil {
		t.Fatal(err)
	}
	err := tr.Add(tree.File{Path: "a/b.go", Feature: "connect"})
	if err == nil || !strings.Contains(err.Error(), "http") || !strings.Contains(err.Error(), "connect") {
		t.Fatalf("ошибка должна назвать обе возможности: %v", err)
	}
}

func TestAddRejectsFileDirClash(t *testing.T) {
	tr := tree.New()
	if err := tr.Add(tree.File{Path: "a/b"}); err != nil {
		t.Fatal(err)
	}
	if err := tr.Add(tree.File{Path: "a/b/c"}); err == nil {
		t.Fatal("файл внутри файла принят")
	}
	if err := tr.Add(tree.File{Path: "a"}); err == nil {
		t.Fatal("файл на месте каталога принят")
	}
}

func TestAddRejectsBadPaths(t *testing.T) {
	for _, p := range []string{"", "/abs", "../x", "a/../b", "a//b", "a/", `a\b`, ".", ".."} {
		if err := tree.New().Add(tree.File{Path: p}); err == nil {
			t.Errorf("путь %q принят", p)
		}
	}
}

func TestPathsSorted(t *testing.T) {
	tr := tree.New()
	for _, p := range []string{"z", "a/b", "a/a", "B"} {
		if err := tr.Add(tree.File{Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	got := tr.Paths()
	if !slices.IsSorted(got) || len(got) != 4 {
		t.Fatalf("got %v", got)
	}
}

func TestWriteToUnusualDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "мой сервис", "a b")
	tr := tree.New()
	if err := tr.Add(tree.File{Path: "x/y.txt", Data: []byte("hi\n")}); err != nil {
		t.Fatal(err)
	}
	if err := tr.WriteTo(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "x", "y.txt"))
	if err != nil || string(got) != "hi\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestEqual(t *testing.T) {
	a, b := tree.New(), tree.New()
	_ = a.Add(tree.File{Path: "f", Data: []byte("1"), Class: tree.Merge})
	_ = b.Add(tree.File{Path: "f", Data: []byte("1"), Class: tree.Merge})
	if !a.Equal(b) {
		t.Fatal("равные деревья не равны")
	}
	c := tree.New()
	_ = c.Add(tree.File{Path: "f", Data: []byte("2"), Class: tree.Merge})
	if a.Equal(c) {
		t.Fatal("разные деревья равны")
	}
}
