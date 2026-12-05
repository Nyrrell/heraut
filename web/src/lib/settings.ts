// Pure helpers of the settings pages (tested without a browser).

import type { Channel, ChannelFields, Mode, TokenKind } from "./types";
import { t } from "./i18n.svelte";

export const MODES: Mode[] = ["normal", "silent", "mute"];

export function modeLabel(m: Mode): string {
  return t(`mode.${m}`);
}

export function modeHint(m: Mode): string {
  return t(`mode.${m}.hint`);
}

export function kindLabel(k: TokenKind): string {
  return k === "native" ? "Héraut" : t(`kind.${k}`);
}

export function deviceKindLabel(kind: string): string {
  if (kind === "web") return t("device.kind.web");
  if (kind === "android") return t("device.kind.android");
  return kind;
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

// The category of the next new channel's form, when it is opened from a
// category (its menu, its "+"): taken once by the form.
let nextCategory: number | null = null;
export function newChannelIn(category: number | null): void {
  nextCategory = category;
}
export function takeNewChannelCategory(): number | null {
  const c = nextCategory;
  nextCategory = null;
  return c;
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
  if (days) parts.push(t("retention.days", { count: days }));
  if (count) parts.push(t("home.unread.messages", { count }));
  return parts.length ? parts.join(t("retention.or")) : t("retention.unlimited");
}

export interface Usage {
  label: string;
  text: string;
}

// The kinds a new token can have: old gotify tokens are only listed, to be
// regenerated as heraut ones.
export const CREATABLE_KINDS = ["native", "discord"] as const;

// tokenUsage gives ready-to-paste examples for a new token. origin is
// the public address of heraut (the page's own origin).
export function tokenUsage(kind: TokenKind, origin: string, secret: string, webhookId?: string): Usage[] {
  switch (kind) {
    case "native":
      return [
        { label: "Token", text: secret },
        {
          label: t("token.usage.example"),
          text:
            `curl -H "Authorization: Bearer ${secret}" -H 'Content-Type: application/json' ` +
            `-d '{"content":"Hello **Héraut**"}' ${origin}/api/v1/messages`,
        },
      ];
    case "discord":
      return [{ label: t("token.usage.webhook"), text: `${origin}/api/webhooks/${webhookId ?? ""}/${secret}` }];
    default:
      return [{ label: "Token", text: secret }];
  }
}

// sortByPosition orders categories and channels as the sidebar does.
export function sortByPosition<T extends { position: number; id: number }>(list: T[]): T[] {
  return [...list].sort((a, b) => a.position - b.position || a.id - b.id);
}
