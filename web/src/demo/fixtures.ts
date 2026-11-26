// Reference messages for the /demo page: every Markdown construct, the
// Discord embed layouts, edge cases and XSS attempts (shown as text).

import type { Message } from "../lib/types";

export interface Sample {
  label: string;
  message: Message;
}

let nextId = 1;
function msg(m: Partial<Message>): Message {
  const id = nextId++;
  return { id, channel_id: 0, priority: "normal", content_format: "markdown", embeds: null, created_at: Date.now() - id * 60_000, ...m };
}

// Images point at the server itself: the CSP only allows heraut's own
// images (step 8).
export function samples(origin: string): Sample[] {
  const icon = origin + "/favicon.svg";
  const now = Math.floor(Date.now() / 1000);
  return [
    {
      label: "Teintes (tone) : success, info, warning, error",
      message: msg({ tone: "success", title: "Sauvegarde NAS", content: "Terminée en **3 min**, 12 Go." }),
    },
    { label: "", message: msg({ tone: "info", title: "Mise à jour disponible", content: "Jellyfin 10.11.4" }) },
    { label: "", message: msg({ tone: "warning", title: "Disque à 85 %", content: "`/srv` sur nrl-srv" }) },
    { label: "", message: msg({ tone: "error", title: "Sauvegarde échouée", content: "restic : dépôt verrouillé" }) },
    {
      label: "Urgent sans teinte (rouge par défaut), puis urgent teinté",
      message: msg({ priority: "urgent", title: "Onduleur sur batterie", content: "Autonomie : 12 min" }),
    },
    { label: "", message: msg({ priority: "urgent", tone: "warning", title: "Température CPU", content: "92 °C" }) },
    {
      label: "Avatars : emoji, lettres, initiale par défaut",
      message: msg({ author_name: "Sauvegarde NAS", author_emoji: "💾", tone: "success", content: "Terminée en 3 min." }),
    },
    { label: "", message: msg({ author_name: "Base Postgres", author_emoji: "DB", content: "Dump de 1,2 Go." }) },
    { label: "", message: msg({ author_name: "cron", content: "Nettoyage des journaux : 412 Mo libérés." }) },
    { label: "Silencieux", message: msg({ priority: "silent", title: "Rapport quotidien", content: "Rien à signaler." }) },
    {
      label: "Markdown Discord",
      message: msg({
        author_name: "demo",
        content: [
          "# Titre 1",
          "## Titre 2",
          "### Titre 3",
          "-# Sous-texte discret",
          "**gras**, *italique*, __souligné__, ~~barré~~, ***gras italique***, __*souligné italique*__",
          "`code en ligne`, ||spoiler cliquable||, ||spoiler avec **gras** et [lien](https://example.org)||",
          "Lien masqué : [example.org](https://example.org), lien nu : https://example.org/chemin?q=1",
          "Horodatages : <t:" + now + ":t> · <t:" + now + ":D> · <t:" + now + ":F> · <t:" + (now - 7200) + ":R>",
          "Échappé : \\*pas en italique\\*, \\_\\_pas souligné\\_\\_",
          "> Citation sur une ligne",
          "suite de la citation",
          "",
          "- liste",
          "- à puces",
          "  - imbriquée",
          "1. liste",
          "2. numérotée",
          "",
          "```sh",
          "restic snapshots --latest 1",
          "echo '<b>pas du HTML</b>'",
          "```",
          ">>> Citation multi-lignes :",
          "tout le reste du message",
          "est cité.",
        ].join("\n"),
      }),
    },
    {
      label: "Embed complet (sauvegarde réussie)",
      message: msg({
        author_name: "restic",
        embeds: [
          {
            color: 0x2ecc71,
            author: { name: "nrl-srv", url: "https://example.org/nrl-srv", icon_url: icon },
            title: "Sauvegarde **terminée**",
            url: "https://example.org/backups/42",
            description: "Instantané `a1b2c3d4` créé en **4 min 12 s**.\nAucune erreur.",
            fields: [
              { name: "Fichiers", value: "12 482", inline: true },
              { name: "Ajoutés", value: "1,2 Go", inline: true },
              { name: "Dépôt", value: "`b2:nrl-backup`", inline: true },
              { name: "Prochaine exécution", value: "<t:" + (now + 86400) + ":R>", inline: false },
            ],
            footer: { text: "backup-heraut.service", icon_url: icon },
            timestamp: new Date().toISOString(),
          },
        ],
      }),
    },
    {
      label: "Alerte urgente, champs mixtes",
      message: msg({
        priority: "urgent",
        author_name: "Uptime Kuma",
        title: "Service indisponible",
        click_url: "https://example.org/status",
        embeds: [
          {
            color: 0xe74c3c,
            title: "🔴 jellyfin est DOWN",
            description: "```\nconnect ECONNREFUSED 10.0.0.12:8096\n```",
            fields: [
              { name: "Hôte", value: "media.lan", inline: true },
              { name: "Depuis", value: "3 min", inline: true },
              { name: "Détails", value: "Le conteneur a redémarré **5 fois** en 10 minutes.\n> dernier code de sortie : 137" },
              { name: "Région", value: "maison", inline: true },
              { name: "Tentatives", value: "3", inline: true },
            ],
            timestamp: new Date(Date.now() - 180_000).toISOString(),
          },
        ],
      }),
    },
    {
      label: "Vignette (2 champs inline par ligne) et grande image",
      message: msg({
        embeds: [
          {
            color: 0x5865f2,
            title: "Mise à jour disponible",
            url: "https://example.org/releases/v2.4.0",
            description: "La version **2.4.0** de *Immich* est sortie.",
            thumbnail: { url: icon },
            fields: [
              { name: "Actuelle", value: "2.3.1", inline: true },
              { name: "Nouvelle", value: "2.4.0", inline: true },
              { name: "Taille", value: "312 Mo", inline: true },
              { name: "Type", value: "mineure", inline: true },
            ],
            image: { url: icon },
            footer: { text: "Diun" },
          },
        ],
      }),
    },
    {
      label: "Plusieurs embeds, sans couleur, image cassée",
      message: msg({
        content: "Rapport **hebdomadaire** :",
        embeds: [
          { title: "Disques", description: "`/dev/sda` : 61 %\n`/dev/sdb` : 88 % ⚠️" },
          { color: 0xf1c40f, description: "Embed sans titre, avec seulement une description.", footer: { text: "Pied de page seul" } },
          { color: 0x95a5a6, title: "Image introuvable", image: { url: origin + "/introuvable.png" } },
          { color: 0xe67e22, title: "Image non téléchargée par Héraut", image: { url: "", unavailable: true } },
          { color: 0x34495e, title: "Image distante (ancien message)", image: { url: "https://example.org/x.png" } },
        ],
      }),
    },
    {
      label: "Message en texte brut (importé de Gotify, pas de Markdown)",
      message: msg({
        title: "Script cron",
        content_format: "text",
        content: "Les caractères **ne sont pas** interprétés : <b>, _x_, ||y||\n    indentation conservée",
        priority: "silent",
      }),
    },
    {
      label: "Débordements",
      message: msg({
        content:
          "Mot très long : " +
          "a".repeat(180) +
          "\nURL longue : https://example.org/" +
          "segment/".repeat(25) +
          "\n```\n" +
          "ligne de code très longue ".repeat(12) +
          "\n```",
        embeds: [{ title: "T".repeat(120), description: "b".repeat(300) }],
      }),
    },
    {
      label: "Tentatives XSS (doivent rester du texte inerte)",
      message: msg({
        content: [
          "<script>alert(1)</script>",
          "<img src=x onerror=alert(1)>",
          "[clic](javascript:alert(1)) · [data](data:text/html,<script>alert(1)</script>)",
          "<javascript:alert(1)> · ![image](https://example.org/x.png)",
          "||<svg onload=alert(1)>||",
          '<t:1"onmouseover="alert(1):R>',
        ].join("\n"),
        embeds: [
          {
            title: "<img src=x onerror=alert(1)>",
            url: "javascript:alert(1)",
            description: "[x](javascript:alert(1))",
            author: { name: "<b>auteur</b>", url: "javascript:alert(1)" },
            fields: [{ name: "<i>champ</i>", value: "<script>alert(1)</script>" }],
            footer: { text: "<u>pied</u>" },
          },
        ],
      }),
    },
  ];
}
