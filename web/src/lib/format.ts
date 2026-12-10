import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

const DAY = 86_400_000

/** Locale-aware formatters for the current language. */
export function useFormat() {
  const { i18n } = useTranslation()
  const locale = i18n.language
  return useMemo(() => {
    const usd = new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD' })
    const usd0 = new Intl.NumberFormat(locale, { style: 'currency', currency: 'USD', maximumFractionDigits: 0 })
    const usd4 = new Intl.NumberFormat(locale, {
      style: 'currency',
      currency: 'USD',
      minimumFractionDigits: 2,
      maximumFractionDigits: 4,
    })
    const num = new Intl.NumberFormat(locale)
    const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 })
    const pct = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 })
    const pct1 = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 })
    const date = new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'short', day: 'numeric' })
    const dateTime = new Intl.DateTimeFormat(locale, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
    const monthDay = new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric', timeZone: 'UTC' })
    const yearDay = new Intl.DateTimeFormat(locale, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      timeZone: 'UTC',
    })
    const rel = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
    return {
      usd: (v: number) => usd.format(v),
      usd0: (v: number) => usd0.format(v),
      usdPrecise: (v: number) => usd4.format(v),
      num: (v: number) => num.format(v),
      compact: (v: number) => compact.format(v),
      percent: (v: number) => pct.format(v),
      percent1: (v: number) => pct1.format(v),
      date: (iso: string) => date.format(new Date(iso)),
      dateTime: (iso: string) => dateTime.format(new Date(iso)),
      /** Formats a YYYY-MM-DD day. */
      day: (d: string) => monthDay.format(new Date(d + 'T00:00:00Z')),
      /** Formats a YYYY-MM-DD day with its year. */
      dayYear: (d: string) => yearDay.format(new Date(d + 'T00:00:00Z')),
      relative: (iso: string | null | undefined) => {
        if (!iso) return '—'
        const diff = new Date(iso).getTime() - Date.now()
        const abs = Math.abs(diff)
        if (abs < 60_000) return rel.format(0, 'second')
        if (abs < 3_600_000) return rel.format(Math.round(diff / 60_000), 'minute')
        if (abs < DAY) return rel.format(Math.round(diff / 3_600_000), 'hour')
        if (abs < 45 * DAY) return rel.format(Math.round(diff / DAY), 'day')
        return date.format(new Date(iso))
      },
    }
  }, [locale])
}

export type Format = ReturnType<typeof useFormat>

/** Days since an ISO time, or Infinity when absent. */
export function daysSince(iso: string | null | undefined): number {
  if (!iso) return Infinity
  return (Date.now() - new Date(iso).getTime()) / DAY
}
