import {
  BarChart3,
  Building2,
  CreditCard,
  FileClock,
  Images,
  KeyRound,
  LayoutDashboard,
  Plug,
  Puzzle,
  ScrollText,
  Settings,
  ShieldCheck,
  UserRound,
  Users,
} from 'lucide-react'
import type { WebPlugin } from '@/plugins/types'
import { AuditPage } from './pages/audit'
import { BillingPage } from './pages/billing'
import { CreationsPage } from './pages/creations'
import { DepartmentsPage } from './pages/departments'
import { IntegrationsPage } from './pages/integrations'
import { KeysPage } from './pages/keys'
import { LogsPage } from './pages/logs'
import { MePage } from './pages/me'
import { MemberPage } from './pages/member'
import { MembersPage } from './pages/members'
import { OverviewPage } from './pages/overview'
import { PluginsPage } from './pages/plugins'
import { RedactionPage } from './pages/redaction'
import { SettingsPage } from './pages/settings'
import { UsagePage } from './pages/usage'
import { UsageImportPage } from './pages/usage-import'

/** The built-in pages, registered through the same plugin interface. */
export const corePlugin: WebPlugin = {
  id: 'core',
  nav: [
    { to: '/me', label: 'nav.me', icon: UserRound, section: 'me', everyone: true },
    { to: '/', label: 'nav.overview', icon: LayoutDashboard, section: 'workspace' },
    { to: '/members', label: 'nav.members', icon: Users, section: 'workspace' },
    { to: '/departments', label: 'nav.departments', icon: Building2, section: 'workspace' },
    { to: '/keys', label: 'nav.keys', icon: KeyRound, section: 'workspace' },
    { to: '/creations', label: 'nav.creations', icon: Images, section: 'workspace' },
    { to: '/usage', label: 'nav.usage', icon: BarChart3, section: 'usage' },
    { to: '/logs', label: 'nav.logs', icon: ScrollText, section: 'usage' },
    { to: '/redaction', label: 'nav.redaction', icon: ShieldCheck, section: 'security' },
    { to: '/audit', label: 'nav.audit', icon: FileClock, section: 'security' },
    { to: '/billing', label: 'nav.billing', icon: CreditCard, section: 'settings' },
    { to: '/integrations', label: 'nav.integrations', icon: Plug, section: 'settings' },
    { to: '/plugins', label: 'nav.plugins', icon: Puzzle, section: 'settings' },
    { to: '/settings', label: 'nav.settings', icon: Settings, section: 'settings' },
  ],
  routes: [
    { index: true, element: <OverviewPage /> },
    { path: 'me', element: <MePage /> },
    { path: 'members', element: <MembersPage /> },
    { path: 'members/:id', element: <MemberPage /> },
    { path: 'departments', element: <DepartmentsPage /> },
    { path: 'keys', element: <KeysPage /> },
    { path: 'creations', element: <CreationsPage /> },
    { path: 'usage', element: <UsagePage /> },
    { path: 'usage/import', element: <UsageImportPage /> },
    { path: 'logs', element: <LogsPage /> },
    { path: 'redaction', element: <RedactionPage /> },
    { path: 'audit', element: <AuditPage /> },
    { path: 'billing', element: <BillingPage /> },
    { path: 'integrations', element: <IntegrationsPage /> },
    { path: 'plugins', element: <PluginsPage /> },
    { path: 'settings', element: <SettingsPage /> },
  ],
}
