import type { APIRoute } from 'astro'
import { INDEXABLE, SITE } from '../i18n'

const open = `User-agent: *
Allow: /

Sitemap: ${SITE}/sitemap-index.xml
`

// Not public yet: keep every crawler out.
const closed = `User-agent: *
Disallow: /
`

export const GET: APIRoute = () =>
  new Response(INDEXABLE ? open : closed, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } })
