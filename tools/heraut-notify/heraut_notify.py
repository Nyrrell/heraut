#!/usr/bin/env python3
"""heraut_notify.py: send a message to heraut from Python. Standard library only.

    heraut_notify.py --channel alerts --priority urgent --title "Disque plein" \\
              --description "/srv à 97 %" --field "Hôte=nas:inline"

Configuration: HERAUT_URL and HERAUT_TOKEN (a native token, nt_...), or the
same KEY=VALUE lines in ~/.config/heraut/heraut-notify.conf (mode 0600; a file
readable by others is refused). The environment wins over the file.

Same options and exit status as the bash version (tools/heraut-notify/heraut-notify).
It can also be imported: heraut_notify.send(title=..., message=...).
"""

import argparse
import json
import os
import re
import stat
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone

COLORS = {
    "green": "#2ecc71",
    "red": "#e74c3c",
    "orange": "#e67e22",
    "yellow": "#f1c40f",
    "blue": "#3498db",
    "purple": "#9b59b6",
    "grey": "#95a5a6",
    "gray": "#95a5a6",
}
PRIORITIES = ("silent", "normal", "urgent")
TONES = ("success", "info", "warning", "error", "auto", "none")
# Delays before the 3 retries (seconds): about a minute in all, enough for
# the nightly backup stop of the server.
RETRY_DELAYS = (5, 15, 40)
URL_RE = re.compile(r"^https?://\S+$")


class UsageError(Exception):
    """Bad option or configuration (exit status 2)."""


class SendError(Exception):
    """The server refused the message or could not be reached (exit status 1)."""


def config_path():
    if os.environ.get("HERAUT_NOTIFY_CONF"):
        return os.environ["HERAUT_NOTIFY_CONF"]
    base = os.environ.get("XDG_CONFIG_HOME") or os.path.join(os.path.expanduser("~"), ".config")
    return os.path.join(base, "heraut", "heraut-notify.conf")


def load_config():
    """Returns (url, token): environment first, then the config file."""
    url = os.environ.get("HERAUT_URL", "")
    token = os.environ.get("HERAUT_TOKEN", "")
    path = config_path()
    if (not url or not token) and os.path.isfile(path):
        mode = stat.S_IMODE(os.stat(path).st_mode)
        if mode & 0o077:
            raise UsageError(f'{path} is readable by other users (mode {mode:o}): run chmod 600 "{path}"')
        with open(path, encoding="utf-8") as f:
            for line in f:
                m = re.match(r"^\s*(HERAUT_URL|HERAUT_TOKEN)\s*=\s*(.*?)\s*$", line)
                if not m:
                    continue
                value = m.group(2)
                if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
                    value = value[1:-1]
                if m.group(1) == "HERAUT_URL" and not url:
                    url = value
                elif m.group(1) == "HERAUT_TOKEN" and not token:
                    token = value
    if not url:
        raise UsageError(f"HERAUT_URL is not set (environment or {path})")
    if not token:
        raise UsageError(f"HERAUT_TOKEN is not set (environment or {path})")
    return url.rstrip("/"), token


def parse_color(color):
    if color in COLORS:
        return COLORS[color]
    if re.fullmatch(r"#[0-9a-fA-F]{6}", color):
        return color
    raise UsageError(f'color must be a name (green, red...) or #RRGGBB, not "{color}"')


def parse_field(spec):
    name, sep, value = spec.partition("=")
    inline = value.endswith(":inline")
    if inline:
        value = value[: -len(":inline")]
    if not sep or not name or not value:
        raise UsageError(f'field "{spec}" must be NAME=VALUE')
    return {"name": name, "value": value, "inline": inline}


def build(
    channel=None,
    priority=None,
    tone=None,
    sender=None,
    avatar=None,
    title=None,
    message=None,
    description=None,
    color=None,
    fields=(),
    url=None,
    image=None,
    thumbnail=None,
    author=None,
    footer=None,
    timestamp=False,
    dedupe_key=None,
    thread_key=None,
    actions=(),
):
    """Returns the JSON body of POST /api/v1/messages."""
    if priority and priority not in PRIORITIES:
        raise UsageError(f'priority must be silent, normal or urgent, not "{priority}"')
    if tone and tone not in TONES:
        raise UsageError(f'tone must be success, info, warning, error, auto or none, not "{tone}"')
    for u in (url, image, thumbnail):
        if u and not URL_RE.match(u):
            raise UsageError(f'"{u}" is not an http(s) URL (local images are not supported yet)')
    if len(actions) > 3:
        raise UsageError("3 buttons at most (--action, --confirm-action, --link)")
    buttons = [button(a) for a in actions]
    embed = any([description, color, fields, image, thumbnail, author, footer, timestamp])
    if not (title or message or embed):
        raise UsageError("nothing to send: give a title, a message or a description")

    body = {"channel": channel, "priority": priority, "tone": tone, "sender": sender, "avatar": avatar, "content": message, "click_url": url, "dedupe_key": dedupe_key, "thread_key": thread_key}
    if embed:
        e = {
            "title": title,
            "url": url,
            "description": description,
            "color": parse_color(color) if color else None,
        }
        if timestamp:
            e["timestamp"] = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        if author:
            e["author"] = {"name": author}
        if footer:
            e["footer"] = {"text": footer}
        if image:
            e["image"] = {"url": image}
        if thumbnail:
            e["thumbnail"] = {"url": thumbnail}
        if fields:
            e["fields"] = [parse_field(f) for f in fields]
        body["embeds"] = [{k: v for k, v in e.items() if v}]
    else:
        body["title"] = title
    if buttons:
        body["actions"] = buttons
    return {k: v for k, v in body.items() if v}


def button(a):
    """A button, as given to build(): a dict as in the API ({"label",
    "url", "confirm"...}), "LABEL=URL" (an http action), or a pair (kind,
    "LABEL=URL") with kind http, confirm or view (the command line)."""
    if isinstance(a, dict):
        if not isinstance(a.get("label"), str) or not a["label"]:
            raise UsageError(f"button {a!r} needs a label")
        if not isinstance(a.get("url"), str) or not URL_RE.match(a["url"]):
            raise UsageError(f"button {a!r} needs an http(s) url")
        return dict(a)
    if isinstance(a, str):
        return parse_action("http", a)
    kind, spec = a
    return parse_action(kind, spec)


def parse_action(kind, spec):
    """A button: kind http, confirm or view; spec LABEL=URL."""
    label, sep, target = spec.partition("=")
    if not sep:
        raise UsageError(f'button "{spec}" must be LABEL=URL')
    if not label:
        raise UsageError(f'button "{spec}" needs a label')
    if not URL_RE.match(target):
        raise UsageError(f'"{target}" is not an http(s) URL')
    b = {"label": label, "url": target}
    if kind == "view":
        b["type"] = "view"
    elif kind == "confirm":
        b["confirm"] = True
    return b


def post(base, token, body, delays=RETRY_DELAYS):
    """Sends body, retrying when the server is unreachable, rate limited or
    failing (5xx). Returns the server's answer."""
    data = json.dumps(body, ensure_ascii=False).encode("utf-8")
    attempt = 0
    while True:
        req = urllib.request.Request(
            base + "/api/v1/messages",
            data=data,
            method="POST",
            headers={
                "Authorization": "Bearer " + token,
                "Content-Type": "application/json",
                "User-Agent": "heraut-notify",
            },
        )
        retry_after = None
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.loads(resp.read() or b"{}")
        except urllib.error.HTTPError as e:
            raw = e.read()
            if e.code != 429 and e.code < 500:
                raise SendError(f"HTTP {e.code}: {error_message(raw)}") from None
            error = SendError(f"HTTP {e.code}: {error_message(raw)}")
            if e.code == 429 and (e.headers.get("Retry-After") or "").isdigit():
                retry_after = min(int(e.headers["Retry-After"]), 60)
        except (urllib.error.URLError, OSError) as e:
            reason = getattr(e, "reason", e)
            error = SendError(f"{base} unreachable: {reason}")
        if attempt >= len(delays):
            raise error
        wait = delays[attempt]
        if retry_after is not None and retry_after > wait:
            wait = retry_after
        attempt += 1
        time.sleep(wait)


def error_message(raw):
    try:
        err = json.loads(raw).get("error", {})
        return err.get("message") or str(err)
    except (ValueError, AttributeError):
        return raw[:300].decode("utf-8", "replace")


def send(**kwargs):
    """Sends a message with the configuration of the environment or file.
    Keyword arguments are those of build(). Returns the server's answer
    ({"id": ..., "channel": ...})."""
    base, token = load_config()
    return post(base, token, build(**kwargs))


def retry_delays():
    raw = os.environ.get("HERAUT_RETRY_DELAYS")
    if raw is None:
        return RETRY_DELAYS
    return tuple(float(x) for x in raw.split())


def main(argv=None):
    p = argparse.ArgumentParser(
        prog="heraut_notify.py",
        description="Send a message to heraut.",
        epilog="Any of --description, --color, --field, --image, --thumbnail, --author, --footer or "
        "--timestamp makes a rich message (embed) whose title is --title. Exit status: 0 sent, "
        "1 not sent, 2 usage or configuration error.",
    )
    p.add_argument("-c", "--channel", help="channel (default: the token's channel)")
    p.add_argument("-p", "--priority", choices=PRIORITIES, help="default: normal")
    p.add_argument("--tone", choices=TONES, help="tint of the message")
    p.add_argument("--sender", help="who sends it, shown with an avatar")
    p.add_argument("--avatar", help="sender's avatar: an emoji, 1-2 letters, an http(s) image URL or an icon name (mdi-server, sh-gatus)")
    p.add_argument("-t", "--title")
    p.add_argument("-m", "--message", help='content, Markdown ("-" reads standard input)')
    p.add_argument("text", nargs="?", help="the message, if -m is not given")
    p.add_argument("-d", "--description", help="description of a rich message (embed), Markdown")
    p.add_argument("--color", help="green red orange yellow blue purple grey, or #RRGGBB")
    p.add_argument("--field", action="append", default=[], metavar="NAME=VALUE", help='repeatable; ":inline" suffix')
    p.add_argument("--url", help="link of the message (and of the embed title), opened from the message")
    p.add_argument("--image", help="large image (http/https URL)")
    p.add_argument("--thumbnail", help="small image (http/https URL)")
    p.add_argument("--author")
    p.add_argument("--footer")
    p.add_argument("--timestamp", action="store_true", help="show the current time in the embed")
    p.add_argument("--dedupe-key", help="send once: the same key is ignored afterwards")
    p.add_argument("--thread", help="link to the earlier messages with this key in the channel (an alert, then its resolution)")
    p.add_argument("--action", dest="actions", action="append", default=[], type=lambda s: ("http", s), metavar="LABEL=URL",
                   help="button that has heraut POST to URL (its host must be in HERAUT_ACTION_HOSTS); 3 at most")
    p.add_argument("--confirm-action", dest="actions", action="append", type=lambda s: ("confirm", s), metavar="LABEL=URL",
                   help="the same, asking before it runs")
    p.add_argument("--link", dest="actions", action="append", type=lambda s: ("view", s), metavar="LABEL=URL", help="button that opens URL")
    p.add_argument("-q", "--quiet", action="store_true", help="print nothing on success")
    args = p.parse_args(argv)

    try:
        if args.message is not None and args.text is not None:
            raise UsageError("message given twice (-m and argument)")
        message = args.message if args.message is not None else args.text
        if message == "-":
            message = sys.stdin.read().rstrip("\n")
        body = build(
            channel=args.channel,
            priority=args.priority,
            tone=args.tone,
            sender=args.sender,
            avatar=args.avatar,
            title=args.title,
            message=message,
            description=args.description,
            color=args.color,
            fields=args.field,
            url=args.url,
            image=args.image,
            thumbnail=args.thumbnail,
            author=args.author,
            footer=args.footer,
            timestamp=args.timestamp,
            dedupe_key=args.dedupe_key,
            thread_key=args.thread,
            actions=args.actions,
        )
        base, token = load_config()
    except UsageError as e:
        print(f"heraut-notify: {e}", file=sys.stderr)
        return 2
    try:
        resp = post(base, token, body, retry_delays())
    except SendError as e:
        print(f"heraut-notify: {e}", file=sys.stderr)
        return 1
    if not args.quiet:
        print(f"sent (id {resp.get('id', '?')})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
