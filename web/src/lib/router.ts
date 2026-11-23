// Client routes: "/" (no channel selected), "/c/<slug>" and the settings,
// "/settings" and "/settings/<tab>".

export const SETTINGS_TABS = ["channels", "tokens", "devices", "notifications"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export type Route = { channel: string | null; settings: SettingsTab | null };

export function parseRoute(path: string): Route {
  const m = /^\/c\/([a-z0-9][a-z0-9-]{0,63})\/?$/.exec(path);
  if (m) return { channel: m[1], settings: null };
  const s = /^\/settings(?:\/([a-z]+))?\/?$/.exec(path);
  if (s && (s[1] === undefined || (SETTINGS_TABS as readonly string[]).includes(s[1]))) {
    return { channel: null, settings: (s[1] as SettingsTab | undefined) ?? "channels" };
  }
  return { channel: null, settings: null };
}

export function channelPath(slug: string | null): string {
  return slug ? "/c/" + slug : "/";
}

export function settingsPath(tab: SettingsTab): string {
  return tab === "channels" ? "/settings" : "/settings/" + tab;
}
