import type { Location } from 'react-router'
import i18n, { languageFor } from '@/i18n'
import { basename } from './base'
import { framed } from './framed'
import { applyDark } from './theme'

export { framed }

/*
 * In the frame on modelflare.dev/org, Modelflare decides light or dark and
 * the language, and its page keeps its address on the page open here, so a
 * reload or a shared link opens the same page.
 */

/** Starts the conversation with Modelflare's page; does nothing outside a frame. */
export function followHost(router: {
  state: { location: Location }
  subscribe: (fn: (state: { location: Location }) => void) => () => void
}) {
  if (!framed) return
  const origin = window.location.origin
  window.addEventListener('message', (e: MessageEvent) => {
    if (e.origin !== origin || e.source !== window.parent) return
    const data: unknown = e.data
    if (typeof data !== 'object' || data === null) return
    const message = data as { type?: unknown; theme?: unknown; language?: unknown }
    if (message.type === 'modelflare:theme') applyDark(message.theme === 'dark')
    if (message.type === 'modelflare:language' && typeof message.language === 'string') {
      const lang = languageFor(message.language)
      if (lang !== i18n.language) void i18n.changeLanguage(lang)
    }
  })
  let last = ''
  const tell = (l: Location) => {
    const inside = l.pathname.startsWith(basename) ? l.pathname.slice(basename.length) : l.pathname
    const path = (inside.startsWith('/') ? inside : `/${inside}`) + l.search + l.hash
    if (path === last) return
    last = path
    window.parent.postMessage({ type: 'teamflare:location', path }, origin)
  }
  tell(router.state.location)
  router.subscribe((state) => tell(state.location))
}
