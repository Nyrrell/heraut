# Installer et administrer Héraut

*[English](../en/installing.md) · Français*

Cette page s'adresse à qui fait tourner le serveur : le déployer, le
configurer, et gérer salons et tokens en ligne de commande ou depuis un
fichier. L'utilisation de l'application est décrite dans
[Utiliser Héraut](using-heraut.md).

## Déploiement

Héraut sert du HTTP simple et a besoin de HTTPS devant lui (Web Push, le
cookie de connexion et la PWA l'exigent) : un reverse proxy (Caddy,
Traefik…), `tailscale serve`, ou un tunnel. `http://localhost` suffit pour
un essai rapide. Chaque release publie l'image
`ghcr.io/nyrrell/heraut` (`:vX.Y.Z` et `:latest`, linux/amd64). Pour
l'essayer :

<details open>
<summary>Docker</summary>

```sh
docker run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
docker exec heraut /heraut admin login-link   # ouvre une première session
```

</details>
<details>
<summary>Podman</summary>

```sh
podman run -d --name heraut -p 127.0.0.1:8080:8080 \
  -v heraut-data:/data \
  -e HERAUT_PUBLIC_URL=https://heraut.example.org \
  ghcr.io/nyrrell/heraut:latest
podman exec heraut /heraut admin login-link   # ouvre une première session
```

</details>

Pour te connecter depuis n'importe quel navigateur, définis un mot de
passe (`admin password`, saisi dans le terminal) ou ajoute un client
OIDC ; sans l'un ni l'autre, seuls les liens de secours
(`admin login-link`) ouvrent une session. Les exemples de [deploy/](../../deploy/) décrivent
une installation complète :

| Fichier | Rôle |
|---|---|
| [deploy/docker/compose.yaml](../../deploy/docker/compose.yaml) | Docker Compose (ou `podman compose`), avec le même durcissement ; le secret OIDC va dans un fichier `.env` |
| [deploy/quadlet/heraut.container](../../deploy/quadlet/heraut.container) | Quadlet Podman rootless, durci (racine en lecture seule, aucune capability) |
| [deploy/caddy/Caddyfile.example](../../deploy/caddy/Caddyfile.example) | Site Caddy : SSE sans tampon, tokens retirés des logs |
| [deploy/authelia/client-oidc.example.yml](../../deploy/authelia/client-oidc.example.yml) | Client OIDC, dans la syntaxe d'Authelia : client confidentiel, PKCE (S256), URI de redirection `https://<hôte>/api/v1/auth/callback`, scopes `openid` et `profile` ; pareil pour tout autre fournisseur |

```sh
make image     # construit localhost/heraut:latest depuis les sources
```

Les données (base SQLite, cache d'images, clés) vont dans `HERAUT_DATA_DIR`
(`/data` dans le conteneur), à inclure dans les sauvegardes. Le serveur
tourne en utilisateur non root (UID 65532) : un dossier de l'hôte monté
sur `/data` doit lui appartenir (`chown 65532:65532`), sauf avec le
Quadlet, dont le `UserNS=keep-id` le fait correspondre à l'utilisateur de
l'hôte.

## Mettre à jour

Les versions sont encore en `0.x` : lis les
[notes de version](https://github.com/Nyrrell/heraut/releases) avant une
mise à jour. Récupère la nouvelle image et redémarre le conteneur : les
migrations de la base s'appliquent au démarrage. L'app Android se met à
jour seule à partir de l'APK servi par Héraut.

## Configuration

Tout passe par des variables d'environnement :

| Variable | Défaut | Rôle |
|---|---|---|
| `HERAUT_PUBLIC_URL` | — | URL publique (obligatoire), en `https://` ; `http://` seulement pour `localhost` |
| `HERAUT_LISTEN` | `:8080` | Adresse d'écoute |
| `HERAUT_DATA_DIR` | `/data` | Dossier des données |
| `HERAUT_TRUSTED_PROXIES` | — | Réseaux dont on accepte `X-Forwarded-For` : **obligatoire derrière un reverse proxy** (son adresse ou son réseau), sinon tous les clients partagent une seule limite de tentatives de connexion, que n'importe qui peut épuiser |
| `HERAUT_OIDC_ISSUER`, `HERAUT_OIDC_CLIENT_ID`, `HERAUT_OIDC_CLIENT_SECRET` | — | Client OIDC |
| `HERAUT_OIDC_ALLOWED_SUBJECT` | — | Le `sub` du seul compte autorisé (une mauvaise valeur est refusée, et le `sub` reçu est écrit dans les logs) |
| `HERAUT_OIDC_NAME` | — | Nom du fournisseur sur le bouton de connexion (« Se connecter avec Authelia ») ; absent : « Se connecter » |
| `HERAUT_IMAGE_ALLOWED_NETS` | — | Réseaux privés autorisés pour télécharger les images |
| `HERAUT_MEDIA_MAX_SIZE` | `2G` | Espace disque des images téléchargées (`500M`, `10G`… ; `0` : sans limite) ; au-delà, les nouvelles images sont indisponibles |
| `HERAUT_ACTION_HOSTS` | — | Hôtes que les [boutons des messages](sending-messages.md#boutons) peuvent appeler (`ha.lan:8123,nas.lan`) ; vide : boutons http désactivés |
| `HERAUT_VAPID_CONTACT` | `mailto:push@heraut.invalid` | Contact donné aux services Web Push |
| `HERAUT_LANGUAGE` | `en` | Langue des textes que Héraut enregistre lui-même (`en` ou `fr`) : le « Fait : … » d'un bouton, la raison d'un échec, le nom par défaut d'un nouveau navigateur. L'interface, les pages de connexion et les notifications suivent la langue de chaque navigateur ou téléphone |
| `HERAUT_UPDATE_CHECK` | `true` | Une fois par jour, demander à GitHub si une version plus récente est sortie (une requête à `api.github.com`, rien d'autre n'est envoyé) ; un point sur la version, dans la barre latérale, la signale. Sans accès à Internet, la vérification échoue sans bruit (journal `debug`) et ne change rien. `false` : aucune requête |
| `HERAUT_LOG_LEVEL` | `info` | Niveau de log |

## Administration

Les commandes tournent dans le conteneur, sur la même base (avec Docker,
`docker exec` à la place de `podman exec`) :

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

## Déclarer salons et tokens dans un fichier

Pour gérer salons et tokens depuis un dépôt (Ansible, sops…), décris-les
dans un fichier YAML et applique-le :

```yaml
categories:
  - name: Infra
    icon: mdi-server          # un emoji, ou une icône : mdi-…, si-…, sh-… (docs/fr/using-heraut.md)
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
  salon](using-heraut.md#le-rythme-dun-salon)) : un intervalle,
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
