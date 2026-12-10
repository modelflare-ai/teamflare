import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Check, Copy, Download, FileUp, Sparkles, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import { browserTimeZone, TimezoneSelect } from '@/components/timezone-select'
import { Button, Card, cx, PageHeader, Query, Segmented, Table, Td, Th } from '@/components/ui'
import { api, ApiError, useApi, useWrite } from '@/lib/api'
import { demoImport, demoImports } from '@/lib/demo'
import { downloadCsv } from '@/lib/csv'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type {
  Department,
  ImportedUser,
  ImportSourceId,
  Member,
  Page,
  UsageImport,
  UsageImports,
  WorkspaceSettings,
} from '@/lib/types'
import {
  build,
  emptyParsed,
  type ImportBody,
  ImportFileError,
  NEWAPI_SQL,
  type Parsed,
  readInto,
  TEMPLATE_HEADER,
  TEMPLATE_ROWS,
} from '@/lib/usage-import/parse'
import { demoNewApiExport } from '@/lib/usage-import/sample'

/** The most rows one import takes; Modelflare refuses more. */
const MAX_ROWS = 200_000
/** How far back an import reaches, a little inside Modelflare's 400 days. */
const MAX_DAYS = 398

const SOURCE_NAMES: Record<ImportSourceId, string> = { newapi: 'New API', sub2api: 'sub2api', csv: 'CSV' }

/** Export steps shown for each source, by i18n key under usageImport.guide.<source>. */
const GUIDE_STEPS: Record<ImportSourceId, string[]> = {
  newapi: ['step1', 'step2', 'step3'],
  sub2api: ['step1', 'step2', 'step3'],
  csv: ['step1', 'step2', 'step3'],
}

interface Owner {
  email: string
  member_id: string
}

const NO_CHOICES = new Map<string, Owner>()

/** Every member, for choosing whose imported usage is. */
function useAllMembers() {
  const { i18n } = useTranslation()
  return useQuery({
    queryKey: ['members:all', i18n.language],
    queryFn: async () => {
      const get = (page: number) => api.get<Page<Member>>('members', { page, page_size: 100 })
      const first = await get(1)
      const pages = Math.min(50, Math.ceil(first.total / 100))
      const rest = await Promise.all(Array.from({ length: Math.max(0, pages - 1) }, (_, i) => get(i + 2)))
      return [first, ...rest].flatMap((p) => p.items).sort((a, b) => a.name.localeCompare(b.name))
    },
  })
}

/** YYYY-MM-DD in zone, days ago. */
function dateIn(zone: string, daysAgo: number): string {
  const d = new Date(Date.now() - daysAgo * 86_400_000)
  return new Intl.DateTimeFormat('en-CA', { timeZone: zone || 'UTC' }).format(d)
}

export function UsageImportPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const imports = useApi<UsageImports>('usage/imports')
  const members = useAllMembers()
  return (
    <>
      <PageHeader
        title={t('usageImport.title')}
        description={t('usageImport.description')}
        actions={
          <Button icon={ArrowLeft} onClick={() => navigate('/usage')}>
            {t('usageImport.back')}
          </Button>
        }
      />
      <div className="space-y-5">
        <NewImport existing={imports.data?.users ?? []} members={members.data ?? []} />
        <Query query={imports} rows={3}>
          {(d) => (
            <>
              {d.imports.length > 0 && <ImportList imports={d.imports} />}
              {d.users.length > 0 && <ImportedUsers users={d.users} members={members.data ?? []} />}
            </>
          )}
        </Query>
      </div>
    </>
  )
}

/** A member to own an old-platform user's usage, or an email for later. */
function OwnerPicker(props: { label: string; value: Owner; members: Member[]; onChange: (o: Owner) => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-wrap items-center gap-2">
      <select
        aria-label={props.label}
        value={props.value.member_id}
        onChange={(e) => props.onChange({ ...props.value, member_id: e.target.value })}
        className="h-8 max-w-64 min-w-40 rounded-lg border border-line bg-surface px-2.5 text-[13px] text-ink focus:outline-2 focus:outline-flare"
      >
        <option value="">{t('usageImport.map.noMember')}</option>
        {props.members.map((m) => (
          <option key={m.id} value={m.id}>
            {m.email ? `${m.name} (${m.email})` : m.name}
          </option>
        ))}
      </select>
      {!props.value.member_id && (
        <input
          type="email"
          aria-label={t('usageImport.map.email')}
          placeholder={t('usageImport.map.emailPlaceholder')}
          value={props.value.email}
          onChange={(e) => props.onChange({ ...props.value, email: e.target.value })}
          className={cx(inputClass, 'h-8 w-56')}
        />
      )}
    </div>
  )
}

/**
 * Whose a user's usage is before anyone chose: what an earlier import set,
 * else the member with the same email, else the member whose email or
 * name is the user's name, else the only member whose email starts with
 * the user's name and @ (self-hosted New APIs often name users so).
 */
function suggestOwner(name: string, email: string, existing: Map<string, ImportedUser>, members: Member[]): Owner {
  const saved = existing.get(name)
  if (saved) return { email: saved.email, member_id: saved.member_id }
  const lower = (s: string) => s.trim().toLowerCase()
  const byLocal = members.filter((m) => m.email && lower(m.email).split('@')[0] === lower(name))
  const match =
    members.find((m) => email && lower(m.email) === lower(email)) ??
    members.find((m) => lower(m.email) === lower(name) || lower(m.name) === lower(name)) ??
    (byLocal.length === 1 ? byLocal[0] : undefined)
  return { email, member_id: match?.id ?? '' }
}

function NewImport(props: { existing: ImportedUser[]; members: Member[] }) {
  const { t, i18n } = useTranslation()
  const f = useFormat()
  const session = useSession()
  // In the demo an import is kept in the page, like the demo's settings.
  const guest = session.mode === 'guest'
  const departments = useApi<Department[]>('departments', undefined, guest)
  const settings = useApi<WorkspaceSettings>('settings')
  const reportZone = settings.data?.features.report_timezone || 'UTC'
  const [source, setSource] = useState<ImportSourceId>('newapi')
  const [parsed, setParsed] = useState<Parsed | null>(null)
  const [reading, setReading] = useState<number | null>(null)
  const [fileError, setFileError] = useState('')
  const [fileZone, setFileZone] = useState(browserTimeZone)
  const [rate, setRate] = useState('')
  const [quotaPerUSD, setQuotaPerUSD] = useState('500000')
  const [choices, setChoices] = useState<Record<string, Owner>>({})
  const [done, setDone] = useState<number | null>(null)
  const [copied, setCopied] = useState(false)
  const create = useWrite((v: { body: ImportBody; first: string; last: string }) => {
    if (!guest) return api.post<UsageImport>('usage/imports', v.body)
    const overlap = demoImports().some((i) => i.body.source === v.body.source && i.from <= v.last && i.to >= v.first)
    if (overlap) return Promise.reject(new ApiError(409, 'import_overlaps', 'import overlaps an earlier one'))
    const directory = { members: props.members, departments: departments.data ?? [] }
    return demoImport(v.body, session.user?.name ?? '', directory)
  })

  const existing = useMemo(() => new Map(props.existing.map((u) => [u.name, u])), [props.existing])
  const unit = parsed?.costUnit ?? 'none'
  const usdPer =
    unit === 'cny' || unit === 'other'
      ? 1 / (Number(rate) || NaN)
      : unit === 'quota'
        ? 1 / (Number(quotaPerUSD) || NaN)
        : 1
  const rateMissing = (unit === 'cny' || unit === 'other' || unit === 'quota') && !(usdPer > 0 && isFinite(usdPer))
  const selfName = t('usageImport.selfUser')

  // Owners are filled in on submit, so choosing one does not re-add the rows.
  const built = useMemo(() => {
    if (!parsed) return null
    return build(parsed, {
      fileZone,
      reportZone,
      usdPer: rateMissing ? 0 : usdPer,
      choices: NO_CHOICES,
      selfName,
      earliest: dateIn(reportZone, MAX_DAYS),
      latest: dateIn(reportZone, 0),
    })
  }, [parsed, fileZone, reportZone, usdPer, rateMissing, selfName])

  const ownerOf = (name: string, email: string) => choices[name] ?? suggestOwner(name, email, existing, props.members)

  function reset(next: ImportSourceId = source) {
    setSource(next)
    setParsed(null)
    setFileError('')
    setChoices({})
    create.reset()
  }

  async function onFiles(files: File[], from: ImportSourceId = source) {
    if (files.length === 0) return
    reset(from)
    setDone(null)
    setReading(0)
    const p = emptyParsed(from)
    try {
      // One file at a time into the same totals, so memory holds one file.
      // oxlint-disable-next-line no-await-in-loop
      for (const file of files) await readInto(p, file, setReading)
      setParsed(p)
    } catch (e) {
      if (e instanceof ImportFileError) {
        setFileError(t(`usageImport.fileErrors.${e.message}`, { file: e.file, source: SOURCE_NAMES[from] }))
      } else {
        setFileError(t('usageImport.fileErrors.unrecognized', { file: '', source: SOURCE_NAMES[from] }))
      }
    } finally {
      setReading(null)
    }
  }

  function submit() {
    if (!built?.body) return
    // Every user goes up with whose it is, chosen or suggested.
    const body = {
      ...built.body,
      users: built.body.users.map((u) => {
        const o = ownerOf(u.name, u.email)
        return { name: u.name, email: o.member_id ? '' : o.email.trim(), member_id: o.member_id }
      }),
    }
    const requests = built.requests
    create.mutate(
      { body, first: built.first, last: built.last },
      {
        onSuccess: () => {
          reset()
          setDone(requests)
        },
      },
    )
  }

  const tooMany = (built?.body?.rows.length ?? 0) > MAX_ROWS

  return (
    <Card title={t('usageImport.new.title')} description={t('usageImport.new.description')}>
      <div className="space-y-5">
        <Segmented
          label={t('usageImport.source')}
          value={source}
          onChange={(s) => reset(s)}
          options={(['newapi', 'sub2api', 'csv'] as const).map((s) => ({
            value: s,
            label: t(`usageImport.sources.${s}`),
          }))}
        />
        <div className="rounded-xl border border-line bg-canvas/60 p-4">
          <div className="text-sm font-medium text-ink">{t(`usageImport.guide.${source}.title`)}</div>
          <ol className="mt-2 list-decimal space-y-1.5 pl-5 text-[13px] leading-6 text-ink-soft">
            {GUIDE_STEPS[source].map((k) => (
              <li key={k}>{t(`usageImport.guide.${source}.${k}`)}</li>
            ))}
          </ol>
          {source === 'newapi' && (
            <div className="mt-3 space-y-2 text-xs leading-5 text-muted">
              <p>{t('usageImport.guide.newapi.self')}</p>
              <p>{t('usageImport.guide.newapi.old')}</p>
              <div className="relative">
                <pre className="overflow-x-auto rounded-lg border border-line bg-surface p-3 pr-10 font-mono text-[11px] leading-5 text-ink">
                  {NEWAPI_SQL}
                </pre>
                <Button
                  variant="ghost"
                  icon={copied ? Check : Copy}
                  aria-label={t('usageImport.guide.newapi.copySql')}
                  className="absolute top-1.5 right-1.5"
                  onClick={() => void navigator.clipboard.writeText(NEWAPI_SQL).then(() => setCopied(true))}
                />
              </div>
            </div>
          )}
          {source === 'csv' && (
            <Button
              className="mt-3"
              icon={Download}
              onClick={() => downloadCsv('teamflare-usage-template.csv', TEMPLATE_HEADER, TEMPLATE_ROWS)}
            >
              {t('usageImport.guide.csv.template')}
            </Button>
          )}
        </div>

        <label className="flex cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-line px-4 py-6 text-center hover:bg-line-soft/40">
          <FileUp className="size-5 text-muted" aria-hidden />
          <span className="text-sm font-medium text-ink">
            {reading !== null
              ? t('usageImport.reading', { count: reading, n: f.num(reading) })
              : t('usageImport.choose')}
          </span>
          <span className="text-xs text-muted">{t(`usageImport.accept.${source}`)}</span>
          <input
            type="file"
            multiple
            className="sr-only"
            accept={source === 'sub2api' ? '.xlsx' : '.csv,text/csv'}
            disabled={reading !== null}
            onChange={(e) => {
              void onFiles(Array.from(e.target.files ?? []))
              e.target.value = ''
            }}
          />
        </label>
        {guest && (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-flare-soft px-4 py-3">
            <p className="min-w-0 flex-1 text-xs leading-5 text-flare-ink">{t('usageImport.sample.hint')}</p>
            <Button
              icon={Sparkles}
              disabled={reading !== null || props.members.length === 0}
              onClick={() => void onFiles([demoNewApiExport(props.members, i18n.language === 'zh-CN')], 'newapi')}
            >
              {t('usageImport.sample.button')}
            </Button>
          </div>
        )}
        {fileError && <p className="rounded-lg bg-bad-soft p-3 text-sm text-bad">{fileError}</p>}
        {done !== null && (
          <p className="rounded-lg bg-ok-soft p-3 text-sm text-ok">
            {t('usageImport.done', { count: done, n: f.num(done) })}{' '}
            <Link to="/usage?days=365" className="font-medium underline underline-offset-2">
              {t('usageImport.viewReport')}
            </Link>
          </p>
        )}

        {parsed && built && (
          <div className="space-y-5 border-t border-line pt-5">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
              <Fact
                label={t('usageImport.facts.range')}
                value={built.first ? `${f.dayYear(built.first)} – ${f.dayYear(built.last)}` : '—'}
              />
              <Fact label={t('usageImport.facts.requests')} value={f.num(built.requests)} />
              <Fact label={t('usageImport.facts.users')} value={f.num(built.users.length)} />
              <Fact label={t('usageImport.facts.models')} value={f.num(built.models)} />
              <Fact
                label={t('usageImport.facts.cost')}
                value={unit === 'none' ? '—' : rateMissing ? '…' : f.usd(built.costUSD)}
              />
            </div>
            <div className="space-y-1 text-xs text-muted">
              {parsed.files.length > 0 && <p>{t('usageImport.files', { files: parsed.files.join('、') })}</p>}
              {parsed.skippedType > 0 && (
                <p>{t('usageImport.skipped.type', { count: parsed.skippedType, n: f.num(parsed.skippedType) })}</p>
              )}
              {parsed.skippedTime > 0 && (
                <p>{t('usageImport.skipped.time', { count: parsed.skippedTime, n: f.num(parsed.skippedTime) })}</p>
              )}
              {built.skippedOld > 0 && (
                <p>
                  {t('usageImport.skipped.old', {
                    count: built.skippedOld,
                    n: f.num(built.skippedOld),
                    days: MAX_DAYS,
                  })}
                </p>
              )}
              {unit === 'none' && <p>{t('usageImport.noCost')}</p>}
            </div>

            {(parsed.naive || unit === 'cny' || unit === 'other' || unit === 'quota') && (
              <div className="grid gap-4 sm:grid-cols-2">
                {parsed.naive && (
                  <Field
                    label={t('usageImport.fileZone.label')}
                    hint={t(source === 'newapi' ? 'usageImport.fileZone.newapi' : 'usageImport.fileZone.hint')}
                  >
                    {(id) => <TimezoneSelect id={id} value={fileZone} onChange={setFileZone} />}
                  </Field>
                )}
                {(unit === 'cny' || unit === 'other') && (
                  <Field
                    label={t(unit === 'cny' ? 'usageImport.rate.cny' : 'usageImport.rate.other', {
                      symbol: parsed.costSymbol,
                    })}
                    hint={t('usageImport.rate.hint')}
                  >
                    {(id) => (
                      <TextInput
                        id={id}
                        type="number"
                        min={0}
                        step="any"
                        inputMode="decimal"
                        value={rate}
                        onChange={(e) => setRate(e.target.value)}
                      />
                    )}
                  </Field>
                )}
                {unit === 'quota' && (
                  <Field label={t('usageImport.rate.quota')} hint={t('usageImport.rate.quotaHint')}>
                    {(id) => (
                      <TextInput
                        id={id}
                        type="number"
                        min={1}
                        inputMode="numeric"
                        value={quotaPerUSD}
                        onChange={(e) => setQuotaPerUSD(e.target.value)}
                      />
                    )}
                  </Field>
                )}
              </div>
            )}

            {built.users.length > 0 && (
              <div>
                <div className="text-sm font-medium text-ink">{t('usageImport.map.title')}</div>
                <p className="mt-0.5 text-xs leading-5 text-muted">{t('usageImport.map.description')}</p>
                {parsed.noUser && <p className="mt-1 text-xs text-muted">{t('usageImport.map.noUserColumn')}</p>}
                <div className="mt-3 max-h-[28rem] overflow-y-auto rounded-xl border border-line">
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('usageImport.map.user')}</Th>
                        <Th align="right">{t('usageImport.facts.requests')}</Th>
                        <Th>{t('usageImport.map.owner')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {built.users.map((u) => (
                        <tr key={u.name}>
                          <Td>
                            <div className="font-medium text-ink">{u.name}</div>
                            {u.email && u.email !== u.name && <div className="text-xs text-muted">{u.email}</div>}
                          </Td>
                          <Td align="right">{f.num(u.requests)}</Td>
                          <Td>
                            <OwnerPicker
                              label={t('usageImport.map.ownerOf', { name: u.name })}
                              value={ownerOf(u.name, u.email)}
                              members={props.members}
                              onChange={(o) => setChoices((c) => ({ ...c, [u.name]: o }))}
                            />
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                </div>
              </div>
            )}

            {tooMany && (
              <p className="text-sm text-bad">
                {t('usageImport.tooMany', { n: f.num(built.body?.rows.length ?? 0), max: f.num(MAX_ROWS) })}
              </p>
            )}
            {rateMissing && <p className="text-xs text-muted">{t('usageImport.rate.required')}</p>}
            <WriteError error={create.error} />
            {guest && <p className="text-xs text-muted">{t('demo.localOnly')}</p>}
            <div className="flex justify-end gap-2">
              <Button onClick={() => reset()}>{t('common.cancel')}</Button>
              <Button
                variant="primary"
                disabled={!built.body || tooMany || rateMissing || create.isPending}
                onClick={submit}
              >
                {create.isPending ? t('usageImport.saving') : t('usageImport.submit')}
              </Button>
            </div>
          </div>
        )}
      </div>
    </Card>
  )
}

function Fact(props: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-line px-3.5 py-3">
      <div className="text-xs text-muted">{props.label}</div>
      <div className="mt-1 text-sm font-semibold text-ink tabular-nums">{props.value}</div>
    </div>
  )
}

function ImportList(props: { imports: UsageImport[] }) {
  const { t } = useTranslation()
  const f = useFormat()
  const [deleting, setDeleting] = useState<UsageImport | null>(null)
  const remove = useWrite((id: string) => api.del(`usage/imports/${encodeURIComponent(id)}`))
  return (
    <Card flush title={t('usageImport.list.title')} description={t('usageImport.list.description')}>
      <Table>
        <thead>
          <tr>
            <Th>{t('usageImport.list.source')}</Th>
            <Th>{t('usageImport.facts.range')}</Th>
            <Th align="right">{t('usageImport.facts.requests')}</Th>
            <Th align="right">{t('usageImport.facts.cost')}</Th>
            <Th>{t('usageImport.list.by')}</Th>
            <Th pin />
          </tr>
        </thead>
        <tbody>
          {props.imports.map((i) => (
            <tr key={i.id}>
              <Td>
                <div className="font-medium text-ink">{SOURCE_NAMES[i.source] ?? i.source}</div>
                {i.file_names.length > 0 && (
                  <div className="max-w-56 truncate text-xs text-muted" title={i.file_names.join('\n')}>
                    {i.file_names.join('、')}
                  </div>
                )}
              </Td>
              <Td>{`${f.dayYear(i.from)} – ${f.dayYear(i.to)}`}</Td>
              <Td align="right">{f.num(i.requests)}</Td>
              <Td align="right">{f.usd(i.spend_usd)}</Td>
              <Td>
                <div className="text-ink-soft">{i.created_by || '—'}</div>
                <div className="text-xs text-muted">{f.dateTime(i.created_at)}</div>
              </Td>
              <Td align="right" pin>
                <Button variant="ghost" icon={Trash2} onClick={() => setDeleting(i)}>
                  {t('usageImport.list.delete')}
                </Button>
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      <Dialog
        open={deleting !== null}
        onClose={() => {
          setDeleting(null)
          remove.reset()
        }}
        title={t('usageImport.list.confirmTitle')}
        description={t('usageImport.list.confirmDescription')}
        footer={
          <>
            <Button onClick={() => setDeleting(null)}>{t('common.cancel')}</Button>
            <Button
              variant="primary"
              disabled={remove.isPending}
              onClick={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
            >
              {t('usageImport.list.delete')}
            </Button>
          </>
        }
      >
        <WriteError error={remove.error} />
      </Dialog>
    </Card>
  )
}

/** The old-platform users already imported, to change whose they are. */
function ImportedUsers(props: { users: ImportedUser[]; members: Member[] }) {
  const { t } = useTranslation()
  const f = useFormat()
  return (
    <Card flush title={t('usageImport.users.title')} description={t('usageImport.users.description')}>
      <div className="max-h-[32rem] overflow-y-auto">
        <Table>
          <thead>
            <tr>
              <Th>{t('usageImport.map.user')}</Th>
              <Th align="right">{t('usageImport.facts.requests')}</Th>
              <Th>{t('usageImport.map.owner')}</Th>
            </tr>
          </thead>
          <tbody>
            {props.users.map((u) => (
              <ImportedUserRow key={u.name} user={u} members={props.members} requests={f.num(u.requests)} />
            ))}
          </tbody>
        </Table>
      </div>
    </Card>
  )
}

function ImportedUserRow(props: { user: ImportedUser; members: Member[]; requests: string }) {
  const { t } = useTranslation()
  const saved: Owner = { email: props.user.email, member_id: props.user.member_id }
  const [owner, setOwner] = useState<Owner>(saved)
  const save = useWrite((o: Owner) =>
    api.put<ImportedUser>('usage/imports/users', {
      name: props.user.name,
      ...o,
      email: o.member_id ? '' : o.email.trim(),
    }),
  )
  const dirty = owner.member_id !== saved.member_id || (!owner.member_id && owner.email.trim() !== saved.email)
  return (
    <tr>
      <Td className="font-medium text-ink">{props.user.name}</Td>
      <Td align="right">{props.requests}</Td>
      <Td>
        <div className="flex flex-wrap items-center gap-2">
          <OwnerPicker
            label={t('usageImport.map.ownerOf', { name: props.user.name })}
            value={owner}
            members={props.members}
            onChange={setOwner}
          />
          {dirty && (
            <Button variant="primary" disabled={save.isPending} onClick={() => save.mutate(owner)}>
              {t('usageImport.users.save')}
            </Button>
          )}
        </div>
        <WriteError error={save.error} />
      </Td>
    </tr>
  )
}
