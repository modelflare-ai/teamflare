import { ArrowRight, Gauge, ShieldCheck, TrendingUp, Users, Wallet } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Calendar } from '@/components/calendar'
import { BarList } from '@/components/chart'
import { Badge, Card, Meter, PageHeader, Query, Stat } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { Overview, Page, RedactionEvent } from '@/lib/types'
import { actionTone } from '../labels'

export function OverviewPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const overview = useApi<Overview>('overview')
  const events = useApi<Page<RedactionEvent>>('redaction/events', { page_size: 5 })

  return (
    <>
      <PageHeader title={t('overview.title')} description={t('overview.description')} />
      <Query query={overview} rows={8}>
        {(o) => {
          const perDay = o.spend_usd / o.period_days
          const runway = perDay > 0 ? Math.floor(o.balance_usd / perDay) : null
          return (
            <div className="space-y-5">
              <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <Stat
                  icon={Wallet}
                  label={t('overview.balance')}
                  value={f.usd(o.balance_usd)}
                  hint={runway === null ? undefined : t('overview.runway', { days: runway })}
                />
                <Stat icon={TrendingUp} label={t('overview.spend', { days: o.period_days })} value={f.usd(o.spend_usd)}>
                  <Meter used={o.spend_usd} limit={o.budget_usd} className="mt-2.5" />
                  <div className="mt-1 text-xs text-muted">
                    {t('overview.ofBudget', { budget: f.usd0(o.budget_usd) })}
                  </div>
                </Stat>
                <Stat
                  icon={Users}
                  label={t('overview.activeMembers')}
                  value={`${f.num(o.active_members)} / ${f.num(o.total_members)}`}
                  hint={t('overview.activeMembersHint')}
                />
                <Stat icon={Gauge} label={t('overview.nearLimit')} value={f.num(o.near_limit)}>
                  {o.near_limit > 0 ? (
                    <Link
                      to="/members"
                      className="mt-1 inline-flex items-center gap-1 text-xs text-muted hover:text-ink"
                    >
                      {t('overview.nearLimitHint')}
                      <ArrowRight className="size-3" aria-hidden />
                    </Link>
                  ) : (
                    <div className="mt-1 text-xs text-muted">{t('overview.nearLimitNone')}</div>
                  )}
                </Stat>
              </div>

              <Card
                title={t('overview.dailySpend')}
                description={t('overview.dailySpendHint', {
                  total: f.usd0(o.daily.reduce((sum, d) => sum + d.spend_usd, 0)),
                })}
                actions={
                  <Link to="/usage" className="inline-flex items-center gap-1 text-xs text-muted hover:text-ink">
                    {t('overview.usageDetail')}
                    <ArrowRight className="size-3" aria-hidden />
                  </Link>
                }
              >
                <Calendar
                  label={t('overview.dailySpend')}
                  days={o.daily.map((d) => ({ key: d.key, value: d.spend_usd }))}
                  format={f.usd}
                />
              </Card>

              <div className="grid gap-5 lg:grid-cols-2 xl:grid-cols-3">
                <Card title={t('overview.topDepartments')} description={t('overview.byDays', { days: o.period_days })}>
                  <BarList
                    rows={o.top_departments.map((r) => ({ key: r.key, label: r.label, value: r.spend_usd }))}
                    format={f.usd}
                  />
                </Card>
                <Card title={t('overview.topModels')} description={t('overview.byDays', { days: o.period_days })}>
                  <BarList
                    rows={o.top_models.map((r) => ({
                      key: r.key,
                      label: <span className="font-mono text-xs">{r.label}</span>,
                      value: r.spend_usd,
                      title: t('overview.modelTitle', { requests: f.num(r.requests) }),
                    }))}
                    format={f.usd}
                  />
                </Card>
                <Card
                  title={t('overview.redaction')}
                  description={t('overview.redactionHint')}
                  actions={
                    <Link to="/redaction" className="inline-flex items-center gap-1 text-xs text-muted hover:text-ink">
                      {t('common.viewAll')}
                      <ArrowRight className="size-3" aria-hidden />
                    </Link>
                  }
                >
                  <div className="flex items-baseline gap-2">
                    <ShieldCheck
                      className={o.redactions === null ? 'size-5 self-center text-faint' : 'size-5 self-center text-ok'}
                      aria-hidden
                    />
                    <span className="text-3xl font-semibold tracking-tight">
                      {o.redactions === null ? '—' : f.num(o.redactions)}
                    </span>
                    <span className="text-xs text-muted">{t('overview.redactionCount', { days: o.period_days })}</span>
                  </div>
                  <ul className="mt-4 space-y-2.5">
                    {events.data?.items.map((e) => (
                      <li key={e.id} className="flex items-center justify-between gap-2 text-xs">
                        <span className="min-w-0 truncate">
                          <span className="text-ink">{e.member_name}</span>
                          <span className="text-muted"> · {t(`redaction.kinds.${e.kind}.name`)}</span>
                        </span>
                        <span className="flex shrink-0 items-center gap-2">
                          <Badge tone={actionTone(e.action)}>{t(`redaction.actions.${e.action}`)}</Badge>
                          <span className="w-16 text-right text-faint">{f.relative(e.time)}</span>
                        </span>
                      </li>
                    ))}
                  </ul>
                </Card>
              </div>
            </div>
          )
        }}
      </Query>
    </>
  )
}
