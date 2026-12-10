import type { LucideIcon } from 'lucide-react'
import { AlertTriangle, ChevronLeft, ChevronRight, Inbox, Lock, Search } from 'lucide-react'
import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '@/lib/api'
import { useSession } from '@/lib/session'

export function cx(...parts: (string | false | null | undefined)[]) {
  return parts.filter(Boolean).join(' ')
}

export function PageHeader(props: { title: ReactNode; description?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-[22px] font-semibold tracking-tight text-ink">{props.title}</h1>
        {props.description && <p className="mt-1 max-w-3xl text-sm wrap-anywhere text-muted">{props.description}</p>}
      </div>
      {props.actions && <div className="flex flex-wrap items-center gap-2">{props.actions}</div>}
    </div>
  )
}

export function Card(props: {
  title?: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
  flush?: boolean
}) {
  return (
    <section
      className={cx(
        'rounded-[var(--radius-card)] border border-line bg-surface shadow-[var(--shadow-card)]',
        props.className,
      )}
    >
      {(props.title || props.actions) && (
        <header className="flex flex-wrap items-start justify-between gap-3 px-5 pt-4">
          <div className="min-w-0 flex-1 basis-48">
            {props.title && <h2 className="text-sm font-semibold text-ink">{props.title}</h2>}
            {props.description && <p className="mt-0.5 text-xs text-muted">{props.description}</p>}
          </div>
          {props.actions && <div className="flex max-w-full flex-wrap items-center gap-2">{props.actions}</div>}
        </header>
      )}
      <div className={props.flush ? 'mt-3' : 'p-5'}>{props.children}</div>
    </section>
  )
}

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'flare'

export function Button({
  variant = 'secondary',
  icon: Icon,
  className,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; icon?: LucideIcon }) {
  const styles: Record<ButtonVariant, string> = {
    primary: 'bg-ink text-surface hover:bg-ink-soft disabled:bg-ink/40',
    flare: 'bg-flare text-flare-fg hover:brightness-95 disabled:bg-flare/40',
    secondary: 'border border-line bg-surface text-ink hover:bg-canvas disabled:text-faint',
    ghost: 'text-ink-soft hover:bg-line-soft disabled:text-faint',
  }
  return (
    <button
      type="button"
      className={cx(
        'inline-flex h-8 items-center justify-center gap-1.5 rounded-lg text-[13px] font-medium whitespace-nowrap transition-colors',
        // An icon alone makes a square button, so a row of them stays compact.
        Icon && children == null ? 'w-8' : 'px-3',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-flare disabled:cursor-not-allowed',
        styles[variant],
        className,
      )}
      {...rest}
    >
      {Icon && <Icon className="size-3.5" aria-hidden />}
      {children}
    </button>
  )
}

/**
 * A button for a change. The demo answers changes in the page (lib/demo.ts),
 * so a guest can try them too; a read-only workspace that is not the demo
 * shows it disabled.
 */
export function WriteButton(
  props: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; icon?: LucideIcon },
) {
  const session = useSession()
  const { t } = useTranslation()
  if (!session.readonly || session.mode === 'guest') return <Button {...props} />
  return (
    <span title={t('guest.readonlyHint')} className="inline-flex">
      <Button {...props} icon={props.icon ?? Lock} disabled onClick={undefined} />
    </span>
  )
}

/** An on/off switch. Read-only workspaces show it disabled. */
export function Switch(props: {
  checked: boolean
  onChange: (on: boolean) => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={props.checked}
      aria-label={props.label}
      disabled={props.disabled}
      onClick={() => props.onChange(!props.checked)}
      className={cx(
        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-flare disabled:cursor-not-allowed disabled:opacity-50',
        props.checked ? 'bg-flare' : 'bg-ink/15',
      )}
    >
      <span
        aria-hidden
        className={cx(
          'inline-block size-4 rounded-full bg-white shadow-sm transition-transform',
          props.checked ? 'translate-x-[18px]' : 'translate-x-0.5',
        )}
      />
    </button>
  )
}

export type Tone = 'neutral' | 'ok' | 'warn' | 'bad' | 'info' | 'flare'

export function Badge({
  tone = 'neutral',
  children,
  className,
}: {
  tone?: Tone
  children: ReactNode
  className?: string
}) {
  const styles: Record<Tone, string> = {
    neutral: 'bg-line-soft text-ink-soft',
    ok: 'bg-ok-soft text-ok',
    warn: 'bg-warn-soft text-warn',
    bad: 'bg-bad-soft text-bad',
    info: 'bg-info-soft text-info',
    flare: 'bg-flare-soft text-flare-ink',
  }
  return (
    <span
      className={cx(
        'inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] leading-4 font-medium whitespace-nowrap',
        styles[tone],
        className,
      )}
    >
      {children}
    </span>
  )
}

export function Stat(props: {
  label: ReactNode
  value: ReactNode
  hint?: ReactNode
  icon?: LucideIcon
  children?: ReactNode
}) {
  const Icon = props.icon
  return (
    <div className="rounded-[var(--radius-card)] border border-line bg-surface p-4 shadow-[var(--shadow-card)]">
      <div className="flex items-center gap-1.5 text-xs text-muted">
        {Icon && <Icon className="size-3.5" aria-hidden />}
        {props.label}
      </div>
      <div className="mt-2 text-[22px] leading-7 font-semibold tracking-tight text-ink">{props.value}</div>
      {props.hint && <div className="mt-1 text-xs text-muted">{props.hint}</div>}
      {props.children}
    </div>
  )
}

/**
 * Budget meter. The fill carries severity: blue under 90%, amber from 90%,
 * red at or over the limit; the percentage is always printed beside it.
 */
export function Meter({ used, limit, className }: { used: number; limit: number; className?: string }) {
  const ratio = limit > 0 ? used / limit : 0
  const fill = ratio >= 1 ? '#dc3c3d' : ratio >= 0.9 ? '#fbb315' : '#257de0'
  // A quarter of the fill, so the track reads on light and dark surfaces alike.
  const track = `${fill}40`
  return (
    <div className={cx('flex items-center gap-2', className)}>
      <div className="h-1.5 min-w-16 flex-1 overflow-hidden rounded-full" style={{ background: track }}>
        <div className="h-full rounded-full" style={{ width: `${Math.min(100, ratio * 100)}%`, background: fill }} />
      </div>
      <span className="w-10 text-right text-xs text-muted tabular-nums">{Math.round(ratio * 100)}%</span>
    </div>
  )
}

export function Segmented<T extends string>(props: {
  value: T
  options: { value: T; label: ReactNode }[]
  onChange: (v: T) => void
  label?: string
}) {
  return (
    <div
      role="radiogroup"
      aria-label={props.label}
      className="inline-flex rounded-lg border border-line bg-surface p-0.5"
    >
      {props.options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={props.value === o.value}
          onClick={() => props.onChange(o.value)}
          className={cx(
            'h-7 rounded-md px-2.5 text-xs font-medium transition-colors',
            props.value === o.value ? 'bg-ink text-surface' : 'text-ink-soft hover:bg-line-soft',
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}

export function Select(props: {
  value: string
  onChange: (v: string) => void
  options: { value: string; label: string }[]
  label: string
}) {
  return (
    <select
      aria-label={props.label}
      value={props.value}
      onChange={(e) => props.onChange(e.target.value)}
      className="h-8 rounded-lg border border-line bg-surface px-2.5 text-[13px] text-ink focus:outline-2 focus:outline-flare"
    >
      {props.options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  )
}

export function SearchInput(props: { value: string; onChange: (v: string) => void; placeholder: string }) {
  return (
    <label className="relative inline-flex items-center">
      <Search className="pointer-events-none absolute left-2.5 size-3.5 text-faint" aria-hidden />
      <input
        type="search"
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        placeholder={props.placeholder}
        aria-label={props.placeholder}
        className="h-8 w-56 rounded-lg border border-line bg-surface pr-2.5 pl-8 text-[13px] text-ink placeholder:text-faint focus:outline-2 focus:outline-flare"
      />
    </label>
  )
}

export function Table({ children }: { children: ReactNode }) {
  return (
    <div className="overflow-x-auto">
      {/* Separate borders move with a pinned cell; collapsed ones stay behind. */}
      <table className="w-full border-separate border-spacing-0 text-left text-[13px]">{children}</table>
    </div>
  )
}

/**
 * Cells are tighter between columns on a phone; the first and last keep the
 * card's edge. A pinned column (a row's actions) stays at the right edge while
 * a table too wide for the screen scrolls under it.
 */
const cell = 'px-3 first:pl-5 last:pr-5 sm:px-5'
const pinned = 'max-lg:sticky max-lg:right-0 max-lg:bg-surface max-lg:shadow-[inset_1px_0_0_var(--color-line-soft)]'

interface CellProps {
  children?: ReactNode
  align?: 'right'
  className?: string
  pin?: boolean
}

export function Th({ children, align, className, pin }: CellProps) {
  return (
    <th
      scope="col"
      className={cx(
        'border-b border-line py-2.5 text-xs font-medium whitespace-nowrap text-muted',
        cell,
        align === 'right' && 'text-right',
        pin && pinned,
        className,
      )}
    >
      {children}
    </th>
  )
}

export function Td({ children, align, className, pin }: CellProps) {
  return (
    <td
      className={cx(
        'border-b border-line-soft py-2.5 align-middle',
        cell,
        align === 'right' && 'text-right tabular-nums',
        pin && pinned,
        className,
      )}
    >
      {children}
    </td>
  )
}

export function Pagination(props: { page: number; pageSize: number; total: number; onChange: (p: number) => void }) {
  const { t } = useTranslation()
  const pages = Math.max(1, Math.ceil(props.total / props.pageSize))
  const from = props.total === 0 ? 0 : (props.page - 1) * props.pageSize + 1
  const to = Math.min(props.total, props.page * props.pageSize)
  return (
    <div className="flex items-center justify-between px-5 py-3 text-xs text-muted">
      <span>{t('common.range', { from, to, total: props.total })}</span>
      <div className="flex items-center gap-1">
        <Button
          variant="ghost"
          icon={ChevronLeft}
          aria-label={t('common.previous')}
          disabled={props.page <= 1}
          onClick={() => props.onChange(props.page - 1)}
        />
        <span className="px-1 tabular-nums">
          {props.page} / {pages}
        </span>
        <Button
          variant="ghost"
          icon={ChevronRight}
          aria-label={t('common.next')}
          disabled={props.page >= pages}
          onClick={() => props.onChange(props.page + 1)}
        />
      </div>
    </div>
  )
}

export function Empty({ children }: { children?: ReactNode }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-center justify-center gap-2 py-12 text-sm text-muted">
      <Inbox className="size-5 text-faint" aria-hidden />
      {children ?? t('common.empty')}
    </div>
  )
}

export function Loading({ rows = 4 }: { rows?: number }) {
  return (
    <div className="space-y-2.5 p-5" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="h-4 animate-pulse rounded bg-line-soft" style={{ width: `${90 - i * 12}%` }} />
      ))}
    </div>
  )
}

export function ErrorNote({ error }: { error: unknown }) {
  const { t } = useTranslation()
  const code = error instanceof ApiError ? error.code : 'network'
  const known = t(`errors.${code}`, { defaultValue: '', message: error instanceof Error ? error.message : '' })
  // A refusal Modelflare explains that has no translation here: show its
  // (English) explanation rather than a generic error.
  const explained = error instanceof ApiError && error.status >= 400 && error.status < 500 ? error.message : ''
  return (
    <div className="flex items-start gap-2 rounded-lg bg-bad-soft p-4 text-sm text-bad">
      <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
      <span>{known || explained || t('errors.generic')}</span>
    </div>
  )
}

/** Renders loading and error states, then children with the data. */
export function Query<T>(props: {
  query: { data?: T; error: unknown; isLoading: boolean }
  rows?: number
  children: (data: T) => ReactNode
}) {
  if (props.query.isLoading) return <Loading rows={props.rows} />
  if (props.query.error) return <ErrorNote error={props.query.error} />
  if (props.query.data === undefined) return null
  return <>{props.children(props.query.data)}</>
}

export function Avatar({ name }: { name: string }) {
  const initials = /[一-鿿]/.test(name)
    ? name.slice(-2)
    : name
        .split(/\s+/)
        .map((p) => p[0])
        .join('')
        .slice(0, 2)
        .toUpperCase()
  return (
    <span
      aria-hidden
      className="inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-line-soft text-[11px] font-semibold text-ink-soft"
    >
      {initials}
    </span>
  )
}
