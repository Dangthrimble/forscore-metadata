package filename

import (
	"fmt"
	"strconv"
	"strings"
)

// Parts holds the raw fields used to construct a score filename. Composers and
// Subject are dictionary abbreviations; Key is the text inside the brackets.
type Parts struct {
	Title         string
	Version       int
	Composers     string
	Subject       string
	Key           string
	Accompaniment string
}

// BuildFilename constructs and validates a score filename stem from parts. The
// returned value excludes the ".pdf" extension.
func BuildFilename(parts Parts) (string, error) {
	title := strings.TrimSpace(parts.Title)
	if title == "" {
		return "", fmt.Errorf("title is required")
	}
	if parts.Version == 1 || parts.Version < 0 {
		return "", fmt.Errorf("revision must be blank or 2 or higher")
	}
	if _, _, ok := splitVersion(title); ok {
		return "", fmt.Errorf("title already ends with a revision; use the revision field")
	}
	if parts.Version >= 2 {
		title = fmt.Sprintf("%s (v%d)", title, parts.Version)
	}
	composers := strings.TrimSpace(parts.Composers)
	subject := strings.TrimSpace(parts.Subject)
	key := strings.TrimSpace(parts.Key)
	accompaniment := strings.TrimSpace(parts.Accompaniment)

	switch accompaniment {
	case "", withAccompaniment, withoutAccompaniment:
	default:
		return "", fmt.Errorf("accompaniment must be %q, %q or blank", withAccompaniment, withoutAccompaniment)
	}

	stem := title + " " + metadataPrefix + " " + composers
	if subject != "" {
		stem += arrangersPrefix + subject
	}
	stem += keyPrefix + key + keySuffix + accompaniment

	if _, err := ValidateFilenameAndExtension(stem + validExtension); err != nil {
		return "", err
	}
	return stem, nil
}

// ParseParts splits a validated filename stem back into its raw fields. It does
// not resolve dictionary abbreviations.
func ParseParts(stem string) (Parts, error) {
	metadata, err := ValidateMetadataTags(stem)
	if err != nil {
		return Parts{}, err
	}
	tilde := strings.Index(stem, metadataPrefix)
	if tilde < 0 {
		return Parts{}, fmt.Errorf("%q has no %q", stem, metadataPrefix)
	}

	keyStart := strings.Index(metadata, keyPrefix)
	keyEnd := strings.Index(metadata, keySuffix)
	if keyStart < 0 || keyEnd < keyStart {
		return Parts{}, fmt.Errorf("%q has no key brackets", stem)
	}

	beforeKey := strings.TrimSpace(metadata[:keyStart])
	title, version, _ := splitVersion(strings.TrimSpace(stem[:tilde]))
	parts := Parts{
		Title:         title,
		Version:       version,
		Key:           strings.TrimSpace(metadata[keyStart+1 : keyEnd]),
		Accompaniment: strings.TrimSpace(metadata[keyEnd+1:]),
	}
	if split := strings.Index(beforeKey, arrangersPrefix); split >= 0 {
		parts.Composers = strings.TrimSpace(beforeKey[:split])
		parts.Subject = strings.TrimSpace(beforeKey[split+1:])
	} else {
		parts.Composers = beforeKey
	}
	return parts, nil
}

// ParseVersion parses a revision entered by the user. A blank value means the
// initial version. Revisions start at 2; a leading v is accepted for convenience.
func ParseVersion(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	if strings.HasPrefix(value, "v") || strings.HasPrefix(value, "V") {
		value = value[1:]
	}
	if value == "" || strings.HasPrefix(value, "0") {
		return 0, fmt.Errorf("revision must be blank or 2 or higher")
	}
	version, err := strconv.Atoi(value)
	if err != nil || version < 2 {
		return 0, fmt.Errorf("revision must be blank or 2 or higher")
	}
	return version, nil
}

// splitVersion separates a trailing (vN) or legacy (N) revision from a title.
func splitVersion(title string) (string, int, bool) {
	if !strings.HasSuffix(title, ")") {
		return title, 0, false
	}
	open := strings.LastIndex(title, "(")
	if open < 0 {
		return title, 0, false
	}
	inner := title[open+1 : len(title)-1]
	if strings.HasPrefix(inner, "v") || strings.HasPrefix(inner, "V") {
		inner = inner[1:]
	}
	if inner == "" || strings.HasPrefix(inner, "0") {
		return title, 0, false
	}
	version, err := strconv.Atoi(inner)
	if err != nil || version < 2 {
		return title, 0, false
	}
	base := strings.TrimSpace(title[:open])
	if base == "" {
		return title, 0, false
	}
	return base, version, true
}
