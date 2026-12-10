import { useSyncExternalStore } from 'react'
import i18n from '@/i18n'
import { ApiError, type Params } from './api'
import {
  IMPORTED_USER,
  type ApiKey,
  type Budget,
  type Department,
  type Features,
  type ImportedUser,
  type Integration,
  type Me,
  type Member,
  type NeverMaskEntry,
  type Page,
  type PluginAccess,
  type PendingInvitation,
  type PluginManifest,
  type RedactionAction,
  type RoutingStrategy,
  type RedactionPolicy,
  type SyncRun,
  type UsageImport,
  type UsageImports,
  type UsageReport,
  type UsageRow,
  type Wallet,
  type WorkspaceSettings,
} from './types'
import type { ImportBody } from './usage-import/parse'

/**
 * The demo workspace is read-only on the server, but a guest can still try
 * every change: the writes below are kept in this page, laid over what the
 * server answers, and gone on reload. A write not handled here goes to the
 * server, which refuses it.
 */
export interface DemoChanges {
  features: Partial<Features>
  plugins: Record<string, Pick<PluginManifest, 'enabled' | 'access' | 'departments' | 'values'>>
  alertBelow?: number
  /** Imports of usage history, newest first. */
  imports: DemoImport[]
  /** Whose each old-platform user's usage is. */
  importedUsers: Record<string, { email: string; member_id: string }>
  /** Members and departments when the guest last imported, to name owners. */
  directory?: { members: Member[]; departments: Department[] }
  /** Changes to members, by id. */
  members: Record<string, MemberChange>
  departments: { added: Department[]; edits: Record<string, Partial<Department>>; removed: string[] }
  /** Keys made in the page, newest first, and changes to any key by id. */
  keys: { added: ApiKey[]; edits: Record<string, KeyChange> }
  /** People offboarded: disabled, all their keys revoked. */
  offboarded: string[]
  /** Invitations sent in the page, sent again, and revoked. */
  invitations: { added: PendingInvitation[]; resent: Record<string, PendingInvitation>; revoked: string[] }
  /** Creations deleted, by id. */
  creationsRemoved: string[]
  redaction: {
    actions: Record<string, RedactionAction>
    /** Every custom rule, once the guest changed them. */
    custom?: { label: string; pattern: string; action: RedactionAction }[]
    neverAdded: NeverMaskEntry[]
    neverRemoved: string[]
  }
  companyOnly?: boolean
  /** Integrations connected or removed, by category/id, with their settings. */
  integrations: Record<string, { connected: boolean; config: Record<string, string> }>
}

interface MemberChange {
  role?: Member['role']
  status?: Member['status']
  department_id?: string
  budget?: Pick<Budget, 'mode' | 'limit_usd'>
}

/** A key's changed fields, as the API takes them. */
interface KeyChange {
  name?: string
  enabled?: boolean
  revoked?: boolean
  limit_usd?: number
  expires_at?: number
  models?: string[]
  allowed_ips?: string[]
  group?: string
  fallback_groups?: string[]
  routing_strategy?: RoutingStrategy | ''
  /** The preview of a key whose secret was replaced. */
  masked?: string
}

/** An import a guest made: what Modelflare would have stored. */
export interface DemoImport {
  id: string
  body: ImportBody
  from: string
  to: string
  requests: number
  spend: number
  created_at: string
  created_by: string
}

let active = false
const INITIAL: DemoChanges = {
  features: {},
  plugins: {},
  imports: [],
  importedUsers: {},
  members: {},
  departments: { added: [], edits: {}, removed: [] },
  keys: { added: [], edits: {} },
  offboarded: [],
  invitations: { added: [], resent: {}, revoked: [] },
  creationsRemoved: [],
  redaction: { actions: {}, neverAdded: [], neverRemoved: [] },
  integrations: {},
}
let changes: DemoChanges = INITIAL
const listeners = new Set<() => void>()

/**
 * What the server answered, before the guest's changes: members to name
 * managers and key owners, the guest's own record, and the key prefix.
 */
const seen = {
  members: new Map<string, Member>(),
  memberTotal: 0,
  me: undefined as Me | undefined,
  keyPrefix: '',
  /** Keys as the server listed them, to show one in full. */
  keys: new Map<string, ApiKey>(),
  /** Full keys shown so far, so showing one again gives the same. */
  secrets: new Map<string, string>(),
  invitations: new Map<string, PendingInvitation>(),
}

/** Keeps a guest's changes in the page; the shell turns it on in the demo. */
export function setDemo(on: boolean) {
  active = on
}

function update(next: DemoChanges) {
  changes = next
  for (const l of listeners) l()
}

/** The guest's imports so far, newest first. */
export function demoImports(): DemoImport[] {
  return changes.imports
}

/**
 * Keeps a guest's import in the page, with the members and departments
 * then, which name the owners in reports. The caller refuses an overlap.
 */
export function demoImport(body: ImportBody, createdBy: string, directory: DemoChanges['directory']) {
  let requests = 0
  let spend = 0
  let from = ''
  let to = ''
  for (const r of body.rows) {
    requests += r[3]
    spend += r[8]
    const day = body.days[r[0]]
    if (!from || day < from) from = day
    if (!to || day > to) to = day
  }
  const imp: DemoImport = {
    id: `demo-${Date.now()}`,
    body,
    from,
    to,
    requests,
    spend,
    created_at: new Date().toISOString(),
    created_by: createdBy,
  }
  const users = { ...changes.importedUsers }
  for (const u of body.users) users[u.name] = { email: u.email, member_id: u.member_id }
  update({ ...changes, imports: [imp, ...changes.imports], importedUsers: users, directory })
  return Promise.resolve({ id: imp.id, requests, spend_usd: spend })
}

/**
 * Keeps a guest's write in the page, or returns undefined to send it. Every
 * request passes through here, reads included; a read always goes to the
 * server, and patchDemo lays the guest's changes over the answer.
 */
export function demoWrite(method: string, path: string, body: unknown): Promise<unknown> | undefined {
  if (!active || method === 'GET') return undefined
  const b = (body ?? {}) as Record<string, unknown>
  const handled =
    demoDirectoryWrite(method, path, b) ??
    demoKeyWrite(method, path, b) ??
    demoLifecycleWrite(method, path, b) ??
    demoOtherWrite(method, path, b)
  if (handled) return handled
  const removed = method === 'DELETE' ? /^usage\/imports\/([^/]+)$/.exec(path) : null
  if (removed) {
    const id = decodeURIComponent(removed[1])
    const imports = changes.imports.filter((i) => i.id !== id)
    const left = new Set(imports.flatMap((i) => i.body.users.map((u) => u.name)))
    const users = Object.fromEntries(Object.entries(changes.importedUsers).filter(([name]) => left.has(name)))
    update({ ...changes, imports, importedUsers: users })
    return Promise.resolve({ ok: true })
  }
  if (method !== 'PUT') return undefined
  if (path === 'usage/imports/users') {
    const name = String(b.name ?? '')
    const owner = { email: String(b.email ?? ''), member_id: String(b.member_id ?? '') }
    update({ ...changes, importedUsers: { ...changes.importedUsers, [name]: owner } })
    return Promise.resolve({ name, ...owner })
  }
  if (path === 'settings/features') {
    const next = { ...changes.features, ...(b as Partial<Features>) }
    if ('usage_classifier' in b) {
      // The demo's keys always work; an empty key goes back to keywords.
      const u = b.usage_classifier as { key_id?: string; model?: string } | null
      next.usage_classifier = u?.key_id ? { key_id: u.key_id, model: String(u.model ?? ''), status: 'active' } : null
    }
    update({ ...changes, features: next })
    return Promise.resolve({})
  }
  if (path === 'wallet/alert') {
    update({ ...changes, alertBelow: Math.max(0, Number(b.below_usd) || 0) })
    return Promise.resolve({})
  }
  if (path === 'settings/setup') return Promise.resolve({})
  const plugin = /^settings\/plugins\/([^/]+)$/.exec(path)
  if (plugin) {
    const id = decodeURIComponent(plugin[1])
    const set = {
      enabled: Boolean(b.enabled),
      access: (b.access as PluginAccess | undefined) ?? 'admins',
      departments: (b.departments as string[] | undefined) ?? [],
      values: (b.values as Record<string, boolean> | undefined) ?? {},
    }
    update({ ...changes, plugins: { ...changes.plugins, [id]: set } })
    return Promise.resolve({})
  }
  return undefined
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

/** A guest's changes so far; components re-render when they change. */
export function useDemoChanges() {
  return useSyncExternalStore(subscribe, () => changes)
}

/** Lays a guest's changes over a server answer for path. */
export function patchDemo(path: string, data: unknown, c: DemoChanges, params?: Params): unknown {
  if (!active || data === undefined) return data
  remember(path, data)
  if (c === INITIAL) return data
  const member = /^members\/([^/]+)$/.exec(path)
  if (member) {
    const d = data as { member: Member; keys: ApiKey[] }
    const added = c.keys.added.filter((k) => k.member_id === d.member.id)
    return { ...d, member: withMember(d.member, c), keys: [...added, ...d.keys].map((k) => withKey(k, c)) }
  }
  switch (path) {
    case 'members':
      return withMembers(data as Page<Member>, c, params)
    case 'departments':
      return withDepartments(data as Department[], c)
    case 'keys':
      return withKeys(data as Page<ApiKey>, c, params)
    case 'invitations':
      return withInvitations(data as PendingInvitation[], c)
    case 'redaction/policy':
      return withPolicy(data as RedactionPolicy, c)
    case 'integrations':
      return (data as Integration[]).map((i) => withIntegration(i, c))
    case 'settings': {
      const s = data as WorkspaceSettings
      const signIn = c.companyOnly === undefined ? s.sign_in : { ...s.sign_in, company_only: c.companyOnly }
      return { ...s, features: { ...s.features, ...c.features }, sign_in: signIn }
    }
    case 'wallet': {
      const w = data as Wallet
      return c.alertBelow === undefined ? w : { ...w, alert_below_usd: c.alertBelow }
    }
    case 'plugins':
      return (data as PluginManifest[]).map((p) => {
        const set = c.plugins[p.id]
        // In the member view the server says hidden; everyone makes it seen.
        return set ? { ...p, ...set, visible: set.enabled && (p.visible || set.access === 'everyone') } : p
      })
    case 'usage/imports':
      return withDemoImports(data as UsageImports, c)
    case 'usage': {
      const r = data as UsageReport
      const imported = demoImported(r, c)
      return imported ? { ...r, imported } : r
    }
    case 'me': {
      const m = data as Me
      const f = c.features
      const added = c.keys.added.filter((k) => k.member_id === m.member.id)
      return {
        ...m,
        member: withMember(m.member, c),
        keys: [...added, ...m.keys].map((k) => withKey(k, c)),
        can_create_keys: m.member.role === 'member' && f.member_keys !== undefined ? f.member_keys : m.can_create_keys,
        redaction: f.redaction ?? m.redaction,
        usage_labels: f.usage_labels ?? m.usage_labels,
        usage_label_model: f.usage_classifier === undefined ? m.usage_label_model : (f.usage_classifier?.model ?? ''),
      }
    }
    case 'plugins/usage-insights/summary': {
      const s = data as { labels: boolean; classifier: Features['usage_classifier'] }
      const labels = c.features.usage_labels ?? s.labels
      const classifier = c.features.usage_classifier === undefined ? s.classifier : c.features.usage_classifier
      return { ...s, labels, classifier: labels ? classifier : null }
    }
  }
  return data
}

function withDemoImports(d: UsageImports, c: DemoChanges): UsageImports {
  const imports: UsageImport[] = c.imports.map((i) => ({
    id: i.id,
    source: i.body.source,
    file_names: i.body.file_names,
    from: i.from,
    to: i.to,
    requests: i.requests,
    spend_usd: i.spend,
    created_at: i.created_at,
    created_by: i.created_by,
  }))
  const counts = new Map<string, number>()
  for (const i of c.imports) {
    for (const r of i.body.rows) {
      const name = i.body.users[r[1]].name
      counts.set(name, (counts.get(name) ?? 0) + r[3])
    }
  }
  const users: ImportedUser[] = [...counts]
    .map(([name, requests]) => ({
      name,
      requests,
      email: c.importedUsers[name]?.email ?? '',
      member_id: c.importedUsers[name]?.member_id ?? '',
    }))
    .sort((a, b) => b.requests - a.requests || a.name.localeCompare(b.name))
  return { imports: [...imports, ...d.imports], users: [...users, ...d.users] }
}

/** The Monday of a YYYY-MM-DD day, the key of its week. */
function mondayOf(day: string): string {
  const ms = Date.parse(day + 'T00:00:00Z')
  const back = (new Date(ms).getUTCDay() + 6) % 7
  return new Date(ms - back * 86_400_000).toISOString().slice(0, 10)
}

/**
 * The guest's imports within a report, grouped like it, as Modelflare
 * answers them: owners are resolved now, from the choice made, else an
 * email of a member.
 */
function demoImported(r: UsageReport, c: DemoChanges): UsageReport['imported'] {
  const by = r.group_by
  if (!['day', 'week', 'model', 'member', 'department'].includes(by)) return r.imported
  const members = new Map((c.directory?.members ?? []).map((m) => [m.id, m]))
  const byEmail = new Map([...members.values()].filter((m) => m.email).map((m) => [m.email.toLowerCase(), m]))
  const departments = new Map((c.directory?.departments ?? []).map((d) => [d.id, d.name]))
  const ownerOf = (name: string): Member | undefined => {
    const set = c.importedUsers[name]
    if (set?.member_id && members.has(set.member_id)) return members.get(set.member_id)
    return byEmail.get((set?.email || name).trim().toLowerCase())
  }
  const rows = new Map<string, UsageRow>()
  const totals = { spend_usd: 0, requests: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0 }
  for (const imp of c.imports) {
    const { days, users, models } = imp.body
    for (const [d, u, m, requests, input, output, cacheRead, , cost] of imp.body.rows) {
      const day = days[d]
      if (day < r.from || day > r.to) continue
      let key: string
      let label: string
      if (by === 'day') key = label = day
      else if (by === 'week') key = label = mondayOf(day)
      else if (by === 'model') key = label = models[m]
      else {
        const name = users[u].name
        const owner = ownerOf(name)
        if (by === 'member') {
          key = owner ? owner.id : IMPORTED_USER + name
          label = owner ? owner.name : name
        } else {
          key = owner?.department_id ?? ''
          label = key ? (departments.get(key) ?? key) : i18n.t('forms.noDepartment')
        }
      }
      let row = rows.get(key)
      if (!row) {
        row = { key, label, spend_usd: 0, requests: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0 }
        rows.set(key, row)
      }
      for (const t of [row, totals]) {
        t.spend_usd += cost
        t.requests += requests
        t.input_tokens += input
        t.output_tokens += output
        t.cache_read_tokens += cacheRead
      }
    }
  }
  if (totals.requests === 0) return r.imported
  return { totals, rows: [...rows.values()] }
}

// ---- Members, departments, keys and the rest of the demo's changes ----

/** Keeps what the server said, before the guest's changes, for later writes. */
function remember(path: string, data: unknown) {
  const keep = (m: Member) => seen.members.set(m.id, m)
  const prefix = (k: ApiKey) => {
    seen.keys.set(k.id, k)
    if (!seen.keyPrefix && k.masked.includes('-')) seen.keyPrefix = k.masked.split('-')[0]
  }
  if (path === 'members') {
    const page = data as Page<Member>
    page.items.forEach(keep)
    seen.memberTotal = Math.max(seen.memberTotal, page.total)
  } else if (path === 'me') {
    seen.me = data as Me
    keep(seen.me.member)
    seen.me.keys.forEach(prefix)
    if (seen.me.key_prefix) seen.keyPrefix = seen.me.key_prefix
  } else if (path === 'keys') {
    ;(data as Page<ApiKey>).items.forEach(prefix)
  } else if (path === 'invitations') {
    for (const i of data as PendingInvitation[]) seen.invitations.set(i.id, i)
  } else if (/^members\/[^/]+$/.test(path)) {
    const d = data as { member: Member; keys: ApiKey[] }
    keep(d.member)
    d.keys.forEach(prefix)
  }
}

function withMember(m: Member, c: DemoChanges): Member {
  const ch = c.members[m.id]
  const added = c.keys.added.filter((k) => k.member_id === m.id && !c.keys.edits[k.id]?.revoked).length
  const offboarded = c.offboarded.includes(m.id)
  if (!ch && added === 0 && !offboarded) return m
  return {
    ...m,
    role: ch?.role ?? m.role,
    status: ch?.status ?? m.status,
    department_id: ch?.department_id ?? m.department_id,
    budget: ch?.budget ? { ...m.budget, ...ch.budget } : m.budget,
    key_count: offboarded ? 0 : m.key_count + added,
  }
}

function withMembers(page: Page<Member>, c: DemoChanges, params?: Params): Page<Member> {
  const status = params?.status ?? ''
  const department = params?.department_id ?? ''
  const items = page.items
    .map((m) => withMember(m, c))
    .filter((m) => (!status || m.status === status) && (!department || m.department_id === department))
  return { ...page, items, total: page.total - (page.items.length - items.length) }
}

function withDepartments(list: Department[], c: DemoChanges): Department[] {
  const removed = new Set(c.departments.removed)
  const out = [...list, ...c.departments.added]
    .filter((d) => !removed.has(d.id))
    .map((d) => {
      const edit = c.departments.edits[d.id]
      return edit ? { ...d, ...edit, budget: { ...d.budget, ...edit.budget } } : { ...d }
    })
  // Members moved between departments.
  for (const [id, ch] of Object.entries(c.members)) {
    const before = seen.members.get(id)?.department_id
    if (ch.department_id === undefined || before === undefined || before === ch.department_id) continue
    for (const d of out) {
      if (d.id === before) d.member_count = Math.max(0, d.member_count - 1)
      if (d.id === ch.department_id) d.member_count += 1
    }
  }
  return out
}

/** A key with the guest's changes, its status as Modelflare would report it. */
function withKey(k: ApiKey, c: DemoChanges): ApiKey {
  const edit = c.keys.edits[k.id]
  // Offboarding revoked every key the person had then.
  const ch: KeyChange | undefined = c.offboarded.includes(k.member_id) ? { ...edit, revoked: true } : edit
  if (!ch) return k
  const out: ApiKey = { ...k }
  if (ch.name !== undefined) out.name = ch.name
  if (ch.masked) out.masked = ch.masked
  if (ch.routing_strategy !== undefined) {
    out.routing_strategy = ch.routing_strategy
    out.group = ch.routing_strategy ? 'auto' : (ch.group ?? k.group)
    out.fallback_groups = ch.routing_strategy ? [] : (ch.fallback_groups ?? k.fallback_groups)
  } else if (ch.fallback_groups) {
    out.fallback_groups = ch.fallback_groups
  }
  if (ch.limit_usd !== undefined) out.limit_usd = ch.limit_usd > 0 ? ch.limit_usd : null
  if (ch.expires_at !== undefined)
    out.expires_at = ch.expires_at > 0 ? new Date(ch.expires_at * 1000).toISOString() : null
  if (ch.models) out.models = ch.models
  if (ch.allowed_ips) out.allowed_ips = ch.allowed_ips
  if (ch.revoked || k.status === 'revoked') out.status = 'revoked'
  else if (!(ch.enabled ?? k.status !== 'disabled')) out.status = 'disabled'
  else if (out.expires_at && Date.parse(out.expires_at) < Date.now()) out.status = 'expired'
  else if (out.limit_usd !== null && out.spend_usd >= out.limit_usd) out.status = 'exhausted'
  else out.status = 'active'
  return out
}

function withKeys(page: Page<ApiKey>, c: DemoChanges, params?: Params): Page<ApiKey> {
  const status = params?.status ?? ''
  const member = params?.member_id ?? ''
  const q = String(params?.q ?? '').toLowerCase()
  const fits = (k: ApiKey) =>
    (!status || k.status === status) &&
    (!member || k.member_id === member) &&
    (!q || k.name.toLowerCase().includes(q) || k.masked.toLowerCase().includes(q))
  const items = page.items.map((k) => withKey(k, c)).filter(fits)
  const added = c.keys.added.map((k) => withKey(k, c)).filter(fits)
  const total = page.total - (page.items.length - items.length) + added.length
  return { ...page, items: page.page <= 1 ? [...added, ...items] : items, total }
}

function withInvitations(list: PendingInvitation[], c: DemoChanges): PendingInvitation[] {
  const revoked = new Set(c.invitations.revoked)
  return [...c.invitations.added, ...list]
    .filter((i) => !revoked.has(i.id))
    .map((i) => {
      const resent = c.invitations.resent[i.id]
      return resent ? { ...i, status: resent.status, created_at: resent.created_at, expires_at: resent.expires_at } : i
    })
}

function withPolicy(p: RedactionPolicy, c: DemoChanges): RedactionPolicy {
  const r = c.redaction
  let rules = p.rules.map((rule) =>
    rule.builtin && r.actions[rule.kind] ? { ...rule, action: r.actions[rule.kind] } : rule,
  )
  if (r.custom) {
    rules = [
      ...rules.filter((x) => x.builtin),
      ...r.custom.map((x) => ({
        kind: 'custom',
        builtin: false,
        label: x.label,
        pattern: x.pattern,
        action: x.action,
      })),
    ]
  }
  const removed = new Set(r.neverRemoved)
  return { rules, never_mask: [...p.never_mask, ...r.neverAdded].filter((v) => !removed.has(v.id)) }
}

function withIntegration(i: Integration, c: DemoChanges): Integration {
  const ch = c.integrations[`${i.category}/${i.id}`]
  if (!ch) return i
  if (!ch.connected) {
    return { ...i, status: 'available', config: {}, secrets_set: [], last_run: undefined, last_delivery: undefined }
  }
  const secret = new Set(i.fields.filter((f) => f.kind.startsWith('secret')).map((f) => f.key))
  const config = Object.fromEntries(Object.entries(ch.config).filter(([k]) => !secret.has(k)))
  const secrets = new Set([
    ...(i.secrets_set ?? []),
    ...Object.keys(ch.config).filter((k) => secret.has(k) && ch.config[k]),
  ])
  return { ...i, status: 'connected', config, secrets_set: [...secrets] }
}

/** Whether a masking rule's pattern compiles; Modelflare checks it as RE2. */
function validPattern(pattern: string): boolean {
  try {
    return RegExp(pattern).source !== ''
  } catch {
    return false
  }
}

const demoError = (code: string, message: string) => Promise.reject(new ApiError(400, code, message))

let counter = 0
/** An id for something made in the page. */
function demoId(kind: string) {
  counter += 1
  return `demo-${kind}-${Date.now().toString(36)}${counter}`
}

function randomTail(n: number) {
  const chars = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  return Array.from({ length: n }, () => chars[Math.floor(Math.random() * chars.length)]).join('')
}

function budgetOf(b: Record<string, unknown>): Pick<Budget, 'mode' | 'limit_usd'> {
  const mode = (b.budget_mode as Budget['mode'] | undefined) ?? 'unlimited'
  return { mode, limit_usd: mode === 'unlimited' ? 0 : Math.max(0, Number(b.budget_limit_usd) || 0) }
}

/** Invitations, members and departments. */
function demoDirectoryWrite(method: string, path: string, b: Record<string, unknown>): Promise<unknown> | undefined {
  if (method === 'POST' && path === 'members/invite') {
    const email = String(b.email ?? '').trim()
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) return demoError('invite_email_invalid', 'invalid email')
    const expires = Math.floor(Date.now() / 1000) + 7 * 86_400
    const budget = budgetOf(b)
    const invitation: PendingInvitation = {
      id: demoId('invite'),
      email,
      role: b.role === 'admin' ? 'admin' : 'member',
      budget_mode: budget.mode,
      budget_limit_usd: budget.mode === 'unlimited' ? null : budget.limit_usd,
      status: 'pending',
      invited_by: seen.me?.member.id ?? '',
      created_at: new Date().toISOString(),
      expires_at: new Date(expires * 1000).toISOString(),
    }
    const inv = changes.invitations
    update({ ...changes, invitations: { ...inv, added: [invitation, ...inv.added] } })
    return Promise.resolve({ id: invitation.id, email, role: invitation.role, expires_at: expires })
  }
  const status = /^members\/([^/]+)\/(enable|disable)$/.exec(path)
  if (method === 'POST' && status) {
    const id = decodeURIComponent(status[1])
    const next = status[2] === 'enable' ? 'active' : 'disabled'
    update({ ...changes, members: { ...changes.members, [id]: { ...changes.members[id], status: next } } })
    return Promise.resolve({})
  }
  const member = /^members\/([^/]+)$/.exec(path)
  if (method === 'PATCH' && member) {
    const id = decodeURIComponent(member[1])
    const ch: MemberChange = { ...changes.members[id], budget: budgetOf(b) }
    if (b.role === 'member' || b.role === 'admin') ch.role = b.role
    if (typeof b.department_id === 'string') ch.department_id = b.department_id
    update({ ...changes, members: { ...changes.members, [id]: ch } })
    return Promise.resolve({})
  }
  const department = /^departments\/([^/]+)$/.exec(path)
  if (path === 'departments' || department) {
    const id = department ? decodeURIComponent(department[1]) : ''
    const d = changes.departments
    if (method === 'DELETE' && id) {
      update({
        ...changes,
        departments: { ...d, added: d.added.filter((x) => x.id !== id), removed: [...d.removed, id] },
      })
      return Promise.resolve({})
    }
    const managerID = String(b.manager_id ?? '')
    const budget = budgetOf(b)
    const fields = {
      name: String(b.name ?? '').trim(),
      manager_id: managerID,
      manager: seen.members.get(managerID)?.name ?? '',
      allowed_models: (b.allowed_models as string[] | undefined) ?? [],
    }
    if (!fields.name) return demoError('invalid_department', 'a department needs a name')
    if (method === 'POST' && !id) {
      const created: Department = { id: demoId('dept'), member_count: 0, ...fields, budget: { ...budget, used_usd: 0 } }
      update({ ...changes, departments: { ...d, added: [...d.added, created] } })
      return Promise.resolve(created)
    }
    if (method === 'PATCH' && id) {
      // The spend so far stays as the server has it.
      const edit: Partial<Department> = { ...fields, budget: budget as Budget }
      const added = d.added.map((x) => (x.id === id ? { ...x, ...fields, budget: { ...x.budget, ...budget } } : x))
      const edits = d.added.some((x) => x.id === id) ? d.edits : { ...d.edits, [id]: edit }
      update({ ...changes, departments: { ...d, added, edits } })
      return Promise.resolve({})
    }
  }
  return undefined
}

/** Keys: made, changed and revoked, by administrators or for oneself. */
function demoKeyWrite(method: string, path: string, b: Record<string, unknown>): Promise<unknown> | undefined {
  const k = changes.keys
  if (method === 'POST' && (path === 'keys' || path === 'me/keys')) {
    const name = String(b.name ?? '').trim()
    if (!name) return demoError('invalid_request', 'a key needs a name')
    // A key of no member is the enterprise's own, listed under its owner.
    const owner =
      path === 'me/keys'
        ? seen.me?.member
        : b.member_id === ''
          ? [...seen.members.values()].find((m) => m.role === 'owner')
          : seen.members.get(String(b.member_id ?? ''))
    const prefix = seen.keyPrefix || 'sk'
    const secret = `${prefix}-${randomTail(48)}`
    const key: ApiKey = {
      id: demoId('key'),
      name,
      member_id: owner?.id ?? String(b.member_id ?? ''),
      member_name: owner?.name ?? '',
      masked: `${prefix}-…${secret.slice(-4)}`,
      status: 'active',
      created_at: new Date().toISOString(),
      last_used_at: null,
      spend_usd: 0,
      limit_usd: null,
      expires_at: null,
      models: [],
      allowed_ips: [],
      group: 'auto',
      fallback_groups: [],
      routing_strategy: 'balanced',
    }
    seen.secrets.set(key.id, secret)
    const edits = { ...k.edits, [key.id]: keyChange(b) }
    update({ ...changes, keys: { added: [key, ...k.added], edits } })
    return Promise.resolve({ key: withKey(key, { ...changes, keys: { added: [], edits } }), secret })
  }
  const revoke = /^(?:me\/)?keys\/([^/]+)\/revoke$/.exec(path)
  if (method === 'POST' && revoke) {
    const id = decodeURIComponent(revoke[1])
    update({ ...changes, keys: { ...k, edits: { ...k.edits, [id]: { ...k.edits[id], revoked: true } } } })
    return Promise.resolve({ ok: true })
  }
  const edit = /^keys\/([^/]+)$/.exec(path)
  if (method === 'PATCH' && edit) {
    const id = decodeURIComponent(edit[1])
    if (b.name !== undefined && !String(b.name).trim()) return demoError('invalid_request', 'a key needs a name')
    update({ ...changes, keys: { ...k, edits: { ...k.edits, [id]: { ...k.edits[id], ...keyChange(b) } } } })
    return Promise.resolve({})
  }
  return undefined
}

/** The fields of a key request that change it. */
function keyChange(b: Record<string, unknown>): KeyChange {
  const ch: KeyChange = {}
  if (typeof b.name === 'string') ch.name = b.name.trim()
  if (typeof b.enabled === 'boolean') ch.enabled = b.enabled
  if (typeof b.limit_usd === 'number') ch.limit_usd = b.limit_usd
  if (typeof b.expires_at === 'number') ch.expires_at = b.expires_at
  if (Array.isArray(b.models)) ch.models = b.models as string[]
  if (Array.isArray(b.allowed_ips)) ch.allowed_ips = b.allowed_ips as string[]
  if (typeof b.routing_strategy === 'string') ch.routing_strategy = b.routing_strategy as KeyChange['routing_strategy']
  if (typeof b.group === 'string') ch.group = b.group
  if (Array.isArray(b.fallback_groups)) ch.fallback_groups = b.fallback_groups as string[]
  return ch
}

/** A key in full; the same each time, ending as its preview does. */
function demoSecret(id: string): string {
  const known = seen.secrets.get(id)
  if (known) return known
  const k = changes.keys.added.find((x) => x.id === id) ?? seen.keys.get(id)
  const masked = changes.keys.edits[id]?.masked ?? k?.masked ?? ''
  const tail = masked.includes('…') ? masked.split('…').pop()! : ''
  const prefix = masked.includes('-') ? masked.split('-')[0] : seen.keyPrefix || 'sk'
  const secret = `${prefix}-${randomTail(48 - tail.length)}${tail}`
  seen.secrets.set(id, secret)
  return secret
}

/** Showing keys again, replacing one, revoking many, offboarding, invitations and creations. */
function demoLifecycleWrite(method: string, path: string, b: Record<string, unknown>): Promise<unknown> | undefined {
  if (method !== 'POST' && method !== 'DELETE') return undefined
  const k = changes.keys
  const one = /^(?:me\/)?keys\/([^/]+)\/(reveal|rotate)$/.exec(path)
  if (method === 'POST' && one) {
    const id = decodeURIComponent(one[1])
    if (one[2] === 'reveal') return Promise.resolve({ secret: demoSecret(id) })
    const prefix = seen.keyPrefix || 'sk'
    const secret = `${prefix}-${randomTail(48)}`
    seen.secrets.set(id, secret)
    const edits = { ...k.edits, [id]: { ...k.edits[id], masked: `${prefix}-…${secret.slice(-4)}` } }
    update({ ...changes, keys: { ...k, edits } })
    const before = k.added.find((x) => x.id === id) ?? seen.keys.get(id)
    return Promise.resolve({ key: before ? withKey(before, changes) : undefined, secret })
  }
  const ids = ((b.ids as string[] | undefined) ?? []).map(String)
  if (method === 'POST' && path === 'keys/reveal') {
    return Promise.resolve({ secrets: Object.fromEntries(ids.map((id) => [id, demoSecret(id)])) })
  }
  if (method === 'POST' && path === 'keys/revoke') {
    const edits = { ...k.edits }
    for (const id of ids) edits[id] = { ...edits[id], revoked: true }
    update({ ...changes, keys: { ...k, edits } })
    return Promise.resolve({ revoked: ids, failed: {} })
  }
  const offboard = /^members\/([^/]+)\/offboard$/.exec(path)
  if (method === 'POST' && offboard) {
    const id = decodeURIComponent(offboard[1])
    const before = seen.members.get(id)
    const count = before ? withMember(before, changes).key_count : 0
    update({
      ...changes,
      members: { ...changes.members, [id]: { ...changes.members[id], status: 'disabled' } },
      offboarded: [...changes.offboarded, id],
    })
    return Promise.resolve({ member: before ? withMember(before, changes) : undefined, keys_revoked: count })
  }
  const invitation = /^invitations\/([^/]+)\/(resend|revoke)$/.exec(path)
  if (method === 'POST' && invitation) {
    const id = decodeURIComponent(invitation[1])
    const inv = changes.invitations
    if (invitation[2] === 'revoke') {
      update({ ...changes, invitations: { ...inv, revoked: [...inv.revoked, id] } })
      return Promise.resolve({ ok: true })
    }
    const now = Date.now()
    const renewed = {
      status: 'pending' as const,
      created_at: new Date(now).toISOString(),
      expires_at: new Date(now + 7 * 86_400_000).toISOString(),
    }
    const added = inv.added.find((x) => x.id === id)
    if (added) {
      const next = { ...added, ...renewed }
      update({ ...changes, invitations: { ...inv, added: inv.added.map((x) => (x.id === id ? next : x)) } })
      return Promise.resolve(next)
    }
    const before = inv.resent[id] ?? seen.invitations.get(id)
    if (!before) return demoError('invitation_not_found', 'invitation not found')
    const next = { ...before, ...renewed }
    update({ ...changes, invitations: { ...inv, resent: { ...inv.resent, [id]: next } } })
    return Promise.resolve(next)
  }
  const creation = /^creations\/([^/]+)$/.exec(path)
  if (method === 'DELETE' && creation) {
    update({ ...changes, creationsRemoved: [...changes.creationsRemoved, decodeURIComponent(creation[1])] })
    return Promise.resolve({ ok: true })
  }
  return undefined
}

/** Masking rules, sign-in, integrations and the wallet. */
function demoOtherWrite(method: string, path: string, b: Record<string, unknown>): Promise<unknown> | undefined {
  if (method === 'PUT' && path === 'redaction/policy') {
    const r = { ...changes.redaction }
    if (b.actions) r.actions = { ...r.actions, ...(b.actions as Record<string, RedactionAction>) }
    if (Array.isArray(b.custom_rules)) {
      const rules = b.custom_rules as NonNullable<DemoChanges['redaction']['custom']>
      if (!rules.every((rule) => validPattern(rule.pattern))) {
        return demoError('invalid_redaction_policy', 'invalid pattern')
      }
      r.custom = rules
    }
    for (const value of (b.add_never_mask as string[] | undefined) ?? []) {
      const preview = value.length <= 6 ? `${value.slice(0, 1)}…` : `${value.slice(0, 4)}…${value.slice(-2)}`
      r.neverAdded = [...r.neverAdded, { id: demoId('never'), preview }]
    }
    r.neverRemoved = [...r.neverRemoved, ...((b.remove_never_mask as string[] | undefined) ?? [])]
    update({ ...changes, redaction: r })
    return Promise.resolve({})
  }
  if (method === 'PUT' && path === 'settings/sign-in') {
    update({ ...changes, companyOnly: Boolean(b.company_only) })
    return Promise.resolve({})
  }
  const integration = /^integrations\/([^/]+)\/([^/]+?)(\/(test|sync|token))?$/.exec(path)
  if (integration) {
    const key = `${integration[1]}/${decodeURIComponent(integration[2])}`
    const action = integration[4]
    if (method === 'PUT' && !action) {
      const config = Object.fromEntries(
        Object.entries((b.config as Record<string, string> | undefined) ?? {}).map(([k, v]) => [k, String(v)]),
      )
      update({ ...changes, integrations: { ...changes.integrations, [key]: { connected: true, config } } })
      return Promise.resolve({ status: 'connected' })
    }
    if (method === 'DELETE' && !action) {
      update({ ...changes, integrations: { ...changes.integrations, [key]: { connected: false, config: {} } } })
      return Promise.resolve({})
    }
    if (method === 'POST' && action === 'test') return Promise.resolve({ ok: true })
    if (method === 'POST' && action === 'token') return Promise.resolve({ token: `tf_scim_${randomTail(40)}` })
    if (method === 'POST' && action === 'sync') {
      const now = new Date().toISOString()
      const run: SyncRun = {
        connector: key,
        started_at: now,
        finished_at: now,
        people: seen.memberTotal,
        created: 0,
        linked: 0,
        updated: 0,
        disabled: 0,
        enabled: 0,
      }
      return Promise.resolve(run)
    }
  }
  if (method === 'POST' && path === 'topups/checkout') {
    return demoError('demo_topup', 'the demo cannot take payments')
  }
  return undefined
}
