import { Download, FileUp } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useSearchParams } from 'react-router'
import { ColumnChart, Legend, SERIES } from '@/components/chart'
import { Button, Card, Empty, PageHeader, Query, Segmented, Stat, Table, Td, Th } from '@/components/ui'
import { useApi } from '@/lib/api'
import { downloadCsv } from '@/lib/csv'
import { useFormat } from '@/lib/format'
import {
  cacheHitRate,
  IMPORTED_USER,
  type GroupBy,
  type UsageReport,
  type UsageRow,
  type UsageTotals,
} from '@/lib/types'
import { ChannelFilter, useChannels } from '../channels'

const PERIODS = ['7', '30', '90', '365'] as const
type Period = (typeof PERIODS)[number]

/** A report row with the imported history of the same group, if any. */
interface Merged extends UsageRow {
  imported?: UsageRow
}

/** Requests and tokens of both, comparable across platforms. Spend stays apart. */
function combined(a: UsageTotals, b?: UsageTotals): UsageTotals {
  if (!b) return a
  return {
    spend_usd: a.spend_usd,
    requests: a.requests + b.requests,
    input_tokens: a.input_tokens + b.input_tokens,
    output_tokens: a.output_tokens + b.output_tokens,
    cache_read_tokens: a.cache_read_tokens + b.cache_read_tokens,
  }
}

/** The report's rows with imported rows joined by key; imported-only groups are added. */
function mergeRows(r: UsageReport): Merged[] {
  const imported = new Map((r.imported?.rows ?? []).map((row) => [row.key, row]))
  const rows: Merged[] = r.rows.map((row) => ({ ...row, imported: imported.get(row.key) }))
  const seen = new Set(r.rows.map((row) => row.key))
  for (const row of imported.values()) {
    if (seen.has(row.key)) continue
    rows.push({
      key: row.key,
      label: row.label,
      spend_usd: 0,
      requests: 0,
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      imported: row,
    })
  }
  if (r.group_by !== 'day' && r.group_by !== 'week') {
    const weight = (m: Merged) => m.spend_usd + (m.imported?.spend_usd ?? 0)
    rows.sort((a, b) => weight(b) - weight(a))
  }
  return rows
}

export function UsagePage() {
  const { t } = useTranslation()
  const f = useFormat()
  const navigate = useNavigate()
  const [groupBy, setGroupBy] = useState<GroupBy>('department')
  // A link may open a period, such as the year after an import.
  const [params] = useSearchParams()
  const [days, setDays] = useState<Period>(() => PERIODS.find((p) => p === params.get('days')) ?? '30')
  // Everything by default; or Modelflare's, or one self-built channel's.
  const [channel, setChannel] = useState('')
  const channels = useChannels()
  const report = useApi<UsageReport>('usage', { group_by: groupBy, days, channel })
  // A year is drawn by week; shorter periods by day.
  const daily = useApi<UsageReport>('usage', { group_by: days === '365' ? 'week' : 'day', days, channel })

  const label = (row: UsageRow, by: GroupBy) => {
    if (by === 'day' || by === 'week') return f.day(row.key)
    if (row.key.startsWith(IMPORTED_USER)) return t('usage.importedUser', { name: row.label })
    return row.label
  }

  function exportCsv(r: UsageReport) {
    const rows = mergeRows(r)
    const withImported = Boolean(r.imported)
    downloadCsv(
      `teamflare-usage-${r.group_by}-${r.from}-${r.to}.csv`,
      [
        t(`usage.groups.${r.group_by}`),
        t('usage.spend'),
        ...(withImported ? [t('usage.importedSpend')] : []),
        t('usage.requests'),
        t('usage.inputTokens'),
        t('usage.outputTokens'),
        t('usage.cacheTokens'),
      ],
      rows.map((row) => {
        const all = combined(row, row.imported)
        return [
          label(row, r.group_by),
          row.spend_usd.toFixed(2),
          ...(withImported ? [(row.imported?.spend_usd ?? 0).toFixed(2)] : []),
          all.requests,
          all.input_tokens,
          all.output_tokens,
          all.cache_read_tokens,
        ]
      }),
    )
  }

  return (
    <>
      <PageHeader
        title={t('usage.title')}
        description={t('usage.description')}
        actions={
          <>
            <Button icon={FileUp} onClick={() => navigate('/usage/import')}>
              {t('usage.import')}
            </Button>
            <ChannelFilter channels={channels.data ?? []} value={channel} onChange={setChannel} />
            <Segmented
              label={t('usage.period')}
              value={days}
              onChange={setDays}
              options={[
                { value: '7', label: t('usage.lastDays', { days: 7 }) },
                { value: '30', label: t('usage.lastDays', { days: 30 }) },
                { value: '90', label: t('usage.lastDays', { days: 90 }) },
                { value: '365', label: t('usage.lastYear') },
              ]}
            />
          </>
        }
      />
      <div className="space-y-5">
        <Query query={daily} rows={6}>
          {(d) => {
            const imported = d.imported
            const all = combined(d.totals, imported?.totals)
            const byKey = new Map((imported?.rows ?? []).map((r) => [r.key, r.spend_usd]))
            const series: [string, string] = [t('usage.series.modelflare'), t('usage.series.imported')]
            return (
              <>
                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                  <Stat
                    label={t('usage.spend')}
                    value={f.usd(d.totals.spend_usd)}
                    hint={
                      imported && imported.totals.spend_usd > 0
                        ? t('usage.importedSpendHint', { amount: f.usd(imported.totals.spend_usd) })
                        : undefined
                    }
                  />
                  <Stat
                    label={t('usage.requests')}
                    value={f.num(all.requests)}
                    hint={
                      imported
                        ? t('usage.includesImported', {
                            count: imported.totals.requests,
                            n: f.num(imported.totals.requests),
                          })
                        : undefined
                    }
                  />
                  <Stat
                    label={t('usage.tokens')}
                    value={f.compact(all.input_tokens + all.output_tokens + all.cache_read_tokens)}
                  />
                  <Stat
                    label={t('usage.cacheHit')}
                    value={f.percent(cacheHitRate(all))}
                    hint={t('usage.cacheHitHint')}
                  />
                </div>
                <Card
                  title={days === '365' ? t('usage.weeklySpend') : t('usage.dailySpend')}
                  description={`${f.day(d.from)} – ${f.day(d.to)}`}
                  actions={
                    imported ? (
                      <Legend
                        items={[
                          { key: 'modelflare', label: series[0], color: SERIES[0] },
                          { key: 'imported', label: series[1], color: SERIES[1] },
                        ]}
                      />
                    ) : undefined
                  }
                >
                  <ColumnChart
                    label={days === '365' ? t('usage.weeklySpend') : t('usage.dailySpend')}
                    data={d.rows.map((r) => ({
                      key: r.key,
                      label: f.day(r.key),
                      value: r.spend_usd,
                      secondary: byKey.get(r.key),
                    }))}
                    format={f.usd}
                    axisFormat={f.usd0}
                    seriesLabels={imported ? series : undefined}
                  />
                </Card>
              </>
            )
          }}
        </Query>
        <Card
          flush
          title={t('usage.breakdown')}
          actions={
            <>
              <Segmented
                label={t('usage.groupBy')}
                value={groupBy}
                onChange={setGroupBy}
                options={(['department', 'member', 'model', 'day'] as const).map((g) => ({
                  value: g,
                  label: t(`usage.groups.${g}`),
                }))}
              />
              <Button icon={Download} disabled={!report.data} onClick={() => report.data && exportCsv(report.data)}>
                {t('usage.export')}
              </Button>
            </>
          }
        >
          <Query query={report} rows={8}>
            {(r) => {
              const rows = mergeRows(r)
              const withImported = Boolean(r.imported)
              return rows.length === 0 ? (
                <Empty />
              ) : (
                <Table>
                  <thead>
                    <tr>
                      <Th>{t(`usage.groups.${r.group_by}`)}</Th>
                      <Th align="right">{t('usage.spend')}</Th>
                      {withImported && <Th align="right">{t('usage.importedSpend')}</Th>}
                      <Th align="right">{t('usage.share')}</Th>
                      <Th align="right">{t('usage.requests')}</Th>
                      <Th align="right" className="hidden md:table-cell">
                        {t('usage.inputTokens')}
                      </Th>
                      <Th align="right" className="hidden md:table-cell">
                        {t('usage.outputTokens')}
                      </Th>
                      <Th align="right">{t('usage.cacheHit')}</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => {
                      const all = combined(row, row.imported)
                      return (
                        <tr key={row.key}>
                          <Td className={r.group_by === 'model' ? 'font-mono text-xs' : 'font-medium'}>
                            {label(row, r.group_by)}
                          </Td>
                          <Td align="right">{f.usd(row.spend_usd)}</Td>
                          {withImported && (
                            <Td align="right" className="text-ink-soft">
                              {row.imported ? f.usd(row.imported.spend_usd) : '—'}
                            </Td>
                          )}
                          <Td align="right" className="text-muted">
                            {r.totals.spend_usd > 0 ? f.percent1(row.spend_usd / r.totals.spend_usd) : '—'}
                          </Td>
                          <Td align="right">{f.num(all.requests)}</Td>
                          <Td align="right" className="hidden md:table-cell">
                            {f.compact(all.input_tokens + all.cache_read_tokens)}
                          </Td>
                          <Td align="right" className="hidden md:table-cell">
                            {f.compact(all.output_tokens)}
                          </Td>
                          <Td align="right">{f.percent(cacheHitRate(all))}</Td>
                        </tr>
                      )
                    })}
                  </tbody>
                </Table>
              )
            }}
          </Query>
        </Card>
      </div>
    </>
  )
}
