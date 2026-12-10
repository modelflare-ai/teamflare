import { cx } from './ui'

const TEAMFLARE_REPO = 'https://github.com/modelflare-ai/teamflare'
const MODELFLARE_SITE = 'https://modelflare.dev'

/**
 * The attribution the Teamflare license requires every console to keep,
 * visible and unchanged, with both links (see LICENSE). It is the same text in
 * every language on purpose: it is the notice the license names.
 */
export function PoweredBy({ className }: { className?: string }) {
  return (
    <p className={cx('text-[11px] text-muted', className)}>
      Powered by{' '}
      <a
        href={TEAMFLARE_REPO}
        target="_blank"
        rel="noopener noreferrer"
        className="hover:text-ink-soft hover:underline"
      >
        Teamflare
      </a>
      {' · '}
      <a
        href={MODELFLARE_SITE}
        target="_blank"
        rel="noopener noreferrer"
        className="hover:text-ink-soft hover:underline"
      >
        Modelflare
      </a>
    </p>
  )
}
