/**
 * Reads the rows of the files another platform exports, in the browser:
 * CSV (New API, our template) and XLSX (sub2api). Nothing here leaves the
 * page; the import keeps only daily totals.
 */

/** Called with each row; returns nothing. */
export type RowSink = (row: string[]) => void

/**
 * Reads a CSV file chunk by chunk: quoted cells, doubled quotes, CRLF and a
 * UTF-8 byte order mark. A spreadsheet guard (a leading apostrophe before
 * =, +, -, @) is left for the caller.
 */
export async function readCsv(file: Blob, onRow: RowSink): Promise<void> {
  const reader = file.stream().pipeThrough(new TextDecoderStream()).getReader()
  // 0: outside quotes; 1: inside quotes; 2: a quote inside quotes, which
  // either doubles (a literal quote) or ends the quoted part.
  let state = 0
  let row: string[] = []
  let cell = ''
  let first = true
  for (;;) {
    // A stream is read one chunk after another.
    // oxlint-disable-next-line no-await-in-loop
    const { value, done } = await reader.read()
    if (done) break
    let text = value
    if (first) {
      if (text.charCodeAt(0) === 0xfeff) text = text.slice(1)
      first = false
    }
    let start = 0
    for (let i = 0; i < text.length; i++) {
      const ch = text.charCodeAt(i)
      if (state === 1) {
        if (ch === 34) {
          cell += text.slice(start, i)
          start = i + 1
          state = 2
        }
        continue
      }
      if (state === 2) {
        if (ch === 34) {
          cell += '"'
          start = i + 1
          state = 1
          continue
        }
        state = 0
      }
      if (ch === 34) {
        cell += text.slice(start, i)
        start = i + 1
        state = 1
      } else if (ch === 44) {
        row.push(cell + text.slice(start, i))
        cell = ''
        start = i + 1
      } else if (ch === 10 || ch === 13) {
        cell += text.slice(start, i)
        start = i + 1
        // \r\n ends one row: the \n after a \r is skipped.
        if (ch === 10 && i > 0 && text.charCodeAt(i - 1) === 13) continue
        row.push(cell)
        if (row.length > 1 || row[0] !== '') onRow(row)
        row = []
        cell = ''
      }
    }
    if (state !== 2) cell += text.slice(start)
  }
  if (cell !== '' || row.length > 0) {
    row.push(cell)
    onRow(row)
  }
}

const decoder = new TextDecoder()

async function inflate(data: Uint8Array<ArrayBuffer>, method: number): Promise<string> {
  if (method === 0) return decoder.decode(data)
  if (method !== 8) throw new Error('unsupported_zip')
  const stream = new Blob([data]).stream().pipeThrough(new DecompressionStream('deflate-raw'))
  return new Response(stream).text()
}

/** The text of the zip entries whose names pass want, by name. */
async function unzip(file: Blob, want: (name: string) => boolean): Promise<Map<string, string>> {
  const buf = new Uint8Array(await file.arrayBuffer())
  const view = new DataView(buf.buffer)
  // The end of central directory record is within the last 64 KiB.
  let end = -1
  for (let i = buf.length - 22; i >= Math.max(0, buf.length - 65_557); i--) {
    if (view.getUint32(i, true) === 0x06054b50) {
      end = i
      break
    }
  }
  if (end < 0) throw new Error('not_xlsx')
  const count = view.getUint16(end + 10, true)
  let at = view.getUint32(end + 16, true)
  const wanted: Promise<[string, string]>[] = []
  for (let n = 0; n < count; n++) {
    if (view.getUint32(at, true) !== 0x02014b50) throw new Error('not_xlsx')
    const method = view.getUint16(at + 10, true)
    const size = view.getUint32(at + 20, true)
    const nameLen = view.getUint16(at + 28, true)
    const extraLen = view.getUint16(at + 30, true)
    const commentLen = view.getUint16(at + 32, true)
    const local = view.getUint32(at + 42, true)
    const name = decoder.decode(buf.subarray(at + 46, at + 46 + nameLen))
    at += 46 + nameLen + extraLen + commentLen
    if (!want(name)) continue
    const dataStart = local + 30 + view.getUint16(local + 26, true) + view.getUint16(local + 28, true)
    wanted.push(inflate(buf.slice(dataStart, dataStart + size), method).then((text) => [name, text]))
  }
  return new Map(await Promise.all(wanted))
}

const entities: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'" }

function unescapeXml(s: string): string {
  return s.replace(/&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos);/g, (_, e: string) =>
    e[0] === '#'
      ? String.fromCodePoint(e[1] === 'x' ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10))
      : entities[e],
  )
}

/** The text runs of an element, joined. */
function textOf(xml: string): string {
  let out = ''
  for (const m of xml.matchAll(/<t(?:\s[^>]*)?>([\s\S]*?)<\/t>/g)) out += m[1]
  return unescapeXml(out)
}

/** The zero-based column of a cell reference such as "AB12". */
function columnOf(ref: string): number {
  let n = 0
  for (const ch of ref) {
    const c = ch.charCodeAt(0)
    if (c < 65 || c > 90) break
    n = n * 26 + (c - 64)
  }
  return n - 1
}

/**
 * Reads the first worksheet of an XLSX file: shared, inline and formula
 * strings, and numbers as written (dates stay serial numbers).
 */
export async function readXlsx(file: Blob, onRow: RowSink): Promise<void> {
  const files = await unzip(file, (n) => n === 'xl/sharedStrings.xml' || /^xl\/worksheets\/sheet\d+\.xml$/.test(n))
  const sheets = [...files.keys()]
    .filter((n) => n.startsWith('xl/worksheets/'))
    .sort((a, b) => Number(/\d+/.exec(a.slice(14))?.[0]) - Number(/\d+/.exec(b.slice(14))?.[0]))
  if (sheets.length === 0) throw new Error('not_xlsx')
  const shared: string[] = []
  for (const m of (files.get('xl/sharedStrings.xml') ?? '').matchAll(/<si>([\s\S]*?)<\/si>/g)) shared.push(textOf(m[1]))
  const sheet = files.get(sheets[0]) ?? ''
  // An empty row may be written as <row r="5"/>.
  for (const r of sheet.matchAll(/<row\b[^>]*?(?:\/>|>([\s\S]*?)<\/row>)/g)) {
    const row: string[] = []
    for (const c of (r[1] ?? '').matchAll(/<c\b([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g)) {
      const attrs = c[1]
      const ref = /\br="([A-Z]+)\d*"/.exec(attrs)?.[1]
      const col = ref ? columnOf(ref) : row.length
      const type = /\bt="(\w+)"/.exec(attrs)?.[1] ?? 'n'
      const body = c[2] ?? ''
      let value = ''
      if (type === 'inlineStr') value = textOf(body)
      else {
        const v = /<v>([\s\S]*?)<\/v>/.exec(body)?.[1] ?? ''
        value = type === 's' ? (shared[Number(v)] ?? '') : unescapeXml(v)
      }
      while (row.length < col) row.push('')
      row[col] = value
    }
    onRow(row)
  }
}
