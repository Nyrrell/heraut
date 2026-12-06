# heraut-notify

*English · [Français](README.fr.md)*

Send a message to Héraut from a script. Two versions, same options:

- `heraut-notify`: bash and curl;
- `heraut_notify.py`: Python 3, standard library only (also importable:
  `heraut_notify.send(title=..., message=...)`).

## Installation

```sh
install -m 755 tools/heraut-notify/heraut-notify ~/.local/bin/heraut-notify
mkdir -p ~/.config/heraut
install -m 600 /dev/null ~/.config/heraut/heraut-notify.conf
$EDITOR ~/.config/heraut/heraut-notify.conf
```

Each release of the repository carries `heraut-notify` and `heraut_notify.py`; this
link always takes the latest:

```sh
curl -fLo ~/.local/bin/heraut-notify https://github.com/Nyrrell/heraut/releases/latest/download/heraut-notify
chmod 755 ~/.local/bin/heraut-notify
```

```sh
# ~/.config/heraut/heraut-notify.conf (mode 600 required)
HERAUT_URL=https://heraut.example.org
HERAUT_TOKEN=nt_xxxxxxxx_...   # heraut admin token create <name> --channel <channel>
```

The `HERAUT_URL` and `HERAUT_TOKEN` environment variables take precedence
over the file. The token never appears on curl's command line.

## Examples

```sh
heraut-notify "Backup done"
heraut-notify -c backups -p silent -t "NAS backup" -d "Done in **3 min**" \
       --color green --field "Size=12 GB" --field "Duration=3m" --url https://nas.lan
journalctl -u restic --since today | tail -20 | heraut-notify -c backups -t "restic log" -m -
heraut_notify.py --channel alerts --priority urgent --title "Disk full" \
          --description "/srv at 97%" --field "Host=nas:inline"
```

`--tone success|info|warning|error` tints the message (border and
background), as an urgent message is; `--tone auto` gives `success` to
the message that resolves the alert of its `--thread`, `--tone none` sets
none (not even the token's default). `--sender NAME --avatar 💾` shows a
sender with its avatar (emoji, one or two letters, image URL or icon name
such as `mdi-backup-restore`): handy to tell apart two jobs that write to
the same channel. `--thread KEY` links the message to the earlier ones
with the same key in the channel: an alert, then its recovery, which
replaces it along with its notification. `--action "LABEL=URL"` adds a
button that makes the Héraut server call the URL (POST),
`--confirm-action` the same with a confirmation, `--link` a button that
opens a link; three at most (see
[Buttons](../../docs/en/sending-messages.md#buttons)). `heraut-notify --help` lists
all the options. Any of `--description`, `--color`, `--field`, `--image`,
`--thumbnail`, `--author`, `--footer` or `--timestamp` makes a rich
message (embed).

Network: 3 retries (5 s, 15 s, 40 s) if the server is unreachable,
answers a 5xx error or is rate limited (429). No retry for an error in the
message (4xx).

Exit code: 0 sent, 1 not sent, 2 option or configuration error. By
default, `sent (id N)` is printed; `-q` for a quiet cron.

Tests: `make tools-test`.
