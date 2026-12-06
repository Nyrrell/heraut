// The online demo (vite build --mode demo): heraut's server simulated in
// the page. fetch and EventSource answer the client API from the demo's
// state (server.ts, routes.ts); the rest of the interface is unchanged.

import { mount, unmount, type Component } from "svelte";
import { demoData } from "../lib/demo";
import { i18n } from "../lib/i18n.svelte";
import Welcome from "./Welcome.svelte";
import { startLive } from "./live";
import { handle } from "./routes";
import { seed } from "./seed";
import type { StoredEvent } from "./server";

// Opened once in this tab: a reload goes straight to the app, its data
// made again in the language chosen.
const STARTED = "heraut.demo.started";

// start shows the welcome screen on the first visit of the tab, then the
// app on its simulated server.
export function start(target: HTMLElement, App: Component, version: string): void {
  const open = () => {
    install(version);
    mount(App, { target });
  };
  let started = false;
  try {
    started = sessionStorage.getItem(STARTED) === "1";
  } catch {
    // no storage: the welcome screen at each load
  }
  if (started) return open();
  const welcome = mount(Welcome, {
    target,
    props: {
      onstart: () => {
        try {
          sessionStorage.setItem(STARTED, "1");
        } catch {
          // not remembered
        }
        void unmount(welcome);
        open();
      },
    },
  });
}

function install(version: string): void {
  demoData.lang = i18n.lang;
  const { server, ids } = seed(i18n.lang, version);

  const realFetch = window.fetch.bind(window);
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : null;
    const url = new URL(req ? req.url : String(input), location.origin);
    if (url.origin !== location.origin) return realFetch(input, init);
    const method = (init?.method ?? req?.method ?? "GET").toUpperCase();
    let body: unknown;
    const raw = init?.body;
    if (typeof raw === "string") {
      try {
        body = JSON.parse(raw);
      } catch {
        body = raw; // the preview's pasted text
      }
    }
    if (url.pathname === "/api/v1/preview") body = raw;
    return (await handle(server, method, url, body)) ?? realFetch(input, init);
  };

  // The real-time stream: the events of the demo's log, as server-sent
  // events.
  class DemoEventSource extends EventTarget {
    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSED = 2;
    readonly CONNECTING = 0;
    readonly OPEN = 1;
    readonly CLOSED = 2;
    readyState = 0;
    url: string;
    withCredentials = false;
    onopen: ((e: Event) => void) | null = null;
    onerror: ((e: Event) => void) | null = null;
    onmessage: ((e: MessageEvent) => void) | null = null;
    #stop: (() => void) | null = null;

    constructor(url: string | URL) {
      super();
      this.url = String(url);
      const since = Number(new URL(this.url, location.origin).searchParams.get("since") ?? 0);
      setTimeout(() => {
        if (this.readyState === 2) return;
        this.readyState = 1;
        const open = new Event("open");
        this.onopen?.(open);
        this.dispatchEvent(open);
        this.dispatchEvent(new MessageEvent("hello", { data: JSON.stringify({ version: server.version }) }));
        for (const e of server.events) if (e.seq > since) this.#send(e);
        this.#stop = server.listen((e) => this.#send(e));
      }, 60);
    }

    #send(e: StoredEvent): void {
      this.dispatchEvent(new MessageEvent(e.type, { data: JSON.stringify(e.data), lastEventId: String(e.seq) }));
    }

    close(): void {
      this.readyState = 2;
      this.#stop?.();
      this.#stop = null;
    }
  }
  window.EventSource = DemoEventSource as unknown as typeof EventSource;

  startLive(server, ids, i18n.lang);
}
