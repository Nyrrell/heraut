// The documentation's screenshots (docs/<lang>/screenshots), taken from
// the online demo's build (web/dist-demo) without its band, in both
// languages and both themes: the home page and a channel on a computer,
// a channel on a phone. Run by `make screenshots`, in the Playwright
// image; the demo is served here, at heraut.example.org.
//
//   node scripts/screenshots.mjs <dist-demo> <docs>

import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { extname, join, normalize } from "node:path";
import { chromium } from "playwright";

const [dist, docs] = process.argv.slice(2);
const PORT = 4174;
const HOST = "heraut.example.org";
// A Saturday afternoon: the demo's data is placed relative to it.
const NOW = new Date("2026-12-05T15:20:00+01:00");

const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2", ".webmanifest": "application/manifest+json" };

// The demo's files, and its index for any other path (as Cloudflare Pages).
const server = createServer(async (req, res) => {
  const path = normalize(decodeURIComponent(new URL(req.url, "http://x").pathname)).replace(/^(\.\.[/\\])+/, "");
  for (const file of [join(dist, path), join(dist, "index.html")]) {
    try {
      const body = await readFile(file);
      res.writeHead(200, { "Content-Type": TYPES[extname(file)] ?? "application/octet-stream" });
      return res.end(body);
    } catch {
      // next
    }
  }
  res.writeHead(404).end();
});
await new Promise((r) => server.listen(PORT, "127.0.0.1", r));

const browser = await chromium.launch({ args: [`--host-resolver-rules=MAP ${HOST} 127.0.0.1:${PORT}`] });

const shots = [
  { name: "home", path: "/", viewport: { width: 1280, height: 800 }, ready: ".home .card" },
  { name: "channel", path: "/c/alerts", viewport: { width: 1280, height: 800 }, ready: ".message" },
  { name: "mobile", path: "/c/home", viewport: { width: 390, height: 844 }, ready: ".message" },
];

for (const lang of ["en", "fr"]) {
  for (const theme of ["dark", "light"]) {
    for (const s of shots) {
      const context = await browser.newContext({
        viewport: s.viewport,
        deviceScaleFactor: 2,
        locale: lang === "fr" ? "fr-FR" : "en-US",
        timezoneId: "Europe/Paris",
        colorScheme: theme,
        hasTouch: s.name === "mobile",
        isMobile: s.name === "mobile",
      });
      await context.addInitScript(
        ([lang, theme]) => {
          localStorage.setItem("heraut.language", lang);
          localStorage.setItem("heraut.appearance", JSON.stringify({ theme }));
          sessionStorage.setItem("heraut.demo.started", "1");
          // The real app: no demo band.
          document.addEventListener("DOMContentLoaded", () => {
            const style = document.createElement("style");
            style.textContent = ".demo-bar { display: none !important } :root { --demo-bar: 0px !important }";
            document.head.append(style);
          });
        },
        [lang, theme],
      );
      const page = await context.newPage();
      await page.clock.setFixedTime(NOW);
      await page.goto(`http://${HOST}${s.path}`);
      await page.waitForSelector(s.ready);
      // Icons and fonts, and the channel scrolled to its end.
      await page.waitForLoadState("networkidle");
      await page.waitForTimeout(800);
      const file = join(docs, lang, "screenshots", `${s.name}-${theme}.png`);
      await page.screenshot({ path: file });
      console.log(file);
      await context.close();
    }
  }
}

await browser.close();
server.close();
