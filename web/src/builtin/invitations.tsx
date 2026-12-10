import { Send, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dialog, WriteError } from '@/components/dialog'
import { Badge, Button, Card, Table, Td, Th, WriteButton } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { Member, Page, PendingInvitation } from '@/lib/types'
import { roleTone } from './labels'

/**
 * Invitations nobody accepted yet. Sending one again makes a new link and
 * expiry; revoking it stops its link. Hidden while there are none.
 */
export function PendingInvitations() {
  const { t } = useTranslation()
  const f = useFormat()
  const invitations = useApi<PendingInvitation[]>('invitations')
  const members = useApi<Page<Member>>('members', { page_size: 100, status: 'active' })
  const [revoking, setRevoking] = useState<PendingInvitation | null>(null)
  const [resent, setResent] = useState<string[]>([])
  const resend = useWrite((id: string) => api.post<PendingInvitation>(`invitations/${encodeURIComponent(id)}/resend`))
  const list = invitations.data ?? []
  if (list.length === 0) return null
  const inviter = (id: string) => members.data?.items.find((m) => m.id === id)?.name ?? ''
  return (
    <Card title={t('invitations.title')} description={t('invitations.description')} flush>
      <Table>
        <thead>
          <tr>
            <Th>{t('forms.email')}</Th>
            <Th>{t('members.role')}</Th>
            <Th>{t('members.budget')}</Th>
            <Th className="hidden md:table-cell">{t('invitations.invitedBy')}</Th>
            <Th align="right" className="hidden md:table-cell">
              {t('invitations.sent')}
            </Th>
            <Th align="right">{t('invitations.expires')}</Th>
            <Th pin />
          </tr>
        </thead>
        <tbody>
          {list.map((inv) => (
            <tr key={inv.id}>
              <Td className="font-medium">{inv.email}</Td>
              <Td>
                <Badge tone={roleTone(inv.role)}>{t(`roles.${inv.role}`)}</Badge>
              </Td>
              <Td className="text-xs text-ink-soft">
                {inv.budget_mode === 'unlimited' || inv.budget_limit_usd === null
                  ? t('budget.unlimited')
                  : `${f.usd0(inv.budget_limit_usd)} · ${t(inv.budget_mode === 'monthly' ? 'budget.monthly' : 'forms.budgetFixed')}`}
              </Td>
              <Td className="hidden text-xs text-ink-soft md:table-cell">{inviter(inv.invited_by)}</Td>
              <Td align="right" className="hidden text-xs whitespace-nowrap text-muted md:table-cell">
                {f.date(inv.created_at)}
              </Td>
              <Td align="right" className="text-xs whitespace-nowrap">
                {inv.status === 'expired' ? (
                  <Badge tone="warn">{t('invitations.expired')}</Badge>
                ) : (
                  <span className="text-muted">{f.date(inv.expires_at)}</span>
                )}
              </Td>
              <Td align="right" pin className="whitespace-nowrap">
                {resent.includes(inv.id) ? (
                  <span className="text-xs text-ok">{t('invitations.resent')}</span>
                ) : (
                  <WriteButton
                    variant="ghost"
                    icon={Send}
                    disabled={resend.isPending}
                    onClick={() => resend.mutate(inv.id, { onSuccess: () => setResent((r) => [...r, inv.id]) })}
                  >
                    {t('invitations.resend')}
                  </WriteButton>
                )}
                <WriteButton
                  variant="ghost"
                  icon={X}
                  aria-label={t('invitations.revoke')}
                  title={t('invitations.revoke')}
                  onClick={() => setRevoking(inv)}
                />
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {resend.error ? (
        <div className="px-5 pb-3">
          <WriteError error={resend.error} />
        </div>
      ) : null}
      {revoking && <RevokeInvitationDialog invitation={revoking} onClose={() => setRevoking(null)} />}
    </Card>
  )
}

function RevokeInvitationDialog(props: { invitation: PendingInvitation; onClose: () => void }) {
  const { t } = useTranslation()
  const revoke = useWrite(() => api.post(`invitations/${encodeURIComponent(props.invitation.id)}/revoke`))
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('invitations.revokeTitle', { email: props.invitation.email })}
      description={t('invitations.revokeDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="flare"
            disabled={revoke.isPending}
            onClick={() => revoke.mutate(undefined, { onSuccess: props.onClose })}
          >
            {t('invitations.revoke')}
          </Button>
        </>
      }
    >
      <WriteError error={revoke.error} />
    </Dialog>
  )
}
