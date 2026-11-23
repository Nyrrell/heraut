// Pure helpers of the settings pages (tested without a browser).

import type { Channel, ChannelFields, Mode, TokenKind } from "./types";

export const MODE_LABELS: Record<Mode, string> = {
  normal: "Normal",
  silent: "Silencieux",
  mute: "Muet",
};

export const MODE_HINTS: Record<Mode, string> = {
  normal: "notifie selon la priorité du message",
  silent: "notification discrète, sauf les messages urgents",
  mute: "aucune notification (le badge de non-lus est masqué)",
};

export const KIND_LABELS: Record<TokenKind, string> = {
  native: "Héraut",
  gotify: "Gotify",
  discord: "Webhook Discord",
};

export function deviceKindLabel(kind: string): string {
  return { web: "Navigateur", android: "App Android", gotify_client: "App Gotify" }[kind] ?? kind;
}

export function channelFields(ch: Channel): ChannelFields {
  return {
    slug: ch.slug,
    name: ch.name,
    category_id: ch.category_id,
    icon: ch.icon ?? "",
    color: ch.color,
    position: ch.position,
    default_mode: ch.default_mode,
    retention_days: ch.retention_days,
    retention_count: ch.retention_count,
  };
}

export function emptyChannel(position: number): ChannelFields {
  return {
    slug: "",
    name: "",
    category_id: null,
    icon: "",
    color: null,
    position,
    default_mode: "normal",
    retention_days: null,
    retention_count: null,
  };
}

// slugify proposes a slug from a name: "Sauvegardes NAS" → "sauvegardes-nas".
export function slugify(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 64)
    .replace(/-+$/, "");
}

export const SLUG_PATTERN = /^[a-z0-9][a-z0-9-]{0,63}$/;

// hexColor and parseHex convert between 0xRRGGBB and "#rrggbb".
export function hexColor(c: number | null): string {
  return "#" + (c ?? 0x5865f2).toString(16).padStart(6, "0");
}

export function parseHex(s: string): number | null {
  const m = /^#?([0-9a-f]{6})$/i.exec(s.trim());
  return m ? parseInt(m[1], 16) : null;
}

// optionalInt reads a retention field: empty is "unlimited" (null), a
// positive integer is kept, anything else is invalid (undefined).
export function optionalInt(s: string | number | null | undefined): number | null | undefined {
  if (s === null || s === undefined || String(s).trim() === "") return null;
  const n = Number(s);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

export function retentionLabel(days: number | null, count: number | null): string {
  const parts: string[] = [];
  if (days) parts.push(days === 1 ? "1 jour" : `${days} jours`);
  if (count) parts.push(`${count} messages`);
  return parts.length ? parts.join(" ou ") : "illimitée";
}

export interface Usage {
  label: string;
  text: string;
}

// tokenUsage gives ready-to-paste examples for a new token. origin is
// the public address of heraut (the page's own origin).
export function tokenUsage(kind: TokenKind, origin: string, secret: string, webhookId?: string): Usage[] {
  switch (kind) {
    case "native":
      return [
        { label: "Token", text: secret },
        {
          label: "Exemple",
          text:
            `curl -H "Authorization: Bearer ${secret}" -H 'Content-Type: application/json' ` +
            `-d '{"content":"Hello **Héraut**"}' ${origin}/api/v1/messages`,
        },
      ];
    case "gotify":
      return [
        { label: "Token (application Gotify)", text: secret },
        { label: "Exemple", text: `curl "${origin}/message?token=${secret}" -F title=Test -F message=Hello` },
      ];
    case "discord":
      return [{ label: "URL du webhook", text: `${origin}/api/webhooks/${webhookId ?? ""}/${secret}` }];
  }
}

// sortByPosition orders categories and channels as the sidebar does.
export function sortByPosition<T extends { position: number; id: number }>(list: T[]): T[] {
  return [...list].sort((a, b) => a.position - b.position || a.id - b.id);
}
