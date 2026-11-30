import { beforeEach } from "vitest";
import { i18n } from "./lib/i18n.svelte";

beforeEach(() => {
  i18n.lang = "fr";
  i18n.clock = "24";
});
