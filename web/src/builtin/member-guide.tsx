import type { LucideIcon } from 'lucide-react'
import { Eye, KeyRound, Mail, ShieldCheck, Tags, Wallet } from 'lucide-react'
import type { ReactNode } from 'react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { CopyValue } from '@/components/copy-value'
import { Dialog } from '@/components/dialog'
import { Button, cx } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import { useSession } from '@/lib/session'
import type { Me } from '@/lib/types'

const STEPS = ['welcome', 'key', 'tools', 'privacy'] as const

/** One line with an icon, as the guide lists things. */
function Line({ icon: Icon, children }: { icon: LucideIcon; children: ReactNode }) {
  return (
    <li className="flex gap-3">
      <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg bg-flare-soft text-flare-ink">
        <Icon className="size-3.5" aria-hidden />
      </span>
      <span className="pt-1 text-sm leading-6 text-ink-soft">{children}</span>
    </li>
  )
}

/**
 * The employee guide: what the company gives them, how to get a key, how to
 * set up their tools, and what the company can see. Nothing to save; the
 * shell shows it once per browser, and the "My AI" page opens it again.
 */
export function MemberGuide({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const f = useFormat()
  const session = useSession()
  const me = useApi<Me>('me')
  const [step, setStep] = useState(0)
  const name = STEPS[step]
  const last = step === STEPS.length - 1
  const d = me.data

  let body: ReactNode = null
  if (d) {
    const b = d.member.budget
    switch (name) {
      case 'welcome':
        body = (
          <ul className="space-y-3">
            <Line icon={Wallet}>
              {b.mode === 'unlimited'
                ? t('memberGuide.welcome.unlimited')
                : t(b.mode === 'monthly' ? 'memberGuide.welcome.monthly' : 'memberGuide.welcome.fixed', {
                    amount: f.usd0(b.limit_usd),
                  })}
            </Line>
            {b.mode !== 'unlimited' && <Line icon={Mail}>{t('memberGuide.welcome.alerts')}</Line>}
          </ul>
        )
        break
      case 'key':
        body = (
          <ul className="space-y-3">
            <Line icon={KeyRound}>
              {t(d.can_create_keys ? 'memberGuide.key.create' : 'memberGuide.key.fromAdmins')}
            </Line>
            <Line icon={ShieldCheck}>{t('memberGuide.key.keep')}</Line>
          </ul>
        )
        break
      case 'tools':
        body = (
          <div className="space-y-3">
            <p className="text-sm leading-6 text-ink-soft">{t('memberGuide.tools.body')}</p>
            {d.api_base_url && <CopyValue label={t('settings.workspace.apiBaseUrl')} value={d.api_base_url} />}
            <p className="text-xs text-muted">{t('memberGuide.tools.more')}</p>
          </div>
        )
        break
      case 'privacy':
        body = (
          <ul className="space-y-3">
            <Line icon={Eye}>{t('memberGuide.privacy.metadata')}</Line>
            {d.redaction && <Line icon={ShieldCheck}>{t('memberGuide.privacy.redaction')}</Line>}
            {d.usage_labels && (
              <Line icon={Tags}>
                {d.usage_label_model
                  ? t('memberGuide.privacy.labelsModel', { model: d.usage_label_model })
                  : t('memberGuide.privacy.labels')}
              </Line>
            )}
          </ul>
        )
        break
    }
  }

  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={t(`memberGuide.${name}.title`, { name: d?.member.name ?? session.user?.name ?? '' })}
      description={t(`memberGuide.${name}.description`, { company: session.workspace.name })}
      footer={
        <>
          {!last && (
            <Button variant="ghost" className="mr-auto" onClick={onClose}>
              {t('setup.skip')}
            </Button>
          )}
          {step > 0 && (
            <Button variant="secondary" onClick={() => setStep((n) => n - 1)}>
              {t('setup.back')}
            </Button>
          )}
          <Button variant="primary" disabled={!d} onClick={() => (last ? onClose() : setStep((n) => n + 1))}>
            {t(last ? 'memberGuide.done' : 'setup.next.button')}
          </Button>
        </>
      }
    >
      <div className="mb-5 flex gap-1.5" aria-label={t('setup.progress', { step: step + 1, total: STEPS.length })}>
        {STEPS.map((s, i) => (
          <span key={s} className={cx('h-1 flex-1 rounded-full', i <= step ? 'bg-flare' : 'bg-line')} />
        ))}
      </div>
      {body}
    </Dialog>
  )
}
