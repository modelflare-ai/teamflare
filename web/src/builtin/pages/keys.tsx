import { Copy, Eye, KeyRound, Pencil, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import {
  Badge,
  Card,
  Empty,
  PageHeader,
  Pagination,
  Query,
  SearchInput,
  Segmented,
  Table,
  Td,
  Th,
  WriteButton,
} from '@/components/ui'
import { useApi } from '@/lib/api'
import { useSession } from '@/lib/session'
import { daysSince, useFormat } from '@/lib/format'
import type { ApiKey, Member, Page } from '@/lib/types'
import { CreateKeyDialog, RevokeKeyDialog } from '../forms'
import { EditKeyDialog, KeyNotes, KeySpend } from '../key-limits'
import { BatchRevokeDialog, RevealKeyDialog, RotateKeyDialog, useCopyKeys } from '../key-secrets'
import { statusTone } from '../labels'
import { RouteLabel, useGroups } from '../routes'
import { ChannelFilter, useChannels } from '../channels'

const PAGE_SIZE = 15

export function KeysPage() {
  const { t } = useTranslation()
  const f = useFormat()
  const [status, setStatus] = useState<'active' | 'revoked' | ''>('active')
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [editing, setEditing] = useState<ApiKey | null>(null)
  const [revealing, setRevealing] = useState<ApiKey | null>(null)
  const [rotating, setRotating] = useState<ApiKey | null>(null)
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<Map<string, ApiKey>>(new Map())
  const [batchRevoking, setBatchRevoking] = useState(false)
  const [channel, setChannel] = useState('')
  const session = useSession()
  const channels = useChannels()
  const keys = useApi<Page<ApiKey>>('keys', { status, page, page_size: PAGE_SIZE, q: search.trim(), channel })
  const groups = useGroups(true)
  // The owner's keys are the enterprise's own, filed under no member.
  const members = useApi<Page<Member>>('members', { page_size: 100, status: 'active' })
  const ownerId = members.data?.items.find((m) => m.role === 'owner')?.id
  const copyKeys = useCopyKeys()
  const toggle = (k: ApiKey) =>
    setSelected((prev) => {
      const next = new Map(prev)
      if (next.has(k.id)) next.delete(k.id)
      else next.set(k.id, k)
      return next
    })

  return (
    <>
      <PageHeader
        title={t('keys.title')}
        description={t('keys.description')}
        actions={
          <WriteButton variant="primary" icon={KeyRound} onClick={() => setCreating(true)}>
            {t('keys.create')}
          </WriteButton>
        }
      />
      <Card flush>
        <div className="flex flex-wrap items-center gap-3 px-5 pt-1">
          <Segmented
            label={t('keys.status')}
            value={status}
            onChange={(v) => {
              setStatus(v)
              setPage(1)
            }}
            options={[
              { value: 'active', label: t('status.active') },
              // A revoked key is deleted on Modelflare; only the demo lists them.
              ...(session.mode === 'guest' ? [{ value: 'revoked' as const, label: t('status.revoked') }] : []),
              { value: '', label: t('common.all') },
            ]}
          />
          <ChannelFilter
            channels={channels.data ?? []}
            value={channel}
            onChange={(v) => {
              setChannel(v)
              setPage(1)
            }}
          />
          <SearchInput
            value={search}
            onChange={(v) => {
              setSearch(v)
              setPage(1)
            }}
            placeholder={t('keys.search')}
          />
        </div>
        {selected.size > 0 && (
          <div className="mx-5 mt-3 flex flex-wrap items-center gap-2 rounded-lg bg-canvas px-3 py-2 text-xs">
            <span className="font-medium text-ink">{t('keys.selected', { count: selected.size })}</span>
            <WriteButton
              icon={Copy}
              disabled={copyKeys.isPending}
              onClick={() => copyKeys.mutate([...selected.values()])}
            >
              {t('keys.copySelected')}
            </WriteButton>
            <WriteButton icon={X} onClick={() => setBatchRevoking(true)}>
              {t('keys.revokeSelected')}
            </WriteButton>
            <button type="button" className="text-muted hover:text-ink" onClick={() => setSelected(new Map())}>
              {t('keys.clearSelection')}
            </button>
            {copyKeys.data !== undefined && !copyKeys.isPending && (
              <span className="text-ok">{t('keys.copiedKeys', { count: copyKeys.data })}</span>
            )}
            {copyKeys.error && <span className="text-bad">{(copyKeys.error as Error).message}</span>}
          </div>
        )}
        <div className="mt-3">
          <Query query={keys} rows={8}>
            {(data) =>
              data.items.length === 0 ? (
                <Empty />
              ) : (
                <>
                  <Table>
                    <thead>
                      <tr>
                        <Th className="w-8">
                          <input
                            type="checkbox"
                            aria-label={t('keys.selectPage')}
                            checked={
                              data.items.some((k) => k.status !== 'revoked') &&
                              data.items.every((k) => k.status === 'revoked' || selected.has(k.id))
                            }
                            onChange={(e) =>
                              setSelected((prev) => {
                                const next = new Map(prev)
                                for (const k of data.items) {
                                  if (k.status === 'revoked') continue
                                  if (e.target.checked) next.set(k.id, k)
                                  else next.delete(k.id)
                                }
                                return next
                              })
                            }
                          />
                        </Th>
                        <Th>{t('keys.name')}</Th>
                        <Th>{t('keys.key')}</Th>
                        <Th>{t('keys.member')}</Th>
                        <Th className="hidden md:table-cell">{t('routes.column')}</Th>
                        <Th>{t('keys.status')}</Th>
                        <Th align="right" className="hidden lg:table-cell">
                          {t('keys.created')}
                        </Th>
                        <Th align="right">{t('keys.lastUsed')}</Th>
                        <Th align="right">{t('keys.spend')}</Th>
                        <Th pin />
                      </tr>
                    </thead>
                    <tbody>
                      {data.items.map((k) => {
                        const idle = k.status === 'active' && daysSince(k.last_used_at) > 30
                        return (
                          <tr key={k.id}>
                            <Td>
                              {k.status !== 'revoked' && (
                                <input
                                  type="checkbox"
                                  aria-label={t('keys.select', { name: k.name })}
                                  checked={selected.has(k.id)}
                                  onChange={() => toggle(k)}
                                />
                              )}
                            </Td>
                            <Td className="font-medium whitespace-nowrap">
                              {k.name}
                              <KeyNotes k={k} />
                            </Td>
                            <Td className="font-mono text-xs whitespace-nowrap text-ink-soft">{k.masked}</Td>
                            <Td className="whitespace-nowrap">
                              <Link to={`/members/${k.member_id}`} className="hover:underline">
                                {k.member_name}
                              </Link>
                              {k.member_id === ownerId && (
                                <span className="ml-1.5">
                                  <Badge tone="info">{t('keys.enterpriseWide')}</Badge>
                                </span>
                              )}
                            </Td>
                            <Td className="hidden text-xs text-ink-soft md:table-cell">
                              <RouteLabel k={k} groups={groups.data} />
                            </Td>
                            <Td>
                              <span className="flex gap-1">
                                <Badge tone={statusTone(k.status)}>{t(`status.${k.status}`)}</Badge>
                                {idle && <Badge tone="warn">{t('keys.idle')}</Badge>}
                              </span>
                            </Td>
                            <Td align="right" className="hidden text-xs whitespace-nowrap text-muted lg:table-cell">
                              {f.date(k.created_at)}
                            </Td>
                            <Td align="right" className="text-xs whitespace-nowrap text-muted">
                              {f.relative(k.last_used_at)}
                            </Td>
                            <Td align="right">
                              <KeySpend k={k} />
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
                                    onClick={() => setEditing(k)}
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
                        )
                      })}
                    </tbody>
                  </Table>
                  <Pagination page={data.page} pageSize={data.page_size} total={data.total} onChange={setPage} />
                </>
              )
            }
          </Query>
        </div>
      </Card>
      {creating && <CreateKeyDialog open onClose={() => setCreating(false)} />}
      {editing && (
        <EditKeyDialog
          apiKey={editing}
          enterpriseWide={editing.member_id === ownerId}
          onClose={() => setEditing(null)}
        />
      )}
      {revoking && <RevokeKeyDialog keyId={revoking.id} name={revoking.name} open onClose={() => setRevoking(null)} />}
      {revealing && <RevealKeyDialog apiKey={revealing} onClose={() => setRevealing(null)} />}
      {rotating && <RotateKeyDialog apiKey={rotating} onClose={() => setRotating(null)} />}
      {batchRevoking && (
        <BatchRevokeDialog
          keys={[...selected.values()]}
          onClose={() => setBatchRevoking(false)}
          onDone={() => {
            setBatchRevoking(false)
            setSelected(new Map())
          }}
        />
      )}
    </>
  )
}
