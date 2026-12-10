import { ArrowRight, Ban, Eye, EyeOff, Plus, ShieldCheck, TriangleAlert, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { BarList } from '@/components/chart'
import { Dialog, Field, inputClass, TextInput, WriteError } from '@/components/dialog'
import {
  Badge,
  Button,
  Card,
  cx,
  Empty,
  PageHeader,
  Pagination,
  Query,
  Stat,
  Table,
  Td,
  Th,
  WriteButton,
} from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { Page, RedactionAction, RedactionEvent, RedactionPolicy, RedactionRule } from '@/lib/types'
import { actionTone, clientName } from '../labels'

const ACTIONS: RedactionAction[] = ['off', 'mask', 'warn', 'block']

interface CustomRule {
  label: string
  pattern: string
  action: RedactionAction
}

/** The body of PUT redaction/policy; fields left out stay as they are. */
interface PolicyUpdate {
  actions?: Record<string, RedactionAction>
  custom_rules?: CustomRule[]
  add_never_mask?: string[]
  remove_never_mask?: string[]
}

function customRules(policy: RedactionPolicy): CustomRule[] {
  return policy.rules
    .filter((r) => !r.builtin)
    .map((r) => ({ label: r.label ?? '', pattern: r.pattern ?? '', action: r.action }))
}

function ActionPicker({
  value,
  onChange,
  disabled,
}: {
  value: RedactionAction
  onChange: (a: RedactionAction) => void
  disabled: boolean
}) {
  const { t } = useTranslation()
  return (
    <div role="radiogroup" className="inline-flex rounded-lg border border-line bg-surface p-0.5">
      {ACTIONS.map((a) => (
        <button
          key={a}
          type="button"
          role="radio"
          aria-checked={a === value}
          disabled={disabled}
          onClick={() => a !== value && onChange(a)}
          className={cx(
            'h-6 rounded-md px-2 text-[11px] font-medium disabled:cursor-not-allowed',
            a === value
              ? a === 'block'
                ? 'bg-bad text-surface'
                : a === 'warn'
                  ? 'bg-warn text-surface'
                  : a === 'off'
                    ? 'bg-line text-ink-soft'
                    : 'bg-ink text-surface'
              : 'text-muted',
          )}
        >
          {t(`redaction.actions.${a}`)}
        </button>
      ))}
    </div>
  )
}

function AddRuleDialog(props: {
  onSave: (rule: CustomRule) => void
  onClose: () => void
  pending: boolean
  error: unknown
}) {
  const { t } = useTranslation()
  const [label, setLabel] = useState('')
  const [pattern, setPattern] = useState('')
  const [action, setAction] = useState<RedactionAction>('mask')
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('redaction.policy.addRule')}
      description={t('redaction.policy.addRuleDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={!label.trim() || !pattern.trim() || props.pending}
            onClick={() => props.onSave({ label: label.trim(), pattern, action })}
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Field label={t('redaction.policy.ruleLabel')}>
        {(id) => <TextInput id={id} maxLength={64} value={label} onChange={(e) => setLabel(e.target.value)} />}
      </Field>
      <Field label={t('redaction.policy.rulePattern')} hint={t('redaction.policy.rulePatternHint')}>
        {(id) => (
          <TextInput
            id={id}
            maxLength={200}
            className="font-mono"
            value={pattern}
            onChange={(e) => setPattern(e.target.value)}
          />
        )}
      </Field>
      <Field label={t('redaction.policy.action')}>
        {(id) => (
          <select
            id={id}
            value={action}
            onChange={(e) => setAction(e.target.value as RedactionAction)}
            className={inputClass}
          >
            {ACTIONS.filter((a) => a !== 'off').map((a) => (
              <option key={a} value={a}>
                {t(`redaction.actions.${a}`)}
              </option>
            ))}
          </select>
        )}
      </Field>
      <WriteError error={props.error} />
    </Dialog>
  )
}

function NeverMaskDialog(props: {
  onSave: (value: string) => void
  onClose: () => void
  pending: boolean
  error: unknown
}) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('redaction.policy.neverMaskAdd')}
      description={t('redaction.policy.neverMaskDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={value.trim().length < 4 || props.pending}
            onClick={() => props.onSave(value.trim())}
          >
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Field label={t('redaction.policy.neverMaskValue')}>
        {(id) => (
          <TextInput
            id={id}
            autoComplete="off"
            spellCheck={false}
            className="font-mono"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
      </Field>
      <WriteError error={props.error} />
    </Dialog>
  )
}

function HowItWorks() {
  const { t } = useTranslation()
  return (
    <Card title={t('redaction.how.title')} description={t('redaction.how.description')}>
      <div className="grid gap-3 lg:grid-cols-[1fr_auto_1fr_auto_1fr] lg:items-stretch">
        <div className="rounded-xl border border-line bg-canvas p-3">
          <div className="text-[11px] font-medium text-muted">{t('redaction.how.step1')}</div>
          <code className="mt-2 block font-mono text-xs break-all text-ink">
            DATABASE_URL=postgres://app:<mark className="rounded bg-bad-soft px-0.5 text-bad">Sup3r-S3cret</mark>
            @db.internal/prod
          </code>
        </div>
        <ArrowRight className="mx-auto size-4 rotate-90 self-center text-faint lg:rotate-0" aria-hidden />
        <div className="rounded-xl border border-line bg-canvas p-3">
          <div className="text-[11px] font-medium text-muted">{t('redaction.how.step2')}</div>
          <code className="mt-2 block font-mono text-xs break-all text-ink">
            DATABASE_URL=postgres://app:
            <mark className="rounded bg-info-soft px-0.5 text-info">{'{{CONNECTION_STRING_k3v9x2mq}}'}</mark>
            @db.internal/prod
          </code>
        </div>
        <ArrowRight className="mx-auto size-4 rotate-90 self-center text-faint lg:rotate-0" aria-hidden />
        <div className="rounded-xl border border-line bg-canvas p-3">
          <div className="text-[11px] font-medium text-muted">{t('redaction.how.step3')}</div>
          <p className="mt-2 text-xs text-ink-soft">{t('redaction.how.step3Body')}</p>
        </div>
      </div>
      <ul className="mt-4 grid gap-2 text-xs text-ink-soft sm:grid-cols-3">
        {(['memory', 'cache', 'failClosed'] as const).map((k) => (
          <li key={k} className="flex items-start gap-1.5">
            <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-ok" aria-hidden />
            {t(`redaction.how.${k}`)}
          </li>
        ))}
      </ul>
    </Card>
  )
}

export function RedactionPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [page, setPage] = useState(1)
  const policy = useApi<RedactionPolicy>('redaction/policy')
  const recent = useApi<Page<RedactionEvent>>('redaction/events', { page_size: 100 })
  const events = useApi<Page<RedactionEvent>>('redaction/events', { page, page_size: 10 })
  const update = useWrite((body: PolicyUpdate) => api.put<RedactionPolicy>('redaction/policy', body))
  const [dialog, setDialog] = useState<'rule' | 'never' | null>(null)
  const closeDialog = () => {
    setDialog(null)
    update.reset()
  }
  const setAction = (p: RedactionPolicy, rule: RedactionRule, action: RedactionAction) => {
    if (rule.builtin) {
      update.mutate({ actions: { [rule.kind]: action } })
      return
    }
    update.mutate({
      custom_rules: customRules(p).map((r) =>
        r.label === rule.label && r.pattern === rule.pattern ? { ...r, action } : r,
      ),
    })
  }
  const removeRule = (p: RedactionPolicy, rule: RedactionRule) =>
    update.mutate({
      custom_rules: customRules(p).filter((r) => !(r.label === rule.label && r.pattern === rule.pattern)),
    })

  const stats = useMemo(() => {
    const byAction: Record<RedactionAction, number> = { off: 0, mask: 0, warn: 0, block: 0 }
    const byKind = new Map<string, number>()
    for (const e of recent.data?.items ?? []) {
      byAction[e.action] += e.count
      byKind.set(e.kind, (byKind.get(e.kind) ?? 0) + e.count)
    }
    const kinds = [...byKind.entries()].sort((a, b) => b[1] - a[1])
    return { byAction, kinds }
  }, [recent.data])

  return (
    <>
      <PageHeader title={t('redaction.title')} description={t('redaction.description')} />
      <div className="space-y-5">
        <HowItWorks />
        <div className="grid gap-5 xl:grid-cols-3">
          <div className="grid gap-3 sm:grid-cols-3 xl:col-span-2 xl:grid-cols-3">
            <Stat
              icon={EyeOff}
              label={t('redaction.stats.mask')}
              value={f.num(stats.byAction.mask)}
              hint={t('redaction.stats.period')}
            />
            <Stat
              icon={TriangleAlert}
              label={t('redaction.stats.warn')}
              value={f.num(stats.byAction.warn)}
              hint={t('redaction.stats.period')}
            />
            <Stat
              icon={Ban}
              label={t('redaction.stats.block')}
              value={f.num(stats.byAction.block)}
              hint={t('redaction.stats.period')}
            />
          </div>
          <Card title={t('redaction.stats.byKind')} className="xl:row-span-2">
            <BarList
              rows={stats.kinds.map(([kind, n]) => ({ key: kind, label: t(`redaction.kinds.${kind}.name`), value: n }))}
              format={f.num}
            />
          </Card>
          <Card
            title={t('redaction.policy.title')}
            description={t('redaction.policy.description')}
            flush
            className="xl:col-span-2"
          >
            <Query query={policy} rows={8}>
              {(p) => (
                <Table>
                  <thead>
                    <tr>
                      <Th>{t('redaction.policy.kind')}</Th>
                      <Th>{t('redaction.policy.example')}</Th>
                      <Th>{t('redaction.policy.action')}</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {p.rules.map((r) => (
                      <tr key={r.builtin ? r.kind : `custom-${r.label}`}>
                        <Td>
                          <div className="font-medium">
                            {r.builtin ? t(`redaction.kinds.${r.kind}.name`) : r.label}
                            {!r.builtin && (
                              <Badge className="ml-1.5" tone="flare">
                                {t('redaction.policy.custom')}
                              </Badge>
                            )}
                          </div>
                          <div className="text-xs text-muted">
                            {r.builtin ? t(`redaction.kinds.${r.kind}.description`) : t('redaction.policy.customHint')}
                          </div>
                        </Td>
                        <Td className="font-mono text-xs text-ink-soft">
                          {r.builtin ? t(`redaction.kinds.${r.kind}.example`) : r.pattern}
                        </Td>
                        <Td>
                          <div className="flex items-center gap-1">
                            <ActionPicker
                              value={r.action}
                              disabled={update.isPending}
                              onChange={(a) => setAction(p, r, a)}
                            />
                            {!r.builtin && (
                              <WriteButton
                                variant="ghost"
                                icon={X}
                                aria-label={t('redaction.policy.removeRule')}
                                disabled={update.isPending}
                                onClick={() => removeRule(p, r)}
                              />
                            )}
                          </div>
                        </Td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              )}
            </Query>
            <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
              <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted">
                <Eye className="size-3.5" aria-hidden />
                {t('redaction.policy.neverMask')}
                {policy.data?.never_mask.length === 0 && <span>{t('redaction.policy.neverMaskNone')}</span>}
                {policy.data?.never_mask.map((v) => (
                  <Badge key={v.id} className="font-mono">
                    {v.preview}
                    <button
                      type="button"
                      className="ml-1 text-muted hover:text-ink"
                      aria-label={t('redaction.policy.neverMaskRemove', { value: v.preview })}
                      disabled={update.isPending}
                      onClick={() => update.mutate({ remove_never_mask: [v.id] })}
                    >
                      <X className="size-3" aria-hidden />
                    </button>
                  </Badge>
                ))}
                <WriteButton variant="ghost" icon={Plus} onClick={() => setDialog('never')}>
                  {t('redaction.policy.neverMaskAdd')}
                </WriteButton>
              </div>
              <WriteButton icon={Plus} onClick={() => setDialog('rule')}>
                {t('redaction.policy.addRule')}
              </WriteButton>
            </div>
            {!dialog && update.error ? (
              <div className="px-5 pb-4">
                <WriteError error={update.error} />
              </div>
            ) : null}
          </Card>
        </div>
        <Card title={t('redaction.events.title')} description={t('redaction.events.description')} flush>
          <Query query={events} rows={8}>
            {(data) =>
              data.items.length === 0 ? (
                <Empty />
              ) : (
                <>
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('redaction.events.time')}</Th>
                        <Th>{t('redaction.events.member')}</Th>
                        <Th>{t('redaction.events.kind')}</Th>
                        <Th>{t('redaction.events.preview')}</Th>
                        <Th className="hidden md:table-cell">{t('redaction.events.client')}</Th>
                        <Th align="right">{t('redaction.events.count')}</Th>
                        <Th>{t('redaction.events.action')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.items.map((e) => (
                        <tr key={e.id}>
                          <Td className="text-xs whitespace-nowrap text-muted">{f.dateTime(e.time)}</Td>
                          <Td className="whitespace-nowrap">{e.member_name}</Td>
                          <Td className="whitespace-nowrap">
                            {e.kind === 'custom' && e.label ? e.label : t(`redaction.kinds.${e.kind}.name`)}
                          </Td>
                          <Td className="font-mono text-xs text-ink-soft">{e.preview}</Td>
                          <Td className="hidden text-xs text-ink-soft md:table-cell">{clientName(t, e.client)}</Td>
                          <Td align="right">{e.count}</Td>
                          <Td>
                            <Badge tone={actionTone(e.action)}>{t(`redaction.actions.${e.action}`)}</Badge>
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                  <Pagination page={data.page} pageSize={data.page_size} total={data.total} onChange={setPage} />
                </>
              )
            }
          </Query>
        </Card>
      </div>
      {dialog === 'rule' && policy.data && (
        <AddRuleDialog
          pending={update.isPending}
          error={update.error}
          onClose={closeDialog}
          onSave={(rule) =>
            update.mutate({ custom_rules: [...customRules(policy.data!), rule] }, { onSuccess: closeDialog })
          }
        />
      )}
      {dialog === 'never' && (
        <NeverMaskDialog
          pending={update.isPending}
          error={update.error}
          onClose={closeDialog}
          onSave={(value) => update.mutate({ add_never_mask: [value] }, { onSuccess: closeDialog })}
        />
      )}
    </>
  )
}
