import { ArrowDown, ArrowUp, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Field, inputClass } from '@/components/dialog'
import { Badge, Button, Segmented } from '@/components/ui'
import { useApi } from '@/lib/api'
import { useFormat } from '@/lib/format'
import type { ApiKey, Group, KeyRouteBody, Model, RoutingStrategy } from '@/lib/types'
import { ChannelTag } from './channels'

export const STRATEGIES: RoutingStrategy[] = ['balanced', 'stable', 'low_cost']

/** The routes keys may use; self for a member choosing for their own keys. */
export function useGroups(enabled: boolean, self?: boolean) {
  return useApi<Group[]>(self ? 'me/groups' : 'groups', undefined, enabled)
}

/** A route's price against the list price, such as "0.06× list price". */
export function useRatioText() {
  const { t } = useTranslation()
  return (g: Group) =>
    g.model_ratio_only ? t('routes.perModel') : t('routes.ratio', { ratio: Number(g.ratio.toFixed(4)).toString() })
}

/**
 * Form state for a key's route: a smart key (a strategy) or a regular key
 * on a route with fallbacks in order. A new key starts smart, balanced.
 */
export function useKeyRoute(groups: Group[], k?: ApiKey) {
  const initial = {
    smart: k ? k.routing_strategy !== '' : true,
    strategy: (k?.routing_strategy || 'balanced') as RoutingStrategy,
    group: k && k.routing_strategy === '' ? k.group : '',
    fallbacks: k?.fallback_groups ?? [],
  }
  const [smart, setSmart] = useState(initial.smart)
  const [strategy, setStrategy] = useState<RoutingStrategy>(initial.strategy)
  const [group, setGroup] = useState(initial.group)
  const [fallbacks, setFallbacks] = useState<string[]>(initial.fallbacks)
  // Until one is chosen, a regular key takes the platform's default route.
  const chosen = group || groups.find((g) => g.default && g.unlocked)?.id || ''
  const primary = groups.find((g) => g.id === chosen)
  const needsFallback = !smart && Boolean(primary?.fallback_required) && fallbacks.length === 0
  const changed =
    smart !== initial.smart ||
    (smart
      ? strategy !== initial.strategy
      : chosen !== initial.group || fallbacks.join('\n') !== initial.fallbacks.join('\n'))
  /** What to send: the whole route for a new key, or nothing unchanged. */
  const body = (creating: boolean): Partial<KeyRouteBody> => {
    if (!creating && !changed) return {}
    if (smart) return { routing_strategy: strategy, fallback_groups: [] }
    return { routing_strategy: '', group: chosen, fallback_groups: fallbacks }
  }
  /** The routes the key sends requests through, for the model list. */
  const routes = smart ? [] : [chosen, ...fallbacks].filter(Boolean)
  return {
    smart,
    setSmart,
    strategy,
    setStrategy,
    group: chosen,
    setGroup: (id: string) => {
      setGroup(id)
      setFallbacks((list) => list.filter((f) => f !== id))
    },
    fallbacks,
    setFallbacks,
    routes,
    invalid: !smart && (!chosen || needsFallback),
    needsFallback,
    body,
  }
}

type KeyRouteState = ReturnType<typeof useKeyRoute>

/**
 * The models a key on these routes can call: those the routes carry, or
 * every model for a smart key or when the source does not say.
 */
export function modelsOnRoutes(models: Model[], routes: string[]): string[] {
  if (routes.length === 0) return models.map((m) => m.id)
  return models.filter((m) => m.groups === null || m.groups.some((g) => routes.includes(g))).map((m) => m.id)
}

/** Choose how a key routes its requests: smart, or a route and fallbacks. */
export function RouteFields(props: { state: KeyRouteState; groups: Group[] }) {
  const { t } = useTranslation()
  const f = useFormat()
  const ratio = useRatioText()
  const s = props.state
  const byId = new Map(props.groups.map((g) => [g.id, g]))
  const primary = byId.get(s.group)
  const option = (g: Group) =>
    g.unlocked
      ? `${g.label} · ${ratio(g)}`
      : `${g.label} · ${g.unlock_topup_usd ? t('routes.lockedTopup', { amount: f.usd0(g.unlock_topup_usd) }) : t('routes.locked')}`
  const spare = props.groups.filter((g) => g.unlocked && g.id !== s.group && !s.fallbacks.includes(g.id))
  const move = (i: number, by: number) => {
    const next = [...s.fallbacks]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    s.setFallbacks(next)
  }
  return (
    <div className="space-y-3 rounded-lg border border-line p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium text-ink-soft">{t('routes.title')}</span>
        <Segmented
          label={t('routes.title')}
          value={s.smart ? 'smart' : 'route'}
          onChange={(v) => s.setSmart(v === 'smart')}
          options={[
            { value: 'smart', label: t('routes.smart') },
            { value: 'route', label: t('routes.fixed') },
          ]}
        />
      </div>
      {s.smart ? (
        <>
          <Field label={t('routes.strategy')} hint={t('routes.smartHint')}>
            {(id) => (
              <select
                id={id}
                value={s.strategy}
                onChange={(e) => s.setStrategy(e.target.value as RoutingStrategy)}
                className={inputClass}
              >
                {STRATEGIES.map((v) => (
                  <option key={v} value={v}>
                    {t(`routes.strategies.${v}`)}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <p className="text-xs text-muted">{t(`routes.strategyHints.${s.strategy}`)}</p>
        </>
      ) : (
        <>
          <Field label={t('routes.group')} hint={primary?.description || t('routes.groupHint')}>
            {(id) => (
              <select id={id} value={s.group} onChange={(e) => s.setGroup(e.target.value)} className={inputClass}>
                {!s.group && <option value="">{t('routes.chooseGroup')}</option>}
                {props.groups.map((g) => (
                  <option key={g.id} value={g.id} disabled={!g.unlocked}>
                    {option(g)}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-3">
              <span className="text-xs font-medium text-ink-soft">{t('routes.fallbacks')}</span>
              {primary?.fallback_required && <Badge tone="warn">{t('routes.fallbackRequired')}</Badge>}
            </div>
            <p className="text-xs text-muted">{t('routes.fallbacksHint')}</p>
            {s.fallbacks.map((id, i) => {
              const g = byId.get(id)
              return (
                <div key={id} className="flex items-center gap-2 rounded-md bg-canvas px-2 py-1 text-xs">
                  <span className="w-4 text-muted tabular-nums">{i + 1}</span>
                  <span className="min-w-0 flex-1 truncate">{g ? `${g.label} · ${ratio(g)}` : id}</span>
                  <Button
                    variant="ghost"
                    icon={ArrowUp}
                    aria-label={t('routes.moveUp')}
                    disabled={i === 0}
                    onClick={() => move(i, -1)}
                  />
                  <Button
                    variant="ghost"
                    icon={ArrowDown}
                    aria-label={t('routes.moveDown')}
                    disabled={i === s.fallbacks.length - 1}
                    onClick={() => move(i, 1)}
                  />
                  <Button
                    variant="ghost"
                    icon={X}
                    aria-label={t('routes.removeFallback')}
                    onClick={() => s.setFallbacks(s.fallbacks.filter((x) => x !== id))}
                  />
                </div>
              )
            })}
            {spare.length > 0 && (
              <select
                aria-label={t('routes.addFallback')}
                value=""
                onChange={(e) => e.target.value && s.setFallbacks([...s.fallbacks, e.target.value])}
                className={inputClass}
              >
                <option value="">{t('routes.addFallback')}</option>
                {spare.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.label} · {ratio(g)}
                  </option>
                ))}
              </select>
            )}
            {s.needsFallback && <p className="text-xs text-bad">{t('routes.needsFallback')}</p>}
          </div>
        </>
      )}
    </div>
  )
}

/** A key's route, short: "Smart · Balanced" or the route and its fallbacks. */
export function RouteLabel({ k, groups }: { k: ApiKey; groups: Group[] | undefined }) {
  const { t } = useTranslation()
  if (k.channel) {
    return (
      <span className="flex items-center gap-1.5 whitespace-nowrap">
        <ChannelTag k={k} />
        <span>{k.group_label || t('channels.defaultGroup')}</span>
      </span>
    )
  }
  if (k.routing_strategy) {
    return (
      <span className="whitespace-nowrap">
        {t('routes.smartShort', { strategy: t(`routes.strategies.${k.routing_strategy}`) })}
      </span>
    )
  }
  const label = (id: string) => groups?.find((g) => g.id === id)?.label ?? id
  return (
    <span className="whitespace-nowrap" title={[k.group, ...k.fallback_groups].map(label).join(' → ')}>
      {k.group ? label(k.group) : '—'}
      {k.fallback_groups.length > 0 && (
        <span className="text-faint"> {t('routes.plusFallbacks', { count: k.fallback_groups.length })}</span>
      )}
    </span>
  )
}
