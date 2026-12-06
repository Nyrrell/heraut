"""Tests of heraut-notify (bash) and heraut_notify.py against a fake heraut server.

    python3 -m unittest discover -s tools/heraut-notify
"""

import json
import os
import stat
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
TOOLS = {
    "bash": ["bash", os.path.join(HERE, "heraut-notify")],
    "python": [sys.executable, os.path.join(HERE, "heraut_notify.py")],
}
TOKEN = "nt_abcdefgh_secret"


class FakeServer:
    """Records the requests; answers with the queued (status, body) pairs,
    then 201."""

    def __init__(self):
        self.requests = []
        self.answers = []
        server = self

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                body = self.rfile.read(int(self.headers["Content-Length"]))
                server.requests.append((self.path, dict(self.headers), json.loads(body)))
                status, answer = server.answers.pop(0) if server.answers else (201, {"id": 42, "channel": "x"})
                data = json.dumps(answer).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def log_message(self, *args):
                pass

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.httpd.server_address[1]}"
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()


class NotifyTest(unittest.TestCase):
    def setUp(self):
        self.server = FakeServer()
        self.home = tempfile.TemporaryDirectory()
        self.addCleanup(self.server.close)
        self.addCleanup(self.home.cleanup)

    def run_tool(self, tool, *args, env=None, stdin=None):
        e = {
            "PATH": os.environ["PATH"],
            "HOME": self.home.name,
            "HERAUT_URL": self.server.url + "/",
            "HERAUT_TOKEN": TOKEN,
            "HERAUT_RETRY_DELAYS": "0 0 0",
        }
        e.update(env or {})
        e = {k: v for k, v in e.items() if v is not None}
        return subprocess.run(TOOLS[tool] + list(args), env=e, input=stdin, capture_output=True, text=True, timeout=30)

    def reset(self):
        self.server.requests.clear()
        self.server.answers.clear()

    def sent(self):
        self.assertEqual(len(self.server.requests), 1)
        path, headers, body = self.server.requests[0]
        self.assertEqual(path, "/api/v1/messages")
        self.assertEqual(headers["Authorization"], "Bearer " + TOKEN)
        return body

    def test_simple_message(self):
        tricky = 'ligne 1\nligne "2"\tété \\ 🔥 \x01'
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "-c", "backups", "-p", "silent", "--tone", "success", "--sender", "restic", "--avatar", "💾", "-t", "Sauvegarde", "-m", tricky, "--url", "https://nas.lan")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(r.stdout.strip(), "sent (id 42)")
                self.assertEqual(
                    self.sent(),
                    {"channel": "backups", "priority": "silent", "tone": "success", "sender": "restic", "avatar": "💾", "title": "Sauvegarde", "content": tricky, "click_url": "https://nas.lan"},
                )

    def test_tone_none(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "--tone", "none", "x")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent().get("tone"), "none")

    def test_without_home(self):
        # systemd services without User=, smartd or NUT hooks, cron: HOME
        # may be unset; the environment is then enough.
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "bonjour", env={"HOME": None})
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent(), {"content": "bonjour"})
                r = self.run_tool(tool, "bonjour", env={"HOME": None, "HERAUT_URL": None})
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertIn("HERAUT_URL is not set", r.stderr)

    def test_embed(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(
                    tool, "-q", "-c", "backups", "-p", "silent", "-t", "Sauvegarde NAS", "-d", "Terminée en **3 min**",
                    "--color", "green", "--field", "Taille=12 Go", "--field", "Durée=3:00:inline",
                    "--url", "https://nas.lan", "--footer", "restic", "--image", "https://nas.lan/g.png",
                )
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(r.stdout, "")
                body = self.sent()
                self.assertEqual(body["click_url"], "https://nas.lan")
                self.assertNotIn("title", body)
                self.assertEqual(
                    body["embeds"],
                    [{
                        "title": "Sauvegarde NAS", "url": "https://nas.lan", "description": "Terminée en **3 min**",
                        "color": "#2ecc71", "footer": {"text": "restic"}, "image": {"url": "https://nas.lan/g.png"},
                        "fields": [
                            {"name": "Taille", "value": "12 Go", "inline": False},
                            {"name": "Durée", "value": "3:00", "inline": True},
                        ],
                    }],
                )

    def test_stdin_and_positional(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "-m", "-", stdin="du texte\nsur deux lignes\n")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent(), {"content": "du texte\nsur deux lignes"})
                self.server.requests.clear()
                r = self.run_tool(tool, "--dedupe-key", "k1", "bonjour")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent(), {"content": "bonjour", "dedupe_key": "k1"})
                self.server.requests.clear()
                r = self.run_tool(tool, "--thread", "nas", "revenu")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent(), {"content": "revenu", "thread_key": "nas"})

    def test_retry_then_success(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                self.server.answers[:] = [(503, {}), (429, {"error": {"message": "slow down"}})]
                r = self.run_tool(tool, "hello")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(len(self.server.requests), 3)

    def test_gives_up(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                self.server.answers[:] = [(502, {})] * 4
                r = self.run_tool(tool, "hello")
                self.assertEqual(r.returncode, 1)
                self.assertIn("HTTP 502", r.stderr)
                self.assertEqual(len(self.server.requests), 4)

    def test_client_error_not_retried(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                self.server.answers[:] = [(404, {"error": {"code": "unknown_channel", "message": "no channel \"nope\""}})]
                r = self.run_tool(tool, "-c", "nope", "hello")
                self.assertEqual(r.returncode, 1)
                self.assertIn('HTTP 404: no channel', r.stderr)
                self.assertEqual(len(self.server.requests), 1)

    def test_unreachable(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "hello", env={"HERAUT_URL": "http://127.0.0.1:1"})
                self.assertEqual(r.returncode, 1)
                self.assertIn("unreachable", r.stderr)

    def test_actions(self):
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                r = self.run_tool(tool, "-t", "Portail ouvert", "--action", "Fermer=http://ha.lan:8123/api/webhook/a=b",
                                  "--confirm-action", "Ouvrir=http://ha.lan:8123/x", "--link", "Caméra=https://cam.lan/")
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertEqual(self.sent()["actions"], [
                    {"label": "Fermer", "url": "http://ha.lan:8123/api/webhook/a=b"},
                    {"label": "Ouvrir", "url": "http://ha.lan:8123/x", "confirm": True},
                    {"label": "Caméra", "url": "https://cam.lan/", "type": "view"},
                ])

    def test_python_buttons(self):
        sys.path.insert(0, HERE)
        import heraut_notify

        body = heraut_notify.build(title="Portail", actions=[
            {"label": "Fermer", "url": "http://ha.lan:8123/api/webhook/x", "confirm": True},
            "Allumer=http://ha.lan:8123/y",
            ("view", "Caméra=https://cam.lan/"),
        ])
        self.assertEqual(body["actions"], [
            {"label": "Fermer", "url": "http://ha.lan:8123/api/webhook/x", "confirm": True},
            {"label": "Allumer", "url": "http://ha.lan:8123/y"},
            {"label": "Caméra", "url": "https://cam.lan/", "type": "view"},
        ])
        with self.assertRaises(heraut_notify.UsageError):
            heraut_notify.build(title="x", actions=[{"label": "Sans URL"}])

    def test_usage_errors(self):
        cases = [
            ([], "nothing to send"),
            (["-p", "loud", "x"], "priority"),
            (["--tone", "pink", "x"], "tone"),
            (["--color", "pink", "x"], "color"),
            (["--field", "novalue", "x"], "NAME=VALUE"),
            (["--image", "/tmp/graph.png", "x"], "not an http(s) URL"),
            (["--action", "Fermer", "x"], "LABEL=URL"),
            (["--action", "Fermer=ftp://x", "x"], "not an http(s) URL"),
            (["--link", "a=https://a.org", "--link", "b=https://a.org", "--link", "c=https://a.org", "--link", "d=https://a.org", "x"], "3 buttons"),
        ]
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                for args, msg in cases:
                    r = self.run_tool(tool, *args)
                    self.assertEqual(r.returncode, 2, (args, r.stderr))
                    if tool == "bash" or msg not in ("priority", "tone"):  # argparse words its own choices error
                        self.assertIn(msg, r.stderr, args)
                self.assertEqual(self.server.requests, [])

    def test_config_file(self):
        conf = os.path.join(self.home.name, ".config", "heraut", "heraut-notify.conf")
        os.makedirs(os.path.dirname(conf))
        with open(conf, "w") as f:
            f.write(f'# heraut\nHERAUT_URL="{self.server.url}"\nHERAUT_TOKEN = {TOKEN}\n')
        env = {"HERAUT_URL": None, "HERAUT_TOKEN": None}
        for tool in TOOLS:
            with self.subTest(tool=tool):
                self.reset()
                os.chmod(conf, 0o644)
                r = self.run_tool(tool, "hello", env=env)
                self.assertEqual(r.returncode, 2)
                self.assertIn("chmod 600", r.stderr)
                os.chmod(conf, stat.S_IRUSR | stat.S_IWUSR)
                r = self.run_tool(tool, "hello", env=env)
                self.assertEqual(r.returncode, 0, r.stderr)
                self.sent()
                self.server.requests.clear()
                r = self.run_tool(tool, "hello", env={"HERAUT_URL": None, "HERAUT_TOKEN": None, "HOME": "/nonexistent"})
                self.assertEqual(r.returncode, 2)
                self.assertIn("HERAUT_URL is not set", r.stderr)


if __name__ == "__main__":
    unittest.main()
