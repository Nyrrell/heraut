# Venir d'un autre outil

*[English](../en/migrating.md) · Français*

Comment passer des scripts et services de ntfy, Gotify, Pushover, Apprise,
shoutrrr ou d'un webhook Discord à Héraut. Chaque section montre l'appel habituel, son
équivalent Héraut et la correspondance des champs. Les champs eux-mêmes
sont décrits dans [Envoyer des messages](sending-messages.md).

Avant de commencer :

- **Salons** : un par topic ntfy, application Gotify ou genre de message
  (Réglages → Salons).
- **Tokens** : un par script ou service est le plus simple à révoquer ;
  un token écrit dans son salon par défaut, et dans les autres qu'il a le
  droit d'utiliser (Réglages → Tokens). Ses **valeurs par défaut**
  (expéditeur, avatar, priorité, tonalité) évitent de les répéter dans
  chaque message.
- **Priorité** : Héraut en a trois, `silent`, `normal` et `urgent`. La
  **tonalité** (`success`, `info`, `warning`, `error`) teinte le message ;
  elle tient le rôle des tags de ntfy ou d'un emoji dans le titre.
- **Alerte et retour à la normale** : avec une `thread_key`, le retour à
  la normale se range dans le fil de son alerte (voir
  [Messages liés](sending-messages.md#messages-liés)).

Pour les scripts shell, [`heraut-notify`](sending-messages.md#loutil-heraut-notify)
évite d'écrire du JSON : chaque exemple donne aussi sa ligne `heraut-notify`.

## Depuis ntfy

Avant :

```sh
curl -H "Title: Sauvegarde NAS" -H "Priority: low" -H "Tags: white_check_mark" \
     -H "Click: https://nas.lan/backups" \
     -d "Terminée en 3 min" https://ntfy.example.org/backups
```

Après :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"channel": "backups", "title": "Sauvegarde NAS", "content": "Terminée en 3 min",
          "priority": "silent", "tone": "success", "click_url": "https://nas.lan/backups"}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -c backups -p silent --tone success --url https://nas.lan/backups -t "Sauvegarde NAS" "Terminée en 3 min"
```

| ntfy | Héraut |
|---|---|
| Topic (dans l'URL) | `channel`, ou le salon par défaut du token |
| Corps | `content`, toujours en [Markdown](formatting.md#markdown) (pas besoin de `Markdown: yes`) |
| `Title` | `title` |
| `Priority: 1`, `2` (`min`, `low`) | `"priority": "silent"` |
| `Priority: 3`, `4` (`default`, `high`) | `"priority": "normal"` |
| `Priority: 5` (`max`, `urgent`) | `"priority": "urgent"` |
| `Tags` | Pas de tags : `tone` pour la couleur (`warning`, `error`…), des emojis dans le titre si tu y tiens |
| `Click` | `click_url` |
| `Icon` | `avatar` (URL d'image ou nom d'icône) |
| `Attach` (une URL d'image) | `image.url` d'un [embed](formatting.md#embeds) |
| `Actions` : `view` | un [bouton](sending-messages.md#boutons) de type `view` |
| `Actions` : `http` | un bouton de type `http` (par défaut), appelé par le serveur ; son hôte doit figurer dans `HERAUT_ACTION_HOSTS` |
| `Authorization: Bearer tk_…` | `Authorization: Bearer nt_…`, le token Héraut |

`Delay`, `Email` et `Call` de ntfy n'ont pas d'équivalent.

## Depuis Gotify

Avant :

```sh
curl "https://gotify.example.org/message?token=AbCdEf" \
     -F "title=Disque plein" -F "message=/srv à 97 %" -F "priority=8"
```

Après :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"title": "Disque plein", "content": "/srv à **97 %**", "priority": "urgent", "tone": "error"}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -p urgent --tone error -t "Disque plein" "/srv à **97 %**"
```

| Gotify | Héraut |
|---|---|
| Application (son token) | Un token Héraut dont le salon par défaut est celui de l'application |
| `?token=` ou `X-Gotify-Key` | `Authorization: Bearer nt_…` uniquement |
| `title` | `title` |
| `message` | `content`, toujours en Markdown (pas besoin d'`extras`) |
| `priority` 0 à 3 | `"priority": "silent"` |
| `priority` 4 à 7 | `"priority": "normal"` |
| `priority` 8 à 10 | `"priority": "urgent"` |
| `extras` → `client::notification` → `click.url` | `click_url` |
| `extras` → `client::notification` → `bigImageUrl` | `image.url` d'un [embed](formatting.md#embeds) |

L'image de l'application devient l'**avatar** par défaut du token.

## Depuis Pushover

Avant :

```sh
curl -F "token=APP_TOKEN" -F "user=USER_KEY" \
     -F "title=Portail ouvert" -F "message=Ouvert depuis 20 min" -F "priority=1" \
     -F "url=https://ha.example.org/cameras" -F "url_title=Caméra" \
     https://api.pushover.net/1/messages.json
```

Après :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"title": "Portail ouvert", "content": "Ouvert depuis 20 min", "priority": "urgent", "tone": "warning",
          "actions": [{"label": "Caméra", "type": "view", "url": "https://ha.example.org/cameras"}]}' \
     https://heraut.example.org/api/v1/messages

heraut-notify -p urgent --tone warning --link "Caméra=https://ha.example.org/cameras" -t "Portail ouvert" "Ouvert depuis 20 min"
```

| Pushover | Héraut |
|---|---|
| `token` et `user` | Un seul token Héraut, dans `Authorization: Bearer nt_…` |
| `title` | `title` |
| `message` (`html=1` pour du HTML) | `content`, en Markdown : `**gras**`, `[texte](url)` |
| `priority` -2, -1 | `"priority": "silent"` |
| `priority` 0 | `"priority": "normal"` |
| `priority` 1, 2 | `"priority": "urgent"` |
| `url` seule | `click_url` |
| `url` et `url_title` | un [bouton](sending-messages.md#boutons) `view` : `url_title` lui donne son libellé |
| `device` | Pas d'équivalent : le mode d'un salon se règle sur chaque appareil |

Les sons de Pushover deviennent les trois catégories de notification de
l'app Android (*Urgent*, *Normal*, *Silencieux*), dont le son se règle
dans les réglages d'Android, voir [App Android](using-heraut.md#app-android).

## Depuis Apprise

Apprise (utilisé par changedetection.io, Healthchecks et bien d'autres)
envoie à Héraut avec sa notification `jsons://` : un `POST` JSON, dont le
champ `message` est renommé `content` et le token passé en en-tête.

```
jsons://heraut.example.org/api/v1/messages?+Authorization=Bearer%20nt_…&:message=content&:version&:type
```

- `+Authorization=Bearer%20nt_…` : l'en-tête avec le token (`%20` pour
  l'espace).
- `:message=content` : le texte d'Apprise va dans `content`.
- `:version&:type` : retire les deux champs dont Héraut ne se sert pas
  (il les ignorerait de toute façon).
- `:channel=backups`, `:tone=warning`, `:priority=urgent`,
  `:thread_key=nas`… : tout autre champ de l'[API](sending-messages.md#les-champs),
  avec une valeur fixe.

`json://` au lieu de `jsons://` pour un Héraut joint en HTTP, sur le
réseau local (`json://heraut.lan:8080/api/v1/messages?…`).

## Depuis shoutrrr

shoutrrr (utilisé par Beszel, Watchtower, Scrutiny et d'autres) envoie à
Héraut avec son service `generic`, en JSON :

```
generic://heraut.example.org/api/v1/messages?template=json&messagekey=content&@Authorization=Bearer%20nt_…
```

- `template=json&messagekey=content` : un corps JSON dont le texte va
  dans `content` ; le titre va déjà dans `title`.
- `@Authorization=Bearer%20nt_…` : l'en-tête avec le token.
- `$channel=backups`, `$tone=error`, `$thread_from=title`… : tout autre
  champ de l'[API](sending-messages.md#les-champs), avec une valeur fixe.

`generic+http://` pour un Héraut joint en HTTP, sur le réseau local.

Un outil qui envoie toutes ses alertes à une seule URL (Beszel : une par
métrique) lie chaque alerte à son retour à la normale avec
`$thread_from=title&$tone=auto`, voir
[Lier l'alerte et son retour à la normale](sending-messages.md#lier-lalerte-et-son-retour-à-la-normale).

## Depuis un webhook Discord

Avant :

```sh
curl -H "Content-Type: application/json" \
     -d '{"username": "Scrutiny", "content": "Le disque 3 demande attention",
          "embeds": [{"title": "Alerte SMART", "description": "**12** secteurs réalloués sur `/dev/sdc`",
                      "color": 15105570, "fields": [{"name": "Hôte", "value": "nas", "inline": true}]}]}' \
     https://discord.com/api/webhooks/1234567890/AbCdEf
```

**Garder le format Discord** : seule l'URL change. Crée un token de type
**webhook Discord** (Réglages → Tokens) et mets son URL,
`https://heraut.example.org/api/webhooks/<id>/<secret>`, à la place de
celle de Discord. C'est la voie pour un outil qui ne connaît que Discord
(Sonarr, Radarr, Diun, Gatus, Uptime Kuma…) : rien d'autre à changer, la
couleur du premier embed donne la tonalité, et des paramètres d'URL
ajoutent le reste (`?priority=urgent`, `?thread_from=…`), voir
[Outils tiers](sending-messages.md#outils-tiers--le-webhook-discord).

**Quitter le format Discord**, pour un script à toi : l'API native prend
les mêmes embeds, et donne ce que le webhook n'a pas (titre, priorité,
tonalité, boutons, fil…).

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" -H "Content-Type: application/json" \
     -d '{"sender": "Scrutiny", "content": "Le disque 3 demande attention", "tone": "warning",
          "embeds": [{"title": "Alerte SMART", "description": "**12** secteurs réalloués sur `/dev/sdc`",
                      "color": 15105570, "fields": [{"name": "Hôte", "value": "nas", "inline": true}]}]}' \
     https://heraut.example.org/api/v1/messages

heraut-notify --sender Scrutiny --tone warning -t "Alerte SMART" --color orange \
       -d "**12** secteurs réalloués sur \`/dev/sdc\`" --field "Hôte=nas:inline" "Le disque 3 demande attention"
```

| Webhook Discord | API native |
|---|---|
| L'URL du webhook (son token dans le chemin) | `POST /api/v1/messages` avec `Authorization: Bearer nt_…` |
| `content` | `content` ; ou `title` pour une ligne courte, qui titre aussi la notification |
| `username` | `sender` |
| `avatar_url` | `avatar` (aussi un emoji ou un nom d'icône) |
| `embeds` | `embeds`, les mêmes (voir [Embeds](formatting.md#embeds)) ; `color` accepte aussi `#RRGGBB` |
| Couleur du premier embed, lue comme tonalité | `tone`, donnée explicitement : l'API native ne la lit pas dans la couleur |
| `?priority=`, `?thread=`, `?thread_from=`, `?channel=` dans l'URL | les champs `priority`, `thread_key`, `thread_from`, `channel` |
| `tts`, `components`, `allowed_mentions`, `flags`… | Pas d'équivalent : le webhook les ignore aussi |

Un token de type Discord peut devenir un token Héraut en le régénérant
(case **En faire un token Héraut**) : son secret marche alors avec l'API
native, mais l'URL du webhook ne marche plus.
