// DEMO is true in the online demo's build (vite build --mode demo): the
// API is simulated in the page (src/mock) and nothing reaches a server.
export const DEMO = import.meta.env.MODE === "demo";

// The language of the demo's data, chosen when it starts (src/mock): the
// messages and channels stay in it when the interface's language changes.
export const demoData = { lang: "" };
