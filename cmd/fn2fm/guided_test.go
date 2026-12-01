package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dangthrimble/forscore-metadata/internal/pdfmeta"
	"github.com/Dangthrimble/forscore-metadata/internal/pdftest"
)

func runCLIWithInput(t *testing.T, dir, input string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestFN2FMCLIHelper$", "--"}, args...)...)
	cmd.Dir = dir
	cmd.Env = cliTestEnv(t, "FN2FM_TEST_MAIN=1", "PATH="+dir)
	cmd.Stdin = strings.NewReader(input)
	return cmd.CombinedOutput()
}

func TestParseRenameArgsEdit(t *testing.T) {
	flags, err := parseRenameArgs([]string{"Scan.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if !flags.edit || flags.open || flags.file != "Scan.pdf" {
		t.Fatalf("default flags: %+v", flags)
	}

	flags, err = parseRenameArgs([]string{"--no-edit", "--open", "Scan.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if flags.edit || !flags.open || flags.file != "Scan.pdf" {
		t.Fatalf("--no-edit flags: %+v", flags)
	}
}

func TestGuidedNamingRenamesAndWritesMetadata(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter","MaBr":"Mark Brymer"}`))

	input := "Guided Song\n\nJoRu\nMaBr\nC\n+\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err != nil {
		t.Fatalf("new failed: %v\n%s", err, output)
	}

	newPath := filepath.Join(dir, "Guided Song ~ JoRu_MaBr[C]+.pdf")
	if _, err := os.Lstat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old filename still exists: %v", err)
	}
	ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, newPath), pdfmeta.Configuration())
	if ctx.Title != "Guided Song ~ JoRu_MaBr[C]+" ||
		ctx.Author != "John Rutter" ||
		ctx.Subject != "Mark Brymer" ||
		ctx.Keywords != "keysf:0, keymi:0, With Accompaniment" {
		t.Fatalf("metadata: title=%q author=%q subject=%q keywords=%q",
			ctx.Title, ctx.Author, ctx.Subject, ctx.Keywords)
	}
	if !bytes.Equal(pdftest.ReadFile(t, newPath+"_original"), source) {
		t.Fatal("guided rename did not preserve the original")
	}
}

func TestGuidedNamingWritesRevision(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	pdftest.WriteFile(t, filepath.Join(dir, "Scan.pdf"), source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n2\nJoRu\n\nC\n+\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err != nil {
		t.Fatalf("new failed: %v\n%s", err, output)
	}
	newPath := filepath.Join(dir, "Guided Song (v2) ~ JoRu[C]+.pdf")
	ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, newPath), pdfmeta.Configuration())
	if ctx.Title != "Guided Song (v2) ~ JoRu[C]+" {
		t.Fatalf("title: %q", ctx.Title)
	}
	if !bytes.Equal(pdftest.ReadFile(t, newPath+"_original"), source) {
		t.Fatal("guided rename did not preserve the original")
	}
}

func TestGuidedNamingRefusalChangesNothing(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n\nJoRu\n\nC\n+\nn\n"
	output, err := runCLIWithInput(t, dir, input, "new", "--no-edit", "Scan.pdf")
	if err != nil {
		t.Fatalf("declining should not fail: %v\n%s", err, output)
	}
	if !bytes.Equal(pdftest.ReadFile(t, oldPath), source) {
		t.Fatal("declining changed the PDF")
	}
	if _, err := os.Lstat(filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")); !os.IsNotExist(err) {
		t.Fatal("declining created the target PDF")
	}
	if _, err := os.Lstat(oldPath + "_original"); !os.IsNotExist(err) {
		t.Fatal("declining created a backup")
	}
}

func TestGuidedNamingRetriesAfterInvalidDetails(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	pdftest.WriteFile(t, filepath.Join(dir, "Scan.pdf"), source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n\nBad\n\nC\n+\n\n\nJoRu\n\n\n\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err != nil {
		t.Fatalf("retry failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), `"Bad" not found`) {
		t.Fatalf("missing invalid abbreviation diagnostic:\n%s", output)
	}
	if _, err := os.Lstat(filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")); err != nil {
		t.Fatalf("target missing: %v", err)
	}
}

func TestGuidedNamingRejectsWildcards(t *testing.T) {
	output, err := runCLIWithInput(t, t.TempDir(), "", "rename", "--no-edit", "*.pdf")
	if err == nil {
		t.Fatalf("expected wildcard to fail\n%s", output)
	}
	if !strings.Contains(string(output), "wildcards are not supported") {
		t.Fatalf("missing wildcard diagnostic:\n%s", output)
	}
}

func TestGuidedNamingMovesExistingBackup(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	backup := []byte("first original")
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, oldPath+"_original", backup)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n\nJoRu\n\nC\n+\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err != nil {
		t.Fatalf("new failed: %v\n%s", err, output)
	}
	newPath := filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")
	if !bytes.Equal(pdftest.ReadFile(t, newPath+"_original"), backup) {
		t.Fatal("existing backup was not moved to the new name")
	}
	if _, err := os.Lstat(oldPath + "_original"); !os.IsNotExist(err) {
		t.Fatal("old backup still exists")
	}
}

func TestGuidedNamingRollsBackOnInvalidPDF(t *testing.T) {
	dir := t.TempDir()
	source := []byte("not a PDF")
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n\nJoRu\n\nC\n+\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err == nil {
		t.Fatalf("expected invalid PDF to fail\n%s", output)
	}
	if !bytes.Equal(pdftest.ReadFile(t, oldPath), source) {
		t.Fatal("failed guided run did not restore the original filename and contents")
	}
	if _, err := os.Lstat(filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")); !os.IsNotExist(err) {
		t.Fatal("failed guided run left the target PDF")
	}
}

func TestGuidedNamingRefusesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	oldPath := filepath.Join(dir, "Scan.pdf")
	target := filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, target, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	input := "Guided Song\n\nJoRu\n\nC\n+\ny\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err == nil {
		t.Fatalf("expected existing target to fail\n%s", output)
	}
	if !strings.Contains(string(output), "destination already exists") {
		t.Fatalf("missing destination diagnostic:\n%s", output)
	}
	if !bytes.Equal(pdftest.ReadFile(t, oldPath), source) {
		t.Fatal("existing target changed the source PDF")
	}
	if !bytes.Equal(pdftest.ReadFile(t, target), source) {
		t.Fatal("existing target was changed")
	}
}
