/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// `npm run dev` proxies the API to a heraut running on :8080.
// `vite build --mode demo` builds the online demo (src/mock) in dist-demo;
// npm run build:demo adds its icons and the static host's rules
// (demo-public).
export default defineConfig(({ mode }) => ({
  plugins: [svelte()],
  build: {
    outDir: mode === "demo" ? "dist-demo" : "dist",
    emptyOutDir: true,
    assetsDir: "assets",
    // One CSS file and no inline scripts: the CSP allows 'self' only.
    cssCodeSplit: false,
    modulePreload: { polyfill: false },
    // The service worker is built apart: vite.sw.config.ts.
  },
  server: {
    proxy: { "/api": "http://localhost:8080" },
  },
  test: {
    include: ["src/**/*.test.ts"],
    // The tests read the interface in French unless they switch.
    setupFiles: ["src/test-setup.ts"],
  },
}));
