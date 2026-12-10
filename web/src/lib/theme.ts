import { useEffect, useState } from 'react'

export type Theme = 'light' | 'dark' | 'system'

/** Also read by the inline script in index.html, which applies it before the first paint. */
const KEY = 'teamflare.theme'
const media = window.matchMedia('(prefers-color-scheme: dark)')

function stored(): Theme {
  const v = localStorage.getItem(KEY)
  return v === 'light' || v === 'dark' ? v : 'system'
}

function apply(theme: Theme) {
  applyDark(theme === 'dark' || (theme === 'system' && media.matches))
}

/** Light or dark as decided; inside modelflare.dev, Modelflare decides (lib/host.ts). */
export function applyDark(dark: boolean) {
  document.documentElement.classList.toggle('dark', dark)
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#17181c' : '#ffffff')
}

/** Light, dark or the system's; remembered on this device. */
export function useTheme(): [Theme, (t: Theme) => void] {
  const [theme, setTheme] = useState(stored)
  useEffect(() => {
    apply(theme)
    if (theme !== 'system') return
    const follow = () => apply('system')
    media.addEventListener('change', follow)
    return () => media.removeEventListener('change', follow)
  }, [theme])
  const choose = (t: Theme) => {
    if (t === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, t)
    setTheme(t)
  }
  return [theme, choose]
}
