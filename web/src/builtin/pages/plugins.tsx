import { BookOpen, Code2, Settings2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Badge, Card, PageHeader } from '@/components/ui'
import { useApi } from '@/lib/api'
import type { PluginManifest } from '@/lib/types'
import { PluginDialog } from '../plugin-dialog'

/** Plugins on the roadmap. All of them will be free. */
const UPCOMING = [
  'ai-assistant',
  'devtools-setup',
  'im-bots',
  'anomaly-guard',
  'finance-sync',
  'compliance-archive',
  'adoption-report',
]

/** Where installed plugins open in the console. */
const OPEN_AT: Record<string, string> = {
  'usage-insights': '/insights/usage',
  'cost-advisor': '/insights/cost',
}

export function PluginsPage() {
  const { t } = useTranslation()
  const installed = useApi<PluginManifest[]>('plugins')
  const plugins = (installed.data ?? []).filter((p) => !p.builtin)
  const [editing, setEditing] = useState<string | null>(null)
  const current = plugins.find((p) => p.id === editing)
  return (
    <>
      <PageHeader title={t('pluginsPage.title')} description={t('pluginsPage.description')} />
      <div className="space-y-6">
        <section>
          <h2 className="text-sm font-semibold">{t('pluginsPage.installed')}</h2>
          <p className="mt-0.5 mb-3 text-xs text-muted">{t('pluginsPage.installedHint')}</p>
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            {plugins.map((p) => (
              <Card key={p.id} className="relative transition-colors hover:border-faint">
                <div className="flex items-start justify-between gap-2">
                  {/* The whole card opens the plugin's settings. */}
                  <button
                    type="button"
                    onClick={() => setEditing(p.id)}
                    className="text-left font-medium after:absolute after:inset-0 after:rounded-[var(--radius-card)] after:content-[''] focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-flare"
                  >
                    {t(`plugins.${p.id}.name`)}
                  </button>
                  <Settings2 className="size-4 shrink-0 text-faint" aria-hidden />
                </div>
                <p className="mt-1.5 text-xs leading-5 text-muted">{t(`plugins.${p.id}.summary`)}</p>
                <div className="mt-3 flex flex-wrap items-center gap-1.5">
                  {p.enabled ? <Badge tone="ok">{t('pluginsPage.on')}</Badge> : <Badge>{t('pluginsPage.off')}</Badge>}
                  {p.enabled && (
                    <Badge>
                      {p.access === 'departments'
                        ? t('pluginsPage.accessShort.departments', { count: p.departments.length })
                        : t(`pluginsPage.accessShort.${p.access}`)}
                    </Badge>
                  )}
                  <Badge>{t('pluginsPage.free')}</Badge>
                  <span className="text-[11px] text-faint">v{p.version}</span>
                  {p.enabled && OPEN_AT[p.id] && (
                    <Link
                      to={OPEN_AT[p.id]}
                      className="relative z-10 ml-auto text-xs font-medium text-flare-ink hover:underline"
                    >
                      {t('pluginsPage.open')}
                    </Link>
                  )}
                </div>
              </Card>
            ))}
          </div>
        </section>
        <section>
          <h2 className="mb-3 text-sm font-semibold">{t('pluginsPage.upcoming')}</h2>
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            {UPCOMING.map((id) => (
              <Card key={id}>
                <div className="flex items-start justify-between gap-2">
                  <div className="font-medium">{t(`pluginsPage.catalog.${id}.name`)}</div>
                  <Badge>{t('pluginsPage.soon')}</Badge>
                </div>
                <p className="mt-1.5 text-xs leading-5 text-muted">{t(`pluginsPage.catalog.${id}.summary`)}</p>
              </Card>
            ))}
          </div>
        </section>
        <Card>
          <div className="flex flex-wrap items-start gap-4">
            <Code2 className="mt-0.5 size-5 text-muted" aria-hidden />
            <div className="min-w-0 flex-1">
              <div className="font-medium">{t('pluginsPage.build.title')}</div>
              <p className="mt-1 text-xs leading-5 text-muted">{t('pluginsPage.build.body')}</p>
            </div>
            <a
              href="https://github.com/modelflare-ai/teamflare#plugins"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-xs font-medium text-ink hover:underline"
            >
              <BookOpen className="size-3.5" aria-hidden />
              {t('pluginsPage.build.link')}
            </a>
          </div>
        </Card>
      </div>
      {current && <PluginDialog key={current.id} plugin={current} onClose={() => setEditing(null)} />}
    </>
  )
}
