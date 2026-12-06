"""MkDocs hooks: the pages are written to read well on GitHub too.

- The "English · Français" line at the top of each page is dropped: the
  site has its own language switcher.
- Links that leave docs/ (../../deploy/..., ../../tools/...) point to the
  file on GitHub, since the site only holds the docs.
- The home page of each language opens with Héraut's logo.
"""

import re
from urllib.parse import urlsplit

REPO = "https://github.com/Nyrrell/heraut"
SWITCHER = re.compile(r"^\*(English|\[English\]).*\*[ \t]*\n+", re.MULTILINE)
OUTSIDE = re.compile(r"\]\(\.\./\.\./([^)#\s]*)(#[^)\s]*)?\)")


def _github(m: re.Match) -> str:
    path, anchor = m.group(1), m.group(2) or ""
    kind = "tree" if path == "" or path.endswith("/") else "blob"
    return f"]({REPO}/{kind}/main/{path}{anchor})"


def on_page_markdown(markdown, page, config, files):
    markdown = SWITCHER.sub("", markdown, count=1)
    if page.file.src_uri.endswith("README.md"):
        base = urlsplit(config["site_url"]).path  # /heraut/
        markdown = f'<img class="home-logo" src="{base}assets/logo.svg" alt="">\n\n' + markdown
    return OUTSIDE.sub(_github, markdown)
