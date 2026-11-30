# Documentation d'Héraut

*[English](README.md) · Français*

Héraut reçoit les messages de tes scripts et services, les range dans des
salons et te notifie sur tes appareils.

| Page | Contenu |
|---|---|
| [Envoyer des messages](sending-messages.fr.md) | Tokens, API `POST /api/v1/messages`, tous les champs, messages liés, boutons (exemple Home Assistant), réponses et erreurs, outil `notify`, outils tiers par webhook Discord |
| [Formater un message](formatting.fr.md) | Markdown, embeds, couleurs, images, dates, tonalité, expéditeur et avatar |
| [Utiliser Héraut](using-heraut.fr.md) | L'accueil (salons silencieux, problèmes, non-lus), lire et rechercher les messages, salons et catégories, tokens, aperçu d'un message, appareils, apparence, notifications, PWA et app Android |

L'installation et la configuration du serveur sont décrites dans le
[README du dépôt](../README.fr.md).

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
