import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Card, Empty, PageHeader, Pagination, Query, Table, Td, Th } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { AuditEntry, Page } from '@/lib/types'

export function AuditPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [page, setPage] = useState(1)
  const audit = useApi<Page<AuditEntry>>('audit-logs', { page, page_size: 20 })
  return (
    <>
      <PageHeader title={t('audit.title')} description={t('audit.description')} />
      <Card flush>
        <Query query={audit} rows={10}>
          {(data) =>
            data.items.length === 0 ? (
              <Empty />
            ) : (
              <>
                <Table>
                  <thead>
                    <tr>
                      <Th>{t('audit.time')}</Th>
                      <Th>{t('audit.actor')}</Th>
                      <Th>{t('audit.action')}</Th>
                      <Th>{t('audit.target')}</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.items.map((a) => (
                      <tr key={a.id}>
                        <Td className="text-xs whitespace-nowrap text-muted">{f.dateTime(a.time)}</Td>
                        <Td className="whitespace-nowrap">{a.actor}</Td>
                        <Td>{t(`audit.actions.${a.action}`, { defaultValue: a.action })}</Td>
                        <Td className="text-ink-soft">{a.target}</Td>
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
    </>
  )
}
