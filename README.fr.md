<p align="center">
  <img src="web/icons/icon.svg" alt="" width="96" height="96">
</p>

<h1 align="center">Héraut</h1>

<p align="center"><a href="README.md">English</a> · Français</p>

Système de notifications personnel auto-hébergé. Les scripts et services
envoient des messages dans des **salons** thématiques ; on les lit dans
l'application web (PWA) ou dans l'app Android, avec des notifications sur
chaque appareil. L'interface existe en anglais et en français.

- **Messages riches** : Markdown, embeds façon Discord (couleur, champs,
  auteur, images, horodatages), tonalité (succès, avertissement, erreur…),
  expéditeur avec avatar, lien au clic.
- **Deux transports de notification**, par appareil : Web Push pour la PWA
  (chiffré de bout en bout), ou l'app Android, qui garde sa propre connexion
  ouverte et reçoit les notifications même téléphone en veille, sans services
  Google.
- **Priorités** (`silent`, `normal`, `urgent`) et réglages par salon et par
  appareil (normal, silencieux, muet), et par fil.
- **Accueil** : les messages mis « à traiter », les salons et tâches qui
  se sont tus (un rapport de sauvegarde qui ne vient plus), les problèmes
  du jour et les non-lus.
- **Recherche** plein texte dans tous les salons, insensible aux accents,
  avec filtres (tonalité, priorité, expéditeur, période).
- **Un seul binaire Go** avec le client Svelte embarqué, SQLite, image OCI
  distroless, déploiement en Quadlet Podman rootless.
- **Connexion** par mot de passe, ou déléguée à un fournisseur OIDC
  (Authelia, Authentik, Keycloak, Pocket ID…), avec liens de connexion de
  secours en ligne de commande.

Héraut est mono-utilisateur, par choix : pas de comptes, pas de chat.

## Documentation

Le guide d'utilisation est dans [docs/](docs/README.fr.md) :
[envoyer des messages](docs/sending-messages.fr.md),
[les formater](docs/formatting.fr.md) (Markdown, embeds, dates…) et
[utiliser Héraut](docs/using-heraut.fr.md) (salons, notifications, app
Android).

## État

Héraut sert au quotidien : serveur, client web, Web Push, app Android et
outils. Les versions sont encore en `0.x` : lis les notes de version avant
une mise à jour. La compatibilité Gotify, qui a servi à la migration, a été retirée
(voir plus bas) ; le format webhook Discord, lui, reste : c'est par lui que
se branchent les outils tiers.

## Envoyer un message

Avec un token d'envoi (`heraut admin token create <nom> --channel <salon>`) :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"title": "Sauvegarde terminée", "content": "Durée : **3 min**",
          "tone": "success", "priority": "silent"}' \
     https://heraut.example.org/api/v1/messages
```

Ou avec l'outil [tools/notify](tools/notify/README.fr.md) (bash + curl, ou
Python sans dépendance) :

```sh
notify -c backups -t "Sauvegarde NAS" -d "Terminée en **3 min**" \
       --tone success --field "Taille=12 Go" --field "Durée=3m"
```

Champs acceptés par `POST /api/v1/messages` : `channel` (si le token y est
autorisé), `priority` (`silent`, `normal`, `urgent`), `tone`, `title`,
`sender`, `avatar`, `content` (Markdown), `embeds` (format Discord),
`click_url`, `dedupe_key` (ignore un message déjà reçu avec la même clé) et
`thread_key` (lie une alerte et son retour à la normale : le nouveau
message remplace l'ancien, et sa notification), ou `thread_from` (lit
cette clé dans le message : titre, passage en gras, champ d'embed…).

### Outils tiers

Sonarr, Diun, Gatus, Uptime Kuma, Home Assistant, shoutrrr… savent
envoyer à un webhook Discord. Un token de type webhook Discord leur donne
une URL `/api/webhooks/{id}/{token}` qui accepte ce format ; la tonalité
vient de la couleur de l'embed, et `?thread_from=` relie l'alerte à sa
résolution. Détails dans
[Envoyer des messages](docs/sending-messages.fr.md#outils-tiers--le-webhook-discord).

## Déploiement

Héraut tourne derrière un reverse proxy qui termine le TLS (Web Push et la
connexion exigent HTTPS). Chaque release publie l'image
`ghcr.io/nyrrell/heraut` (`:vX.Y.Z` et `:latest`, linux/amd64). Pour
l'essayer :

```sh
podman run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
podman exec heraut /heraut admin login-link   # ouvre une première session
```

Pour te connecter depuis n'importe quel navigateur, définis un mot de
passe (`admin password`, saisi dans le terminal) ou ajoute un client
OIDC ; sans l'un ni l'autre, seuls les liens de secours
(`admin login-link`) ouvrent une session. Les exemples de [deploy/](deploy/) décrivent
une installation complète :

| Fichier | Rôle |
|---|---|
| [deploy/quadlet/heraut.container](deploy/quadlet/heraut.container) | Quadlet Podman rootless, durci (racine en lecture seule, aucune capability) |
| [deploy/caddy/Caddyfile.example](deploy/caddy/Caddyfile.example) | Site Caddy : SSE sans tampon, tokens retirés des logs |
| [deploy/authelia/client-oidc.example.yml](deploy/authelia/client-oidc.example.yml) | Client OIDC, dans la syntaxe d'Authelia : client confidentiel, PKCE (S256), URI de redirection `https://<hôte>/api/v1/auth/callback`, scopes `openid` et `profile` ; pareil pour tout autre fournisseur |

```sh
make image     # construit localhost/heraut:latest depuis les sources
```

Les données (base SQLite, cache d'images, clés) vont dans `HERAUT_DATA_DIR`
(`/data` dans le conteneur), à inclure dans les sauvegardes.

### Configuration

Tout passe par des variables d'environnement :

| Variable | Défaut | Rôle |
|---|---|---|
| `HERAUT_PUBLIC_URL` | — | URL publique (obligatoire) |
| `HERAUT_LISTEN` | `:8080` | Adresse d'écoute |
| `HERAUT_DATA_DIR` | `/data` | Dossier des données |
| `HERAUT_TRUSTED_PROXIES` | — | Réseaux dont on accepte `X-Forwarded-For` : **obligatoire derrière un reverse proxy** (son adresse ou son réseau), sinon tous les clients partagent une seule limite de tentatives de connexion, que n'importe qui peut épuiser |
| `HERAUT_OIDC_ISSUER`, `HERAUT_OIDC_CLIENT_ID`, `HERAUT_OIDC_CLIENT_SECRET` | — | Client OIDC |
| `HERAUT_OIDC_ALLOWED_SUBJECT` | — | Le `sub` du seul compte autorisé (une mauvaise valeur est refusée, et le `sub` reçu est écrit dans les logs) |
| `HERAUT_OIDC_NAME` | — | Nom du fournisseur sur le bouton de connexion (« Se connecter avec Authelia ») ; absent : « Se connecter » |
| `HERAUT_IMAGE_ALLOWED_NETS` | — | Réseaux privés autorisés pour télécharger les images |
| `HERAUT_MEDIA_MAX_SIZE` | `2G` | Espace disque des images téléchargées (`500M`, `10G`… ; `0` : sans limite) ; au-delà, les nouvelles images sont indisponibles |
| `HERAUT_ACTION_HOSTS` | — | Hôtes que les [boutons des messages](docs/sending-messages.fr.md#boutons) peuvent appeler (`ha.lan:8123,nas.lan`) ; vide : boutons http désactivés |
| `HERAUT_VAPID_CONTACT` | `mailto:push@heraut.invalid` | Contact donné aux services Web Push |
| `HERAUT_LANGUAGE` | `en` | Langue des textes que Héraut enregistre lui-même (`en` ou `fr`) : le « Fait : … » d'un bouton, la raison d'un échec, le nom par défaut d'un nouveau navigateur. L'interface, les pages de connexion et les notifications suivent la langue de chaque navigateur ou téléphone |
| `HERAUT_LOG_LEVEL` | `info` | Niveau de log |

### Administration

Les commandes tournent dans le conteneur, sur la même base :

```sh
podman exec heraut /heraut admin channel create backups --name "Sauvegardes"
podman exec heraut /heraut admin token create backup-nas --channel backups
podman exec heraut /heraut admin channel merge ancien nouveau --dry-run   # fusionner deux salons
podman exec -it heraut /heraut admin password        # définit ou réinitialise le mot de passe
podman exec heraut /heraut admin login-link          # si le fournisseur OIDC est indisponible
podman exec heraut /heraut admin help                # toutes les commandes
```

La plupart de ces opérations existent aussi dans les réglages de
l'application web.

`channel merge <source> <cible>` déplace les messages d'un salon dans un
autre, avec leur date, puis supprime la source. Les compteurs de non-lus
suivent : ce qui était lu des deux côtés reste lu. La fusion est refusée
tant qu'un token actif écrit dans la source (par défaut ou comme salon
autorisé), et pour une source déclarée dans un fichier `apply`. Les
tokens révoqués passent sur la cible. `--dry-run` compte les messages et
dit ce qui bloque. La rétention de la cible s'applique ensuite aux
messages déplacés.

### Déclarer salons et tokens dans un fichier

Pour gérer salons et tokens depuis un dépôt (Ansible, sops…), décris-les
dans un fichier YAML et applique-le :

```yaml
categories:
  - name: Infra
    icon: mdi-server          # un emoji, ou une icône : mdi-…, si-…, sh-… (docs/using-heraut.fr.md)
channels:
  - slug: alertes
    name: Alertes
    category: Infra
    icon: "🚨"
    color: "#e74c3c"
    mode: normal              # normal, silent ou mute
    retention_days: 30
    expect_every: none        # jamais signalé silencieux (alertes au hasard)
  - slug: rapports
    name: Rapports
    expect_every: 1d          # rythme attendu : 90m, 12h, 1d, 1w, 1mo
    grace: 6h                 # marge avant de le signaler
    threads:                  # par fil (thread_key)
      restic-check: 1mo
      sauvegarde-nas: {every: 1d, grace: 12h}
tokens:
  - name: gatus
    kind: discord             # native (par défaut) ou discord
    secret_sha256: 9f86d08…   # donné par « heraut admin secret »
    webhook_id: "1234567890123456789"
    channel: alertes
    allow: [infra]            # ou ["*"]
    rate: 60
    defaults: {sender: Gatus, avatar: "🩺", priority: normal, tone: info}
```

```sh
podman exec heraut /heraut admin secret --kind discord   # nouveau secret et son hash
podman exec -i heraut /heraut admin apply - --dry-run < heraut.yaml
podman exec -i heraut /heraut admin apply - < heraut.yaml
```

- Le fichier fait foi pour ce qu'il déclare : un champ absent prend sa
  valeur par défaut. Les tokens déclarés passent en lecture seule dans
  l'application web, sauf **Révoquer** (un secret qui a fuité se coupe
  tout de suite, sans attendre le fichier).
- Les salons déclarés restent modifiables dans l'application, sauf leur
  slug ; les catégories déclarées aussi, sauf leur nom (icône et ordre
  restent libres). Un réglage changé dans l'application y reste tant que le fichier
  ne change pas ce réglage : `apply` ne réécrit un champ que si le fichier
  l'a modifié depuis l'application précédente (`= channel …: kept as
  changed in the app` le signale, de même pour une catégorie). La position d'un salon ou d'une
  catégorie n'est prise du fichier que s'il l'écrit, et suit la même
  règle ; sinon, l'ordre vient de l'application (un nouvel élément prend
  son rang dans le fichier). Les catégories et les salons sans catégorie
  partagent un même ordre : leurs positions se comparent entre elles (à
  position égale, le salon passe avant la catégorie).
- `expect_every`, `grace` et `threads` règlent quand l'accueil signale un
  salon, ou un fil, comme silencieux (voir [le rythme d'un
  salon](docs/using-heraut.fr.md#le-rythme-dun-salon)) : un intervalle,
  `none` pour ne jamais le signaler, ou rien pour l'apprendre de
  l'historique. `grace` remplace la marge par défaut (la moitié de
  l'intervalle, un jour au plus), avec ou sans `expect_every`. Un salon ou
  un fil déclaré qui n'a encore rien envoyé compte depuis l'`apply` qui l'a
  déclaré (« jamais reçu »). Ils suivent
  la règle ci-dessus : « Ignorer » dans l'application tient tant que le
  fichier ne change pas ce rythme (`~ rhythm …` signale ce qui change).
- Seul le hash du secret est dans le fichier ; le secret va à l'outil qui
  envoie. Changer le hash change le secret.
- Les éléments sont reconnus par nom de catégorie, slug de salon et nom de
  token. Un élément existant de même nom est repris, avec son historique.
  Un token l'est aussi par son secret.
- Un élément retiré du fichier redevient modifiable à la main ; avec
  `--prune`, il est supprimé (un salon avec ses messages). Les éléments
  jamais déclarés ne sont pas touchés.
- Les commandes `category delete`, `channel delete` et `token delete`
  refusent aussi un élément déclaré, sauf avec `--force`. Le prochain
  `apply` recrée ce qui est encore déclaré.
- Un token déclaré se révoque comme un autre (`token revoke`, ou dans
  l'application). Le prochain `apply` le laisse révoqué tant que le
  fichier garde son secret (`! token …: revoked`) ; un nouveau
  `secret_sha256` dans le fichier le réactive, avec son nom et son
  historique. L'ancien secret reste refusé.
- `apply` est d'abord essayé sur une copie de la base : un fichier en
  erreur ne change rien. `--dry-run` montre les changements sans les
  faire. Relancé sans changement, il ne fait rien.

### Ancienne compatibilité Gotify

Elle a servi à la migration et a été retirée en v0.6.0 : plus d'import,
plus d'envoi au format Gotify (`POST /message`), plus d'app Android
Gotify. Les messages importés restent. Un token de type Gotify encore
présent est refusé : au démarrage, Héraut le signale dans ses logs, et
« Régénérer » (Réglages, Tokens) en fait un token Héraut, avec le même
salon et les mêmes réglages. Le fichier `blob.key` du dossier des données
ne sert plus et peut être supprimé.

## App Android

L'app ([android/](android/)) affiche l'interface d'Héraut en plein écran,
dans une WebView. Elle s'appuie sur la WebView système, basée sur Chromium,
et n'a pas besoin de Chrome ni des services Google. En plus :

- **Notifications** : un service au premier plan garde une connexion
  ouverte avec le serveur. Un appui ouvre le message dans l'app. Rien ne
  s'affiche tant que l'app est à l'écran.
- **Connexion** : l'appairage sert de connexion, sans passer par le
  fournisseur OIDC. L'interface tourne comme le même appareil que l'app, avec
  les mêmes réglages par salon. Révoquer l'appareil ferme les deux.
- **Liens** : ceux des messages s'ouvrent dans le navigateur.
- **Réglages de l'app** : les sons par niveau et l'optimisation de
  batterie sont dans Réglages → Notifications ; la connexion, la version,
  les mises à jour et le désappairage dans l'onglet Réglages → App.
- **Langue** : l'app suit celle du téléphone (anglais ou français).

Elle s'installe depuis **Réglages → Appareils** dans un navigateur, et se met
à jour seule à partir de l'APK servi par Héraut.

Les releases sont construites et signées par GitHub Actions à chaque tag
`v*` ([.github/workflows/release.yml](.github/workflows/release.yml)).
Chaque release porte aussi `notify` et `notify.py`, pour qu'un déploiement
récupère l'outil à la version du serveur.
Les cibles `make android-*` servent aux essais en local et à la gestion de
la clé de signature : voir les commentaires du [Makefile](Makefile).

## Développement

Ni Go ni Node ne sont nécessaires sur la machine : chaque commande tourne
dans un conteneur Podman.

```sh
make dev        # serveur sur :8080 (données dans ./data) + Vite sur :5173
make dev-admin ARGS='login-link'
make check      # gofmt, go vet, tests Go, svelte-check, tests web et outils
make build      # binaire dans bin/heraut
```

Organisation du code :

| Dossier | Contenu |
|---|---|
| `cmd/heraut` | Point d'entrée : `serve`, `admin`, `healthcheck`, `version` |
| `internal/ingest` | Réception des messages (API native, webhook Discord pour les outils tiers) |
| `internal/delivery`, `internal/transport/*` | File de livraison et transports (Web Push, app Android) |
| `internal/store` | SQLite et migrations |
| `internal/api`, `internal/auth` | API du client, OIDC, sessions |
| `internal/lang` | Langue des textes écrits par le serveur (`HERAUT_LANGUAGE`, langue du navigateur) |
| `web/` | Client Svelte 5 + TypeScript (PWA) |
| `android/` | App Android |
| `tools/notify` | Envoi depuis un script |

## Licence

[MIT](LICENSE). Le client web embarque deux polices sous
[SIL Open Font License 1.1](https://openfontlicense.org) : Schibsted
Grotesk et JetBrains Mono.
