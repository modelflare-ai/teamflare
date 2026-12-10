import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { framed } from '@/lib/framed'
import en from './locales/en.json'
import zh from './locales/zh-CN.json'

export const languages = [
  { code: 'en', label: 'English' },
  { code: 'zh-CN', label: '简体中文' },
] as const

export type Lang = (typeof languages)[number]['code']

const STORAGE_KEY = 'teamflare.lang'
/** Modelflare's own choice, kept by its language detector on the same site. */
const MODELFLARE_KEY = 'i18nextLng'

/** The console's language for any language code: Chinese ones read Chinese, the rest English. */
export function languageFor(code: string): Lang {
  return code.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en'
}

function initialLanguage(): Lang {
  if (framed) return languageFor(window.localStorage.getItem(MODELFLARE_KEY) ?? window.navigator.language)
  const fromUrl = new URLSearchParams(window.location.search).get('lang')
  return languageFor(fromUrl ?? window.localStorage.getItem(STORAGE_KEY) ?? window.navigator.language)
}

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en }, 'zh-CN': { translation: zh } },
  lng: initialLanguage(),
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
  returnNull: false,
})

document.documentElement.lang = i18n.language
i18n.on('languageChanged', (lng) => {
  // In the frame the language is Modelflare's, not a choice of its own.
  if (!framed) window.localStorage.setItem(STORAGE_KEY, lng)
  document.documentElement.lang = lng
})

export default i18n
