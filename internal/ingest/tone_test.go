package ingest

import "testing"

func TestToneOfColor(t *testing.T) {
	cases := []struct {
		color int
		want  string
	}{
		{0xE74C3C, "error"}, // Gatus, Discord "red"
		{0xFF0000, "error"}, // Uptime Kuma down
		{0xDD2E44, "error"},
		{0xE67E22, "warning"}, // orange
		{0xF1C40F, "warning"}, // yellow
		{0xFFA500, "warning"},
		{0x2ECC71, "success"}, // Gatus resolved
		{0x00FF00, "success"}, // Uptime Kuma up
		{0x27AE60, "success"},
		{0x3498DB, "info"}, // blue
		{0x5865F2, "info"}, // Discord blurple
		{0x00BFFF, "info"},
		{0x95A5A6, ""}, // grey
		{0x000000, ""},
		{0xFFFFFF, ""},
		{0x202225, ""}, // near black
		{0x9B59B6, ""}, // purple
		{0xFF69B4, ""}, // pink
	}
	for _, c := range cases {
		if got := ToneOfColor(c.color); got != c.want {
			t.Errorf("ToneOfColor(%06X) = %q, want %q", c.color, got, c.want)
		}
	}
}
