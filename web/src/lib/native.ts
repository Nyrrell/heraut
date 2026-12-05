// The Android app shows this client in a WebView and adds a bridge object,
// window.HerautApp, before the page loads. In the app, notifications come
// from the app itself (its own connection): no Web Push, no presence.

interface Bridge {
  // Opens the app's own screen (pairing; for apps before v0.6.1, also the
  // connection state, battery, sounds and unpairing).
  openSettings(): void;
  // Asks the app for a new session cookie, then reloads the page.
  relogin(): void;
  // Since v0.6.1 of the app (missing before): its state as JSON (AppInfo),
  // and its settings, shown in the web settings instead of its own screen.
  appInfo?(): string;
  openNotificationSettings?(): void;
  requestBatteryExemption?(): void;
  openAppSettings?(): void;
  checkUpdate?(): void;
  unpair?(): void;
  // Since the redesign: the theme the page shows (auto, dark or light),
  // so that the app colours its system bars to match.
  setTheme?(theme: string): void;
}

export interface AppInfo {
  version_name: string;
  version_code: number;
  device_name: string;
  server: string;
  connection: "connecting" | "connected" | "waiting" | "revoked" | "stopped";
  connection_detail: string;
  battery_exempt: boolean;
  notifications_enabled: boolean;
  // Where the last update check stands ("" before the first).
  update: "" | "checking" | "up_to_date" | "installing" | "needs_permission" | "no_apk" | "error";
  latest_version_name?: string;
  latest_version_code?: number;
}

declare global {
  interface Window {
    HerautApp?: Bridge;
    // Called by the app when a notification is tapped while it is open.
    herautNavigate?: (path: string) => void;
  }
}

export const bridge: Bridge | undefined = typeof window === "undefined" ? undefined : window.HerautApp;
export const inApp = bridge !== undefined;

// The app's version, from its user agent ("… HerautApp/v0.6.1"); "" in a browser.
export const appVersion = inApp ? (/HerautApp\/(\S+)/.exec(navigator.userAgent)?.[1] ?? "") : "";

// The app's own settings are in the web client (app v0.6.1 and later).
export const appSettings = typeof bridge?.appInfo === "function";

// appInfo reads the app's state; null outside the app or if it fails.
export function appInfo(): AppInfo | null {
  try {
    return bridge?.appInfo ? (JSON.parse(bridge.appInfo()) as AppInfo) : null;
  } catch {
    return null;
  }
}
