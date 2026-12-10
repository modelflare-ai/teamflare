import { ArrowRight, CheckCircle2, ChevronRight, Sparkles } from 'lucide-react'
import type { ReactNode } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CopyValue } from '@/components/copy-value'
import { Dialog, WriteError } from '@/components/dialog'
import { TimezoneSelect } from '@/components/timezone-select'
import { Badge, Button, Card, PageHeader, Query, Switch, WriteButton } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { Features, Integration, SignInSettings, Wallet, WorkspaceSettings } from '@/lib/types'
import { ChannelsCard } from '../channels'
import { BalanceAlertDialog } from '../forms'
import { SetupGuide } from '../setup-guide'
import { connectorName } from '../labels'
import { IntegrationRow, SettingsDialog } from './integrations'

/** One setting: what it does on the left, its control on the right. */
function Row(props: { title: string; description: ReactNode; control?: ReactNode }) {
  return (
    <li className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 py-4 first:pt-0 last:pb-0">
      {/* A switch stays beside the text; a wide control, such as the time zone, goes under it on a phone. */}
      <div className="min-w-0 flex-1 basis-48">
        <div className="text-sm font-medium text-ink">{props.title}</div>
        <div className="mt-1 max-w-2xl text-xs leading-5 text-muted">{props.description}</div>
      </div>
      {props.control && <div className="max-w-full shrink-0 pt-0.5">{props.control}</div>}
    </li>
  )
}

/** A link to the page where something is set, inline in a description. */
function Goto({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="inline-flex items-center gap-0.5 text-ink hover:underline">
      {children}
      <ArrowRight className="size-3" aria-hidden />
    </Link>
  )
}

/** Settings kept on their own pages; each row opens that page. */
const ELSEWHERE = [
  { key: 'departments', to: '/departments' },
  { key: 'members', to: '/members' },
  { key: 'redaction', to: '/redaction' },
  { key: 'integrations', to: '/integrations' },
  { key: 'plugins', to: '/plugins' },
] as const

/**
 * The workspace's settings: which company this is, the switches that apply
 * to everyone at once, notifications, and links to what is set on its own
 * page (department budgets, masking rules and the like). Turning secret
 * checking off asks first, since requests then go out unchecked.
 */
export function SettingsPage() {
  const { t } = useTranslation()
  const session = useSession()
  const settings = useApi<WorkspaceSettings>('settings')
  const features = useWrite((v: Partial<Features>) => api.put<Features>('settings/features', v))
  const signIn = useWrite((companyOnly: boolean) =>
    api.put<SignInSettings>('settings/sign-in', { company_only: companyOnly }),
  )
  const [confirmOff, setConfirmOff] = useState(false)
  const [guide, setGuide] = useState(false)
  // In the demo the switches work too; the changes stay in the page.
  const locked = features.isPending

  return (
    <>
      <PageHeader
        title={t('settings.title')}
        description={t('settings.description')}
        actions={
          <Button icon={Sparkles} onClick={() => setGuide(true)}>
            {t('settings.guide')}
          </Button>
        }
      />
      {guide && <SetupGuide onClose={() => setGuide(false)} />}
      {session.mode === 'guest' && <p className="mb-4 text-xs text-muted">{t('demo.localOnly')}</p>}
      <Query query={settings} rows={8}>
        {(s) => (
          <div className="space-y-5">
            <WorkspaceCard
              zone={s.features.report_timezone}
              disabled={locked}
              onZone={(zone) => features.mutate({ report_timezone: zone })}
            />

            <Card title={t('settings.features.title')} description={t('settings.features.description')}>
              <ul className="divide-y divide-line-soft">
                <Row
                  title={t('settings.features.redaction')}
                  description={
                    <>
                      {t(s.features.redaction ? 'settings.features.redactionOn' : 'settings.features.redactionOff')}{' '}
                      {s.features.redaction && <Goto to="/redaction">{t('settings.features.redactionRules')}</Goto>}
                    </>
                  }
                  control={
                    <Switch
                      label={t('settings.features.redaction')}
                      checked={s.features.redaction}
                      disabled={locked}
                      onChange={(on) => (on ? features.mutate({ redaction: true }) : setConfirmOff(true))}
                    />
                  }
                />
                <Row
                  title={t('settings.features.usageLabels')}
                  description={t('settings.features.usageLabelsHint')}
                  control={
                    <Switch
                      label={t('settings.features.usageLabels')}
                      checked={s.features.usage_labels}
                      disabled={locked}
                      onChange={(on) => features.mutate({ usage_labels: on })}
                    />
                  }
                />
              </ul>
            </Card>

            <Card title={t('settings.access.title')} description={t('settings.access.description')}>
              <ul className="divide-y divide-line-soft">
                <Row
                  title={t('settings.access.memberKeys')}
                  description={
                    <>
                      {t(s.features.member_keys ? 'settings.access.memberKeysOn' : 'settings.access.memberKeysOff')}{' '}
                      {!s.features.member_keys && <Goto to="/keys">{t('settings.access.keysPage')}</Goto>}
                    </>
                  }
                  control={
                    <Switch
                      label={t('settings.access.memberKeys')}
                      checked={s.features.member_keys}
                      disabled={locked}
                      onChange={(on) => features.mutate({ member_keys: on })}
                    />
                  }
                />
                <CompanySignInRow value={s.sign_in} disabled={signIn.isPending} onChange={(on) => signIn.mutate(on)} />
              </ul>
              {(features.error || signIn.error) && (
                <div className="mt-4">
                  <WriteError error={features.error || signIn.error} />
                </div>
              )}
            </Card>

            <NotificationsCard />

            <ChannelsCard />

            <Card title={t('settings.elsewhere.title')} description={t('settings.elsewhere.description')} flush>
              <ul className="divide-y divide-line-soft border-t border-line-soft">
                {ELSEWHERE.map((e) => (
                  <li key={e.key}>
                    <Link to={e.to} className="flex items-center justify-between gap-4 px-5 py-3 hover:bg-line-soft/60">
                      <div className="min-w-0">
                        <div className="text-sm text-ink">{t(`settings.elsewhere.${e.key}.title`)}</div>
                        <div className="mt-0.5 text-xs text-muted">{t(`settings.elsewhere.${e.key}.hint`)}</div>
                      </div>
                      <ChevronRight className="size-4 shrink-0 text-faint" aria-hidden />
                    </Link>
                  </li>
                ))}
              </ul>
            </Card>
          </div>
        )}
      </Query>

      <Dialog
        open={confirmOff}
        onClose={() => setConfirmOff(false)}
        title={t('settings.features.confirmTitle')}
        description={t('settings.features.confirmBody')}
        footer={
          <>
            <Button variant="secondary" onClick={() => setConfirmOff(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              onClick={() => {
                setConfirmOff(false)
                features.mutate({ redaction: false })
              }}
            >
              {t('settings.features.confirmOff')}
            </Button>
          </>
        }
      />
    </>
  )
}

/** Which company this console manages, and the addresses to hand out. */
function WorkspaceCard(props: { zone: string; disabled: boolean; onZone: (zone: string) => void }) {
  const { t } = useTranslation()
  const session = useSession()
  const ws = session.workspace
  const status =
    session.mode === 'guest'
      ? t('settings.workspace.demo')
      : session.hosted
        ? t('settings.workspace.hosted')
        : t('settings.workspace.connected')
  return (
    <Card title={t('settings.workspace.title')} description={t('settings.workspace.description')}>
      <dl className="grid gap-x-8 gap-y-3 text-sm sm:grid-cols-3">
        <div>
          <dt className="text-xs text-muted">{t('settings.workspace.name')}</dt>
          <dd className="mt-0.5 font-medium text-ink">{ws.name}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">{t('settings.workspace.keyPrefix')}</dt>
          <dd className="mt-0.5 font-mono text-[13px] text-ink">{ws.key_prefix || '—'}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted">{t('settings.workspace.status')}</dt>
          <dd className="mt-0.5 inline-flex items-center gap-1 text-ink">
            {session.mode !== 'guest' && <CheckCircle2 className="size-3.5 text-ok" aria-hidden />}
            {status}
          </dd>
        </div>
      </dl>
      <div className="mt-5 grid gap-4 lg:grid-cols-2">
        {ws.api_base_url && (
          <div>
            <CopyValue label={t('settings.workspace.apiBaseUrl')} value={ws.api_base_url} />
            <p className="mt-1 text-xs text-muted">{t('settings.workspace.apiBaseUrlHint')}</p>
          </div>
        )}
        {session.console_url && (
          <div>
            <CopyValue
              label={t(session.hosted ? 'integrations.modelflare.companyUrl' : 'integrations.modelflare.consoleUrl')}
              value={session.console_url}
            />
            <p className="mt-1 text-xs text-muted">
              {t(session.hosted ? 'integrations.modelflare.companyUrlHint' : 'integrations.modelflare.consoleUrlHint')}
            </p>
          </div>
        )}
      </div>
      <ul className="mt-5 border-t border-line-soft pt-4">
        <Row
          title={t('settings.workspace.timezone')}
          description={props.zone ? t('settings.workspace.timezoneHint') : t('settings.workspace.timezoneUnset')}
          control={
            <div className="w-full sm:w-60">
              <TimezoneSelect value={props.zone} disabled={props.disabled} onChange={props.onZone} />
            </div>
          }
        />
      </ul>
    </Card>
  )
}

/**
 * Only company sign-ins admit people. It needs one connected, and only the
 * owner decides, as with the sign-in integrations themselves.
 */
function CompanySignInRow(props: { value: SignInSettings; disabled: boolean; onChange: (on: boolean) => void }) {
  const { t } = useTranslation()
  const session = useSession()
  const owner = session.mode === 'guest' || session.user?.role === 'owner'
  const ready = props.value.providers.length > 0
  const providers = props.value.providers.map((p) => connectorName(t, p)).join(t('common.listSeparator'))
  return (
    <Row
      title={t('settings.access.companyOnly')}
      description={
        <>
          {ready ? t('settings.access.companyOnlyHint', { providers }) : t('settings.access.companyOnlyNone')}{' '}
          {!ready && <Goto to="/integrations">{t('settings.access.integrationsPage')}</Goto>}
          {ready && !owner && <span className="block">{t('settings.access.ownerOnly')}</span>}
        </>
      }
      control={
        <Switch
          label={t('settings.access.companyOnly')}
          checked={ready && props.value.company_only}
          disabled={props.disabled || !owner || !ready}
          onChange={props.onChange}
        />
      }
    />
  )
}

/**
 * Who is told what, and where: emails to the people concerned, and the same
 * alerts pushed to every connected channel (webhook, Slack, Feishu and the
 * rest), which are set up here as on the integrations page.
 */
function NotificationsCard() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useApi<Wallet>('wallet')
  const integrations = useApi<Integration[]>('integrations')
  const [editing, setEditing] = useState(false)
  const [open, setOpen] = useState<Integration | null>(null)
  const below = wallet.data?.alert_below_usd ?? 0
  const channels = (integrations.data ?? []).filter((i) => i.category === 'notify')
  return (
    <Card title={t('settings.notify.title')} description={t('settings.notify.description')}>
      <ul className="divide-y divide-line-soft">
        <Row
          title={t('settings.notify.balance')}
          description={
            wallet.data
              ? below > 0
                ? t('settings.notify.balanceOn', { amount: f.usd0(below) })
                : t('settings.notify.balanceOff')
              : '…'
          }
          control={
            <WriteButton disabled={!wallet.data} onClick={() => setEditing(true)}>
              {t('settings.notify.edit')}
            </WriteButton>
          }
        />
        <Row
          title={t('settings.notify.budget')}
          description={t('settings.notify.budgetHint')}
          control={<Badge>{t('settings.notify.always')}</Badge>}
        />
      </ul>
      <div className="mt-5 border-t border-line-soft pt-4">
        <div className="text-sm font-medium text-ink">{t('settings.notify.channels')}</div>
        <p className="mt-1 max-w-2xl text-xs leading-5 text-muted">{t('settings.notify.channelsHint')}</p>
        {integrations.error ? (
          <div className="mt-3">
            <WriteError error={integrations.error} />
          </div>
        ) : (
          <ul className="mt-4 divide-y divide-line-soft">
            {channels.map((i) => (
              <IntegrationRow key={i.id} integration={i} onOpen={() => setOpen(i)} />
            ))}
          </ul>
        )}
      </div>
      {editing && <BalanceAlertDialog current={below} open onClose={() => setEditing(false)} />}
      {open && <SettingsDialog integration={open} onClose={() => setOpen(null)} />}
    </Card>
  )
}
