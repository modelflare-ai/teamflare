import { ArrowLeft, Ban, Eye, Images, KeyRound, Pencil, RefreshCw, UserMinus, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { Avatar, Badge, Card, Empty, Meter, PageHeader, Query, Stat, Table, Td, Th, WriteButton } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { ApiKey, Department, Member, RequestLog } from '@/lib/types'
import { CreateKeyDialog, MemberEditDialog, MemberStatusDialog, OffboardDialog, RevokeKeyDialog } from '../forms'
import { EditKeyDialog, KeyNotes, KeySpend } from '../key-limits'
import { RevealKeyDialog, RotateKeyDialog } from '../key-secrets'
import { RouteLabel, useGroups } from '../routes'
import { clientName, connectorName, roleTone, statusTone } from '../labels'

interface MemberDetail {
  member: Member
  keys: ApiKey[]
  logs: RequestLog[]
}

export function MemberPage() {
  const { id = '' } = useParams()
  const { t } = useTranslation()
  const f = useFormat()
  const detail = useApi<MemberDetail>(`members/${encodeURIComponent(id)}`)
  const departments = useApi<Department[]>('departments')
  const [dialog, setDialog] = useState<'edit' | 'status' | 'key' | 'offboard' | null>(null)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [editingKey, setEditingKey] = useState<ApiKey | null>(null)
  const [revealing, setRevealing] = useState<ApiKey | null>(null)
  const [rotating, setRotating] = useState<ApiKey | null>(null)
  const groups = useGroups(true)

  return (
    <>
      <Link to="/members" className="mb-4 inline-flex items-center gap-1 text-xs text-muted hover:text-ink">
        <ArrowLeft className="size-3" aria-hidden />
        {t('members.title')}
      </Link>
      <Query query={detail} rows={8}>
        {({ member: m, keys, logs }) => (
          <>
            <PageHeader
              title={
                <span className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
                  <Avatar name={m.name} />
                  {m.name}
                  <Badge tone={roleTone(m.role)}>{t(`roles.${m.role}`)}</Badge>
                  <Badge tone={statusTone(m.status)}>{t(`status.${m.status}`)}</Badge>
                </span>
              }
              description={`${m.email} · ${departments.data?.find((d) => d.id === m.department_id)?.name ?? ''} · ${
                m.source === 'invite' ? t('members.sourceInvite') : connectorName(t, m.source)
              }`}
              actions={
                <>
                  <WriteButton icon={Pencil} onClick={() => setDialog('edit')}>
                    {t('members.editBudget')}
                  </WriteButton>
                  <Link
                    to={`/creations?member=${encodeURIComponent(m.id)}`}
                    className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line bg-surface px-3 text-[13px] font-medium text-ink hover:bg-canvas"
                  >
                    <Images className="size-3.5" aria-hidden />
                    {t('creations.ofMember')}
                  </Link>
                  {m.role !== 'owner' && (
                    <WriteButton icon={Ban} onClick={() => setDialog('status')}>
                      {m.status === 'active' ? t('members.disable') : t('members.enable')}
                    </WriteButton>
                  )}
                  {m.role !== 'owner' && (
                    <WriteButton icon={UserMinus} onClick={() => setDialog('offboard')}>
                      {t('offboard.action')}
                    </WriteButton>
                  )}
                </>
              }
            />
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <Stat label={t('members.spend')} value={f.usd(m.spend_usd)} />
              <Stat label={t('members.requests')} value={f.num(m.requests)} />
              <Stat
                label={t('members.budget')}
                value={m.budget.mode === 'unlimited' ? t('budget.unlimited') : f.usd0(m.budget.limit_usd)}
                hint={m.budget.mode === 'monthly' ? t('budget.monthly') : undefined}
              >
                {m.budget.mode !== 'unlimited' && (
                  <Meter used={m.budget.used_usd} limit={m.budget.limit_usd} className="mt-2" />
                )}
              </Stat>
              <Stat
                label={t('members.lastActive')}
                value={f.relative(m.last_active_at)}
                hint={t('members.joined', { date: f.date(m.joined_at) })}
              />
            </div>
            <div className="mt-5 space-y-5">
              <Card
                title={t('members.keys')}
                flush
                actions={
                  <WriteButton icon={KeyRound} onClick={() => setDialog('key')}>
                    {t('keys.create')}
                  </WriteButton>
                }
              >
                {keys.length === 0 ? (
                  <Empty />
                ) : (
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('keys.name')}</Th>
                        <Th>{t('keys.key')}</Th>
                        <Th className="hidden md:table-cell">{t('routes.column')}</Th>
                        <Th>{t('keys.status')}</Th>
                        <Th align="right">{t('keys.spend')}</Th>
                        <Th align="right">{t('keys.lastUsed')}</Th>
                        <Th pin />
                      </tr>
                    </thead>
                    <tbody>
                      {keys.map((k) => (
                        <tr key={k.id}>
                          <Td className="font-medium">
                            {k.name}
                            <KeyNotes k={k} />
                          </Td>
                          <Td className="font-mono text-xs text-ink-soft">{k.masked}</Td>
                          <Td className="hidden text-xs text-ink-soft md:table-cell">
                            <RouteLabel k={k} groups={groups.data} />
                          </Td>
                          <Td>
                            <Badge tone={statusTone(k.status)}>{t(`status.${k.status}`)}</Badge>
                          </Td>
                          <Td align="right">
                            <KeySpend k={k} />
                          </Td>
                          <Td align="right" className="text-xs text-muted">
                            {f.relative(k.last_used_at)}
                          </Td>
                          <Td align="right" pin className="whitespace-nowrap">
                            {k.status !== 'revoked' && (
                              <>
                                <WriteButton
                                  variant="ghost"
                                  icon={Eye}
                                  aria-label={t('keySecrets.reveal')}
                                  title={t('keySecrets.reveal')}
                                  onClick={() => setRevealing(k)}
                                />
                                <WriteButton
                                  variant="ghost"
                                  icon={RefreshCw}
                                  aria-label={t('keySecrets.rotate')}
                                  title={t('keySecrets.rotate')}
                                  onClick={() => setRotating(k)}
                                />
                                <WriteButton
                                  variant="ghost"
                                  icon={Pencil}
                                  aria-label={t('keyLimits.edit')}
                                  title={t('keyLimits.edit')}
                                  onClick={() => setEditingKey(k)}
                                />
                                <WriteButton
                                  variant="ghost"
                                  icon={X}
                                  aria-label={t('forms.revoke')}
                                  title={t('forms.revoke')}
                                  onClick={() => setRevoking(k)}
                                />
                              </>
                            )}
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                )}
              </Card>
              <Card title={t('members.recentRequests')} description={t('logs.privacy')} flush>
                {logs.length === 0 ? (
                  <Empty />
                ) : (
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('logs.time')}</Th>
                        <Th>{t('logs.model')}</Th>
                        <Th className="hidden md:table-cell">{t('logs.client')}</Th>
                        <Th align="right">{t('logs.tokens')}</Th>
                        <Th align="right">{t('logs.cost')}</Th>
                        <Th>{t('logs.status')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {logs.map((l) => (
                        <tr key={l.id}>
                          <Td className="text-xs whitespace-nowrap text-muted">{f.dateTime(l.time)}</Td>
                          <Td className="font-mono text-xs">{l.model}</Td>
                          <Td className="hidden text-xs text-ink-soft md:table-cell">{clientName(t, l.client)}</Td>
                          <Td align="right" className="text-xs">
                            {f.compact(l.input_tokens + l.cache_read_tokens)} / {f.compact(l.output_tokens)}
                          </Td>
                          <Td align="right">{f.usdPrecise(l.cost_usd)}</Td>
                          <Td>
                            <Badge tone={statusTone(l.status)}>{t(`logs.statuses.${l.status}`)}</Badge>
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                )}
              </Card>
            </div>
            {dialog === 'edit' && <MemberEditDialog member={m} open onClose={() => setDialog(null)} />}
            {dialog === 'status' && <MemberStatusDialog member={m} open onClose={() => setDialog(null)} />}
            {dialog === 'key' && (
              <CreateKeyDialog
                memberId={m.id}
                enterpriseWide={m.role === 'owner'}
                open
                onClose={() => setDialog(null)}
              />
            )}
            {dialog === 'offboard' && <OffboardDialog member={m} onClose={() => setDialog(null)} />}
            {editingKey && (
              <EditKeyDialog
                apiKey={editingKey}
                enterpriseWide={m.role === 'owner'}
                onClose={() => setEditingKey(null)}
              />
            )}
            {revealing && <RevealKeyDialog apiKey={revealing} onClose={() => setRevealing(null)} />}
            {rotating && <RotateKeyDialog apiKey={rotating} onClose={() => setRotating(null)} />}
            {revoking && (
              <RevokeKeyDialog keyId={revoking.id} name={revoking.name} open onClose={() => setRevoking(null)} />
            )}
          </>
        )}
      </Query>
    </>
  )
}
