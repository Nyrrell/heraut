package store

import "testing"

// TestActionView: clients see an http action's method and host, never
// its path, query, headers or body.
func TestActionView(t *testing.T) {
	a := Action{Label: "Restart", Type: "http", URL: "http://ha.lan:8123/api/services/x?token=s3cret",
		Headers: map[string]string{"Authorization": "Bearer s3cret"}, Body: "{}"}
	if v := a.View(); v.Target != "POST ha.lan:8123" || v.URL != "" {
		t.Errorf("http view = %+v", v)
	}
	a.Method = "DELETE"
	if v := a.View(); v.Target != "DELETE ha.lan:8123" {
		t.Errorf("target = %q", v.Target)
	}
	if v := (Action{Label: "Open", Type: "view", URL: "https://example.org/x"}).View(); v.URL != "https://example.org/x" || v.Target != "" {
		t.Errorf("view action = %+v", v)
	}
}
