// The online demo's data: a homelab's channels and two weeks of
// notifications, in the interface's language. Times are relative to the
// visit, so the demo always looks current.

import type { Lang } from "../lib/i18n.svelte";
import type { DeviceInfo, Embed, Token } from "../lib/types";
import { DemoServer, type Draft } from "./server";

const HOUR = 3600_000;
const DAY = 24 * HOUR;

export interface Seeded {
  server: DemoServer;
  // Channel ids by slug, for the live messages (live.ts).
  ids: Record<string, number>;
}

// A fixed sequence of pseudo-random numbers: the same demo at each visit.
function random(seed: number): () => number {
  let x = seed;
  return () => {
    x = (x * 1103515245 + 12345) % 2147483648;
    return x / 2147483648;
  };
}

export function seed(lang: Lang, version: string): Seeded {
  const L = (en: string, fr: string) => (lang === "fr" ? fr : en);
  const s = new DemoServer(version);
  const now = Date.now();
  const rnd = random(42);

  // at: a time of day, daysAgo days before today (local time).
  const at = (daysAgo: number, h: number, m = 0) => {
    const d = new Date(now - daysAgo * DAY);
    d.setHours(h, m, 0, 0);
    return d.getTime();
  };

  // --- sidebar ---
  const infra = s.addCategory({ name: L("Infrastructure", "Infrastructure"), icon: "", position: 1 });
  const media = s.addCategory({ name: L("Media", "Médias"), icon: "", position: 2 });
  const house = s.addCategory({ name: L("Home", "Maison"), icon: "", position: 3 });
  const base = { default_mode: "normal" as const, retention_days: null, retention_count: null, color: null };
  const ch = {
    alerts: s.addChannel({ ...base, slug: "alerts", name: L("Alerts", "Alertes"), category_id: null, icon: "mdi-bell-alert", color: 0xe5484d, position: 0 }),
    uptime: s.addChannel({ ...base, slug: "uptime", name: "Uptime", category_id: infra.id, icon: "sh-uptime-kuma", position: 0 }),
    backups: s.addChannel({ ...base, slug: "backups", name: L("Backups", "Sauvegardes"), category_id: infra.id, icon: "mdi-backup-restore", color: 0x3e9b6a, position: 1 }),
    proxmox: s.addChannel({ ...base, slug: "proxmox", name: "Proxmox", category_id: infra.id, icon: "si-proxmox", color: 0xe57000, position: 2 }),
    updates: s.addChannel({ ...base, slug: "updates", name: L("Updates", "Mises à jour"), category_id: infra.id, icon: "mdi-update", color: 0x4c8bf5, position: 3 }),
    movies: s.addChannel({ ...base, slug: "movies", name: L("Movies", "Films"), category_id: media.id, icon: "sh-radarr", position: 0 }),
    shows: s.addChannel({ ...base, slug: "tv-shows", name: L("TV shows", "Séries"), category_id: media.id, icon: "sh-sonarr", position: 1 }),
    downloads: s.addChannel({ ...base, slug: "downloads", name: L("Downloads", "Téléchargements"), category_id: media.id, icon: "sh-qbittorrent", position: 2, default_mode: "silent" }),
    home: s.addChannel({ ...base, slug: "home", name: L("Home Assistant", "Domotique"), category_id: house.id, icon: "sh-home-assistant", position: 0 }),
  };

  // --- history: drafts, posted in time order ---
  const drafts: { channel: number; at: number; d: Draft }[] = [];
  const add = (channel: number, t: number, d: Draft) => {
    if (t < now) drafts.push({ channel, at: t, d });
  };
  const field = (name: string, value: string, inline = true) => ({ name, value, inline });

  // Backups: restic every night, one locked repository four days ago.
  for (let day = 14; day >= 0; day--) {
    const t = at(day, 3, 10 + Math.floor(rnd() * 6));
    if (day === 4) {
      add(ch.backups.id, t, {
        priority: "urgent",
        tone: "error",
        title: L("Backup failed: nas", "Sauvegarde échouée : nas"),
        content: L("restic: repository is locked by another process (`prune`, started 02:58).", "restic : le dépôt est verrouillé par un autre processus (`prune`, lancé à 02:58)."),
        author_name: "restic",
        thread_key: "restic-nas",
      });
      add(ch.backups.id, at(4, 9, 41), {
        priority: "normal",
        tone: "success",
        title: L("Backup completed: nas", "Sauvegarde terminée : nas"),
        content: L("Run again by hand: snapshot `5e1c09ab`, 12.4 GB scanned, 1.1 GB added.", "Relancée à la main : snapshot `5e1c09ab`, 12,4 Go parcourus, 1,1 Go ajouté."),
        author_name: "restic",
        thread_key: "restic-nas",
      });
      continue;
    }
    const added = (80 + rnd() * 400).toFixed(0);
    add(ch.backups.id, t, {
      priority: "silent",
      tone: "success",
      title: L("Backup completed: nas", "Sauvegarde terminée : nas"),
      content: L(`Snapshot \`${hex(rnd)}\`, 12.4 GB scanned, ${added} MB added in ${2 + Math.floor(rnd() * 3)} min.`, `Snapshot \`${hex(rnd)}\`, 12,4 Go parcourus, ${added} Mo ajoutés en ${2 + Math.floor(rnd() * 3)} min.`),
      author_name: "restic",
      thread_key: "restic-nas",
    });
  }
  for (const day of [13, 6]) {
    add(ch.backups.id, at(day, 5, 0), {
      priority: "silent",
      tone: "info",
      title: L("Weekly check: no errors", "Vérification hebdomadaire : aucune erreur"),
      content: L("`restic check --read-data-subset=5%`: 218 packs read, all good.", "`restic check --read-data-subset=5%` : 218 paquets lus, tout est bon."),
      author_name: "restic",
      thread_key: "restic-check",
    });
  }

  // Proxmox: the nightly vzdump job, silent for three days (a quiet series).
  for (let day = 14; day >= 3; day--) {
    add(ch.proxmox.id, at(day, 1, 30 + Math.floor(rnd() * 4)), {
      priority: "silent",
      tone: "success",
      title: L("vzdump: backup job finished", "vzdump : sauvegarde terminée"),
      author_name: "pve",
      thread_key: "vzdump",
      embeds: [
        {
          color: 0x3e9b6a,
          fields: [
            field(L("Guests", "Invités"), "6/6"),
            field(L("Duration", "Durée"), `${11 + Math.floor(rnd() * 5)} min`),
            field(L("Size", "Taille"), L(`${(38 + rnd() * 2).toFixed(1)} GB`, `${(38 + rnd() * 2).toFixed(1).replace(".", ",")} Go`)),
          ],
        },
      ],
    });
  }
  add(ch.proxmox.id, at(9, 14, 5), {
    priority: "normal",
    tone: "info",
    title: L("Updates available on pve-1", "Mises à jour disponibles sur pve-1"),
    content: L("14 packages, including `pve-manager` 9.1.2 and a new kernel.", "14 paquets, dont `pve-manager` 9.1.2 et un nouveau noyau."),
    author_name: "pve",
  });

  // Uptime: monitors going down and up again; the VPN is down now.
  const monitor = (key: string, name: string, downAt: number, upAt: number | null, error: string) => {
    add(ch.uptime.id, downAt, {
      priority: "normal",
      tone: "error",
      title: L(`${name} is down`, `${name} ne répond plus`),
      content: error,
      author_name: "Uptime Kuma",
      thread_key: key,
      click_url: "https://status.example.org/",
    });
    if (upAt !== null)
      add(ch.uptime.id, upAt, {
        priority: "normal",
        tone: "success",
        title: L(`${name} is up`, `${name} répond de nouveau`),
        content: L(`Response in ${80 + Math.floor(rnd() * 200)} ms.`, `Réponse en ${80 + Math.floor(rnd() * 200)} ms.`),
        author_name: "Uptime Kuma",
        thread_key: key,
      });
  };
  monitor("cloud", "cloud.example.org", at(11, 22, 14), at(11, 22, 31), L("HTTP 502 Bad Gateway", "HTTP 502 Bad Gateway"));
  monitor("git", "git.example.org", at(6, 4, 2), at(6, 4, 5), L("Timeout after 10 s", "Délai dépassé après 10 s"));
  monitor("photos", "photos.example.org", at(2, 17, 40), at(2, 18, 26), L("Connection refused", "Connexion refusée"));
  monitor("cloud", "cloud.example.org", at(1, 8, 15), at(1, 8, 16), L("HTTP 503 Service Unavailable", "HTTP 503 Service Unavailable"));
  monitor("vpn", "vpn.example.org", now - 26 * 60_000, null, L("No answer to ping (3/3 lost).", "Aucune réponse au ping (3/3 perdus)."));

  // Alerts: disks, the UPS, temperatures.
  add(ch.alerts.id, at(5, 10, 12), {
    priority: "normal",
    tone: "warning",
    title: L("Disk at 85% on nas", "Disque à 85 % sur nas"),
    content: L("`/srv` has 1.2 TB left.", "Il reste 1,2 To sur `/srv`."),
    author_name: "Netdata",
    thread_key: "disk-nas",
  });
  add(ch.alerts.id, at(2, 6, 10), {
    priority: "urgent",
    tone: "error",
    title: L("UPS on battery", "Onduleur sur batterie"),
    content: L("Mains power lost. Runtime left: **38 min**.", "Coupure de courant. Autonomie restante : **38 min**."),
    author_name: "NUT",
    thread_key: "ups",
  });
  add(ch.alerts.id, at(2, 6, 22), {
    priority: "normal",
    tone: "success",
    title: L("Mains power is back", "Le courant est revenu"),
    content: L("Battery at 71%, charging.", "Batterie à 71 %, en charge."),
    author_name: "NUT",
    thread_key: "ups",
  });
  add(ch.alerts.id, at(1, 18, 3), {
    priority: "urgent",
    tone: "error",
    title: L("Disk at 92% on nas", "Disque à 92 % sur nas"),
    content: L("`/srv` has 640 GB left; at this rate, full in about 9 days.", "Il reste 640 Go sur `/srv` ; à ce rythme, plein dans 9 jours environ."),
    author_name: "Netdata",
    thread_key: "disk-nas",
    actions: [{ label: L("Open Netdata", "Ouvrir Netdata"), type: "view", url: "https://netdata.example.org/" }],
  });
  add(ch.alerts.id, now - 3 * HOUR, {
    priority: "normal",
    tone: "warning",
    title: L("CPU temperature high on pve-1", "Température CPU élevée sur pve-1"),
    content: L("84 °C for 10 minutes (fan at 100%).", "84 °C depuis 10 minutes (ventilateur à 100 %)."),
    author_name: "Netdata",
  });
  add(ch.alerts.id, now - 47 * 60_000, {
    priority: "urgent",
    tone: "error",
    title: L("SMART errors on /dev/sdb", "Erreurs SMART sur /dev/sdb"),
    content: L(
      "8 reallocated sectors since yesterday. The disk belongs to the `tank` pool (mirror): replace it soon.",
      "8 secteurs réalloués depuis hier. Le disque fait partie du pool `tank` (miroir) : à remplacer bientôt.",
    ),
    author_name: "Scrutiny",
    embeds: [
      {
        color: 0xe5484d,
        fields: [
          field(L("Model", "Modèle"), "WD Red Plus 8 TB"),
          field(L("Power-on hours", "Heures de fonctionnement"), "31 902"),
          field(L("Reallocated", "Réalloués"), "8"),
        ],
      },
    ],
    actions: [
      { label: L("Open Scrutiny", "Ouvrir Scrutiny"), type: "view", url: "https://scrutiny.example.org/" },
      { label: L("Run a long test", "Lancer un test long"), type: "http", target: "POST scrutiny.example.org", confirm: true },
    ],
  });

  // Updates: new images and releases.
  const release = (t: number, app: string, from: string, to: string, notes: string) =>
    add(ch.updates.id, t, {
      priority: "normal",
      tone: "info",
      title: L(`New version of ${app}`, `Nouvelle version de ${app}`),
      author_name: "Diun",
      embeds: [{ color: 0x4c8bf5, fields: [field(L("Running", "En service"), from), field(L("Available", "Disponible"), to)], description: notes } satisfies Embed],
      actions: [{ label: L("Release notes", "Notes de version"), type: "view", url: "https://github.com/" }],
    });
  release(at(10, 9, 0), "Jellyfin", "10.10.7", "10.11.0", L("Major release: new media library scanner.", "Version majeure : nouveau scanner de bibliothèque."));
  release(at(7, 9, 0), "Immich", "v2.2.3", "v2.3.0", L("Faster face recognition, new map view.", "Reconnaissance des visages plus rapide, nouvelle vue carte."));
  release(at(3, 9, 0), "Vaultwarden", "1.34.1", "1.34.3", L("Security fixes: **update soon**.", "Correctifs de sécurité : **à mettre à jour vite**."));
  release(now - 5 * HOUR, "Home Assistant", "2026.11.3", "2026.12.0", L("December release: new energy dashboard.", "Version de décembre : nouveau tableau de bord énergie."));
  release(now - 2 * HOUR, "Paperless-ngx", "2.17.1", "2.18.0", L("Workflow improvements and a new mail rule editor.", "Amélioration des workflows, nouvel éditeur de règles mail."));

  // Media: downloads and imports (public-domain films).
  const films = [
    ["Nosferatu (1922)", "1080p", "6.2"],
    ["Metropolis (1927)", "1080p", "9.8"],
    ["The General (1926)", "720p", "3.1"],
    ["Sherlock Jr. (1924)", "1080p", "4.4"],
    ["The Kid (1921)", "1080p", "5.0"],
  ];
  films.forEach(([title, quality, size], i) => {
    const t = i === films.length - 1 ? now - 70 * 60_000 : at(12 - i * 3, 20 + i, 15);
    add(ch.movies.id, t, {
      priority: "normal",
      tone: "success",
      title: L("Movie imported", "Film importé"),
      content: `**${title}**`,
      author_name: "Radarr",
      embeds: [{ color: 0xffc230, fields: [field(L("Quality", "Qualité"), quality), field(L("Size", "Taille"), L(`${size} GB`, `${size.replace(".", ",")} Go`))] }],
    });
    add(ch.downloads.id, t - 9 * 60_000, {
      priority: "silent",
      title: L("Download finished", "Téléchargement terminé"),
      content: title.replace(/ /g, ".") + `.${quality}.mkv`,
      author_name: "qBittorrent",
    });
  });
  for (let i = 0; i < 6; i++) {
    const ep = `S01E0${i + 1}`;
    const t = at(13 - i * 2, 21, 40);
    add(ch.shows.id, t, {
      priority: "normal",
      tone: "success",
      title: L("Episode imported", "Épisode importé"),
      content: L(`**Night Shift** ${ep}, “Episode ${i + 1}”`, `**Night Shift** ${ep}, « Épisode ${i + 1} »`),
      author_name: "Sonarr",
    });
    add(ch.downloads.id, t - 6 * 60_000, {
      priority: "silent",
      title: L("Download finished", "Téléchargement terminé"),
      content: `Night.Shift.${ep}.1080p.mkv`,
      author_name: "qBittorrent",
    });
  }

  // Home Assistant: everyday life.
  const ha = (t: number, d: Omit<Draft, "author_name">) => add(ch.home.id, t, { author_name: "Home Assistant", ...d });
  for (let day = 13; day >= 1; day -= 2) {
    ha(at(day, 11, 20 + Math.floor(rnd() * 30)), {
      priority: "normal",
      tone: "success",
      title: L("Washing machine finished", "Lave-linge terminé"),
      content: L(`Cycle of ${55 + Math.floor(rnd() * 60)} min.`, `Cycle de ${55 + Math.floor(rnd() * 60)} min.`),
    });
  }
  ha(at(8, 23, 5), {
    priority: "normal",
    tone: "info",
    title: L("Battery low: hall sensor", "Pile faible : capteur de l'entrée"),
    content: L("Battery at 9%.", "Pile à 9 %."),
  });
  ha(at(3, 19, 44), {
    priority: "normal",
    tone: "warning",
    title: L("Garage door left open", "Porte du garage restée ouverte"),
    content: L("Open for 20 minutes.", "Ouverte depuis 20 minutes."),
    thread_key: "garage",
  });
  ha(at(3, 19, 52), {
    priority: "normal",
    tone: "success",
    title: L("Garage door closed", "Porte du garage fermée"),
    thread_key: "garage",
  });
  ha(now - 35 * 60_000, {
    priority: "urgent",
    tone: "warning",
    title: L("Front door unlocked", "Porte d'entrée déverrouillée"),
    content: L("Nobody is home since 14:05.", "Personne n'est à la maison depuis 14:05."),
    thread_key: "front-door",
    actions: [
      { label: L("Lock the door", "Verrouiller la porte"), type: "http", target: "POST ha.example.org", confirm: true },
      { label: L("Camera", "Caméra"), type: "view", url: "https://ha.example.org/" },
    ],
  });

  drafts.sort((a, b) => a.at - b.at);
  for (const { channel, at: t, d } of drafts) s.post(channel, d, t, false);

  // Read up to a few hours ago, except the backups and downloads (read).
  for (const c of s.channels) {
    const mine = s.messages.filter((m) => m.channel_id === c.id);
    const read = ["backups", "downloads", "proxmox"].includes(c.slug) ? mine : mine.filter((m) => m.created_at < now - 6 * HOUR);
    s.lastRead.set(c.id, read.length ? read[read.length - 1].id : 0);
  }
  // One message put aside, one problem resolved by hand.
  const smart = s.messages.find((m) => m.author_name === "Scrutiny");
  if (smart) smart.todo_at = now - 40 * 60_000;
  const disk = s.messages.filter((m) => m.thread_key === "disk-nas").pop();
  if (disk) disk.resolved_at = disk.created_at + 20 * HOUR;

  // --- settings ---
  const tok = (t: Partial<Token> & Pick<Token, "id" | "name" | "default_channel_id">): Token => ({
    kind: "native",
    prefix: Math.floor(rnd() * 1e8).toString(36),
    allow_all: false,
    allowed_channels: [t.default_channel_id],
    rate_per_min: 60,
    default_sender: "",
    default_avatar: "",
    default_priority: "",
    default_tone: "",
    created_at: now - 40 * DAY,
    last_used_at: now - Math.floor(rnd() * DAY),
    revoked_at: null,
    ...t,
  });
  s.tokens = [
    tok({ id: 1, name: "nas", default_channel_id: ch.backups.id, allowed_channels: [ch.backups.id, ch.alerts.id], default_sender: "restic" }),
    tok({ id: 2, name: "uptime-kuma", kind: "gotify", default_channel_id: ch.uptime.id }),
    tok({ id: 3, name: "home-assistant", default_channel_id: ch.home.id, default_sender: "Home Assistant" }),
    tok({ id: 4, name: "arr", kind: "discord", webhook_id: "1312345678901234567", default_channel_id: ch.movies.id, allowed_channels: [ch.movies.id, ch.shows.id, ch.downloads.id] }),
    tok({ id: 5, name: "monitoring", default_channel_id: ch.alerts.id, allow_all: true, allowed_channels: [] }),
    tok({ id: 6, name: L("old-script", "ancien-script"), default_channel_id: ch.alerts.id, revoked_at: now - 20 * DAY, last_used_at: now - 25 * DAY }),
  ];
  const dev = (d: Partial<DeviceInfo> & Pick<DeviceInfo, "id" | "name" | "kind">): DeviceInfo => ({
    created_at: now - 60 * DAY,
    last_seen_at: now - Math.floor(rnd() * 6 * HOUR),
    revoked_at: null,
    current: false,
    transports: [],
    ...d,
  });
  s.devices = [
    dev({ id: 1, name: L("This browser", "Ce navigateur"), kind: "web", current: true, last_seen_at: now }),
    dev({
      id: 2,
      name: "Pixel 8",
      kind: "android",
      transports: [
        { id: 1, device_id: 2, kind: "native_stream", rank: 0, enabled: true, last_ok_at: now - 5 * 60_000, failures: 0, created_at: now - 50 * DAY },
      ],
    }),
    dev({
      id: 3,
      name: L("Work laptop", "Portable du travail"),
      kind: "web",
      transports: [
        { id: 2, device_id: 3, kind: "webpush", rank: 0, enabled: true, payload_mode: "content", last_ok_at: now - DAY, failures: 0, created_at: now - 30 * DAY },
      ],
    }),
    dev({ id: 4, name: L("Old phone", "Ancien téléphone"), kind: "android", revoked_at: now - 45 * DAY, last_seen_at: now - 46 * DAY }),
  ];
  s.modes = { [ch.shows.id]: "silent" };

  const ids: Record<string, number> = {};
  for (const c of s.channels) ids[c.slug] = c.id;
  return { server: s, ids };
}

function hex(rnd: () => number): string {
  return Math.floor(rnd() * 0xffffffff)
    .toString(16)
    .padStart(8, "0");
}
