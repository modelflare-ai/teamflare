import type { APIRoute } from 'astro'
import { SITE } from '../i18n'

// The console is behind sign-in; the demo at /guest stays crawlable so the
// web server's noindex header on it is seen.
const robots = `User-agent: *
Allow: /
Disallow: /console

Sitemap: ${SITE}/sitemap-index.xml
`

export const GET: APIRoute = () => new Response(robots, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } })
