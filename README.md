<p align="center">
  <img src="web/icons/icon.svg" alt="" width="96" height="96">
</p>

<h1 align="center">Héraut</h1>

Système de notifications personnel auto-hébergé. Les scripts et services
envoient des messages dans des **salons** thématiques ; on les lit dans
l'application web (PWA) ou dans l'app Android, avec des notifications sur
chaque appareil.

- **Messages riches** : Markdown, embeds façon Discord (couleur, champs,
  auteur, images, horodatages), tonalité (succès, avertissement, erreur…),
  expéditeur avec avatar, lien au clic.
- **Deux transports de notification**, par appareil : Web Push pour la PWA
  (chiffré de bout en bout), ou l'app Android, qui garde sa propre connexion
  ouverte et reçoit les notifications même téléphone en veille, sans services
  Google.
- **Priorités** (`silent`, `normal`, `urgent`) et réglages par salon et par
  appareil (normal, silencieux, muet).
- **Recherche** plein texte dans tous les salons, insensible aux accents,
  avec filtres (tonalité, priorité, expéditeur, période).
- **Un seul binaire Go** avec le client Svelte embarqué, SQLite, image OCI
  distroless, déploiement en Quadlet Podman rootless.
- **Authentification déléguée** à un fournisseur OIDC (Authelia), avec liens
  de connexion de secours en ligne de commande.

Héraut est mono-utilisateur, par choix : pas de comptes, pas de chat.

## Documentation

Le guide d'utilisation est dans [docs/](docs/README.md) :
[envoyer des messages](docs/envoyer-des-messages.md),
[les formater](docs/formatage.md) (Markdown, embeds, dates…) et
[utiliser Héraut](docs/utiliser-heraut.md) (salons, notifications, app
Android).

## État

La première version (serveur, client web, Web Push, outils) est terminée et
sert au quotidien. L'app Android (dossier [android/](android/)) est en
cours. La compatibilité Gotify ne sert qu'à la migration (voir plus bas)
et disparaîtra ensuite ; le format webhook Discord, lui, reste : c'est par
lui que se branchent les outils tiers.

## Envoyer un message

Avec un token d'envoi (`heraut admin token create <nom> --channel <salon>`) :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"title": "Sauvegarde terminée", "content": "Durée : **3 min**",
          "tone": "success", "priority": "silent"}' \
     https://heraut.example.org/api/v1/messages
```

Ou avec l'outil [tools/notify](tools/notify/README.md) (bash + curl, ou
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
[Envoyer des messages](docs/envoyer-des-messages.md#outils-tiers--le-webhook-discord).

## Déploiement

Héraut tourne derrière un reverse proxy qui termine le TLS. Les exemples de
[deploy/](deploy/) décrivent la configuration attendue :

| Fichier | Rôle |
|---|---|
| [deploy/quadlet/heraut.container](deploy/quadlet/heraut.container) | Quadlet Podman rootless, durci (racine en lecture seule, aucune capability) |
| [deploy/caddy/Caddyfile.example](deploy/caddy/Caddyfile.example) | Site Caddy : SSE sans tampon, tokens retirés des logs |
| [deploy/authelia/client-oidc.example.yml](deploy/authelia/client-oidc.example.yml) | Client OIDC à déclarer dans Authelia |

```sh
make image     # construit localhost/heraut:latest
```

Les données (base SQLite, cache d'images, clés) vont dans `HERAUT_DATA_DIR`
(`/data` dans le conteneur), à inclure dans les sauvegardes. Le déploiement
réel se fait depuis le dépôt d'infrastructure.

### Configuration

Tout passe par des variables d'environnement :

| Variable | Défaut | Rôle |
|---|---|---|
| `HERAUT_PUBLIC_URL` | — | URL publique (obligatoire) |
| `HERAUT_LISTEN` | `:8080` | Adresse d'écoute |
| `HERAUT_DATA_DIR` | `/data` | Dossier des données |
| `HERAUT_TRUSTED_PROXIES` | — | Réseaux dont on accepte `X-Forwarded-For` |
| `HERAUT_OIDC_ISSUER`, `HERAUT_OIDC_CLIENT_ID`, `HERAUT_OIDC_CLIENT_SECRET` | — | Client OIDC |
| `HERAUT_OIDC_ALLOWED_SUBJECT` | — | Le `sub` du seul compte autorisé |
| `HERAUT_GOTIFY_CLIENT_COMPAT` | `false` | Autorise l'app Android Gotify (migration) |
| `HERAUT_IMAGE_ALLOWED_NETS` | — | Réseaux privés autorisés pour télécharger les images |
| `HERAUT_VAPID_CONTACT` | `mailto:push@heraut.invalid` | Contact donné aux services Web Push |
| `HERAUT_LOG_LEVEL` | `info` | Niveau de log |

### Administration

Les commandes tournent dans le conteneur, sur la même base :

```sh
podman exec heraut /heraut admin channel create backups --name "Sauvegardes"
podman exec heraut /heraut admin token create backup-nas --channel backups
podman exec heraut /heraut admin channel merge ancien nouveau --dry-run   # fusionner deux salons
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
channels:
  - slug: alertes
    name: Alertes
    category: Infra
    icon: "🚨"
    color: "#e74c3c"
    mode: normal              # normal, silent ou mute
    retention_days: 30
tokens:
  - name: gatus
    kind: discord             # native (par défaut), gotify ou discord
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
  valeur par défaut. Les catégories et tokens déclarés passent en lecture
  seule dans l'application web.
- Les salons déclarés restent modifiables dans l'application, sauf leur
  slug. Un réglage changé dans l'application y reste tant que le fichier
  ne change pas ce réglage : `apply` ne réécrit un champ que si le fichier
  l'a modifié depuis l'application précédente (`= channel …: kept as
  changed in the app` le signale). La position n'est prise du fichier que
  s'il l'écrit ; sinon, l'ordre vient de l'application.
- Seul le hash du secret est dans le fichier ; le secret va à l'outil qui
  envoie. Changer le hash change le secret.
- Les éléments sont reconnus par nom de catégorie, slug de salon et nom de
  token. Un élément existant de même nom est repris, avec son historique.
  Un token l'est aussi par son secret.
- Un élément retiré du fichier redevient modifiable à la main ; avec
  `--prune`, il est supprimé (un salon avec ses messages). Les éléments
  jamais déclarés ne sont pas touchés.
- Les commandes `category delete`, `channel delete`, `token revoke` et
  `token delete` refusent aussi un élément déclaré, sauf avec `--force`
  (pour révoquer en urgence un token qui a fuité, par exemple). Le
  prochain `apply` recrée ce qui est encore déclaré ; un token révoqué
  encore dans le fichier l'arrête, jusqu'à ce qu'il soit supprimé ou
  renommé dans le fichier.
- `apply` est d'abord essayé sur une copie de la base : un fichier en
  erreur ne change rien. `--dry-run` montre les changements sans les
  faire. Relancé sans changement, il ne fait rien.

### Migration depuis Gotify (temporaire)

Ces fonctions servent à passer de Gotify à Héraut sans tout changer d'un
coup. Elles seront retirées une fois la migration terminée.

- **Import** : `heraut import-gotify --db gotify.db [--no-messages] [--dry-run]`.
  Chaque application Gotify devient un salon, avec un token d'envoi **de
  même valeur**, et l'historique suit. La commande est relançable sans
  créer de doublons.
- **Envoi au format Gotify** (`POST /message`) : les scripts existants
  marchent en changeant seulement d'URL.
- **App Android Gotify** : avec `HERAUT_GOTIFY_CLIENT_COMPAT=true`, elle se
  connecte avec un code donné par `heraut admin device pair-gotify`.

Les scripts sont à basculer vers `POST /api/v1/messages` ou
[tools/notify](tools/notify/README.md).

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
- **Réglages de l'app** : la connexion, l'optimisation de batterie, les sons
  par niveau et le désappairage sont accessibles depuis Réglages →
  Notifications.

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
| `cmd/heraut` | Point d'entrée : `serve`, `admin`, `import-gotify`, `healthcheck` |
| `internal/ingest` | Réception des messages (API native, webhook Discord pour les outils tiers, Gotify pour la migration) |
| `internal/delivery`, `internal/transport/*` | File de livraison et transports (Web Push, app Android, et Gotify pour la migration) |
| `internal/store` | SQLite et migrations |
| `internal/api`, `internal/auth` | API du client, OIDC, sessions |
| `web/` | Client Svelte 5 + TypeScript (PWA) |
| `android/` | App Android |
| `tools/notify` | Envoi depuis un script |

## Licence

[MIT](LICENSE)
