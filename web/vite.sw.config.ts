import { defineConfig } from "vite";

// The service worker, built on its own after the app (vite.config.ts) into
// one classic script, /sw.js (at the root: its scope is the whole site).
// Browsers load it as a classic script, so it must not import anything: a
// chunk shared with the app (an `import` line) would make every install
// and update fail, and the browser would keep its old worker.
export default defineConfig({
  define: { __BUILD_ID__: JSON.stringify(Date.now().toString(36)) },
  build: {
    outDir: "dist",
    emptyOutDir: false,
    copyPublicDir: false,
    lib: { entry: "src/sw.ts", formats: ["iife"], name: "sw", fileName: () => "sw.js" },
  },
});
