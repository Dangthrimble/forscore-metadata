package filelist

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestDirectoryAndPatternExpansion(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "A.pdf"))
	write(t, filepath.Join(dir, "B.PDF"))
	write(t, filepath.Join(dir, "C.Pdf"))
	write(t, filepath.Join(dir, "notes.txt"))
	write(t, filepath.Join(dir, ".Hidden.pdf"))
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}

	got, err := Expand([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "A.pdf"), filepath.Join(dir, "B.PDF"), filepath.Join(dir, "C.Pdf")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("directory expansion: got %v want %v", got, want)
	}

	got, err = Expand([]string{filepath.Join(dir, "*.pdf")})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pattern expansion: got %v want %v", got, want)
	}
}

func TestExpandDeduplicatesAndSorts(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "A.pdf")
	b := filepath.Join(dir, "B.pdf")
	write(t, a)
	write(t, b)
	got, err := Expand([]string{b, a, b})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{a, b}) {
		t.Fatalf("got %v", got)
	}
}

func TestExpandRejectsEmptyMatches(t *testing.T) {
	dir := t.TempDir()
	if _, err := Expand([]string{filepath.Join(dir, "*.pdf")}); err == nil {
		t.Fatal("expected no-match error")
	}
	if _, err := Expand([]string{dir}); err == nil {
		t.Fatal("expected empty-directory error")
	}
}
