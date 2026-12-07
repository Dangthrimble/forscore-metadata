/*
Fn2fm parses the filename of a music score in PDF format, deriving and writing
PDF metadata to that file that can subsequently be fetched by forScore
[https://forscore.co/].
It uses specific characters to deliniate the metadata embedded in the filename.
It requires a JSON file names.json (by default in the folder from which it is
invoked), or a configured / --names path. PDF Subject is arrangers unless the
user or the scores folder selects genres, which then also uses genres.json.

Usage:

	fn2fm [flags] [file ...]
	fn2fm rename [flags] <file.pdf>
	fn2fm names [path]
	fn2fm genres [path]
	fn2fm subject [arrangers|genres] [--library]
	fn2fm --version
*/
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/Dangthrimble/forscore-metadata/internal/filelist"
	"github.com/Dangthrimble/forscore-metadata/internal/filename"
	"github.com/Dangthrimble/forscore-metadata/internal/names"
	"github.com/Dangthrimble/forscore-metadata/internal/namesedit"
	"github.com/Dangthrimble/forscore-metadata/internal/pdfmeta"
	"github.com/Dangthrimble/forscore-metadata/internal/version"
)

type usageError struct {
	err error
}

func (e usageError) Error() string { return e.err.Error() }

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Printf("fn2fm %s\n", version.String())
		return
	}

	if len(os.Args) >= 2 && os.Args[1] == "names" {
		if err := namesedit.Run(namesedit.Names, os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm names: %v\n", err)
			if errors.Is(err, namesedit.ErrUsage) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "genres" {
		if err := namesedit.Run(namesedit.Genres, os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm genres: %v\n", err)
			if errors.Is(err, namesedit.ErrUsage) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "subject" {
		if err := runSubject(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm subject: %v\n", err)
			var usage usageError
			if errors.As(err, &usage) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && (os.Args[1] == "rename" || os.Args[1] == "new") {
		command := os.Args[1]
		if err := runRename(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm %s: %v\n", command, err)
			var usage usageError
			if errors.As(err, &usage) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}

	flags, files := parseArgs(os.Args[1:])
	choice, err := names.EffectiveSubject(flags.subject)
	if err != nil {
		fmt.Printf("Unable to resolve subject mode: %v\n", err)
		os.Exit(1)
	}
	if flags.genres != "" && choice.Mode != names.SubjectGenres {
		fmt.Fprintln(os.Stderr, "fn2fm: --genres applies when subject is genres")
		os.Exit(2)
	}

	namesDict, err := loadDictionary("names.json", flags.names, names.ResolvePath)
	if err != nil {
		os.Exit(1)
	}
	abbreviations := namesDict.Entries
	slotDict := abbreviations
	slotLabel := "Arranger(s)"
	if choice.Mode == names.SubjectGenres {
		genresDict, err := loadDictionary("genres.json", flags.genres, names.ResolveGenresPath)
		if err != nil {
			os.Exit(1)
		}
		slotDict = genresDict.Entries
		slotLabel = "Genre(s)"
	}

	expanded, err := filelist.Expand(files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fn2fm: %v\n", err)
		os.Exit(1)
	}
	if len(expanded) == 0 {
		fmt.Fprintln(os.Stderr, "fn2fm: no input files")
		os.Exit(2)
	}

	results := make([]fileResult, 0, len(expanded))
	for _, file := range expanded {
		result := processFile(file, abbreviations, slotDict, slotLabel, flags.compact)
		printResult(result, slotLabel)
		results = append(results, result)
	}
	if len(expanded) == 1 && len(results[0].problems) > 0 && offerGuided(flags, expanded[0]) {
		return
	}

	rejected, failed, upToDate := 0, 0, 0
	var ready []fileResult
	for _, result := range results {
		switch {
		case len(result.problems) > 0:
			rejected++
		case result.pdfErr != "":
			failed++
		case result.plan != nil:
			if result.plan.NoChange && !result.plan.Compact {
				upToDate++
			} else {
				ready = append(ready, result)
			}
		}
	}

	if len(ready) == 0 {
		fmt.Printf("No PDFs updated; %d already up to date; %d rejected; %d failed.\n", upToDate, rejected, failed)
		if rejected+failed > 0 {
			os.Exit(1)
		}
		return
	}

	fmt.Printf("%d PDF(s) need updating; %d already up to date; %d rejected; %d failed.\n", len(ready), upToDate, rejected, failed)
	if !flags.yes {
		if !stdinIsTerminal() {
			fmt.Fprintln(os.Stderr, "fn2fm: refusing to update without confirmation; use --yes")
			os.Exit(1)
		}
		ok, err := confirm(fmt.Sprintf("Update %d PDFs? [y/N] ", len(ready)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "fn2fm: %v\n", err)
			os.Exit(1)
		}
		if !ok {
			fmt.Println("No files updated.")
			if rejected+failed > 0 {
				os.Exit(1)
			}
			return
		}
	}

	updated, compacted := 0, 0
	for _, result := range ready {
		if err := result.plan.Write(); err != nil {
			fmt.Printf("  ERROR: unable to update %q: %v\n", result.path, err)
			failed++
			continue
		}
		action := "Updated PDF metadata"
		if result.plan.Compact {
			if result.plan.NoChange {
				action = "Compacted PDF; metadata already up to date"
			} else {
				action = "Updated and compacted PDF metadata"
			}
			compacted++
		}
		if result.plan.BackupExists {
			fmt.Printf("  %s: %q; existing original retained: %q\n", action, result.path, result.plan.BackupPath)
		} else {
			fmt.Printf("  %s: %q; original retained as: %q\n", action, result.path, result.plan.BackupPath)
		}
		updated++
	}
	fmt.Printf("Updated %d PDF(s); compacted %d; %d already up to date; %d rejected; %d failed.\n", updated, compacted, upToDate, rejected, failed)
	if rejected+failed > 0 {
		os.Exit(1)
	}
}

type fileResult struct {
	path     string
	parsed   *filename.Parsed
	metadata pdfmeta.Metadata
	plan     *pdfmeta.Plan
	problems []string
	pdfErr   string
}

func processFile(path string, composers, subjects map[string]string, subjectLabel string, compact bool) fileResult {
	result := fileResult{path: path}
	parsed, problems := filename.Parse(path, composers, subjects, subjectLabel)
	if len(problems) > 0 {
		for _, problem := range problems {
			result.problems = append(result.problems, problem.Error())
		}
		return result
	}
	result.parsed = parsed
	result.metadata = pdfmeta.Metadata{
		Title:    parsed.Stem,
		Author:   parsed.Composers,
		Subject:  parsed.Subject,
		Keywords: pdfmeta.Keywords(parsed.Key.PDFMetadata, parsed.Accompaniment),
	}
	plan, err := pdfmeta.Prepare(path, result.metadata, compact)
	if err != nil {
		result.pdfErr = err.Error()
		return result
	}
	result.plan = plan
	return result
}

func printResult(result fileResult, subjectLabel string) {
	defer fmt.Println()
	fmt.Printf("Parsing %q...\n", result.path)
	if len(result.problems) > 0 {
		fmt.Println("  Cannot parse this filename:")
		for _, problem := range result.problems {
			fmt.Printf("    - %s\n", problem)
		}
		return
	}
	if result.parsed == nil {
		return
	}

	fmt.Printf("    Composer(s): %q\n", result.parsed.Composers)
	fmt.Printf("    %s: %q\n", subjectLabel, result.parsed.Subject)
	rawKey := result.parsed.Key.Raw
	if rawKey == "" {
		rawKey = "[]"
	} else {
		rawKey = "[" + rawKey + "]"
	}
	pdfKey := result.parsed.Key.PDFMetadata
	if pdfKey == "" {
		pdfKey = "none"
	}
	fmt.Printf("            Key: %s  [filename: %s; PDF: %s]\n", result.parsed.Key.Display, rawKey, pdfKey)
	fmt.Printf("  Accompaniment: %q\n", result.parsed.Accompaniment)

	if result.pdfErr != "" {
		fmt.Printf("  Cannot update this PDF: %s\n", result.pdfErr)
		return
	}
	if result.plan != nil {
		if result.plan.NoChange && !result.plan.Compact {
			fmt.Println("  Already up to date; no update needed.")
			return
		}
		if result.plan.BackupExists {
			fmt.Printf("  Existing original retained: %q\n", result.plan.BackupPath)
		} else {
			fmt.Printf("  Original will be retained as: %q\n", result.plan.BackupPath)
		}
		switch {
		case result.plan.NoChange:
			fmt.Println("  Would compact the PDF; metadata already up to date.")
		case result.plan.Compact:
			fmt.Println("  Would update metadata and compact the PDF.")
		default:
			fmt.Println("  Ready to update PDF metadata.")
		}
	}
}

func offerGuided(flags runFlags, file string) bool {
	fmt.Fprintf(os.Stderr, "\nTo build a filename interactively, run:\n  fn2fm rename %q\n", file)
	if !stdinIsTerminal() {
		return false
	}
	ok, err := confirm("Start guided naming now? [y/N] ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fn2fm: %v\n", err)
		return false
	}
	if !ok {
		return false
	}
	if err := runRename(guidedArgs(flags, file)); err != nil {
		fmt.Fprintf(os.Stderr, "fn2fm rename: %v\n", err)
		var usage usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
	return true
}

func guidedArgs(flags runFlags, file string) []string {
	var args []string
	if flags.names != "" {
		args = append(args, "--names", flags.names)
	}
	if flags.genres != "" {
		args = append(args, "--genres", flags.genres)
	}
	if flags.subject != "" {
		args = append(args, "--subject", flags.subject)
	}
	return append(args, file)
}

func stdinIsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func confirm(question string) (bool, error) {
	fmt.Print(question)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

type runFlags struct {
	names   string
	genres  string
	subject string
	compact bool
	yes     bool
}

func parseArgs(args []string) (runFlags, []string) {
	var flags runFlags
	var files []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--names" || arg == "--genres" || arg == "--subject":
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, "fn2fm: %s requires a value\n", arg)
				os.Exit(2)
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
		case arg == "--compact":
			flags.compact = true
		case arg == "--yes" || arg == "-y":
			flags.yes = true
		case arg == "--help" || arg == "-h":
			printUsage()
			os.Exit(0)
		case arg == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(os.Stderr, "fn2fm: unknown flag %s\n", arg)
			os.Exit(2)
		default:
			files = append(files, arg)
		}
	}
	return flags, files
}

func loadDictionary(label, flag string, resolve func(string) (string, error)) (*names.Dictionary, error) {
	path, err := resolve(flag)
	if err != nil {
		fmt.Printf("Unable to resolve %s path: %v\n", label, err)
		return nil, err
	}
	dict, err := names.Load(path)
	if err != nil {
		// Match prior behaviour: log the underlying error for missing/unreadable files.
		if !strings.Contains(err.Error(), "invalid ") {
			log.Println(err)
		}
		fmt.Printf("Unable to load %s: %v\n", label, err)
		return nil, err
	}
	for _, warning := range dict.Warnings {
		log.Println(warning)
	}
	return dict, nil
}

func runSubject(args []string) error {
	library := false
	var mode string
	for _, arg := range args {
		switch {
		case arg == "--library":
			library = true
		case arg == "--help" || arg == "-h":
			printUsage()
			return nil
		case strings.HasPrefix(arg, "-"):
			return usageError{fmt.Errorf("unknown flag %s", arg)}
		default:
			if mode != "" {
				return usageError{fmt.Errorf("usage: fn2fm subject [arrangers|genres] [--library]")}
			}
			mode = arg
		}
	}
	if library && mode == "" {
		return usageError{fmt.Errorf("--library requires arrangers or genres")}
	}
	if mode != "" {
		if library {
			if err := names.SetLibrarySubject(mode); err != nil {
				return err
			}
			fmt.Printf("Saved library subject: %s\n", strings.TrimSpace(mode))
		} else {
			if err := names.SetUserSubject(mode); err != nil {
				return err
			}
			fmt.Printf("Saved user subject: %s\n", strings.TrimSpace(mode))
		}
	}
	choice, err := names.EffectiveSubject("")
	if err != nil {
		return err
	}
	fmt.Printf("Effective subject: %s\n", choice.Label())
	return nil
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage:
  fn2fm [--names path] [--genres path] [--subject arrangers|genres] [--compact] [--yes] [file ...]
  fn2fm rename [--names path] [--genres path] [--subject arrangers|genres] [--open] [--no-edit] <file.pdf>
  fn2fm names [path]
  fn2fm genres [path]
  fn2fm subject [arrangers|genres] [--library]
  fn2fm --version

Files may be explicit paths, directories, or quoted glob patterns such as '*.pdf'.
Unquoted *.pdf is expanded by the shell before fn2fm runs. A directory contributes
the PDF files directly inside it.

The preview is always shown before writing. --yes skips the interactive update
confirmation; non-interactive use without --yes refuses to write.
--compact rewrites each PDF to remove old incremental revisions.

fn2fm rename prompts for the fields used to build a filename, validates them,
previews the result, then renames one PDF and writes its metadata on
confirmation. By default --edit opens the PDF, then the dictionary editor(s);
save, then press Enter to continue. --no-edit skips the editors and only opens
the PDF when --open is also given. On Windows, if a viewer keeps the PDF open,
fn2fm asks you to close it and retries. fn2fm new remains an alias for fn2fm
rename.

Loads composer abbreviations from names.json in the current folder, a path saved
via the names editor, or --names for a single run. PDF Subject is arrangers by
default (Cambrensis uses that slot for arrangers, not genres). Choose genres
with --subject, a saved user setting, or ./fn2fm.json. Genres mode loads
genres.json the same way, and only then.
`)
}
