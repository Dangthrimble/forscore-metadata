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
		{
			name:  "revision",
			parts: Parts{Title: "O Holy Night", Version: 2, Composers: "AdAd", Key: "C"},
			want:  "O Holy Night (v2) ~ AdAd[C]",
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
		{"revision one", Parts{Title: "Score", Version: 1, Key: "C"}},
		{"negative revision", Parts{Title: "Score", Version: -2, Key: "C"}},
		{"title already has revision", Parts{Title: "Score (v2)", Version: 2, Key: "C"}},
		{"title has legacy revision", Parts{Title: "Score (2)", Version: 0, Key: "C"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := BuildFilename(tc.parts); err == nil || got != "" {
				t.Fatalf("got (%q, %v), want rejection", got, err)
			}
		})
	}
}

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int
		ok    bool
	}{
		{"", 0, true},
		{"2", 2, true},
		{"12", 12, true},
		{"v2", 2, true},
		{"V3", 3, true},
		{"1", 0, false},
		{"0", 0, false},
		{"02", 0, false},
		{"-2", 0, false},
		{"two", 0, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseVersion(tc.input)
			if tc.ok && (err != nil || got != tc.want) {
				t.Fatalf("ParseVersion(%q) = (%d, %v), want %d", tc.input, got, err, tc.want)
			}
			if !tc.ok && err == nil {
				t.Fatalf("ParseVersion(%q) = (%d, nil), want rejection", tc.input, got)
			}
		})
	}
}

func TestParsePartsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		stem string
		want string
	}{
		{"A Concert Celebration ~ AnWe_MaBr[1b]+", "A Concert Celebration ~ AnWe_MaBr[1b]+"},
		{"O Holy Night ~ AdAd[C]", "O Holy Night ~ AdAd[C]"},
		{"Lo How a Rose ~ _HoHe[F]", "Lo How a Rose ~ _HoHe[F]"},
		{"Atonal Score ~ JoRu[]-", "Atonal Score ~ JoRu[]-"},
		{"Atonal Score ~ JoRu[   ]-", "Atonal Score ~ JoRu[]-"},
		{"O Holy Night (v2) ~ AdAd[C]", "O Holy Night (v2) ~ AdAd[C]"},
		{"O Holy Night (2) ~ AdAd[C]", "O Holy Night (v2) ~ AdAd[C]"},
	} {
		t.Run(tc.stem, func(t *testing.T) {
			parts, err := ParseParts(tc.stem)
			if err != nil {
				t.Fatal(err)
			}
			got, err := BuildFilename(parts)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("round trip: got %q, want %q (parts %+v)", got, tc.want, parts)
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
