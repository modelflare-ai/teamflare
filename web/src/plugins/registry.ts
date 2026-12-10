import costAdvisor from '@plugins/cost-advisor/web'
import usageInsights from '@plugins/usage-insights/web'
import { corePlugin } from '@/builtin/core'
import i18n from '@/i18n'
import type { WebPlugin } from './types'

/**
 * Installed plugins, in menu order. To install a plugin, put its directory
 * under plugins/ and add it here and to cmd/teamflare/main.go.
 */
export const plugins: WebPlugin[] = [corePlugin, usageInsights, costAdvisor]

for (const p of plugins) {
  for (const [lng, messages] of Object.entries(p.locales ?? {})) {
    i18n.addResourceBundle(lng, 'translation', { plugins: { [p.id]: messages } }, true, true)
  }
}
