import type {FileDirectory, FileEntry} from '../types'

export type FileSide = 'local' | 'remote'
export type FileSort = 'name' | 'size' | 'modified'
export interface FilePane extends FileDirectory {
  input: string
  loading: boolean
  loaded: boolean
  error: string
  selected: string[]
  anchor: string
  filter: string
  sort: FileSort
  descending: boolean
}

export function visibleFiles(pane: Pick<FilePane, 'entries' | 'filter' | 'sort' | 'descending'>): FileEntry[] {
  const query = pane.filter.toLocaleLowerCase()
  return pane.entries.filter(file => file.name.toLocaleLowerCase().includes(query)).sort((a, b) => {
    const folders = Number(b.directory) - Number(a.directory)
    if (folders) return folders
    const names = a.name.localeCompare(b.name, undefined, {numeric: true})
    const value = pane.sort === 'size' ? a.size - b.size : pane.sort === 'modified' ? a.modified.localeCompare(b.modified) : names
    return (value || names) * (pane.descending ? -1 : 1)
  })
}

export function filePanelBounds(width: number, hostSpace: number) {
  // Reserve a usable terminal; only the available window space limits expansion.
  const max = Math.max(0, width - hostSpace - Math.min(320, width * .4) - 8)
  return {min: Math.min(max, 480, Math.floor(width * .38)), max}
}

export function fileBytes(n: number) {
  if (n < 1024) return n + ' B'
  if (n < 1048576) return (n / 1024).toFixed(1) + ' KiB'
  if (n < 1073741824) return (n / 1048576).toFixed(1) + ' MiB'
  return (n / 1073741824).toFixed(1) + ' GiB'
}
