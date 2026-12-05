# Envoyer des messages

*[English](sending-messages.md) · Français*

Un message part d'un script ou d'un service, avec un **token d'envoi**, et
arrive dans un **salon**. Pour voir son rendu sans l'envoyer, colle son
JSON dans **Réglages → Aperçu** (voir
[Aperçu d'un message](using-heraut.fr.md#aperçu-dun-message)).

## Le token d'envoi

Un token appartient à un salon par défaut : c'est là que vont ses messages.
Il se crée dans **Réglages → Tokens**, ou en ligne de commande :

```sh
heraut admin token create backup-nas --channel backups
```

Le secret (`nt_…`) n'est affiché qu'une fois, à la création. Garde-le
dans un fichier de configuration, jamais sur une ligne de commande visible
(`ps`, historique du shell).

Réglages d'un token :

- **Salon par défaut** : où vont les messages qui ne précisent pas de
  salon.
- **Autres salons autorisés** : les salons que le token peut viser avec le
  champ `channel` (ou tous). Par défaut, aucun : le token n'écrit que dans
  son salon.
- **Débit maximal** : messages par minute, 60 par défaut. Au-delà, Héraut
  répond `429`.
- **Valeurs par défaut des messages** : expéditeur, avatar, priorité et
  tonalité, appliqués quand le message n'en donne pas. Un outil tiers a
  ainsi son nom et son icône sans rien ajouter à l'URL.

Un token se **régénère** (nouveau secret, l'ancien est refusé aussitôt) ou
se **révoque** à tout moment, depuis Réglages → Tokens. Un ancien token
importé de Gotify (marqué « refusé ») ne marche plus : régénère-le, il
devient un token Héraut, sans changer de salon.

## L'API

```
POST /api/v1/messages
Authorization: Bearer nt_…
Content-Type: application/json
```

Exemple complet :

```json
{
  "title": "Sauvegarde NAS",
  "content": "Terminée en **3 min**.",
  "priority": "silent",
  "tone": "success",
  "sender": "restic",
  "avatar": "💾",
  "click_url": "https://nas.lan/backups",
  "dedupe_key": "backup-2026-11-21",
  "embeds": [
    {
      "title": "Détails",
      "color": "#2ecc71",
      "fields": [
        { "name": "Taille", "value": "12 Go", "inline": true },
        { "name": "Durée", "value": "3 min", "inline": true }
      ]
    }
  ]
}
```

### Les champs

Tous sont facultatifs, mais un message a au moins un `title`, un `content`
ou un embed.

| Champ | Type | Rôle | Limite |
|---|---|---|---|
| `title` | texte | Titre du message, et de sa notification | 1 024 caractères |
| `content` | texte | Corps du message, en [Markdown](formatting.fr.md#markdown) | 20 000 caractères |
| `embeds` | liste | Blocs riches façon Discord, voir [Embeds](formatting.fr.md#embeds) | 10 embeds |
| `priority` | `silent`, `normal`, `urgent` | Force de la notification, voir plus bas | `normal` par défaut |
| `tone` | `success`, `info`, `warning`, `error`, `auto`, `none` | Teinte du message dans la liste ; `auto`, voir [Messages liés](#messages-liés) ; `none` : aucune teinte, pas même celle par défaut du token | aucune par défaut |
| `sender` | texte | Nom de l'expéditeur, affiché au-dessus du message | 80 caractères |
| `avatar` | texte | Avatar de l'expéditeur : un emoji, 1 ou 2 lettres, une URL d'image ou un nom d'icône (`mdi-server`, `sh-gatus`…), voir [Expéditeur et avatar](formatting.fr.md#expéditeur-et-avatar) | |
| `click_url` | URL | Lien vers une page externe, ouvrable depuis le message, voir [Lien du message](formatting.fr.md#lien-du-message) | URL http(s) |
| `channel` | slug | Autre salon que celui du token, s'il y est autorisé | |
| `dedupe_key` | texte | Envoi unique : un second message avec la même clé est ignoré | 128 caractères |
| `thread_key` | texte | Lie le message aux précédents de même clé dans le salon, voir [Messages liés](#messages-liés) | 128 caractères |
| `thread_from` | `title`, `author`, `bold`, `field:NOM`, `content` | Sans `thread_key` : lit la clé du fil dans le message, voir [Lier l'alerte et son retour](#lier-lalerte-et-son-retour-à-la-normale) | |
| `actions` | liste | Boutons du message, voir [Boutons](#boutons) | 3 boutons |

Le texte est nettoyé des espaces en début et en fin. Les URL doivent être
absolues, en `http` ou `https`.

### Priorité

La priorité dit à quel point le message doit se faire remarquer :

| Priorité | Notification |
|---|---|
| `silent` | Discrète : sans son ni vibration |
| `normal` | Ordinaire, avec le son du téléphone |
| `urgent` | Insistante ; le message est teinté en rouge s'il n'a pas de `tone` |

Le **mode du salon** sur chaque appareil s'applique ensuite (voir
[Notifications](using-heraut.fr.md#notifications)) : un salon en mode
silencieux rend les messages discrets, sauf les urgents, et un salon muet
ne notifie jamais. Un fil peut aussi être rendu silencieux ou muet à part,
sur tous les appareils.

### Dédoublonnage

Avec `dedupe_key`, un même événement n'est enregistré qu'une fois, même si
le script l'envoie plusieurs fois (relance, cron qui se chevauche). La clé
est propre à chaque token. Un doublon est accepté sans erreur, mais ignoré.

Exemple : `"dedupe_key": "disk-full-nas-2026-11-21"` pour n'être prévenu
qu'une fois par jour.

### Messages liés

Avec `thread_key`, une alerte et son retour à la normale forment un fil :
le nouveau message **remplace** les précédents de même clé dans le salon.

- Les deux messages restent. Le salon ne montre que le nouveau ; un clic
  sur **Voir le fil**, sous lui, ouvre le fil avec tous ses messages.
- Un nouveau message de tonalité `success` marque la **résolution** :
  Héraut affiche la durée de la panne, du premier message d'alerte à la
  résolution (« 1 message précédent · rétabli après 12 min »), et la
  notification commence par « Rétabli après 12 min ». Pense donc
  à `--tone success` sur le message de retour à la normale ; pour un
  webhook Discord, un embed vert suffit.
- `tone` à `auto` laisse Héraut décider : le message prend la tonalité
  `success` s'il remplace un message du fil **et** annonce un retour à
  la normale (*up*, *resolved*, *recovered*, *below*, *rétabli*, *en
  ligne*…, sans mot d'alerte comme *down*, *above*, *exceeded*, *hors
  ligne*). Sinon, tout se passe
  comme sans tonalité : couleur de l'embed, puis valeur du token. Une
  alerte répétée reste donc une alerte.
- La notification de l'ancien disparaît, dans l'app Android comme dans le
  navigateur : seule celle du nouveau reste.
- La clé est propre au salon, pas au token : deux scripts peuvent
  alimenter le même fil.
- Chaque fil a son propre rythme sur l'[accueil](using-heraut.fr.md#laccueil) :
  dans un salon de rapports, un `thread_key` par tâche (`restic-check`,
  `sauvegarde-nas`) fait signaler celle qui ne passe plus, même si les
  autres continuent d'écrire.

```sh
notify --thread disk-nas --tone error -p urgent -t "Disque plein" -m "/srv à 97 %"
# plus tard
notify --thread disk-nas --tone success -t "Disque revenu sous le seuil" -m "/srv à 71 %"
```

Contrairement à `dedupe_key`, qui ignore le second message, `thread_key`
le garde et le met en avant.

Un fil appartient au token qui l'a commencé : un autre token qui donne la
même clé dans le salon obtient son propre fil (enregistré sous
`clé@préfixe`, le préfixe de son token), et ne peut donc ni remplacer ni
résoudre les alertes du premier.

Un outil qui envoie toutes ses alertes à la même URL ne sait pas donner de
clé : `thread_from` la lit alors dans chaque message (voir
[Lier l'alerte et son retour à la normale](#lier-lalerte-et-son-retour-à-la-normale)).

### Boutons

`actions` ajoute jusqu'à trois boutons au message. Un bouton `http` (le
type par défaut) fait appeler une URL **par le serveur Héraut** : un
webhook Home Assistant qui ferme le portail, par exemple. Un bouton `view`
ouvre simplement un lien.

```json
{
  "title": "Portail ouvert depuis 20 min",
  "priority": "urgent",
  "tone": "warning",
  "actions": [
    {"label": "Fermer le portail", "url": "http://homeassistant.lan:8123/api/webhook/heraut-portail-8f3k2", "confirm": true},
    {"label": "Caméra", "type": "view", "url": "https://homeassistant.example.org/dashboard-cameras"}
  ]
}
```

| Champ | Rôle | Limite |
|---|---|---|
| `label` | Texte du bouton (obligatoire) | 40 caractères |
| `url` | URL appelée (`http`) ou ouverte (`view`) (obligatoire) | URL http(s) |
| `type` | `http` (par défaut) ou `view` | |
| `confirm` | `true` : demande une confirmation avant l'appel | |
| `method` | `GET`, `POST` (par défaut), `PUT`, `PATCH`, `DELETE` ; `http` seulement | |
| `headers` | En-têtes de l'appel, ex. `{"Authorization": "Bearer …"}` ; `http` seulement | 10 en-têtes |
| `body` | Corps de l'appel (JSON détecté : `Content-Type: application/json`) ; `http` seulement | 8 Ko |

Sécurité :

- Un bouton `http` ne peut viser que les hôtes listés par l'administrateur
  dans `HERAUT_ACTION_HOSTS` (`homeassistant.lan:8123`, ou un nom sans
  port pour tous ses ports). Un message qui en vise un autre est refusé à
  l'envoi (`400`, champ `actions[0].url`). Sans cette variable, les
  boutons `http` sont refusés.
- L'URL, les en-têtes et le corps restent sur le serveur : les appareils
  ne reçoivent que le libellé du bouton et son résultat. Un identifiant
  de webhook ne sort donc pas d'Héraut.
- L'appel a 10 s pour aboutir ; les redirections ne sont pas suivies. Un
  même bouton ne tourne qu'une fois à la fois.

Résultat :

- **Réussi** (réponse `2xx`) : le bouton se grise avec l'heure (« Fait à
  10:32 ») et ne peut plus servir. Héraut ajoute au fil du message un
  « Fait : Fermer le portail » (« Done: … » si `HERAUT_LANGUAGE` vaut
  `en`, le défaut), teinte `success`, qui le remplace dans le
  salon et compte comme sa résolution (« rétabli après 20 min », retiré
  des problèmes de l'accueil). Un message sans `thread_key` en reçoit une
  pour l'occasion. Ce message de suivi ne notifie pas et reste lu si le
  salon l'était. Les autres boutons du message restent dans le fil
  (**Voir le fil**).
- **Échoué** (autre code, délai dépassé, injoignable) : la raison
  s'affiche sous le bouton (« HTTP 500 », dans la langue du serveur),
  qui reste actif pour
  réessayer. Rien n'est posté.

L'état des boutons se met à jour en direct sur tous les appareils. Dans
l'app Android, les boutons figurent aussi sur la notification : un appui
lance l'action sans ouvrir l'app, sauf pour un bouton `confirm`, qui
ouvre le message pour y être confirmé. Les notifications Web Push et le
format webhook Discord n'ont pas de boutons.

#### Exemple : Home Assistant

Côté Héraut, autorise Home Assistant :

```sh
HERAUT_ACTION_HOSTS=homeassistant.lan:8123
```

Côté Home Assistant, dans `configuration.yaml`, une commande qui envoie à
Héraut, le token étant dans `secrets.yaml`
(`heraut_auth: "Bearer nt_xxxxxxxx_..."`) :

```yaml
rest_command:
  heraut:
    url: https://heraut.example.org/api/v1/messages
    method: POST
    headers:
      Authorization: !secret heraut_auth
    content_type: application/json
    payload: >
      {{ {"channel": channel | default(""), "title": title,
          "content": message | default(""),
          "priority": priority | default("normal"), "tone": tone | default(""),
          "actions": actions | default([])} | to_json }}
```

Une automatisation déclenchée par webhook fait le travail du bouton.
L'identifiant du webhook tient lieu de mot de passe : prends-le long et
aléatoire. `local_only` refuse les appels venus d'Internet :

```yaml
- alias: "Héraut : fermer le portail"
  triggers:
    - trigger: webhook
      webhook_id: heraut-portail-8f3k2
      allowed_methods: [POST]
      local_only: true
  actions:
    - action: cover.close_cover
      target:
        entity_id: cover.portail
```

Et l'alerte qui porte le bouton :

```yaml
- alias: "Portail resté ouvert"
  triggers:
    - trigger: state
      entity_id: cover.portail
      to: open
      for: "00:20:00"
  actions:
    - action: rest_command.heraut
      data:
        channel: maison
        title: Portail ouvert depuis 20 min
        priority: urgent
        tone: warning
        actions:
          - label: Fermer le portail
            url: http://homeassistant.lan:8123/api/webhook/heraut-portail-8f3k2
            confirm: true
```

Home Assistant répond `200` à un webhook dès qu'il l'a reçu, avant
d'exécuter l'automatisation : « Fait » veut dire que l'ordre est parti,
pas que le portail est fermé. Pour le confirmer, l'automatisation peut
envoyer elle-même un message à Héraut une fois l'action faite.

### Images

Les images des messages (avatar, images et icônes des embeds) sont
**téléchargées par Héraut à la réception**, puis servies depuis le
serveur : elles restent visibles même si la source disparaît, et tes
appareils ne contactent jamais le site d'origine.

- Formats : PNG, JPEG, GIF, WebP, BMP ; 5 Mo au plus.
- Seules les adresses publiques sont contactées. Pour des images d'un
  réseau local, l'administrateur doit l'autoriser
  (`HERAUT_IMAGE_ALLOWED_NETS`).
- Une image impossible à télécharger n'empêche pas le message : elle est
  remplacée par la mention « image indisponible ». De même pour toute
  nouvelle image quand les images stockées atteignent la limite du serveur
  (`HERAUT_MEDIA_MAX_SIZE`, 2 Go par défaut) ; la place revient quand
  d'anciens messages sont supprimés.
- Un avatar donné par un nom d'icône (`mdi-…`, `si-…`, `sh-…`) est
  téléchargé depuis jsDelivr, une fois, et gardé par le serveur.

### Réponses

| Code | Corps | Signification |
|---|---|---|
| `201` | `{"id": 42, "seq": 1234, "channel": "backups"}` | Message enregistré |
| `200` | `{"id": 42, "channel": "backups", "duplicate": true}` | Doublon (`dedupe_key` déjà vue), ignoré |
| `400` | erreur | Message invalide |
| `401` | erreur | Token absent, inconnu ou révoqué |
| `403` | erreur | Salon non autorisé pour ce token |
| `404` | erreur | Salon inconnu |
| `413` | erreur | Requête trop grosse (256 Ko au plus) |
| `429` | erreur | Débit dépassé ; l'en-tête `Retry-After` donne l'attente en secondes |

Une erreur a cette forme, avec le champ en cause quand il y en a un :

```json
{
  "error": {
    "code": "invalid_request",
    "message": "embeds[0].fields[2].value: is required",
    "field": "embeds[0].fields[2].value"
  }
}
```

Une erreur `4xx` vient du message : le renvoyer tel quel échouera encore.
Une erreur `5xx`, un `429` ou un serveur injoignable valent une nouvelle
tentative un peu plus tard.

## L'outil `notify`

Pour les scripts shell, [tools/notify](../tools/notify/README.fr.md) évite
d'écrire du JSON. Deux versions aux mêmes options : `notify` (bash et
curl) et `notify.py` (Python 3, bibliothèque standard seulement).

Configuration, dans `~/.config/heraut/notify.conf` (mode `600`
obligatoire) :

```sh
HERAUT_URL=https://heraut.example.org
HERAUT_TOKEN=nt_xxxxxxxx_...
```

Exemples :

```sh
notify "Sauvegarde terminée"

notify -c backups -p silent --tone success -t "Sauvegarde NAS" \
       -d "Terminée en **3 min**" --color green \
       --field "Taille=12 Go:inline" --field "Durée=3 min:inline"

journalctl -u restic --since today | tail -20 | notify -c backups -t "Log restic" -m -

notify -c maison -p urgent -t "Portail ouvert" \
       --confirm-action "Fermer=http://homeassistant.lan:8123/api/webhook/heraut-portail-8f3k2"

notify -p urgent --tone error --sender nas --avatar 💾 \
       -t "Disque plein" -m "/srv à **97 %**" --dedupe-key "disk-full-$(date +%F)"
```

| Option | Champ |
|---|---|
| `-t`, `--title` | `title` |
| `-m`, `--message` (ou premier argument ; `-` lit l'entrée standard) | `content` |
| `-c`, `--channel` | `channel` |
| `-p`, `--priority` | `priority` |
| `--tone` | `tone` |
| `--sender`, `--avatar` | `sender`, `avatar` |
| `--url` | `click_url`, et lien du titre de l'embed |
| `--dedupe-key` | `dedupe_key` |
| `--thread` | `thread_key` |
| `--action LIBELLÉ=URL` | bouton `http` (POST), répétable, 3 boutons au plus |
| `--confirm-action LIBELLÉ=URL` | bouton `http` avec confirmation |
| `--link LIBELLÉ=URL` | bouton `view`, qui ouvre l'URL |
| `-d`, `--description` | description de l'embed |
| `--color` | couleur de l'embed : `green red orange yellow blue purple grey` ou `#RRGGBB` |
| `--field NOM=VALEUR` | champ de l'embed, répétable ; suffixe `:inline` pour les mettre côte à côte |
| `--image`, `--thumbnail` | grande image, vignette en haut à droite |
| `--author`, `--footer` | ligne d'auteur, pied de l'embed |
| `--timestamp` | heure actuelle dans le pied de l'embed |
| `-q`, `--quiet` | rien n'est affiché en cas de succès |

Une des options d'embed (`-d`, `--color`, `--field`, `--image`,
`--thumbnail`, `--author`, `--footer`, `--timestamp`) produit un message
riche, dont le titre est celui de `-t`.

`notify` réessaie 3 fois (après 5, 15 et 40 s) si le serveur est
injoignable, en erreur `5xx` ou limité. Code de sortie : `0` envoyé, `1`
non envoyé, `2` erreur d'option ou de configuration.

En Python :

```python
import notify
notify.send(title="Sauvegarde terminée", message="Durée : **3 min**", tone="success")
```

Les boutons s'écrivent comme dans l'API, ou `"LIBELLÉ=URL"` pour un
bouton `http` simple :

```python
notify.send(title="Portail ouvert", priority="urgent", actions=[
    {"label": "Fermer", "url": "http://homeassistant.lan:8123/api/webhook/heraut-portail-8f3k2", "confirm": True},
    "Allumer l'éclairage=http://homeassistant.lan:8123/api/webhook/heraut-eclairage-2m9q7",
    {"label": "Caméra", "type": "view", "url": "https://homeassistant.example.org/dashboard-cameras"},
])
```

## Outils tiers : le webhook Discord

Beaucoup d'outils savent envoyer leurs alertes à un webhook Discord :
Sonarr, Radarr, Diun, Gatus, Uptime Kuma, Home Assistant, et tout ce qui
passe par shoutrrr. Héraut accepte ce format, sans rien changer à l'outil
que l'URL.

1. Crée un token de type **Webhook Discord** (Réglages → Tokens). Son URL
   s'affiche à la création :
   `https://heraut.example.org/api/webhooks/<id>/<secret>`.
2. Donne cette URL à l'outil, comme celle d'un webhook Discord.
3. Pour son nom et son icône, remplis les **valeurs par défaut** du token
   (expéditeur, avatar). Le `username` et l'`avatar_url` envoyés par
   l'outil passent avant.

Héraut lit `content`, `username`, `avatar_url` et `embeds` (voir
[Embeds](formatting.fr.md#embeds)). Les autres champs du format Discord sont
ignorés.

**Tonalité** : la couleur du premier embed la donne. Rouge : `error`,
orange ou jaune : `warning`, vert : `success`, bleu : `info`. Une couleur
grise, sombre ou violette n'en donne pas.

**Paramètres d'URL**, à ajouter à l'URL du webhook :

| Paramètre | Rôle |
|---|---|
| `?channel=SLUG` | Autre salon que celui du token, s'il y est autorisé |
| `?priority=silent\|normal\|urgent` | Priorité du message |
| `?tone=success\|info\|warning\|error` | Tonalité, à la place de celle de la couleur |
| `?tone=auto` | `success` pour le message qui résout l'alerte de son fil, voir [Messages liés](#messages-liés) ; pour les outils dont le retour à la normale n'a pas de couleur |
| `?tone=none` | Aucune teinte : ni la couleur de l'embed ni le défaut du token ne s'appliquent (l'embed garde sa couleur) |
| `?thread=CLÉ` | [Fil](#messages-liés) à clé fixe |
| `?thread_from=…` | Fil dont la clé est lue dans le message, voir ci-dessous |
| `?wait=true` | Répond `200` avec le message créé, au lieu de `204` |

Ordre de priorité de la tonalité : `?tone=`, puis la couleur de l'embed,
puis la valeur par défaut du token ; `?tone=none` coupe court à cet ordre.
Pour la priorité : `?priority=`, puis
le token.

### Lier l'alerte et son retour à la normale

Un outil envoie toutes ses alertes à la même URL. `thread_from` dit où
lire, dans chaque message, ce qui est surveillé : paramètre `?thread_from=`
de l'URL d'un webhook, ou champ `thread_from` de l'API native. Les deux
prennent les mêmes valeurs.

| Valeur | Lu dans |
|---|---|
| `title` | le titre du message (API native), sinon celui du premier embed, sinon la première ligne du texte |
| `author` | le nom d'auteur du premier embed |
| `bold` | le premier passage en **gras** de la description du premier embed, sinon du texte |
| `field:NOM` | la valeur du champ d'embed appelé `NOM` |
| `content` | tout le texte |

Les mots qui disent l'état (*down*, *up*, *resolved*, *triggered*,
*healthy*, *above*, *below*, *threshold*, *exceeded*, *en panne*,
*rétabli*…), les emojis et la ponctuation sont
retirés : « ❌ Your service NAS went down » et « ✅ Your service NAS is
up! » donnent la même clé, `nas`. Sans rien de lisible, le message reste
seul.

Avec `tone` à `auto`, le retour à la normale passe en vert et affiche la
durée de la panne, même quand l'outil n'envoie pas de couleur.

Exemples, à vérifier sur un premier message de ton outil :

| Outil | Réglage |
|---|---|
| Gatus (webhook Discord) | `?thread_from=bold` (le nom du point de contrôle est en gras) |
| Uptime Kuma (webhook Discord) | `?thread_from=field:Service%20Name` |
| Beszel (webhook Discord) | `?thread_from=title&tone=auto` (« … above threshold » puis « … below threshold ») |
| Beszel (shoutrrr generic, API native) | `thread_from: title` et `tone: auto` dans le corps ; avec shoutrrr, `$thread_from=title&$tone=auto` dans l'URL |

## Format Gotify (retiré)

Le format Gotify (`POST /message`), qui a servi à la migration, a été
retiré en v0.6.0 : un script qui l'utilise encore reçoit une `404`. Il
passe à `POST /api/v1/messages` ou à `notify`, avec son token régénéré en
token Héraut.
