import type { LucideIcon } from 'lucide-react'
import { BarChart3, Building2, FileUp, KeyRound, Plug, Puzzle, ShieldCheck, Users } from 'lucide-react'
import type { ReactNode } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CopyValue } from '@/components/copy-value'
import { Dialog, Field, TextInput, WriteError } from '@/components/dialog'
import { browserTimeZone, TimezoneSelect } from '@/components/timezone-select'
import { Button, Switch, cx } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { Features, PluginManifest, Wallet, WorkspaceSettings } from '@/lib/types'

const STEPS = ['welcome', 'timezone', 'security', 'alerts', 'plugins', 'migrate', 'next'] as const

/** What the console does, on the first page. */
const FEATURES: { key: string; icon: LucideIcon }[] = [
  { key: 'members', icon: Users },
  { key: 'keys', icon: KeyRound },
  { key: 'usage', icon: BarChart3 },
  { key: 'redaction', icon: ShieldCheck },
  { key: 'plugins', icon: Puzzle },
]

/** Where to go once the basics are set; each link closes the guide. */
const NEXT: { key: string; to: string; icon: LucideIcon }[] = [
  { key: 'invite', to: '/members', icon: Users },
  { key: 'budgets', to: '/departments', icon: Building2 },
  { key: 'signIn', to: '/integrations', icon: Plug },
]

/** One switch with what it does. */
function SwitchRow(props: {
  label: string
  hint: string
  checked: boolean
  disabled?: boolean
  onChange: (on: boolean) => void
}) {
  return (
    <div className="flex items-start justify-between gap-6">
      <div className="min-w-0">
        <div className="text-sm font-medium text-ink">{props.label}</div>
        <div className="mt-0.5 text-xs leading-5 text-muted">{props.hint}</div>
      </div>
      <Switch label={props.label} checked={props.checked} disabled={props.disabled} onChange={props.onChange} />
    </div>
  )
}

/**
 * The first-run guide: what the console does, then the settings every
 * company needs (report time zone, secret checking and use labels, which
 * are off until turned on, who creates keys, the low-balance email), which plugins to turn on (none is on until chosen),
 * bringing usage history from the platform used before, then where to go
 * next. Each step saves when moving on;
 * finishing or skipping records it, so it opens by itself only once. In the
 * demo the changes stay in the page (lib/demo).
 */
export function SetupGuide({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const f = useFormat()
  const session = useSession()
  const settings = useApi<WorkspaceSettings>('settings')
  const wallet = useApi<Wallet>('wallet')
  const pluginList = useApi<PluginManifest[]>('plugins')
  const [step, setStep] = useState(0)
  // Unset fields follow what is saved; the time zone starts at the browser's.
  const [zone, setZone] = useState<string>()
  const [redaction, setRedaction] = useState<boolean>()
  const [usageLabels, setUsageLabels] = useState<boolean>()
  const [memberKeys, setMemberKeys] = useState<boolean>()
  const [alert, setAlert] = useState<string>()
  const [pluginOn, setPluginOn] = useState<Record<string, boolean>>({})
  const features = useWrite((v: Partial<Features>) => api.put<Features>('settings/features', v))
  const saveAlert = useWrite((below: number) => api.put('wallet/alert', { below_usd: below }))
  const finish = useWrite(() => api.put('settings/setup', {}))
  // Each plugin is saved switched as chosen, keeping how it is shared and
  // its options.
  const savePlugins = useWrite((changed: PluginManifest[]) =>
    Promise.all(
      changed.map((p) =>
        api.put(`settings/plugins/${p.id}`, {
          enabled: p.enabled,
          access: p.access,
          departments: p.departments,
          values: p.values,
        }),
      ),
    ),
  )

  const saved = settings.data?.features
  const zoneValue = zone ?? (saved?.report_timezone || browserTimeZone())
  // Secret checking and use labels are off until an administrator turns
  // them on; members creating their own keys is on, as it always was.
  const redactionValue = redaction ?? saved?.redaction ?? false
  const usageLabelsValue = usageLabels ?? saved?.usage_labels ?? false
  const memberKeysValue = memberKeys ?? saved?.member_keys ?? true
  const alertValue = alert ?? String(wallet.data?.alert_below_usd || '')
  const plugins = (pluginList.data ?? []).filter((p) => !p.builtin)
  const pluginValue = (p: PluginManifest) => pluginOn[p.id] ?? p.enabled
  const pending = features.isPending || saveAlert.isPending || savePlugins.isPending || finish.isPending
  const name = STEPS[step]
  const last = step === STEPS.length - 1

  const close = () => finish.mutate(undefined, { onSettled: onClose })
  const advance = () => setStep((n) => n + 1)
  // Saves what this step changed, then moves on.
  const next = () => {
    if (last) return close()
    if (!saved) return advance()
    if (name === 'timezone' && zoneValue !== saved.report_timezone) {
      return features.mutate({ report_timezone: zoneValue }, { onSuccess: advance })
    }
    if (
      name === 'security' &&
      (redactionValue !== saved.redaction ||
        usageLabelsValue !== saved.usage_labels ||
        memberKeysValue !== saved.member_keys)
    ) {
      return features.mutate(
        { redaction: redactionValue, usage_labels: usageLabelsValue, member_keys: memberKeysValue },
        { onSuccess: advance },
      )
    }
    const below = Math.max(0, Number(alertValue) || 0)
    if (name === 'alerts' && wallet.data && below !== wallet.data.alert_below_usd) {
      return saveAlert.mutate(below, { onSuccess: advance })
    }
    const changed = plugins.filter((p) => pluginValue(p) !== p.enabled).map((p) => ({ ...p, enabled: pluginValue(p) }))
    if (name === 'plugins' && changed.length > 0) {
      return savePlugins.mutate(changed, { onSuccess: advance })
    }
    advance()
  }

  let body: ReactNode
  switch (name) {
    case 'welcome':
      body = (
        <ul className="space-y-3">
          {FEATURES.map(({ key, icon: Icon }) => (
            <li key={key} className="flex gap-3">
              <span className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg bg-flare-soft text-flare-ink">
                <Icon className="size-4" aria-hidden />
              </span>
              <div>
                <div className="text-sm font-medium text-ink">{t(`setup.features.${key}.title`)}</div>
                <div className="mt-0.5 text-xs leading-5 text-muted">{t(`setup.features.${key}.hint`)}</div>
              </div>
            </li>
          ))}
        </ul>
      )
      break
    case 'timezone':
      body = (
        <Field label={t('setup.timezone.label')} hint={t('setup.timezone.hint')}>
          {(id) => <TimezoneSelect id={id} value={zoneValue} onChange={setZone} />}
        </Field>
      )
      break
    case 'security':
      body = (
        <div className="space-y-5">
          <SwitchRow
            label={t('settings.features.redaction')}
            hint={t('setup.security.redaction')}
            checked={redactionValue}
            onChange={setRedaction}
          />
          <SwitchRow
            label={t('settings.features.usageLabels')}
            hint={t('setup.security.usageLabels')}
            checked={usageLabelsValue}
            onChange={setUsageLabels}
          />
          <SwitchRow
            label={t('settings.access.memberKeys')}
            hint={t('setup.security.memberKeys')}
            checked={memberKeysValue}
            onChange={setMemberKeys}
          />
        </div>
      )
      break
    case 'alerts':
      body = (
        <div className="space-y-3">
          <Field label={t('forms.alertBelow')} hint={t('setup.alerts.hint')}>
            {(id) => (
              <TextInput
                id={id}
                type="number"
                min={0}
                inputMode="decimal"
                placeholder="0"
                value={alertValue}
                onChange={(e) => setAlert(e.target.value)}
              />
            )}
          </Field>
          {wallet.data && (
            <p className="text-xs text-muted">
              {t('setup.alerts.balance', { amount: f.usd(wallet.data.balance_usd) })}
            </p>
          )}
          <p className="text-xs text-muted">{t('settings.notify.budgetHint')}</p>
        </div>
      )
      break
    case 'plugins':
      body = (
        <div className="space-y-5">
          {plugins.map((p) => (
            <SwitchRow
              key={p.id}
              label={t(`plugins.${p.id}.name`)}
              hint={t(`plugins.${p.id}.summary`)}
              checked={pluginValue(p)}
              onChange={(on) => setPluginOn((v) => ({ ...v, [p.id]: on }))}
            />
          ))}
          <p className="text-xs text-muted">{t('setup.plugins.access')}</p>
        </div>
      )
      break
    case 'migrate':
      body = (
        <div className="space-y-4">
          <ul className="list-disc space-y-1.5 pl-5 text-[13px] leading-6 text-ink-soft">
            <li>{t('setup.migrate.sources')}</li>
            <li>{t('setup.migrate.private')}</li>
            <li>{t('setup.migrate.apart')}</li>
          </ul>
          <Link
            to="/usage/import"
            onClick={close}
            className="flex items-center gap-3 rounded-xl border border-line px-4 py-3 hover:bg-line-soft/60"
          >
            <FileUp className="size-4 shrink-0 text-muted" aria-hidden />
            <div className="min-w-0">
              <div className="text-sm text-ink">{t('setup.migrate.link')}</div>
              <div className="mt-0.5 text-xs text-muted">{t('setup.migrate.linkHint')}</div>
            </div>
          </Link>
          <p className="text-xs text-muted">{t('setup.migrate.later')}</p>
        </div>
      )
      break
    case 'next':
      body = (
        <div className="space-y-4">
          <ul className="divide-y divide-line-soft rounded-xl border border-line">
            {NEXT.map(({ key, to, icon: Icon }) => (
              <li key={key}>
                <Link to={to} onClick={close} className="flex items-center gap-3 px-4 py-3 hover:bg-line-soft/60">
                  <Icon className="size-4 shrink-0 text-muted" aria-hidden />
                  <div className="min-w-0">
                    <div className="text-sm text-ink">{t(`setup.next.${key}.title`)}</div>
                    <div className="mt-0.5 text-xs text-muted">{t(`setup.next.${key}.hint`)}</div>
                  </div>
                </Link>
              </li>
            ))}
          </ul>
          {session.console_url && (
            <div>
              <CopyValue label={t('setup.next.share')} value={session.console_url} />
              <p className="mt-1 text-xs text-muted">{t('setup.next.shareHint')}</p>
            </div>
          )}
          <p className="text-xs text-muted">{t('setup.next.reopen')}</p>
        </div>
      )
      break
  }

  return (
    <Dialog
      open
      wide
      onClose={close}
      title={t(`setup.${name}.title`, { company: session.workspace.name })}
      description={t(`setup.${name}.description`)}
      footer={
        <>
          {!last && (
            <Button variant="ghost" className="mr-auto" disabled={pending} onClick={close}>
              {t('setup.skip')}
            </Button>
          )}
          {step > 0 && (
            <Button variant="secondary" disabled={pending} onClick={() => setStep((n) => n - 1)}>
              {t('setup.back')}
            </Button>
          )}
          <Button variant="primary" disabled={pending || (step > 0 && !settings.data)} onClick={next}>
            {t(step === 0 ? 'setup.start' : last ? 'setup.done' : 'setup.next.button')}
          </Button>
        </>
      }
    >
      <div className="mb-5 flex gap-1.5" aria-label={t('setup.progress', { step: step + 1, total: STEPS.length })}>
        {STEPS.map((s, i) => (
          <span key={s} className={cx('h-1 flex-1 rounded-full', i <= step ? 'bg-flare' : 'bg-line')} />
        ))}
      </div>
      {session.mode === 'guest' && step > 0 && <p className="mb-4 text-xs text-muted">{t('demo.localOnly')}</p>}
      {body}
      <WriteError error={features.error || saveAlert.error || savePlugins.error} />
    </Dialog>
  )
}
