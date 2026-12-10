import { Lock } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Badge, Card, Empty, PageHeader, Pagination, Query, Segmented, Table, Td, Th } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { Page, RequestLog } from '@/lib/types'
import { clientName, statusTone } from '../labels'
import { ChannelFilter, useChannels } from '../channels'

const PAGE_SIZE = 20

export function LogsPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [status, setStatus] = useState<'' | 'ok' | 'error' | 'blocked'>('')
  const [page, setPage] = useState(1)
  // Modelflare's log, or the last days a self-built channel reported.
  const [channel, setChannel] = useState('modelflare')
  const channels = useChannels()
  const onChannel = channel !== 'modelflare'
  const logs = useApi<Page<RequestLog>>('logs', { status, page, page_size: PAGE_SIZE, channel })

  return (
    <>
      <PageHeader title={t('logs.title')} description={t('logs.description')} />
      <Card flush>
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 pt-1">
          <ChannelFilter
            channels={channels.data ?? []}
            value={channel}
            withAll={false}
            onChange={(v) => {
              setChannel(v)
              setStatus('')
              setPage(1)
            }}
          />
          {!onChannel && (
            <Segmented
              label={t('logs.status')}
              value={status}
              onChange={(v) => {
                setStatus(v)
                setPage(1)
              }}
              options={[
                { value: '', label: t('common.all') },
                { value: 'ok', label: t('logs.statuses.ok') },
                { value: 'error', label: t('logs.statuses.error') },
                { value: 'blocked', label: t('logs.statuses.blocked') },
              ]}
            />
          )}
          <span className="inline-flex items-center gap-1.5 text-xs text-muted">
            <Lock className="size-3" aria-hidden />
            {t(onChannel ? 'channels.logsNote' : 'logs.privacy')}
          </span>
        </div>
        <div className="mt-3">
          <Query query={logs} rows={10}>
            {(data) =>
              data.items.length === 0 ? (
                <Empty />
              ) : (
                <>
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('logs.time')}</Th>
                        <Th>{t('logs.member')}</Th>
                        <Th>{t('logs.model')}</Th>
                        <Th className="hidden lg:table-cell">{t('logs.client')}</Th>
                        <Th align="right">{t('logs.input')}</Th>
                        <Th align="right" className="hidden md:table-cell">
                          {t('logs.cached')}
                        </Th>
                        <Th align="right">{t('logs.output')}</Th>
                        <Th align="right">{t('logs.cost')}</Th>
                        <Th align="right" className="hidden md:table-cell">
                          {t('logs.latency')}
                        </Th>
                        <Th>{t('logs.status')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.items.map((l) => (
                        <tr key={l.id}>
                          <Td className="text-xs whitespace-nowrap text-muted">{f.dateTime(l.time)}</Td>
                          <Td className="whitespace-nowrap">
                            <Link to={`/members/${l.member_id}`} className="hover:underline">
                              {l.member_name}
                            </Link>
                          </Td>
                          <Td className="font-mono text-xs whitespace-nowrap">{l.model}</Td>
                          <Td className="hidden text-xs whitespace-nowrap text-ink-soft lg:table-cell">
                            {clientName(t, l.client)}
                          </Td>
                          <Td align="right" className="text-xs">
                            {f.compact(l.input_tokens)}
                          </Td>
                          <Td align="right" className="hidden text-xs text-muted md:table-cell">
                            {f.compact(l.cache_read_tokens)}
                          </Td>
                          <Td align="right" className="text-xs">
                            {f.compact(l.output_tokens)}
                          </Td>
                          <Td align="right">{f.usdPrecise(l.cost_usd)}</Td>
                          <Td align="right" className="hidden text-xs text-muted md:table-cell">
                            {t('logs.ms', { ms: f.num(l.latency_ms) })}
                          </Td>
                          <Td>
                            <span className="flex gap-1">
                              <Badge tone={statusTone(l.status)}>{t(`logs.statuses.${l.status}`)}</Badge>
                              {l.redactions > 0 && l.status !== 'blocked' && (
                                <Badge tone="info">{t('logs.masked', { count: l.redactions })}</Badge>
                              )}
                            </span>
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
        </div>
      </Card>
    </>
  )
}
