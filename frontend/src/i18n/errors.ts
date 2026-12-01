// Pure helper so tests can load it without the i18n instance. Backend errors
// arrive as "code: english detail" (see internal/apperror); known codes are
// translated, everything else passes through unchanged for diagnosis.
type Translate=(key:string,named?:Record<string,unknown>)=>string
type Exists=(key:string)=>boolean

export function errorText(raw:unknown):string {
  return String(raw??'').replace(/^(?:Error:\s*)+/,'').replace(/^RuntimeError:\s*/,'').trim()
}

export function localizedError(raw:unknown,t:Translate,te:Exists):string {
  const text=errorText(raw)
  const coded=/^([a-z][a-z0-9_]*):\s*([\s\S]*)$/.exec(text)
  if(coded&&te('errors.'+coded[1]!))return t('errors.'+coded[1]!,{detail:coded[2]})
  if(te(text))return t(text)
  return text
}