// Pre-rename installs persisted UI state under xterm-deck.*. Reads migrate the
// value into ramos.* once and drop the old key; writes only ever use ramos.*.
const OLD = 'xterm-deck.'
const NEW = 'ramos.'

function store(): Storage | null {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage
  } catch {
    return null
  }
}

export function localGet(key: string): string | null {
  const s = store()
  if (!s) return null
  try {
    const current = s.getItem(NEW + key)
    if (current != null) return current
    const legacy = s.getItem(OLD + key)
    if (legacy == null) return null
    s.setItem?.(NEW + key, legacy)
    s.removeItem?.(OLD + key)
    return legacy
  } catch {
    return null
  }
}

export function localSet(key: string, value: string) {
  const s = store()
  if (!s) return
  try {
    s.setItem(NEW + key, value)
    s.removeItem?.(OLD + key)
  } catch {
    // storage full or blocked: UI state is best-effort
  }
}

export function localRemove(key: string) {
  const s = store()
  if (!s) return
  try {
    s.removeItem(NEW + key)
    s.removeItem?.(OLD + key)
  } catch {
    // best-effort
  }
}