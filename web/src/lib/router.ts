// Client routes: "/" (no channel selected), "/c/<slug>", a message
// "/c/<slug>/m/<id>" (stable deep link, used by notifications) and the
// settings, "/settings" and "/settings/<tab>".

export const SETTINGS_TABS = ["channels", "tokens", "devices", "notifications"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export type Route = { channel: string | null; message: number | null; settings: SettingsTab | null };

export function parseRoute(path: string): Route {
  const m = /^\/c\/([a-z0-9][a-z0-9-]{0,63})(?:\/m\/([1-9][0-9]{0,15}))?\/?$/.exec(path);
  if (m) return { channel: m[1], message: m[2] ? Number(m[2]) : null, settings: null };
  const s = /^\/settings(?:\/([a-z]+))?\/?$/.exec(path);
  if (s && (s[1] === undefined || (SETTINGS_TABS as readonly string[]).includes(s[1]))) {
    return { channel: null, message: null, settings: (s[1] as SettingsTab | undefined) ?? "channels" };
  }
  return { channel: null, message: null, settings: null };
}

export function channelPath(slug: string | null): string {
  return slug ? "/c/" + slug : "/";
}

export function settingsPath(tab: SettingsTab): string {
  return tab === "channels" ? "/settings" : "/settings/" + tab;
}
