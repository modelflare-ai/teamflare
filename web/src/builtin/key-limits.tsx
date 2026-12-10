import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import { Button, Switch } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { ApiKey, KeyLimitsBody, Model, WorkspaceSettings } from '@/lib/types'
import { modelsOnRoutes, RouteFields, useGroups, useKeyRoute } from './routes'
import { ChannelKeyFields, useChannelOptions, useChannels } from './channels'

/** YYYY-MM-DD of a time, in the browser's zone, for a date input. */
function dateInput(iso: string): string {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** The last second of a YYYY-MM-DD day in the browser's zone, Unix seconds. */
function endOfDay(day: string): number {
  return Math.floor(new Date(`${day}T23:59:59`).getTime() / 1000)
}

const IPV4 = /^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}(\/(3[0-2]|[12]?\d))?$/
const IPV6 = /^[0-9a-f:]*:[0-9a-f:.]*(\/(12[0-8]|1[01]\d|[1-9]?\d))?$/i

/** An IP address or CIDR range, as Modelflare accepts it. */
export function isIpOrCidr(v: string): boolean {
  return IPV4.test(v) || IPV6.test(v)
}

/**
 * Form state for a key's limits: empty for a new key, or a key's own.
 * body sends what differs from the key, so an unchanged limit is not
 * written again and an expired key's past date is not sent back.
 */
export function useKeyLimits(k?: ApiKey) {
  const initial = {
    limit: k?.limit_usd ? String(k.limit_usd) : '',
    expires: k?.expires_at ? dateInput(k.expires_at) : '',
    models: k?.models ?? [],
    ips: (k?.allowed_ips ?? []).join('\n'),
  }
  const [limit, setLimit] = useState(initial.limit)
  const [expires, setExpires] = useState(initial.expires)
  const [models, setModels] = useState<string[]>(initial.models)
  const [ips, setIps] = useState(initial.ips)
  const ipList = ips
    .split(/[\s,，]+/)
    .map((s) => s.trim())
    .filter(Boolean)
  const limitValue = Number(limit)
  const badLimit = limit.trim() !== '' && (!Number.isFinite(limitValue) || limitValue <= 0)
  const badIp = ipList.find((ip) => !isIpOrCidr(ip))
  const body = (): Partial<KeyLimitsBody> => {
    const out: Partial<KeyLimitsBody> = {}
    if (limit !== initial.limit) out.limit_usd = limit.trim() ? limitValue : 0
    if (expires !== initial.expires) out.expires_at = expires ? endOfDay(expires) : 0
    if (models.join('\n') !== initial.models.join('\n')) out.models = models
    if (ipList.join('\n') !== initial.ips) out.allowed_ips = ipList
    return out
  }
  const reset = () => {
    setLimit(initial.limit)
    setExpires(initial.expires)
    setModels(initial.models)
    setIps(initial.ips)
  }
  return {
    reset,
    limit,
    setLimit,
    expires,
    setExpires,
    models,
    setModels,
    ips,
    setIps,
    badLimit,
    badIp,
    invalid: badLimit || Boolean(badIp),
    body,
  }
}

type KeyLimitsState = ReturnType<typeof useKeyLimits>

/** A searchable checklist of models; none chosen allows them all. */
export function ModelPicker(props: {
  options: string[]
  value: string[]
  onChange: (v: string[]) => void
  label: string
  hint: string
}) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('')
  const toggle = (id: string) =>
    props.onChange(props.value.includes(id) ? props.value.filter((m) => m !== id) : [...props.value, id])
  // A model chosen before that is no longer offered stays listed, so it can be cleared.
  const all = [...props.options, ...props.value.filter((m) => !props.options.includes(m))]
  const visible = all.filter((m) => m.toLowerCase().includes(filter.trim().toLowerCase()))
  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs font-medium text-ink-soft">{props.label}</span>
        <span className="text-xs text-muted">
          {props.value.length === 0
            ? t('departments.allModels')
            : t('forms.modelsChosen', { count: props.value.length })}
        </span>
      </div>
      <p className="text-xs text-muted">{props.hint}</p>
      <TextInput
        type="search"
        aria-label={t('forms.filterModels')}
        placeholder={t('forms.filterModels')}
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <div className="max-h-40 overflow-y-auto rounded-lg border border-line p-1">
        {visible.map((m) => (
          <label
            key={m}
            className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-xs hover:bg-canvas"
          >
            <input type="checkbox" checked={props.value.includes(m)} onChange={() => toggle(m)} />
            <span className="font-mono">{m}</span>
          </label>
        ))}
      </div>
    </div>
  )
}

/**
 * Spending limit, expiry, models and addresses of a key. noModels, when
 * set, says why the key takes no model list in place of the picker.
 */
export function KeyLimitFields(props: { state: KeyLimitsState; models: string[]; spent?: number; noModels?: string }) {
  const { t } = useTranslation()
  const f = useFormat()
  const s = props.state
  return (
    <>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field
          label={t('keyLimits.limit')}
          hint={props.spent ? t('keyLimits.limitHintSpent', { spent: f.usd(props.spent) }) : t('keyLimits.limitHint')}
        >
          {(id) => (
            <TextInput
              id={id}
              type="number"
              min={0}
              step="1"
              inputMode="decimal"
              placeholder={t('keyLimits.noLimit')}
              value={s.limit}
              onChange={(e) => s.setLimit(e.target.value)}
            />
          )}
        </Field>
        <Field label={t('keyLimits.expires')} hint={t('keyLimits.expiresHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="date"
              min={dateInput(new Date().toISOString())}
              value={s.expires}
              onChange={(e) => s.setExpires(e.target.value)}
            />
          )}
        </Field>
      </div>
      {s.badLimit && <p className="text-xs text-bad">{t('keyLimits.badLimit')}</p>}
      {props.noModels && s.models.length === 0 ? (
        <p className="rounded-lg bg-canvas px-3 py-2 text-xs text-muted">{props.noModels}</p>
      ) : (
        <ModelPicker
          options={props.models}
          value={s.models}
          onChange={s.setModels}
          label={t('keyLimits.models')}
          hint={t('keyLimits.modelsHint')}
        />
      )}
      <Field label={t('keyLimits.ips')} hint={t('keyLimits.ipsHint')}>
        {(id) => (
          <textarea
            id={id}
            rows={3}
            spellCheck={false}
            placeholder="203.0.113.7&#10;198.51.100.0/24"
            value={s.ips}
            onChange={(e) => s.setIps(e.target.value)}
            className={`${inputClass} h-auto py-2 font-mono text-xs`}
          />
        )}
      </Field>
      {s.badIp && <p className="text-xs text-bad">{t('keyLimits.badIp', { value: s.badIp })}</p>}
    </>
  )
}

/**
 * Renames a key, turns it on or off and changes its route and limits.
 * Administrators only: a member could otherwise lift the limits set on
 * their keys. enterpriseWide is a key of no member: as a smart key it may
 * call every model, Modelflare honors no model list on it.
 */
export function EditKeyDialog(props: { apiKey: ApiKey; enterpriseWide?: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const k = props.apiKey
  const [name, setName] = useState(k.name)
  const [enabled, setEnabled] = useState(k.status !== 'disabled')
  const limits = useKeyLimits(k)
  const groups = useGroups(true)
  const route = useKeyRoute(groups.data ?? [], k)
  const allModels = useApi<Model[]>('models')
  const models = modelsOnRoutes(allModels.data ?? [], route.routes)
  const settings = useApi<WorkspaceSettings>('settings')
  // With member keys on, the member can revoke this key and make another
  // without these limits; their budget and department models still hold.
  const memberCanReplace = !props.enterpriseWide && settings.data?.features.member_keys
  // A key on a self-built channel has the channel's pricing group, not a route.
  const channels = useChannels(Boolean(k.channel))
  const onChannel = channels.data?.find((c) => c.id === k.channel)
  const channelOptions = useChannelOptions(k.channel ?? '', Boolean(k.channel))
  const [channelGroup, setChannelGroup] = useState(k.group)
  const save = useWrite((body: object) => api.patch<ApiKey>(`keys/${encodeURIComponent(k.id)}`, body))
  const submit = () => {
    const body: Record<string, unknown> = k.channel
      ? { ...limits.body(), ...(channelGroup !== k.group ? { group: channelGroup } : {}) }
      : { ...route.body(false), ...limits.body() }
    if (name.trim() !== k.name) body.name = name.trim()
    if (enabled !== (k.status !== 'disabled')) body.enabled = enabled
    if (Object.keys(body).length === 0) {
      props.onClose()
      return
    }
    save.mutate(body, { onSuccess: props.onClose })
  }
  return (
    <Dialog
      open
      wide
      onClose={props.onClose}
      title={t('keyLimits.editTitle', { name: k.name })}
      description={t('keyLimits.editDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={!name.trim() || limits.invalid || (!k.channel && route.invalid) || save.isPending}
            onClick={submit}
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <div className="grid items-end gap-3 sm:grid-cols-[1fr_auto]">
        <Field label={t('keys.name')}>
          {(id) => <TextInput id={id} maxLength={50} value={name} onChange={(e) => setName(e.target.value)} />}
        </Field>
        <label className="flex h-9 items-center gap-2 text-sm text-ink">
          <Switch label={t('keyLimits.enabled')} checked={enabled} onChange={setEnabled} />
          {t('keyLimits.enabled')}
        </label>
      </div>
      {(k.status === 'expired' || k.status === 'exhausted') && enabled && (
        <p className="rounded-lg bg-warn-soft px-3 py-2 text-xs text-warn">{t(`keyLimits.${k.status}Hint`)}</p>
      )}
      {k.channel ? (
        <ChannelKeyFields
          channel={onChannel}
          options={channelOptions.data}
          group={channelGroup}
          onGroup={setChannelGroup}
        />
      ) : (
        <RouteFields state={route} groups={groups.data ?? []} />
      )}
      <KeyLimitFields
        state={limits}
        models={k.channel ? (channelOptions.data?.models ?? k.models) : models}
        spent={k.spend_usd}
        noModels={
          k.channel
            ? k.channel_kind === 'sub2api'
              ? t('channels.modelsByGroup')
              : undefined
            : props.enterpriseWide && route.smart
              ? t('routes.enterpriseSmartModels')
              : undefined
        }
      />
      {memberCanReplace && (
        <p className="rounded-lg bg-canvas px-3 py-2 text-xs text-muted">{t('keyLimits.memberCanReplace')}</p>
      )}
      <WriteError error={save.error} />
    </Dialog>
  )
}

/** Spend, with the key's limit after it when it has one. */
export function KeySpend({ k }: { k: ApiKey }) {
  const f = useFormat()
  return (
    <span className="whitespace-nowrap tabular-nums">
      {f.usd(k.spend_usd)}
      {k.limit_usd !== null && (
        <span className="text-faint">
          {' '}
          / {Number.isInteger(k.limit_usd) ? f.usd0(k.limit_usd) : f.usd(k.limit_usd)}
        </span>
      )}
    </span>
  )
}

/** One line under a key's name: when it expires and what it is limited to. */
export function KeyNotes({ k }: { k: ApiKey }) {
  const { t } = useTranslation()
  const f = useFormat()
  const notes: { text: string; title?: string }[] = []
  // A key on a self-built channel: where its requests go, to copy into tools.
  if (k.channel) {
    notes.push({
      text: t('channels.keyAddress', { name: k.channel_name, url: k.base_url }),
      title: t('channels.keyNote', { name: k.channel_name }),
    })
  }
  if (k.expires_at) notes.push({ text: t('keyLimits.expiresOn', { date: f.date(k.expires_at) }) })
  if (k.models.length > 0) {
    notes.push({ text: t('keyLimits.modelsNote', { count: k.models.length }), title: k.models.join('\n') })
  }
  if (k.allowed_ips.length > 0) {
    notes.push({ text: t('keyLimits.ipsNote', { count: k.allowed_ips.length }), title: k.allowed_ips.join('\n') })
  }
  if (notes.length === 0) return null
  return (
    <div className="mt-0.5 text-[11px] font-normal text-muted">
      {notes.map((n, i) => (
        <span key={n.text} title={n.title}>
          {i > 0 && ' · '}
          {n.text}
        </span>
      ))}
    </div>
  )
}
