import { computed, shallowRef } from 'vue'
import { createI18n } from 'vue-i18n'

export type Locale = 'zh-CN' | 'en-US'
export const browserLocale: Locale = /^zh(?:-|$)/i.test(navigator.languages?.[0] || navigator.language) ? 'zh-CN' : 'en-US'

interface Dictionary { [key: string]: string | Dictionary }
const files = import.meta.glob<Dictionary>('./locales/*/*.json', { eager: true, import: 'default' })
function messages(lang: Locale) {
  const entries = Object.entries(files).filter(([path]) => path.startsWith(`./locales/${lang}/`))
  return Object.fromEntries(entries.map(([path, resource]) => [path.split('/').pop()!.slice(0, -5), resource]))
}

const plurals = new Intl.PluralRules('en-US')
export const i18n = createI18n({
  legacy: false,
  locale: browserLocale,
  fallbackLocale: ['en-US', 'zh-CN'],
  messages: { 'zh-CN': messages('zh-CN'), 'en-US': messages('en-US') },
  pluralRules: { 'en-US': n => plurals.select(n) === 'one' ? 0 : 1 },
  missingWarn: import.meta.env.DEV,
  fallbackWarn: import.meta.env.DEV,
})
export const { t, locale } = i18n.global

// Translate active notices again on a language change without repeating the request or action.
export type Notice = string | (() => string)
export function useNotice() {
  const content = shallowRef<Notice>('')
  return computed<string, Notice>({
    get: () => typeof content.value === 'function' ? content.value() : content.value,
    set: value => { content.value = value },
  })
}
