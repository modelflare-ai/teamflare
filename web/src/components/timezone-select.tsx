import { useMemo } from 'react'
import { inputClass } from '@/components/dialog'

/** The browser's own time zone, the usual answer. */
export function browserTimeZone() {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
}

/** "GMT+8" for a zone, now. */
function offsetOf(zone: string, now: Date) {
  const part = new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'shortOffset' })
    .formatToParts(now)
    .find((p) => p.type === 'timeZoneName')
  return part?.value ?? ''
}

/** Every IANA time zone the browser knows, with its current offset. */
export function TimezoneSelect(props: {
  id?: string
  value: string
  disabled?: boolean
  onChange: (zone: string) => void
  className?: string
}) {
  const options = useMemo(() => {
    const now = new Date()
    const zones = new Set(['UTC', ...Intl.supportedValuesOf('timeZone')])
    if (props.value) zones.add(props.value)
    return [...zones].map((z) => ({ zone: z, label: `${z.replaceAll('_', ' ')} (${offsetOf(z, now)})` }))
  }, [props.value])
  return (
    <select
      id={props.id}
      value={props.value || 'UTC'}
      disabled={props.disabled}
      onChange={(e) => props.onChange(e.target.value)}
      className={props.className ?? inputClass}
    >
      {options.map((o) => (
        <option key={o.zone} value={o.zone}>
          {o.label}
        </option>
      ))}
    </select>
  )
}
