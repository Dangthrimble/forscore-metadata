package filename

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	validExtension       = ".pdf"
	metadataPrefix       = "~"
	arrangersPrefix      = "_"
	keyPrefix            = "["
	keySuffix            = "]"
	withAccompaniment    = "+"
	withoutAccompaniment = "-"
)

const (
	minPrintASCII     = '\u0020'        // Minimum printable ASCII value
	maxPrintASCII     = '\u007E'        // Maximum printable ASCII value
	charactersToAvoid = "\"*./:;<>?\\|" // Characters to avoid according to cloud storage
)

// ValidateFilenameAndExtension checks that path basenames are PDF score
// filenames and returns the stem (filename without the .pdf extension).
func ValidateFilenameAndExtension(pathWithExt string) (string, error) {

	// Only the filename is required, so any path prefixing the filename needs
	// to be removed.
	pathWithExt = filepath.Base(pathWithExt)

	// The extension is case-insensitive on the filesystems most users have.
	ext := filepath.Ext(pathWithExt)
	if !strings.EqualFold(ext, validExtension) {
		return "", fmt.Errorf("%q is not a PDF file", pathWithExt)
	}
	stem := strings.TrimSuffix(pathWithExt, ext)

	// If the filename has leading or trailing spaces, it may not be supported
	// by cloud storage.
	if stem != strings.Trim(stem, " ") {
		return "", fmt.Errorf("%q has leading or trailing spaces", stem)
	}

	// forScore compresses runs of spaces when it fetches the title from a
	// filename, so reject them rather than allowing the imported Title to
	// differ from the filename. Spaces inside the key brackets are ignored
	// because an empty key may be written as "[   ]".
	if containsConsecutiveSpacesOutsideKey(stem) {
		return "", fmt.Errorf("%q contains consecutive spaces", stem)
	}

	// If the filename doesn't have a single instance of metadataPrefix, the
	// metadata cannot be reliably parsed.
	if strings.Count(stem, metadataPrefix) != 1 {
		return "", fmt.Errorf("%q must have a single %q in the filename to allow metadata to be parsed", pathWithExt, metadataPrefix)
	}

	// To avoid any complications with internationalisation, ensure the filename
	// is composed of 7-bit ASCII printable characters, excluding
	// charactersToAvoid.
	var invalid []string
	seen := map[rune]bool{}
	for i, w := 0, 0; i < len(stem); i += w {
		r, width := utf8.DecodeRuneInString(stem[i:])
		w = width
		if (r >= minPrintASCII && r <= maxPrintASCII) && !strings.ContainsRune(charactersToAvoid, r) {
			continue
		}
		if !seen[r] {
			seen[r] = true
			invalid = append(invalid, fmt.Sprintf("%q at position %d", string(r), i+1))
		}
	}
	if len(invalid) > 0 {
		return "", fmt.Errorf("%q contains invalid characters: %s", stem, strings.Join(invalid, ", "))
	}

	return stem, nil
}

func containsConsecutiveSpacesOutsideKey(stem string) bool {
	keyStart := strings.Index(stem, keyPrefix)
	keyEnd := strings.Index(stem, keySuffix)
	if keyStart >= 0 && keyEnd > keyStart {
		return strings.Contains(stem[:keyStart], "  ") ||
			strings.Contains(stem[keyEnd+1:], "  ")
	}
	return strings.Contains(stem, "  ")
}

func ValidateMetadataTags(stem string) (string, error) {

	var metadata string // Song's metadata embedded in the filename

	// The metadata needs to be isolated to ensure it contains the correct
	// quantity of each tag.
	splitStem := strings.Split(stem, metadataPrefix)
	if len(splitStem) != 2 {
		return "", fmt.Errorf("%q must have a single %q in the filename to allow metadata to be parsed", stem, metadataPrefix)
	}
	metadata = strings.Trim(splitStem[1], " ")

	// The metadata cannot be parsed if it contains the incorrect quantity of
	// each tag.
	if strings.Count(metadata, arrangersPrefix) > 1 ||
		strings.Count(metadata, keyPrefix) != 1 ||
		strings.Count(metadata, keySuffix) != 1 {
		return "", fmt.Errorf("wrong number of metadata tags")
	}

	// The tag locations are required to determine whether any
	// arrangers are included and to ensure the tags are in the correct order.
	arrangersLoc := strings.Index(metadata, arrangersPrefix)
	keyLoc := strings.Index(metadata, keyPrefix)
	keyEndLoc := strings.Index(metadata, keySuffix)

	// If arrangersPrefix is after keyPrefix, or keyPrefix is after keySuffix, the
	// metadata cannot be parsed. An absent arrangersPrefix is -1 and sorts before
	// keyPrefix.
	if (arrangersLoc > keyLoc) || (keyLoc > keyEndLoc) {
		return "", fmt.Errorf("metadata tags in wrong order")
	}

	return metadata, nil
}

func ParseComposers(metadata string, abbreviations map[string]string) (string, error) {

	var splitMetadata []string // Metadata split into slices

	// Need to isolate the Composers' metadata to use as a key for composers.
	if strings.Contains(metadata, arrangersPrefix) {
		// The Composers' metadata is before the arrangersPrefix.
		splitMetadata = strings.Split(metadata, arrangersPrefix)
	} else {
		// The Composers' metadata is before the keyPrefix.
		splitMetadata = strings.Split(metadata, keyPrefix)
	}

	return lookupAbbreviation(splitMetadata[0], abbreviations)
}

func ParseArrangers(metadata string, abbreviations map[string]string) (string, error) {

	var (
		splitMetadata []string // Metadata split into slices
	)
	// There can be no arrangers if the arrangersPrefix is not present.
	if !strings.Contains(metadata, arrangersPrefix) {
		return "", nil
	}

	// Need to isolate the Arrangers' metadata to use as a key for arrangers.
	// The Arrangers' metadata is after the arrangersPrefix ...
	splitMetadata = strings.Split(metadata, arrangersPrefix)
	// ... and before the keyPrefix
	splitMetadata = strings.Split(splitMetadata[1], keyPrefix)

	return lookupAbbreviation(splitMetadata[0], abbreviations)
}

func lookupAbbreviation(abbreviation string, abbreviations map[string]string) (string, error) {

	var (
		ok   bool
		name string // Name(s) of composer(s) or arranger(s)
	)

	abbreviation = strings.Trim(abbreviation, " ")
	if len(abbreviation) == 0 {
		return "", nil
	}

	name, ok = abbreviations[abbreviation]
	if !ok {
		return "", fmt.Errorf("%q not found", abbreviation)
	}

	return strings.TrimSpace(name), nil
}

// KeyInfo describes the key signature requested by the filename and the PDF
// metadata that will represent it.
type KeyInfo struct {
	Raw         string
	Display     string
	PDFMetadata string
}

var keyInfos = buildKeyInfos()

func buildKeyInfos() map[string]KeyInfo {
	infos := map[string]KeyInfo{
		"": {Raw: "", Display: "not specified"},
	}
	add := func(raw string, sharpsFlats, minor int) {
		mode := "major"
		display := raw
		if strings.HasSuffix(display, "m") {
			display = strings.TrimSuffix(display, "m")
			mode = "minor"
		}
		display = strings.ReplaceAll(display, "#", "♯")
		display = strings.ReplaceAll(display, "b", "♭")
		infos[raw] = KeyInfo{
			Raw:         raw,
			Display:     display + " " + mode,
			PDFMetadata: fmt.Sprintf("keysf:%d, keymi:%d", sharpsFlats, minor),
		}
	}
	add("Cb", -7, 0)
	add("Abm", -7, 1)
	add("Gb", -6, 0)
	add("Ebm", -6, 1)
	add("Db", -5, 0)
	add("Bbm", -5, 1)
	add("Ab", -4, 0)
	add("Fm", -4, 1)
	add("Eb", -3, 0)
	add("Cm", -3, 1)
	add("Bb", -2, 0)
	add("Gm", -2, 1)
	add("F", -1, 0)
	add("Dm", -1, 1)
	add("C", 0, 0)
	add("Am", 0, 1)
	add("G", 1, 0)
	add("Em", 1, 1)
	add("D", 2, 0)
	add("Bm", 2, 1)
	add("A", 3, 0)
	add("F#m", 3, 1)
	add("E", 4, 0)
	add("C#m", 4, 1)
	add("B", 5, 0)
	add("G#m", 5, 1)
	add("F#", 6, 0)
	add("D#m", 6, 1)
	add("C#", 7, 0)
	add("A#m", 7, 1)
	for n := 1; n <= 7; n++ {
		infos[fmt.Sprintf("%d#", n)] = KeyInfo{
			Raw:     fmt.Sprintf("%d#", n),
			Display: fmt.Sprintf("%d sharps, key not specified", n),
		}
		infos[fmt.Sprintf("%db", n)] = KeyInfo{
			Raw:     fmt.Sprintf("%db", n),
			Display: fmt.Sprintf("%d flats, key not specified", n),
		}
	}
	infos["0"] = KeyInfo{Raw: "0", Display: "no sharps or flats, key not specified"}
	return infos
}

func ParseKeyInfo(metadata string) (KeyInfo, error) {
	splitMetadata := strings.Split(metadata, keyPrefix)
	splitMetadata = strings.Split(splitMetadata[1], keySuffix)
	raw := strings.Trim(splitMetadata[0], " ")
	info, ok := keyInfos[raw]
	if !ok {
		return KeyInfo{}, fmt.Errorf("%q is not a valid key signature", raw)
	}
	return info, nil
}

// ParseKey returns the PDF key metadata for the filename's key signature.
func ParseKey(metadata string) (string, error) {
	info, err := ParseKeyInfo(metadata)
	if err != nil {
		return "", err
	}
	return info.PDFMetadata, nil
}

func ParseAccompaniment(metadata string) (string, error) {

	var (
		splitMetadata []string // Metadata split into slices
		accMetadata   string   // Metadata indicating whether or not the song has an accompaniment
	)

	// The Accompaniment's metadata is a single character after the keySuffix.
	splitMetadata = strings.Split(metadata, keySuffix)
	accMetadata = strings.Trim(splitMetadata[1], " ")
	switch accMetadata {
	case withAccompaniment:
		return "With Accompaniment", nil
	case withoutAccompaniment:
		return "Without Accompaniment", nil
	case "":
		return "", nil
	default:
		return "", fmt.Errorf("%q is not valid for accompaniment", accMetadata)
	}
}

// Parsed holds the metadata extracted from a score filename.
type Parsed struct {
	Stem          string
	Composers     string
	Subject       string
	Key           KeyInfo
	Accompaniment string
}

// Parse validates a score filename and collects every independent metadata
// problem. Structural filename or tag errors stop further parsing.
func Parse(path string, composers, subjects map[string]string, subjectLabel string) (*Parsed, []error) {
	stem, err := ValidateFilenameAndExtension(path)
	if err != nil {
		return nil, []error{err}
	}
	metadata, err := ValidateMetadataTags(stem)
	if err != nil {
		return nil, []error{err}
	}

	parsed := &Parsed{Stem: stem}
	var problems []error

	parsed.Composers, err = ParseComposers(metadata, composers)
	if err != nil {
		problems = append(problems, fmt.Errorf("composer: %w", err))
	}
	parsed.Subject, err = ParseArrangers(metadata, subjects)
	if err != nil {
		problems = append(problems, fmt.Errorf("%s: %w", strings.ToLower(subjectLabel), err))
	}
	parsed.Key, err = ParseKeyInfo(metadata)
	if err != nil {
		problems = append(problems, fmt.Errorf("key: %w", err))
	}
	parsed.Accompaniment, err = ParseAccompaniment(metadata)
	if err != nil {
		problems = append(problems, fmt.Errorf("accompaniment: %w", err))
	}
	return parsed, problems
}
