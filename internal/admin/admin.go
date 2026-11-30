// Package admin implements the "heraut admin" command line.
//
// It works directly on the database, so it is run next to the server:
//
//	podman exec heraut /heraut admin channel list
//
// SQLite in WAL mode lets the CLI and the running server write to the same
// file at the same time.
package admin

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nyrrell/heraut/internal/store"
)

const usage = `usage: heraut admin <command>

  category create <name> [--icon ICON] [--position N]
  category list
  category delete <name> [--force]

  channel create <slug> --name NAME [--category NAME] [--icon ICON] [--color #RRGGBB]
                        [--mode normal|silent|mute] [--position N]
                        [--retention-days N] [--retention-count N]
  channel list
  channel delete <slug> [--force]
  channel merge <source> <target> [--dry-run]
                    move the messages of <source> into <target> (dates kept)
                    and delete <source>; refused while an active token sends
                    to it; --dry-run counts the messages

  token create <name> --channel SLUG [--kind native|discord]
                      [--allow SLUG,SLUG|*] [--rate N]
                      [--sender NAME] [--avatar EMOJI|AB|URL|ICON]
                      [--priority silent|normal|urgent] [--tone success|info|warning|error]
                      (defaults of the token's messages)
  token list
  token revoke <prefix>
  token delete <prefix> [--force]     (revoked tokens only)

  ICON is an emoji or an icon name: mdi-server, si-proxmox, sh-sonarr or
  sonarr (dashboard-icons). The server downloads named icons from jsDelivr
  when a client first shows them.

  Items declared in a file applied with "apply" are changed through the
  file: deleting them is refused unless --force, and the next apply
  recreates what is still declared. A declared token can be revoked (a
  leaked secret): the next apply keeps it revoked, until the file gives it
  a new secret_sha256, which brings it back.

  apply <file|-> [--dry-run] [--prune]
                    declare categories, channels and tokens in a YAML file
                    (- reads stdin); declared tokens become read-only in
                    the web client, but for revoking; declared channels and
                    categories stay editable but for their slug or name,
                    and a field changed in the app stays until the file
                    changes it; --prune deletes
                    the managed items no longer in the file, instead of
                    releasing them
  secret [--kind native|discord]
                    new token secret and its secret_sha256, for that file

  login-link [--device-name NAME]   one-time login URL, valid 5 minutes,
                                    for when the OIDC provider is unavailable
  password [--clear]                set the login password, read from the
                                    terminal (or the first line of stdin);
                                    replacing one logs every browser out;
                                    --clear removes it
  device list
  device revoke <id>

Environment: HERAUT_DATA_DIR (database location), HERAUT_PUBLIC_URL
(used to print full URLs; required by login-link).`

// Env is what the admin commands read from the environment.
type Env struct {
	DataDir   string
	PublicURL string
	Stdin     io.Reader // "apply -", "password"; nil means os.Stdin
}

// errUsage reports a command line error; Run prints the usage after it.
var errUsage = errors.New("invalid command line")

// Run executes an admin command and returns the process exit code.
func Run(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	err := run(ctx, args, env, stdout)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintf(stderr, "error: %v\n\n%s\n", err, usage)
		return 2
	default:
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
}

func run(ctx context.Context, args []string, env Env, out io.Writer) error {
	switch args[0] {
	case "login-link", "apply", "password":
		args = append([]string{args[0], ""}, args[1:]...)
	case "secret":
		return secretCmd(args[1:], env, out)
	}
	if len(args) < 2 {
		return fmt.Errorf("%w: missing subcommand for %q", errUsage, args[0])
	}
	type handler func(context.Context, *store.Store, []string, Env, io.Writer) error
	handlers := map[string]handler{
		"category create": categoryCreate,
		"category list":   categoryList,
		"category delete": categoryDelete,
		"channel create":  channelCreate,
		"channel list":    channelList,
		"channel delete":  channelDelete,
		"channel merge":   channelMerge,
		"token create":    tokenCreate,
		"token list":      tokenList,
		"token revoke":    tokenRevoke,
		"token delete":    tokenDelete,
		"login-link ":     loginLink,
		"password ":       passwordCmd,
		"apply ":          applyCmd,
		"device list":     deviceList,
		"device revoke":   deviceRevoke,
	}
	h, ok := handlers[args[0]+" "+args[1]]
	if !ok {
		return fmt.Errorf("%w: unknown command %q", errUsage, args[0]+" "+args[1])
	}

	st, err := OpenExisting(ctx, env.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	return h(ctx, st, args[2:], env, out)
}

// OpenExisting refuses to create a database: a wrong HERAUT_DATA_DIR would
// otherwise silently produce an empty one that the server never reads.
func OpenExisting(ctx context.Context, dataDir string) (*store.Store, error) {
	path := filepath.Join(dataDir, store.FileName)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no database at %s (start \"heraut serve\" once, or check HERAUT_DATA_DIR): %w", path, err)
	}
	return store.Open(ctx, path)
}

// parse parses one positional argument followed by flags (the flag package
// stops at the first non-flag argument, so the positional must come
// first: "channel create backups --name X").
func parse(fs *flag.FlagSet, args []string, positional string) (string, error) {
	fs.SetOutput(io.Discard)
	var value string
	if positional != "" {
		if len(args) == 0 || (strings.HasPrefix(args[0], "-") && args[0] != "-") {
			return "", fmt.Errorf("%w: missing <%s>", errUsage, positional)
		}
		value, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return "", fmt.Errorf("%w: %v", errUsage, err)
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("%w: unexpected argument %q", errUsage, fs.Arg(0))
	}
	return value, nil
}

// optionalInt is an int flag that tells whether it was set.
type optionalInt struct{ v *int }

func (o *optionalInt) String() string {
	if o.v == nil {
		return ""
	}
	return fmt.Sprint(*o.v)
}

func (o *optionalInt) Set(s string) error {
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("not an integer: %q", s)
	}
	o.v = &v
	return nil
}
