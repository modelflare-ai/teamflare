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
// Creating a Modelflare enterprise: one page in every language,
// behind Modelflare sign-in, which comes back here afterwards.
export const MODELFLARE_APPLY_URL = `${MODELFLARE_URL}/enterprise-partnership`

export const dicts = { en, zh } satisfies Record<string, Dict>
export const alternates = [en, zh].map((d) => ({ hreflang: d.htmlLang, href: SITE + d.path }))
export type { Dict }
