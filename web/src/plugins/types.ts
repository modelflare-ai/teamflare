import type { LucideIcon } from 'lucide-react'
import type { RouteObject } from 'react-router'

/** Sidebar sections, in display order. */
export const navSections = ['me', 'workspace', 'usage', 'insights', 'security', 'settings'] as const
export type NavSection = (typeof navSections)[number]

export interface NavItem {
  to: string
  /** i18n key of the label. */
  label: string
  icon: LucideIcon
  section: NavSection
  /** Shown to every signed-in member, not only owners and admins. */
  everyone?: boolean
}

/**
 * The web half of a plugin. Built-in features use the same shape.
 * Translations in `locales` are mounted under `plugins.<id>.`.
 */
export interface WebPlugin {
  id: string
  nav?: NavItem[]
  routes: RouteObject[]
  locales?: Partial<Record<'en' | 'zh-CN', Record<string, unknown>>>
}
