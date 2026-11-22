// Client routes: "/" (no channel selected) and "/c/<slug>".

export type Route = { channel: string | null };

export function parseRoute(path: string): Route {
  const m = /^\/c\/([a-z0-9][a-z0-9-]{0,63})\/?$/.exec(path);
  return { channel: m ? m[1] : null };
}

export function channelPath(slug: string | null): string {
  return slug ? "/c/" + slug : "/";
}
