// The application: state, session, real-time stream and navigation.

import { api, errorText, Unauthorized } from "./api";
import * as model from "./model";
import { channelPath, parseRoute, settingsPath, type Route, type SettingsTab } from "./router";
import { EVENT_TYPES, type ChannelState, type HerautEvent } from "./types";

export type Phase = "loading" | "login" | "ready" | "error";
export type Link = "connecting" | "live" | "offline";

const PAGE = 50;
const RETRY_MS = 5000;

class App {
  state = $state(model.emptyState());
  phase = $state<Phase>("loading");
  error = $state("");
  link = $state<Link>("connecting");
  route = $state<Route>(parseRoute(location.pathname));

  #source: EventSource | null = null;
  #retry: ReturnType<typeof setTimeout> | null = null;
  #loading = new Set<number>();
  #marking = new Set<number>();

  get current(): ChannelState | undefined {
    return this.route.channel ? model.channelBySlug(this.state, this.route.channel) : undefined;
  }

  async start(): Promise<void> {
    window.addEventListener("popstate", () => (this.route = parseRoute(location.pathname)));
    // Back from sleep or a hidden tab: make sure the stream is alive.
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible" && this.phase === "ready" && this.link === "offline") this.#connect();
    });
    window.addEventListener("online", () => {
      if (this.phase === "ready" && this.link === "offline") this.#connect();
    });
    await this.#bootstrap();
  }

  async #bootstrap(): Promise<void> {
    try {
      const b = await api.bootstrap();
      model.load(this.state, b);
      this.phase = "ready";
      this.#connect();
      if (this.current) void this.open(this.current.id);
    } catch (e) {
      this.#fail(e);
    }
  }

  #fail(e: unknown): void {
    this.#disconnect();
    if (e instanceof Unauthorized) {
      this.phase = "login";
      return;
    }
    this.phase = "error";
    this.error = e instanceof Error ? e.message : String(e);
  }

  // --- real time ---

  #connect(): void {
    this.#disconnect();
    this.link = "connecting";
    // EventSource sends Last-Event-ID itself when it reconnects; since=
    // is only for this first connection.
    const src = new EventSource(`/api/v1/stream?since=${this.state.seq}`);
    this.#source = src;
    src.onopen = () => (this.link = "live");
    src.onerror = () => {
      if (src.readyState !== EventSource.CLOSED) {
        this.link = "connecting"; // the browser retries by itself
        return;
      }
      // Refused (401 after a revocation, 5xx...): find out why, retry later.
      this.link = "offline";
      this.#source = null;
      this.#scheduleRetry();
    };
    for (const type of EVENT_TYPES) {
      src.addEventListener(type, (e) => this.#onEvent(type, e as MessageEvent));
    }
    src.addEventListener("resync_required", () => void this.#resync());
  }

  #disconnect(): void {
    this.#source?.close();
    this.#source = null;
    if (this.#retry) clearTimeout(this.#retry);
    this.#retry = null;
  }

  #scheduleRetry(): void {
    if (this.#retry) return;
    this.#retry = setTimeout(async () => {
      this.#retry = null;
      try {
        // Catch up through the REST API, then reopen the stream.
        await this.#catchUp();
        this.#connect();
      } catch (e) {
        if (e instanceof Unauthorized) this.#fail(e);
        else this.#scheduleRetry();
      }
    }, RETRY_MS);
  }

  async #catchUp(): Promise<void> {
    for (;;) {
      const res = await fetch(`/api/v1/events?since=${this.state.seq}`, { credentials: "same-origin" });
      if (res.status === 401) throw new Unauthorized(401, "unauthorized", "session closed");
      if (res.status === 410) return this.#resync();
      if (!res.ok) throw new Error("events: " + res.status);
      const page = (await res.json()) as { events: { seq: number; type: string; data: unknown }[]; more: boolean };
      for (const e of page.events) this.#apply(e.seq, { type: e.type, data: e.data } as HerautEvent);
      if (!page.more) return;
    }
  }

  #onEvent(type: string, e: MessageEvent): void {
    const seq = Number(e.lastEventId);
    if (!Number.isFinite(seq)) return;
    let data: unknown;
    try {
      data = JSON.parse(e.data);
    } catch {
      return;
    }
    this.#apply(seq, { type, data } as HerautEvent);
  }

  #apply(seq: number, ev: HerautEvent): void {
    const shown = this.current;
    if (model.applyEvent(this.state, seq, ev) === "refresh") void this.#refreshChannels();
    // The open channel was renamed: follow its new slug.
    if (shown && this.route.channel !== shown.slug && model.channelById(this.state, shown.id) === shown) {
      const path = channelPath(shown.slug);
      history.replaceState(null, "", path);
      this.route = parseRoute(path);
    }
  }

  async #refreshChannels(): Promise<void> {
    try {
      model.refreshChannels(this.state, await api.bootstrap());
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    }
  }

  // resync reloads everything: the log no longer covers our position.
  async #resync(): Promise<void> {
    this.#disconnect();
    await this.#bootstrap();
  }

  // --- navigation and reading ---

  go(slug: string | null): void {
    this.navigate(channelPath(slug));
  }

  goSettings(tab: SettingsTab): void {
    this.navigate(settingsPath(tab));
  }

  navigate(path: string): void {
    if (location.pathname !== path) history.pushState(null, "", path);
    this.route = parseRoute(path);
    const ch = this.current;
    if (ch) void this.open(ch.id);
  }

  // failed is for the settings forms: a closed session shows the login
  // screen, anything else becomes a sentence to show next to the form.
  failed(e: unknown): string {
    if (e instanceof Unauthorized) this.#fail(e);
    return errorText(e);
  }

  // open loads the latest page of a channel the first time it is shown.
  async open(channelId: number): Promise<void> {
    if (this.state.messages[channelId] || this.#loading.has(channelId)) return;
    this.#loading.add(channelId);
    try {
      const page = await api.messages(channelId, { limit: PAGE });
      model.setLatest(this.state, channelId, page.messages, page.more);
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    } finally {
      this.#loading.delete(channelId);
    }
  }

  async loadOlder(channelId: number): Promise<void> {
    const cm = this.state.messages[channelId];
    if (!cm || !cm.more || this.#loading.has(channelId)) return;
    this.#loading.add(channelId);
    try {
      const page = await api.messages(channelId, { before: cm.messages[0]?.id, limit: PAGE });
      model.prependOlder(this.state, channelId, page.messages, page.more);
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    } finally {
      this.#loading.delete(channelId);
    }
  }

  // markRead moves the read marker to the channel's last message. Other
  // devices learn it through the channel.read event.
  async markRead(ch: ChannelState): Promise<void> {
    if (ch.last_message_id <= ch.last_read_id || this.#marking.has(ch.id)) return;
    this.#marking.add(ch.id);
    try {
      model.applyRead(this.state, await api.markRead(ch.id, ch.last_message_id));
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    } finally {
      this.#marking.delete(ch.id);
    }
  }

  async readAll(): Promise<void> {
    try {
      const res = await api.readAll();
      for (const r of res.channels) model.applyRead(this.state, r);
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    }
  }

  async deleteMessage(id: number): Promise<void> {
    try {
      await api.deleteMessage(id); // the message.deleted event updates the list
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    }
  }

  async logout(): Promise<void> {
    try {
      await api.logout();
    } catch {
      // the session may already be gone
    }
    this.#disconnect();
    this.state = model.emptyState();
    this.phase = "login";
  }
}

export const app = new App();
