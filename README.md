<p align="center">
  <img src="web/icons/icon.svg" alt="" width="96" height="96">
</p>

<h1 align="center">Héraut</h1>

<p align="center">English · <a href="README.fr.md">Français</a></p>

Self-hosted personal notification system. Scripts and services send
messages to themed **channels**; you read them in the web application
(PWA) or in the Android app, with notifications on each device. The
interface is in English and French.

**Try it**: the [online demo](https://heraut-demo.pages.dev) runs in the browser, on a made-up
homelab with notifications arriving live. Nothing to install, nothing
kept.

<p align="center">
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/en/screenshots/home-light.png"><img src="docs/en/screenshots/home-dark.png" alt="Home page: to do, recent problems, quiet channels, unread messages" width="100%"></picture>
</p>
<p align="center">
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/en/screenshots/channel-light.png"><img src="docs/en/screenshots/channel-dark.png" alt="A channel: an alert and its recovery in one thread, a warning, an error" width="75%"></picture>
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/en/screenshots/mobile-light.png"><img src="docs/en/screenshots/mobile-dark.png" alt="Phone: a Home Assistant channel" width="21.6%"></picture>
</p>

- **Rich messages**: Markdown, Discord-style embeds (colour, fields,
  author, images, timestamps), tone (success, warning, error…), sender
  with an avatar, click-through link.
- **Two notification transports**, per device: Web Push for the PWA
  (end-to-end encrypted), or the Android app, which keeps its own
  connection open and receives notifications even with the phone asleep,
  without Google services.
- **Priorities** (`silent`, `normal`, `urgent`) and settings per channel
  and per device (normal, silent, muted), and per thread.
- **Home page**: the messages put aside "to do", the channels and jobs
  that went quiet (a backup report that no longer comes), the day's
  problems and the unread messages.
- **Full-text search** across all channels, accent-insensitive, with
  filters (tone, priority, sender, period).
- **A single Go binary** with the Svelte client embedded, SQLite,
  distroless image, deployed with Docker Compose or a rootless Podman
  Quadlet.
- **Login** with a password, or delegated to an OIDC provider (Authelia,
  Authentik, Keycloak, Pocket ID…), with rescue login links on the
  command line.

Héraut is single-user, by design: no accounts, no chat.

## Why Héraut

Services like ntfy or Gotify push a message to a phone, and stop there.
Héraut does that too, but keeps the messages so you can read them back
and find your way: channels with unread counts, an alert and its recovery
folded into one thread, full-text search across the history, and a home
page that works as a dashboard: what is to do, what went wrong today,
which job stopped reporting.

Many send their alerts to a Discord server, for its channels, embeds and
history: easier to follow than a bare notification. But it is a
third-party service: the alerts, with the names and addresses of your
machines, live on its servers and under its rules, and a chat app does
not know that an alert was resolved. Héraut keeps that comfort on your
own server, and takes the same format: a tool that already writes to
Discord only has to change its URL.

## Quick start

Héraut serves plain HTTP and needs HTTPS in front of it (Web Push, the
login cookie and the PWA require it): a reverse proxy (Caddy, Traefik…),
`tailscale serve`, or a tunnel. Plain `http://localhost` works for a quick
try. Each release publishes the image
`ghcr.io/nyrrell/heraut`:

**Podman**

```sh
podman run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
podman exec heraut /heraut admin login-link   # opens a first session
podman exec heraut /heraut admin channel create backups --name "Backups"
podman exec heraut /heraut admin token create backup-nas --channel backups
```

**Docker**

```sh
docker run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
docker exec heraut /heraut admin login-link   # opens a first session
docker exec heraut /heraut admin channel create backups --name "Backups"
docker exec heraut /heraut admin token create backup-nas --channel backups
```

Then send a message with the token:

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"title": "Backup done", "content": "Duration: **3 min**",
          "tone": "success", "priority": "silent"}' \
     https://heraut.example.org/api/v1/messages
```

or with the [heraut-notify](tools/heraut-notify/README.md) tool (bash + curl, or Python
without dependencies):

```sh
heraut-notify -c backups -t "NAS backup" -d "Done in **3 min**" \
       --tone success --field "Size=12 GB" --field "Duration=3m"
```

Sonarr, Diun, Gatus, Uptime Kuma, Home Assistant, shoutrrr… plug in
through a [Discord-compatible webhook](docs/en/sending-messages.md#third-party-tools-the-discord-webhook). The Android app installs from
**Settings → Devices**, in the web application.

For a lasting setup, the [installation guide](docs/en/installing.md) gives
a Docker Compose file and a Podman Quadlet.

## Documentation

Also readable as a site: **[nyrrell.github.io/heraut](https://nyrrell.github.io/heraut/)**.

| Page | Content |
|---|---|
| [Installing and administering](docs/en/installing.md) | Reverse proxy, Docker Compose, Podman Quadlet, OIDC, environment variables, `heraut admin` commands, declaring channels and tokens in a file |
| [Sending messages](docs/en/sending-messages.md) | The API and its fields, linked messages, buttons, the `heraut-notify` tool, third-party tools through the Discord webhook |
| [Formatting a message](docs/en/formatting.md) | Markdown, embeds, colours, images, dates, tone, sender and avatar |
| [Coming from another tool](docs/en/migrating.md) | From ntfy, Gotify, Pushover, Apprise, shoutrrr or a Discord webhook |
| [Using Héraut](docs/en/using-heraut.md) | Home page, reading and searching, channels, tokens, devices, notifications, PWA and Android app |

## Development

On Linux, with Podman (rootless preferably). Neither Go nor Node is
needed on the machine: each command runs in a container.

```sh
make dev        # server on :8080 (data in ./data) + Vite on :5173
make dev-admin ARGS='login-link'
make check      # gofmt, go vet, Go tests, svelte-check, web and tools tests
make build      # binary in bin/heraut
make docs-serve # documentation site on :8000 (make docs: strict build)
make web-demo   # the online demo in web/dist-demo (web/src/mock)
make screenshots # the documentation's screenshots, from the demo (docs/*/screenshots)
```

- **Docker** works too: `make CONTAINER=docker check`. A rootful Docker
  leaves the files it writes in the repository (`bin/`,
  `web/node_modules`, `web/dist`) to root; a rootless Docker does not.
- **macOS and Windows**: `make check` and `make docs` work with
  `podman machine` or Docker Desktop, but not `make dev`: the binary built
  is a Linux one, and Vite relies on the host network.
- `make tools-test` needs bash, curl and python3 on the machine.

Code layout:

| Folder | Content |
|---|---|
| `cmd/heraut` | Entry point: `serve`, `admin`, `healthcheck`, `version` |
| `internal/ingest` | Receiving messages (native API, Discord webhook for third-party tools) |
| `internal/delivery`, `internal/transport/*` | Delivery queue and transports (Web Push, Android app) |
| `internal/store` | SQLite and migrations |
| `internal/api`, `internal/auth` | Client API, OIDC, sessions |
| `internal/lang` | Language of the texts the server writes (`HERAUT_LANGUAGE`, browser's language) |
| `web/` | Svelte 5 + TypeScript client (PWA); `web/src/mock`, the online demo's simulated server |
| `android/` | Android app |
| `tools/heraut-notify` | Sending from a script |
| `docs/`, `mkdocs.yml`, `site-docs/` | Documentation, and its site on GitHub Pages |

Releases are built and signed by GitHub Actions at each `v*` tag
([.github/workflows/release.yml](.github/workflows/release.yml)): the
image, the Android APK, and `heraut-notify` and `heraut_notify.py`, so a deployment can
fetch the tool at the server's version; the online demo goes to
Cloudflare Pages at the same time. The `make android-*` targets are
for local tries and for managing the signing key: see the comments of the
[Makefile](Makefile).

## License

[MIT](LICENSE). The web client bundles two fonts under the
[SIL Open Font License 1.1](https://openfontlicense.org): Schibsted
Grotesk and JetBrains Mono.
