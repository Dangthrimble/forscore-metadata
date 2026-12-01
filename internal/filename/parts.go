package filename

import (
	"fmt"
	"strings"
)

// Parts holds the raw fields used to construct a score filename. Composers and
// Subject are dictionary abbreviations; Key is the text inside the brackets.
type Parts struct {
	Title         string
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
	parts := Parts{
		Title:         strings.TrimSpace(stem[:tilde]),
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
