// New notifications while the demo is open: every 30 to 60 seconds,
// something happens in the homelab, now and then an outage and, a minute
// later, its recovery.

import type { Lang } from "../lib/i18n.svelte";
import type { DemoServer, Draft } from "./server";

type Scene = (post: (slug: string, d: Draft) => void, later: (ms: number, f: () => void) => void) => void;

export function startLive(s: DemoServer, ids: Record<string, number>, lang: Lang): void {
  const L = (en: string, fr: string) => (lang === "fr" ? fr : en);
  const pick = <T>(list: T[]) => list[Math.floor(Math.random() * list.length)];
  const n = (min: number, max: number) => min + Math.floor(Math.random() * (max - min + 1));
  let outage = 0;

  const scenes: Scene[] = [
    (post) =>
      post("downloads", {
        priority: "silent",
        title: L("Download finished", "Téléchargement terminé"),
        content: pick(["debian-13.2.0-amd64-netinst.iso", "ubuntu-24.04.3-live-server-amd64.iso", "archlinux-2026.12.01-x86_64.iso"]),
        author_name: "qBittorrent",
      }),
    (post) =>
      post("home", {
        priority: "normal",
        tone: "success",
        title: L("Dishwasher finished", "Lave-vaisselle terminé"),
        content: L(`Cycle of ${n(80, 140)} min.`, `Cycle de ${n(80, 140)} min.`),
        author_name: "Home Assistant",
      }),
    (post) =>
      post("home", {
        priority: "normal",
        tone: "info",
        title: L("Parcel delivered", "Colis livré"),
        content: L("Motion at the front door, then the letterbox opened.", "Mouvement devant la porte, puis la boîte aux lettres s'est ouverte."),
        author_name: "Home Assistant",
      }),
    (post) =>
      post("alerts", {
        priority: "normal",
        tone: "warning",
        title: L(`Memory at ${n(86, 94)}% on docker-1`, `Mémoire à ${n(86, 94)} % sur docker-1`),
        content: L("`immich-machine-learning` uses 5.8 GB.", "`immich-machine-learning` occupe 5,8 Go."),
        author_name: "Netdata",
      }),
    (post) =>
      post("updates", {
        priority: "normal",
        tone: "info",
        title: L("New version of Uptime Kuma", "Nouvelle version d'Uptime Kuma"),
        author_name: "Diun",
        embeds: [{ color: 0x4c8bf5, fields: [{ name: L("Running", "En service"), value: "2.0.1", inline: true }, { name: L("Available", "Disponible"), value: "2.0.2", inline: true }] }],
      }),
    (post) =>
      post("backups", {
        priority: "silent",
        tone: "success",
        title: L("Backup completed: laptop", "Sauvegarde terminée : laptop"),
        content: L(`${n(40, 300)} MB added in ${n(1, 4)} min.`, `${n(40, 300)} Mo ajoutés en ${n(1, 4)} min.`),
        author_name: "restic",
        thread_key: "restic-laptop",
      }),
    // An outage: the alert now, its recovery a minute or so later.
    (post, later) => {
      const key = "live-" + ++outage;
      const host = pick(["wiki.example.org", "rss.example.org", "books.example.org"]);
      post("uptime", {
        priority: "normal",
        tone: "error",
        title: L(`${host} is down`, `${host} ne répond plus`),
        content: L("HTTP 502 Bad Gateway", "HTTP 502 Bad Gateway"),
        author_name: "Uptime Kuma",
        thread_key: key,
      });
      later(n(50, 90) * 1000, () =>
        post("uptime", {
          priority: "normal",
          tone: "success",
          title: L(`${host} is up`, `${host} répond de nouveau`),
          content: L(`Response in ${n(80, 300)} ms.`, `Réponse en ${n(80, 300)} ms.`),
          author_name: "Uptime Kuma",
          thread_key: key,
        }),
      );
    },
  ];

  const post = (slug: string, d: Draft) => {
    // A channel deleted in the demo: nothing to post to.
    const id = ids[slug];
    if (s.channels.some((c) => c.id === id)) s.post(id, d, Date.now());
  };
  const later = (ms: number, f: () => void) => setTimeout(f, ms);
  const next = () =>
    setTimeout(() => {
      pick(scenes)(post, later);
      next();
    }, n(30, 60) * 1000);
  next();
}
