// Fails the build if dist/sw.js imports a module: browsers load the
// service worker as a classic script and would reject it (vite.sw.config.ts).
import { readFileSync } from "node:fs";

const sw = readFileSync("dist/sw.js", "utf8");
if (/(^|[;}\s])(import\s*[\w{*"'`]|export\s)/m.test(sw) || /\bimport\s*\(/.test(sw)) {
  console.error("dist/sw.js is not a classic script (import or export found): see vite.sw.config.ts");
  process.exit(1);
}
