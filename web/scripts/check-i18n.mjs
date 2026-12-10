// Checks that every language has the same keys as English, and that every
// literal key passed to t() in the source exists. Plural keys are compared by
// their base name, since languages differ in which plural forms they need.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'

const root = new URL('..', import.meta.url).pathname
const pluginsDir = join(root, '../plugins')
const PLURAL = /_(zero|one|two|few|many|other)$/

function flatten(obj, prefix = '', out = new Set()) {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object') flatten(v, key, out)
    else out.add(key.replace(PLURAL, ''))
  }
  return out
}

const load = (p) => JSON.parse(readFileSync(p, 'utf8'))
const bundles = {
  en: flatten(load(join(root, 'src/i18n/locales/en.json'))),
  'zh-CN': flatten(load(join(root, 'src/i18n/locales/zh-CN.json'))),
}
for (const id of readdirSync(pluginsDir)) {
  const dir = join(pluginsDir, id, 'web/locales')
  if (!statSync(join(pluginsDir, id)).isDirectory()) continue
  for (const lng of Object.keys(bundles)) {
    try {
      flatten(load(join(dir, `${lng}.json`)), `plugins.${id}`, bundles[lng])
    } catch (e) {
      if (e.code !== 'ENOENT') throw e
    }
  }
}

const problems = []
for (const [lng, keys] of Object.entries(bundles)) {
  if (lng === 'en') continue
  for (const k of bundles.en) if (!keys.has(k)) problems.push(`${lng}: missing ${k}`)
  for (const k of keys) if (!bundles.en.has(k)) problems.push(`${lng}: extra ${k}`)
}

function* sources(dir) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist') continue
    const p = join(dir, name)
    if (statSync(p).isDirectory()) yield* sources(p)
    else if (/\.tsx?$/.test(name)) yield p
  }
}
const literal = /\bt\(\s*'([^'`$]+)'/g
for (const file of [...sources(join(root, 'src')), ...sources(pluginsDir)]) {
  const text = readFileSync(file, 'utf8')
  for (const m of text.matchAll(literal)) {
    if (!bundles.en.has(m[1])) problems.push(`${relative(root, file)}: unknown key ${m[1]}`)
  }
  for (const m of text.matchAll(/label: '([a-z][\w.-]+)'/g)) {
    if (m[1].includes('.') && !bundles.en.has(m[1])) problems.push(`${relative(root, file)}: unknown nav key ${m[1]}`)
  }
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`i18n ok: ${bundles.en.size} keys`)
