//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Dangthrimble/forscore-metadata/internal/pdfmeta"
	"github.com/Dangthrimble/forscore-metadata/internal/pdftest"
)

func TestIsFileInUse(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"sharing violation", &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.Errno(32)}, true},
		{"lock violation", fmt.Errorf("wrapped: %w", syscall.Errno(33)), true},
		{"not found", os.ErrNotExist, false},
		{"access denied", syscall.Errno(5), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isFileInUse(tc.err); got != tc.want {
				t.Fatalf("isFileInUse(%v) = %v; want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestGuidedRenameDeclinesRetryWhenPDFIsOpen(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	held, err := os.Open(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	input := "Guided Song\n\nJoRu\n\nC\n+\ny\nn\n"
	output, err := runCLIWithInput(t, dir, input, "rename", "--no-edit", "Scan.pdf")
	if err == nil {
		t.Fatalf("declining a locked rename should fail\n%s", output)
	}
	for _, want := range []string{"fn2fm cannot close it for you", "close the PDF viewer yourself"} {
		if !strings.Contains(string(output), want) {
			t.Fatalf("missing %q in output:\n%s", want, output)
		}
	}
	if !bytes.Equal(pdftest.ReadFile(t, oldPath), source) {
		t.Fatal("declined retry changed the PDF")
	}
	if _, err := os.Lstat(filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")); !os.IsNotExist(err) {
		t.Fatal("declined retry created the target PDF")
	}
	if _, err := os.Lstat(oldPath + "_original"); !os.IsNotExist(err) {
		t.Fatal("declined retry created a backup")
	}
	pdftest.AssertNoTemporaryPDFs(t, dir)
}

func TestGuidedRenameRetriesAfterViewerCloses(t *testing.T) {
	dir := t.TempDir()
	source := pdftest.ExistingInfoPDF(false)
	oldPath := filepath.Join(dir, "Scan.pdf")
	pdftest.WriteFile(t, oldPath, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	held, err := os.Open(oldPath)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFN2FMCLIHelper$", "--", "rename", "--no-edit", "Scan.pdf")
	cmd.Dir = dir
	cmd.Env = cliTestEnv(t, "FN2FM_TEST_MAIN=1", "PATH="+dir)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output := newNotifyingWriter("retry? [Y/n]")
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	if _, err := io.WriteString(stdin, "Guided Song\n\nJoRu\n\nC\n+\ny\n"); err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	select {
	case <-output.ready:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("timed out waiting for the retry prompt\n%s", output.String())
	}
	if err := held.Close(); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(err)
	}
	if _, err := io.WriteString(stdin, "\n"); err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("retry after closing the PDF failed: %v\n%s", err, output.String())
	}

	newPath := filepath.Join(dir, "Guided Song ~ JoRu[C]+.pdf")
	if _, err := os.Lstat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old filename still exists: %v", err)
	}
	ctxPDF := pdftest.ReadPDF(t, pdftest.ReadFile(t, newPath), pdfmeta.Configuration())
	if ctxPDF.Title != "Guided Song ~ JoRu[C]+" || ctxPDF.Author != "John Rutter" {
		t.Fatalf("metadata: title=%q author=%q", ctxPDF.Title, ctxPDF.Author)
	}
	if !bytes.Equal(pdftest.ReadFile(t, newPath+"_original"), source) {
		t.Fatal("retry did not preserve the original")
	}
	if _, err := os.Lstat(oldPath + "_original"); !os.IsNotExist(err) {
		t.Fatal("retry left a backup under the old name")
	}
	pdftest.AssertNoTemporaryPDFs(t, dir)
}

type notifyingWriter struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	needle string
	ready  chan struct{}
	once   sync.Once
}

func newNotifyingWriter(needle string) *notifyingWriter {
	return &notifyingWriter{needle: needle, ready: make(chan struct{})}
}

func (w *notifyingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if bytes.Contains(w.buf.Bytes(), []byte(w.needle)) {
		w.once.Do(func() { close(w.ready) })
	}
	return n, err
}

func (w *notifyingWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}
