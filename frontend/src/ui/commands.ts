export type TerminalCommand = 'copy' | 'paste' | 'select-all' | 'find' | 'zoom-in' | 'zoom-out' | 'zoom-reset' | 'clear' | 'compose' | 'log'
export interface TerminalHandle { perform: (command: TerminalCommand) => void | Promise<void> }
export type CloseScope = 'current' | 'others' | 'right' | 'all' | 'ended'
export function closeTargets(tabs: string[], target: string | null, scope: CloseScope, running: (id: string) => boolean): string[] {
  if (scope === 'all') return [...tabs]
  if (scope === 'ended') return tabs.filter(id => !running(id))
  const index = target ? tabs.indexOf(target) : -1
  if (index < 0) return []
  if (scope === 'others') return tabs.filter(id => id !== target)
  if (scope === 'right') return tabs.slice(index + 1)
  return [target!]
}
export function multilinePaste(text: string): boolean {
  return /[\r\n]/.test(text)
}
