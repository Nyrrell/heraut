# Formatting a message

*English · [Français](../fr/formatting.md)*

A message is made of, from top to bottom:

1. the **title** (`title`);
2. the **sender** and its avatar (`sender`, `avatar`), if there is one
   (without a title, they take its place);
3. the **content** (`content`), in Markdown;
4. the **embeds** (`embeds`), Discord-style rich blocks.

The **tone** (`tone`) gives the icon on the channel's line, on the left;
errors, warnings and urgent messages become tinted cards.

To see how reference messages look, open your server's `/demo` page. To
test yours before sending it, paste it in **Settings → Preview** (see
[Message preview](using-heraut.md#message-preview)).

## Markdown

The content, the description of embeds and the value of their fields
accept Discord's Markdown.

| Write | To get |
|---|---|
| `**bold**` | **bold** |
| `*italic*` or `_italic_` | *italic* |
| `__underline__` | underline |
| `~~strikethrough~~` | ~~strikethrough~~ |
| `\|\|spoiler\|\|` | hidden text, revealed by a click |
| `` `code` `` | `code` |
| `[text](https://example.org)` | masked link |
| `https://example.org` | automatic link |
| `<t:1795267800:R>` | date, see [Dates](#dates) |

The blocks, each at the start of a line:

````markdown
# Large heading
## Medium heading
### Small heading
-# Small greyed line, for a detail

> One-line quote
>>> Quote that runs
until the end of the message

- bulleted list
- second item

1. numbered list
2. second item

```
code block
on several lines
```
````

A line break in the text is kept. A code block has a button in its
corner to copy its content (on hover on a computer).

What does not exist, as on Discord: tables, Markdown images (use an
embed), horizontal rules and HTML, which is shown as is. Links work only
with `http`, `https` and `mailto`.

## Dates

`<t:TIMESTAMP:STYLE>` shows a date in the time zone, language and clock
(24 h or 12 h, Settings → Appearance) of the device that reads it.
`TIMESTAMP` is a Unix time in seconds (`date +%s`). Hovering gives the
full date.

With `1795267800` (21 November 2026, 14:30 in Paris), on a device in
English with a 24-hour clock:

| Style | Result |
|---|---|
| `t` | 14:30 |
| `T` | 14:30:00 |
| `d` | 21/11/2026 |
| `D` | 21 November 2026 |
| `f` (default) | 21 November 2026 at 14:30 |
| `F` | Saturday 21 November 2026 at 14:30 |
| `R` | 3 hours ago, in 2 days… |

```sh
heraut-notify -t "Certificate" -m "Expires <t:$(date -d '+30 days' +%s):R>"
```

## Embeds

An embed is a framed block, with a colour bar on the left. A message has
up to 10. The format is Discord's: an embed valid for Discord is valid for
Héraut.

```json
{
  "title": "NAS backup",
  "url": "https://nas.lan/backups",
  "description": "Done **without errors**.",
  "color": "#2ecc71",
  "timestamp": "2026-11-21T13:30:00Z",
  "author": { "name": "restic", "icon_url": "https://example.org/restic.png" },
  "thumbnail": { "url": "https://example.org/nas.png" },
  "fields": [
    { "name": "Size", "value": "12 GB", "inline": true },
    { "name": "Duration", "value": "3 min", "inline": true },
    { "name": "Repository", "value": "`/raid/backups`" }
  ],
  "image": { "url": "https://example.org/chart.png" },
  "footer": { "text": "nas.lan", "icon_url": "https://example.org/nas-small.png" }
}
```

| Field | Role | Limit |
|---|---|---|
| `title` | Title of the embed | 256 characters |
| `url` | Link of the title | http(s) URL |
| `description` | Main text, in Markdown | 4,096 characters |
| `color` | Colour of the bar: `"#RRGGBB"` or an integer (Discord format, `3066993`) | |
| `timestamp` | ISO 8601 date with a time zone, shown in the footer | |
| `author.name`, `author.url`, `author.icon_url` | Author line, above the title | name: 256 characters |
| `fields[]` | Name / value pairs (value in Markdown); `inline: true` puts them side by side, up to three per row | 25 fields; name 256, value 1,024 characters |
| `thumbnail.url` | Thumbnail, top right | |
| `image.url` | Large image, below the fields | |
| `footer.text`, `footer.icon_url` | Footer of the embed | 2,048 characters |

- An embed cannot be empty, and its fields always have a name and a
  value.
- The text of all the embeds of a message stays under 6,000 characters in
  total (titles, descriptions, fields, authors and footers).
- Images are downloaded by Héraut, see
  [Images](sending-messages.md#images).
- Discord fields Héraut does not know (`video`, `provider`…) are ignored.

With `heraut-notify`, the options `-d`, `--color`, `--field`, `--image`,
`--thumbnail`, `--author`, `--footer` and `--timestamp` build an embed
without writing JSON.

## Tone

`tone` gives the message its icon and colour on the channel's line, to
spot it at a glance; an `error` or a `warning` (and an `urgent` message)
is a card with a tinted border and background, named by its tone
("Error", "Urgent warning"):

| `tone` | Colour | For |
|---|---|---|
| `success` | green | a task that succeeded |
| `info` | blue | a piece of information |
| `warning` | orange | something to keep an eye on |
| `error` | red | a failure |

Without `tone`, the message takes its token's default tone, if it has one
(see [The sending token](sending-messages.md#the-sending-token)). In the
[Discord webhook](sending-messages.md#third-party-tools-the-discord-webhook)
format, the colour of the first embed gives it first: red for `error`,
orange or yellow for `warning`, green for `success`, blue for `info`.

`tone` set to `auto` gives `success` to the message that resolves the
alert of its [thread](sending-messages.md#linked-messages) ("below
threshold", "is up", "recovered"…), and otherwise lets the colour or the
token decide. `tone` set to `none` stores the message without a tone:
neither the embed's colour (still shown on the embed) nor the token's
default apply. An `urgent` message is then still tinted red (see below).

An `urgent` message without a tone is tinted red. The tone changes
nothing to the notification: that is the job of the
[priority](sending-messages.md#priority).

## Sender and avatar

`sender` shows a name under the title, after a small square avatar. It
is useful when several jobs write to the same channel.

`avatar` accepts:

- an **emoji**: `💾`, `🔥`, `✅`;
- **one or two letters or digits**: `NS`, `R2`;
- an `http(s)` **image URL**, downloaded like the other images;
- an **icon name**: `mdi-backup-restore` or `si-proxmox` (line icon, white
  on the badge), `sh-gatus` or `gatus` (colour logo). The families are
  those of the [channel icons](using-heraut.md#channels-and-categories);
  an unknown name leaves the message without an avatar.

Without `avatar`, the sender's initial is the avatar.

A message without `sender` or `avatar` takes the token's, if it has
defaults: a third-party tool thus keeps its name and icon without sending
them.

## Link of the message

`click_url` attaches to the message a link to an external page: a
dashboard, an alert, a log… It opens from the external-link icon among
the message's actions (on hover on a computer), or from "Open the link"
in the long-press menu on a phone. Tapping the notification always opens
the message in Héraut.
