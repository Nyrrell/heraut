# Sending messages

*English · [Français](../fr/sending-messages.md)*

A message comes from a script or a service, with a **sending token**, and
lands in a **channel**. To see how it looks without sending it, paste its
JSON in **Settings → Preview** (see
[Message preview](using-heraut.md#message-preview)).

## The sending token

A token belongs to a default channel: that is where its messages go. It
is created in **Settings → Tokens**, or on the command line:

```sh
heraut admin token create backup-nas --channel backups
```

The secret (`nt_…`) is shown only once, at creation. Keep it in a
configuration file, never on a visible command line (`ps`, shell
history).

Settings of a token:

- **Default channel**: where the messages that name no channel go.
- **Other allowed channels**: the channels the token may target with the
  `channel` field (or all). None by default: the token writes only to its
  own channel.
- **Maximum rate**: messages per minute, 60 by default. Beyond it, Héraut
  answers `429`.
- **Message defaults**: sender, avatar, priority and tone, applied when
  the message gives none. A third-party tool thus gets its name and icon
  without adding anything to the URL.

A token can be **regenerated** (new secret, the old one is refused at
once) or **revoked** at any time, from Settings → Tokens. An old token
imported from Gotify (marked "refused") no longer works: regenerate it,
it becomes a Héraut token, in the same channel.

## The API

```
POST /api/v1/messages
Authorization: Bearer nt_…
Content-Type: application/json
```

Full example:

```json
{
  "title": "NAS backup",
  "content": "Done in **3 min**.",
  "priority": "silent",
  "tone": "success",
  "sender": "restic",
  "avatar": "💾",
  "click_url": "https://nas.lan/backups",
  "dedupe_key": "backup-2026-11-21",
  "embeds": [
    {
      "title": "Details",
      "color": "#2ecc71",
      "fields": [
        { "name": "Size", "value": "12 GB", "inline": true },
        { "name": "Duration", "value": "3 min", "inline": true }
      ]
    }
  ]
}
```

### The fields

All are optional, but a message has at least a `title`, a `content` or an
embed.

| Field | Type | Role | Limit |
|---|---|---|---|
| `title` | text | Title of the message, and of its notification | 1,024 characters |
| `content` | text | Body of the message, in [Markdown](formatting.md#markdown) | 20,000 characters |
| `embeds` | list | Discord-style rich blocks, see [Embeds](formatting.md#embeds) | 10 embeds |
| `priority` | `silent`, `normal`, `urgent` | Strength of the notification, see below | `normal` by default |
| `tone` | `success`, `info`, `warning`, `error`, `auto`, `none` | Tint of the message in the list; `auto`, see [Linked messages](#linked-messages); `none`: no tint, not even the token's default | none by default |
| `sender` | text | Name of the sender, shown above the message | 80 characters |
| `avatar` | text | Avatar of the sender: an emoji, 1 or 2 letters, an image URL or an icon name (`mdi-server`, `sh-gatus`…), see [Sender and avatar](formatting.md#sender-and-avatar) | |
| `click_url` | URL | Link to an external page, opened from the message, see [Link of the message](formatting.md#link-of-the-message) | http(s) URL |
| `channel` | slug | Another channel than the token's, if it is allowed | |
| `dedupe_key` | text | Send once: a second message with the same key is ignored | 128 characters |
| `thread_key` | text | Links the message to the earlier ones with the same key in the channel, see [Linked messages](#linked-messages) | 128 characters |
| `thread_from` | `title`, `author`, `bold`, `field:NAME`, `content` | Without `thread_key`: reads the thread's key in the message, see [Linking the alert and its recovery](#linking-the-alert-and-its-recovery) | |
| `actions` | list | Buttons of the message, see [Buttons](#buttons) | 3 buttons |

Spaces at the start and end of texts are removed. URLs must be absolute,
with `http` or `https`.

### Priority

The priority says how much the message should stand out:

| Priority | Notification |
|---|---|
| `silent` | Quiet: no sound or vibration |
| `normal` | Ordinary, with the phone's sound |
| `urgent` | Insistent; the message is tinted red if it has no `tone` |

The **channel's mode** on each device applies next (see
[Notifications](using-heraut.md#notifications)): a silent channel makes
messages quiet, except urgent ones, and a muted channel never notifies. A
thread can also be made silent or muted on its own, on all devices.

### Deduplication

With `dedupe_key`, an event is stored only once, even if the script sends
it several times (a retry, overlapping crons). The key is specific to
each token. A duplicate is accepted without error, but ignored.

Example: `"dedupe_key": "disk-full-nas-2026-11-21"` to be warned only
once a day.

### Linked messages

With `thread_key`, an alert and its recovery form a thread: the new
message **replaces** the earlier ones with the same key in the channel.

- Both messages stay. The channel shows only the new one; a click on
  **See the thread**, below it, opens the thread with all its messages.
- A new message with the `success` tone marks the **resolution**: Héraut
  shows how long the outage lasted, from the first alert message to the
  resolution ("1 earlier message · recovered after 12 min"), and the
  notification says "Recovered after 12 min". So remember `--tone
  success` on the recovery message; for a Discord webhook, a green embed
  is enough.
- `tone` set to `auto` lets Héraut decide: the message gets the `success`
  tone if it replaces a message of the thread **and** announces a
  recovery (*up*, *resolved*, *recovered*, *below*, *rétabli*, *en
  ligne*…, with no alert word such as *down*, *above*, *exceeded*, *hors
  ligne*). Otherwise, it is as if there were no tone: the embed's colour,
  then the token's default. A repeated alert thus stays an alert.
- The notification of the old one goes away, in the Android app as in the
  browser: only the new one's stays.
- The key belongs to the channel, not to the token: two scripts can feed
  the same thread.
- Each thread has its own rhythm on the [home page](using-heraut.md#the-home-page):
  in a channel of reports, one `thread_key` per job (`restic-check`,
  `nas-backup`) flags the one that stops coming, even if the others keep
  writing.

```sh
notify --thread disk-nas --tone error -p urgent -t "Disk full" -m "/srv at 97%"
# later
notify --thread disk-nas --tone success -t "Disk back below the threshold" -m "/srv at 71%"
```

Unlike `dedupe_key`, which ignores the second message, `thread_key` keeps
it and brings it forward.

A thread belongs to the token that started it: another token giving the
same key in the channel gets its own thread (stored as `key@prefix`, the
prefix of its token), so it can neither replace nor resolve the first
one's alerts.

A tool that sends all its alerts to the same URL cannot give a key:
`thread_from` then reads it in each message (see
[Linking the alert and its recovery](#linking-the-alert-and-its-recovery)).

### Buttons

`actions` adds up to three buttons to the message. An `http` button (the
default type) makes **the Héraut server** call a URL: a Home Assistant
webhook that closes the gate, for example. A `view` button simply opens a
link.

```json
{
  "title": "Gate open for 20 min",
  "priority": "urgent",
  "tone": "warning",
  "actions": [
    {"label": "Close the gate", "url": "http://homeassistant.lan:8123/api/webhook/heraut-gate-8f3k2", "confirm": true},
    {"label": "Camera", "type": "view", "url": "https://homeassistant.example.org/dashboard-cameras"}
  ]
}
```

| Field | Role | Limit |
|---|---|---|
| `label` | Text of the button (required) | 40 characters |
| `url` | URL called (`http`) or opened (`view`) (required) | http(s) URL |
| `type` | `http` (default) or `view` | |
| `confirm` | `true`: asks for a confirmation before the call | |
| `method` | `GET`, `POST` (default), `PUT`, `PATCH`, `DELETE`; `http` only | |
| `headers` | Headers of the call, e.g. `{"Authorization": "Bearer …"}`; `http` only | 10 headers |
| `body` | Body of the call (JSON is detected: `Content-Type: application/json`); `http` only | 8 KB |

Security:

- An `http` button can only target the hosts the administrator lists in
  `HERAUT_ACTION_HOSTS` (`homeassistant.lan:8123`, or a name without a
  port for all its ports). A message that targets another one is refused
  when sent (`400`, field `actions[0].url`). Without this variable, `http`
  buttons are refused.
- The URL, headers and body stay on the server: devices only receive the
  button's label and its result. A webhook identifier thus never leaves
  Héraut.
- The call has 10 s to succeed; redirects are not followed. A given
  button runs only once at a time.

Result:

- **Succeeded** (a `2xx` answer): the button greys out with the time
  ("Done at 10:32") and cannot be used again. Héraut adds to the
  message's thread a "Done: Close the gate" ("Fait : …" if
  `HERAUT_LANGUAGE` is `fr`), with the `success` tone, which replaces it
  in the channel and counts as its resolution ("recovered after 20 min",
  removed from the home page's problems). A message without a
  `thread_key` gets one for the occasion. This follow-up message does not
  notify, and stays read if the channel was. The message's other buttons
  stay in the thread (**See the thread**).
- **Failed** (another code, time out, unreachable): the reason shows
  below the button ("HTTP 500", in the server's language), which stays
  active to try again. Nothing is posted.

The state of the buttons updates live on all devices. In the Android
app, the buttons are also on the notification: a tap runs the action
without opening the app, except for a `confirm` button, which opens the
message to be confirmed there. Web Push notifications and the Discord
webhook format have no buttons.

#### Example: Home Assistant

On the Héraut side, allow Home Assistant:

```sh
HERAUT_ACTION_HOSTS=homeassistant.lan:8123
```

On the Home Assistant side, in `configuration.yaml`, a command that sends
to Héraut, the token being in `secrets.yaml`
(`heraut_auth: "Bearer nt_xxxxxxxx_..."`):

```yaml
rest_command:
  heraut:
    url: https://heraut.example.org/api/v1/messages
    method: POST
    headers:
      Authorization: !secret heraut_auth
    content_type: application/json
    payload: >
      {{ {"channel": channel | default(""), "title": title,
          "content": message | default(""),
          "priority": priority | default("normal"), "tone": tone | default(""),
          "actions": actions | default([])} | to_json }}
```

An automation triggered by a webhook does the button's job. The webhook
identifier acts as a password: make it long and random. `local_only`
refuses calls from the Internet:

```yaml
- alias: "Héraut: close the gate"
  triggers:
    - trigger: webhook
      webhook_id: heraut-gate-8f3k2
      allowed_methods: [POST]
      local_only: true
  actions:
    - action: cover.close_cover
      target:
        entity_id: cover.gate
```

And the alert that carries the button:

```yaml
- alias: "Gate left open"
  triggers:
    - trigger: state
      entity_id: cover.gate
      to: open
      for: "00:20:00"
  actions:
    - action: rest_command.heraut
      data:
        channel: home
        title: Gate open for 20 min
        priority: urgent
        tone: warning
        actions:
          - label: Close the gate
            url: http://homeassistant.lan:8123/api/webhook/heraut-gate-8f3k2
            confirm: true
```

Home Assistant answers `200` to a webhook as soon as it receives it,
before running the automation: "Done" means the order went out, not that
the gate is closed. To confirm it, the automation can itself send a
message to Héraut once the action is done.

### Images

The images of messages (avatar, images and icons of embeds) are
**downloaded by Héraut on receipt**, then served from the server: they
stay visible even if the source disappears, and your devices never
contact the original site.

- Formats: PNG, JPEG, GIF, WebP, BMP; 5 MB at most.
- Only public addresses are contacted. For images on a local network,
  the administrator must allow it (`HERAUT_IMAGE_ALLOWED_NETS`).
- An image that cannot be downloaded does not stop the message: it is
  replaced by "Image unavailable". So is every new image once the stored
  images reach the server's limit (`HERAUT_MEDIA_MAX_SIZE`, 2 GB by
  default); space comes back as old messages are deleted.
- An avatar given by an icon name (`mdi-…`, `si-…`, `sh-…`) is downloaded
  from jsDelivr, once, and kept by the server.

### Responses

| Code | Body | Meaning |
|---|---|---|
| `201` | `{"id": 42, "seq": 1234, "channel": "backups"}` | Message stored |
| `200` | `{"id": 42, "channel": "backups", "duplicate": true}` | Duplicate (`dedupe_key` already seen), ignored |
| `400` | error | Invalid message |
| `401` | error | Token missing, unknown or revoked |
| `403` | error | Channel not allowed for this token |
| `404` | error | Unknown channel |
| `413` | error | Request too large (256 KB at most) |
| `429` | error | Rate exceeded; the `Retry-After` header gives the wait in seconds |

An error has this shape, with the field at fault when there is one:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "embeds[0].fields[2].value: is required",
    "field": "embeds[0].fields[2].value"
  }
}
```

A `4xx` error comes from the message: sending it again as is will fail
again. A `5xx` error, a `429` or an unreachable server are worth another
try a bit later.

## The `notify` tool

For shell scripts, [tools/notify](../../tools/notify/README.md) saves
writing JSON. Two versions with the same options: `notify` (bash and
curl) and `notify.py` (Python 3, standard library only).

Configuration, in `~/.config/heraut/notify.conf` (mode `600` required):

```sh
HERAUT_URL=https://heraut.example.org
HERAUT_TOKEN=nt_xxxxxxxx_...
```

Examples:

```sh
notify "Backup done"

notify -c backups -p silent --tone success -t "NAS backup" \
       -d "Done in **3 min**" --color green \
       --field "Size=12 GB:inline" --field "Duration=3 min:inline"

journalctl -u restic --since today | tail -20 | notify -c backups -t "restic log" -m -

notify -c home -p urgent -t "Gate open" \
       --confirm-action "Close=http://homeassistant.lan:8123/api/webhook/heraut-gate-8f3k2"

notify -p urgent --tone error --sender nas --avatar 💾 \
       -t "Disk full" -m "/srv at **97%**" --dedupe-key "disk-full-$(date +%F)"
```

| Option | Field |
|---|---|
| `-t`, `--title` | `title` |
| `-m`, `--message` (or first argument; `-` reads standard input) | `content` |
| `-c`, `--channel` | `channel` |
| `-p`, `--priority` | `priority` |
| `--tone` | `tone` |
| `--sender`, `--avatar` | `sender`, `avatar` |
| `--url` | `click_url`, and link of the embed's title |
| `--dedupe-key` | `dedupe_key` |
| `--thread` | `thread_key` |
| `--action LABEL=URL` | `http` button (POST), repeatable, 3 buttons at most |
| `--confirm-action LABEL=URL` | `http` button with a confirmation |
| `--link LABEL=URL` | `view` button, which opens the URL |
| `-d`, `--description` | description of the embed |
| `--color` | colour of the embed: `green red orange yellow blue purple grey` or `#RRGGBB` |
| `--field NAME=VALUE` | field of the embed, repeatable; `:inline` suffix to put them side by side |
| `--image`, `--thumbnail` | large image, thumbnail top right |
| `--author`, `--footer` | author line, footer of the embed |
| `--timestamp` | current time in the embed's footer |
| `-q`, `--quiet` | nothing is printed on success |

Any of the embed options (`-d`, `--color`, `--field`, `--image`,
`--thumbnail`, `--author`, `--footer`, `--timestamp`) makes a rich
message, whose title is that of `-t`.

`notify` retries 3 times (after 5, 15 and 40 s) if the server is
unreachable, answers a `5xx` error or is rate limited. Exit code: `0`
sent, `1` not sent, `2` option or configuration error.

In Python:

```python
import notify
notify.send(title="Backup done", message="Duration: **3 min**", tone="success")
```

Buttons are written as in the API, or `"LABEL=URL"` for a simple `http`
button:

```python
notify.send(title="Gate open", priority="urgent", actions=[
    {"label": "Close", "url": "http://homeassistant.lan:8123/api/webhook/heraut-gate-8f3k2", "confirm": True},
    "Turn the lights on=http://homeassistant.lan:8123/api/webhook/heraut-lights-2m9q7",
    {"label": "Camera", "type": "view", "url": "https://homeassistant.example.org/dashboard-cameras"},
])
```

## Third-party tools: the Discord webhook

Many tools can send their alerts to a Discord webhook: Sonarr, Radarr,
Diun, Gatus, Uptime Kuma, Home Assistant, and everything that goes
through shoutrrr. Héraut accepts this format, with nothing to change in
the tool but the URL.

1. Create a token of the **Discord webhook** kind (Settings → Tokens).
   Its URL shows at creation:
   `https://heraut.example.org/api/webhooks/<id>/<secret>`.
2. Give this URL to the tool, as a Discord webhook's.
3. For its name and icon, fill in the token's **defaults** (sender,
   avatar). The `username` and `avatar_url` the tool sends take
   precedence.

Héraut reads `content`, `username`, `avatar_url` and `embeds` (see
[Embeds](formatting.md#embeds)). The other fields of the Discord format
are ignored.

**Tone**: the colour of the first embed gives it. Red: `error`, orange or
yellow: `warning`, green: `success`, blue: `info`. A grey, dark or purple
colour gives none.

**URL parameters**, to add to the webhook's URL:

| Parameter | Role |
|---|---|
| `?channel=SLUG` | Another channel than the token's, if it is allowed |
| `?priority=silent\|normal\|urgent` | Priority of the message |
| `?tone=success\|info\|warning\|error` | Tone, instead of the colour's |
| `?tone=auto` | `success` for the message that resolves the alert of its thread, see [Linked messages](#linked-messages); for tools whose recovery has no colour |
| `?tone=none` | No tint: neither the embed's colour nor the token's default apply (the embed keeps its colour) |
| `?thread=KEY` | [Thread](#linked-messages) with a fixed key |
| `?thread_from=…` | Thread whose key is read in the message, see below |
| `?wait=true` | Answers `200` with the created message, instead of `204` |

Precedence for the tone: `?tone=`, then the embed's colour, then the
token's default; `?tone=none` cuts this order short. For the priority:
`?priority=`, then the token.

### Linking the alert and its recovery

A tool sends all its alerts to the same URL. `thread_from` says where to
read, in each message, what is being watched: the `?thread_from=`
parameter of a webhook's URL, or the `thread_from` field of the native
API. Both take the same values.

| Value | Read in |
|---|---|
| `title` | the message's title (native API), else the first embed's, else the first line of the text |
| `author` | the author name of the first embed |
| `bold` | the first **bold** passage of the first embed's description, else of the text |
| `field:NAME` | the value of the embed field called `NAME` |
| `content` | the whole text |

The words that tell the state (*down*, *up*, *resolved*, *triggered*,
*healthy*, *above*, *below*, *threshold*, *exceeded*, *en panne*,
*rétabli*…), emojis and punctuation are removed: "❌ Your service NAS
went down" and "✅ Your service NAS is up!" give the same key, `nas`.
With nothing readable, the message stays alone.

With `tone` set to `auto`, the recovery turns green and shows how long
the outage lasted, even when the tool sends no colour.

Examples, to check on a first message of your tool:

| Tool | Setting |
|---|---|
| Gatus (Discord webhook) | `?thread_from=bold` (the name of the check is in bold) |
| Uptime Kuma (Discord webhook) | `?thread_from=field:Service%20Name` |
| Beszel (Discord webhook) | `?thread_from=title&tone=auto` ("… above threshold" then "… below threshold") |
| Beszel (shoutrrr generic, native API) | `thread_from: title` and `tone: auto` in the body; with shoutrrr, `$thread_from=title&$tone=auto` in the URL |

## Gotify format (removed)

The Gotify format (`POST /message`), used for the migration, was removed
in v0.6.0: a script that still uses it gets a `404`. It moves to
`POST /api/v1/messages` or to `notify`, with its token regenerated as a
Héraut token.
