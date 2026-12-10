import { X } from 'lucide-react'
import type { InputHTMLAttributes, ReactNode } from 'react'
import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, cx, ErrorNote } from './ui'

/**
 * Opens a <dialog> as a modal with focus on the dialog itself. showModal
 * alone focuses its first control, the close button, and a dialog that
 * opens by itself on page load would show that button's keyboard focus
 * ring as if it were selected; Tab still reaches the button first.
 */
export function openModal(d: HTMLDialogElement) {
  d.showModal()
  d.focus()
}

/** A modal built on <dialog>: Escape and the close button call onClose. */
export function Dialog(props: {
  open: boolean
  onClose: () => void
  title: ReactNode
  description?: ReactNode
  children?: ReactNode
  footer?: ReactNode
  wide?: boolean
}) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (props.open && !d.open) openModal(d)
    if (!props.open && d.open) d.close()
  }, [props.open])
  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      aria-labelledby={titleId}
      onClose={props.onClose}
      className={cx(
        'm-auto max-h-[calc(100dvh-2rem)] overflow-hidden rounded-2xl border border-line bg-surface p-0 text-ink shadow-2xl outline-none backdrop:bg-black/40',
        props.wide ? 'w-[min(94vw,640px)]' : 'w-[min(92vw,480px)]',
      )}
    >
      {props.open && (
        // Taller than the screen, only the body scrolls: the title and the
        // buttons stay in view, as on a phone with a long form or guide.
        <div className="flex max-h-[inherit] flex-col">
          <div className="flex items-start justify-between gap-4 px-5 pt-5 sm:px-6">
            <div className="min-w-0">
              <h2 id={titleId} className="text-base font-semibold">
                {props.title}
              </h2>
              {props.description && <p className="mt-1 text-sm text-muted">{props.description}</p>}
            </div>
            <Button variant="ghost" icon={X} aria-label={t('common.close')} onClick={props.onClose} />
          </div>
          {props.children && (
            <div className="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-5 py-5 sm:px-6">
              {props.children}
            </div>
          )}
          {props.footer && (
            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line px-5 py-4 sm:px-6">
              {props.footer}
            </div>
          )}
        </div>
      )}
    </dialog>
  )
}

/** A labelled form control; render the control with the id it is given. */
export function Field(props: { label: ReactNode; hint?: ReactNode; children: (id: string) => ReactNode }) {
  const id = useId()
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-xs font-medium text-ink-soft">
        {props.label}
      </label>
      {props.children(id)}
      {props.hint && <p className="text-xs text-muted">{props.hint}</p>}
    </div>
  )
}

export const inputClass =
  'h-9 w-full rounded-lg border border-line bg-surface px-3 text-[13px] text-ink placeholder:text-faint focus:outline-2 focus:outline-flare'

export function TextInput(props: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={cx(inputClass, props.className)} />
}

/** Shows a failed write's error, or nothing. */
export function WriteError({ error }: { error: unknown }) {
  if (!error) return null
  return <ErrorNote error={error} />
}
