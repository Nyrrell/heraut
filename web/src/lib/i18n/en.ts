// English, the reference text of the interface. Keys are grouped by
// screen; fr.ts must have the same keys (TypeScript checks it). A value is
// a text, with {name} for its parameters, or the two forms of a plural
// ({count} picks one).

export type Message = string | { one: string; other: string };

export const en = {
  // Settings: the frame and its tabs.
  "settings.title": "Settings",
  "settings.back": "Back to channels",
  "settings.tab.channels": "Channels",
  "settings.tab.tokens": "Tokens",
  "settings.tab.preview": "Preview",
  "settings.tab.devices": "Devices",
  "settings.tab.notifications": "Notifications",
  "settings.tab.appearance": "Appearance",
  "settings.tab.app": "App",
  "settings.version.server": "Server {version}",
  "settings.version.server.title": "Server version",
  "settings.version.app": "App {version}",
  "settings.version.app.title": "Android app version",
  "settings.sections": "Settings sections",

  // Settings → Appearance.
  "appearance.title": "Appearance",
  "appearance.hint": "Specific to this device, applied at once.",
  "appearance.language": "Language",
  "appearance.language.auto": "Automatic",
  "appearance.language.autoHint.browser": "Automatic: the browser's language (here, {language}).",
  "appearance.language.autoHint.phone": "Automatic: the phone's language (here, {language}).",
  "appearance.language.name.en": "English",
  "appearance.language.name.fr": "French",
  "appearance.clock": "Time",
  "appearance.clock.autoHint.browser": "Automatic: as the browser (here, {clock}).",
  "appearance.clock.autoHint.phone": "Automatic: as the phone (here, {clock}).",
  "appearance.tinted": "Tinted messages",
  "appearance.tinted.flush": "Joined",
  "appearance.tinted.spaced": "Spaced",
  "appearance.tinted.cards": "Cards",
  "appearance.tinted.hint": "How coloured messages follow each other.",
  "appearance.density": "Density",
  "appearance.density.compact": "Compact",
  "appearance.density.normal": "Normal",
  "appearance.density.airy": "Airy",
  "appearance.density.hint": "The space around the text of each message.",
  "appearance.text": "Text size",
  "appearance.text.small": "Small",
  "appearance.text.normal": "Normal",
  "appearance.text.large": "Large",
  "appearance.text.hint": "The whole interface.",
  "appearance.tones": "Tone colours",
  "appearance.tones.default": "Default",
  "appearance.tones.hint":
    "Messages, dots of the home page and of the overview, search filters, unread badges. The rest of the interface keeps its colours.",
  "appearance.tone.success": "Success",
  "appearance.tone.info": "Info",
  "appearance.tone.warning": "Warning",
  "appearance.tone.error": "Error and urgent",
  "appearance.preview": "Preview",
  "appearance.reset": "Reset everything",
  "appearance.sample.temperature.title": "Living room temperature",
  "appearance.sample.disk.title": "Disk /data at 91%",
  "appearance.sample.disk.content": "Alert threshold: 90%",
  "appearance.sample.down.title": "api.lan unreachable",
  "appearance.sample.down.content": "Timed out after 10 s",
  "appearance.sample.recovered.title": "api.lan recovered",
  "appearance.sample.recovered.content": "Recovered after 17 min",
  "appearance.sample.started.title": "NAS backup",
  "appearance.sample.started.content": "Started, 412 GB to process",

  // Dates and durations (lib/format).
  "date.today": "Today",
  "date.yesterday": "Yesterday",
  "date.yesterdayAt": "yesterday at {time}",
  "date.dayAt": "{day} at {time}",
  "duration.underMinute": "less than a minute",
  "duration.minutes": "{m} min",
  "duration.hours": "{h} h {m}",
  "duration.daysHours": "{d} d {h} h",
  "duration.days": "{d} d",

  // Push notifications (service worker).
  "push.newMessage": "New message",
  "push.recoveredAfter": "Recovered after {duration}",
  "push.alreadyRead": "Already read",
} satisfies Record<string, Message>;

export type Key = keyof typeof en;
