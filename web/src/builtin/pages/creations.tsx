import { useInfiniteQuery } from '@tanstack/react-query'
import { Download, Film, Loader2, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { Dialog, WriteError } from '@/components/dialog'
import { Button, Card, Empty, ErrorNote, Loading, PageHeader, Select, WriteButton } from '@/components/ui'
import { api, useApi, useWrite } from '@/lib/api'
import { useDemoChanges } from '@/lib/demo'
import { useFormat } from '@/lib/format'
import type { Creation, CreationPage, Member, Page } from '@/lib/types'

const PAGE = 24

/** One creation's picture: the image, a video's cover, or a still-saving note. */
function Preview({ c }: { c: Creation }) {
  const { t } = useTranslation()
  const out = c.outputs[0]
  const src = out?.type === 'video' ? out.cover_url : out?.url
  return (
    <div className="relative aspect-square overflow-hidden bg-canvas">
      {src ? (
        <img src={src} alt={c.prompt} loading="lazy" className="size-full object-cover" />
      ) : (
        <div className="flex size-full items-center justify-center text-faint">
          <Film className="size-8" aria-hidden />
        </div>
      )}
      {out?.type === 'video' && (
        <span className="absolute top-2 left-2 inline-flex items-center gap-1 rounded-md bg-ink/70 px-1.5 py-0.5 text-[11px] text-surface">
          <Film className="size-3" aria-hidden />
          {t('creations.video')}
        </span>
      )}
      {out?.saving && (
        <span className="absolute inset-x-2 bottom-2 inline-flex items-center gap-1.5 rounded-md bg-ink/70 px-2 py-1 text-[11px] text-surface">
          <Loader2 className="size-3 animate-spin" aria-hidden />
          {t('creations.saving')}
        </span>
      )}
      {c.outputs.length > 1 && (
        <span className="absolute top-2 right-2 rounded-md bg-ink/70 px-1.5 py-0.5 text-[11px] text-surface">
          {t('creations.outputs', { count: c.outputs.length })}
        </span>
      )}
    </div>
  )
}

/**
 * The images and videos members made with the company's balance. They
 * belong to the company: they stay after someone leaves, and admins can
 * open, download or delete them.
 */
export function CreationsPage() {
  const { t, i18n } = useTranslation()
  const f = useFormat()
  const [params, setParams] = useSearchParams()
  const member = params.get('member') ?? ''
  const members = useApi<Page<Member>>('members', { page_size: 100 })
  const [deleting, setDeleting] = useState<Creation | null>(null)
  // Deleted in the demo: kept in the page, the server still lists them.
  const removed = useDemoChanges().creationsRemoved
  const list = useInfiniteQuery({
    queryKey: ['creations', member, i18n.language],
    initialPageParam: '',
    queryFn: ({ pageParam }) =>
      api.get<CreationPage>('creations', { member_id: member, cursor: pageParam, limit: PAGE }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  })
  const items = useMemo(
    () => (list.data?.pages ?? []).flatMap((p) => p.items).filter((c) => !removed.includes(c.id)),
    [list.data, removed],
  )
  return (
    <>
      <PageHeader
        title={t('creations.title')}
        description={t('creations.description')}
        actions={
          <Select
            label={t('creations.member')}
            value={member}
            onChange={(v) => setParams(v ? { member: v } : {})}
            options={[
              { value: '', label: t('creations.allMembers') },
              ...(members.data?.items ?? []).map((m) => ({ value: m.id, label: m.name })),
            ]}
          />
        }
      />
      {list.isLoading ? (
        <Loading rows={6} />
      ) : list.error ? (
        <ErrorNote error={list.error} />
      ) : items.length === 0 ? (
        <Card>
          <Empty>{t('creations.empty')}</Empty>
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
            {items.map((c) => {
              const out = c.outputs[0]
              const openable = out && !out.saving && out.url
              return (
                <div
                  key={c.id}
                  className="flex min-w-0 flex-col overflow-hidden rounded-[var(--radius-card)] border border-line bg-surface shadow-[var(--shadow-card)]"
                >
                  {openable ? (
                    <a href={out.url} target="_blank" rel="noreferrer noopener" aria-label={t('creations.open')}>
                      <Preview c={c} />
                    </a>
                  ) : (
                    <Preview c={c} />
                  )}
                  <div className="flex flex-1 flex-col gap-1.5 p-3">
                    <p className="line-clamp-2 text-[13px] text-ink" title={c.prompt}>
                      {c.prompt || t('creations.noPrompt')}
                    </p>
                    <p className="text-xs text-muted">
                      {c.member_name || t('creations.formerMember')} · {f.date(c.created_at)}
                    </p>
                    <div className="mt-auto flex items-center justify-between gap-2 pt-1">
                      <span className="truncate font-mono text-[11px] text-ink-soft">
                        {c.model} · {f.usdPrecise(c.cost_usd)}
                      </span>
                      <span className="flex shrink-0 items-center">
                        {openable && (
                          <a
                            href={out.url}
                            download
                            target="_blank"
                            rel="noreferrer noopener"
                            title={t('creations.download')}
                            aria-label={t('creations.download')}
                            className="inline-flex size-8 items-center justify-center rounded-lg text-ink-soft hover:bg-line-soft"
                          >
                            <Download className="size-3.5" aria-hidden />
                          </a>
                        )}
                        <WriteButton
                          variant="ghost"
                          icon={Trash2}
                          aria-label={t('creations.delete')}
                          title={t('creations.delete')}
                          onClick={() => setDeleting(c)}
                        />
                      </span>
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
          {list.hasNextPage && (
            <div className="mt-5 flex justify-center">
              <Button disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                {t('creations.more')}
              </Button>
            </div>
          )}
        </>
      )}
      {deleting && <DeleteCreationDialog creation={deleting} onClose={() => setDeleting(null)} />}
    </>
  )
}

function DeleteCreationDialog(props: { creation: Creation; onClose: () => void }) {
  const { t } = useTranslation()
  const remove = useWrite(() => api.del(`creations/${encodeURIComponent(props.creation.id)}`))
  return (
    <Dialog
      open
      onClose={props.onClose}
      title={t('creations.deleteTitle')}
      description={t('creations.deleteDescription')}
      footer={
        <>
          <Button onClick={props.onClose}>{t('common.cancel')}</Button>
          <Button
            variant="flare"
            disabled={remove.isPending}
            onClick={() => remove.mutate(undefined, { onSuccess: props.onClose })}
          >
            {t('creations.delete')}
          </Button>
        </>
      }
    >
      <WriteError error={remove.error} />
    </Dialog>
  )
}
