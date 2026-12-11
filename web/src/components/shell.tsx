import { useQuery } from '@tanstack/react-query'
import type { LucideIcon } from 'lucide-react'
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  Building,
  Building2,
  Check,
  ChevronDown,
  ChevronsUpDown,
  Globe,
  LifeBuoy,
  Link2,
  LogIn,
  LogOut,
  Menu,
  Monitor,
  Moon,
  Sparkles,
  Sun,
  UserPlus,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink, Outlet, useLocation, useNavigate, useSearchParams } from 'react-router'
import modelflareMark from '@/assets/modelflare.svg'
import modelflareMarkDark from '@/assets/modelflare-dark.svg'
import { languages } from '@/i18n'
import { api, useApi, useWrite, ViewerContext } from '@/lib/api'
import { appUrl } from '@/lib/base'
import { setDemo } from '@/lib/demo'
import { SessionContext } from '@/lib/session'
import { framed } from '@/lib/host'
import { useTheme, type Theme } from '@/lib/theme'
import type { PluginManifest, Session, SessionUser } from '@/lib/types'
import { connectorName } from '@/builtin/labels'
import { MePage } from '@/builtin/pages/me'
import { MemberGuide } from '@/builtin/member-guide'
import { SetupGuide } from '@/builtin/setup-guide'
import { plugins } from '@/plugins/registry'
import { navSections } from '@/plugins/types'
import { ConnectDialog } from './connect-dialog'
import { Field, TextInput, WriteError } from './dialog'
import { PoweredBy } from './powered-by'
import { Avatar, Badge, Button, cx, ErrorNote, Loading } from './ui'

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cx('inline-flex items-center gap-2 font-semibold tracking-tight text-ink', className)}>
      <img src={modelflareMark} alt="" className="size-6 dark:hidden" />
      <img src={modelflareMarkDark} alt="" className="hidden size-6 dark:block" />
      Teamflare
    </span>
  )
}

/** Closes a popup menu on a click outside it or Escape. */
function useDismiss(open: boolean, close: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const outside = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) close()
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close()
    }
    document.addEventListener('mousedown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open, close])
  return ref
}

const menuPanel = 'absolute z-50 rounded-xl border border-line bg-surface p-1 shadow-[0_12px_32px_-12px_rgb(0_0_0/0.3)]'

/** English and 简体中文 as menu items, the current one checked. */
function LanguageItems({ onPick }: { onPick: () => void }) {
  const { i18n } = useTranslation()
  return (
    <>
      {languages.map((l) => (
        <button
          key={l.code}
          type="button"
          role="menuitemradio"
          aria-checked={l.code === i18n.language}
          lang={l.code}
          onClick={() => {
            onPick()
            void i18n.changeLanguage(l.code)
          }}
          className={cx(
            'flex h-8 w-full items-center justify-between rounded-lg px-2.5 text-[13px] hover:bg-line-soft',
            l.code === i18n.language ? 'font-medium text-ink' : 'text-ink-soft',
          )}
        >
          {l.label}
          {l.code === i18n.language && <Check className="size-3.5 text-flare" aria-hidden />}
        </button>
      ))}
    </>
  )
}

/**
 * The language menu on the sign-in cards, shaped like Modelflare's: a globe,
 * the current language's code and an arrow. Inside the console the language
 * lives in the account menu instead.
 */
function LanguageSwitch({ align }: { align: 'center' | 'right' }) {
  const { i18n, t } = useTranslation()
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  const ref = useDismiss(open, close)
  // Inside modelflare.dev the language is Modelflare's, set in its header.
  if (framed) return null
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t('shell.changeLanguage')}
        title={t('shell.changeLanguage')}
        onClick={() => setOpen((v) => !v)}
        className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line bg-surface px-2.5 text-xs font-medium text-ink-soft hover:bg-line-soft hover:text-ink"
      >
        <Globe className="size-3.5" aria-hidden />
        <span className="min-w-[1.35rem] text-center">{i18n.language.split('-')[0].toUpperCase()}</span>
        <ChevronDown className="size-3.5 text-muted" aria-hidden />
      </button>
      {open && (
        <div
          role="menu"
          aria-label={t('shell.language')}
          className={cx(
            menuPanel,
            'bottom-full mb-2 w-44',
            align === 'center' ? 'left-1/2 -translate-x-1/2' : 'right-0',
          )}
        >
          <LanguageItems onPick={close} />
        </div>
      )}
    </div>
  )
}

/**
 * Whose eyes the console shows. Signed in, that is the person themselves;
 * in the demo a guest picks the owner or an ordinary member.
 */
interface Viewing {
  asMember: boolean
  person?: SessionUser
}

type DemoView = 'admin' | 'member'
const DEMO_VIEW_KEY = 'teamflare.demoView'
/**
 * Set, per workspace and member, once a member has seen the employee guide.
 * The demo records nothing: every visit opens its guides again.
 */
const memberGuideKey = (workspace: string, member: string) => `teamflare.memberGuideSeen:${workspace}:${member}`

/** Ordinary members only see the pages about themselves. Plugins' pages are marked. */
/**
 * The nav items the viewer sees. Administrators get every built-in page and
 * every plugin that is on; members get their own pages and the plugins
 * shared with them. Plugin items wait for the plugin list, so a member never
 * sees one flash by.
 */
function useNav(asMember: boolean) {
  const installed = useApi<PluginManifest[]>('plugins')
  const state = new Map((installed.data ?? []).map((p) => [p.id, p]))
  return plugins.flatMap((p) => {
    const core = p.id === 'core'
    const s = state.get(p.id)
    if (!core && !(s && (asMember ? s.visible : s.enabled))) return []
    return (p.nav ?? [])
      .filter((item) => !core || !asMember || item.everyone)
      .map((item) => ({ ...item, plugin: !core }))
  })
}

/** The page; a member who opens a page not shared with them gets their own. */
function Page({ asMember }: { asMember: boolean }) {
  const location = useLocation()
  const nav = useNav(true)
  return asMember && !nav.some((i) => location.pathname === i.to) ? <MePage /> : <Outlet />
}

function Sidebar(props: {
  session: Session
  viewing: Viewing
  onView?: (v: DemoView) => void
  onNavigate?: () => void
}) {
  const { session, viewing, onNavigate } = props
  const { t } = useTranslation()
  const items = useNav(viewing.asMember)
  return (
    <nav aria-label={t('shell.navigation')} className="flex h-full flex-col">
      <CompanyHeader session={session} />
      <div className="flex-1 space-y-4 overflow-y-auto px-3 pt-1 pb-4">
        {navSections.map((section) => {
          const sectionItems = items.filter((i) => i.section === section)
          if (sectionItems.length === 0) return null
          return (
            <div key={section}>
              <div className="flex h-7 items-center px-2 text-[11px] font-medium tracking-[0.06em] text-faint uppercase">
                {t(`nav.sections.${section}`)}
              </div>
              <ul className="space-y-0.5">
                {sectionItems.map((item) => (
                  <li key={item.to}>
                    <NavLink
                      to={item.to}
                      end={item.to === '/'}
                      onClick={onNavigate}
                      className={({ isActive }) =>
                        cx(
                          'group flex h-8 items-center gap-2.5 rounded-lg px-2 text-[13px] transition-colors',
                          isActive ? 'bg-flare-soft text-flare-ink' : 'text-ink-soft hover:bg-line-soft hover:text-ink',
                        )
                      }
                    >
                      {({ isActive }) => (
                        <>
                          <item.icon
                            className={cx(
                              'size-4 shrink-0',
                              isActive ? 'text-flare' : 'text-muted group-hover:text-ink-soft',
                            )}
                            aria-hidden
                          />
                          <span className="truncate">{t(item.label)}</span>
                          {item.plugin && (
                            <span
                              className={cx(
                                'ml-auto shrink-0 rounded-[5px] border px-1 text-[10px] leading-4',
                                isActive ? 'border-flare/30 text-flare-ink' : 'border-line text-muted',
                              )}
                            >
                              {t('shell.plugin')}
                            </span>
                          )}
                        </>
                      )}
                    </NavLink>
                  </li>
                ))}
              </ul>
            </div>
          )
        })}
        <SupportLink session={session} onNavigate={onNavigate} />
      </div>
      <AlternateLink session={session} className="mx-5 mb-2 lg:hidden" />
      <PoweredBy className="px-5 pb-2" />
      <AccountMenu session={session} viewing={viewing} onView={props.onView} />
    </nav>
  )
}

/**
 * Everyone, members included, can ask Modelflare for help. The support page
 * opens in this enterprise's workspace on modelflare.dev, so what they send
 * is filed as the enterprise's ticket; only they and Modelflare's support
 * read it. Inside modelflare.dev it replaces this page, anywhere else it
 * opens in a new tab.
 */
function SupportLink({ session, onNavigate }: { session: Session; onNavigate?: () => void }) {
  const { t } = useTranslation()
  if (!session.support_url) return null
  return (
    <div>
      <div className="flex h-7 items-center px-2 text-[11px] font-medium tracking-[0.06em] text-faint uppercase">
        {t('nav.sections.help')}
      </div>
      <ul className="space-y-0.5">
        <li>
          <a
            href={session.support_url}
            target={framed ? '_top' : '_blank'}
            rel={framed ? undefined : 'noopener noreferrer'}
            onClick={onNavigate}
            className="group flex h-8 items-center gap-2.5 rounded-lg px-2 text-[13px] text-ink-soft transition-colors hover:bg-line-soft hover:text-ink"
          >
            <LifeBuoy className="size-4 shrink-0 text-muted group-hover:text-ink-soft" aria-hidden />
            <span className="truncate">{t('nav.support')}</span>
            {!framed && <ArrowUpRight className="ml-auto size-3.5 shrink-0 text-faint" aria-hidden />}
          </a>
        </li>
      </ul>
    </div>
  )
}

/** The company this console belongs to, where a product logo would be. */
function CompanyHeader({ session }: { session: Session }) {
  const { t } = useTranslation()
  const name = session.workspace.name
  return (
    <div className="flex items-center gap-2.5 px-5 pt-5 pb-4">
      <span
        aria-hidden
        className="inline-flex size-8 shrink-0 items-center justify-center rounded-lg bg-ink text-[13px] font-semibold text-surface"
      >
        {Array.from(name.trim())[0]?.toUpperCase() ?? '·'}
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <span className="truncate text-sm font-semibold text-ink">{name}</span>
          {session.workspace.demo && <Badge tone="flare">{t('shell.demo')}</Badge>}
        </div>
        <div className="text-[11px] text-muted">Teamflare</div>
      </div>
    </div>
  )
}

/**
 * Tags the links that send someone to sign up or create an enterprise on
 * Modelflare, so its acquisition report credits Teamflare when they click.
 * Nothing is sent from the console itself.
 */
const FROM_TEAMFLARE = 'utm_source=teamflare&utm_medium=console'

const menuLabel = 'px-2.5 pt-1.5 pb-1 text-[11px] font-medium text-muted'
const menuDivider = <div className="mx-1 my-1 h-px bg-line" />

/** Light, dark or the system's, as three icons in a pill. */
function ThemeSwitch() {
  const { t } = useTranslation()
  const [theme, setTheme] = useTheme()
  const options: { value: Theme; icon: typeof Sun; label: string }[] = [
    { value: 'light', icon: Sun, label: t('shell.themeLight') },
    { value: 'dark', icon: Moon, label: t('shell.themeDark') },
    { value: 'system', icon: Monitor, label: t('shell.themeSystem') },
  ]
  return (
    <div role="radiogroup" aria-label={t('shell.theme')} className="inline-flex rounded-lg border border-line p-0.5">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={theme === o.value}
          aria-label={o.label}
          title={o.label}
          onClick={() => setTheme(o.value)}
          className={cx(
            'inline-flex size-6 items-center justify-center rounded-md',
            theme === o.value ? 'bg-line-soft text-ink' : 'text-muted hover:text-ink',
          )}
        >
          <o.icon className="size-3.5" aria-hidden />
        </button>
      ))}
    </div>
  )
}

/**
 * The bottom of the sidebar, as in most consoles: who you are, opening a
 * menu with, in the demo, whose eyes to look through, then the theme, the
 * language, signing out and, on a connected self-hosted console, the
 * version.
 */
function AccountMenu(props: { session: Session; viewing: Viewing; onView?: (v: DemoView) => void }) {
  const { session, viewing, onView } = props
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  const ref = useDismiss(open, close)
  const user = session.user ?? viewing.person
  const language = languages.find((l) => l.code === i18n.language)?.label ?? i18n.language
  const viewers = session.mode === 'guest' && onView ? (session.viewers ?? []) : []
  // Inside modelflare.dev the theme, the language and signing out are in
  // Modelflare's header, so there is nothing to open: only who you are.
  if (framed) {
    if (!user) return null
    return (
      <div className="border-t border-line p-2">
        <div className="flex w-full items-center gap-2.5 px-2 py-1.5">
          <Avatar name={user.name} />
          <span className="min-w-0 flex-1">
            <span className="block truncate text-[13px] font-medium text-ink">{user.name}</span>
            <span className="block truncate text-[11px] text-muted">{t(`roles.${user.role}`)}</span>
          </span>
        </div>
      </div>
    )
  }
  return (
    <div ref={ref} className="relative border-t border-line p-2">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t('shell.account')}
        onClick={() => setOpen((v) => !v)}
        className={cx(
          'flex w-full items-center gap-2.5 rounded-lg px-2 text-left hover:bg-line-soft',
          user ? 'py-1.5' : 'h-8',
          open && 'bg-line-soft',
        )}
      >
        {user ? (
          <>
            <Avatar name={user.name} />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[13px] font-medium text-ink">{user.name}</span>
              <span className="block truncate text-[11px] text-muted">{t(`roles.${user.role}`)}</span>
            </span>
          </>
        ) : (
          <>
            <Globe className="size-4 shrink-0 text-muted" aria-hidden />
            <span className="min-w-0 flex-1 truncate text-[13px] text-ink-soft">{language}</span>
          </>
        )}
        <ChevronsUpDown className="size-4 shrink-0 text-faint" aria-hidden />
      </button>
      {open && (
        <div role="menu" aria-label={t('shell.account')} className={cx(menuPanel, 'right-2 bottom-full left-2 mb-1')}>
          {viewers.length > 1 && (
            <>
              <div className={menuLabel}>{t('shell.switchView')}</div>
              {viewers.map((v, i) => {
                const current = v.member_id === viewing.person?.member_id
                return (
                  <button
                    key={v.member_id}
                    type="button"
                    role="menuitemradio"
                    aria-checked={current}
                    onClick={() => {
                      close()
                      onView?.(i === 0 ? 'admin' : 'member')
                    }}
                    className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left hover:bg-line-soft"
                  >
                    <Avatar name={v.name} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[13px] font-medium text-ink">
                        {t(i === 0 ? 'guest.adminView' : 'guest.memberView')}
                      </span>
                      <span className="block truncate text-[11px] text-muted">
                        {v.name} · {t(`roles.${v.role}`)}
                      </span>
                    </span>
                    {current && <Check className="size-3.5 shrink-0 text-flare" aria-hidden />}
                  </button>
                )
              })}
              {menuDivider}
            </>
          )}
          <div className="flex items-center justify-between gap-2 py-1 pr-1 pl-2.5">
            <span className="text-[13px] text-ink-soft">{t('shell.theme')}</span>
            <ThemeSwitch />
          </div>
          {menuDivider}
          <div className={menuLabel}>{t('shell.language')}</div>
          <LanguageItems onPick={close} />
          {/* Inside modelflare.dev, Modelflare signs people in and out. */}
          {session.user && !session.embedded && (
            <>
              {menuDivider}
              <button
                type="button"
                role="menuitem"
                onClick={() => void signOut()}
                className="flex h-8 w-full items-center gap-2 rounded-lg px-2.5 text-[13px] text-ink-soft hover:bg-line-soft hover:text-ink"
              >
                <LogOut className="size-3.5" aria-hidden />
                {t('auth.signOut')}
              </button>
            </>
          )}
          {/* Self-hosters upgrade on their own and need the version; in the demo and the hosted console it means nothing. */}
          {!session.hosted && session.mode !== 'guest' && (
            <div className="mx-1 mt-1 border-t border-line px-1.5 pt-1.5 pb-1 text-[11px] text-faint">
              Teamflare v{session.version}
            </div>
          )}
        </div>
      )}
    </div>
  )
}

async function signOut() {
  await api.post('auth/logout').catch(() => undefined)
  window.location.assign(appUrl('/'))
}

/**
 * A connected console asks everyone to sign in: with the company sign-ins
 * the owner connected, or with Modelflare.
 */
function SignIn({ session }: { session: Session }) {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const error = params.get('signin_error') ?? session.notice
  const providers = useQuery({
    queryKey: ['auth-providers'],
    queryFn: () => api.get<{ providers: { type: string; owner_only?: boolean }[] }>('auth/providers'),
  })
  const company = (providers.data?.providers ?? []).filter((p) => p.type !== 'modelflare')
  // With company sign-in required, a Modelflare account admits only the owner.
  const ownerOnly = Boolean(providers.data?.providers.find((p) => p.type === 'modelflare')?.owner_only)
  if (session.hosted && !session.embedded) return <HostedSignIn session={session} error={error} />
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-canvas px-4">
      <div className="w-full max-w-sm rounded-2xl border border-line bg-surface p-7 shadow-[var(--shadow-card)]">
        <Logo />
        <h1 className="mt-6 text-lg font-semibold text-ink">{t('auth.title', { company: session.workspace.name })}</h1>
        <p className="mt-1 text-sm text-muted">{t(ownerOnly ? 'auth.descriptionCompany' : 'auth.description')}</p>
        {error && (
          <p role="alert" className="mt-4 rounded-lg bg-bad-soft p-3 text-sm text-bad">
            {t(`auth.errors.${error}`, { defaultValue: t('auth.errors.generic') })}
          </p>
        )}
        {session.embedded ? (
          <div className="mt-6 space-y-4">
            {error === 'company_only' && session.console_url && (
              <a
                href={session.console_url}
                className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-ink text-sm font-medium text-surface hover:bg-ink-soft"
              >
                <Building className="size-4" aria-hidden />
                {t('auth.goCompany')}
              </a>
            )}
            <HomeLink session={session} />
          </div>
        ) : (
          <div className="mt-6 space-y-2">
            {company.map((p) => (
              <a
                key={p.type}
                href={appUrl(`api/v1/auth/sso/${encodeURIComponent(p.type)}/login`)}
                className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-ink text-sm font-medium text-surface hover:bg-ink-soft"
              >
                <Building className="size-4" aria-hidden />
                {t('auth.signInWith', { provider: connectorName(t, p.type) })}
              </a>
            ))}
            {ownerOnly ? (
              <a
                href={appUrl('api/v1/auth/login')}
                className="block pt-2 text-center text-xs text-muted hover:text-ink hover:underline"
              >
                {t('auth.ownerSignIn')}
              </a>
            ) : (
              <a
                href={appUrl('api/v1/auth/login')}
                className={cx(
                  'inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg text-sm font-medium',
                  company.length > 0
                    ? 'border border-line bg-surface text-ink hover:bg-line-soft'
                    : 'bg-ink text-surface hover:bg-ink-soft',
                )}
              >
                <LogIn className="size-4" aria-hidden />
                {t('auth.signIn')}
              </a>
            )}
          </div>
        )}
        <div className="mt-6 flex justify-center">
          <LanguageSwitch align="center" />
        </div>
      </div>
      <PoweredBy />
    </div>
  )
}

/** One step of "new here?" on the hosted sign-in page. */
function FirstStep(props: { n: number; icon: LucideIcon; title: string; hint: string; href?: string; link?: string }) {
  const Icon = props.icon
  return (
    <li className="flex gap-3.5">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-flare-soft text-flare-ink">
        <Icon className="size-4" aria-hidden />
      </span>
      <div className="min-w-0">
        <div className="text-sm font-medium text-ink">
          <span className="mr-1.5 font-mono text-xs text-faint">{props.n}</span>
          {props.title}
        </div>
        <p className="mt-0.5 text-xs leading-5 text-muted">{props.hint}</p>
        {props.href && (
          <a
            href={props.href}
            className="mt-1.5 inline-flex items-center gap-1 text-xs font-medium text-flare-ink hover:underline"
          >
            {props.link}
            <ArrowRight className="size-3" aria-hidden />
          </a>
        )}
      </div>
    </li>
  )
}

/**
 * Signing in to the console Modelflare hosts for every company. Most people
 * arrive here from the website or the demo without a Modelflare account or an
 * enterprise yet, so the page says how to get both before signing in.
 */
function HostedSignIn({ session, error }: { session: Session; error: string | null | undefined }) {
  const { t } = useTranslation()
  const mf = session.modelflare_url
  // Modelflare's sign-up remembers ?redirect and opens it at the first sign-in.
  const signUp = mf && `${mf}/sign-up?redirect=${encodeURIComponent('/enterprise-partnership')}&${FROM_TEAMFLARE}`
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-canvas px-4 py-10">
      <div className="grid w-full max-w-3xl overflow-hidden rounded-2xl border border-line bg-surface shadow-[var(--shadow-card)] md:grid-cols-[1.05fr_1fr]">
        <div className="flex flex-col p-6 sm:p-8">
          <Logo />
          <h1 className="mt-8 text-xl font-semibold tracking-tight text-ink">{t('auth.hosted.title')}</h1>
          <p className="mt-2 text-sm leading-6 text-muted">{t('auth.hosted.description')}</p>
          {error && (
            <p role="alert" className="mt-4 rounded-lg bg-bad-soft p-3 text-sm text-bad">
              {t(`auth.errors.${error}`, { defaultValue: t('auth.errors.generic') })}
            </p>
          )}
          <a
            href={appUrl('api/v1/auth/login')}
            className="mt-6 inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-ink text-sm font-medium text-surface hover:bg-ink-soft"
          >
            <LogIn className="size-4" aria-hidden />
            {t('auth.signIn')}
          </a>
          {mf && (
            <p className="mt-3 text-center text-xs text-muted">
              {t('auth.hosted.noAccount')}{' '}
              <a href={signUp} className="font-medium text-flare-ink hover:underline">
                {t('auth.hosted.signUp')}
              </a>
            </p>
          )}
          <div className="mt-auto flex items-center justify-between gap-3 pt-8">
            {session.demo_url ? (
              <a
                href={session.demo_url}
                className="inline-flex items-center gap-1 text-xs text-ink-soft hover:text-ink hover:underline"
              >
                {t('auth.hosted.demo')}
                <ArrowRight className="size-3" aria-hidden />
              </a>
            ) : (
              <span />
            )}
            <LanguageSwitch align="right" />
          </div>
        </div>
        <div className="border-t border-line bg-canvas/60 p-6 sm:p-8 md:border-t-0 md:border-l">
          <h2 className="text-sm font-semibold text-ink">{t('auth.hosted.firstTime')}</h2>
          <ol className="mt-5 space-y-5">
            <FirstStep
              n={1}
              icon={UserPlus}
              title={t('auth.hosted.steps.signUp.title')}
              hint={t('auth.hosted.steps.signUp.hint')}
              href={signUp}
              link={t('auth.hosted.steps.signUp.link')}
            />
            <FirstStep
              n={2}
              icon={Building2}
              title={t('auth.hosted.steps.apply.title')}
              hint={t('auth.hosted.steps.apply.hint')}
              href={mf && `${mf}/enterprise-partnership?${FROM_TEAMFLARE}`}
              link={t('auth.hosted.steps.apply.link')}
            />
            <FirstStep
              n={3}
              icon={LogIn}
              title={t('auth.hosted.steps.signIn.title')}
              hint={t('auth.hosted.steps.signIn.hint')}
              href={mf && `${mf}/org`}
              link={t('auth.hosted.steps.signIn.link')}
            />
          </ol>
          <div className="mt-6 rounded-xl border border-line bg-surface p-4">
            <div className="text-xs font-medium text-ink">{t('auth.hosted.memberTitle')}</div>
            <p className="mt-1 text-xs leading-5 text-muted">{t('auth.hosted.memberHint')}</p>
          </div>
        </div>
      </div>
      <PoweredBy />
    </div>
  )
}

/** Back to Modelflare, from the console inside modelflare.dev. */
function HomeLink({ session }: { session: Session }) {
  const { t } = useTranslation()
  if (!session.home_url) return null
  return (
    <a href={session.home_url} className="inline-flex items-center gap-1 text-[13px] text-ink-soft hover:text-ink">
      <ArrowLeft className="size-3.5" aria-hidden />
      {t('shell.backToModelflare')}
    </a>
  )
}

/** Where else the same console can be used: on teamflare.dev, or inside Modelflare. */
function AlternateLink({ session, className }: { session: Session; className?: string }) {
  const { t } = useTranslation()
  if (!session.alternate_url) return null
  return (
    <a
      href={session.alternate_url}
      className={cx('inline-flex items-center gap-1 text-xs text-muted hover:text-ink', className)}
    >
      {t(session.embedded ? 'shell.alsoOnTeamflare' : 'shell.alsoOnModelflare')}
      <ArrowUpRight className="size-3" aria-hidden />
    </a>
  )
}

/**
 * The same console lives in two places: inside modelflare.dev and on
 * teamflare.dev. A thin line says where else it can be used. On a phone,
 * where the top already holds the menu bar (and, inside modelflare.dev,
 * Modelflare's header), the link to the other place is in the menu instead;
 * a way back stays here.
 */
function PlaceBar({ session }: { session: Session }) {
  if (!session.alternate_url && !session.home_url) return null
  return (
    <div className={cx('border-b border-line bg-bar', !session.home_url && 'hidden lg:block')}>
      <div className="mx-auto flex max-w-[1240px] flex-wrap items-center justify-between gap-2 px-4 py-1.5 sm:px-5 lg:px-8">
        <HomeLink session={session} />
        <AlternateLink session={session} className="ml-auto" />
      </div>
    </div>
  )
}

/**
 * Someone signed in to the hosted console who has no enterprise opens one
 * and becomes its owner.
 */
function OpenEnterprise({ session }: { session: Session }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const [prefix, setPrefix] = useState('')
  const open = useWrite((vars: { name: string; key_prefix: string }) => api.post('hosted/open', vars))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    open.mutate(
      { name: name.trim(), key_prefix: prefix.trim().toLowerCase() },
      { onSuccess: () => window.location.assign(appUrl('/')) },
    )
  }
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-canvas px-4">
      <form
        onSubmit={submit}
        className="w-full max-w-md rounded-2xl border border-line bg-surface p-7 shadow-[var(--shadow-card)]"
      >
        <Logo />
        <h1 className="mt-6 text-lg font-semibold text-ink">{t('open.title')}</h1>
        <p className="mt-1 text-sm text-muted">
          {session.user?.name ? t('open.descriptionNamed', { name: session.user.name }) : t('open.description')}
        </p>
        <div className="mt-5 space-y-4">
          <Field label={t('open.name')}>
            {(id) => (
              <TextInput
                id={id}
                required
                minLength={2}
                maxLength={128}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            )}
          </Field>
          <Field label={t('open.keyPrefix')} hint={t('open.keyPrefixHint')}>
            {(id) => (
              <TextInput
                id={id}
                required
                pattern="[a-zA-Z][a-zA-Z0-9]{1,15}"
                value={prefix}
                onChange={(e) => setPrefix(e.target.value)}
                className="font-mono"
              />
            )}
          </Field>
          <WriteError error={open.error} />
          <Button type="submit" variant="primary" disabled={open.isPending} className="w-full justify-center">
            {t('open.submit')}
          </Button>
        </div>
        <div className="mt-6 flex items-center justify-between">
          {session.embedded ? <HomeLink session={session} /> : <span />}
          <LanguageSwitch align="right" />
        </div>
      </form>
      <PoweredBy />
    </div>
  )
}

function GuestBanner({ session, onConnect }: { session: Session; onConnect: () => void }) {
  const { t } = useTranslation()
  const action = session.start_url ? (
    <div className="flex flex-wrap items-center gap-2">
      <a
        href={session.start_url}
        className="inline-flex h-8 items-center rounded-lg border border-flare/25 bg-surface px-3 text-[13px] font-medium text-flare-ink hover:bg-flare-soft"
      >
        {t('guest.start')}
      </a>
      {session.modelflare_url && (
        <a
          href={`${session.modelflare_url}/enterprise-partnership?${FROM_TEAMFLARE}`}
          className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-flare px-3 text-[13px] font-medium text-flare-fg hover:brightness-95"
        >
          {t('guest.apply')}
          <ArrowUpRight className="size-3.5" aria-hidden />
        </a>
      )}
    </div>
  ) : session.can_connect ? (
    <Button variant="flare" icon={Link2} onClick={onConnect}>
      {t('guest.connect')}
    </Button>
  ) : (
    <a
      href="https://github.com/modelflare-ai/teamflare"
      target="_blank"
      rel="noreferrer"
      className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-flare px-3 text-[13px] font-medium text-flare-fg hover:brightness-95"
    >
      {t('guest.selfHost')}
      <ArrowUpRight className="size-3.5" aria-hidden />
    </a>
  )
  return (
    <div className="border-b border-flare/15 bg-flare-soft">
      <div className="mx-auto flex max-w-[1240px] flex-wrap items-center justify-between gap-3 px-5 py-2.5 lg:px-8">
        <p className="flex items-center gap-2 text-[13px] text-flare-ink">
          <Sparkles className="size-4 shrink-0" aria-hidden />
          {t('guest.banner', { company: session.workspace.name })}
        </p>
        {action}
      </div>
    </div>
  )
}

export function Shell() {
  const { t, i18n } = useTranslation()
  const location = useLocation()
  const [menuOpen, setMenuOpen] = useState(false)
  const [connectOpen, setConnectOpen] = useState(false)
  // The first-run guide opens by itself until someone finishes or skips it;
  // in the demo, on every visit, and closing it lasts until the page reloads.
  const [guideClosed, setGuideClosed] = useState(false)
  // The employee guide opens once per member and browser; in the demo, on
  // every visit.
  const [memberGuideClosed, setMemberGuideClosed] = useState(false)
  const navigate = useNavigate()
  const [demoView, setDemoView] = useState<DemoView>(() =>
    sessionStorage.getItem(DEMO_VIEW_KEY) === 'member' ? 'member' : 'admin',
  )
  const session = useQuery({
    queryKey: ['session', i18n.language],
    queryFn: () => api.get<Session>('session'),
  })

  if (session.isLoading) return <Loading rows={6} />
  if (!session.data) {
    return (
      <div className="mx-auto max-w-lg p-10">
        <ErrorNote error={session.error} />
      </div>
    )
  }
  const s = session.data
  if (s.mode === 'signin') return <SignIn session={s} />
  if (s.mode === 'open') return <OpenEnterprise session={s} />
  const guest = s.mode === 'guest'
  const viewing: Viewing = {
    asMember: s.mode === 'member' || (guest && demoView === 'member'),
    person: guest ? s.viewers?.[demoView === 'member' ? 1 : 0] : undefined,
  }
  // A guest's changes to the settings stay in the page (lib/demo).
  setDemo(guest)
  const memberID = s.user?.member_id ?? viewing.person?.member_id ?? ''
  const memberGuide = memberGuideKey(s.workspace.id, memberID)
  const switchView = (v: DemoView) => {
    setDemoView(v)
    sessionStorage.setItem(DEMO_VIEW_KEY, v)
    void navigate(v === 'member' ? '/me' : '/')
  }
  return (
    <SessionContext.Provider value={s}>
      <ViewerContext.Provider value={viewing.person?.member_id}>
        <div className="min-h-screen lg:grid lg:grid-cols-[248px_minmax(0,1fr)]">
          <aside className="hidden border-r border-nav-line bg-nav lg:sticky lg:top-0 lg:block lg:h-screen">
            <Sidebar session={s} viewing={viewing} onView={switchView} />
          </aside>
          {menuOpen && (
            <div className="fixed inset-0 z-40 lg:hidden">
              <button
                type="button"
                aria-label={t('common.close')}
                className="absolute inset-0 bg-black/40"
                onClick={() => setMenuOpen(false)}
              />
              <aside className="absolute inset-y-0 left-0 w-[264px] bg-nav shadow-xl">
                <Sidebar session={s} viewing={viewing} onView={switchView} onNavigate={() => setMenuOpen(false)} />
              </aside>
            </div>
          )}
          <div className="min-w-0">
            <div className="flex items-center justify-between border-b border-line bg-bar px-4 py-2.5 lg:hidden">
              <Logo />
              <Button
                variant="ghost"
                icon={menuOpen ? X : Menu}
                aria-label={t('shell.menu')}
                onClick={() => setMenuOpen((v) => !v)}
              />
            </div>
            {guest ? <GuestBanner session={s} onConnect={() => setConnectOpen(true)} /> : <PlaceBar session={s} />}
            <main key={location.pathname} className="mx-auto max-w-[1240px] px-4 py-6 sm:px-5 lg:px-8 lg:py-8">
              <Page asMember={viewing.asMember} />
            </main>
          </div>
        </div>
        <ConnectDialog open={connectOpen} onClose={() => setConnectOpen(false)} />
        {((s.mode === 'admin' && s.setup_pending) || (guest && !viewing.asMember)) && !guideClosed && (
          <SetupGuide onClose={() => setGuideClosed(true)} />
        )}
        {viewing.asMember &&
          memberID &&
          (guest || localStorage.getItem(memberGuide) === null) &&
          !memberGuideClosed && (
            <MemberGuide
              onClose={() => {
                setMemberGuideClosed(true)
                if (!guest) localStorage.setItem(memberGuide, '1')
              }}
            />
          )}
      </ViewerContext.Provider>
    </SessionContext.Provider>
  )
}
