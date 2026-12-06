# Using Héraut

*English · [Français](../fr/using-heraut.md)*

Héraut is read in a browser, as an installed application (PWA) or in the
Android app. All three show the same interface.

## Logging in

In a browser, log in with the password, or with your identity provider
(OIDC: Authelia, Authentik, Keycloak, Pocket ID…), depending on what the
server offers. With both, the password comes first, then **Log in with
OIDC** below "or"; the button names the provider ("Log in with
Authelia") when the administrator set `HERAUT_OIDC_NAME`. The session
lasts 90 days, extended each time it is used.

The password is set, or reset when forgotten, on the server; it is typed
in the terminal, never on the command line. Replacing it logs every
browser out:

```sh
heraut admin password           # --clear removes it
```

It can also be changed in **Settings → Devices** (see
[Devices](#devices)).

Choose a long passphrase: the password alone opens a session, without
the provider's second factor. Wrong guesses are limited: 5 per minute
from an address (from an IPv6 /64 block), and after 20 failures in 10
minutes, whatever their addresses, the password login is suspended for
15 minutes. The provider and rescue links still work meanwhile.

If the provider is unavailable and no password is set, the administrator can make a rescue login
link, valid for 5 minutes and only once:

```sh
heraut admin login-link
```

The Android app does not need the provider: pairing is enough (see
[Android app](#android-app)).

## The home page

The home page sums up what needs attention. It is what shows when
Héraut opens (unless a link or a notification opens a channel); on a
phone, the channel list is beneath it, one step back. On a computer, the
**Héraut** logo leads back to it; everywhere, the **Home** row, at the
top of the channel list, leads to it (address `/accueil`): its badges count errors (urgent ones included)
in red, warnings in yellow and quiet channels in blue. It updates live.
Its header repeats the summary: errors, warnings and unread messages.
Five parts:

- **To do**: the messages you put aside for later (see the actions on a
  message, in [Reading messages](#reading-messages)), the latest put aside
  first. It shows only when it is not empty. **Done** removes a message
  from the list.
- **Recent problems**: the urgent, error or warning messages of the last
  24 hours, one per thread, the latest five first (**Show the N
  others** shows the rest). Those whose thread has recovered since, or
  marked as resolved, fold into one line, "2 resolved incidents", which
  unfolds (with how long the outage lasted). **Mark resolved**, on an
  ongoing problem, marks it as resolved by hand: for an alert that never
  sends a recovery. **Reopen** undoes it.
- **Quiet channels**: the channels, or the [threads](#reading-messages)
  of a channel, that have sent nothing for longer than usual ("nothing for
  3 d · usually every day"). A backup report that stops coming shows
  here. **Ignore** stops watching this channel or thread (see
  [The rhythm of a channel](#the-rhythm-of-a-channel)).
- **To read**: the channels that have unread messages (muted channels
  aside), with their last three messages, the latest of each thread. A
  click opens the message; **Mark as read** empties the channel without
  opening it.
- **Latest messages**: the last ten messages received, read or not
  (muted channels aside), with their channel, so that the page still
  shows something when all is well. A click opens the message.

### The rhythm of a channel

Héraut learns the rhythm of a channel and of each of its threads from
their history, once they have sent at least six times. Only regular
series are watched: a channel of alerts, which sends at random, is never
reported, nor is a series made mostly of problems (more than half of its
last messages `urgent`, `error` or `warning`): an error that came back
every hour and stops once fixed is not a silence. A declared rhythm stays
watched. Several messages a few minutes apart count as one run. A
learned interval between 27 and 32 days counts as a calendar month.

A channel turns quiet after its usual interval plus a grace: half the
interval, one day at most (1 h 30 for an hourly rhythm, 36 h for a daily
one, 8 days for a weekly one, a month and a day for a monthly one). A
missed run thus shows within the day.

In a channel's form, the **Silence** setting changes it:

- **Learned rhythm**: the default behaviour; the **grace** can be set
  there, for a job that varies (`6h`, `2d`);
- **Expected every…**: a declared rhythm, in minutes, hours, days, weeks
  or months (`90m`, `12h`, `1d`, `1w`, `1mo`, a calendar month), useful
  for a monthly job, which would take months to be learned. As long as
  nothing has arrived, the delay counts from the declaration (in the app,
  or at the first `apply` that gives it): past the interval plus the
  grace, the home page shows "never received · expected every month".
  Changing the interval starts again from that moment; changing the grace
  does not;
- **Never reported**: what **Ignore** does on the home page. The
  channel's threads are no longer watched either, except those that have
  their own rhythm.

Below the form, **Thread rhythms** lists the threads ignored or set (from
the home page or from the file), with "no message" for a declared thread
that nothing has fed yet; **Learned rhythm** sets them back to default.
The rhythm can also be declared in the file the administrator applies
(`expect_every`, `grace` and `threads`, see the
[installation guide](installing.md#declaring-channels-and-tokens-in-a-file)).

## Reading messages

On the left, the sidebar lists the channels, sorted by category:

- the **badge** gives the number of unread messages. It is grey, orange
  if a warning is among them, red if an error or an urgent message is.
  Only problems still ongoing count, as on the home page: a thread
  recovered since or a problem marked resolved leaves the badge grey. The
  home page's "To read" cards follow the same rule;
- a bell with a "−" marks a channel with silent notifications on this
  device, a crossed-out bell a muted channel (the same icons as for
  threads);
- at the top, the server's version next to **Héraut**. A click on it
  opens the documentation, the release notes of this version and the
  source code. When a newer release is out, a dot marks the version
  until this menu is opened, which then names it first (see
  `HERAUT_UPDATE_CHECK` in [Installing](installing.md#configuration));
- **Search** opens the [search](#searching) (also Ctrl+K);
- **Mark all as read**, in the menu of the **Home** row (right click, or
  long press on a phone), resets all the counters;
- at the bottom, the connection state (a green dot when live; its state
  instead of the server's address when not connected), and the way to
  the **Settings**, which also show the server's version, and in the
  Android app the app's.

A channel's header shows its category and, in red, the number of its
problems still ongoing (as counted on the home page).

An open channel shows its messages, from the oldest to the latest; new
ones arrive live. They are marked as read when you reach the bottom of
the list, with the page visible. Reading a channel on a device also
removes its notifications from the Android app.

A channel that spans several days has a **date rail**, which stands for
its whole history, even what is not loaded yet: each day takes a height
in proportion to its number of messages, with the months (or the days,
over less than three months) and a dot per day.

- On a computer, it replaces the scroll bar, on the right of the channel;
  a cursor shows where you are. On hover, a bubble gives the date and the
  number of messages; a click goes to that moment of the history, and
  with the button held, the channel follows the mouse, as with a scroll
  bar. At the very bottom, it leads back to the latest messages.
- On a phone, a handle shows while scrolling, on the right edge: drag it,
  the channel follows the finger and the dates show.

A message can carry up to three [buttons](sending-messages.md#buttons),
below its content: close the gate, restart a service… Hovering a
button shows what it calls (method and host: "POST ha.lan:8123"). A
button to confirm asks for a second click ("Close the gate?"). During the call, it
spins; when it succeeds, it greys out with the time ("Done at 10:32") and
a message from Héraut, "Done: Close the gate" (in the server's language,
`HERAUT_LANGUAGE`), resolves the message in its thread; when it fails, it
gives the reason ("Failed: HTTP 500") and stays available to try again.
All devices see the result live. A button with ↗ simply opens a link.

Actions on a message, on hover on a computer or by a long press on a
phone:

- **open the link** of the message, if it has one (`click_url`);
- **copy the text**, or **copy the JSON**: the message in the API's
  sending format, to send again as is to test or replay an alert (see
  [Sending messages](sending-messages.md)). Of an `http` button, the
  server gives only the host: its address is to fill in
  (`https://ha.lan/…`). On a computer, both copies are under **⋯**;
- **thread notifications**, on a message that belongs to a thread:
  Default, Silent or Muted, for all devices (see
  [A thread's mode](#a-threads-mode));
- **mark as resolved**, on an urgent, error or warning message: it keeps
  its place and colour, with a "Resolved" label, and the home page files
  it among the resolved incidents. A new alert message of the same thread
  is still an ongoing problem. **Reopen** removes the label;
- **put aside to do**: the message gets the "To do" label and joins the
  list of the same name, at the top of the home page, to deal with it
  later (an alert received away from home). It leaves it through
  **Remove from To do**, a click on the label, **Done** on the home page,
  or on its own when its trouble is over: its thread recovers, it is
  marked as resolved, or its action is done;
- **mark as unread**: this message and the following ones are unread
  again, and the "New" line moves above them. The channel turns read
  again only once left then reopened (or if it is shown on another
  device). Notifications already seen do not come back;
- **delete** the message, after a confirmation.

Each message has its own address, `/c/<channel>/m/<id>`: that is what a
notification opens. The targeted message (notification, home page,
search) flashes for a moment, keeping its colour.

[Linked messages](sending-messages.md#linked-messages), an alert then its
recovery, form a **thread**: the channel shows only the latest one, with
the thread's band at the bottom of its card (or under it), in the
thread's colour.
When the last message announces the resolution, this band gives how
long the outage lasted ("2 earlier messages · recovered after 12 min").
A success that follows no alert (a backup that went well again) shows no
state: there is nothing to resolve.

**See the thread** opens it next to the channel, or full screen on a
phone: all its messages, from the oldest to the latest, including those
no longer loaded in the channel. It updates live, deletions included. The
cross, Esc, **Close** on the same button, or on a computer a click in the
channel (other than on a link or a button) close it: it slides back to
the right, as it came. The thread has its own address,
`/c/<channel>/t/<id>`, and a link to an old message of the thread
(notification, search) opens the thread on that message.

On a phone, swiping right, anywhere on the screen, goes up one level:
from the thread to the channel, from the channel (or the settings) to the
channel list. Swiping left from the list reopens the last channel, or its
thread if it was open, or the home page if that was the last page shown
(or if nothing was open yet): it comes back from the right, over the
list. The screen follows the finger: let go before a third of the width,
without momentum, it springs back. Code blocks and tables that scroll
sideways keep their gesture.

Without a network, Héraut shows the last known copy of the messages and
catches up as soon as the server answers. While the server does not
answer, an amber band at the top of the content says so; **Try again**
reconnects without waiting for the next try. A channel, a thread or the
home page that was not loaded before the network went shows "Not loaded
yet", and fills in when it comes back. The copy is kept 7 days
after the last contact with the server, then erased: a lost or revoked
device does not keep showing the messages.

After a server update, a page already open (tab, app) keeps the old
interface: a "Héraut vX.Y.Z is available" banner then offers to
**Reload**.
The cross hides it until the next version.

## Searching

**Search**, at the top of the sidebar, opens the search; on the
keyboard, **Ctrl+K** (⌘K on a Mac) or **/**. The **Search in the
channel** field, in a channel's header (a magnifying glass on a narrow
screen), opens it narrowed to that channel.

- Type words: each word must be in the message, and counts as the start
  of a word ("back" finds "backup"). Accents and case do not matter.
- The search covers the title, the text, the sender and the text of the
  embeds (titles, descriptions, fields, footer).
- The **filters**, under the field, refine or search without words:
  **Channel** (all channels or one, the open channel at the top of the
  list), **Tone** (error, warning, success, info, no tone) and **Priority**,
  several choices possible, **Sender** (with a search in the list) and
  **Period** (24 hours, 7 or 30 days, or between two dates). Each button
  shows its value; **Clear the filters** resets them all.

Results go from the latest to the oldest, the words found highlighted.
On a computer, the messages found also show in full on the right, as in
their channel: scrolling that side chooses the matching result on the
left, and a click on the left (or the ↑ ↓ arrows) scrolls the right side
to the message. **Enter** or a double click opens the chosen
message, and the **›** arrow on the right of each message opens it in
its channel. On a phone, a tap opens the
result. The message opens in its channel, even an old one: it shows with
its neighbours, and **Latest messages ↓** leads back to the latest ones.
Opening an old message does not mark the channel as read. A message
replaced by a newer one of the same thread opens in that thread.

Esc closes the search.

## Channels and categories

In the settings, what deletes or cuts something (**Delete**, **Revoke**,
in red) or replaces it (**Regenerate**, in orange) asks for a second
click: the button becomes **Confirm**, in the same place, and what it is
about to do shows below. A click elsewhere, or Esc, cancels.

**Settings → Channels**, or straight from the sidebar:

- the **+** of a category (on hover on a computer) creates a channel in
  it;
- a **right click** on a computer, or on a phone a **long press** let go
  without moving, opens the menu of a channel (mark it as read, choose
  its **notifications on this device**, edit it, delete it) or of a
  category (edit it, create a channel in it, delete it); on empty space,
  it offers to create a channel or a category.

Creating or editing a channel opens its form in the Settings (created
from a category, it is already filed there); a category is edited in a
window over the open channel, and a deletion is confirmed there. What is
declared in a file cannot be deleted there: it has to be removed from the
file.

In the Settings, **New channel** and each channel of the list open its
form on a screen of its own; on a phone, **Delete** is at the bottom of
that form.

A channel receives the messages of one or more tokens. Its settings:

| Setting | Role |
|---|---|
| Name | Shown in the sidebar |
| Slug | Identifier in addresses and in the `channel` field of messages: lowercase letters, digits and dashes |
| Icon | A line icon, a logo or an emoji (see below), `#` by default |
| Colour | Colour of the line icon or of `#`, optional: one of the 14 of the palette, which has its version for the light theme, or a colour of your own (the pipette), the same in both themes, with a warning if it reads poorly on one of them |
| Category | Group in the sidebar |
| Default notifications | Mode of the channel on the devices that have not changed it (see [Notifications](#notifications)) |
| Retention | Deletes the messages older than N days, or beyond the N latest. Empty: everything is kept |
| Silence | When the [home page](#the-home-page) reports the channel as quiet, see [The rhythm of a channel](#the-rhythm-of-a-channel) |

Retention runs every hour. Categories are created, edited (name and
optional icon) and deleted (after a confirmation; their channels stay,
without a category) below the channel list. A channel without a category
can sit anywhere among the categories: at the top, between two, or at the
bottom. The order of channels and categories is set in the sidebar, by
dragging them.

The **Icon** field (**Choose an icon** in a channel's form) opens a grid
of common icons, with a field above it. What is typed there narrows the
grid; it also accepts any name of these families, written as in
Homepage, with a preview before choosing:

| Family | Example | Result |
|---|---|---|
| [Material Design Icons](https://pictogrammers.com/library/mdi/) | `mdi-server` | Line icon, in the channel's colour |
| [Simple Icons](https://simpleicons.org/) | `si-proxmox` | A brand's logo, in the channel's colour |
| [selfh.st icons](https://selfh.st/icons/) | `sh-sonarr` | Colour logo |
| [dashboard-icons](https://dashboardicons.com/) | `sonarr` | Colour logo |

The server downloads each icon once, from jsDelivr, and keeps it: your
devices never contact the CDN. An unknown name is refused when saving.
An emoji is still possible, typed in the same field; **No icon** sets `#`
back for a channel, nothing for a category.

To **move a channel**, drag it in the sidebar: onto the lower half of a
category's title, it goes to the end of that category; between two
channels, it goes there. With a mouse, just drag it; on a phone, keep the
finger pressed on it a moment, then drag (let go without moving, it opens
its menu). To take it out of any category, drop it on the upper half of
a category's title (a line above the title: it goes just before it),
among other channels without a category, or on **No category**, which
shows at the bottom of the list during the move.

A **category** moves the same way: drag its title, and it goes, with its
channels, before the category or channel without a category you drop it
on (or last, below the last one). A click on the title, without dragging,
folds the category: the chevron, just after its name, then points right,
and only the open channel and those with unread messages (muted channels
aside) stay visible. The fold is remembered on the device.

Two channels are **merged** on the command line, by the administrator
(`heraut admin channel merge`, see the [installation guide](installing.md#administration)):
the messages of one move into the other, with their date, and its unread
messages stay unread. A channel open on screen during the merge gives way
to the channel that received it.

## Sending tokens

**Settings → Tokens**. A token lets a script send messages (see
[Sending messages](sending-messages.md#the-sending-token)).

- **Type**: Héraut for the API and `heraut-notify`; **Discord webhook** for the
  third-party tools that can write to a Discord webhook (see
  [Third-party tools](sending-messages.md#third-party-tools-the-discord-webhook)).
- **Default channel** and **allowed channels**: where the token may
  write.
- **Maximum rate**: messages per minute.
- **Message defaults**: sender, avatar, priority and tone of the messages
  that give none. The avatar is chosen like a channel's icon (grid, icon
  name, emoji, 1 or 2 letters) or by an image URL: the server downloads it
  at once to show it, and refuses it with the reason if it would not pass
  (private address, SVG, over 5 MB…).

**New token** and each token of the list open its form on a screen of
its own; on a phone, **Regenerate** and **Revoke** are at the bottom of
that form. A token declared in a file shows its settings there without
letting them change.

The secret is shown only once, at creation: copy it right away.

- **Regenerate** gives the token a new secret, if it was lost or leaked.
  The old one is refused from the next request; the name, channels, rate
  and messages do not change. For a Discord webhook token, the **Make it
  a Héraut token** box converts it on the way: it then reaches the whole
  native API, but the webhook's URL no longer works.
- **Revoke** cuts the token at once. A revoked token can then be deleted
  from the list.

## Items managed by file

A channel, a category or a token marked **file** is declared in a file
the administrator applies (`heraut admin apply`, see the
[installation guide](installing.md#declaring-channels-and-tokens-in-a-file)).

- A **channel** is edited in the settings and moved in the sidebar like
  the others, except its slug, which links it to the file. What is
  changed here stays, as long as the file does not change the same
  setting; if it does, the file's value applies. It is deleted only by
  removing it from the file. Its rhythm (**Silence** setting, or
  **Ignore** on the home page) follows the same rule.
- A **category** is moved and changes icon here like the others, except
  its name, which is edited in the file. Its icon and order stay those
  chosen here, as long as the file does not change them.
- A **token** is read-only: it is edited in the file. It can still be
  **revoked** here, in an emergency (a leaked secret): it stays revoked
  until the file gives it a new secret, which turns it back on. Revoked,
  it is deleted only by removing it from the file.

Notification settings per device stay free.

## Message preview

**Settings → Preview** shows a message before sending it: paste the JSON
as a script sends it, and its rendering shows next to it, at each change.
The server checks it as when sending, but nothing is stored or notified.

- **Format**: **Héraut** (`POST /api/v1/messages`) or **Discord
  webhook**. The text stays the same when the format changes: it is
  checked again in the other one, to compare. It is kept in this browser.
- **Sent by**: a token of this format, whose defaults (sender, avatar,
  priority, tone) and channel apply as when sending; a channel the token
  cannot target is flagged. The token sends nothing.
- Under the editor, **Example** fills an empty editor, **Format** re-indents the JSON and
  **Clear** erases it, after a second click on **Confirm** (a click
  elsewhere cancels).

Beside these buttons, a line gives **Valid message**, or the error the
API would return, in the interface's language, with the field at fault
(the last valid rendering stays shown, greyed out). The API itself
answers in English. Above the rendering, on the right, is the token's
channel; under it, the **ignored fields**, which Héraut does not read,
are listed: a typo shows there.

The editor colours the JSON (keys, strings, numbers) and grows with the text down to the bottom of the window, then
scrolls. Resized by hand, it keeps its size.

The preview does not show everything:

- remote images do not show: Héraut downloads them when sending;
- a thread message (`thread_key`) will replace, when sent, the previous
  message of that thread;
- with `tone=auto`, the success tone applies only when sending, if it
  resolves an alert of its thread;
- the Discord webhook's URL parameters (`?tone=`, `?thread=`…) are not
  taken into account.

## Devices

**Settings → Devices** lists the devices that have a session: each
logged-in browser, each paired Android app, with their last activity and
how they receive notifications.

- **Rename** a device, to recognise it in the list.
- **Revoke** a device: its session is closed and it receives nothing
  more, at once. Handy for a lost phone.

That is also where the Android app is downloaded and paired.

When a password is set, the **Password** card at the bottom changes it:
give the current one, then the new one (8 characters at least). The
other browsers are logged out; this one stays, and so does the Android
app, which is paired apart.

## Appearance

**Settings → Appearance** sets the interface of this device, at once and
without changing the others:

- **Theme**: automatic (as the browser, or the phone in the app), dark or
  light;
- **Accent colour**, that of links, buttons and selection: neutral,
  emerald, indigo, violet or fuchsia. Each one has a shade for the dark
  theme and one for the light theme, readable on their background;
- **Language**: automatic (the browser's, or the phone's in the app:
  French if it is in French, English otherwise), English or French. The
  device's push notifications follow this choice;
- **Time**: automatic (the format of the system's region, whatever the
  language), 24 h or 12 h ("2:05 PM");
- **Density**: compact, normal or airy, the space between the messages
  and inside their cards;
- **Text size**, of the whole interface: small, normal or large;
- **Tone colours** (success, info, warning, error and urgent): the tint of
  messages, their "Urgent" and "Resolved" badges, the dots of the home
  page and of the overview, the orange and red unread badges, and the
  search filters. The rest of the interface (buttons, connection state)
  keeps its colours. Each theme has its own: those of the theme shown are
  set (change the **Theme** to set the other's). A colour hard to read on the
  theme's background (contrast under 4.5:1) is flagged.

A preview shows the effect as you go. These choices are kept by the
browser (or the app); **Reset everything** clears them (except the
language and the time).

## Notifications

**Settings → Notifications**.

### Each channel's mode

Each device has, for each channel, a mode that decides its
notifications:

| Mode | Effect |
|---|---|
| Normal | Notifies by the message's priority |
| Silent | Quiet notification, except for urgent messages |
| Muted | No notification, and the unread badge is hidden |

The default mode comes from the channel; you change it here for this
device, or for another device picked in the list. The **bell** in a
channel's header shows this device's mode and changes it too. For example: a
`backups` channel muted on the phone but normal on the computer.

Crossed with the message's [priority](sending-messages.md#priority):

| | `silent` | `normal` | `urgent` |
|---|---|---|---|
| **Normal** | quiet | ordinary | urgent |
| **Silent** | quiet | quiet | urgent |
| **Muted** | nothing | nothing | nothing |

### A thread's mode

A [thread](#reading-messages) can be made **silent** or **muted** on its
own: a backup that fails every night for a known reason no longer wakes
anyone up, without silencing the rest of the channel. The bell among the
actions of a message of the thread (on hover on a computer, by a long
press on a phone, or at the top of the open thread) offers **Default**,
**Silent** or **Muted**.

The setting targets the thread's **coming messages**: those that will
arrive with the same key (`thread_key`, or the one `thread_from` reads,
see [linked messages](sending-messages.md#linked-messages)). That is why
the bell only shows on messages sent with a key: a lone message has no
follow-up to recognise. To silence those messages, set the channel, or
have the script or tool send a key.

This setting applies to **all devices**, and it only calms things down:
the quietest of the channel's mode and the thread's mode applies (a
silent thread in a muted channel stays muted). As for a channel, an
urgent message gets through a silent thread, not a muted one. The
thread's messages still count as unread. The last message of a silent or
muted thread carries a small grey bell next to its time.

The threads set this way are listed in **Settings → Channels**, when
editing the channel (**Thread notifications**), with **Reset to default**
to give them back to its mode.

No notification is shown while Héraut is open on screen on this device:
messages arrive there live.

### In a browser: Web Push

The **Push notifications on this device** card turns on the browser's
notifications.

1. **Turn on notifications**, then accept the browser's request.
2. **Send a test** to check.

Notifications go through the browser's push service (Google for Chrome,
Mozilla for Firefox), encrypted end to end: it sees that a message goes
by, never its content. The **notification content** can be set:

- **Text in the push**: the notification shows even if the network drops
  right after;
- **Signal only**: the push carries nothing, the device fetches the
  message from the server.

The push service keeps notifications for up to 24 h while the browser is
closed. On arrival, the browser asks the server about the message: if it
was read, deleted or handled (action button) in the meantime, on another
device for example, the notification does not show. Without a network,
it shows as it arrived.

A notification already shown closes by itself when its message is read
or handled elsewhere (the phone, another browser): the server then sends
the browser a short push that closes it. It also closes notifications
that arrived late and could not be checked.

**Pause** stops this browser's notifications without losing the
subscription.

On an iPhone, push works only once Héraut is installed on the home
screen (see below).

### Installing the web app (PWA)

Héraut installs as an application, with its icon and its window:

- **Chrome, Edge** (computer or Android): menu → *Install Héraut*, or
  *Add to home screen*;
- **Safari on iPhone**: Share → *Add to Home Screen*.

## Android app

The Android app shows Héraut full screen and receives notifications
through its own connection to the server, without Google services, even
with the phone asleep. It follows the phone's language (English or
French).

### Installation

1. On the phone, in a browser: **Settings → Devices → Download the
   app**, then allow installing from the browser.
2. On the same page, give the phone a name, then **Generate a code**.
3. **Open in the app** fills in the server's address and the code; the
   app shows the server and asks you to confirm before pairing the phone
   (only an https address is accepted). From another device, type them by hand in the app.
   The code works only once and expires after 10 minutes.
4. Accept notifications, then **turning off battery optimization**:
   without it, Android cuts the connection when asleep and notifications
   arrive late.

The app then opens the messages directly. Pairing stands for logging in:
the app never goes through the identity provider.

### Day to day

- A notification opens the message in the app.
- The [buttons](sending-messages.md#buttons) of a message are on its
  notification: a tap runs the action without opening the app (on a
  locked phone, Android 12 and later ask to unlock first), and the
  notification goes away once done. A failure shows a notification with
  the reason, which opens the message to try again. A button to confirm
  opens the message, where you confirm.
- **Mark as read**, on the notification, marks the channel as read up to
  this message: its notification and the older ones of the same channel
  go away, on all devices. Android shows only three buttons: this one
  shows only if the message has two at most.
- Links in messages open in the browser.
- The per-channel settings of **Settings → Notifications** apply to this
  phone.
- A permanent "Connection to the server" notification is required by
  Android to keep the connection open. You can hide it in the app's
  notification settings without losing anything.

### App settings

In the app, **Settings → Notifications** starts with its notifications:

- **Sounds, vibrations and permission** opens the Android settings of the
  app's notifications directly. Android files them in three categories,
  *Urgent*, *Normal* and *Silent*, whose sound, vibration and display you
  choose;
- a warning if notifications are turned off in Android, or if **battery
  optimization** is still on, with a button to turn it off.

The **Settings → App** tab, which exists only in the app, shows:

- the **connection state** to the server, the device's name, the server's
  address and version;
- the app's **version** and the state of updates, with **Check for an
  update** to check right away;
- **Android settings of the app** (permissions, storage…);
- **Disconnect this phone**, after a confirmation: it is also revoked on
  the server, and the app goes back to the pairing screen.

### Updates

The app updates itself, from your server. The first update asks for a
confirmation; the next ones install with nothing to do on Android 12 and
later.

### If the device is revoked

Revoked from **Settings → Devices**, the phone is warned by a
notification, and the app goes back to the pairing screen. A new code is
enough to reconnect it. Only a refusal from Héraut itself does this: a
401 or 403 from a proxy or an authentication gate in front of it is
treated as a passing outage, and the app keeps trying.
