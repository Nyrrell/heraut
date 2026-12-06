// The application: state, session, real-time stream and navigation.

import { home, HOME_EVENTS } from "./home.svelte";
import { api, ApiError, errorText, Unauthorized } from "./api";
import * as model from "./model";
import { bridge, inApp } from "./native";
import * as offline from "./offline";
import * as push from "./push";
import { channelPath, HOME_PATH, parseRoute, settingsPath, type Route, type SettingsTab } from "./router";
import { EVENT_TYPES, type ChannelState, type HerautEvent, type Message, type MessageAction, type ThreadMode } from "./types";
import { actionKey } from "./actions";
import { PHONE } from "./swipe";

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
  // cached: the server could not be reached at start; the last known state
  // (IndexedDB) is shown until the connection comes back.
  cached = $state(false);
  // Channels whose first page could not be fetched (no network): they show
  // "not loaded yet" until the connection comes back, then load.
  unreached = $state<Record<number, boolean>>({});
  // The server's build version, shown in the settings; read with each
  // bootstrap.
  serverVersion = $state("");
  // A newer release of heraut, if the server saw one (HERAUT_UPDATE_CHECK).
  latestVersion = $state("");
  // A newer server than the one this page was loaded from (heraut was
  // redeployed): the page offers to reload, for the new interface.
  updateAvailable = $state(false);
  #loadedVersion: string | null = null;

  #source: EventSource | null = null;
  #retry: ReturnType<typeof setTimeout> | null = null;
  #loading = new Set<number>();
  #marking = new Set<number>();
  #saveTimer: ReturnType<typeof setTimeout> | null = null;
  #presence: (() => void) | null = null;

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
    // A click on a notification while the app is open.
    navigator.serviceWorker?.addEventListener("message", (e: MessageEvent) => {
      const d = e.data as { type?: string; url?: string } | null;
      if (d?.type === "navigate" && typeof d.url === "string" && d.url.startsWith("/")) this.navigate(d.url);
    });
    void push.registerWorker();
    // A phone opened on "/" starts on the home page, its recap; back (or
    // a swipe) still leads to the channel list beneath. A link or a
    // notification opens its own page.
    if (location.pathname === "/" && matchMedia(PHONE).matches) this.navigate(HOME_PATH);
    // The app calls it when a notification is tapped while it is open.
    if (inApp) window.herautNavigate = (path) => path.startsWith("/") && this.navigate(path);
    // Keep a copy of the state for offline starts (debounced).
    $effect.root(() => {
      $effect(() => {
        if (this.phase !== "ready" || this.cached) return;
        const snap = $state.snapshot(this.state) as model.State;
        if (this.#saveTimer) clearTimeout(this.#saveTimer);
        this.#saveTimer = setTimeout(() => void offline.save(snap), 1000);
      });
    });
    await this.#bootstrap();
  }

  // loggedIn starts again once the login screen opened a session.
  async loggedIn(): Promise<void> {
    this.phase = "loading";
    await this.#bootstrap();
  }

  // #ready runs once the session is known to be valid.
  #ready(): void {
    home.start();
    if (inApp) return; // the app shows the notifications itself
    this.#presence ??= push.trackPresence();
    void push.ensure().catch(() => undefined);
  }

  async #bootstrap(): Promise<void> {
    try {
      const b = await api.bootstrap();
      model.load(this.state, b);
      this.serverVersion = b.version ?? "";
      this.latestVersion = b.latest_version ?? "";
      this.#loadedVersion ??= this.serverVersion;
      this.cached = false;
      this.phase = "ready";
      this.#connect();
      this.#ready();
      if (this.current) void this.#show(this.current.id);
    } catch (e) {
      if (this.phase === "loading" && unreachable(e)) {
        const snap = await offline.load();
        if (snap) {
          // Show the last known state; catch up when the server answers.
          this.state = snap;
          this.cached = true;
          this.phase = "ready";
          this.link = "offline";
          this.#scheduleRetry();
          return;
        }
      }
      this.#fail(e);
    }
  }

  #fail(e: unknown): void {
    this.#disconnect();
    if (e instanceof Unauthorized) {
      this.phase = "login";
      this.cached = false;
      this.#presence?.();
      this.#presence = null;
      void offline.clear(); // nothing readable stays without a session
      // In the app, the pairing is the login: it opens a new session.
      bridge?.relogin();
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
    src.onopen = () => {
      this.link = "live";
      // What could not load without network loads now.
      if (this.current && !this.state.messages[this.current.id]) void this.#show(this.current.id);
      if (!home.data) home.refresh(0);
      if (this.cached) {
        // Back online after an offline start: refresh the channel list too.
        this.cached = false;
        this.#ready();
        void this.#refreshChannels();
      }
    };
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
    src.addEventListener("hello", (e) => this.#hello((e as MessageEvent).data));
  }

  // hello opens each connection of the stream, with the server's version.
  #hello(raw: string): void {
    let version = "";
    try {
      version = (JSON.parse(raw) as { version?: string }).version ?? "";
    } catch {
      return;
    }
    if (!version) return;
    this.#loadedVersion ??= version;
    this.serverVersion = version;
    if (version !== this.#loadedVersion) this.updateAvailable = true;
  }

  #disconnect(): void {
    this.#source?.close();
    this.#source = null;
    if (this.#retry) clearTimeout(this.#retry);
    this.#retry = null;
  }

  #scheduleRetry(): void {
    if (this.#retry) return;
    this.#retry = setTimeout(() => void this.#tryAgain(), RETRY_MS);
  }

  async #tryAgain(): Promise<void> {
    this.#retry = null;
    try {
      // Catch up through the REST API, then reopen the stream.
      await this.#catchUp();
      this.#connect();
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
      else this.#scheduleRetry();
    }
  }

  // retryNow is Réessayer, offline: the next try, without waiting for it.
  retryNow(): void {
    if (this.link !== "offline") return;
    if (this.#retry) clearTimeout(this.#retry);
    this.link = "connecting";
    void this.#tryAgain().then(() => {
      if (this.link === "connecting" && !this.#source) this.link = "offline";
    });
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
    if (seq > this.state.seq) {
      if (ev.type === "message.deleted") this.removed = { channel: ev.data.channel_id, id: ev.data.id };
      if (ev.type === "message.resolved") this.resolutions[ev.data.id] = ev.data.resolved_at;
      if (ev.type === "message.todo") this.todos[ev.data.id] = ev.data.todo_at;
      if (ev.type === "message.action") this.actions[actionKey(ev.data.id, ev.data.index)] = ev.data.action;
      if (ev.type === "channel.pruned") this.removed = { channel: ev.data.channel_id, upTo: ev.data.up_to_id };
    }
    if (model.applyEvent(this.state, seq, ev) === "refresh") void this.#refreshChannels();
    if (HOME_EVENTS.has(ev.type)) home.refresh();
    // The open channel was merged into another: show that one.
    if (ev.type === "channel.deleted" && ev.data.merged_into !== undefined && shown?.id === ev.data.channel_id) {
      const into = model.channelById(this.state, ev.data.merged_into);
      if (into) {
        const path = channelPath(into.slug);
        history.replaceState(null, "", path);
        this.route = parseRoute(path);
      }
      return;
    }
    // The open channel was renamed: follow its new slug.
    if (shown && this.route.channel !== shown.slug && model.channelById(this.state, shown.id) === shown) {
      const path = channelPath(shown.slug);
      history.replaceState(null, "", path);
      this.route = parseRoute(path);
    }
  }

  async #refreshChannels(): Promise<void> {
    try {
      const b = await api.bootstrap();
      model.refreshChannels(this.state, b);
      this.serverVersion = b.version ?? "";
      this.latestVersion = b.latest_version ?? "";
      // Its messages were dropped (merge): reload the channel on screen.
      const ch = this.current;
      if (ch) void this.open(ch.id);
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

  // replace changes the route without a new history entry.
  replace(path: string): void {
    history.replaceState(null, "", path);
    this.route = parseRoute(path);
  }

  navigate(path: string): void {
    if (location.pathname !== path) history.pushState(null, "", path);
    this.route = parseRoute(path);
    const ch = this.current;
    if (ch) void this.#show(ch.id);
  }

  // show loads what a channel route needs: the messages around the one it
  // points to (/c/<slug>/m/<id>), else the latest. Loading the latest
  // first would mark them read before jumping to an old message.
  #show(channelId: number): Promise<void> {
    const id = this.route.message;
    return id ? this.reveal(channelId, id) : this.open(channelId);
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
      delete this.unreached[channelId];
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
      else if (unreachable(e)) this.unreached[channelId] = true;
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

  // reveal loads the messages around one that is not loaded (a search
  // result, an old link), in place of the latest page.
  async reveal(channelId: number, messageId: number): Promise<void> {
    if (this.state.messages[channelId]?.messages.some((m) => m.id === messageId)) return;
    if (this.#loading.has(channelId)) return;
    this.#loading.add(channelId);
    try {
      const half = PAGE / 2;
      const [older, newer] = await Promise.all([
        api.messages(channelId, { before: messageId + 1, limit: half }),
        api.messages(channelId, { after: messageId, limit: half }),
      ]);
      model.setWindow(this.state, channelId, [...older.messages, ...newer.messages], older.more, newer.more);
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    } finally {
      this.#loading.delete(channelId);
    }
  }

  // loadNewer goes on after a window, towards the latest messages.
  async loadNewer(channelId: number): Promise<void> {
    const cm = this.state.messages[channelId];
    if (!cm?.newer || this.#loading.has(channelId)) return;
    this.#loading.add(channelId);
    try {
      const page = await api.messages(channelId, { after: cm.messages.at(-1)?.id ?? 0, limit: PAGE });
      model.appendNewer(this.state, channelId, page.messages, page.more);
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    } finally {
      this.#loading.delete(channelId);
    }
  }

  // backToLatest leaves a window for the latest page.
  async backToLatest(channelId: number): Promise<void> {
    if (!this.state.messages[channelId]?.newer) return;
    delete this.state.messages[channelId];
    await this.open(channelId);
  }

  // The search panel (Search.svelte), over the current view.
  searchOpen = $state(false);
  // How the search opens: on the open channel only, with a first text.
  searchStart: { here: boolean; text: string } = { here: false, text: "" };

  openSearch(here = false, text = ""): void {
    this.searchStart = { here, text };
    this.searchOpen = true;
  }

  // Phone swipes (swipe.ts): peek shows the pane beneath the one being
  // swiped; lastPath is the channel (or thread) a swipe from the list
  // goes back to.
  peek = $state(false);
  lastPath = $state("");

  // The last messages removed (deleted, or pruned by retention), for the
  // thread panel: its messages are not all in the channel's list.
  removed = $state<{ channel: number; id?: number; upTo?: number } | null>(null);
  // Resolutions by hand since the messages were loaded (the thread panel
  // and the home page keep copies of them): id → time, or null reopened.
  resolutions = $state<Record<number, number | null>>({});
  // Same for the messages put aside ("À traiter"): id → time, or null.
  todos = $state<Record<number, number | null>>({});
  // The buttons' latest state ("id/index"), and those being run here.
  actions = $state<Record<string, MessageAction>>({});
  running = $state<Record<string, boolean>>({});

  // A channel marked as unread from one of its messages, while it is open:
  // it is not marked as read again before it is left (ChannelView), and its
  // "new messages" line moves to that message.
  unreadHold = $state<{ channel: number; after: number } | null>(null);

  // markUnread makes a message and the ones after it unread again.
  async markUnread(m: Message): Promise<void> {
    const after = m.id - 1;
    this.unreadHold = { channel: m.channel_id, after };
    try {
      model.applyRead(this.state, await api.markRead(m.channel_id, after, true));
    } catch (e) {
      this.unreadHold = null;
      if (e instanceof Unauthorized) this.#fail(e);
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

  // Runs button index of a message (an http one: the server calls it).
  // The answer, and the event on every device, update the button.
  async runAction(id: number, index: number, current: MessageAction): Promise<void> {
    const key = actionKey(id, index);
    if (this.running[key]) return;
    this.running[key] = true;
    try {
      const { action } = await api.runAction(id, index);
      this.actions[key] = action;
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
      else if (e instanceof ApiError && e.code !== "done" && e.code !== "running") {
        this.actions[key] = { ...current, error: e.message, error_at: Date.now() };
      }
    } finally {
      delete this.running[key];
    }
  }

  // Marks a problem as resolved by hand, or reopens it.
  // setThreadMode quiets a thread for every device ("": back to its
  // channel's). The others learn it through thread_mode.updated.
  async setThreadMode(channelId: number, threadKey: string, mode: ThreadMode["mode"] | ""): Promise<void> {
    const before = model.threadMode(this.state, channelId, threadKey);
    model.setThreadMode(this.state, channelId, threadKey, mode);
    try {
      await api.setThreadMode(channelId, threadKey, mode);
    } catch (e) {
      model.setThreadMode(this.state, channelId, threadKey, before);
      if (e instanceof Unauthorized) this.#fail(e);
    }
  }

  async resolve(id: number, resolved: boolean): Promise<void> {
    try {
      const { message } = await api.resolveMessage(id, resolved);
      this.resolutions[id] = message.resolved_at ?? null;
    } catch (e) {
      if (e instanceof Unauthorized) this.#fail(e);
    }
  }

  // Puts a message aside to deal with later, or takes it back.
  async setTodo(id: number, todo: boolean): Promise<void> {
    try {
      const { message } = await api.setTodo(id, todo);
      this.todos[id] = message.todo_at ?? null;
      home.refresh(0);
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
    this.#presence?.();
    this.#presence = null;
    void offline.clear();
    this.state = model.emptyState();
    this.phase = "login";
  }
}

// unreachable: the server did not answer (no network, or the reverse proxy
// says it is down).
function unreachable(e: unknown): boolean {
  return e instanceof TypeError || (e instanceof ApiError && e.status >= 502 && e.status <= 504);
}

export const app = new App();
