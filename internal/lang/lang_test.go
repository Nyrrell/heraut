package lang

import "testing"

func TestFromAccept(t *testing.T) {
	for header, want := range map[string]Lang{
		"":                        EN,
		"fr-FR,fr;q=0.9,en;q=0.8": FR,
		"en-US,en;q=0.9,fr;q=0.8": EN,
		"de-DE,de;q=0.9,fr;q=0.5": FR,
		"de-DE":                   EN,
		"en;q=0.2, fr-CA;q=0.7":   FR,
		"fr;q=0, en-GB":           EN,
	} {
		if got := FromAccept(header); got != want {
			t.Errorf("FromAccept(%q) = %s, want %s", header, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	for s, want := range map[string]Lang{"": EN, "en": EN, "FR": FR, " fr ": FR} {
		if got, err := Parse(s); err != nil || got != want {
			t.Errorf("Parse(%q) = %s, %v", s, got, err)
		}
	}
	if _, err := Parse("de"); err == nil {
		t.Error("Parse(de) accepted")
	}
}
