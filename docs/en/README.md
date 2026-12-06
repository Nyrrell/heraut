# Héraut documentation

*English · [Français](../fr/README.md)*

Héraut receives the messages of your scripts and services, files them in
channels and notifies you on your devices. To see it before installing,
open the [online demo](https://heraut-demo.pages.dev): made-up data, in the browser.

| Page | Content |
|---|---|
| [Installing and administering](installing.md) | Deployment, upgrading, environment variables, `heraut admin` commands, declaring channels and tokens in a file |
| [Sending messages](sending-messages.md) | Tokens, the `POST /api/v1/messages` API, every field, linked messages, buttons (Home Assistant example), answers and errors, the `heraut-notify` tool, third-party tools through the Discord webhook |
| [Formatting a message](formatting.md) | Markdown, embeds, colours, images, dates, tone, sender and avatar |
| [Coming from another tool](migrating.md) | ntfy, Gotify, Pushover, Apprise, shoutrrr and Discord webhook calls, and their Héraut equivalent |
| [Using Héraut](using-heraut.md) | The home page (quiet channels, problems, unread), reading and searching messages, channels and categories, tokens, message preview, devices, appearance, notifications, PWA and Android app |

## In short

1. Create a channel and a sending token (Settings → Channels, then
   Settings → Tokens).
2. Send a message:

   ```sh
   curl -H "Authorization: Bearer $HERAUT_TOKEN" \
        -H "Content-Type: application/json" \
        -d '{"title": "Backup done", "content": "Duration: **3 min**", "tone": "success"}' \
        https://heraut.example.org/api/v1/messages
   ```

3. Read it in the web app or in the Android app, and get its
   notification.
