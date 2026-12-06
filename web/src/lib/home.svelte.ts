// The home page's data, shared by the page and the phone's summary card:
// loaded once the app is ready, then again after the events that change
// it (debounced), and every few minutes (a channel goes quiet with time).

import { api } from "./api";
import type { HomeData } from "./types";

const DEBOUNCE = 2000;
const PERIOD = 5 * 60_000;

class HomeState {
  data = $state<HomeData | null>(null);
  // The last load failed (no network, most likely).
  failed = $state(false);
  #timer: ReturnType<typeof setTimeout> | undefined;
  #period: ReturnType<typeof setInterval> | undefined;

  start(): void {
    this.refresh(0);
    clearInterval(this.#period);
    this.#period = setInterval(() => this.refresh(0), PERIOD);
  }

  refresh(delay = DEBOUNCE): void {
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => void this.#load(), delay);
  }

  async #load(): Promise<void> {
    try {
      this.data = await api.home();
      this.failed = false;
    } catch {
      this.failed = true;
      // Kept as it was; the next event or period tries again.
    }
  }
}

export const home = new HomeState();

// The events that change what the home page shows.
export const HOME_EVENTS = new Set([
  "message.created",
  "message.deleted",
  "message.resolved",
  "message.todo",
  "channel.read",
  "channel.pruned",
  "channel.deleted",
  "channel.created",
  "channel.updated",
]);
