package tokens

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestGenerateFormats(t *testing.T) {
	tests := []struct {
		kind    string
		plain   *regexp.Regexp
		webhook *regexp.Regexp
	}{
		{KindNative, regexp.MustCompile(`^nt_[a-z2-7]{8}_[A-Za-z0-9_-]{43}$`), regexp.MustCompile(`^$`)},
		{KindGotify, regexp.MustCompile(`^gt_[a-z2-7]{8}_[A-Za-z0-9_-]{43}$`), regexp.MustCompile(`^$`)},
		{KindDiscord, regexp.MustCompile(`^[A-Za-z0-9_-]{68}$`), regexp.MustCompile(`^[1-9][0-9]{18}$`)},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			g, err := Generate(tt.kind)
			if err != nil {
				t.Fatal(err)
			}
			if !tt.plain.MatchString(g.Plain) {
				t.Errorf("plain %q does not match %s", g.Plain, tt.plain)
			}
			if !tt.webhook.MatchString(g.WebhookID) {
				t.Errorf("webhook id %q does not match %s", g.WebhookID, tt.webhook)
			}
			if !regexp.MustCompile(`^[a-z2-7]{8}$`).MatchString(g.Prefix) {
				t.Errorf("prefix %q: want 8 lowercase base32 characters", g.Prefix)
			}
			if tt.kind == KindDiscord && strings.Contains(g.Plain, g.Prefix) {
				t.Errorf("discord prefix %q is part of the secret %q", g.Prefix, g.Plain)
			}
			if tt.kind != KindDiscord && g.Plain[3:11] != g.Prefix {
				t.Errorf("prefix %q is not embedded in %q", g.Prefix, g.Plain)
			}
			if !bytes.Equal(g.Hash, Hash(g.Plain)) {
				t.Error("hash does not match Hash(plain)")
			}
		})
	}
}

func TestGenerateIsRandom(t *testing.T) {
	a, _ := Generate(KindNative)
	b, _ := Generate(KindNative)
	if a.Plain == b.Plain || a.Prefix == b.Prefix {
		t.Errorf("two tokens are equal: %q, %q", a.Plain, b.Plain)
	}
}

func TestGenerateUnknownKind(t *testing.T) {
	if _, err := Generate("slack"); err == nil {
		t.Error("want an error for an unknown kind")
	}
}
