# Security policy

*English · [Français](#politique-de-sécurité)*

## Supported versions

Only the latest release gets security fixes. Upgrading is the fix: pull
the new image and restart, the Android app updates itself from your
server.

## Reporting a vulnerability

Please do not open a public issue. Report it privately through GitHub:
**Security → Report a vulnerability** on this repository.

Say what is affected (server, web app, Android app, `heraut-notify`), the
version, how to reproduce it, and what an attacker gains. Héraut is a
personal project kept up on spare time: expect an answer within a few
days, and a fixed release as soon as the fix is ready. You will be
credited in the release notes, unless you prefer not to be.

In scope: anything that lets someone read or send messages without a valid
session or token, reach the server's network through it (image
downloads, buttons), or take over a device. Out of scope: a server exposed
without the setup the [installation guide](docs/en/installing.md) asks
for (HTTPS, `HERAUT_TRUSTED_PROXIES` behind a reverse proxy).

---

# Politique de sécurité

## Versions suivies

Seule la dernière release reçoit les correctifs de sécurité. Mettre à jour
suffit : tirer la nouvelle image et redémarrer, l'app Android se met à jour
seule depuis ton serveur.

## Signaler une faille

Merci de ne pas ouvrir d'issue publique. Signale-la en privé par GitHub :
**Security → Report a vulnerability** sur ce dépôt.

Précise ce qui est touché (serveur, application web, app Android,
`heraut-notify`), la version, comment la reproduire et ce qu'un attaquant
y gagne. Héraut est un projet personnel entretenu sur du temps libre :
compte quelques jours pour une réponse, et une release corrigée dès que le
correctif est prêt. Tu seras cité dans les notes de release, sauf si tu
préfères que non.

Dans le périmètre : tout ce qui permet de lire ou d'envoyer des messages
sans session ni token valide, d'atteindre le réseau du serveur à travers
lui (téléchargement d'images, boutons), ou de prendre la main sur un
appareil. Hors périmètre : un serveur exposé sans la configuration que
demande le [guide d'installation](docs/fr/installing.md) (HTTPS,
`HERAUT_TRUSTED_PROXIES` derrière un reverse proxy).
