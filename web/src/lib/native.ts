// The Android app shows this client in a WebView and adds a bridge object,
// window.HerautApp, before the page loads. In the app, notifications come
// from the app itself (its own connection): no Web Push, no presence.

interface Bridge {
  // Opens the app's own screen: connection state, battery, notification
  // sounds, unpairing.
  openSettings(): void;
  // Asks the app for a new session cookie, then reloads the page.
  relogin(): void;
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
