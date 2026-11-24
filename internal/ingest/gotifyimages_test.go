package ingest

import (
	"reflect"
	"testing"
)

func TestGotifyImages(t *testing.T) {
	tests := []struct {
		name, content string
		markdown      bool
		big           string
		wantContent   string
		wantURLs      []string
	}{
		{"poster and big image", "**Dune** ajouté\n\n![poster](https://img.example/p.jpg)\n\nQualité : 4K",
			true, "https://img.example/p.jpg", "**Dune** ajouté\n\nQualité : 4K", []string{"https://img.example/p.jpg"}},
		{"linked image and title", "[![x](https://a.example/1.png \"t\")](https://site.example) fin",
			true, "", "fin", []string{"https://a.example/1.png"}},
		{"plain text keeps its text", "![p](https://a.example/1.png)", false, "https://b.example/2.png",
			"![p](https://a.example/1.png)", []string{"https://b.example/2.png"}},
		{"not http", "![p](data:image/png;base64,AA) ok", true, "javascript:x", "![p](data:image/png;base64,AA) ok", nil},
		{"no image", "rien", true, "", "rien", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content, urls := GotifyImages(tt.content, tt.markdown, tt.big)
			if content != tt.wantContent || !reflect.DeepEqual(urls, tt.wantURLs) {
				t.Errorf("got %q %v, want %q %v", content, urls, tt.wantContent, tt.wantURLs)
			}
		})
	}
}
