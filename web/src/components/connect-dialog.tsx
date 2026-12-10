import { ArrowUpRight, ExternalLink, Link2, LoaderCircle, X } from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, ApiError } from '@/lib/api'
import { appUrl } from '@/lib/base'
import { openModal } from './dialog'
import { Button, ErrorNote } from './ui'

interface Started {
  user_code: string
  verification_uri: string
  verification_uri_complete: string
  expires_in: number
  interval: number
}

type Phase =
  | { kind: 'intro' }
  | { kind: 'starting' }
  | { kind: 'waiting'; started: Started }
  | { kind: 'connected' }
  | { kind: 'ended'; reason: 'denied' | 'expired' }
  | { kind: 'error'; error: unknown }

/**
 * Connects this console to a Modelflare enterprise: the console gets a code,
 * an owner or admin approves it on modelflare.dev, and the console polls
 * until it is approved, then signs the administrator in.
 */
export function ConnectDialog(props: { open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [phase, setPhase] = useState<Phase>({ kind: 'intro' })

  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (props.open && !d.open) openModal(d)
    if (!props.open && d.open) d.close()
  }, [props.open])

  // Poll while waiting for approval.
  useEffect(() => {
    if (phase.kind !== 'waiting') return
    let stopped = false
    const timer = window.setInterval(() => {
      api
        .post<{ status: 'pending' | 'connected' | 'denied' | 'expired' }>('connect/poll')
        .then((res) => {
          if (stopped || res.status === 'pending') return
          if (res.status === 'connected') {
            setPhase({ kind: 'connected' })
            window.location.assign(appUrl('api/v1/auth/login'))
          } else {
            setPhase({ kind: 'ended', reason: res.status })
          }
        })
        .catch((error: unknown) => {
          if (!stopped) setPhase({ kind: 'error', error })
        })
    }, phase.started.interval * 1000)
    return () => {
      stopped = true
      window.clearInterval(timer)
    }
  }, [phase])

  async function start() {
    setPhase({ kind: 'starting' })
    try {
      const started = await api.post<Started>('connect/start')
      setPhase({ kind: 'waiting', started })
      window.open(started.verification_uri_complete, '_blank', 'noopener')
    } catch (error) {
      setPhase({ kind: 'error', error })
    }
  }

  const close = () => {
    setPhase({ kind: 'intro' })
    props.onClose()
  }
  const steps = ['connect.step1', 'connect.step2', 'connect.step3'] as const
  const disabledHere =
    phase.kind === 'error' && phase.error instanceof ApiError && phase.error.code === 'connect_disabled'

  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      aria-labelledby={titleId}
      onClose={close}
      className="m-auto w-[min(92vw,480px)] rounded-2xl border border-line bg-surface p-0 text-ink shadow-2xl outline-none backdrop:bg-black/40"
    >
      <div className="flex items-start justify-between gap-4 px-6 pt-5">
        <div>
          <h2 id={titleId} className="text-base font-semibold">
            {t('connect.title')}
          </h2>
          <p className="mt-1 text-sm text-muted">{t('connect.description')}</p>
        </div>
        <Button variant="ghost" icon={X} aria-label={t('common.close')} onClick={close} />
      </div>

      {phase.kind === 'waiting' ? (
        <div className="space-y-4 px-6 py-5">
          <p className="text-sm text-ink-soft">{t('connect.waiting')}</p>
          <div className="rounded-xl border border-line bg-canvas px-4 py-3 text-center">
            <div className="text-[11px] text-muted">{t('connect.code')}</div>
            <div className="mt-1 font-mono text-2xl font-semibold tracking-[0.2em]">{phase.started.user_code}</div>
          </div>
          <a
            href={phase.started.verification_uri_complete}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 text-sm font-medium text-flare-ink hover:underline"
          >
            {t('connect.openModelflare')}
            <ExternalLink className="size-3.5" aria-hidden />
          </a>
          <p className="flex items-center gap-2 text-xs text-muted">
            <LoaderCircle className="size-3.5 animate-spin" aria-hidden />
            {t('connect.polling')}
          </p>
        </div>
      ) : phase.kind === 'connected' ? (
        <p className="px-6 py-5 text-sm text-ok">{t('connect.connected')}</p>
      ) : (
        <ol className="space-y-3 px-6 py-5">
          {steps.map((key, i) => (
            <li key={key} className="flex gap-3 text-sm">
              <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-flare-soft text-xs font-semibold text-flare-ink">
                {i + 1}
              </span>
              <span className="pt-0.5 text-ink-soft">{t(key)}</span>
            </li>
          ))}
        </ol>
      )}

      {phase.kind === 'ended' && (
        <p className="mx-6 mb-4 rounded-lg bg-warn-soft p-3 text-sm text-warn">
          {phase.reason === 'denied' ? t('connect.denied') : t('connect.expired')}
        </p>
      )}
      {phase.kind === 'error' &&
        (disabledHere ? (
          <p className="mx-6 mb-4 rounded-lg bg-info-soft p-3 text-sm text-info">{t('connect.demoOnly')}</p>
        ) : (
          <div className="mx-6 mb-4">
            <ErrorNote error={phase.error} />
          </div>
        ))}

      <div className="flex items-center justify-between gap-3 border-t border-line px-6 py-4">
        <a
          href={disabledHere ? 'https://github.com/modelflare-ai/teamflare' : 'https://teamflare.dev'}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 text-xs text-muted hover:text-ink"
        >
          {disabledHere ? t('connect.selfHost') : t('connect.learnMore')}
          <ArrowUpRight className="size-3" aria-hidden />
        </a>
        {phase.kind !== 'waiting' && phase.kind !== 'connected' && !disabledHere && (
          <Button variant="flare" icon={Link2} onClick={start} disabled={phase.kind === 'starting'}>
            {phase.kind === 'intro' || phase.kind === 'starting' ? t('connect.start') : t('connect.retry')}
          </Button>
        )}
      </div>
    </dialog>
  )
}
