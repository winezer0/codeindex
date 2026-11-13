import { createContext, useContext, useMemo, useState, type Context, type ReactNode } from 'react'

import { enUS } from './en-US'
import { zhCN } from './zh-CN'

export type Locale = 'zh-CN' | 'en-US'
export type MessageKey = keyof typeof zhCN
export type MessageValues = Record<string, string | number>

const messages = { 'zh-CN': zhCN, 'en-US': enUS } as const
const storageKey = 'codeindexui.locale'

function detectLocale(): Locale {
  if (typeof window !== 'undefined') {
    const saved = window.localStorage.getItem(storageKey)
    if (saved === 'zh-CN' || saved === 'en-US') return saved
    if (window.navigator.language.toLowerCase().startsWith('zh')) return 'zh-CN'
  }
  return 'zh-CN'
}

function interpolate(template: string, values?: MessageValues): string {
  if (!values) return template
  return template.replace(/\{\{(\w+)\}\}/g, (_, key: string) => String(values[key] ?? `{{${key}}}`))
}

export function translate(locale: Locale, key: MessageKey, values?: MessageValues): string {
  return interpolate(messages[locale][key] || messages['en-US'][key] || key, values)
}

function toPascal(value: string): string {
  return value.split(/[_-]/).filter(Boolean).map((part) => part[0].toUpperCase() + part.slice(1)).join('')
}

export function labelKind(locale: Locale, kind: string): string {
  const key = `kind${toPascal(kind)}` as MessageKey
  return key in messages[locale] ? translate(locale, key) : kind || translate(locale, 'unknown')
}

export function labelEdge(locale: Locale, edge: string): string {
  const key = `edge${toPascal(edge)}` as MessageKey
  return key in messages[locale] ? translate(locale, key) : edge || translate(locale, 'unknown')
}

export function labelOrigin(locale: Locale, origin: string): string {
  const key = `origin${toPascal(origin)}` as MessageKey
  return key in messages[locale] ? translate(locale, key) : origin || translate(locale, 'unknown')
}

export function labelSeverity(locale: Locale, severity: string): string {
  const key = severity.toLowerCase() as MessageKey
  return key in messages[locale] ? translate(locale, key) : severity || translate(locale, 'unclassified')
}

type I18nValue = { locale: Locale; setLocale: (locale: Locale) => void; t: (key: MessageKey, values?: MessageValues) => string; labelKind: (kind: string) => string; labelEdge: (edge: string) => string; labelOrigin: (origin: string) => string; labelSeverity: (severity: string) => string }
// Retain context identity when translation or provider modules are replaced by Vite HMR.
const hot = (import.meta as ImportMeta & { hot?: { data: { i18nContext?: Context<I18nValue> } } }).hot
const I18nContext = hot?.data?.i18nContext ?? createContext<I18nValue>({ locale: 'en-US', setLocale: () => undefined, t: (key, values) => translate('en-US', key, values), labelKind: (kind) => labelKind('en-US', kind), labelEdge: (edge) => labelEdge('en-US', edge), labelOrigin: (origin) => labelOrigin('en-US', origin), labelSeverity: (severity) => labelSeverity('en-US', severity) })
if (hot?.data) hot.data.i18nContext = I18nContext

export function I18nProvider({ children, locale: hostLocale }: { children: ReactNode; locale?: Locale }) {
  const [selectedLocale, setLocaleState] = useState<Locale>(detectLocale)
  const locale = hostLocale || selectedLocale
  const setLocale = (next: Locale) => {
    setLocaleState(next)
    window.localStorage.setItem(storageKey, next)
  }
  const value = useMemo<I18nValue>(() => ({ locale, setLocale, t: (key, values) => translate(locale, key, values), labelKind: (kind) => labelKind(locale, kind), labelEdge: (edge) => labelEdge(locale, edge), labelOrigin: (origin) => labelOrigin(locale, origin), labelSeverity: (severity) => labelSeverity(locale, severity) }), [locale])
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nValue {
  return useContext(I18nContext)
}

export { messages, storageKey }
