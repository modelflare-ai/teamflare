import { RefreshCw, UserPlus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useSearchParams } from 'react-router'
import {
  Avatar,
  Badge,
  Card,
  Empty,
  Meter,
  PageHeader,
  Pagination,
  Query,
  SearchInput,
  Select,
  Table,
  Td,
  Th,
  WriteButton,
} from '@/components/ui'
import { useApi } from '@/lib/api'
import { useSession } from '@/lib/session'
import { useFormat } from '@/lib/format'
import type { Department, Member, Page } from '@/lib/types'
import { InviteDialog } from '../forms'
import { PendingInvitations } from '../invitations'
import { connectorName, roleTone, statusTone } from '../labels'

const PAGE_SIZE = 15

export function MembersPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const [department, setDepartment] = useState(params.get('department') ?? '')
  const [status, setStatus] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [inviting, setInviting] = useState(false)
  const session = useSession()
  const departments = useApi<Department[]>('departments')
  const members = useApi<Page<Member>>('members', {
    department_id: department,
    status,
    q: search.trim(),
    page,
    page_size: PAGE_SIZE,
  })
  const deptName = (id: string) => departments.data?.find((d) => d.id === id)?.name ?? id
  const reset = (fn: (v: string) => void) => (v: string) => {
    fn(v)
    setPage(1)
  }

  return (
    <>
      <PageHeader
        title={t('members.title')}
        description={t('members.description')}
        actions={
          <>
            {/* The demo points at directory sync, which is set up with the integrations. */}
            {session.mode === 'guest' && (
              <WriteButton icon={RefreshCw} onClick={() => navigate('/integrations')}>
                {t('members.sync')}
              </WriteButton>
            )}
            <WriteButton variant="primary" icon={UserPlus} onClick={() => setInviting(true)}>
              {t('members.invite')}
            </WriteButton>
          </>
        }
      />
      <Card flush>
        <div className="flex flex-wrap items-center gap-2 px-5 pt-1">
          <SearchInput value={search} onChange={reset(setSearch)} placeholder={t('members.search')} />
          <Select
            label={t('members.department')}
            value={department}
            onChange={reset(setDepartment)}
            options={[
              { value: '', label: t('members.allDepartments') },
              ...(departments.data ?? []).map((d) => ({ value: d.id, label: d.name })),
            ]}
          />
          <Select
            label={t('members.status')}
            value={status}
            onChange={reset(setStatus)}
            options={[
              { value: '', label: t('members.allStatuses') },
              { value: 'active', label: t('status.active') },
              { value: 'disabled', label: t('status.disabled') },
            ]}
          />
        </div>
        <div className="mt-3">
          <Query query={members} rows={8}>
            {(data) =>
              data.items.length === 0 ? (
                <Empty />
              ) : (
                <>
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('members.member')}</Th>
                        <Th>{t('members.department')}</Th>
                        <Th>{t('members.role')}</Th>
                        <Th className="hidden lg:table-cell">{t('members.source')}</Th>
                        <Th className="min-w-44">{t('members.budget')}</Th>
                        <Th align="right">{t('members.spend')}</Th>
                        <Th align="right">{t('members.lastActive')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.items.map((m) => (
                        <tr
                          key={m.id}
                          className="cursor-pointer hover:bg-canvas"
                          onClick={() => navigate(`/members/${m.id}`)}
                        >
                          <Td>
                            <div className="flex items-center gap-2.5">
                              <Avatar name={m.name} />
                              <div className="min-w-0">
                                <div className="flex items-center gap-1.5 font-medium text-ink">
                                  {m.name}
                                  {m.status === 'disabled' && (
                                    <Badge tone={statusTone(m.status)}>{t('status.disabled')}</Badge>
                                  )}
                                </div>
                                <div className="truncate text-xs text-muted">{m.email}</div>
                              </div>
                            </div>
                          </Td>
                          <Td className="whitespace-nowrap text-ink-soft">{deptName(m.department_id)}</Td>
                          <Td>
                            <Badge tone={roleTone(m.role)}>{t(`roles.${m.role}`)}</Badge>
                          </Td>
                          <Td className="hidden text-xs whitespace-nowrap text-muted lg:table-cell">
                            {m.source === 'invite' ? t('members.sourceInvite') : connectorName(t, m.source)}
                          </Td>
                          <Td>
                            {m.budget.mode === 'unlimited' ? (
                              <span className="text-xs text-muted">{t('budget.unlimited')}</span>
                            ) : (
                              <Meter used={m.budget.used_usd} limit={m.budget.limit_usd} />
                            )}
                          </Td>
                          <Td align="right">{f.usd(m.spend_usd)}</Td>
                          <Td align="right" className="text-xs whitespace-nowrap text-muted">
                            {f.relative(m.last_active_at)}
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
      <div className="mt-5">
        <PendingInvitations />
      </div>
      {inviting && <InviteDialog open onClose={() => setInviting(false)} />}
    </>
  )
}
