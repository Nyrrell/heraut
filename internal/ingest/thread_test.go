package ingest

import "testing"

func TestDeriveThreadKey(t *testing.T) {
	embed := func(title, desc string, fields ...EmbedField) []Embed {
		return []Embed{{Title: title, Description: desc, Fields: fields}}
	}
	cases := []struct {
		name, spec, content string
		embeds              []Embed
		want                string
	}{
		// Uptime Kuma style: the state is in the title.
		{"kuma down", "title", "", embed("❌ Your service NAS went down. ❌", ""), "nas"},
		{"kuma up", "title", "", embed("✅ Your service NAS is up! ✅", ""), "nas"},
		{"kuma field", "field:Service Name", "", embed("x", "", EmbedField{Name: "Service Name", Value: "Home Assistant"}), "home assistant"},
		// Gatus style: the subject is the bold part of the description.
		{"gatus triggered", "bold", "", embed("Gatus", "An alert for **core/nas.lan** has been triggered due to having failed 3 time(s) in a row"), "core/nas.lan"},
		{"gatus resolved", "bold", "", embed("Gatus", "An alert for **core/nas.lan** has been resolved after passing successfully 2 time(s) in a row"), "core/nas.lan"},
		{"bold in content", "bold", "Disk **/srv** is full", nil, "srv"},
		{"title from content", "title", "Backup failed\nmore", nil, "backup"},
		{"french", "title", "", embed("Serveur web en panne", ""), "serveur web"},
		{"author", "author", "", []Embed{{Title: "x", Author: &EmbedAuthor{Name: "Sonarr"}}}, "sonarr"},
		{"nothing", "bold", "no bold here", nil, ""},
		{"only state words", "title", "", embed("Resolved", ""), ""},
	}
	for _, c := range cases {
		got, err := DeriveThreadKey(c.spec, c.content, c.embeds)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: key %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := DeriveThreadKey("color", "", nil); err == nil {
		t.Error("unknown spec accepted")
	}
}
