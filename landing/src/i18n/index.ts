import { en, type Dict } from './en'
import { zh } from './zh'

export const SITE = 'https://teamflare.dev'
// The demo and the hosted console are served on this site, under /guest and
// /console.
export const DEMO_URL = '/guest'
export const CONSOLE_URL = '/console/'
export const GITHUB_URL = 'https://github.com/modelflare-ai/teamflare'
export const MODELFLARE_URL = 'https://modelflare.dev'
// Applying for a Modelflare enterprise account: one page in every language,
// behind Modelflare sign-in, which comes back here afterwards.
export const MODELFLARE_APPLY_URL = `${MODELFLARE_URL}/enterprise-partnership`

/**
 * Whether search engines may index the site. While false, every page carries
 * `noindex, nofollow` and robots.txt disallows everything. Set to true only
 * when the site is ready to go public.
 */
export const INDEXABLE = false

export const dicts = { en, zh } satisfies Record<string, Dict>
export const alternates = [en, zh].map((d) => ({ hreflang: d.htmlLang, href: SITE + d.path }))
export type { Dict }
