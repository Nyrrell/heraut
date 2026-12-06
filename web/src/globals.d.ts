// Set by vite.config.ts (define).
declare const __BUILD_ID__: string;

// The online demo's version (vite build --mode demo, set by the release).
interface ImportMetaEnv {
  readonly VITE_DEMO_VERSION?: string;
}
