package ingest

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestFrenchCoversMessages: every error message written in this package
// has a French version (for the preview), with the same verbs.
func TestFrenchCoversMessages(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	calls := regexp.MustCompile(`(?:invalid\([^,]+,|newAPIError\([^"]*"[^"]*",[^"]*(?:"[^"]*")?,)\s*("(?:[^"\\]|\\.)*")`)
	literal := regexp.MustCompile(`message:\s*("(?:[^"\\]|\\.)*")`)
	verbs := regexp.MustCompile(`%[a-z]`)
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "french.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, m := range calls.FindAllStringSubmatch(string(src), -1) {
			found = append(found, m[1])
		}
		for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
			found = append(found, m[1])
		}
		for _, q := range found {
			key, err := strconv.Unquote(q)
			if err != nil {
				t.Fatalf("%s: %s: %v", f, q, err)
			}
			if key == "%v" || strings.HasSuffix(key, ": ") {
				continue // a Go error passed through; a prefix built on
			}
			seen++
			fr, ok := french[key]
			if !ok {
				t.Errorf("%s: no French for %q", f, key)
				continue
			}
			if strings.Join(verbs.FindAllString(key, -1), "") != strings.Join(verbs.FindAllString(fr, -1), "") {
				t.Errorf("%q: French %q has other verbs", key, fr)
			}
		}
	}
	if seen < 30 {
		t.Errorf("only %d messages found: the patterns no longer match the code", seen)
	}
}
