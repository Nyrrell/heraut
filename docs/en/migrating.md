# Coming from another tool

*English · [Français](../fr/migrating.md)*

How to move scripts and services from ntfy, Gotify, Pushover, Apprise,
shoutrrr or a Discord webhook to Héraut. Each section shows the usual call, its Héraut
equivalent and how the fields match. The fields themselves are described
in [Sending messages](sending-messages.md).

Before starting:

- **Channels**: one per ntfy topic, Gotify application or kind of
  message (Settings → Channels).
- **Tokens**: one per script or service is easiest to revoke; a token
  writes in its default channel, and in the others it is allowed
  (Settings → Tokens). Its **defaults** (sender, avatar, priority, tone)
  spare repeating them in each message.
- **Priority**: Héraut has three, `silent`, `normal` and `urgent`. The
  **tone** (`success`, `info`, `warning`, `error`) tints the message;
  it plays the part of ntfy's tags or of an emoji in the title.
- **Alert and recovery**: with a `thread_key`, a recovery folds into its
  alert's thread (see [Linked messages](sending-messages.md#linked-messages)).

For shell scripts, [`heraut-notify`](sending-messages.md#the-heraut-notify-tool) saves
writing JSON: each example gives its `heraut-notify` line too.

## From ntfy

Before:

```sh
curl -H "Title: NAS backup" -H "Priority: low" -H "Tags: white_check_mark" \
     -H "Click: https://nas.lan/backups" \
     -d "Done in 3 min" https://ntfy.example.org/backups
```

After:

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"channel": "backups", "title": "NAS backup", "content": "Done in 3 min",
          "priority": "silent", "tone": "success", "click_url": "https://nas.lan/backups"}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -c backups -p silent --tone success --url https://nas.lan/backups -t "NAS backup" "Done in 3 min"
```

| ntfy | Héraut |
|---|---|
| Topic (in the URL) | `channel`, or the token's default channel |
| Body | `content`, always [Markdown](formatting.md#markdown) (no `Markdown: yes` needed) |
| `Title` | `title` |
| `Priority: 1`, `2` (`min`, `low`) | `"priority": "silent"` |
| `Priority: 3`, `4` (`default`, `high`) | `"priority": "normal"` |
| `Priority: 5` (`max`, `urgent`) | `"priority": "urgent"` |
| `Tags` | No tags: `tone` for the colour (`warning`, `error`…), emojis in the title if you want them |
| `Click` | `click_url` |
| `Icon` | `avatar` (image URL or icon name) |
| `Attach` (an image URL) | `image.url` of an [embed](formatting.md#embeds) |
| `Actions`: `view` | a [button](sending-messages.md#buttons) of type `view` |
| `Actions`: `http` | a button of type `http` (default), called by the server; its host must be listed in `HERAUT_ACTION_HOSTS` |
| `Authorization: Bearer tk_…` | `Authorization: Bearer nt_…`, the Héraut token |

ntfy's `Delay`, `Email` and `Call` have no equivalent.

## From Gotify

Before:

```sh
curl "https://gotify.example.org/message?token=AbCdEf" \
     -F "title=Disk full" -F "message=/srv at 97%" -F "priority=8"
```

After:

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"title": "Disk full", "content": "/srv at **97%**", "priority": "urgent", "tone": "error"}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -p urgent --tone error -t "Disk full" "/srv at **97%**"
```

| Gotify | Héraut |
|---|---|
| Application (its token) | A Héraut token whose default channel is the application's channel |
| `?token=` or `X-Gotify-Key` | `Authorization: Bearer nt_…` only |
| `title` | `title` |
| `message` | `content`, always Markdown (no `extras` needed) |
| `priority` 0 to 3 | `"priority": "silent"` |
| `priority` 4 to 7 | `"priority": "normal"` |
| `priority` 8 to 10 | `"priority": "urgent"` |
| `extras` → `client::notification` → `click.url` | `click_url` |
| `extras` → `client::notification` → `bigImageUrl` | `image.url` of an [embed](formatting.md#embeds) |

The application's image becomes the token's default **avatar**.

## From Pushover

Before:

```sh
curl -F "token=APP_TOKEN" -F "user=USER_KEY" \
     -F "title=Gate open" -F "message=Open for 20 min" -F "priority=1" \
     -F "url=https://ha.example.org/cameras" -F "url_title=Camera" \
     https://api.pushover.net/1/messages.json
```

After:

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"title": "Gate open", "content": "Open for 20 min", "priority": "urgent", "tone": "warning",
          "actions": [{"label": "Camera", "type": "view", "url": "https://ha.example.org/cameras"}]}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -p urgent --tone warning --link "Camera=https://ha.example.org/cameras" -t "Gate open" "Open for 20 min"
```

| Pushover | Héraut |
|---|---|
| `token` and `user` | One Héraut token, in `Authorization: Bearer nt_…` |
| `title` | `title` |
| `message` (`html=1` for HTML) | `content`, in Markdown: `**bold**`, `[text](url)` |
| `priority` -2, -1 | `"priority": "silent"` |
| `priority` 0 | `"priority": "normal"` |
| `priority` 1, 2 | `"priority": "urgent"` |
| `url` alone | `click_url` |
| `url` and `url_title` | a `view` [button](sending-messages.md#buttons): `url_title` gives its label |
| `device` | No equivalent: a channel's mode is set on each device |

Pushover's sounds become the three notification categories of the
Android app (*Urgent*, *Normal*, *Silent*), whose sound is set in Android's
settings, see [Android app](using-heraut.md#android-app).

## From Apprise

Apprise (used by changedetection.io, Healthchecks and many others) sends
to Héraut with its `jsons://` notification: a JSON `POST`, whose
`message` field is renamed `content` and the token passed as a header.

```
jsons://heraut.example.org/api/v1/messages?+Authorization=Bearer%20nt_…&:message=content&:version&:type
```

- `+Authorization=Bearer%20nt_…`: the header with the token (`%20` for
  the space).
- `:message=content`: Apprise's text goes in `content`.
- `:version&:type`: removes the two fields Héraut does not use (it would
  ignore them anyway).
- `:channel=backups`, `:tone=warning`, `:priority=urgent`,
  `:thread_key=nas`…: any other field of the
  [API](sending-messages.md#the-fields), with a fixed value.

`json://` instead of `jsons://` for a Héraut reached in HTTP, on the local
network (`json://heraut.lan:8080/api/v1/messages?…`).

## From shoutrrr

shoutrrr (used by Beszel, Watchtower, Scrutiny and others) sends to
Héraut with its `generic` service, as JSON:

```
generic://heraut.example.org/api/v1/messages?template=json&messagekey=content&@Authorization=Bearer%20nt_…
```

- `template=json&messagekey=content`: a JSON body whose text goes in
  `content`; the title already goes in `title`.
- `@Authorization=Bearer%20nt_…`: the header with the token.
- `$channel=backups`, `$tone=error`, `$thread_from=title`…: any other
  field of the [API](sending-messages.md#the-fields), with a fixed value.

`generic+http://` for a Héraut reached in HTTP, on the local network.

A tool that sends all its alerts to one URL (Beszel: one per metric)
links each alert to its recovery with `$thread_from=title&$tone=auto`,
see [Linking the alert and its recovery](sending-messages.md#linking-the-alert-and-its-recovery).

## From a Discord webhook

Before:

```sh
curl -H "Content-Type: application/json" \
     -d '{"username": "Scrutiny", "content": "Disk 3 needs attention",
          "embeds": [{"title": "SMART warning", "description": "**12** reallocated sectors on `/dev/sdc`",
                      "color": 15105570, "fields": [{"name": "Host", "value": "nas", "inline": true}]}]}' \
     https://discord.com/api/webhooks/1234567890/AbCdEf
```

**Keeping the Discord format**: only the URL changes. Create a token of
the **Discord webhook** kind (Settings → Tokens) and use its URL,
`https://heraut.example.org/api/webhooks/<id>/<secret>`, in place of
Discord's. This is the way for a tool that only knows Discord (Sonarr,
Radarr, Diun, Gatus, Uptime Kuma…): nothing else to change, the colour of
the first embed gives the tone, and URL parameters add the rest
(`?priority=urgent`, `?thread_from=…`), see
[Third-party tools](sending-messages.md#third-party-tools-the-discord-webhook).

**Leaving the Discord format**, for a script of your own: the native API
takes the same embeds, and gives what the webhook does not have (title,
priority, tone, buttons, thread…).

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"sender": "Scrutiny", "content": "Disk 3 needs attention", "tone": "warning",
          "embeds": [{"title": "SMART warning", "description": "**12** reallocated sectors on `/dev/sdc`",
                      "color": 15105570, "fields": [{"name": "Host", "value": "nas", "inline": true}]}]}' \
     https://heraut.example.org/api/v1/messages

heraut-notify --sender Scrutiny --tone warning -t "SMART warning" --color orange \
       -d "**12** reallocated sectors on \`/dev/sdc\`" --field "Host=nas:inline" "Disk 3 needs attention"
```

| Discord webhook | Native API |
|---|---|
| The webhook's URL (its token in the path) | `POST /api/v1/messages` with `Authorization: Bearer nt_…` |
| `content` | `content`; or `title` for a short line, which also titles the notification |
| `username` | `sender` |
| `avatar_url` | `avatar` (also an emoji or an icon name) |
| `embeds` | `embeds`, the same (see [Embeds](formatting.md#embeds)); `color` also takes `#RRGGBB` |
| Colour of the first embed, read as the tone | `tone`, given explicitly: the native API does not read it from the colour |
| `?priority=`, `?thread=`, `?thread_from=`, `?channel=` in the URL | the fields `priority`, `thread_key`, `thread_from`, `channel` |
| `tts`, `components`, `allowed_mentions`, `flags`… | No equivalent: ignored by the webhook too |

A token of the Discord kind can be made a Héraut token when regenerated
(the **Make it a Héraut token** box): its secret then works with the
native API, but the webhook's URL no longer does.
