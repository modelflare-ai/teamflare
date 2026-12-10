import { useEffect, useRef, useState, type ReactNode } from 'react'

/**
 * Categorical series colors in fixed order (validated for colour-vision
 * deficiency on the white surface). Several sit under 3:1 contrast, so every
 * chart using them ships a legend, hover tooltips and a table view.
 */
export const SERIES = [
  'var(--series-1)',
  'var(--series-2)',
  'var(--series-3)',
  'var(--series-4)',
  'var(--series-5)',
  'var(--series-6)',
  'var(--series-7)',
] as const

/** Ink for a label printed inside a series fill. */
export function inkOn(color: string) {
  return color === 'var(--series-4)' ? '#0b0b0b' : '#ffffff'
}

const GRID = 'var(--color-line-soft)'
const AXIS = 'var(--color-line)'

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, width] as const
}

function niceStep(max: number, ticks: number) {
  const raw = max / ticks
  const mag = 10 ** Math.floor(Math.log10(raw || 1))
  const norm = raw / mag
  const step = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 2.5 ? 2.5 : norm <= 5 ? 5 : 10
  return step * mag
}

/**
 * The CSS transform that puts a tooltip above x: centred, or near either
 * edge of a box width wide, leaning inward so it never sticks out past the
 * box (which would make the page scroll sideways while hovering).
 */
export function tooltipShift(x: number, width: number): string {
  const edge = 110
  const lean = 12
  if (width > 0 && x < edge) return `translate(-${Math.min(x, lean)}px, -100%)`
  if (width > 0 && width - x < edge) return `translate(calc(-100% + ${Math.min(width - x, lean)}px), -100%)`
  return 'translate(-50%, -100%)'
}

function Tooltip({ x, y, width, children }: { x: number; y: number; width: number; children: ReactNode }) {
  return (
    <div
      role="tooltip"
      className="pointer-events-none absolute z-10 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs whitespace-nowrap text-ink shadow-lg"
      style={{ left: x, top: y - 8, transform: tooltipShift(x, width) }}
    >
      {children}
    </div>
  )
}

/** Path for a column with a 4px rounded top and a square baseline. */
function columnPath(x: number, y: number, w: number, h: number) {
  const r = Math.min(4, w / 2, h)
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`
}

export interface ColumnDatum {
  key: string
  label: string
  value: number
  /** A second series stacked under value, such as imported history. */
  secondary?: number
}

/**
 * A column chart with a hover tooltip on every column. With secondary
 * values it stacks a second series under the first; name both in
 * seriesLabels and show a Legend.
 */
export function ColumnChart(props: {
  data: ColumnDatum[]
  format: (v: number) => string
  axisFormat?: (v: number) => string
  height?: number
  label: string
  color?: string
  secondaryColor?: string
  seriesLabels?: [string, string]
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const height = props.height ?? 220
  const color = props.color ?? SERIES[0]
  const secondaryColor = props.secondaryColor ?? SERIES[1]
  const total = (d: ColumnDatum) => d.value + (d.secondary ?? 0)
  const top = 12
  const bottom = 24
  const left = 48
  const innerW = Math.max(0, width - left - 4)
  const innerH = height - top - bottom
  const max = Math.max(...props.data.map(total), 0)
  const step = niceStep(max || 1, 4)
  const yMax = Math.ceil((max || 1) / step) * step
  const ticks = Array.from({ length: Math.round(yMax / step) + 1 }, (_, i) => i * step)
  const n = props.data.length
  const band = n ? innerW / n : 0
  const barW = Math.max(2, Math.min(24, band - 2))
  // Up to seven dates under the columns, fewer on a narrow chart, so they never touch.
  const labels = Math.max(2, Math.min(7, Math.floor(innerW / 56)))
  const labelEvery = Math.max(1, Math.ceil(n / labels))
  const y = (v: number) => top + innerH - (v / yMax) * innerH
  const axis = props.axisFormat ?? props.format

  return (
    <div ref={ref} className="relative w-full" style={{ height }}>
      {width > 0 && (
        <svg width={width} height={height} role="img" aria-label={props.label} onMouseLeave={() => setHover(null)}>
          {ticks.map((t) => (
            <g key={t}>
              <line
                x1={left}
                x2={width - 4}
                y1={y(t)}
                y2={y(t)}
                style={{ stroke: t === 0 ? AXIS : GRID }}
                strokeWidth={1}
              />
              <text x={left - 8} y={y(t)} dy="0.32em" textAnchor="end" className="fill-muted text-[11px] tabular-nums">
                {axis(t)}
              </text>
            </g>
          ))}
          {props.data.map((d, i) => {
            const x = left + i * band + (band - barW) / 2
            const lower = d.secondary ?? 0
            const hLower = Math.max(0, y(0) - y(lower))
            // The upper series sits on the lower one with a 2px gap.
            const gap = hLower > 0 ? 2 : 0
            const h = Math.max(0, y(lower) - y(total(d)) - gap)
            const opacity = hover === null || hover === i ? 1 : 0.45
            return (
              <g key={d.key}>
                {hLower > 0 &&
                  (h > 0 ? (
                    <rect
                      x={x}
                      y={y(lower)}
                      width={barW}
                      height={hLower}
                      style={{ fill: secondaryColor }}
                      opacity={opacity}
                    />
                  ) : (
                    <path
                      d={columnPath(x, y(lower), barW, hLower)}
                      style={{ fill: secondaryColor }}
                      opacity={opacity}
                    />
                  ))}
                {h > 0 && <path d={columnPath(x, y(total(d)), barW, h)} style={{ fill: color }} opacity={opacity} />}
                <rect
                  x={left + i * band}
                  y={top}
                  width={band}
                  height={innerH}
                  fill="transparent"
                  onMouseEnter={() => setHover(i)}
                  tabIndex={-1}
                  aria-label={`${d.label}: ${props.format(total(d))}`}
                />
                {i % labelEvery === 0 && (
                  <text x={x + barW / 2} y={height - 6} textAnchor="middle" className="fill-muted text-[11px]">
                    {d.label}
                  </text>
                )}
              </g>
            )
          })}
        </svg>
      )}
      {hover !== null && props.data[hover] && (
        <Tooltip x={left + hover * band + band / 2} y={y(total(props.data[hover]))} width={width}>
          <div className="text-muted">{props.data[hover].label}</div>
          {props.seriesLabels && props.data[hover].secondary ? (
            <>
              <SeriesLine color={color} label={props.seriesLabels[0]} value={props.format(props.data[hover].value)} />
              <SeriesLine
                color={secondaryColor}
                label={props.seriesLabels[1]}
                value={props.format(props.data[hover].secondary ?? 0)}
              />
            </>
          ) : (
            <div className="font-semibold tabular-nums">{props.format(props.data[hover].value)}</div>
          )}
        </Tooltip>
      )}
    </div>
  )
}

function SeriesLine(props: { color: string; label: string; value: string }) {
  return (
    <div className="flex items-center gap-1.5">
      <span className="size-2 rounded-sm" style={{ background: props.color }} aria-hidden />
      <span className="text-muted">{props.label}</span>
      <span className="ml-auto pl-3 font-semibold tabular-nums">{props.value}</span>
    </div>
  )
}

/**
 * Horizontal bars for a ranked list; the value is printed at each row's end.
 * Bars scale to the largest value, or to max when given (1 for shares).
 */
export function BarList(props: {
  rows: { key: string; label: ReactNode; value: number; title?: string }[]
  format: (v: number) => string
  color?: string
  max?: number
}) {
  const max = props.max ?? (Math.max(...props.rows.map((r) => r.value), 0) || 1)
  return (
    <ul className="space-y-3">
      {props.rows.map((r) => (
        <li
          key={r.key}
          title={r.title}
          className="grid grid-cols-[minmax(0,9rem)_1fr_auto] items-center gap-3 text-[13px]"
        >
          <span className="truncate text-ink-soft">{r.label}</span>
          <span className="h-2.5 rounded-r bg-transparent">
            <span
              className="block h-full rounded-r"
              style={{ width: `${(r.value / max) * 100}%`, background: props.color ?? SERIES[0], minWidth: 2 }}
            />
          </span>
          <span className="text-right text-xs text-ink tabular-nums">{props.format(r.value)}</span>
        </li>
      ))}
    </ul>
  )
}

export interface Part {
  key: string
  label: string
  value: number
  color: string
}

export function Legend({ items }: { items: { key: string; label: string; color: string }[] }) {
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs text-ink-soft">
      {items.map((it) => (
        <li key={it.key} className="inline-flex items-center gap-1.5">
          <span aria-hidden className="size-2.5 rounded-sm" style={{ background: it.color }} />
          {it.label}
        </li>
      ))}
    </ul>
  )
}

/**
 * Tall segmented bar: one whole split into parts, 28px, a 2px surface gap
 * between parts, the share printed inside parts wide enough to hold it.
 */
export function SegmentedBar(props: { parts: Part[]; label: string; detail: (p: Part, share: number) => string }) {
  const [hover, setHover] = useState<{ i: number; x: number; width: number } | null>(null)
  const total = props.parts.reduce((s, p) => s + p.value, 0) || 1
  const visible = props.parts.filter((p) => p.value > 0)
  return (
    <div className="relative" onMouseLeave={() => setHover(null)}>
      <div className="flex h-7 gap-[2px]" role="img" aria-label={props.label}>
        {visible.map((p, i) => {
          const share = p.value / total
          return (
            <div
              key={p.key}
              className="flex h-full items-center overflow-visible rounded px-1.5 text-[11px] font-medium"
              style={{ flexGrow: share, flexBasis: 0, background: p.color, color: inkOn(p.color) }}
              onMouseEnter={(e) => {
                const parent = e.currentTarget.parentElement!.getBoundingClientRect()
                const rect = e.currentTarget.getBoundingClientRect()
                setHover({ i, x: rect.left - parent.left + rect.width / 2, width: parent.width })
              }}
            >
              {share >= 0.09 ? `${Math.round(share * 100)}%` : null}
            </div>
          )
        })}
      </div>
      {hover && visible[hover.i] && (
        <Tooltip x={hover.x} y={0} width={hover.width}>
          {props.detail(visible[hover.i], visible[hover.i].value / total)}
        </Tooltip>
      )}
    </div>
  )
}
