import { ExternalLink, Plus, RefreshCw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import { Badge, Button, Card, Segmented, Select, WriteButton } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { ApiKey, Channel, ChannelKind, ChannelOptions } from '@/lib/types'

/**
 * Self-built channels: the company's own New API or sub2api, connected in
 * settings. Modelflare stays the default everywhere; these only add a place
 * keys can be made on. Without a channel none of this shows.
 */

/** The connected channels; none in the demo. */
export function useChannels(enabled = true) {
  const session = useSession()
  return useApi<Channel[]>('channels', undefined, enabled && session.mode !== 'guest')
}

/** A channel's pricing groups and models, for a key on it. */
export function useChannelOptions(id: string, enabled = true) {
  return useApi<ChannelOptions>(`channels/${encodeURIComponent(id)}/options`, undefined, enabled && id !== '')
}

export function kindName(kind: ChannelKind | undefined) {
  return kind === 'sub2api' ? 'sub2api' : 'New API'
}

/** Marks a key made on a self-built channel; nothing for a Modelflare key. */
export function ChannelTag({ k }: { k: ApiKey }) {
  const { t } = useTranslation()
  if (!k.channel) return null
  return (
    <span title={t('channels.keyNote', { name: k.channel_name })}>
      <Badge tone="neutral">
        {kindName(k.channel_kind)} · {k.channel_name}
      </Badge>
    </span>
  )
}

/** Where a new key is made: Modelflare first and chosen, then each channel. */
export function ChannelPicker(props: { channels: Channel[]; value: string; onChange: (id: string) => void }) {
  const { t } = useTranslation()
  if (props.channels.length === 0) return null
  return (
    <Field label={t('channels.picker')}>
      {(id) => (
        <select id={id} value={props.value} onChange={(e) => props.onChange(e.target.value)} className={inputClass}>
          <option value="">{t('channels.modelflareDefault')}</option>
          {props.channels.map((c) => (
            <option key={c.id} value={c.id}>
              {kindName(c.kind)} · {c.name}
            </option>
          ))}
        </select>
      )}
    </Field>
  )
}

/**
 * Filters a list by channel: all, Modelflare's only, or one channel's.
 * withAll is false where the list is one source at a time (the request log).
 */
export function ChannelFilter(props: {
  channels: Channel[]
  value: string
  onChange: (v: string) => void
  withAll?: boolean
}) {
  const { t } = useTranslation()
  if (props.channels.length === 0) return null
  const options = [
    ...(props.withAll === false ? [] : [{ value: '', label: t('channels.all') }]),
    { value: 'modelflare', label: 'Modelflare' },
    ...props.channels.map((c) => ({ value: c.id, label: c.name })),
  ]
  if (options.length <= 4) {
    return <Segmented label={t('channels.picker')} value={props.value} onChange={props.onChange} options={options} />
  }
  return <Select label={t('channels.picker')} value={props.value} onChange={props.onChange} options={options} />
}

/** The pricing group of a key on a channel, and what the key skips there. */
export function ChannelKeyFields(props: {
  channel: Channel | undefined
  options: ChannelOptions | undefined
  group: string
  onGroup: (g: string) => void
}) {
  const { t } = useTranslation()
  const groups = props.options?.groups ?? []
  const current = groups.find((g) => g.id === props.group)
  return (
    <div className="space-y-3 rounded-lg border border-line p-3">
      <Field label={t('channels.group')} hint={current?.description || t('channels.groupHint')}>
        {(id) => (
          <select id={id} value={props.group} onChange={(e) => props.onGroup(e.target.value)} className={inputClass}>
            {props.options?.kind !== 'sub2api' && <option value="">{t('channels.defaultGroup')}</option>}
            {props.options?.kind === 'sub2api' && !props.group && <option value="">{t('routes.chooseGroup')}</option>}
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.label}
                {g.ratio ? ` · ×${Number(g.ratio.toFixed(4))}` : ''}
              </option>
            ))}
          </select>
        )}
      </Field>
      <p className="text-xs text-muted">{t('channels.keyNote', { name: props.channel?.name ?? '' })}</p>
    </div>
  )
}

// ---- Settings ----

/**
 * The settings card: connected channels with their account, balance and
 * last sync, and adding one. Paying stays on Modelflare, so a channel shows
 * its balance and nothing more.
 */
export function ChannelsCard() {
  const { t } = useTranslation()
  const session = useSession()
  const channels = useChannels()
  const [adding, setAdding] = useState(false)
  const [params, setParams] = useSearchParams()
  const connected = params.get('channel') === 'connected'
  const failed = params.get('channel_error')
  // Back from approving on sub2api in another tab: show the new channel.
  const { refetch } = channels
  useEffect(() => {
    const refresh = () => void refetch()
    window.addEventListener('focus', refresh)
    return () => window.removeEventListener('focus', refresh)
  }, [refetch])
  const list = channels.data ?? []
  return (
    <Card
      title={t('channels.title')}
      description={t('channels.description')}
      actions={
        session.mode !== 'guest' && (
          <WriteButton icon={Plus} onClick={() => setAdding(true)}>
            {t('channels.add')}
          </WriteButton>
        )
      }
    >
      {(connected || failed) && (
        <div
          className={`mb-4 flex items-start justify-between gap-3 rounded-lg px-3 py-2 text-xs ${connected ? 'bg-ok-soft text-ok' : 'bg-bad-soft text-bad'}`}
        >
          <span>
            {connected
              ? t('channels.connected')
              : t(`errors.${failed}`, { defaultValue: t('channels.callbackError', { code: failed }) })}
          </span>
          <button
            type="button"
            className="shrink-0 underline"
            onClick={() => {
              params.delete('channel')
              params.delete('channel_error')
              setParams(params, { replace: true })
            }}
          >
            {t('common.close')}
          </button>
        </div>
      )}
      {channels.error ? (
        <WriteError error={channels.error} />
      ) : list.length === 0 ? (
        <p className="text-xs text-muted">{t(session.mode === 'guest' ? 'channels.demo' : 'channels.empty')}</p>
      ) : (
        <ul className="divide-y divide-line-soft">
          {list.map((c) => (
            <ChannelRow key={c.id} channel={c} />
          ))}
        </ul>
      )}
      {adding && <AddChannelDialog onClose={() => setAdding(false)} />}
    </Card>
  )
}

function ChannelRow({ channel: c }: { channel: Channel }) {
  const { t } = useTranslation()
  const f = useFormat()
  const [editing, setEditing] = useState(false)
  const [removing, setRemoving] = useState(false)
  const sync = useWrite(() => api.post<Channel>(`channels/${encodeURIComponent(c.id)}/sync`))
  const reauthorize = useAuthorize()
  const ending =
    c.authorized_until && new Date(c.authorized_until).getTime() - Date.now() < 5 * 24 * 3600 * 1000
      ? c.authorized_until
      : ''
  return (
    <li className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 py-4 first:pt-0 last:pb-0">
      <div className="min-w-0 flex-1 basis-64">
        <div className="flex flex-wrap items-center gap-2 text-sm font-medium text-ink">
          {c.name}
          <Badge>{kindName(c.kind)}</Badge>
          {c.error === 'reauthorize' ? (
            <Badge tone="bad">{t('channels.reauthorizeNeeded')}</Badge>
          ) : c.error ? (
            <Badge tone="warn">{t('channels.failing')}</Badge>
          ) : null}
        </div>
        <div className="mt-1 font-mono text-xs text-muted">{c.base_url}</div>
        <dl className="mt-2 flex flex-wrap gap-x-5 gap-y-1 text-xs text-ink-soft">
          {c.account && (
            <div>
              <dt className="inline text-muted">{t('channels.account')} </dt>
              <dd className="inline">{c.account}</dd>
            </div>
          )}
          {c.balance_usd !== undefined && (
            <div>
              <dt className="inline text-muted">{t('channels.balance')} </dt>
              <dd className="inline tabular-nums">{f.usd(c.balance_usd)}</dd>
            </div>
          )}
          <div>{t('channels.keys', { count: c.keys })}</div>
          <div className="text-muted">
            {c.synced_at ? t('channels.synced', { time: f.relative(c.synced_at) }) : t('channels.notSynced')}
          </div>
          {c.authorized_until && (
            <div className={ending ? 'text-warn' : 'text-muted'}>
              {t('channels.authorizedUntil', { date: f.date(c.authorized_until) })}
            </div>
          )}
        </dl>
        {c.error && c.error !== 'reauthorize' && (
          <p className="mt-2 text-xs break-words text-warn">{t('channels.lastError', { message: c.error })}</p>
        )}
        <WriteError error={sync.error ?? reauthorize.error} />
        {reauthorize.opened && <p className="mt-2 text-xs text-muted">{t('channels.authorizeOpened')}</p>}
      </div>
      <div className="flex flex-wrap gap-2">
        <WriteButton icon={RefreshCw} disabled={sync.isPending} onClick={() => sync.mutate(undefined)}>
          {t('channels.sync')}
        </WriteButton>
        {c.kind === 'sub2api' && (
          <WriteButton
            icon={ExternalLink}
            disabled={reauthorize.pending}
            onClick={() => reauthorize.run({ channel_id: c.id })}
          >
            {t('channels.reauthorize')}
          </WriteButton>
        )}
        <WriteButton onClick={() => setEditing(true)}>{t('channels.edit')}</WriteButton>
        <WriteButton variant="ghost" onClick={() => setRemoving(true)}>
          {t('channels.remove')}
        </WriteButton>
      </div>
      {editing && <EditChannelDialog channel={c} onClose={() => setEditing(false)} />}
      {removing && <RemoveChannelDialog channel={c} onClose={() => setRemoving(false)} />}
    </li>
  )
}

/**
 * Starts approving the console on sub2api: the approval page opens in a new
 * tab and comes back to settings. The tab is opened before asking the
 * console, so the browser does not block it.
 */
function useAuthorize() {
  const [opened, setOpened] = useState(false)
  const start = useWrite((body: object) => api.post<{ url: string }>('channels/authorize', body))
  return {
    opened,
    pending: start.isPending,
    error: start.error,
    run: (body: object) => {
      const tab = window.open('about:blank', '_blank')
      start.mutate(body, {
        onSuccess: (res) => {
          if (tab) tab.location.href = res.url
          else window.location.href = res.url
          setOpened(true)
        },
        onError: () => tab?.close(),
      })
    },
  }
}

function AddChannelDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const [kind, setKind] = useState<ChannelKind>('newapi')
  const [name, setName] = useState('')
  const [baseUrl, setBaseUrl] = useState('')
  const [token, setToken] = useState('')
  const add = useWrite((body: object) => api.post<Channel>('channels', body))
  const authorize = useAuthorize()
  const ready = name.trim() !== '' && /^https?:\/\/\S+$/.test(baseUrl.trim())
  return (
    <Dialog
      open
      onClose={onClose}
      wide
      title={t('channels.addTitle')}
      description={t('channels.addDescription')}
      footer={
        <>
          <Button onClick={onClose}>{authorize.opened ? t('common.done') : t('common.cancel')}</Button>
          {kind === 'newapi' ? (
            <Button
              variant="primary"
              disabled={!ready || !token.trim() || add.isPending}
              onClick={() =>
                add.mutate(
                  { kind, name: name.trim(), base_url: baseUrl.trim(), token: token.trim() },
                  { onSuccess: onClose },
                )
              }
            >
              {t('channels.connect')}
            </Button>
          ) : (
            <Button
              variant="primary"
              icon={ExternalLink}
              disabled={!ready || authorize.pending}
              onClick={() => authorize.run({ name: name.trim(), base_url: baseUrl.trim() })}
            >
              {t('channels.authorize')}
            </Button>
          )}
        </>
      }
    >
      <Segmented
        label={t('channels.kind')}
        value={kind}
        onChange={setKind}
        options={[
          { value: 'newapi', label: 'New API' },
          { value: 'sub2api', label: 'sub2api' },
        ]}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t('channels.name')} hint={t('channels.nameHint')}>
          {(id) => <TextInput id={id} maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />}
        </Field>
        <Field label={t('channels.baseUrl')} hint={t('channels.baseUrlHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="url"
              placeholder="https://api.example.com"
              value={baseUrl}
              onChange={(e) => setBaseUrl(e.target.value)}
            />
          )}
        </Field>
      </div>
      {kind === 'newapi' ? (
        <Field label={t('channels.token')} hint={t('channels.tokenHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="off"
              placeholder="nap_…"
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          )}
        </Field>
      ) : (
        <p className="rounded-lg bg-canvas px-3 py-2 text-xs leading-5 text-ink-soft">{t('channels.sub2apiHint')}</p>
      )}
      {authorize.opened && <p className="text-xs text-muted">{t('channels.authorizeOpened')}</p>}
      <WriteError error={add.error ?? authorize.error} />
    </Dialog>
  )
}

function EditChannelDialog({ channel: c, onClose }: { channel: Channel; onClose: () => void }) {
  const { t } = useTranslation()
  const [name, setName] = useState(c.name)
  const [token, setToken] = useState('')
  const save = useWrite((body: object) => api.patch<Channel>(`channels/${encodeURIComponent(c.id)}`, body))
  return (
    <Dialog
      open
      onClose={onClose}
      title={t('channels.editTitle', { name: c.name })}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={!name.trim() || save.isPending}
            onClick={() =>
              save.mutate(
                {
                  ...(name.trim() !== c.name ? { name: name.trim() } : {}),
                  ...(token.trim() ? { token: token.trim() } : {}),
                },
                { onSuccess: onClose },
              )
            }
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Field label={t('channels.name')}>
        {(id) => <TextInput id={id} maxLength={40} value={name} onChange={(e) => setName(e.target.value)} />}
      </Field>
      {c.kind === 'newapi' && (
        <Field label={t('channels.replaceToken')} hint={t('channels.replaceTokenHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="off"
              placeholder="nap_…"
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          )}
        </Field>
      )}
      <WriteError error={save.error} />
    </Dialog>
  )
}

function RemoveChannelDialog({ channel: c, onClose }: { channel: Channel; onClose: () => void }) {
  const { t } = useTranslation()
  const remove = useWrite(() => api.del(`channels/${encodeURIComponent(c.id)}`))
  return (
    <Dialog
      open
      onClose={onClose}
      title={t('channels.removeTitle', { name: c.name })}
      description={t('channels.removeBody', { count: c.keys, name: c.name })}
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button
            variant="flare"
            disabled={remove.isPending}
            onClick={() => remove.mutate(undefined, { onSuccess: onClose })}
          >
            {t('channels.remove')}
          </Button>
        </>
      }
    >
      <WriteError error={remove.error} />
    </Dialog>
  )
}
