// Client routes: "/" (no channel selected: the home page on a computer,
// the channel list on a phone), "/accueil" (the home page, also on a
// phone), "/c/<slug>", a message
// "/c/<slug>/m/<id>" (stable deep link, used by notifications), a thread
// "/c/<slug>/t/<id>" (the thread of that message, beside the channel) and
// the settings, "/settings" (their menu on a phone, the channels on a
// computer), "/settings/<tab>" and the form of a channel or a token,
// "/settings/channels/<slug>", "/settings/tokens/<id>" or
// "/settings/<tab>/_new" (no slug has an underscore).

export const SETTINGS_TABS = ["channels", "tokens", "preview", "devices", "notifications", "appearance", "app"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export type Route = {
  channel: string | null;
  message: number | null;
  thread: number | null;
  settings: SettingsTab | null;
  // "/settings" itself: the list of sections on a phone.
  settingsRoot: boolean;
  // A form: the channel's slug, the token's id, or NEW_ITEM.
  settingsItem: string | null;
  home: boolean;
};

export const HOME_PATH = "/accueil";

export function parseRoute(path: string): Route {
  const none: Route = { channel: null, message: null, thread: null, settings: null, settingsRoot: false, settingsItem: null, home: false };
  if (/^\/accueil\/?$/.test(path)) return { ...none, home: true };
  const m = /^\/c\/([a-z0-9][a-z0-9-]{0,63})(?:\/([mt])\/([1-9][0-9]{0,15}))?\/?$/.exec(path);
  if (m) {
    const id = m[3] ? Number(m[3]) : null;
    return { ...none, channel: m[1], message: m[2] === "m" ? id : null, thread: m[2] === "t" ? id : null };
  }
  const item = /^\/settings\/(channels|tokens)\/(_new|[a-z0-9][a-z0-9-]{0,63})\/?$/.exec(path);
  if (item) return { ...none, settings: item[1] as SettingsTab, settingsItem: item[2] };
  const s = /^\/settings(?:\/([a-z]+))?\/?$/.exec(path);
  if (s && (s[1] === undefined || (SETTINGS_TABS as readonly string[]).includes(s[1]))) {
    return { ...none, settings: (s[1] as SettingsTab | undefined) ?? "channels", settingsRoot: s[1] === undefined };
  }
  return none;
}

export function threadPath(slug: string, id: number): string {
  return `/c/${slug}/t/${id}`;
}

export function channelPath(slug: string | null): string {
  return slug ? "/c/" + slug : "/";
}

export const SETTINGS_PATH = "/settings";

export function settingsPath(tab: SettingsTab): string {
  return "/settings/" + tab;
}

export const NEW_ITEM = "_new";

// The form of a channel (by slug) or a token (by id); NEW_ITEM: a new one.
export function itemPath(tab: "channels" | "tokens", key: string | number): string {
  return `/settings/${tab}/${key}`;
}
