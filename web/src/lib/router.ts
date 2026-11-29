// Client routes: "/" (no channel selected: the home page on a computer,
// the channel list on a phone), "/accueil" (the home page, also on a
// phone), "/c/<slug>", a message
// "/c/<slug>/m/<id>" (stable deep link, used by notifications), a thread
// "/c/<slug>/t/<id>" (the thread of that message, beside the channel) and
// the settings, "/settings" and "/settings/<tab>".

export const SETTINGS_TABS = ["channels", "tokens", "preview", "devices", "notifications", "appearance", "app"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export type Route = {
  channel: string | null;
  message: number | null;
  thread: number | null;
  settings: SettingsTab | null;
  home: boolean;
};

export const HOME_PATH = "/accueil";

export function parseRoute(path: string): Route {
  const none: Route = { channel: null, message: null, thread: null, settings: null, home: false };
  if (/^\/accueil\/?$/.test(path)) return { ...none, home: true };
  const m = /^\/c\/([a-z0-9][a-z0-9-]{0,63})(?:\/([mt])\/([1-9][0-9]{0,15}))?\/?$/.exec(path);
  if (m) {
    const id = m[3] ? Number(m[3]) : null;
    return { ...none, channel: m[1], message: m[2] === "m" ? id : null, thread: m[2] === "t" ? id : null };
  }
  const s = /^\/settings(?:\/([a-z]+))?\/?$/.exec(path);
  if (s && (s[1] === undefined || (SETTINGS_TABS as readonly string[]).includes(s[1]))) {
    return { ...none, settings: (s[1] as SettingsTab | undefined) ?? "channels" };
  }
  return none;
}

export function threadPath(slug: string, id: number): string {
  return `/c/${slug}/t/${id}`;
}

export function channelPath(slug: string | null): string {
  return slug ? "/c/" + slug : "/";
}

export function settingsPath(tab: SettingsTab): string {
  return tab === "channels" ? "/settings" : "/settings/" + tab;
}
