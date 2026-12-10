import type { Member } from '@/lib/types'
import { NEWAPI_HEADERS } from './parse'

/**
 * A made-up New API usage export for the demo, so a guest can walk through
 * an import: the demo company's pilot on a self-hosted New API in the three
 * months before it moved to Modelflare (the demo's own history starts about
 * nine months ago at some $50 a week, which the pilot grows into; see
 * buildHistory in internal/source/demo). Usernames are
 * members' email names, as many self-hosted New APIs have them, plus a
 * shared bot account nobody owns and a few top-ups the import skips.
 */
export function demoNewApiExport(members: Member[], zh: boolean): File {
  const random = mulberry32(20261208)
  const pick = <T>(list: T[]) => list[Math.floor(random() * list.length)]
  const between = (lo: number, hi: number) => lo + random() * (hi - lo)

  const people = members
    .filter((m) => m.role === 'member' && m.status === 'active' && m.email.includes('@'))
    .sort((a, b) => a.id.localeCompare(b.id))
    .slice(0, 9)
    .map((m) => m.email.split('@')[0])
  const users = [...people, 'ops-bot']
  const primary = new Map(users.map((u) => [u, pick(MODELS)]))

  const lang = zh ? 1 : 0
  const header = [
    NEWAPI_HEADERS.time![lang],
    NEWAPI_HEADERS.type![lang],
    NEWAPI_HEADERS.user![lang],
    zh ? '令牌' : 'Token',
    zh ? '分组' : 'Group',
    NEWAPI_HEADERS.model![lang],
    zh ? '用时' : 'Use time',
    zh ? '流式' : 'Stream',
    NEWAPI_HEADERS.input![lang],
    NEWAPI_HEADERS.output![lang],
    NEWAPI_HEADERS.cacheRead![lang],
    NEWAPI_HEADERS.cacheWrite![lang],
    NEWAPI_HEADERS.cost![lang],
    'IP',
    zh ? '渠道' : 'Channel',
    zh ? '请求 ID' : 'Request ID',
    zh ? '详情' : 'Details',
  ]
  const consume = zh ? '消耗' : 'Consume'
  const topUp = zh ? '充值' : 'Top-up'
  const yes = zh ? '是' : 'Yes'

  const lines = [header.join(',')]
  const today = Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth(), new Date().getUTCDate())
  const first = 362
  const last = 272
  let id = 0
  for (let ago = first; ago >= last; ago--) {
    const day = today - ago * 86_400_000
    const weekend = [0, 6].includes(new Date(day).getUTCDay())
    // The pilot grew over the three months.
    const progress = (first - ago) / (first - last)
    for (const user of users) {
      const bot = user === 'ops-bot'
      if (random() > (weekend ? 0.12 : bot ? 0.9 : 0.45 + 0.35 * progress)) continue
      const requests = Math.round((bot ? 30 : 6) + random() * 36 * (0.4 + progress))
      for (let n = 0; n < requests; n++) {
        const model = random() < 0.7 ? primary.get(user)! : pick(MODELS)
        const input = Math.round(between(3000, 20000))
        const cacheRead = model.cache > 0 && random() < 0.6 ? Math.round(between(10000, 60000)) : 0
        const output = Math.round(between(300, 2500))
        const cost = (input * model.input + output * model.output + cacheRead * model.cache) / 1e6
        const at = day + Math.floor(between(bot ? 0 : 9, bot ? 24 : 20) * 3_600_000)
        lines.push(
          [
            wallTime(at),
            consume,
            user,
            bot ? 'ops' : 'default',
            'default',
            model.id,
            `${Math.round(between(1, 30))}s`,
            yes,
            input,
            output,
            cacheRead,
            0,
            '$' + cost.toFixed(6),
            '',
            '',
            `req-${(++id).toString(36)}`,
            '',
          ].join(','),
        )
      }
    }
    if (ago % 30 === 0) {
      lines.push(
        [
          wallTime(day + 10 * 3_600_000),
          topUp,
          'admin',
          '',
          '',
          '',
          '',
          '',
          0,
          0,
          0,
          0,
          '$200.000000',
          '',
          '',
          '',
          '',
        ].join(','),
      )
    }
  }
  return new File(['\uFEFF' + lines.join('\r\n') + '\r\n'], 'new-api-logs-sample.csv', { type: 'text/csv' })
}

/** Prices per million tokens, input, output and cache read. */
const MODELS = [
  { id: 'claude-sonnet-5-5', input: 3, output: 15, cache: 0.3 },
  { id: 'claude-haiku-5-5', input: 1, output: 5, cache: 0.1 },
  { id: 'gpt-6.1-terra', input: 1.25, output: 10, cache: 0.125 },
  { id: 'deepseek-v4-pro', input: 0.6, output: 2.4, cache: 0.06 },
]

/** YYYY-MM-DD HH:MM:SS of ms, as New API writes it: no time zone. */
function wallTime(ms: number): string {
  return new Date(ms).toISOString().slice(0, 19).replace('T', ' ')
}

/** A small seeded random generator, so every guest gets the same file. */
function mulberry32(seed: number) {
  let a = seed
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}
