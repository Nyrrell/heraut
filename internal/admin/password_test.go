package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/password"
)

func TestPasswordCmd(t *testing.T) {
	c := newCLI(t)
	c.env.Stdin = strings.NewReader("short\n")
	c.fails(1, "at least", "password")

	c.env.Stdin = strings.NewReader("first password\n")
	if out := c.ok("password"); !strings.Contains(out, "password set") {
		t.Errorf("first set: %q", out)
	}
	st := c.store()
	hash, ok, _ := st.PasswordHash(context.Background())
	st.Close()
	if !ok || !password.Verify("first password", hash) {
		t.Fatalf("stored hash does not match: %q", hash)
	}

	c.env.Stdin = strings.NewReader("second password")
	if out := c.ok("password"); !strings.Contains(out, "password changed; 0 browser session(s) closed") {
		t.Errorf("change: %q", out)
	}
	if out := c.ok("password", "--clear"); !strings.Contains(out, "password removed") {
		t.Errorf("clear: %q", out)
	}
	if out := c.ok("password", "--clear"); !strings.Contains(out, "no password was set") {
		t.Errorf("clear again: %q", out)
	}
	c.fails(2, "unexpected argument", "password", "my-password")
}
