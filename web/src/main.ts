import { mount } from "svelte";
import App from "./App.svelte";
import { apply, load } from "./lib/appearance";
import { initLanguage } from "./lib/i18n.svelte";
// The two bundled fonts (OFL 1.1), before the styles that use them.
import "@fontsource-variable/schibsted-grotesk";
import "@fontsource-variable/jetbrains-mono";
import "./app.css";

const target = document.getElementById("app")!;

// The look and the language chosen on this device, before the first paint.
apply(load());
initLanguage();

// /demo (reference rendering) is loaded on demand and needs no session.
if (location.pathname === "/demo") {
  void import("./demo/Demo.svelte").then((m) => mount(m.default, { target }));
} else {
  mount(App, { target });
}
