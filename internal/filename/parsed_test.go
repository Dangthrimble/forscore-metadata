package filename

import (
	"strings"
	"testing"
)

func TestKeyInfoDisplay(t *testing.T) {
	for _, tc := range []struct {
		metadata string
		display  string
		pdf      string
	}{
		{"Score ~ JoRu[Bb]+.pdf", "B♭ major", "keysf:-2, keymi:0"},
		{"Score ~ JoRu[F#m]+.pdf", "F♯ minor", "keysf:3, keymi:1"},
		{"Score ~ JoRu[2b]+.pdf", "2 flats, key not specified", ""},
		{"Score ~ JoRu[0]+.pdf", "no sharps or flats, key not specified", ""},
		{"Score ~ JoRu[]+.pdf", "not specified", ""},
	} {
		stem, err := ValidateFilenameAndExtension(tc.metadata)
		if err != nil {
			t.Fatal(err)
		}
		md, err := ValidateMetadataTags(stem)
		if err != nil {
			t.Fatal(err)
		}
		info, err := ParseKeyInfo(md)
		if err != nil {
			t.Fatal(err)
		}
		if info.Display != tc.display || info.PDFMetadata != tc.pdf {
			t.Errorf("%s: got display=%q pdf=%q, want %q/%q", tc.metadata, info.Display, info.PDFMetadata, tc.display, tc.pdf)
		}
	}
}

func TestValidateFilenameExtensionCaseInsensitive(t *testing.T) {
	for _, name := range []string{"Score ~ JoRu[C].pdf", "Score ~ JoRu[C].PDF", "Score ~ JoRu[C].Pdf"} {
		stem, err := ValidateFilenameAndExtension(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if stem != "Score ~ JoRu[C]" {
			t.Fatalf("%s: stem %q", name, stem)
		}
	}
	if _, err := ValidateFilenameAndExtension("Score ~ JoRu[C].pdf.txt"); err == nil {
		t.Fatal("expected non-PDF extension to be rejected")
	}
}

func TestParseCollectsIndependentProblems(t *testing.T) {
	_, problems := Parse("Score ~ Xx_Yy[Zz]x.pdf", map[string]string{}, map[string]string{}, "Arranger(s)")
	if len(problems) != 4 {
		t.Fatalf("got %d problems, want 4: %v", len(problems), problems)
	}
	var joined strings.Builder
	for _, problem := range problems {
		joined.WriteString(problem.Error())
		joined.WriteByte('\n')
	}
	for _, want := range []string{`"Xx"`, `"Yy"`, `"Zz"`, `"x"`} {
		if !strings.Contains(joined.String(), want) {
			t.Errorf("problems %q do not mention %s", joined.String(), want)
		}
	}
}

func TestValidateFilenameReportsAllInvalidCharacters(t *testing.T) {
	_, err := ValidateFilenameAndExtension("Ö Score ~ JoRu[C];.pdf")
	if err == nil {
		t.Fatal("expected invalid character error")
	}
	if !strings.Contains(err.Error(), `"Ö"`) || !strings.Contains(err.Error(), `";"`) {
		t.Fatalf("error does not list both invalid characters: %v", err)
	}
}
