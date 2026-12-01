import {createI18n} from 'vue-i18n'
import zhCN from './locales/zh-CN'
import zhTW from './locales/zh-TW'
import en from './locales/en'

export type Locale = 'zh-CN' | 'zh-TW' | 'en'
export const localeOptions: {label:string;value:Locale}[] = [
  {label:'简体中文',value:'zh-CN'},
  {label:'繁體中文',value:'zh-TW'},
  {label:'English',value:'en'},
]

export function systemLocale(): Locale {
  const lang=(typeof navigator!=='undefined'&&navigator.language||'en').toLowerCase()
  if(lang.startsWith('zh'))return /tw|hk|mo|hant/.test(lang)?'zh-TW':'zh-CN'
  return 'en'
}

export function resolveLocale(language:string): Locale {
  return language==='zh-CN'||language==='zh-TW'||language==='en'?language:systemLocale()
}

export const i18n=createI18n({legacy:false,locale:resolveLocale('system'),fallbackLocale:'en',messages:{'zh-CN':zhCN,'zh-TW':zhTW,en}})