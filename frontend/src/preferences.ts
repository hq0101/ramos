import type {KeyPolicy} from './desktopKeys'
export interface Preferences {
  version: number
  theme: 'dark' | 'light' | 'system'
  language: 'system' | 'zh-CN' | 'zh-TW' | 'en'
  fontFamily: 'system' | 'cascadia' | 'consolas' | 'jetbrains' | 'menlo' | 'dejavu'
  fontSize: number
  lineHeight: number
  scrollback: number
  cursorStyle: 'block' | 'bar' | 'underline'
  cursorBlink: boolean
  rightClickPaste: boolean
  copyOnSelect: boolean
  confirmMultilinePaste: boolean
  urlLinks: boolean
  desktopKeys: KeyPolicy
  desktopResolution: 'window' | 'screen' | 'session'
  vncAutoClipboard: boolean
  rdpAutoClipboard: boolean
  vncCompression: number
  vncQuality: number
  vncLocalCursor: boolean
}
export interface PreferenceSnapshot { revision: number; values: Preferences }
export const defaultPreferences = (): Preferences => ({version:1,theme:'dark',language:'system',fontFamily:'cascadia',fontSize:13,lineHeight:1.35,scrollback:5000,cursorStyle:'block',cursorBlink:true,rightClickPaste:false,copyOnSelect:false,confirmMultilinePaste:true,urlLinks:true,desktopKeys:'fullscreen',desktopResolution:'session',vncAutoClipboard:true,rdpAutoClipboard:true,vncCompression:2,vncQuality:8,vncLocalCursor:true})
export const fontOptions = [
  {label:'preferences.font.system',value:'system'}, {label:'preferences.font.cascadia',value:'cascadia'},
  {label:'preferences.font.consolas',value:'consolas'}, {label:'preferences.font.jetbrains',value:'jetbrains'},
  {label:'preferences.font.menlo',value:'menlo'}, {label:'preferences.font.dejavu',value:'dejavu'}
]
const fonts: Record<Preferences['fontFamily'],string> = {
  system:'ui-monospace, SFMono-Regular, Consolas, "Liberation Mono", monospace',
  cascadia:'"Cascadia Code", Consolas, monospace', consolas:'Consolas, "Liberation Mono", monospace',
  jetbrains:'"JetBrains Mono", Consolas, monospace', menlo:'Menlo, Monaco, monospace',
  dejavu:'"DejaVu Sans Mono", "Liberation Mono", monospace'
}
// Returns i18n keys; the rendering layer translates them so this module stays
// dependency-free for the unit tests.
export function preferenceError(v: Preferences): string {
  if(v.version!==1) return 'preferences.errors.version'
  if(!['dark','light','system'].includes(v.theme))return 'preferences.errors.theme'
  if(!['system','zh-CN','zh-TW','en'].includes(v.language))return 'preferences.errors.language'
  if(!Object.hasOwn(fonts,v.fontFamily))return 'preferences.errors.font'
  if(!Number.isInteger(v.fontSize)||v.fontSize<10||v.fontSize>28)return 'preferences.errors.fontSize'
  if(!Number.isFinite(v.lineHeight)||v.lineHeight<1||v.lineHeight>2)return 'preferences.errors.lineHeight'
  if(!Number.isInteger(v.scrollback)||v.scrollback<500||v.scrollback>50000)return 'preferences.errors.scrollback'
  if(!['block','bar','underline'].includes(v.cursorStyle))return 'preferences.errors.cursorStyle'
  if([v.cursorBlink,v.rightClickPaste,v.copyOnSelect,v.confirmMultilinePaste,v.urlLinks].some(value=>typeof value!=='boolean'))return 'preferences.errors.interaction'
 if(!['local','remote','fullscreen'].includes(v.desktopKeys))return 'preferences.errors.desktopKeys'
 if(!['window','screen','session'].includes(v.desktopResolution))return 'preferences.errors.desktopResolution'
 if(typeof v.vncAutoClipboard!=='boolean'||typeof v.rdpAutoClipboard!=='boolean'||typeof v.vncLocalCursor!=='boolean')return 'preferences.errors.interaction'
 if(!Number.isInteger(v.vncCompression)||v.vncCompression<0||v.vncCompression>9)return 'preferences.errors.vncCompression'
 if(!Number.isInteger(v.vncQuality)||v.vncQuality<0||v.vncQuality>9)return 'preferences.errors.vncQuality'
  return ''
}
export const fontFamily = (v:Preferences) => fonts[v.fontFamily]
export const terminalFontSize = (v:Preferences,offset=0) => Math.min(28,Math.max(10,v.fontSize+offset))
// Scrollback is deliberately excluded: changing it live can discard existing output.
export const terminalAppearance = (v:Preferences,offset=0) => ({fontFamily:fontFamily(v),fontSize:terminalFontSize(v,offset),lineHeight:v.lineHeight,cursorStyle:v.cursorStyle,cursorBlink:v.cursorBlink})
export function legacyPreferences(storage: {getItem(key:string):string|null;setItem?(key:string,value:string):void;removeItem?(key:string):void}): Partial<Preferences> {
  const result:Partial<Preferences>={}
  const read=(key:string)=>{
    const current=storage.getItem('ramos.'+key)
    if(current!=null)return current
    const legacy=storage.getItem('xterm-deck.'+key)
    if(legacy==null)return null
    storage.setItem?.('ramos.'+key,legacy)
    storage.removeItem?.('xterm-deck.'+key)
    return legacy
  }
  const theme=read('theme'),paste=read('right-paste')
  if(theme==='dark'||theme==='light')result.theme=theme
  if(paste==='true'||paste==='false')result.rightClickPaste=paste==='true'
  return result
}

// Per-session terminal overrides win over global preferences; undefined inherits.
export function effectiveTerminalSettings(global: Preferences, term?: {fontSize?:number;fontFamily?:string;lineHeight?:number;cursorStyle?:string;cursorBlink?:boolean;scrollback?:number}): Preferences {
 if(!term)return global
 return {...global,
  fontSize:term.fontSize??global.fontSize,
  fontFamily:(term.fontFamily||global.fontFamily) as Preferences['fontFamily'],
  lineHeight:term.lineHeight??global.lineHeight,
  cursorStyle:(term.cursorStyle||global.cursorStyle) as Preferences['cursorStyle'],
  cursorBlink:term.cursorBlink??global.cursorBlink,
  scrollback:term.scrollback??global.scrollback}
}
