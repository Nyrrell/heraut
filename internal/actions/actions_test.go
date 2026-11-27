package actions

import (
	"net/url"
	"testing"
)

func TestAllows(t *testing.T) {
	h := Hosts{"ha.lan:8123", "nas.lan"}
	for raw, want := range map[string]bool{
		"http://ha.lan:8123/api/webhook/x": true,
		"http://HA.lan:8123/x":             true,
		"http://ha.lan/x":                  false,
		"http://ha.lan:8124/x":             false,
		"https://nas.lan/x":                true,
		"http://nas.lan:5000/x":            true,
		"http://evil.lan/x":                false,
		"http://ha.lan.evil.org:8123/x":    false,
	} {
		u, _ := url.Parse(raw)
		if got := h.Allows(u); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
}
