import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { tooltipShift } from './chart'

/**
 * A neutral gray for days without spend, then one orange from faint to
 * strong, spaced evenly in lightness; the values per mode are in styles.css.
 */
const STEPS = ['var(--cal-0)', 'var(--cal-1)', 'var(--cal-2)', 'var(--cal-3)', 'var(--cal-4)'] as const
const DAY = 86_400_000

export interface CalendarDay {
  /** A day in the report time zone, YYYY-MM-DD; shown as written. */
  key: string
  value: number
}

function quantile(sorted: number[], q: number) {
  if (sorted.length === 0) return 0
  return sorted[Math.min(sorted.length - 1, Math.floor(q * sorted.length))]
}

/**
 * Days as a wall, like GitHub's contributions: a column per week, a row per
 * weekday, darker for more. Days with spend split into four steps of equal
 * count, so one huge day does not wash out the rest. Every cell has its own
 * tooltip; the numbers are also in the usage table.
 */
export function Calendar({
  days,
  label,
  format,
}: {
  /** Consecutive days, oldest first. */
  days: CalendarDay[]
  label: string
  format: (v: number) => string
}) {
  const { i18n, t } = useTranslation()
  const locale = i18n.language
  // Weeks start on Monday in Chinese and on Sunday in English, as people expect.
  const weekStart = locale.startsWith('zh') ? 1 : 0
  const outer = useRef<HTMLDivElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const [hover, setHover] = useState<{ day: CalendarDay; x: number; y: number; width: number } | null>(null)

  const layout = useMemo(() => {
    const values = days
      .map((d) => d.value)
      .filter((v) => v > 0)
      .sort((a, b) => a - b)
    const cuts = [quantile(values, 0.25), quantile(values, 0.5), quantile(values, 0.75)]
    const level = (v: number) => (v <= 0 ? 0 : v <= cuts[0] ? 1 : v <= cuts[1] ? 2 : v <= cuts[2] ? 3 : 4)
    const first = days.length ? new Date(days[0].key + 'T00:00:00Z') : new Date()
    const lead = (first.getUTCDay() - weekStart + 7) % 7
    const start = first.getTime() - lead * DAY
    const cells = days.map((d, i) => {
      const slot = lead + i
      return { day: d, row: slot % 7, col: Math.floor(slot / 7), level: level(d.value) }
    })
    const weeks = Math.ceil((lead + days.length) / 7)
    const month = new Intl.DateTimeFormat(locale, { month: 'short', timeZone: 'UTC' })
    const months: { col: number; text: string }[] = []
    let shown = -1
    for (let col = 0; col < weeks; col++) {
      const weekFirst = new Date(start + col * 7 * DAY)
      const m = weekFirst.getUTCMonth()
      if (m === shown) continue
      shown = m
      // The first, partial month only gets a label when it has room.
      if (col === 0 && weekFirst.getUTCDate() > 7) continue
      months.push({ col, text: month.format(weekFirst) })
    }
    const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' })
    // 2024-01-01 was a Monday; label Monday, Wednesday and Friday.
    const rows = [1, 3, 5].map((wd) => ({
      row: (wd - weekStart + 7) % 7,
      text: weekday.format(new Date(Date.UTC(2024, 0, wd))),
    }))
    const ranges = [
      format(0),
      `≤ ${format(cuts[0])}`,
      `${format(cuts[0])} – ${format(cuts[1])}`,
      `${format(cuts[1])} – ${format(cuts[2])}`,
      `> ${format(cuts[2])}`,
    ]
    return { cells, weeks, months, rows, ranges }
  }, [days, format, locale, weekStart])

  const longDate = useMemo(() => new Intl.DateTimeFormat(locale, { dateStyle: 'full', timeZone: 'UTC' }), [locale])

  // Narrow screens scroll the wall; start at the latest weeks.
  useLayoutEffect(() => {
    const el = scroller.current
    if (el) el.scrollLeft = el.scrollWidth
  }, [layout.weeks])

  return (
    <div ref={outer} className="relative">
      <div ref={scroller} className="overflow-x-auto pb-1">
        <div
          role="img"
          aria-label={label}
          onPointerLeave={() => setHover(null)}
          className="grid min-w-[640px] gap-[3px]"
          style={{ gridTemplateColumns: `auto repeat(${layout.weeks}, minmax(0, 1fr))` }}
        >
          {layout.months.map((m) => {
            // A label is wider than a week. One in the last two weeks ends at
            // the wall's right edge instead of running past it, which would
            // make the wall scroll sideways at the start of every month.
            const atEnd = layout.weeks - m.col <= 2
            return (
              <div
                key={m.col}
                aria-hidden
                className={`pb-1 text-[11px] leading-none whitespace-nowrap text-muted ${atEnd ? 'justify-self-end' : ''}`}
                style={{ gridRow: 1, gridColumn: atEnd ? `${m.col + 2} / -1` : m.col + 2 }}
              >
                {m.text}
              </div>
            )
          })}
          {layout.rows.map((r) => (
            <div
              key={r.row}
              aria-hidden
              className="flex items-center pr-1.5 text-[11px] leading-none whitespace-nowrap text-faint"
              style={{ gridRow: r.row + 2, gridColumn: 1 }}
            >
              {r.text}
            </div>
          ))}
          {layout.cells.map((c) => (
            <div
              key={c.day.key}
              aria-hidden
              className="aspect-square rounded-[3px]"
              style={{
                gridRow: c.row + 2,
                gridColumn: c.col + 2,
                background: STEPS[c.level],
                outline: hover?.day.key === c.day.key ? '1.5px solid var(--color-ink)' : undefined,
                outlineOffset: -1,
              }}
              onPointerEnter={(e) => {
                const box = outer.current?.getBoundingClientRect()
                const cell = e.currentTarget.getBoundingClientRect()
                if (!box) return
                setHover({
                  day: c.day,
                  x: cell.left - box.left + cell.width / 2,
                  y: cell.top - box.top,
                  width: box.width,
                })
              }}
            />
          ))}
        </div>
      </div>
      <div className="mt-2 flex items-center justify-end gap-1.5 text-[11px] text-muted" aria-hidden>
        {t('overview.less')}
        {STEPS.map((color, i) => (
          <span
            key={color}
            title={layout.ranges[i]}
            className="size-[11px] rounded-[3px]"
            style={{ background: color }}
          />
        ))}
        {t('overview.more')}
      </div>
      {hover && (
        <div
          role="tooltip"
          className="pointer-events-none absolute z-10 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs whitespace-nowrap shadow-lg"
          style={{ left: hover.x, top: hover.y - 6, transform: tooltipShift(hover.x, hover.width) }}
        >
          <div className="font-semibold text-ink">{format(hover.day.value)}</div>
          <div className="text-muted">{longDate.format(new Date(hover.day.key + 'T00:00:00Z'))}</div>
        </div>
      )}
    </div>
  )
}
