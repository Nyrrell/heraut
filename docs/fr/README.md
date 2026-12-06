# Documentation d'Héraut

*[English](../en/README.md) · Français*

Héraut reçoit les messages de tes scripts et services, les range dans des
salons et te notifie sur tes appareils. Pour le voir avant de
l'installer, ouvre la [démo en ligne](https://heraut-demo.pages.dev) : des données fictives, dans
le navigateur.

| Page | Contenu |
|---|---|
| [Installer et administrer](installing.md) | Déploiement, mise à jour, variables d'environnement, commandes `heraut admin`, déclarer salons et tokens dans un fichier |
| [Envoyer des messages](sending-messages.md) | Tokens, API `POST /api/v1/messages`, tous les champs, messages liés, boutons (exemple Home Assistant), réponses et erreurs, outil `heraut-notify`, outils tiers par webhook Discord |
| [Formater un message](formatting.md) | Markdown, embeds, couleurs, images, dates, tonalité, expéditeur et avatar |
| [Venir d'un autre outil](migrating.md) | Appels ntfy, Gotify, Pushover, Apprise, shoutrrr et webhook Discord, et leur équivalent Héraut |
| [Utiliser Héraut](using-heraut.md) | L'accueil (salons silencieux, problèmes, non-lus), lire et rechercher les messages, salons et catégories, tokens, aperçu d'un message, appareils, apparence, notifications, PWA et app Android |

## En bref

1. Crée un salon et un token d'envoi (Réglages → Salons, puis Réglages →
   Tokens).
2. Envoie un message :

   ```sh
   curl -H "Authorization: Bearer $HERAUT_TOKEN" \
        -H "Content-Type: application/json" \
        -d '{"title": "Sauvegarde terminée", "content": "Durée : **3 min**", "tone": "success"}' \
        https://heraut.example.org/api/v1/messages
   ```

3. Lis-le dans l'application web ou dans l'app Android, et reçois-en la
   notification.
