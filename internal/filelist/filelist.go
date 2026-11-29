// Package filelist expands file arguments, literal globs and directories into
// a deterministic list of PDF candidates.
package filelist

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Expand turns explicit files, directories and literal glob patterns into a
// sorted, de-duplicated list. Directories are searched for PDFs directly inside
// them. A pattern with no PDF matches is an error.
func Expand(args []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string

	add := func(path string) error {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if seen[abs] {
			return nil
		}
		seen[abs] = true
		out = append(out, path)
		return nil
	}

	for _, arg := range args {
		info, err := os.Lstat(arg)
		switch {
		case err == nil && info.IsDir():
			matches, err := directoryPDFs(arg)
			if err != nil {
				return nil, err
			}
			if len(matches) == 0 {
				return nil, fmt.Errorf("no PDF files in directory %q", arg)
			}
			for _, match := range matches {
				if err := add(match); err != nil {
					return nil, err
				}
			}
		case err == nil:
			if err := add(arg); err != nil {
				return nil, err
			}
		case os.IsNotExist(err) && hasGlobMeta(arg):
			matches, err := globPDFs(arg)
			if err != nil {
				return nil, err
			}
			if len(matches) == 0 {
				return nil, fmt.Errorf("no PDF files matched %q", arg)
			}
			for _, match := range matches {
				if err := add(match); err != nil {
					return nil, err
				}
			}
		default:
			// Missing explicit files are reported by the processing phase.
			if err := add(arg); err != nil {
				return nil, err
			}
		}
	}

	sort.Strings(out)
	return out, nil
}

func directoryPDFs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			continue
		}
		if isPDF(name) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out, nil
}

func globPDFs(pattern string) ([]string, error) {
	dir, base := filepath.Split(pattern)
	if dir == "" {
		dir = "."
	}
	if strings.ContainsAny(dir, "*?[") {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		return filterPDFs(matches, pattern), nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	includeHidden := strings.HasPrefix(base, ".")
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") && !includeHidden {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			continue
		}
		matched, err := filepath.Match(strings.ToLower(base), strings.ToLower(name))
		if err != nil {
			return nil, err
		}
		if matched && isPDF(name) {
			out = append(out, filepath.Join(dir, name))
		}
	}
	return out, nil
}

func filterPDFs(paths []string, pattern string) []string {
	var out []string
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		if isPDF(path) {
			out = append(out, path)
		}
	}
	return out
}

func isPDF(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".pdf")
}

func hasGlobMeta(arg string) bool {
	return strings.ContainsAny(arg, "*?[")
}
