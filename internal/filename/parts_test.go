package filename

import "testing"

func TestBuildFilename(t *testing.T) {
	for _, tc := range []struct {
		name  string
		parts Parts
		want  string
	}{
		{
			name: "composers and subject",
			parts: Parts{
				Title: "A Concert Celebration", Composers: "AnWe", Subject: "MaBr",
				Key: "1b", Accompaniment: withAccompaniment,
			},
			want: "A Concert Celebration ~ AnWe_MaBr[1b]+",
		},
		{
			name:  "composers only",
			parts: Parts{Title: "O Holy Night", Composers: "AdAd", Key: "C"},
			want:  "O Holy Night ~ AdAd[C]",
		},
		{
			name:  "subject only",
			parts: Parts{Title: "Lo How a Rose", Subject: "HoHe", Key: "F"},
			want:  "Lo How a Rose ~ _HoHe[F]",
		},
		{
			name:  "no metadata names",
			parts: Parts{Title: "Atonal Score", Key: "", Accompaniment: withoutAccompaniment},
			want:  "Atonal Score ~ []-",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildFilename(tc.parts)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildFilenameRejectsInvalidParts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		parts Parts
	}{
		{"missing title", Parts{Composers: "JoRu", Key: "C"}},
		{"bad accompaniment", Parts{Title: "Score", Key: "C", Accompaniment: "="}},
		{"invalid character", Parts{Title: "Score: Part Two", Composers: "JoRu", Key: "C"}},
		{"consecutive spaces", Parts{Title: "Score  Part Two", Composers: "JoRu", Key: "C"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := BuildFilename(tc.parts); err == nil || got != "" {
				t.Fatalf("got (%q, %v), want rejection", got, err)
			}
		})
	}
}

func TestParsePartsRoundTrip(t *testing.T) {
	for _, stem := range []string{
		"A Concert Celebration ~ AnWe_MaBr[1b]+",
		"O Holy Night ~ AdAd[C]",
		"Lo How a Rose ~ _HoHe[F]",
		"Atonal Score ~ JoRu[]-",
		"Atonal Score ~ JoRu[   ]-",
	} {
		t.Run(stem, func(t *testing.T) {
			parts, err := ParseParts(stem)
			if err != nil {
				t.Fatal(err)
			}
			got, err := BuildFilename(parts)
			if err != nil {
				t.Fatal(err)
			}
			if stem == "Atonal Score ~ JoRu[   ]-" {
				stem = "Atonal Score ~ JoRu[]-"
			}
			if got != stem {
				t.Fatalf("round trip: got %q, want %q (parts %+v)", got, stem, parts)
			}
		})
	}
}

func TestParsePartsRejectsIncompleteMetadata(t *testing.T) {
	for _, stem := range []string{"Scan", "Score ~ JoRu"} {
		if got, err := ParseParts(stem); err == nil || got.Title != "" {
			t.Fatalf("ParseParts(%q) = (%+v, %v), want rejection", stem, got, err)
		}
	}
}
