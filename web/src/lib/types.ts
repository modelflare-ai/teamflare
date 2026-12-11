// Mirrors internal/source/types.go: the console's own /api/v1 contract.

export interface Workspace {
  id: string
  name: string
  key_prefix: string
  demo: boolean
  /** Where members' tools send requests. */
  api_base_url: string
}

/** Who is signed in to a connected workspace. */
export interface SessionUser {
  member_id: string
  name: string
  role: 'owner' | 'admin' | 'member'
  /** How they signed in: "modelflare" or a sign-in integration such as "okta". */
  via: string
}

/**
 * guest: the demo workspace, where nothing is saved. signin: connected to Modelflare and
 * nobody is signed in. admin: an owner or admin is signed in. member: any
 * other member, who sees only their own keys and usage. open: signed in to
 * Modelflare's hosted console without an enterprise, who may open one.
 */
export interface Session {
  mode: 'guest' | 'signin' | 'admin' | 'member' | 'open'
  readonly: boolean
  can_connect: boolean
  workspace: Workspace
  user?: SessionUser
  version: string
  /** This console's address, for sharing with the company. */
  console_url?: string
  /** Hosted by Modelflare: part of every enterprise's account, never disconnected. */
  hosted?: boolean
  /** Shown inside modelflare.dev, which signs people in and out. */
  embedded?: boolean
  /** The other address of the same console. */
  alternate_url?: string
  /** Where "back" leads from an embedded console. */
  home_url?: string
  /** In the hosted demo: where to start for real. */
  start_url?: string
  /** In the demo and before signing in: where to sign up and create an enterprise. */
  modelflare_url?: string
  /** On the hosted sign-in page: the demo to look around first. */
  demo_url?: string
  /**
   * Modelflare's support page, opened in this enterprise's workspace so that
   * what people send there is filed as the enterprise's ticket.
   */
  support_url?: string
  /** A sign-in problem to show, such as not_a_member. */
  notice?: string
  /** Nobody has finished the first-run guide yet; it opens for administrators. */
  setup_pending?: boolean
  /** In the demo: the owner, then an ordinary member, to look at it as. */
  viewers?: SessionUser[]
}

export interface Budget {
  mode: 'unlimited' | 'monthly' | 'fixed'
  limit_usd: number
  used_usd: number
}

export interface Department {
  id: string
  name: string
  manager_id: string
  manager: string
  member_count: number
  budget: Budget
  allowed_models: string[]
}

export interface Member {
  id: string
  name: string
  email: string
  department_id: string
  role: 'owner' | 'admin' | 'member'
  status: 'active' | 'disabled'
  source: string
  budget: Budget
  key_count: number
  spend_usd: number
  requests: number
  last_active_at: string | null
  joined_at: string
}

export interface ApiKey {
  id: string
  name: string
  member_id: string
  member_name: string
  masked: string
  status: 'active' | 'disabled' | 'expired' | 'exhausted' | 'revoked'
  created_at: string
  last_used_at: string | null
  spend_usd: number
  /** What the key may spend in all, spend included; null without a limit. */
  limit_usd: number | null
  /** When the key stops working; null when it never expires. */
  expires_at: string | null
  /** Models the key may call; empty for every model the member may use. */
  models: string[]
  /** Addresses or CIDR ranges the key works from; empty for any. */
  allowed_ips: string[]
  /** The key's route; "auto" for a smart key, see routing_strategy. */
  group: string
  /** Routes tried in order when the route fails. */
  fallback_groups: string[]
  /** How a smart key picks its route; "" for a regular key. */
  routing_strategy: RoutingStrategy | ''
  /**
   * The company's own channel the key was made on; absent for a Modelflare
   * key. Its requests go to base_url and never pass Modelflare; group is
   * then the channel's pricing group, named group_label ("" is the
   * account's default).
   */
  channel?: string
  channel_name?: string
  channel_kind?: ChannelKind
  base_url?: string
  group_label?: string
}

export type ChannelKind = 'newapi' | 'sub2api'

/**
 * A self-built channel: the company's own New API or sub2api. Members get
 * only id, kind, name and base_url.
 */
export interface Channel {
  id: string
  kind: ChannelKind
  name: string
  base_url: string
  created_at?: string
  created_by?: string
  account?: string
  balance_usd?: number
  /** The last error; "reauthorize" when a sub2api approval ran out. */
  error?: string
  checked_at?: string
  synced_at?: string
  /** When a sub2api approval runs out. */
  authorized_until?: string
  keys: number
}

/** A channel's pricing groups and, where keys are limited by model, its models. */
export interface ChannelOptions {
  kind: ChannelKind
  groups: { id: string; label: string; description?: string; ratio: number }[]
  models: string[] | null
}

export type RoutingStrategy = 'balanced' | 'stable' | 'low_cost'

/**
 * A route keys send their requests through. ratio multiplies the list
 * price, except on model_ratio_only routes, which price each model on its
 * own. A locked route opens after a top-up of unlock_topup_usd.
 */
export interface Group {
  id: string
  label: string
  description: string
  note?: string
  family?: string
  content_type?: string
  ratio: number
  model_ratio_only: boolean
  default: boolean
  recommended: boolean
  rpm: number
  unlocked: boolean
  fallback_required: boolean
  unlock_topup_usd?: number
}

/** A route sent when creating or changing a key; see KeyRoute in Go. */
export interface KeyRouteBody {
  group: string
  fallback_groups: string[]
  routing_strategy: RoutingStrategy | ''
}

/** An invitation nobody accepted yet; expired ones can be sent again. */
export interface PendingInvitation {
  id: string
  email: string
  role: 'admin' | 'member'
  budget_mode: Budget['mode']
  budget_limit_usd: number | null
  status: 'pending' | 'expired'
  invited_by: string
  created_at: string
  expires_at: string
}

/** An image or video a member made; it belongs to the enterprise. */
export interface Creation {
  id: string
  member_id: string
  member_name: string
  type: 'image' | 'video'
  model: string
  prompt: string
  cost_usd: number
  created_at: string
  outputs: CreationOutput[]
}

/** saving: a video still being stored, without a URL until then. */
export interface CreationOutput {
  id: string
  type: 'image' | 'video'
  url: string
  cover_url?: string
  width?: number
  height?: number
  saving: boolean
}

export interface CreationPage {
  items: Creation[]
  next_cursor: string
}

/** A batch revoke: failed maps a key ID to key_not_found or key_protected. */
export interface KeyBatchResult {
  revoked: string[]
  failed: Record<string, string>
}

/** Limits sent when creating or changing a key; see KeyLimits in Go. */
export interface KeyLimitsBody {
  /** 0 removes the limit. */
  limit_usd: number
  /** Unix seconds; 0 never expires. */
  expires_at: number
  models: string[]
  allowed_ips: string[]
}

export interface Model {
  id: string
  vendor: string
  tier: 'flagship' | 'balanced' | 'fast' | ''
  input_per_mtok_usd: number
  output_per_mtok_usd: number
  cache_read_per_mtok_usd: number
  /** The routes that carry the model; null when the source does not say. */
  groups: string[] | null
}

export interface UsageTotals {
  spend_usd: number
  requests: number
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
}

export interface UsageRow extends UsageTotals {
  key: string
  label: string
}

export type GroupBy = 'day' | 'week' | 'member' | 'department' | 'model'

export interface UsageReport {
  from: string
  to: string
  group_by: GroupBy
  totals: UsageTotals
  rows: UsageRow[]
  /**
   * History imported from the platform the company used before, grouped
   * the same way; absent when the period has none. Its spend is what that
   * platform charged. Member rows of old-platform users nobody owns have
   * keys starting with IMPORTED_USER.
   */
  imported?: { totals: UsageTotals; rows: UsageRow[] }
}

/** Key prefix of an imported member row nobody owns; the label is its name. */
export const IMPORTED_USER = 'imported:'

export type ImportSourceId = 'newapi' | 'sub2api' | 'csv'

/** One upload of history from another platform. */
export interface UsageImport {
  id: string
  source: ImportSourceId
  file_names: string[]
  from: string
  to: string
  requests: number
  spend_usd: number
  created_at: string
  created_by: string
}

/** An old-platform user and whose usage it is; member_id "" is nobody. */
export interface ImportedUser {
  name: string
  email: string
  member_id: string
  requests: number
}

export interface UsageImports {
  imports: UsageImport[]
  users: ImportedUser[]
}

export interface Overview {
  period_days: number
  balance_usd: number
  spend_usd: number
  budget_usd: number
  active_members: number
  total_members: number
  /** Active members who have used 80% or more of a limited budget. */
  near_limit: number
  requests: number
  /** null when the workspace does not measure it yet. */
  redactions: number | null
  /** Spend per UTC day over the past year, oldest first, every day. */
  daily: UsageRow[]
  top_departments: UsageRow[]
  top_models: UsageRow[]
}

export interface RequestLog {
  id: string
  time: string
  member_id: string
  member_name: string
  department_id: string
  key_name: string
  model: string
  client: string
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cost_usd: number
  latency_ms: number
  status: 'ok' | 'error' | 'blocked'
  redactions: number
}

export interface AuditEntry {
  id: string
  time: string
  actor: string
  action: string
  target: string
}

export interface Topup {
  id: string
  time: string
  amount_usd: number
  method: string
  status: string
  /** A PDF invoice can be downloaded, by trade_no. */
  invoice: boolean
  trade_no: string
}

export interface Wallet {
  balance_usd: number
  alert_below_usd: number
  topups: Topup[]
}

export type RedactionAction = 'off' | 'mask' | 'warn' | 'block'

export interface RedactionRule {
  kind: string
  action: RedactionAction
  builtin: boolean
  label?: string
  pattern?: string
}

export interface RedactionPolicy {
  rules: RedactionRule[]
  never_mask: NeverMaskEntry[]
}

/** A value that is never masked; only its preview is kept. */
export interface NeverMaskEntry {
  id: string
  preview: string
}

export interface RedactionEvent {
  id: string
  time: string
  member_name: string
  kind: string
  label?: string
  action: RedactionAction
  preview: string
  client: string
  count: number
}

export interface ConnectorField {
  key: string
  kind: 'text' | 'url' | 'secret' | 'textarea' | 'secret_textarea' | 'select'
  required: boolean
  default?: string
  options?: string[]
}

export interface SyncRun {
  connector: string
  started_at: string
  finished_at: string
  people: number
  created: number
  linked: number
  updated: number
  disabled: number
  enabled: number
  problems?: string[]
  error?: string
}

export interface Delivery {
  channel: string
  event: string
  time: string
  error?: string
}

export interface Integration {
  id: string
  category: 'login' | 'directory' | 'notify'
  region: 'global' | 'cn'
  status: 'connected' | 'available'
  synced_at?: string
  synced_users?: number
  fields: ConnectorField[]
  /** Values for the administrator to copy into the provider, by name. */
  shows?: Record<string, string>
  /** Saved settings, secrets left out. */
  config?: Record<string, string>
  /** Secret fields that have a saved value. */
  secrets_set?: string[]
  /** A directory the console reads itself, hourly; others push changes. */
  pulls?: boolean
  owner_only: boolean
  last_run?: SyncRun
  last_delivery?: Delivery
}

/** What an employee sees about themselves. */
export interface Me {
  member: Member
  department: string
  keys: ApiKey[]
  logs: RequestLog[]
  models: string[]
  api_base_url: string
  key_prefix: string
  /** False when the workspace leaves creating keys to administrators. */
  can_create_keys: boolean
  /** Whether the gateway checks requests for secrets and labels their use. */
  redaction: boolean
  usage_labels: boolean
  /** The model the company has label requests, sent each latest message after masking; "" for keywords. */
  usage_label_model: string
}

/** A plugin's own on/off switch; labeled from its locale, options.<key>. */
export interface PluginOption {
  key: string
  default: boolean
}

/** Who besides owners and administrators can open a plugin. */
export type PluginAccess = 'admins' | 'everyone' | 'departments'

export interface PluginManifest {
  id: string
  version: string
  builtin: boolean
  category: string
  options?: PluginOption[]
  /** False when an administrator turned the plugin off. */
  enabled: boolean
  /** Whether the viewer sees it in the sidebar. */
  visible: boolean
  access: PluginAccess
  departments: string[]
  /** The options as set. */
  values: Record<string, boolean>
}

/** Gateway features an administrator can switch off for the workspace. */
export interface Features {
  redaction: boolean
  usage_labels: boolean
  /** Whether ordinary members may create their own keys. */
  member_keys: boolean
  /** IANA time zone whose midnights start report days and weeks; "" is UTC. */
  report_timezone: string
  /** The key and model that label what requests are for; null for keywords. */
  usage_classifier: UsageClassifier | null
}

/**
 * An enterprise-wide key and a model that label requests in place of
 * keywords. The calls are paid from the company balance and stop at the
 * key's limits. key_unavailable: the key is revoked, off, expired or
 * spent, and keywords label requests until it works again.
 */
export interface UsageClassifier {
  key_id: string
  model: string
  status: 'active' | 'key_unavailable'
}

/** How people sign in; company_only takes effect while providers is not empty. */
export interface SignInSettings {
  company_only: boolean
  providers: string[]
}

export interface WorkspaceSettings {
  features: Features
  sign_in: SignInSettings
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export function cacheHitRate(t: UsageTotals): number {
  const prompt = t.input_tokens + t.cache_read_tokens
  return prompt === 0 ? 0 : t.cache_read_tokens / prompt
}

/** A newly created key. secret is shown once and never again. */
export interface CreatedKey {
  key: ApiKey
  secret: string
}
