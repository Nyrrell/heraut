# Installing and administering Héraut

*English · [Français](../fr/installing.md)*

This page is for whoever runs the server: deploying it, configuring it,
and managing channels and tokens from the command line or from a file.
Using the application is described in [Using Héraut](using-heraut.md).

## Deployment

Héraut runs behind a reverse proxy that terminates TLS (Web Push and the
login need HTTPS). Each release publishes the image
`ghcr.io/nyrrell/heraut` (`:vX.Y.Z` and `:latest`, linux/amd64). To try
it:

<details open>
<summary>Docker</summary>

```sh
docker run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
docker exec heraut /heraut admin login-link   # opens a first session
```

</details>
<details>
<summary>Podman</summary>

```sh
podman run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
podman exec heraut /heraut admin login-link   # opens a first session
```

</details>

To log in from any browser, set a password (`admin password`, typed in
the terminal) or add an OIDC client; without either, only rescue links
(`admin login-link`) open a session. The examples in
[deploy/](../../deploy/) describe a complete setup:

| File | Role |
|---|---|
| [deploy/docker/compose.yaml](../../deploy/docker/compose.yaml) | Docker Compose (or `podman compose`), with the same hardening; the OIDC secret goes in a `.env` file |
| [deploy/quadlet/heraut.container](../../deploy/quadlet/heraut.container) | Rootless Podman Quadlet, hardened (read-only root, no capability) |
| [deploy/caddy/Caddyfile.example](../../deploy/caddy/Caddyfile.example) | Caddy site: unbuffered SSE, tokens removed from the logs |
| [deploy/authelia/client-oidc.example.yml](../../deploy/authelia/client-oidc.example.yml) | OIDC client, in Authelia's syntax: confidential client, PKCE (S256), redirect URI `https://<host>/api/v1/auth/callback`, scopes `openid` and `profile`; the same for any other provider |

```sh
make image     # builds localhost/heraut:latest from the sources
```

The data (SQLite database, image cache, keys) goes in `HERAUT_DATA_DIR`
(`/data` in the container), to include in backups. The server runs as
a non-root user (UID 65532): a host folder mounted on `/data` must
belong to it (`chown 65532:65532`), except with the Quadlet, whose
`UserNS=keep-id` maps it to the host user.

## Upgrading

Versions are still `0.x`: read the
[release notes](https://github.com/Nyrrell/heraut/releases) before
upgrading. Pull the new image and restart the container: the database
migrations apply at startup. The Android app updates itself from the APK
served by Héraut.

## Configuration

Everything goes through environment variables:

| Variable | Default | Role |
|---|---|---|
| `HERAUT_PUBLIC_URL` | — | Public URL (required) |
| `HERAUT_LISTEN` | `:8080` | Listen address |
| `HERAUT_DATA_DIR` | `/data` | Data folder |
| `HERAUT_TRUSTED_PROXIES` | — | Networks whose `X-Forwarded-For` is trusted: **required behind a reverse proxy** (its address or network), or every client shares one limit of login attempts that anyone can use up |
| `HERAUT_OIDC_ISSUER`, `HERAUT_OIDC_CLIENT_ID`, `HERAUT_OIDC_CLIENT_SECRET` | — | OIDC client |
| `HERAUT_OIDC_ALLOWED_SUBJECT` | — | The `sub` of the only allowed account (a wrong value is refused, and the `sub` received is logged) |
| `HERAUT_OIDC_NAME` | — | Name of the provider on the login button ("Log in with Authelia"); unset: "Log in" |
| `HERAUT_IMAGE_ALLOWED_NETS` | — | Private networks allowed for downloading images |
| `HERAUT_MEDIA_MAX_SIZE` | `2G` | Disk space for downloaded images (`500M`, `10G`…; `0`: no limit); past it, new images show as unavailable |
| `HERAUT_ACTION_HOSTS` | — | Hosts the [buttons of messages](sending-messages.md#buttons) may call (`ha.lan:8123,nas.lan`); empty: http buttons turned off |
| `HERAUT_VAPID_CONTACT` | `mailto:push@heraut.invalid` | Contact given to Web Push services |
| `HERAUT_LANGUAGE` | `en` | Language of the texts Héraut stores itself (`en` or `fr`): a button's "Done: …", the reason of a failure, the default name of a new browser. The interface, login pages and notifications follow the language of each browser or phone |
| `HERAUT_LOG_LEVEL` | `info` | Log level |

## Administration

The commands run in the container, on the same database (with Docker,
`docker exec` in place of `podman exec`):

```sh
podman exec heraut /heraut admin channel create backups --name "Backups"
podman exec heraut /heraut admin token create backup-nas --channel backups
podman exec heraut /heraut admin channel merge old new --dry-run   # merge two channels
podman exec -it heraut /heraut admin password        # set or reset the login password
podman exec heraut /heraut admin login-link          # if the OIDC provider is unavailable
podman exec heraut /heraut admin help                # all the commands
```

Most of these operations also exist in the web application's settings.

`channel merge <source> <target>` moves the messages of a channel into
another, with their date, then deletes the source. Unread counters
follow: what was read on both sides stays read. The merge is refused
while an active token writes to the source (by default or as an allowed
channel), and for a source declared in an `apply` file. Revoked tokens
move to the target. `--dry-run` counts the messages and tells what
blocks. The target's retention then applies to the moved messages.

## Declaring channels and tokens in a file

To manage channels and tokens from a repository (Ansible, sops…),
describe them in a YAML file and apply it:

```yaml
categories:
  - name: Infra
    icon: mdi-server          # an emoji, or an icon: mdi-…, si-…, sh-… (docs/en/using-heraut.md)
channels:
  - slug: alerts
    name: Alerts
    category: Infra
    icon: "🚨"
    color: "#e74c3c"
    mode: normal              # normal, silent or mute
    retention_days: 30
    expect_every: none        # never reported as quiet (random alerts)
  - slug: reports
    name: Reports
    expect_every: 1d          # expected rhythm: 90m, 12h, 1d, 1w, 1mo
    grace: 6h                 # grace before reporting it
    threads:                  # per thread (thread_key)
      restic-check: 1mo
      nas-backup: {every: 1d, grace: 12h}
tokens:
  - name: gatus
    kind: discord             # native (default) or discord
    secret_sha256: 9f86d08…   # given by "heraut admin secret"
    webhook_id: "1234567890123456789"
    channel: alerts
    allow: [infra]            # or ["*"]
    rate: 60
    defaults: {sender: Gatus, avatar: "🩺", priority: normal, tone: info}
```

```sh
podman exec heraut /heraut admin secret --kind discord   # new secret and its hash
podman exec -i heraut /heraut admin apply - --dry-run < heraut.yaml
podman exec -i heraut /heraut admin apply - < heraut.yaml
```

- The file is authoritative for what it declares: a missing field takes
  its default value. Declared tokens turn read-only in the web
  application, except **Revoke** (a leaked secret is cut at once, without
  waiting for the file).
- Declared channels stay editable in the application, except their slug;
  declared categories too, except their name (icon and order stay free).
  A setting changed in the application stays as long as the file does not
  change that setting: `apply` rewrites a field only if the file changed
  it since the previous apply (`= channel …: kept as changed in the app`
  says so, likewise for a category). The position of a channel or
  category is taken from the file only if it writes it, and follows the
  same rule; otherwise, the order comes from the application (a new item
  takes its rank in the file). Categories and channels without a category
  share one order: their positions compare with each other (at an equal
  position, the channel comes before the category).
- `expect_every`, `grace` and `threads` set when the home page reports a
  channel, or a thread, as quiet (see [the rhythm of a
  channel](using-heraut.md#the-rhythm-of-a-channel)): an interval,
  `none` to never report it, or nothing to learn it from the history.
  `grace` replaces the default grace (half the interval, one day at most),
  with or without `expect_every`. A declared channel or thread that has
  sent nothing yet counts from the `apply` that declared it ("never
  received"). They follow the rule above: "Ignore" in the application
  holds as long as the file does not change that rhythm (`~ rhythm …`
  says what changes).
- Only the secret's hash is in the file; the secret goes to the tool that
  sends. Changing the hash changes the secret.
- Items are recognised by category name, channel slug and token name. An
  existing item with the same name is taken over, with its history. A
  token is also recognised by its secret.
- An item removed from the file becomes editable by hand again; with
  `--prune`, it is deleted (a channel with its messages). Items never
  declared are not touched.
- The `category delete`, `channel delete` and `token delete` commands
  also refuse a declared item, unless `--force`. The next `apply`
  recreates what is still declared.
- A declared token is revoked like any other (`token revoke`, or in the
  application). The next `apply` leaves it revoked as long as the file
  keeps its secret (`! token …: revoked`); a new `secret_sha256` in the
  file turns it back on, with its name and history. The old secret stays
  refused.
- `apply` is first tried on a copy of the database: a file with an error
  changes nothing. `--dry-run` shows the changes without making them. Run
  again without changes, it does nothing.

## Former Gotify compatibility

It was used for the migration and was removed in v0.6.0: no more import,
no more sending in the Gotify format (`POST /message`), no more Gotify
Android app. Imported messages stay. A Gotify-kind token still present
is refused: at startup, Héraut reports it in its logs, and "Regenerate"
(Settings, Tokens) makes it a Héraut token, with the same channel and
settings. The `blob.key` file of the data folder is no longer used and
can be deleted.
