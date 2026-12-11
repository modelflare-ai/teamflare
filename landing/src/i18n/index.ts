import { en, type Dict } from './en'
import { zh } from './zh'

export const SITE = 'https://teamflare.dev'
// The demo and the hosted console are served on this site, under /guest and
// /console.
export const DEMO_URL = '/guest'
export const CONSOLE_URL = '/console/'
export const GITHUB_URL = 'https://github.com/modelflare-ai/teamflare'
export const LICENSE_URL = `${GITHUB_URL}/blob/main/LICENSE`
export const MODELFLARE_URL = 'https://modelflare.dev'

/**
 * A link from this website to Modelflare, tagged so that Modelflare's
 * acquisition report counts the visit and any sign-up under source
 * teamflare. Only for links people click, never canonical or structured
 * data.
 */
export function fromTeamflare(url: string): string {
  const tagged = new URL(url)
  tagged.searchParams.set('utm_source', 'teamflare')
  tagged.searchParams.set('utm_medium', 'website')
  return tagged.toString()
}

// Creating a Modelflare enterprise: one page in every language,
// behind Modelflare sign-in, which comes back here afterwards.
export const MODELFLARE_APPLY_URL = fromTeamflare(`${MODELFLARE_URL}/enterprise-partnership`)

export const dicts = { en, zh } satisfies Record<string, Dict>
export const alternates = [en, zh].map((d) => ({ hreflang: d.htmlLang, href: SITE + d.path }))
export type { Dict }
