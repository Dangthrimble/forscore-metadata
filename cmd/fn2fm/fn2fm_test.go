package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dangthrimble/forscore-metadata/internal/names"
	"github.com/Dangthrimble/forscore-metadata/internal/pdfmeta"
	"github.com/Dangthrimble/forscore-metadata/internal/pdftest"
)

// cliTestEnv isolates subprocesses from any saved dictionary path on the host.
func cliTestEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	env := append(os.Environ(), names.ConfigDirEnv+"="+t.TempDir())
	return append(env, extra...)
}

// Invoke the real command entry point in a subprocess so os.Exit and working
// directory behaviour are covered without needing a separately installed app.
func TestFN2FMCLIHelper(t *testing.T) {
	if os.Getenv("FN2FM_TEST_MAIN") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"fn2fm"}, os.Args[i+1:]...)
			main()
			os.Exit(0)
		}
	}
	t.Fatal("missing helper arguments")
}

func TestFN2FMStandaloneCommand(t *testing.T) {
	for _, tc := range []struct {
		name, dictionary string
		input            []byte
		wantError        bool
	}{
		{"no external programs", `{"JoRu":" John Rutter "}`, pdftest.ExistingInfoPDF(false), false},
		{"unsupported input", `{"JoRu":"John Rutter"}`, []byte("not a PDF"), true},
		{"malformed dictionary", `{"JoRu":`, pdftest.ExistingInfoPDF(false), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			name := "Score ~ JoRu[C].pdf"
			path := filepath.Join(dir, name)
			pdftest.WriteFile(t, path, tc.input)
			pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(tc.dictionary))
			cmd := exec.Command(os.Args[0], "-test.run=^TestFN2FMCLIHelper$", "--", "--yes", name)
			cmd.Dir = dir
			cmd.Env = cliTestEnv(t, "FN2FM_TEST_MAIN=1", "PATH="+dir)
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected exit: %v\n%s", err, output)
			}
			if tc.name == "malformed dictionary" && !strings.Contains(string(output), "Unable to load names.json: invalid ") {
				t.Fatalf("missing malformed dictionary diagnostic: %s", output)
			}
			if tc.wantError {
				if !bytes.Equal(pdftest.ReadFile(t, path), tc.input) {
					t.Fatal("failed command changed or renamed original PDF")
				}
				if _, err := os.Lstat(path + "_original"); !os.IsNotExist(err) {
					t.Fatal("failed command created a backup")
				}
				return
			}
			ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
			if ctx.Title != "Score ~ JoRu[C]" || ctx.Author != "John Rutter" || ctx.Subject != "" || ctx.Keywords != "keysf:0, keymi:0" {
				t.Fatalf("incorrect CLI metadata: %q / %q / %q / %q", ctx.Title, ctx.Author, ctx.Subject, ctx.Keywords)
			}
			if !bytes.Equal(pdftest.ReadFile(t, path+"_original"), tc.input) {
				t.Fatal("command did not preserve original backup")
			}
		})
	}
}

func TestFN2FMLeavesRejectedFilename(t *testing.T) {
	dir := t.TempDir()
	name := "Bad Score.pdf"
	path := filepath.Join(dir, name)
	source := pdftest.ExistingInfoPDF(false)
	pdftest.WriteFile(t, path, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	cmd := exec.Command(os.Args[0], "-test.run=^TestFN2FMCLIHelper$", "--", name)
	cmd.Dir = dir
	cmd.Env = cliTestEnv(t, "FN2FM_TEST_MAIN=1", "PATH="+dir)
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected nonzero exit for rejected filename\n%s", output)
	}
	if !strings.Contains(string(output), "Cannot parse this filename") {
		t.Fatalf("missing rejection diagnostic: %s", output)
	}
	if !strings.Contains(string(output), "fn2fm rename") {
		t.Fatalf("missing guided-mode hint: %s", output)
	}
	if _, err := os.Lstat(path + "_rename"); !os.IsNotExist(err) {
		t.Fatal("rejected filename was renamed")
	}
	if !bytes.Equal(pdftest.ReadFile(t, path), source) {
		t.Fatal("rejected filename changed the PDF")
	}
}

func TestFN2FMEmptyKeyCommand(t *testing.T) {
	for _, tc := range []struct{ suffix, keywords string }{
		{"[]", ""},
		{"[]+", "With Accompaniment"},
		{"[   ]-", "Without Accompaniment"},
	} {
		t.Run(tc.suffix, func(t *testing.T) {
			dir := t.TempDir()
			name := "Atonal Score ~ JoRu" + tc.suffix + ".pdf"
			path := filepath.Join(dir, name)
			source := pdftest.ExistingInfoPDF(false)
			pdftest.WriteFile(t, path, source)
			pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))
			cmd := exec.Command(os.Args[0], "-test.run=^TestFN2FMCLIHelper$", "--", "--yes", name)
			cmd.Dir = dir
			cmd.Env = cliTestEnv(t, "FN2FM_TEST_MAIN=1", "PATH="+dir)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("command failed: %v\n%s", err, output)
			}
			ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
			if ctx.Title != strings.TrimSuffix(name, ".pdf") || ctx.Author != "John Rutter" || ctx.Keywords != tc.keywords {
				t.Fatalf("unexpected metadata: title=%q author=%q keywords=%q", ctx.Title, ctx.Author, ctx.Keywords)
			}
			if !bytes.Equal(pdftest.ReadFile(t, path+"_original"), source) {
				t.Fatal("command did not preserve original backup")
			}
		})
	}
}

func TestSubjectMode(t *testing.T) {
	namesJSON := []byte(`{"JoRu":"John Rutter","DaFo":"Dan Forrest"}`)
	genresJSON := []byte(`{"Chr":"Christmas","DaFo":"Christmas"}`)

	t.Run("default arrangers without genres.json", func(t *testing.T) {
		dir := t.TempDir()
		name := "Score ~ JoRu_DaFo[C].pdf"
		path := filepath.Join(dir, name)
		pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
		pdftest.WriteFile(t, filepath.Join(dir, "names.json"), namesJSON)
		output, err := runCLI(t, dir, t.TempDir(), "--yes", name)
		if err != nil {
			t.Fatalf("command failed: %v\n%s", err, output)
		}
		if strings.Contains(string(output), "genres.json") {
			t.Fatalf("arrangers mode loaded genres.json:\n%s", output)
		}
		ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
		if ctx.Author != "John Rutter" || ctx.Subject != "Dan Forrest" {
			t.Fatalf("author=%q subject=%q", ctx.Author, ctx.Subject)
		}
	})

	t.Run("genres flag", func(t *testing.T) {
		dir := t.TempDir()
		name := "Score ~ JoRu_Chr[C]+.pdf"
		path := filepath.Join(dir, name)
		pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
		pdftest.WriteFile(t, filepath.Join(dir, "names.json"), namesJSON)
		pdftest.WriteFile(t, filepath.Join(dir, "genres.json"), genresJSON)
		output, err := runCLI(t, dir, t.TempDir(), "--subject", "genres", "--yes", name)
		if err != nil {
			t.Fatalf("command failed: %v\n%s", err, output)
		}
		if !strings.Contains(string(output), `Genre(s): "Christmas"`) {
			t.Fatalf("missing genre label:\n%s", output)
		}
		ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
		if ctx.Author != "John Rutter" || ctx.Subject != "Christmas" || ctx.Keywords != "keysf:0, keymi:0, With Accompaniment" {
			t.Fatalf("author=%q subject=%q keywords=%q", ctx.Author, ctx.Subject, ctx.Keywords)
		}
	})

	t.Run("unknown genre does not use names.json", func(t *testing.T) {
		dir := t.TempDir()
		name := "Score ~ JoRu_Folk[C].pdf"
		path := filepath.Join(dir, name)
		source := pdftest.ExistingInfoPDF(false)
		pdftest.WriteFile(t, path, source)
		pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter","Folk":"Should not be used"}`))
		pdftest.WriteFile(t, filepath.Join(dir, "genres.json"), genresJSON)
		output, err := runCLI(t, dir, t.TempDir(), "--subject", "genres", name)
		if err == nil {
			t.Fatalf("expected parse failure to exit nonzero\n%s", output)
		}
		if !strings.Contains(string(output), `"Folk" not found`) {
			t.Fatalf("missing lookup error:\n%s", output)
		}
		if !bytes.Equal(pdftest.ReadFile(t, path), source) {
			t.Fatal("failed genre lookup changed the PDF")
		}
	})

	t.Run("library file overrides user config", func(t *testing.T) {
		dir := t.TempDir()
		cfgDir := t.TempDir()
		name := "Score ~ JoRu_DaFo[C].pdf"
		path := filepath.Join(dir, name)
		pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
		pdftest.WriteFile(t, filepath.Join(dir, "names.json"), namesJSON)
		pdftest.WriteFile(t, filepath.Join(dir, "genres.json"), genresJSON)
		pdftest.WriteFile(t, filepath.Join(dir, "fn2fm.json"), []byte(`{"subject":"arrangers"}`))
		pdftest.WriteFile(t, filepath.Join(cfgDir, "config.json"), []byte(`{"subject":"genres"}`))
		output, err := runCLI(t, dir, cfgDir, "--yes", name)
		if err != nil {
			t.Fatalf("command failed: %v\n%s", err, output)
		}
		ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
		if ctx.Subject != "Dan Forrest" {
			t.Fatalf("subject=%q, want arranger from library pin", ctx.Subject)
		}

		output, err = runCLI(t, dir, cfgDir, "--subject", "genres", "--yes", name)
		if err != nil {
			t.Fatalf("flag override failed: %v\n%s", err, output)
		}
		ctx = pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
		if ctx.Subject != "Christmas" {
			t.Fatalf("subject=%q, want genre from --subject", ctx.Subject)
		}
	})

	t.Run("subject command", func(t *testing.T) {
		dir := t.TempDir()
		cfgDir := t.TempDir()
		output, err := runCLI(t, dir, cfgDir, "subject")
		if err != nil {
			t.Fatalf("subject: %v\n%s", err, output)
		}
		if !strings.Contains(string(output), "Effective subject: arrangers (default)") {
			t.Fatalf("output: %s", output)
		}
		output, err = runCLI(t, dir, cfgDir, "subject", "genres")
		if err != nil {
			t.Fatalf("set user: %v\n%s", err, output)
		}
		if !strings.Contains(string(output), "Saved user subject: genres") || !strings.Contains(string(output), "Effective subject: genres (user config)") {
			t.Fatalf("output: %s", output)
		}
		pdftest.WriteFile(t, filepath.Join(dir, "fn2fm.json"), []byte("{\n  \"subject\": \"arrangers\"\n}\n"))
		output, err = runCLI(t, dir, cfgDir, "subject")
		if err != nil {
			t.Fatalf("effective library: %v\n%s", err, output)
		}
		if !strings.Contains(string(output), "Effective subject: arrangers (library ./fn2fm.json)") {
			t.Fatalf("output: %s", output)
		}
		raw, err := os.ReadFile(filepath.Join(cfgDir, "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"subject": "genres"`) {
			t.Fatalf("user config: %s", raw)
		}
	})
}

func runCLI(t *testing.T, dir, cfgDir string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestFN2FMCLIHelper$", "--"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FN2FM_TEST_MAIN=1", "PATH="+dir, names.ConfigDirEnv+"="+cfgDir)
	return cmd.CombinedOutput()
}

func TestFN2FMPreviewBeforeRefusal(t *testing.T) {
	dir := t.TempDir()
	name := "Spirit ~ JoRu_DaFo[Ab]+.pdf"
	path := filepath.Join(dir, name)
	source := pdftest.ExistingInfoPDF(false)
	pdftest.WriteFile(t, path, source)
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter","DaFo":"David Hamilton"}`))

	output, err := runCLI(t, dir, t.TempDir(), name)
	if err == nil {
		t.Fatalf("expected refusal to exit nonzero\n%s", output)
	}
	if !strings.Contains(string(output), `Key: A♭ major  [filename: [Ab]; PDF: keysf:-4, keymi:0]`) {
		t.Fatalf("missing key preview:\n%s", output)
	}
	if !strings.Contains(string(output), "refusing to update without confirmation") {
		t.Fatalf("missing refusal diagnostic:\n%s", output)
	}
	if !bytes.Equal(pdftest.ReadFile(t, path), source) {
		t.Fatal("refusal changed the PDF")
	}
	if _, err := os.Lstat(path + "_original"); !os.IsNotExist(err) {
		t.Fatal("refusal created a backup")
	}
	for _, entry := range mustReadDir(t, dir) {
		if strings.HasPrefix(entry.Name(), ".fn2fm-") {
			t.Fatalf("refusal created temporary file %q", entry.Name())
		}
	}
}

func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestFN2FMNoOpSecondRun(t *testing.T) {
	dir := t.TempDir()
	name := "Score ~ JoRu[C].pdf"
	path := filepath.Join(dir, name)
	pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	if output, err := runCLI(t, dir, t.TempDir(), "--yes", name); err != nil {
		t.Fatalf("first update failed: %v\n%s", err, output)
	}
	first := pdftest.ReadFile(t, path)
	backup := pdftest.ReadFile(t, path+"_original")
	output, err := runCLI(t, dir, t.TempDir(), "--yes", name)
	if err != nil {
		t.Fatalf("second update failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "Already up to date") {
		t.Fatalf("missing no-op message:\n%s", output)
	}
	if !bytes.Equal(pdftest.ReadFile(t, path), first) {
		t.Fatal("no-op run changed the PDF")
	}
	if !bytes.Equal(pdftest.ReadFile(t, path+"_original"), backup) {
		t.Fatal("no-op run changed the backup")
	}
}

func TestFN2FMCompact(t *testing.T) {
	dir := t.TempDir()
	name := "Score ~ JoRu[C].pdf"
	path := filepath.Join(dir, name)
	pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	if output, err := runCLI(t, dir, t.TempDir(), "--yes", name); err != nil {
		t.Fatalf("initial update failed: %v\n%s", err, output)
	}
	output, err := runCLI(t, dir, t.TempDir(), "--compact", "--yes", name)
	if err != nil {
		t.Fatalf("compact failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "Compacted PDF; metadata already up to date") {
		t.Fatalf("missing compaction message:\n%s", output)
	}
	ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
	if ctx.Title != "Score ~ JoRu[C]" || ctx.Author != "John Rutter" {
		t.Fatalf("compacted metadata: title=%q author=%q", ctx.Title, ctx.Author)
	}
}

func TestFN2FMCompactWithMetadataChange(t *testing.T) {
	dir := t.TempDir()
	name := "Score ~ JoRu[C]+.pdf"
	path := filepath.Join(dir, name)
	pdftest.WriteFile(t, path, pdftest.ExistingInfoPDF(false))
	pdftest.WriteFile(t, filepath.Join(dir, "names.json"), []byte(`{"JoRu":"John Rutter"}`))

	output, err := runCLI(t, dir, t.TempDir(), "--compact", "--yes", name)
	if err != nil {
		t.Fatalf("compact failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "Updated and compacted PDF metadata") {
		t.Fatalf("missing compaction message:\n%s", output)
	}
	ctx := pdftest.ReadPDF(t, pdftest.ReadFile(t, path), pdfmeta.Configuration())
	if ctx.Title != "Score ~ JoRu[C]+" || ctx.Author != "John Rutter" || ctx.Keywords != "keysf:0, keymi:0, With Accompaniment" {
		t.Fatalf("compacted metadata: title=%q author=%q keywords=%q", ctx.Title, ctx.Author, ctx.Keywords)
	}
}
