import { readCsv, readXlsx } from './read'

/**
 * Turns another platform's usage export into the totals Teamflare imports:
 * requests, tokens and cost per old-platform user, model and day. Rows are
 * first summed by hour, so changing the file's time zone or the cost rate
 * does not mean reading the files again.
 */

export type ImportSource = 'newapi' | 'sub2api' | 'csv'

/**
 * What the cost cells are in: dollars; yuan or another currency the old
 * platform showed (needs a rate); raw quota units (New API set to show
 * tokens, or a quota column; needs units per dollar); or no cost at all.
 */
export type CostUnit = 'usd' | 'cny' | 'other' | 'quota' | 'none'

interface Totals {
  requests: number
  input: number
  output: number
  cacheRead: number
  cacheWrite: number
  cost: number
}

/** Files read so far, summed by hour, old-platform user and model. */
export interface Parsed {
  source: ImportSource
  files: string[]
  costUnit: CostUnit
  /** The currency symbol the cost cells carried, when not dollars. */
  costSymbol: string
  /** Some times had no zone and are wall-clock times of the file's zone. */
  naive: boolean
  /** The files have no user column: everything is one account's. */
  noUser: boolean
  /** Emails seen for each old-platform user. */
  emails: Map<string, string>
  /** Rows skipped: other log types, unreadable times. */
  skippedType: number
  skippedTime: number
  /** Keyed hour, user, model; see bucketKey. */
  buckets: Map<string, Totals>
}

/** Thrown when a file is not the export the source names. */
export class ImportFileError extends Error {
  readonly file: string
  constructor(code: 'unrecognized' | 'not_xlsx' | 'unsupported_zip' | 'empty', file: string) {
    super(code)
    this.file = file
  }
}

export function emptyParsed(source: ImportSource): Parsed {
  return {
    source,
    files: [],
    costUnit: 'none',
    costSymbol: '',
    naive: false,
    noUser: false,
    emails: new Map(),
    skippedType: 0,
    skippedTime: 0,
    buckets: new Map(),
  }
}

// ---- Columns -------------------------------------------------------------

type Field =
  | 'time'
  | 'type'
  | 'user'
  | 'email'
  | 'model'
  | 'requests'
  | 'input'
  | 'output'
  | 'cacheRead'
  | 'cacheWrite'
  | 'cost'
  | 'quota'

type Columns = Partial<Record<Field, number>>

const norm = (s: string) => s.trim().toLowerCase()

/**
 * New API's export header in each of its languages (web/src/features/
 * usage-logs/lib/export.ts; its locales).
 */
export const NEWAPI_HEADERS: Partial<Record<Field, string[]>> = {
  time: ['Time', '时间', '時間', 'Heure', 'Время', 'Thời gian'],
  type: ['Type', '类型', '類型', 'タイプ', 'Тип', 'Loại'],
  user: ['User', '用户', '用戶', 'ユーザー', 'Utilisateurs', 'Пользователь', 'Người dùng'],
  model: ['Model', '模型', 'モデル', 'Modèle', 'Модель', 'Mô hình'],
  input: [
    'Input Tokens',
    '输入 Token',
    '輸入 Token',
    '入力トークン',
    "Tokens d'entrée",
    'Входные токены',
    'Token đầu vào',
  ],
  output: [
    'Output Tokens',
    '输出 Token',
    '輸出 Token',
    '出力トークン',
    'Tokens de sortie',
    'Выходные токены',
    'Token đầu ra',
  ],
  cacheRead: [
    'Cache Read',
    '缓存读取',
    '緩存讀取',
    'キャッシュ読み取り',
    'Lecture du cache',
    'Чтение кэша',
    'Đọc bộ nhớ đệm',
  ],
  cacheWrite: [
    'Cache Write',
    '缓存写入',
    '緩存寫入',
    'キャッシュ書き込み',
    'Écriture du cache',
    'Запись в кэш',
    'Ghi bộ nhớ đệm',
  ],
  cost: ['Cost', '费用', '費用', 'コスト', 'Coût', 'Стоимость', 'Chi phí'],
}

/** New API's "consume" log type in each language; other types are skipped. */
const NEWAPI_CONSUME = new Set(['consume', '消耗', '消費', 'consommation', 'расход', 'tiêu thụ'])

/** sub2api's admin usage export (views/admin/UsageView.vue), in English and Chinese. */
const SUB2API_HEADERS: Partial<Record<Field, string[]>> = {
  time: ['Time', '时间'],
  email: ['User', '用户'],
  user: ['Username', '用户名'],
  model: ['Requested Model', '请求模型', 'Requested', '请求', 'Model', '模型'],
  input: ['Input Tokens', '输入 Token', '输入 Tokens'],
  output: ['Output Tokens', '输出 Token', '输出 Tokens'],
  cacheRead: ['Cache Read Tokens', '缓存读取 Token', 'Cache Read', '缓存读取'],
  cacheWrite: ['Cache Creation Tokens', '缓存创建 Token', 'Cache Creation', '缓存创建'],
  // What the user was charged, before the older "Actual" column.
  cost: ['User billed', '用户扣费', 'Actual', '实际'],
}

/** Our CSV template, also what the SQL for an older New API selects. */
export const TEMPLATE_HEADER = [
  'time',
  'username',
  'email',
  'model',
  'requests',
  'input_tokens',
  'output_tokens',
  'cache_read_tokens',
  'cache_write_tokens',
  'cost_usd',
]

const TEMPLATE_HEADERS: Partial<Record<Field, string[]>> = {
  time: ['time', 'created_at'],
  user: ['username', 'user'],
  email: ['email'],
  model: ['model', 'model_name'],
  requests: ['requests'],
  input: ['input_tokens', 'prompt_tokens'],
  output: ['output_tokens', 'completion_tokens'],
  cacheRead: ['cache_read_tokens'],
  cacheWrite: ['cache_write_tokens'],
  cost: ['cost_usd'],
  quota: ['quota'],
}

function columnsOf(header: string[], names: Partial<Record<Field, string[]>>): Columns {
  const at = new Map<string, number>()
  header.forEach((h, i) => {
    const k = norm(h)
    if (!at.has(k)) at.set(k, i)
  })
  const cols: Columns = {}
  for (const [field, aliases] of Object.entries(names) as [Field, string[]][]) {
    for (const a of aliases) {
      const i = at.get(norm(a))
      if (i !== undefined) {
        cols[field] = i
        break
      }
    }
  }
  return cols
}

/** Columns by position, for an export whose header is in another language. */
function positional(source: ImportSource, width: number): Columns | null {
  if (source === 'newapi' && width === 17) {
    return { time: 0, type: 1, user: 2, model: 5, input: 8, output: 9, cacheRead: 10, cacheWrite: 11, cost: 12 }
  }
  if (source === 'newapi' && width === 15) {
    return { time: 0, type: 1, model: 4, input: 6, output: 7, cacheRead: 8, cacheWrite: 9, cost: 10 }
  }
  if (source === 'sub2api' && width >= 29) {
    return { time: 0, email: 1, user: 2, model: 5, input: 15, output: 16, cacheRead: 17, cacheWrite: 18, cost: 28 }
  }
  return null
}

// ---- Values --------------------------------------------------------------

/** Drops the apostrophe New API puts before text a spreadsheet would run. */
function cellText(s: string | undefined): string {
  const t = (s ?? '').trim()
  return t.length > 1 && t[0] === "'" && /^[=+\-@\t\r]/.test(t.slice(1)) ? t.slice(1) : t
}

/**
 * Reads a number written in any locale: "1,234.5", "1.234,5", "0,0012",
 * "1 234". A lone comma is a decimal comma unless three digits follow it
 * in a number that does not start with 0.
 */
export function parseNumber(s: string): number {
  let t = s.replace(/[\s  ']/g, '')
  if (t === '' || t === '-') return 0
  const comma = t.lastIndexOf(',')
  const dot = t.lastIndexOf('.')
  if (comma >= 0 && dot >= 0) {
    t = comma > dot ? t.replace(/\./g, '').replace(',', '.') : t.replace(/,/g, '')
  } else if (comma >= 0) {
    const tail = t.length - comma - 1
    const decimal = t.indexOf(',') === comma && (tail !== 3 || /^-?0,/.test(t))
    t = decimal ? t.replace(',', '.') : t.replace(/,/g, '')
  }
  const n = Number(t)
  return Number.isFinite(n) ? n : 0
}

/** A cost cell split into its currency symbol and amount. */
function parseMoney(s: string): { symbol: string; value: number } | null {
  const t = s.trim()
  if (t === '' || t === '-') return null
  const m = /^([^\d+\-.,]*?)\s*([+-]?[\d.,\s  ]*\d)\s*([^\d]*)$/.exec(t)
  if (!m) return null
  return { symbol: (m[1] || m[3]).trim(), value: parseNumber(m[2]) }
}

function unitOf(symbol: string): CostUnit {
  if (symbol === '') return 'quota'
  if (['$', 'us$', 'usd'].includes(norm(symbol))) return 'usd'
  if (['¥', '￥', 'cn¥', 'cny', 'rmb', '元'].includes(norm(symbol))) return 'cny'
  return 'other'
}

/**
 * A time as the hour it falls in. Times with a zone (ISO 8601 with Z or an
 * offset, Unix seconds or milliseconds) give a UTC hour, "z<hour>"; wall-
 * clock times give "n<hour>", the hour as if the wall clock were UTC, placed
 * in the file's zone later. Excel serial dates are wall-clock times. A date
 * alone gives "d<hour>" of its midnight, which keeps its date.
 */
function hourOf(raw: string): string | null {
  const s = raw.trim()
  if (s === '') return null
  if (/^\d+(\.\d+)?$/.test(s)) {
    const n = Number(s)
    if (n > 20_000 && n < 80_000) return 'n' + Math.floor((n - 25_569) * 24)
    if (n > 1e9 && n < 1e11) return 'z' + Math.floor(n / 3600)
    if (n > 1e12 && n < 1e14) return 'z' + Math.floor(n / 3_600_000)
    return null
  }
  if (/(?:Z|[+-]\d\d:?\d\d)$/i.test(s)) {
    // Not every browser parses more than three fraction digits.
    const ms = Date.parse(s.replace(' ', 'T').replace(/(\.\d{3})\d+/, '$1'))
    return Number.isFinite(ms) ? 'z' + Math.floor(ms / 3_600_000) : null
  }
  const m = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[ T](\d{1,2}):(\d{2}))?/.exec(s)
  if (!m) return null
  const ms = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]), m[4] === undefined ? 0 : Number(m[4]))
  if (!Number.isFinite(ms)) return null
  // A date without a time is a day's total and keeps its date in any zone.
  return (m[4] === undefined ? 'd' : 'n') + Math.floor(ms / 3_600_000)
}

function bucketKey(hour: string, user: string, model: string) {
  return `${hour}\u0001${user}\u0001${model}`
}

// ---- Reading -------------------------------------------------------------

/**
 * The layout and columns of a header row: the source's own export or our
 * template, whichever names more columns; then the source's export by
 * position, for a header in a language not listed. Null when neither fits.
 */
function headerOf(source: ImportSource, row: string[]): [ImportSource, Columns] | null {
  const usable = (c: Columns | null): c is Columns => c !== null && c.time !== undefined && c.model !== undefined
  const own = source === 'newapi' ? NEWAPI_HEADERS : source === 'sub2api' ? SUB2API_HEADERS : TEMPLATE_HEADERS
  const named = columnsOf(row, own)
  const template = source === 'csv' ? named : columnsOf(row, TEMPLATE_HEADERS)
  const size = (c: Columns) => (usable(c) ? Object.keys(c).length : 0)
  if (size(template) > size(named)) return ['csv', template]
  if (usable(named)) return [source, named]
  const byPosition = positional(source, row.length)
  return usable(byPosition) ? [source, byPosition] : null
}

/**
 * Reads one file into p. Throws ImportFileError when the file is not the
 * export the source names.
 */
export async function readInto(p: Parsed, file: File, onProgress?: (rows: number) => void): Promise<void> {
  let cols: Columns = {}
  // Which layout the file turned out to be: the source's own export, or our
  // template (also what the SQL for an older New API gives).
  let layout: ImportSource = p.source
  let rows = 0
  let header = true
  const isXlsx = /\.xlsx$/i.test(file.name)
  const onRow = (row: string[]) => {
    if (row.every((cell) => cell.trim() === '')) return
    if (header) {
      header = false
      const found = headerOf(p.source, row)
      if (!found) throw new ImportFileError('unrecognized', file.name)
      ;[layout, cols] = found
      if (cols.user === undefined && cols.email === undefined) p.noUser = true
      return
    }
    const c = cols
    const get = (f: Field) => (c[f] === undefined ? '' : cellText(row[c[f]!]))
    if (c.type !== undefined && !NEWAPI_CONSUME.has(norm(get('type')))) {
      p.skippedType++
      return
    }
    const hour = hourOf(get('time'))
    if (!hour) {
      p.skippedTime++
      return
    }
    if (hour[0] === 'n') p.naive = true
    const email = get('email')
    // sub2api usernames may be blank or shared; its emails are unique.
    const user = layout === 'sub2api' ? email || get('user') : get('user') || email
    if (email && user) p.emails.set(user, email)
    const model = get('model') || 'unknown'
    const key = bucketKey(hour, user, model)
    let b = p.buckets.get(key)
    if (!b) {
      b = { requests: 0, input: 0, output: 0, cacheRead: 0, cacheWrite: 0, cost: 0 }
      p.buckets.set(key, b)
    }
    // Without a requests column, or with the cell blank, a row is one request.
    const count = get('requests')
    b.requests += count === '' ? 1 : Math.max(0, Math.round(parseNumber(count)))
    b.input += parseNumber(get('input'))
    b.output += parseNumber(get('output'))
    b.cacheRead += parseNumber(get('cacheRead'))
    b.cacheWrite += parseNumber(get('cacheWrite'))
    if (c.cost !== undefined) {
      const money = parseMoney(get('cost'))
      if (money) {
        // Only New API writes a currency; sub2api and the template are dollars.
        const unit = layout === 'newapi' ? unitOf(money.symbol) : 'usd'
        if (p.costUnit === 'none') {
          p.costUnit = unit
          p.costSymbol = unit === 'usd' ? '' : money.symbol
        }
        b.cost += money.value
      }
    } else if (c.quota !== undefined) {
      if (p.costUnit === 'none') p.costUnit = 'quota'
      b.cost += parseNumber(get('quota'))
    }
    if (++rows % 20_000 === 0) onProgress?.(rows)
  }
  try {
    if (isXlsx) await readXlsx(file, onRow)
    else await readCsv(file, onRow)
  } catch (e) {
    if (e instanceof ImportFileError) throw e
    const code =
      e instanceof Error && (e.message === 'not_xlsx' || e.message === 'unsupported_zip') ? e.message : 'unrecognized'
    throw new ImportFileError(code as 'not_xlsx' | 'unsupported_zip', file.name)
  }
  if (header) throw new ImportFileError('empty', file.name)
  p.files.push(file.name)
  onProgress?.(rows)
}

// ---- Time zones ----------------------------------------------------------

const formats = new Map<string, Intl.DateTimeFormat>()

function format(zone: string) {
  let f = formats.get(zone)
  if (!f) {
    f = new Intl.DateTimeFormat('en-CA', {
      timeZone: zone || 'UTC',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
    formats.set(zone, f)
  }
  return f
}

/** The wall clock of zone at ms, as if it were UTC. */
function wallAt(zone: string, ms: number): number {
  const p: Record<string, number> = {}
  for (const part of format(zone).formatToParts(ms)) {
    if (part.type !== 'literal') p[part.type] = Number(part.value)
  }
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute)
}

/** The instant a wall-clock time of zone happens. */
function instantOf(zone: string, wall: number): number {
  let ms = wall - (wallAt(zone, wall) - wall)
  const again = wall - (wallAt(zone, ms) - ms)
  if (again !== ms) ms = again
  return ms
}

/** YYYY-MM-DD of a wall clock counted as UTC. */
function dateOf(wall: number): string {
  return new Date(wall).toISOString().slice(0, 10)
}

// ---- Building the upload -------------------------------------------------

/** Whose an old-platform user's usage is, as the console sends it. */
export interface UserChoice {
  name: string
  email: string
  member_id: string
}

export interface ImportBody {
  source: ImportSource
  timezone: string
  file_names: string[]
  days: string[]
  users: UserChoice[]
  models: string[]
  rows: number[][]
}

/** One old-platform user in the files, busiest first. */
export interface FileUser {
  name: string
  email: string
  requests: number
}

export interface Built {
  /** Null when nothing is left to import. */
  body: ImportBody | null
  first: string
  last: string
  requests: number
  costUSD: number
  users: FileUser[]
  models: number
  /** Requests on days before the earliest day kept, or after today. */
  skippedOld: number
}

export interface BuildOptions {
  /** Zone of wall-clock times in the files. */
  fileZone: string
  /** The console's report zone, where days are cut. */
  reportZone: string
  /** Dollars per cost unit: 1 for dollars, 1/rate for a currency, 1/units for quota. */
  usdPer: number
  /** Whose each user's usage is; users missing here go to nobody. */
  choices: Map<string, { email: string; member_id: string }>
  /** Name for the one account of a file without a user column. */
  selfName: string
  /** The earliest and latest dates to keep, YYYY-MM-DD in the report zone. */
  earliest: string
  latest: string
}

/** The upload for p, with what it holds. */
export function build(p: Parsed, o: BuildOptions): Built {
  const days = new Map<string, number>()
  const users = new Map<string, number>()
  const models = new Map<string, number>()
  const rows = new Map<string, number[]>()
  const perUser = new Map<string, number>()
  const dayOfHour = new Map<string, string>()
  let requests = 0
  let cost = 0
  let skippedOld = 0
  let first = ''
  let last = ''
  const index = (m: Map<string, number>, k: string) => {
    let i = m.get(k)
    if (i === undefined) {
      i = m.size
      m.set(k, i)
    }
    return i
  }
  for (const [key, b] of p.buckets) {
    const [hour, rawUser, model] = key.split('\u0001')
    let day = dayOfHour.get(hour)
    if (day === undefined) {
      const n = Number(hour.slice(1)) * 3_600_000
      if (hour[0] === 'd') day = dateOf(n)
      else day = dateOf(wallAt(o.reportZone, hour[0] === 'z' ? n : instantOf(o.fileZone, n)))
      dayOfHour.set(hour, day)
    }
    if (day < o.earliest || day > o.latest) {
      skippedOld += b.requests
      continue
    }
    const user = rawUser || o.selfName
    const rowKey = `${day}\u0001${user}\u0001${model}`
    let r = rows.get(rowKey)
    if (!r) {
      r = [index(days, day), index(users, user), index(models, model), 0, 0, 0, 0, 0, 0]
      rows.set(rowKey, r)
    }
    const usd = b.cost * o.usdPer
    r[3] += b.requests
    r[4] += Math.round(b.input)
    r[5] += Math.round(b.output)
    r[6] += Math.round(b.cacheRead)
    r[7] += Math.round(b.cacheWrite)
    r[8] += usd
    requests += b.requests
    cost += usd
    perUser.set(user, (perUser.get(user) ?? 0) + b.requests)
    if (!first || day < first) first = day
    if (!last || day > last) last = day
  }
  const fileUsers: FileUser[] = [...perUser]
    .map(([name, n]) => ({ name, email: p.emails.get(name) ?? '', requests: n }))
    .sort((a, b) => b.requests - a.requests || a.name.localeCompare(b.name))
  const out: number[][] = []
  for (const r of rows.values()) {
    if (r[3] <= 0) continue
    r[8] = Math.round(r[8] * 1e6) / 1e6
    out.push(r)
  }
  const body: ImportBody | null =
    out.length === 0
      ? null
      : {
          source: p.source,
          timezone: o.reportZone,
          file_names: p.files,
          days: [...days.keys()],
          users: [...users.keys()].map((name) => {
            const c = o.choices.get(name)
            return { name, email: c?.email ?? p.emails.get(name) ?? '', member_id: c?.member_id ?? '' }
          }),
          models: [...models.keys()],
          rows: out,
        }
  return { body, first, last, requests, costUSD: cost, users: fileUsers, models: models.size, skippedOld }
}

/** Example rows for the CSV template: one request, and a day's total. */
export const TEMPLATE_ROWS: (string | number)[][] = [
  ['2026-11-03 09:30:00', 'alice', 'alice@company.example', 'claude-sonnet-5-5', 1, 1200, 350, 0, 0, 0.0089],
  ['2026-11-03', 'bob', 'bob@company.example', 'gpt-5.5', 42, 180000, 52000, 96000, 0, 1.73],
]

/**
 * For an older New API without an export button: its logs table as our
 * template (consume rows only; quota is converted with units per dollar).
 */
export const NEWAPI_SQL = `SELECT created_at AS time, username, model_name AS model,
       prompt_tokens AS input_tokens, completion_tokens AS output_tokens, quota
FROM logs
WHERE type = 2
ORDER BY created_at;`
