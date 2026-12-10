/**
 * The console can be served under a path (Modelflare serves it at
 * modelflare.dev/org and teamflare.dev/console); the server says which with
 * <base href>. Router links, API calls and full-page links all go through
 * here so they stay under it.
 */
export const basename = new URL(document.baseURI).pathname.replace(/\/$/, '')

/** An address inside the console, such as appUrl('api/v1/auth/login'). */
export function appUrl(path: string): string {
  return new URL(path.replace(/^\//, ''), document.baseURI).pathname
}
