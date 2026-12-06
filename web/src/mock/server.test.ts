import { describe, expect, it } from "vitest";
import { handle } from "./routes";
import { seed } from "./seed";
import type { Bootstrap, HomeData, MessagePage } from "../lib/types";

async function call<T>(s: ReturnType<typeof seed>["server"], method: string, path: string, body?: unknown): Promise<{ status: number; data: T }> {
  const res = await handle(s, method, new URL(path, "http://demo.test"), body);
  if (!res) throw new Error("not an API path: " + path);
  return { status: res.status, data: res.status === 204 ? (undefined as T) : ((await res.json()) as T) };
}

describe("online demo server", () => {
  for (const lang of ["en", "fr"] as const) {
    it(`answers the interface's reads (${lang})`, async () => {
      const { server: s, ids } = seed(lang, "v0.0.0");
      const boot = (await call<Bootstrap>(s, "GET", "/api/v1/bootstrap")).data;
      expect(boot.channels.length).toBe(9);
      expect(boot.channels.some((c) => c.unread > 0)).toBe(true);
      const alerts = boot.channels.find((c) => c.slug === "alerts")!;
      expect(alerts.unread_level).toBe("danger");

      const page = (await call<MessagePage>(s, "GET", `/api/v1/channels/${ids.backups}/messages?limit=5`)).data;
      expect(page.messages).toHaveLength(5);
      expect(page.more).toBe(true);
      expect(page.messages[0].id).toBeLessThan(page.messages[4].id);

      const home = (await call<HomeData>(s, "GET", "/api/v1/home")).data;
      expect(home.todo).toHaveLength(1);
      expect(home.problems.some((p) => !p.resolved)).toBe(true);
      expect(home.problems.some((p) => p.resolved && p.outage_ms)).toBe(true);
      // The nightly Proxmox job stopped three days ago.
      expect(home.quiet.some((q) => q.channel_id === ids.proxmox && q.thread_key === "vzdump")).toBe(true);
      expect(home.recent).toHaveLength(50);

      const search = (await call<{ results: { snippet?: string }[] }>(s, "GET", "/api/v1/search?q=nas")).data;
      expect(search.results.length).toBeGreaterThan(0);
      expect(search.results[0].snippet).toContain("\x02");

      for (const path of [
        `/api/v1/channels/${ids.uptime}/timeline?tz=60`,
        "/api/v1/search/senders",
        "/api/v1/tokens",
        "/api/v1/devices",
        "/api/v1/expectations",
        "/api/v1/thread-modes",
        "/api/v1/devices/1/channel-settings",
        "/api/v1/devices/current/transports",
        "/api/v1/auth/provider",
      ]) {
        expect((await call(s, "GET", path)).status, path).toBe(200);
      }
    });
  }

  it("keeps the changes and logs their events", async () => {
    const { server: s, ids } = seed("en", "v0.0.0");
    const seq = s.seq;
    const read = (await call<{ unread: number }>(s, "PUT", `/api/v1/channels/${ids.alerts}/read`, { last_read_id: 1e9 })).data;
    expect(read.unread).toBe(0);
    const m = s.post(ids.uptime, { priority: "normal", tone: "error", title: "down", thread_key: "t" }, Date.now());
    const up = s.post(ids.uptime, { priority: "normal", tone: "success", title: "up", thread_key: "t" }, Date.now() + 60_000);
    expect(m.superseded_by).toBe(up.id);
    expect(up.outage_ms).toBe(60_000);
    expect((await call(s, "PUT", `/api/v1/messages/${m.id}/todo`, { todo: true })).status).toBe(200);
    expect((await call(s, "DELETE", `/api/v1/messages/${m.id}`)).status).toBe(204);
    expect(s.events.slice(seq).map((e) => e.type)).toEqual(["channel.read", "message.created", "message.created", "message.todo", "message.deleted"]);
    const created = await call<{ channel: { id: number } }>(s, "POST", "/api/v1/channels", { slug: "new", name: "New", category_id: null, icon: "", color: null, position: 9, default_mode: "normal", retention_days: null, retention_count: null });
    expect(created.status).toBe(200);
    expect((await call(s, "POST", "/api/v1/channels", { slug: "new", name: "Again" })).status).toBe(409);
    const prev = await call<{ message?: { title?: string } }>(s, "POST", "/api/v1/preview?format=native", '{"title":"Hi","tone":"info"}');
    expect(prev.data.message?.title).toBe("Hi");
  });
});
