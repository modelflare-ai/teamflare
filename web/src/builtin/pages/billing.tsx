import { Bell, CreditCard, FileDown, Wallet as WalletIcon } from 'lucide-react'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { WriteError } from '@/components/dialog'
import { Badge, Button, Card, PageHeader, Query, Stat, Table, Td, Th, WriteButton } from '@/components/ui'
import { api, ApiError, useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { Overview, Topup, Wallet } from '@/lib/types'
import { BalanceAlertDialog, useOpenTopup } from '../forms'
import { statusTone } from '../labels'

export function BillingPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const wallet = useApi<Wallet>('wallet')
  const overview = useApi<Overview>('overview')
  const topup = useOpenTopup()
  const [editingAlert, setEditingAlert] = useState(false)
  const session = useSession()
  // The demo company's payments are made up, so it has no invoices to give.
  const invoice = useMutation({
    mutationFn: (p: Topup) =>
      session.mode === 'guest'
        ? Promise.reject(new ApiError(400, 'demo_invoice', 'the demo has no invoices'))
        : api.download(`wallet/topups/${encodeURIComponent(p.trade_no)}/invoice`, `invoice-${p.trade_no}.pdf`),
  })
  return (
    <>
      <PageHeader
        title={t('billing.title')}
        description={t('billing.description')}
        actions={
          <WriteButton variant="primary" icon={CreditCard} disabled={topup.pending} onClick={topup.run}>
            {t('billing.topup')}
          </WriteButton>
        }
      />
      <Query query={wallet} rows={6}>
        {(w) => {
          const perDay = overview.data ? overview.data.spend_usd / overview.data.period_days : 0
          return (
            <div className="space-y-5">
              <WriteError error={topup.error} />
              <WriteError error={invoice.error} />
              <div className="grid gap-3 sm:grid-cols-3">
                <Stat
                  icon={WalletIcon}
                  label={t('billing.balance')}
                  value={f.usd(w.balance_usd)}
                  hint={perDay > 0 ? t('overview.runway', { days: Math.floor(w.balance_usd / perDay) }) : undefined}
                />
                <Stat
                  icon={CreditCard}
                  label={t('billing.avgDaily')}
                  value={perDay > 0 ? f.usd(perDay) : '—'}
                  hint={t('billing.avgDailyHint')}
                />
                <Stat
                  icon={Bell}
                  label={t('billing.alert')}
                  value={f.usd0(w.alert_below_usd)}
                  hint={t('billing.alertHint')}
                >
                  <WriteButton variant="ghost" className="mt-2 -ml-2" onClick={() => setEditingAlert(true)}>
                    {t('billing.editAlert')}
                  </WriteButton>
                </Stat>
              </div>
              <Card title={t('billing.history')} description={t('billing.historyHint')} flush>
                <Table>
                  <thead>
                    <tr>
                      <Th>{t('billing.time')}</Th>
                      <Th>{t('billing.method')}</Th>
                      <Th>{t('billing.status')}</Th>
                      <Th align="right">{t('billing.amount')}</Th>
                      <Th align="right">{t('billing.invoice')}</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {w.topups.map((p) => (
                      <tr key={p.id}>
                        <Td className="text-xs text-muted">{f.date(p.time)}</Td>
                        <Td>{t(`billing.methods.${p.method}`, { defaultValue: p.method })}</Td>
                        <Td>
                          <Badge tone={statusTone(p.status)}>
                            {t(`billing.statuses.${p.status}`, { defaultValue: p.status })}
                          </Badge>
                        </Td>
                        <Td align="right">{f.usd(p.amount_usd)}</Td>
                        <Td align="right">
                          {p.invoice ? (
                            <Button
                              variant="ghost"
                              icon={FileDown}
                              aria-label={t('billing.download')}
                              title={t('billing.download')}
                              disabled={invoice.isPending && invoice.variables?.id === p.id}
                              onClick={() => invoice.mutate(p)}
                            />
                          ) : (
                            <span className="text-xs text-faint">—</span>
                          )}
                        </Td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              </Card>
              {editingAlert && (
                <BalanceAlertDialog current={w.alert_below_usd} open onClose={() => setEditingAlert(false)} />
              )}
            </div>
          )
        }}
      </Query>
    </>
  )
}
