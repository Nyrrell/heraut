// Héraut's own pages (documentation, release notes, code), reached from
// the version in the sidebar, and which newer release was already seen
// there (per device).
export const REPO_URL = "https://github.com/Nyrrell/heraut";
const DOCS_URL = "https://nyrrell.github.io/heraut/";
const SEEN_KEY = "heraut.seenRelease";

export function docsUrl(lang: string): string {
  return lang === "fr" ? `${DOCS_URL}fr/` : DOCS_URL;
}

// The notes of a release; a build that is not one (dev, a commit): the
// list of releases.
export function notesUrl(version: string): string {
  return /^v\d+\.\d+\.\d+$/.test(version) ? `${REPO_URL}/releases/tag/${version}` : `${REPO_URL}/releases`;
}

export function seenRelease(): string {
  try {
    return localStorage.getItem(SEEN_KEY) ?? "";
  } catch {
    return "";
  }
}

export function markReleaseSeen(version: string): void {
  try {
    localStorage.setItem(SEEN_KEY, version);
  } catch {
    // private mode: the dot comes back next time
  }
}

// openExternal opens url in a new tab (the Android app: the browser), as
// a link would.
export function openExternal(url: string): void {
  const a = document.createElement("a");
  a.href = url;
  a.target = "_blank";
  a.rel = "noopener noreferrer";
  a.click();
}
