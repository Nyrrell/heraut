# heraut-notify

*[English](README.md) · Français*

Envoyer un message à Héraut depuis un script. Deux versions, mêmes options :

- `heraut-notify` : bash et curl ;
- `heraut_notify.py` : Python 3, bibliothèque standard seulement (aussi importable :
  `heraut_notify.send(title=..., message=...)`).

## Installation

```sh
install -m 755 tools/heraut-notify/heraut-notify ~/.local/bin/heraut-notify
mkdir -p ~/.config/heraut
install -m 600 /dev/null ~/.config/heraut/heraut-notify.conf
$EDITOR ~/.config/heraut/heraut-notify.conf
```

Chaque release du dépôt porte `heraut-notify` et `heraut_notify.py` ; ce lien prend
toujours la dernière :

```sh
curl -fLo ~/.local/bin/heraut-notify https://github.com/Nyrrell/heraut/releases/latest/download/heraut-notify
chmod 755 ~/.local/bin/heraut-notify
```

```sh
# ~/.config/heraut/heraut-notify.conf (mode 600 obligatoire)
HERAUT_URL=https://heraut.example.org
HERAUT_TOKEN=nt_xxxxxxxx_...   # heraut admin token create <nom> --channel <salon>
```

Les variables d'environnement `HERAUT_URL` et `HERAUT_TOKEN` passent avant le
fichier. Le token n'apparaît jamais sur la ligne de commande de curl.

## Exemples

```sh
heraut-notify "Sauvegarde terminée"
heraut-notify -c backups -p silent -t "Sauvegarde NAS" -d "Terminée en **3 min**" \
       --color green --field "Taille=12 Go" --field "Durée=3m" --url https://nas.lan
journalctl -u restic --since today | tail -20 | heraut-notify -c backups -t "Log restic" -m -
heraut_notify.py --channel alerts --priority urgent --title "Disque plein" \
          --description "/srv à 97 %" --field "Hôte=nas:inline"
```

`--tone success|info|warning|error` teinte le message (bordure et fond),
comme un message urgent ; `--tone auto` donne `success` au message qui
résout l'alerte de son `--thread`, `--tone none` n'en met aucune (pas même
celle par défaut du token). `--sender NOM --avatar 💾` affiche un expéditeur avec
son avatar (emoji, une ou deux lettres, URL d'image ou nom d'icône comme
`mdi-backup-restore`) : pratique pour
distinguer deux tâches qui écrivent dans le même salon. `--thread CLÉ` lie
le message aux précédents de même clé dans le salon : une alerte, puis son
retour à la normale, qui la remplace avec sa notification. `--action "LIBELLÉ=URL"` ajoute un bouton qui fait appeler l'URL
(POST) par le serveur Héraut, `--confirm-action` le même avec
confirmation, `--link` un bouton qui ouvre un lien ; trois au plus (voir
[Boutons](../../docs/fr/sending-messages.md#boutons)). `heraut-notify --help`
liste toutes les options. Une des options `--description`,
`--color`, `--field`, `--image`, `--thumbnail`, `--author`, `--footer` ou
`--timestamp` produit un message riche (embed).

Réseau : 3 nouvelles tentatives (5 s, 15 s, 40 s) si le serveur est
injoignable, en erreur 5xx ou limité (429). Pas de nouvelle tentative pour
une erreur du message (4xx).

Code de sortie : 0 envoyé, 1 non envoyé, 2 erreur d'option ou de
configuration. Par défaut, `sent (id N)` est affiché ; `-q` pour un cron
silencieux.

Tests : `make tools-test`.
