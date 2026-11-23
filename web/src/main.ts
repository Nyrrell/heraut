import { mount } from "svelte";
import App from "./App.svelte";
import "./app.css";

const target = document.getElementById("app")!;

// /demo (reference rendering) is loaded on demand and needs no session.
if (location.pathname === "/demo") {
  void import("./demo/Demo.svelte").then((m) => mount(m.default, { target }));
} else {
  mount(App, { target });
}
