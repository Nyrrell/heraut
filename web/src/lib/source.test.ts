import { describe, expect, it } from "vitest";
import { messageSource } from "./source";
import type { Message } from "./types";

const base: Message = { id: 7, channel_id: 1, priority: "normal", content_format: "markdown", embeds: null, created_at: 0 };

describe("messageSource", () => {
  it("keeps the sent fields only", () => {
    const m: Message = {
      ...base,
      priority: "urgent",
      tone: "error",
      title: "Disk full",
      content: "/srv at **97%**",
      author_name: "nas",
      author_emoji: "mdi-server",
      thread_key: "disk",
      todo_at: 5,
      resolved_at: 6,
    };
    expect(JSON.parse(messageSource(m, "alerts", "https://h.example"))).toEqual({
      channel: "alerts",
      priority: "urgent",
      tone: "error",
      title: "Disk full",
      sender: "nas",
      avatar: "mdi-server",
      content: "/srv at **97%**",
      thread_key: "disk",
    });
  });

  it("makes heraut's own images absolute and drops lost ones", () => {
    const m: Message = {
      ...base,
      author_icon: "/api/v1/blobs/a.png",
      embeds: [{ title: "x", image: { url: "/api/v1/blobs/b.png" }, thumbnail: { url: "", unavailable: true } }],
    };
    const s = JSON.parse(messageSource(m, undefined, "https://h.example"));
    expect(s.avatar).toBe("https://h.example/api/v1/blobs/a.png");
    expect(s.embeds).toEqual([{ title: "x", image: { url: "https://h.example/api/v1/blobs/b.png" } }]);
  });

  it("leaves an http button's path to fill in", () => {
    const m: Message = {
      ...base,
      actions: [
        { label: "Restart", type: "http", target: "PUT ha.lan:8123", confirm: true, done_at: 3 },
        { label: "Open", type: "view", url: "https://grafana.lan/d/1" },
      ],
    };
    expect(JSON.parse(messageSource(m, "alerts", "https://h.example")).actions).toEqual([
      { label: "Restart", method: "PUT", url: "https://ha.lan:8123/…", confirm: true },
      { label: "Open", type: "view", url: "https://grafana.lan/d/1" },
    ]);
  });
});
