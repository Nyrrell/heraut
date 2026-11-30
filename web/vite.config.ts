/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// `npm run dev` proxies the API to a heraut running on :8080.
export default defineConfig({
  plugins: [svelte()],
  define: { __BUILD_ID__: JSON.stringify(Date.now().toString(36)) },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    assetsDir: "assets",
    // One CSS file and no inline scripts: the CSP allows 'self' only.
    cssCodeSplit: false,
    modulePreload: { polyfill: false },
    rollupOptions: {
      // The service worker is a second entry, served at the root (/sw.js)
      // so that its scope is the whole site. It must import nothing the
      // app also imports, or it would load a shared chunk.
      input: { main: "index.html", sw: "src/sw.ts" },
      output: {
        entryFileNames: (chunk) => (chunk.name === "sw" ? "sw.js" : "assets/[name]-[hash].js"),
      },
    },
  },
  server: {
    proxy: { "/api": "http://localhost:8080" },
  },
  test: {
    include: ["src/**/*.test.ts"],
    // The tests read the interface in French unless they switch.
    setupFiles: ["src/test-setup.ts"],
  },
});
