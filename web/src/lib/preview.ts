// The message preview (Settings → Aperçu): examples, the draft kept in
// this browser, and what the preview cannot show.

import { localImage } from "./embed";
import type { Message } from "./types";

export type PreviewFormat = "native" | "discord";

export const FORMAT_LABELS: Record<PreviewFormat, string> = {
  native: "Héraut",
  discord: "Webhook Discord",
};

export const EXAMPLES: Record<PreviewFormat, string> = {
  native: JSON.stringify(
    {
      title: "Sauvegarde du NAS",
      content: "La sauvegarde de **cette nuit** a échoué.\nEspace libre : `8 %`",
      tone: "error",
      priority: "urgent",
      thread_key: "nas-backup",
      embeds: [
        {
          fields: [
            { name: "Dépôt", value: "restic-nas", inline: true },
            { name: "Durée", value: "12 min", inline: true },
          ],
          footer: { text: "restic" },
        },
      ],
    },
    null,
    2,
  ),
  discord: JSON.stringify(
    {
      username: "Gatus",
      content: "",
      embeds: [
        {
          title: "Site web : hors ligne",
          description: "3 échecs de suite sur https://exemple.org",
          color: 15158332,
        },
      ],
    },
    null,
    2,
  ),
};

// One text for both formats: switching the format checks the same JSON
// the other way.
export interface Draft {
  format: PreviewFormat;
  token: number | null;
  text: string;
}

const KEY = "heraut.preview";

export function emptyDraft(): Draft {
  return { format: "native", token: null, text: "" };
}

// loadDraft reads the draft of this browser; a broken one is dropped.
export function loadDraft(): Draft {
  try {
    const d = JSON.parse(localStorage.getItem(KEY) ?? "null") as Partial<Draft> | null;
    if (!d || typeof d !== "object") return emptyDraft();
    const format: PreviewFormat = d.format === "discord" ? "discord" : "native";
    return {
      format,
      token: typeof d.token === "number" ? d.token : null,
      text: typeof d.text === "string" ? d.text : "",
    };
  } catch {
    return emptyDraft();
  }
}

export function saveDraft(d: Draft): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(d));
  } catch {
    // private mode or storage full: the draft is just not kept
  }
}

// reformat indents a JSON text; null if it is not valid JSON.
export function reformat(text: string): string | null {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return null;
  }
}

// remoteImages counts the images of a message the preview does not show:
// heraut only displays its own copies, made when a message is stored.
export function remoteImages(m: Message, origin: string = location.origin): number {
  const urls = [m.author_icon];
  for (const e of m.embeds ?? []) {
    urls.push(e.author?.icon_url, e.footer?.icon_url, e.thumbnail?.url, e.image?.url);
  }
  return urls.filter((u) => u && !localImage(u, origin)).length;
}
