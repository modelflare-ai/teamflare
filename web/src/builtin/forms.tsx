import { Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import { Button } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import type { Budget, CreatedKey, Department, Member, Model, Page } from '@/lib/types'
import { KeyLimitFields, ModelPicker, useKeyLimits } from './key-limits'
import { SecretView } from './key-secrets'
import { modelsOnRoutes, RouteFields, useGroups, useKeyRoute } from './routes'
import { ChannelKeyFields, ChannelPicker, useChannelOptions, useChannels } from './channels'

/** The member choice for a key that belongs to no member. */
const ENTERPRISE_WIDE = 'enterprise'

type BudgetMode = Budget['mode']

/** Budget mode and, unless unlimited, its dollar limit. */
function BudgetFields(props: {
  mode: BudgetMode
  limit: string
  onMode: (m: BudgetMode) => void
  onLimit: (v: string) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="grid grid-cols-2 gap-3">
      <Field label={t('forms.budgetMode')}>
        {(id) => (
          <select
            id={id}
            value={props.mode}
            onChange={(e) => props.onMode(e.target.value as BudgetMode)}
            className={inputClass}
          >
            <option value="unlimited">{t('budget.unlimited')}</option>
            <option value="monthly">{t('budget.monthly')}</option>
            <option value="fixed">{t('forms.budgetFixed')}</option>
          </select>
        )}
      </Field>
      {props.mode !== 'unlimited' && (
        <Field label={t('forms.budgetLimit')}>
          {(id) => (
            <TextInput
              id={id}
              type="number"
              min={0}
              step="1"
              inputMode="decimal"
              value={props.limit}
              onChange={(e) => props.onLimit(e.target.value)}
            />
          )}
        </Field>
      )}
    </div>
  )
}

function budgetBody(mode: BudgetMode, limit: string) {
  return { budget_mode: mode, budget_limit_usd: mode === 'unlimited' ? 0 : Number(limit) || 0 }
}

// ---- Members ----

export function InviteDialog(props: { open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<'member' | 'admin'>('member')
  const [mode, setMode] = useState<BudgetMode>('unlimited')
  const [limit, setLimit] = useState('')
  const [sent, setSent] = useState('')
  const invite = useWrite((body: object) => api.post('members/invite', body))
  const close = () => {
    setEmail('')
    setSent('')
    invite.reset()
    props.onClose()
  }
  return (
    <Dialog
      open={props.open}
      onClose={close}
      title={t('forms.inviteTitle')}
      description={t('forms.inviteDescription')}
      footer={
        sent ? (
          <Button variant="primary" onClick={close}>
            {t('common.done')}
          </Button>
        ) : (
          <>
            <Button onClick={close}>{t('common.cancel')}</Button>
            <Button
              variant="primary"
              disabled={!email.includes('@') || invite.isPending}
              onClick={() =>
                invite.mutate(
                  { email: email.trim(), role, ...budgetBody(mode, limit) },
                  { onSuccess: () => setSent(email.trim()) },
                )
              }
            >
              {t('forms.sendInvite')}
            </Button>
          </>
        )
      }
    >
      {sent ? (
        <p className="text-sm text-ink-soft">{t('forms.inviteSent', { email: sent })}</p>
      ) : (
        <>
          <Field label={t('forms.email')}>
            {(id) => (
              <TextInput
                id={id}
                type="email"
                autoComplete="off"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            )}
          </Field>
          <Field label={t('members.role')}>
            {(id) => (
              <select
                id={id}
                value={role}
                onChange={(e) => setRole(e.target.value as 'member' | 'admin')}
                className={inputClass}
              >
                <option value="member">{t('roles.member')}</option>
                <option value="admin">{t('roles.admin')}</option>
              </select>
            )}
          </Field>
          <BudgetFields mode={mode} limit={limit} onMode={setMode} onLimit={setLimit} />
          <WriteError error={invite.error} />
        </>
      )}
    </Dialog>
  )
}

export function MemberEditDialog(props: { member: Member; open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const m = props.member
  const departments = useApi<Department[]>('departments', undefined, props.open)
  const [role, setRole] = useState(m.role)
  const [department, setDepartment] = useState(m.department_id)
  const [mode, setMode] = useState<BudgetMode>(m.budget.mode)
  const [limit, setLimit] = useState(String(m.budget.limit_usd || ''))
  const save = useWrite((body: object) => api.patch(`members/${encodeURIComponent(m.id)}`, body))
  return (
    <Dialog
      open={props.open}
      onClose={props.onClose}
      title={t('forms.editMemberTitle', { name: m.name })}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={save.isPending}
            onClick={() =>
              save.mutate(
                {
                  ...(m.role === 'owner' ? {} : { role }),
                  department_id: department,
                  ...budgetBody(mode, limit),
                },
                { onSuccess: props.onClose },
              )
            }
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      {m.role !== 'owner' && (
        <Field label={t('members.role')}>
          {(id) => (
            <select
              id={id}
              value={role}
              onChange={(e) => setRole(e.target.value as Member['role'])}
              className={inputClass}
            >
              <option value="member">{t('roles.member')}</option>
              <option value="admin">{t('roles.admin')}</option>
            </select>
          )}
        </Field>
      )}
      <Field label={t('members.department')}>
        {(id) => (
          <select id={id} value={department} onChange={(e) => setDepartment(e.target.value)} className={inputClass}>
            <option value="">{t('forms.noDepartment')}</option>
            {(departments.data ?? []).map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        )}
      </Field>
      <BudgetFields mode={mode} limit={limit} onMode={setMode} onLimit={setLimit} />
      <WriteError error={save.error} />
    </Dialog>
  )
}

/** Disables or enables a member after confirmation. */
export function MemberStatusDialog(props: { member: Member; open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const m = props.member
  const enable = m.status !== 'active'
  const write = useWrite(() => api.post(`members/${encodeURIComponent(m.id)}/${enable ? 'enable' : 'disable'}`))
  return (
    <Dialog
      open={props.open}
      onClose={props.onClose}
      title={enable ? t('forms.enableTitle', { name: m.name }) : t('forms.disableTitle', { name: m.name })}
      description={enable ? t('forms.enableDescription') : t('forms.disableDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant={enable ? 'primary' : 'flare'}
            disabled={write.isPending}
            onClick={() => write.mutate(undefined, { onSuccess: props.onClose })}
          >
            {enable ? t('members.enable') : t('members.disable')}
          </Button>
        </>
      }
    >
      {write.error ? <WriteError error={write.error} /> : null}
    </Dialog>
  )
}

/**
 * Offboards someone who left: disables them and revokes all their keys,
 * so enabling them again later does not bring the keys back. Their
 * creations stay with the enterprise.
 */
export function OffboardDialog(props: { member: Member; onClose: () => void }) {
  const { t } = useTranslation()
  const m = props.member
  const write = useWrite(() => api.post<{ keys_revoked: number }>(`members/${encodeURIComponent(m.id)}/offboard`))
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={write.data ? t('offboard.doneTitle', { name: m.name }) : t('offboard.title', { name: m.name })}
      description={write.data ? undefined : t('offboard.description')}
      footer={
        write.data ? (
          <Button variant="primary" onClick={props.onClose}>
            {t('common.done')}
          </Button>
        ) : (
          <>
            <Button onClick={props.onClose}>{t('common.cancel')}</Button>
            <Button variant="flare" disabled={write.isPending} onClick={() => write.mutate(undefined)}>
              {t('offboard.confirm')}
            </Button>
          </>
        )
      }
    >
      {write.data ? (
        <p className="text-sm text-ink-soft">{t('offboard.done', { count: write.data.keys_revoked })}</p>
      ) : (
        <>
          <ul className="list-disc space-y-1 pl-5 text-sm text-ink-soft">
            <li>{t('offboard.stepDisable')}</li>
            <li>{t('offboard.stepKeys', { count: m.key_count })}</li>
            <li>{t('offboard.stepKeep')}</li>
          </ul>
          <WriteError error={write.error} />
        </>
      )}
    </Dialog>
  )
}

// ---- Keys ----

/**
 * Creates a key for a member, an enterprise-wide key, or with self a key for
 * whoever is signed in, with its route and limits. models are what a member
 * may use, for self.
 */
export function CreateKeyDialog(props: {
  open: boolean
  onClose: () => void
  memberId?: string
  /** memberId is the owner's: the key will be the enterprise's own. */
  enterpriseWide?: boolean
  self?: boolean
  models?: string[]
}) {
  const { t } = useTranslation()
  const members = useApi<Page<Member>>(
    'members',
    { page_size: 100, status: 'active' },
    props.open && !props.memberId && !props.self,
  )
  const [memberId, setMemberId] = useState(props.memberId ?? '')
  const [name, setName] = useState('')
  const [created, setCreated] = useState<CreatedKey | null>(null)
  const limits = useKeyLimits()
  const groups = useGroups(props.open, props.self)
  const route = useKeyRoute(groups.data ?? [])
  const allModels = useApi<Model[]>('models', undefined, props.open && props.models === undefined)
  const models = props.models ?? modelsOnRoutes(allModels.data ?? [], route.routes)
  // Modelflare ("") unless the company's own channel is picked.
  const channels = useChannels(props.open)
  const [channel, setChannel] = useState('')
  const [channelGroup, setChannelGroup] = useState('')
  const onChannel = channels.data?.find((c) => c.id === channel)
  const channelOptions = useChannelOptions(channel, props.open)
  const byGroup = channelOptions.data?.kind === 'sub2api'
  const create = useWrite((body: object) => api.post<CreatedKey>(props.self ? 'me/keys' : 'keys', body))
  const close = () => {
    setCreated(null)
    setName('')
    setChannel('')
    setChannelGroup('')
    limits.reset()
    create.reset()
    props.onClose()
  }
  const target = props.self ? 'me' : (props.memberId ?? memberId)
  // The owner's keys are the enterprise's own: Modelflare files them under no member.
  const people = (members.data?.items ?? []).filter((m) => m.role !== 'owner')
  const wide = !props.self && (props.enterpriseWide || (!props.memberId && memberId === ENTERPRISE_WIDE))
  return (
    <Dialog
      open={props.open}
      onClose={close}
      wide={!created}
      title={created ? t('forms.keyCreatedTitle') : t('keys.create')}
      description={created ? t('forms.keyCreatedDescription') : t('forms.createKeyDescription')}
      footer={
        created ? (
          <Button variant="primary" onClick={close}>
            {t('common.done')}
          </Button>
        ) : (
          <>
            <Button onClick={close}>{t('common.cancel')}</Button>
            <Button
              variant="primary"
              disabled={
                !target ||
                !name.trim() ||
                limits.invalid ||
                (onChannel ? byGroup && !channelGroup : route.invalid) ||
                create.isPending
              }
              onClick={() =>
                create.mutate(
                  {
                    member_id: target === ENTERPRISE_WIDE ? '' : target,
                    name: name.trim(),
                    ...limits.body(),
                    ...(onChannel ? { channel, ...(channelGroup ? { group: channelGroup } : {}) } : route.body(true)),
                  },
                  { onSuccess: setCreated },
                )
              }
            >
              {t('keys.create')}
            </Button>
          </>
        )
      }
    >
      {created ? (
        <>
          <SecretView secret={created.secret} />
          {created.key.channel && (
            <p className="text-xs text-muted">
              {t('channels.keyAddress', { name: created.key.channel_name, url: created.key.base_url })}
            </p>
          )}
        </>
      ) : (
        <>
          {!props.memberId && !props.self && (
            <Field label={t('keys.member')}>
              {(id) => (
                <select id={id} value={memberId} onChange={(e) => setMemberId(e.target.value)} className={inputClass}>
                  <option value="">{t('forms.chooseMember')}</option>
                  <option value={ENTERPRISE_WIDE}>{t('keys.enterpriseWideOption')}</option>
                  {people.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name} · {m.email}
                    </option>
                  ))}
                </select>
              )}
            </Field>
          )}
          {wide && <p className="text-xs text-muted">{t('keys.enterpriseWideHint')}</p>}
          <Field label={t('keys.name')} hint={t('forms.keyNameHint')}>
            {(id) => <TextInput id={id} maxLength={50} value={name} onChange={(e) => setName(e.target.value)} />}
          </Field>
          <ChannelPicker
            channels={channels.data ?? []}
            value={channel}
            onChange={(id) => {
              setChannel(id)
              setChannelGroup('')
              limits.setModels([])
            }}
          />
          {onChannel ? (
            <ChannelKeyFields
              channel={onChannel}
              options={channelOptions.data}
              group={channelGroup}
              onGroup={setChannelGroup}
            />
          ) : (
            <RouteFields state={route} groups={groups.data ?? []} />
          )}
          {channelOptions.error && <WriteError error={channelOptions.error} />}
          <KeyLimitFields
            state={limits}
            models={onChannel ? (channelOptions.data?.models ?? []) : models}
            noModels={
              onChannel
                ? byGroup
                  ? t('channels.modelsByGroup')
                  : undefined
                : wide && route.smart
                  ? t('routes.enterpriseSmartModels')
                  : undefined
            }
          />
          <WriteError error={create.error} />
        </>
      )}
    </Dialog>
  )
}

export function RevokeKeyDialog(props: {
  keyId: string
  name: string
  open: boolean
  onClose: () => void
  self?: boolean
}) {
  const { t } = useTranslation()
  const revoke = useWrite(() =>
    api.post(`${props.self ? 'me/keys' : 'keys'}/${encodeURIComponent(props.keyId)}/revoke`),
  )
  return (
    <Dialog
      open={props.open}
      onClose={props.onClose}
      title={t('forms.revokeTitle', { name: props.name })}
      description={t('forms.revokeDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="flare"
            disabled={revoke.isPending}
            onClick={() => revoke.mutate(undefined, { onSuccess: props.onClose })}
          >
            {t('forms.revoke')}
          </Button>
        </>
      }
    >
      {revoke.error ? <WriteError error={revoke.error} /> : null}
    </Dialog>
  )
}

// ---- Departments ----

export function DepartmentDialog(props: { department?: Department; open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const d = props.department
  const members = useApi<Page<Member>>('members', { page_size: 100, status: 'active' }, props.open)
  const models = useApi<Model[]>('models', undefined, props.open)
  const [name, setName] = useState(d?.name ?? '')
  const [manager, setManager] = useState(d?.manager_id ?? '')
  const [mode, setMode] = useState<BudgetMode>(d?.budget.mode ?? 'monthly')
  const [limit, setLimit] = useState(d ? String(d.budget.limit_usd || '') : '')
  const [allowed, setAllowed] = useState<string[]>(d?.allowed_models ?? [])
  const [confirmDelete, setConfirmDelete] = useState(false)
  const save = useWrite((body: object) =>
    d ? api.patch(`departments/${encodeURIComponent(d.id)}`, body) : api.post('departments', body),
  )
  const remove = useWrite(() => api.del(`departments/${encodeURIComponent(d?.id ?? '')}`))
  return (
    <Dialog
      open={props.open}
      onClose={props.onClose}
      wide
      title={d ? t('forms.editDepartmentTitle', { name: d.name }) : t('departments.create')}
      footer={
        <>
          {d && (
            <Button
              variant="ghost"
              icon={Trash2}
              className="mr-auto"
              disabled={remove.isPending}
              onClick={() => {
                if (!confirmDelete) {
                  setConfirmDelete(true)
                  return
                }
                remove.mutate(undefined, { onSuccess: props.onClose })
              }}
            >
              {confirmDelete ? t('forms.confirmDelete') : t('forms.delete')}
            </Button>
          )}
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={!name.trim() || save.isPending}
            onClick={() =>
              save.mutate(
                { name: name.trim(), manager_id: manager, ...budgetBody(mode, limit), allowed_models: allowed },
                { onSuccess: props.onClose },
              )
            }
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t('forms.departmentName')}>
          {(id) => <TextInput id={id} maxLength={64} value={name} onChange={(e) => setName(e.target.value)} />}
        </Field>
        <Field label={t('forms.manager')}>
          {(id) => (
            <select id={id} value={manager} onChange={(e) => setManager(e.target.value)} className={inputClass}>
              <option value="">{t('forms.noManager')}</option>
              {(members.data?.items ?? []).map((m) => (
                <option key={m.id} value={m.id}>
                  {m.name}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>
      <BudgetFields mode={mode} limit={limit} onMode={setMode} onLimit={setLimit} />
      <ModelPicker
        options={(models.data ?? []).map((m) => m.id)}
        value={allowed}
        onChange={setAllowed}
        label={t('departments.models')}
        hint={t('forms.modelsHint')}
      />
      <WriteError error={save.error ?? remove.error} />
    </Dialog>
  )
}

// ---- Billing ----

export function BalanceAlertDialog(props: { current: number; open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const [value, setValue] = useState(String(props.current || ''))
  const save = useWrite((below: number) => api.put('wallet/alert', { below_usd: below }))
  return (
    <Dialog
      open={props.open}
      onClose={props.onClose}
      title={t('billing.editAlert')}
      description={t('forms.alertDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={save.isPending}
            onClick={() => save.mutate(Number(value) || 0, { onSuccess: props.onClose })}
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Field label={t('forms.alertBelow')}>
        {(id) => (
          <TextInput
            id={id}
            type="number"
            min={0}
            inputMode="decimal"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
      </Field>
      <WriteError error={save.error} />
    </Dialog>
  )
}

/** Opens Modelflare's billing page, where the wallet is paid into. */
export function useOpenTopup() {
  const open = useWrite(() => api.post<{ url: string }>('topups/checkout'))
  return {
    pending: open.isPending,
    error: open.error,
    run: () =>
      open.mutate(undefined, {
        onSuccess: (res) => {
          if (res.url) window.open(res.url, '_blank', 'noopener')
        },
      }),
  }
}
