import { TriangleAlert, CheckCircle2, KeyRound, Plug, RefreshCw, Send, Settings2, Unplug } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import { Badge, Button, Card, PageHeader, Query, WriteButton } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { ConnectorField, Integration, SyncRun } from '@/lib/types'
import { connectorName } from '../labels'
import { CopyValue } from '@/components/copy-value'

const CATEGORIES = ['login', 'directory', 'notify'] as const

function path(i: Integration, action = '') {
  return `integrations/${i.category}/${encodeURIComponent(i.id)}${action}`
}

function FieldInput(props: {
  field: ConnectorField
  value: string
  saved: boolean
  onChange: (v: string) => void
  id: string
}) {
  const { t } = useTranslation()
  const { field, value, saved, onChange, id } = props
  const placeholder = saved ? t('integrations.secretSaved') : undefined
  switch (field.kind) {
    case 'select':
      return (
        <select id={id} value={value} onChange={(e) => onChange(e.target.value)} className={inputClass}>
          {(field.options ?? []).map((o) => (
            <option key={o} value={o}>
              {t(`integrations.options.${o}`, { defaultValue: o })}
            </option>
          ))}
        </select>
      )
    case 'textarea':
    case 'secret_textarea':
      return (
        <textarea
          id={id}
          rows={5}
          value={value}
          placeholder={placeholder}
          spellCheck={false}
          onChange={(e) => onChange(e.target.value)}
          className={`${inputClass} h-auto py-2 font-mono text-xs`}
        />
      )
    default:
      return (
        <TextInput
          id={id}
          type={field.kind === 'secret' ? 'password' : field.kind === 'url' ? 'url' : 'text'}
          autoComplete="off"
          value={value}
          placeholder={placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      )
  }
}

function RunSummary({ run }: { run: SyncRun }) {
  const { t } = useTranslation()
  const f = useFormat()
  return (
    <div className="space-y-1.5 rounded-lg bg-canvas p-3 text-xs">
      <div className="font-medium text-ink">{t('integrations.lastRun', { time: f.relative(run.finished_at) })}</div>
      {run.error ? (
        <p className="text-bad">{run.error}</p>
      ) : (
        <p className="text-ink-soft">
          {t('integrations.runCounts', {
            people: run.people,
            created: run.created,
            linked: run.linked,
            updated: run.updated,
            disabled: run.disabled,
            enabled: run.enabled,
          })}
        </p>
      )}
      {(run.problems ?? []).length > 0 && (
        <ul className="list-inside list-disc text-warn">
          {[...new Set(run.problems)].map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

/** Sets up one integration: the values to copy, its fields, and its token. */
export function SettingsDialog({ integration: i, onClose }: { integration: Integration; onClose: () => void }) {
  const { t } = useTranslation()
  const name = connectorName(t, i.id)
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(i.fields.map((f) => [f.key, i.config?.[f.key] ?? f.default ?? ''])),
  )
  const [token, setToken] = useState<string | null>(null)
  const [confirmRemove, setConfirmRemove] = useState(false)
  const save = useWrite((config: Record<string, string>) =>
    api.put<{ status: string; token?: string }>(path(i), { config }),
  )
  const remove = useWrite(() => api.del(path(i)))
  const rotate = useWrite(() => api.post<{ token: string }>(path(i, '/token')))
  const connected = i.status === 'connected'
  const secretsSet = new Set(i.secrets_set ?? [])
  const missing = i.fields.some(
    (f) => f.required && !values[f.key]?.trim() && !(secretsSet.has(f.key) && f.kind.startsWith('secret')),
  )
  const scim = Boolean(i.shows?.scim_url)

  if (token) {
    return (
      <Dialog
        open
        onClose={onClose}
        title={t('integrations.tokenTitle')}
        description={t('integrations.tokenDescription', { name })}
        footer={
          <Button variant="primary" onClick={onClose}>
            {t('common.done')}
          </Button>
        }
      >
        {i.shows?.scim_url && <CopyValue label={t('integrations.shows.scim_url')} value={i.shows.scim_url} />}
        <CopyValue label={t('integrations.token')} value={token} />
      </Dialog>
    )
  }

  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={connected ? t('integrations.settingsTitle', { name }) : t('integrations.connectTitle', { name })}
      description={t(`integrations.guides.${i.category}.${i.id}`, {
        defaultValue: t(`integrations.guides.${i.category}.default`),
      })}
      footer={
        confirmRemove ? (
          <>
            <span className="mr-auto text-xs text-bad">{t('integrations.removeConfirm', { name })}</span>
            <Button onClick={() => setConfirmRemove(false)}>{t('common.cancel')}</Button>
            <Button
              variant="flare"
              disabled={remove.isPending}
              onClick={() => remove.mutate(undefined, { onSuccess: onClose })}
            >
              {t('integrations.remove')}
            </Button>
          </>
        ) : (
          <>
            {connected && (
              <Button variant="ghost" icon={Unplug} className="mr-auto" onClick={() => setConfirmRemove(true)}>
                {t('integrations.remove')}
              </Button>
            )}
            {connected && scim && (
              <Button
                icon={KeyRound}
                disabled={rotate.isPending}
                onClick={() => rotate.mutate(undefined, { onSuccess: (r) => setToken(r.token) })}
              >
                {t('integrations.newToken')}
              </Button>
            )}
            <Button onClick={onClose}>{t('common.cancel')}</Button>
            <Button
              variant="primary"
              disabled={missing || save.isPending}
              onClick={() =>
                save.mutate(values, {
                  onSuccess: (r) => (r.token ? setToken(r.token) : onClose()),
                })
              }
            >
              {connected ? t('common.save') : t('integrations.connect')}
            </Button>
          </>
        )
      }
    >
      {Object.entries(i.shows ?? {}).map(([key, value]) => (
        <CopyValue key={key} label={t(`integrations.shows.${key}`)} value={value} />
      ))}
      {i.fields.map((field) => (
        <Field
          key={field.key}
          label={
            <>
              {t(`integrations.fields.${field.key}`, { defaultValue: field.key })}
              {!field.required && <span className="ml-1 font-normal text-faint">{t('integrations.optional')}</span>}
            </>
          }
          hint={t(`integrations.hints.${i.id}.${field.key}`, {
            defaultValue: t(`integrations.hints.any.${field.key}`, { defaultValue: '' }),
          })}
        >
          {(id) => (
            <FieldInput
              id={id}
              field={field}
              value={values[field.key] ?? ''}
              saved={secretsSet.has(field.key)}
              onChange={(v) => setValues((s) => ({ ...s, [field.key]: v }))}
            />
          )}
        </Field>
      ))}
      {scim && !connected && <p className="text-xs text-muted">{t('integrations.tokenAfterConnect')}</p>}
      {i.last_run && <RunSummary run={i.last_run} />}
      <WriteError error={save.error ?? remove.error ?? rotate.error} />
    </Dialog>
  )
}

/** Status, a note after a sync or test, and both actions of an integration. */
function useIntegration(i: Integration) {
  const { t } = useTranslation()
  const session = useSession()
  const [note, setNote] = useState<string | null>(null)
  const sync = useWrite(() => api.post<SyncRun>(path(i, '/sync')))
  const test = useWrite(() => api.post(path(i, '/test')))
  return {
    note,
    connected: i.status === 'connected',
    locked: session.mode === 'admin' && i.owner_only && session.user?.role !== 'owner',
    failed: Boolean(i.last_run?.error || i.last_delivery?.error),
    sync,
    test,
    runSync: () =>
      sync.mutate(undefined, {
        onSuccess: (run) =>
          setNote(
            run.error ??
              t('integrations.runCounts', {
                people: run.people,
                created: run.created,
                linked: run.linked,
                updated: run.updated,
                disabled: run.disabled,
                enabled: run.enabled,
              }),
          ),
        onError: (e) => setNote(e.message),
      }),
    runTest: () =>
      test.mutate(undefined, {
        onSuccess: () => setNote(t('integrations.testSent')),
        onError: (e) => setNote(e.message),
      }),
  }
}

function IntegrationStatus({ integration: i }: { integration: Integration }) {
  const { t } = useTranslation()
  const f = useFormat()
  if (i.status !== 'connected') return <span className="text-xs text-faint">{t('integrations.available')}</span>
  if (i.last_run?.error || i.last_delivery?.error) {
    return (
      <span className="inline-flex items-center gap-1 text-xs text-bad">
        <TriangleAlert className="size-3.5" aria-hidden />
        {i.last_run?.error ? t('integrations.syncFailed') : t('integrations.deliveryFailed')}
      </span>
    )
  }
  return (
    <span className="inline-flex items-center gap-1 text-xs text-ok">
      <CheckCircle2 className="size-3.5" aria-hidden />
      {i.synced_at
        ? t('integrations.synced', { count: i.synced_users ?? 0, time: f.relative(i.synced_at) })
        : t('integrations.connected')}
    </span>
  )
}

/** Connect or open the settings, sync now, send a test. */
function IntegrationActions(props: {
  integration: Integration
  state: ReturnType<typeof useIntegration>
  onOpen: () => void
}) {
  const { t } = useTranslation()
  const { integration: i, state: s } = props
  return (
    <>
      <span title={s.locked ? t('integrations.ownerOnly') : undefined} className="inline-flex">
        <WriteButton variant="ghost" icon={s.connected ? Settings2 : Plug} disabled={s.locked} onClick={props.onOpen}>
          {s.connected ? t('integrations.settings') : t('integrations.connect')}
        </WriteButton>
      </span>
      {s.connected && i.pulls && !s.locked && (
        <WriteButton variant="ghost" icon={RefreshCw} disabled={s.sync.isPending} onClick={s.runSync}>
          {s.sync.isPending ? t('integrations.syncing') : t('integrations.syncNow')}
        </WriteButton>
      )}
      {s.connected && i.category === 'notify' && (
        <WriteButton variant="ghost" icon={Send} disabled={s.test.isPending} onClick={s.runTest}>
          {t('integrations.test')}
        </WriteButton>
      )}
    </>
  )
}

function IntegrationCard({ integration: i, onOpen }: { integration: Integration; onOpen: () => void }) {
  const { t } = useTranslation()
  const s = useIntegration(i)
  return (
    <Card>
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="font-medium text-ink">{connectorName(t, i.id)}</div>
          <div className="mt-0.5 text-xs text-muted">{t(`integrations.protocols.${i.id}`, { defaultValue: '' })}</div>
        </div>
        <Badge tone={i.region === 'cn' ? 'flare' : 'neutral'}>{t(`integrations.regions.${i.region}`)}</Badge>
      </div>
      <div className="mt-4 space-y-2">
        <IntegrationStatus integration={i} />
        {s.note && <p className="text-xs text-ink-soft">{s.note}</p>}
        <div className={i.id === 'modelflare' ? 'hidden' : 'flex flex-wrap items-center gap-1.5'}>
          <IntegrationActions integration={i} state={s} onOpen={onOpen} />
        </div>
      </div>
    </Card>
  )
}

/** One integration as a row of a list, for a card that lists a few. */
export function IntegrationRow({ integration: i, onOpen }: { integration: Integration; onOpen: () => void }) {
  const { t } = useTranslation()
  const s = useIntegration(i)
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <div className="flex items-center gap-2 text-sm font-medium text-ink">
          {connectorName(t, i.id)}
          <IntegrationStatus integration={i} />
        </div>
        <div className="mt-0.5 text-xs text-muted">
          {s.note ?? t(`integrations.protocols.${i.id}`, { defaultValue: '' })}
        </div>
      </div>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5">
        <IntegrationActions integration={i} state={s} onOpen={onOpen} />
      </div>
    </li>
  )
}

export function IntegrationsPage() {
  const { t } = useTranslation()
  const integrations = useApi<Integration[]>('integrations')
  const [open, setOpen] = useState<Integration | null>(null)
  return (
    <>
      <PageHeader title={t('integrations.title')} description={t('integrations.description')} />
      <Query query={integrations} rows={8}>
        {(list) => (
          <div className="space-y-6">
            {CATEGORIES.map((cat) => (
              <section key={cat}>
                <h2 className="text-sm font-semibold text-ink">{t(`integrations.categories.${cat}.title`)}</h2>
                <p className="mt-0.5 mb-3 text-xs text-muted">{t(`integrations.categories.${cat}.description`)}</p>
                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                  {list
                    .filter((i) => i.category === cat)
                    .map((i) => (
                      <IntegrationCard key={`${i.category}-${i.id}`} integration={i} onOpen={() => setOpen(i)} />
                    ))}
                </div>
              </section>
            ))}
          </div>
        )}
      </Query>
      {open && <SettingsDialog integration={open} onClose={() => setOpen(null)} />}
    </>
  )
}
