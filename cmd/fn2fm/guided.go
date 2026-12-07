package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Dangthrimble/forscore-metadata/internal/filename"
	"github.com/Dangthrimble/forscore-metadata/internal/names"
	"github.com/Dangthrimble/forscore-metadata/internal/namesedit"
	"github.com/Dangthrimble/forscore-metadata/internal/pdfmeta"
)

type renameFlags struct {
	names   string
	genres  string
	subject string
	open    bool
	edit    bool
	help    bool
	file    string
}

func parseRenameArgs(args []string) (renameFlags, error) {
	flags := renameFlags{edit: true}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--names" || arg == "--genres" || arg == "--subject":
			if i+1 >= len(args) {
				return flags, usageError{fmt.Errorf("%s requires a value", arg)}
			}
			i++
			switch arg {
			case "--names":
				flags.names = args[i]
			case "--genres":
				flags.genres = args[i]
			case "--subject":
				flags.subject = args[i]
			}
		case strings.HasPrefix(arg, "--names="):
			flags.names = strings.TrimPrefix(arg, "--names=")
		case strings.HasPrefix(arg, "--genres="):
			flags.genres = strings.TrimPrefix(arg, "--genres=")
		case strings.HasPrefix(arg, "--subject="):
			flags.subject = strings.TrimPrefix(arg, "--subject=")
		case arg == "--open":
			flags.open = true
		case arg == "--edit":
			flags.edit = true
		case arg == "--no-edit":
			flags.edit = false
		case arg == "--help" || arg == "-h":
			flags.help = true
		case arg == "--":
			rest := args[i+1:]
			if len(rest) != 1 {
				return flags, usageError{fmt.Errorf("usage: fn2fm rename [flags] <file.pdf>")}
			}
			if flags.file != "" {
				return flags, usageError{fmt.Errorf("only one PDF can be named at a time")}
			}
			flags.file = rest[0]
			i = len(args)
		case strings.HasPrefix(arg, "-"):
			return flags, usageError{fmt.Errorf("unknown flag %s", arg)}
		default:
			if flags.file != "" {
				return flags, usageError{fmt.Errorf("only one PDF can be named at a time")}
			}
			flags.file = arg
		}
	}
	if flags.help {
		return flags, nil
	}
	if flags.file == "" {
		return flags, usageError{fmt.Errorf("usage: fn2fm rename [flags] <file.pdf>")}
	}
	return flags, nil
}

func runRename(args []string) error {
	flags, err := parseRenameArgs(args)
	if err != nil {
		return err
	}
	if flags.help {
		printUsage()
		return nil
	}
	if err := validateGuidedFile(flags.file); err != nil {
		return err
	}

	choice, err := names.EffectiveSubject(flags.subject)
	if err != nil {
		return fmt.Errorf("unable to resolve subject mode: %w", err)
	}
	if flags.genres != "" && choice.Mode != names.SubjectGenres {
		return usageError{fmt.Errorf("--genres applies when subject is genres")}
	}

	if flags.open || flags.edit {
		if err := openInViewer(flags.file); err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm rename: could not open %q: %v\n", flags.file, err)
		}
	}

	reader := bufio.NewReader(os.Stdin)
	namesPath, genresPath := "", ""
	if flags.edit {
		namesPath, genresPath, err = editDictionaries(flags, choice, reader, os.Stdout)
		if err != nil {
			return err
		}
	}

	var namesDict *names.Dictionary
	if namesPath != "" {
		namesDict, err = loadEditedDictionary("names.json", namesPath)
	} else {
		namesDict, err = loadDictionary("names.json", flags.names, names.ResolvePath)
	}
	if err != nil {
		return err
	}
	composers := namesDict.Entries
	subjects := composers
	subjectPrompt := "Arranger abbreviation(s)"
	subjectLabel := "Arranger(s)"
	if choice.Mode == names.SubjectGenres {
		var genresDict *names.Dictionary
		if genresPath != "" {
			genresDict, err = loadEditedDictionary("genres.json", genresPath)
		} else {
			genresDict, err = loadDictionary("genres.json", flags.genres, names.ResolveGenresPath)
		}
		if err != nil {
			return err
		}
		subjects = genresDict.Entries
		subjectPrompt = "Genre abbreviation(s)"
		subjectLabel = "Genre(s)"
	}

	prompter := &prompter{in: reader, out: os.Stdout}
	parts, parsed, err := prompter.collect(initialParts(flags.file), composers, subjects, subjectPrompt, subjectLabel)
	if err != nil {
		return err
	}
	stem, err := filename.BuildFilename(parts)
	if err != nil {
		return err
	}
	target := filepath.Join(filepath.Dir(flags.file), stem+".pdf")
	if err := checkRenameTargets(flags.file, target); err != nil {
		return err
	}

	printGuidedPreview(os.Stdout, flags.file, target, stem, parts.Version, parsed, subjectLabel)
	ok, err := prompter.confirm("Rename and update metadata?")
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("No files updated.")
		return nil
	}

	metadata := pdfmeta.Metadata{
		Title:    stem,
		Author:   parsed.Composers,
		Subject:  parsed.Subject,
		Keywords: pdfmeta.Keywords(parsed.Key.PDFMetadata, parsed.Accompaniment),
	}
	for {
		err := applyGuided(flags.file, target, metadata)
		if err == nil {
			return nil
		}
		var locked *fileInUseError
		if !errors.As(err, &locked) {
			return err
		}
		fmt.Fprintf(os.Stdout, "\nCannot rename or update the PDF: %v\n", err)
		retry, promptErr := prompter.confirmDefault(
			"The PDF is open in another program. fn2fm cannot close it for you; "+
				"close the PDF viewer yourself, then retry?", true)
		if promptErr != nil {
			return promptErr
		}
		if !retry {
			return fmt.Errorf("not renamed: the PDF is still open in another program; close the PDF viewer yourself and run the command again")
		}
		if err := checkRenameTargets(flags.file, target); err != nil {
			return err
		}
	}
}

func validateGuidedFile(path string) error {
	if strings.ContainsAny(path, "*?[") {
		return usageError{fmt.Errorf("fn2fm rename accepts one explicit PDF path; wildcards are not supported")}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file; symbolic links are not followed", path)
	}
	if !strings.EqualFold(filepath.Ext(path), ".pdf") {
		return fmt.Errorf("%q is not a PDF file", path)
	}
	return nil
}

func editDictionaries(flags renameFlags, choice names.SubjectChoice, in *bufio.Reader, out io.Writer) (string, string, error) {
	namesEditor, err := namesedit.Start(namesedit.Names, dictionaryArgs(flags.names))
	if err != nil {
		return "", "", fmt.Errorf("start names editor: %w", err)
	}
	editors := []*namesedit.Editor{namesEditor}
	if choice.Mode == names.SubjectGenres {
		genresEditor, err := namesedit.Start(namesedit.Genres, dictionaryArgs(flags.genres))
		if err != nil {
			_ = namesEditor.Close()
			return "", "", fmt.Errorf("start genres editor: %w", err)
		}
		editors = append(editors, genresEditor)
	}

	fmt.Fprintln(out, "\nDictionary editor(s) opened in the browser:")
	for _, editor := range editors {
		fmt.Fprintf(out, "  %s\n", editor.URL)
	}
	fmt.Fprintln(out, "Edit and save the dictionaries, then press Enter here to continue.")

	_, readErr := in.ReadString('\n')
	var closeErr error
	for _, editor := range editors {
		if err := editor.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return "", "", readErr
	}
	if errors.Is(readErr, io.EOF) {
		return "", "", errors.New("input ended")
	}
	if closeErr != nil {
		return "", "", fmt.Errorf("stop dictionary editor: %w", closeErr)
	}

	genresPath := ""
	if len(editors) > 1 {
		genresPath = editors[1].Path
	}
	return editors[0].Path, genresPath, nil
}

func dictionaryArgs(path string) []string {
	if path == "" {
		return nil
	}
	return []string{path}
}

func loadEditedDictionary(label, path string) (*names.Dictionary, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return names.NewEmpty(path), nil
	} else if err != nil {
		return nil, err
	}
	return loadDictionary(label, path, names.ResolvePath)
}

func initialParts(path string) filename.Parts {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	parts, err := filename.ParseParts(stem)
	if err == nil {
		return parts
	}
	return filename.Parts{Title: stem}
}

type prompter struct {
	in  *bufio.Reader
	out io.Writer
}

func (p *prompter) collect(initial filename.Parts, composers, subjects map[string]string, subjectPrompt, subjectLabel string) (filename.Parts, *filename.Parsed, error) {
	current := initial
	for {
		title, err := p.ask("Title", current.Title)
		if err != nil {
			return filename.Parts{}, nil, err
		}
		revision, err := p.ask("Revision (blank for initial, 2 or higher)", versionDefault(current.Version))
		if err != nil {
			return filename.Parts{}, nil, err
		}
		version, err := filename.ParseVersion(revision)
		if err != nil {
			current.Title = title
			fmt.Fprintf(p.out, "\nCannot use those details: %v\n\n", err)
			continue
		}
		composersValue, err := p.ask("Composer abbreviation(s), blank for none", current.Composers)
		if err != nil {
			return filename.Parts{}, nil, err
		}
		subject, err := p.ask(subjectPrompt+", blank for none", current.Subject)
		if err != nil {
			return filename.Parts{}, nil, err
		}
		key, err := p.ask("Key (C, F#m, 2b, 0; blank for none)", current.Key)
		if err != nil {
			return filename.Parts{}, nil, err
		}
		accompaniment, err := p.ask("Accompaniment (+ with, - without, blank for none)", current.Accompaniment)
		if err != nil {
			return filename.Parts{}, nil, err
		}

		parts := filename.Parts{
			Title:         title,
			Version:       version,
			Composers:     composersValue,
			Subject:       subject,
			Key:           key,
			Accompaniment: accompaniment,
		}
		current = parts
		stem, err := filename.BuildFilename(parts)
		if err != nil {
			fmt.Fprintf(p.out, "\nCannot use those details: %v\n\n", err)
			continue
		}
		parsed, problems := filename.Parse(stem+".pdf", composers, subjects, subjectLabel)
		if len(problems) > 0 {
			fmt.Fprintln(p.out, "\nCannot use those details:")
			for _, problem := range problems {
				fmt.Fprintf(p.out, "  - %v\n", problem)
			}
			fmt.Fprintln(p.out)
			continue
		}
		return parts, parsed, nil
	}
}

func versionDefault(version int) string {
	if version >= 2 {
		return fmt.Sprintf("%d", version)
	}
	return ""
}

func (p *prompter) ask(label, current string) (string, error) {
	prompt := label
	if current != "" {
		prompt += fmt.Sprintf(" [%s; !clear to remove]", current)
	}
	fmt.Fprintf(p.out, "%s: ", prompt)
	line, err := p.readLine()
	if err != nil {
		return "", err
	}
	if line == "!clear" {
		return "", nil
	}
	if line == "" {
		return current, nil
	}
	return line, nil
}

func (p *prompter) confirm(question string) (bool, error) {
	return p.confirmDefault(question, false)
}

func (p *prompter) confirmDefault(question string, defaultYes bool) (bool, error) {
	suffix := " [y/N] "
	if defaultYes {
		suffix = " [Y/n] "
	}
	fmt.Fprintf(p.out, "%s%s", question, suffix)
	line, err := p.readLine()
	if err != nil {
		return false, err
	}
	if line == "" {
		return defaultYes, nil
	}
	answer := strings.ToLower(line)
	return answer == "y" || answer == "yes", nil
}

func (p *prompter) readLine() (string, error) {
	line, err := p.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if errors.Is(err, io.EOF) && line == "" {
		return "", errors.New("input ended")
	}
	return line, nil
}

func printGuidedPreview(out io.Writer, oldPath, target, stem string, version int, parsed *filename.Parsed, subjectLabel string) {
	fmt.Fprintf(out, "\nProposed filename: %q\n", filepath.Base(target))
	if oldPath != target {
		fmt.Fprintf(out, "Rename: %q -> %q\n", filepath.Base(oldPath), filepath.Base(target))
	} else {
		fmt.Fprintln(out, "Rename: not needed")
	}
	fmt.Fprintf(out, "         Title: %q\n", stem)
	if version >= 2 {
		fmt.Fprintf(out, "      Revision: v%d\n", version)
	}
	fmt.Fprintf(out, "    Composer(s): %q\n", parsed.Composers)
	fmt.Fprintf(out, "      %s: %q\n", subjectLabel, parsed.Subject)
	rawKey := parsed.Key.Raw
	if rawKey == "" {
		rawKey = "[]"
	} else {
		rawKey = "[" + rawKey + "]"
	}
	pdfKey := parsed.Key.PDFMetadata
	if pdfKey == "" {
		pdfKey = "none"
	}
	fmt.Fprintf(out, "             Key: %s  [filename: %s; PDF: %s]\n", parsed.Key.Display, rawKey, pdfKey)
	fmt.Fprintf(out, "  Accompaniment: %q\n\n", parsed.Accompaniment)
}

// fileInUseError marks a guided failure where the PDF is back at its original
// path, so the caller can offer a retry without losing the entered fields.
type fileInUseError struct{ err error }

func (e *fileInUseError) Error() string { return e.err.Error() }
func (e *fileInUseError) Unwrap() error { return e.err }

func retryableFileInUse(err error) error {
	if isFileInUse(err) {
		return &fileInUseError{err: err}
	}
	return err
}

func applyGuided(oldPath, target string, metadata pdfmeta.Metadata) error {
	rollback, err := renameWithBackup(oldPath, target)
	if err != nil {
		return retryableFileInUse(err)
	}
	plan, err := pdfmeta.Prepare(target, metadata, false)
	if err != nil {
		return rollbackGuided(err, rollback)
	}
	if plan.NoChange {
		if oldPath != target {
			fmt.Printf("Renamed %q to %q; metadata already up to date.\n", filepath.Base(oldPath), filepath.Base(target))
		} else {
			fmt.Println("Metadata already up to date; no update needed.")
		}
		return nil
	}
	if err := plan.Write(); err != nil {
		return rollbackGuided(err, rollback)
	}
	if plan.BackupExists {
		fmt.Printf("Updated PDF metadata: %q; existing original retained: %q\n", target, plan.BackupPath)
	} else {
		fmt.Printf("Updated PDF metadata: %q; original retained as: %q\n", target, plan.BackupPath)
	}
	return nil
}

func rollbackGuided(err error, rollback func() error) error {
	if rollbackErr := rollback(); rollbackErr != nil {
		return fmt.Errorf("%w; rollback failed: %v", err, rollbackErr)
	}
	return retryableFileInUse(err)
}

func checkRenameTargets(oldPath, target string) error {
	if oldPath == target {
		return nil
	}
	if err := checkRenameTarget(oldPath, target); err != nil {
		return err
	}
	oldBackup := oldPath + "_original"
	targetBackup := target + "_original"
	if _, err := os.Lstat(oldBackup); err == nil {
		if _, err := os.Lstat(targetBackup); err == nil {
			return fmt.Errorf("destination backup already exists: %q", targetBackup)
		} else if !os.IsNotExist(err) {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func renameWithBackup(oldPath, target string) (func() error, error) {
	if oldPath == target {
		return func() error { return nil }, nil
	}
	oldBackup := oldPath + "_original"
	targetBackup := target + "_original"
	movedBackup := false
	if _, err := os.Lstat(oldBackup); err == nil {
		if err := os.Rename(oldBackup, targetBackup); err != nil {
			return nil, fmt.Errorf("rename backup: %w", err)
		}
		movedBackup = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := renameFile(oldPath, target); err != nil {
		if movedBackup {
			if restoreErr := os.Rename(targetBackup, oldBackup); restoreErr != nil {
				return nil, fmt.Errorf("%w; restore backup: %v", err, restoreErr)
			}
		}
		return nil, err
	}
	return func() error {
		if err := renameFile(target, oldPath); err != nil {
			return err
		}
		if movedBackup {
			if err := os.Rename(targetBackup, oldBackup); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

func checkRenameTarget(oldPath, target string) error {
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	oldInfo, err := os.Lstat(oldPath)
	if err == nil && os.SameFile(info, oldInfo) {
		return nil
	}
	return fmt.Errorf("destination already exists: %q", target)
}

func renameFile(oldPath, target string) error {
	if oldPath == target {
		return nil
	}
	if err := checkRenameTarget(oldPath, target); err != nil {
		return err
	}
	return os.Rename(oldPath, target)
}

func openInViewer(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Run()
}
