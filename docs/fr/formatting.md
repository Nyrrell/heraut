# Formater un message

*[English](../en/formatting.md) · Français*

Un message se compose, de haut en bas :

1. du **titre** (`title`) ;
2. de l'**expéditeur** et de son avatar (`sender`, `avatar`), s'il y en a
   un (sans titre, ils prennent sa place) ;
3. du **contenu** (`content`), en Markdown ;
4. des **embeds** (`embeds`), des blocs riches façon Discord.

La **tonalité** (`tone`) donne l'icône sur la ligne du salon, à gauche ;
les erreurs, avertissements et messages urgents deviennent des cartes
teintées.

Pour voir le rendu de messages de référence, ouvre la page `/demo` de ton
serveur. Pour tester le tien avant de l'envoyer, colle-le dans
**Réglages → Aperçu** (voir [Aperçu d'un message](using-heraut.md#aperçu-dun-message)).

## Markdown

Le contenu, la description des embeds et la valeur de leurs champs
acceptent le Markdown de Discord.

| Écrire | Pour obtenir |
|---|---|
| `**gras**` | **gras** |
| `*italique*` ou `_italique_` | *italique* |
| `__souligné__` | souligné |
| `~~barré~~` | ~~barré~~ |
| `\|\|spoiler\|\|` | texte masqué, révélé d'un clic |
| `` `code` `` | `code` |
| `[texte](https://exemple.org)` | lien masqué |
| `https://exemple.org` | lien automatique |
| `<t:1795267800:R>` | date, voir [Dates](#dates) |

Les blocs, chacun en début de ligne :

````markdown
# Grand titre
## Titre moyen
### Petit titre
-# Petite ligne grisée, pour une précision

> Citation d'une ligne
>>> Citation qui court
jusqu'à la fin du message

- liste à puces
- deuxième point

1. liste numérotée
2. deuxième point

```
bloc de code
sur plusieurs lignes
```
````

Un retour à la ligne dans le texte est conservé. Un bloc de code a un
bouton pour copier son contenu, dans son coin (au survol sur ordinateur).

Ce qui n'existe pas, comme sur Discord : les tableaux, les images en
Markdown (utilise un embed), les lignes horizontales et le HTML, qui est
affiché tel quel. Les liens ne marchent qu'en `http`, `https` et `mailto`.

## Dates

`<t:HORODATAGE:STYLE>` affiche une date dans le fuseau, la langue et le
format d'heure (24 h ou 12 h, Réglages → Apparence) de l'appareil qui lit. `HORODATAGE` est un temps Unix en secondes
(`date +%s`). Le survol donne la date complète.

Avec `1795267800` (21 novembre 2026, 14 h 30 à Paris) :

| Style | Rendu |
|---|---|
| `t` | 14:30 |
| `T` | 14:30:00 |
| `d` | 21/11/2026 |
| `D` | 21 novembre 2026 |
| `f` (par défaut) | 21 novembre 2026 à 14:30 |
| `F` | samedi 21 novembre 2026 à 14:30 |
| `R` | il y a 3 heures, dans 2 jours… |

```sh
heraut-notify -t "Certificat" -m "Expire <t:$(date -d '+30 days' +%s):R>"
```

## Embeds

Un embed est un bloc encadré, avec une barre de couleur à gauche. Un
message en a jusqu'à 10. Le format est celui de Discord : un embed valide
pour Discord l'est pour Héraut.

```json
{
  "title": "Sauvegarde NAS",
  "url": "https://nas.lan/backups",
  "description": "Terminée **sans erreur**.",
  "color": "#2ecc71",
  "timestamp": "2026-11-21T13:30:00Z",
  "author": { "name": "restic", "icon_url": "https://exemple.org/restic.png" },
  "thumbnail": { "url": "https://exemple.org/nas.png" },
  "fields": [
    { "name": "Taille", "value": "12 Go", "inline": true },
    { "name": "Durée", "value": "3 min", "inline": true },
    { "name": "Dépôt", "value": "`/raid/backups`" }
  ],
  "image": { "url": "https://exemple.org/graphique.png" },
  "footer": { "text": "nas.lan", "icon_url": "https://exemple.org/nas-small.png" }
}
```

| Champ | Rôle | Limite |
|---|---|---|
| `title` | Titre de l'embed | 256 caractères |
| `url` | Lien du titre | URL http(s) |
| `description` | Texte principal, en Markdown | 4 096 caractères |
| `color` | Couleur de la barre : `"#RRGGBB"` ou un entier (format Discord, `3066993`) | |
| `timestamp` | Date ISO 8601 avec fuseau, affichée dans le pied | |
| `author.name`, `author.url`, `author.icon_url` | Ligne d'auteur, au-dessus du titre | nom : 256 caractères |
| `fields[]` | Paires nom / valeur (valeur en Markdown) ; `inline: true` les met côte à côte, jusqu'à trois par ligne | 25 champs ; nom 256, valeur 1 024 caractères |
| `thumbnail.url` | Vignette, en haut à droite | |
| `image.url` | Grande image, sous les champs | |
| `footer.text`, `footer.icon_url` | Pied de l'embed | 2 048 caractères |

- Un embed ne peut pas être vide, et ses champs ont toujours un nom et une
  valeur.
- Le texte de tous les embeds d'un message ne dépasse pas 6 000
  caractères au total (titres, descriptions, champs, auteurs et pieds).
- Les images sont téléchargées par Héraut, voir
  [Images](sending-messages.md#images).
- Les champs inconnus de Discord (`video`, `provider`…) sont ignorés.

Avec `heraut-notify`, les options `-d`, `--color`, `--field`, `--image`,
`--thumbnail`, `--author`, `--footer` et `--timestamp` construisent un
embed sans écrire de JSON.

## Tonalité

`tone` donne au message son icône et sa couleur sur la ligne du salon,
pour le repérer d'un coup d'œil ; une `error` ou un `warning` (et un
message `urgent`) est une carte à la bordure et au fond teintés, nommée
par sa tonalité (« Erreur », « Avertissement urgent ») :

| `tone` | Couleur | Pour |
|---|---|---|
| `success` | vert | une tâche réussie |
| `info` | bleu | une information |
| `warning` | orange | quelque chose à surveiller |
| `error` | rouge | un échec |

Sans `tone`, le message prend la tonalité par défaut de son token, s'il
en a une (voir [Le token d'envoi](sending-messages.md#le-token-denvoi)).
Au format [webhook Discord](sending-messages.md#outils-tiers--le-webhook-discord),
la couleur du premier embed la donne d'abord : rouge pour `error`, orange
ou jaune pour `warning`, vert pour `success`, bleu pour `info`.

`tone` à `auto` donne `success` au message qui résout l'alerte de son
[fil](sending-messages.md#messages-liés) (« below threshold »,
« is up », « rétabli »…), et laisse sinon la couleur ou le token décider.
`tone` à `none` enregistre le message sans tonalité : ni la couleur de
l'embed (qui reste affichée sur l'embed) ni le défaut du token ne
s'appliquent. Un message `urgent` reste alors teinté en rouge (voir
plus bas).

Un message `urgent` sans tonalité est teinté en rouge. La tonalité ne
change rien à la notification : c'est le rôle de la
[priorité](sending-messages.md#priorité).

## Expéditeur et avatar

`sender` affiche un nom sous le titre, après un petit avatar carré. C'est
utile quand plusieurs tâches écrivent dans le même salon.

`avatar` accepte :

- un **emoji** : `💾`, `🔥`, `✅` ;
- **une ou deux lettres ou chiffres** : `NS`, `R2` ;
- une **URL d'image** `http(s)`, téléchargée comme les autres images ;
- un **nom d'icône** : `mdi-backup-restore` ou `si-proxmox` (icône au
  trait, en blanc sur la pastille), `sh-gatus` ou `gatus` (logo en
  couleur). Les familles sont celles des [icônes de
  salon](using-heraut.md#salons-et-catégories) ; un nom inconnu laisse
  le message sans avatar.

Sans `avatar`, l'initiale de l'expéditeur sert d'avatar.

Un message sans `sender` ni `avatar` prend ceux du token, s'il en a par
défaut : un outil tiers garde ainsi son nom et son icône sans les
envoyer.

## Lien du message

`click_url` attache au message un lien vers une page externe : un tableau
de bord, une alerte, un journal… Il s'ouvre par l'icône de lien externe
des actions du message (au survol sur ordinateur), ou par « Ouvrir le
lien » dans le menu d'un appui long sur téléphone. Toucher la
notification, elle, ouvre toujours le message dans Héraut.
