<p align="center">
  <img src="web/icons/icon.svg" alt="" width="96" height="96">
</p>

<h1 align="center">Héraut</h1>

<p align="center"><a href="README.md">English</a> · Français</p>

Système de notifications personnel auto-hébergé. Les scripts et services
envoient des messages dans des **salons** thématiques ; on les lit dans
l'application web (PWA) ou dans l'app Android, avec des notifications sur
chaque appareil. L'interface existe en anglais et en français.

**À essayer** : la [démo en ligne](https://heraut-demo.pages.dev) tourne dans le navigateur, sur
un homelab fictif dont les notifications arrivent en direct. Rien à
installer, rien n'est enregistré.

<p align="center">
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/fr/screenshots/home-light.png"><img src="docs/fr/screenshots/home-dark.png" alt="Accueil : à traiter, problèmes récents, salons silencieux, non-lus" width="100%"></picture>
</p>
<p align="center">
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/fr/screenshots/channel-light.png"><img src="docs/fr/screenshots/channel-dark.png" alt="Un salon : une alerte et son rétablissement réunis en un fil, un avertissement, une erreur" width="75%"></picture>
  <picture><source media="(prefers-color-scheme: light)" srcset="docs/fr/screenshots/mobile-light.png"><img src="docs/fr/screenshots/mobile-dark.png" alt="Téléphone : un salon Home Assistant" width="21.6%"></picture>
</p>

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
- **Un seul binaire Go** avec le client Svelte embarqué, SQLite, image
  distroless, déployée avec Docker Compose ou en Quadlet Podman rootless.
- **Connexion** par mot de passe, ou déléguée à un fournisseur OIDC
  (Authelia, Authentik, Keycloak, Pocket ID…), avec liens de connexion de
  secours en ligne de commande.

Héraut est mono-utilisateur, par choix : pas de comptes, pas de chat.

## Pourquoi Héraut

Des services comme ntfy ou Gotify poussent un message vers un téléphone,
et s'arrêtent là. Héraut le fait aussi, mais garde les messages pour
qu'on puisse les relire et s'y retrouver : des salons avec leurs
non-lus, une alerte et son rétablissement réunis en un fil, une
recherche plein texte dans tout l'historique, et un accueil qui sert de
tableau de bord : ce qui est à traiter, ce qui a mal tourné aujourd'hui,
quelle tâche ne donne plus de nouvelles.

Beaucoup envoient leurs alertes sur un serveur Discord, pour ses salons,
ses embeds et son historique : on suit mieux qu'avec une simple
notification. Mais c'est un service tiers : les alertes, avec les noms
et adresses de tes machines, vivent sur ses serveurs et sous ses règles,
et une messagerie ne sait pas qu'une alerte est résolue. Héraut garde ce
confort chez toi, et accepte le même format : un outil qui écrit déjà à
Discord n'a qu'à changer d'URL.

## Démarrage rapide

Héraut sert du HTTP simple et a besoin de HTTPS devant lui (Web Push, le
cookie de connexion et la PWA l'exigent) : un reverse proxy (Caddy,
Traefik…), `tailscale serve`, ou un tunnel. `http://localhost` suffit pour
un essai rapide. Chaque release publie l'image
`ghcr.io/nyrrell/heraut` :

**Podman**

```sh
podman run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
podman exec heraut /heraut admin login-link   # ouvre une première session
podman exec heraut /heraut admin channel create sauvegardes --name "Sauvegardes"
podman exec heraut /heraut admin token create sauvegarde-nas --channel sauvegardes
```

**Docker**

```sh
docker run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
docker exec heraut /heraut admin login-link   # ouvre une première session
docker exec heraut /heraut admin channel create sauvegardes --name "Sauvegardes"
docker exec heraut /heraut admin token create sauvegarde-nas --channel sauvegardes
```

Puis envoie un message avec le token :

```sh
curl -H "Authorization: Bearer $HERAUT_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"title": "Sauvegarde terminée", "content": "Durée : **3 min**",
          "tone": "success", "priority": "silent"}' \
     https://heraut.example.org/api/v1/messages
```

ou avec l'outil [heraut-notify](tools/heraut-notify/README.fr.md) (bash + curl, ou
Python sans dépendance) :

```sh
heraut-notify -c sauvegardes -t "Sauvegarde NAS" -d "Terminée en **3 min**" \
       --tone success --field "Taille=12 Go" --field "Durée=3m"
```

Sonarr, Diun, Gatus, Uptime Kuma, Home Assistant, shoutrrr… se branchent
par un [webhook compatible Discord](docs/fr/sending-messages.md#outils-tiers--le-webhook-discord). L'app Android s'installe depuis
**Réglages → Appareils**, dans l'application web.

Pour une installation durable, le [guide d'installation](docs/fr/installing.md)
donne un fichier Docker Compose et un Quadlet Podman.

## Documentation

Aussi lisible en site : **[nyrrell.github.io/heraut/fr](https://nyrrell.github.io/heraut/fr/)**.

| Page | Contenu |
|---|---|
| [Installer et administrer](docs/fr/installing.md) | Reverse proxy, Docker Compose, Quadlet Podman, OIDC, variables d'environnement, commandes `heraut admin`, déclarer salons et tokens dans un fichier |
| [Envoyer des messages](docs/fr/sending-messages.md) | L'API et ses champs, messages liés, boutons, outil `heraut-notify`, outils tiers par webhook Discord |
| [Formater un message](docs/fr/formatting.md) | Markdown, embeds, couleurs, images, dates, tonalité, expéditeur et avatar |
| [Venir d'un autre outil](docs/fr/migrating.md) | Depuis ntfy, Gotify, Pushover, Apprise, shoutrrr ou un webhook Discord |
| [Utiliser Héraut](docs/fr/using-heraut.md) | Accueil, lecture et recherche, salons, tokens, appareils, notifications, PWA et app Android |

## Développement

Sous Linux, avec Podman (rootless de préférence). Ni Go ni Node ne sont
nécessaires sur la machine : chaque commande tourne dans un conteneur.

```sh
make dev        # serveur sur :8080 (données dans ./data) + Vite sur :5173
make dev-admin ARGS='login-link'
make check      # gofmt, go vet, tests Go, svelte-check, tests web et outils
make build      # binaire dans bin/heraut
make docs-serve # site de la doc sur :8000 (make docs : construction stricte)
make web-demo   # la démo en ligne dans web/dist-demo (web/src/mock)
make screenshots # les captures de la doc, depuis la démo (docs/*/screenshots)
```

- **Docker** marche aussi : `make CONTAINER=docker check`. Un Docker
  rootful laisse à root les fichiers qu'il écrit dans le dépôt (`bin/`,
  `web/node_modules`, `web/dist`) ; un Docker rootless, non.
- **macOS et Windows** : `make check` et `make docs` marchent avec
  `podman machine` ou Docker Desktop, mais pas `make dev` : le binaire
  construit est un binaire Linux, et Vite s'appuie sur le réseau de
  l'hôte.
- `make tools-test` demande bash, curl et python3 sur la machine.

Organisation du code :

| Dossier | Contenu |
|---|---|
| `cmd/heraut` | Point d'entrée : `serve`, `admin`, `healthcheck`, `version` |
| `internal/ingest` | Réception des messages (API native, webhook Discord pour les outils tiers) |
| `internal/delivery`, `internal/transport/*` | File de livraison et transports (Web Push, app Android) |
| `internal/store` | SQLite et migrations |
| `internal/api`, `internal/auth` | API du client, OIDC, sessions |
| `internal/lang` | Langue des textes écrits par le serveur (`HERAUT_LANGUAGE`, langue du navigateur) |
| `web/` | Client Svelte 5 + TypeScript (PWA) ; `web/src/mock`, le serveur simulé de la démo en ligne |
| `android/` | App Android |
| `tools/heraut-notify` | Envoi depuis un script |
| `docs/`, `mkdocs.yml`, `site-docs/` | Documentation, et son site sur GitHub Pages |

Les releases sont construites et signées par GitHub Actions à chaque tag
`v*` ([.github/workflows/release.yml](.github/workflows/release.yml)) :
l'image, l'APK Android, ainsi que `heraut-notify` et `heraut_notify.py`, pour qu'un
déploiement récupère l'outil à la version du serveur ; la démo en ligne
part en même temps sur Cloudflare Pages. Les cibles
`make android-*` servent aux essais en local et à la gestion de la clé de
signature : voir les commentaires du [Makefile](Makefile).

## Licence

[MIT](LICENSE). Le client web embarque deux polices sous
[SIL Open Font License 1.1](https://openfontlicense.org) : Schibsted
Grotesk et JetBrains Mono.
