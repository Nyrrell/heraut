package admin

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/nyrrell/heraut/internal/password"
	"github.com/nyrrell/heraut/internal/store"
)

// passwordCmd sets, replaces or removes the login password. It is read
// from the terminal (twice, not echoed), or from the first line of stdin
// when piped; never from the command line, which ps and the history show.
// Replacing a password logs every browser out (a lost or leaked one).
func passwordCmd(ctx context.Context, st *store.Store, args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("password", flag.ContinueOnError)
	clear := fs.Bool("clear", false, "")
	if _, err := parse(fs, args, ""); err != nil {
		return err
	}
	_, existed, err := st.PasswordHash(ctx)
	if err != nil {
		return err
	}
	if *clear {
		if !existed {
			fmt.Fprintln(out, "no password was set")
			return nil
		}
		if err := st.ClearPassword(ctx); err != nil {
			return err
		}
		fmt.Fprintln(out, "password removed: only OIDC and login links open a session now")
		return nil
	}
	pw, err := readPassword(env, out)
	if err != nil {
		return err
	}
	hash, err := password.Hash(pw)
	if err != nil {
		return fmt.Errorf("password %w", err)
	}
	closed, err := st.SetPassword(ctx, hash, existed, 0)
	if err != nil {
		return err
	}
	if existed {
		fmt.Fprintf(out, "password changed; %d browser session(s) closed (the Android app stays paired)\n", closed)
	} else {
		fmt.Fprintln(out, "password set: the login page now asks for it")
	}
	return nil
}

func readPassword(env Env, out io.Writer) (string, error) {
	in := env.Stdin
	if in == nil {
		in = os.Stdin
	}
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(out, "New password: ")
		a, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		fmt.Fprint(out, "Again: ")
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		if string(a) != string(b) {
			return "", errors.New("the two passwords differ")
		}
		return string(a), nil
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
