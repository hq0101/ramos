<script setup lang="ts">
import {computed} from 'vue'
import {NButton, NInput} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import {fileBytes, visibleFiles, type FilePane, type FileSide, type FileSort} from '../ui/fileBrowser'
import {localizedError} from '../i18n/errors'
import type {FileEntry} from '../types'

const {t, te} = useI18n()
const props = defineProps<{id: string; side: FileSide; pane: FilePane; available: boolean; initializing: boolean}>()
const emit = defineEmits<{
  navigate: [path: string]
  parent: []
  input: [value: string]
  filter: [value: string]
  sort: [key: FileSort]
  select: [file: FileEntry, event: MouseEvent]
  enter: [file: FileEntry]
  keys: [event: KeyboardEvent, file: FileEntry]
  operation: [action: 'mkdir' | 'rename' | 'delete']
}>()
const label = computed(() => props.side === 'local' ? t('common.local') : t('common.remote'))
const rows = computed(() => visibleFiles(props.pane))
const canOperate = computed(() => props.available && props.pane.loaded && !props.pane.loading && !props.pane.error)
const sortColumns: {key: FileSort; label: string}[] = [{key: 'name', label: 'filesView.colName'}, {key: 'size', label: 'filesView.colSize'}, {key: 'modified', label: 'filesView.colModified'}]
function modified(value: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return '—'
  const two = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${two(date.getMonth()+1)}-${two(date.getDate())} ${two(date.getHours())}:${two(date.getMinutes())}`
}
</script>

<template>
  <section :id="'live-'+side+'-'+id" class="live-file-column" :aria-label="t('filesView.sideFiles',{side:label})">
    <header class="file-column-title">
      <div><app-icon :name="side==='local'?'local':'sftp'"/><h2>{{side==='local'?t('filesView.localComputer'):t('filesView.remoteComputer')}}</h2></div>
      <div class="navigation-tools">
        <n-button size="tiny" quaternary :disabled="!available||pane.loading" :title="t('filesView.home',{side:label})" :aria-label="t('filesView.home',{side:label})" @click="emit('navigate','')"><app-icon name="home"/></n-button>
        <n-button size="tiny" quaternary :disabled="!available||pane.loading" :title="t('filesView.refreshSide',{side:label})" :aria-label="t('filesView.refreshSide',{side:label})" :loading="pane.loading" @click="emit('navigate',pane.input)"><app-icon name="reconnect"/></n-button>
      </div>
    </header>
    <form class="file-path" @submit.prevent="available&&!pane.loading&&emit('navigate',pane.input)">
      <n-button size="small" :disabled="!available||pane.loading" :title="t('filesView.parent',{side:label})" :aria-label="t('filesView.parent',{side:label})" @click="emit('parent')">↑</n-button>
      <n-input :value="pane.input" size="small" :aria-label="t('filesView.directory',{side:label})" :disabled="!available" :title="pane.path" :placeholder="t('filesView.pathPlaceholder')" @update:value="emit('input',$event)"/>
      <n-button size="small" attr-type="submit" :disabled="!available||pane.loading" :aria-label="t('filesView.goSide',{side:label})" :title="t('filesView.go')">→</n-button>
    </form>
    <div class="file-operations">
      <n-button size="tiny" quaternary :disabled="!canOperate" @click="emit('operation','mkdir')">{{t('filesView.newFolder')}}</n-button>
      <n-button size="tiny" quaternary :disabled="!canOperate||pane.selected.length!==1" @click="emit('operation','rename')">{{t('filesView.rename')}}</n-button>
      <n-button size="tiny" quaternary :disabled="!canOperate||pane.selected.length!==1" @click="emit('operation','delete')">{{t('common.delete')}}</n-button>
    </div>
    <div class="file-filter"><n-input :value="pane.filter" size="small" clearable :placeholder="t('filesView.filterFiles',{side:label})" :aria-label="t('filesView.filterFiles',{side:label})" @update:value="emit('filter',$event)"><template #prefix><app-icon name="search"/></template></n-input></div>
    <div class="file-table-head file-grid">
      <button v-for="column in sortColumns" :key="column.key" :class="'file-cell-'+column.key" :aria-label="t('filesView.sortAria',{side:label,column:t(column.label)})+(pane.sort===column.key?(pane.descending?t('filesView.sortDesc'):t('filesView.sortAsc')):'')" @click="emit('sort',column.key)">{{t(column.label)}}<span v-if="pane.sort===column.key" aria-hidden="true">{{pane.descending?'↓':'↑'}}</span></button>
    </div>
    <div v-if="pane.error" class="directory-error" role="alert"><strong>{{t('filesView.readDirFailed')}}</strong><p>{{localizedError(pane.error,t,te)}}</p><n-button size="small" :disabled="!available" @click="emit('navigate',pane.input)">{{t('common.retry')}}</n-button></div>
    <div v-else-if="!pane.loaded" class="file-empty">{{initializing||pane.loading?t('filesView.loadingDir'):t('filesView.waitingConnection')}}</div>
    <div v-else class="file-list" :aria-busy="pane.loading">
      <button v-for="file in rows" :id="'file-'+id+'-'+side+'-'+encodeURIComponent(file.name)" :key="file.name" class="file-row file-grid" :class="{selected:pane.selected.includes(file.name)}" :aria-pressed="pane.selected.includes(file.name)" :title="file.name+' · '+(file.directory?t('filesView.folder'):fileBytes(file.size))+' · '+modified(file.modified)" :disabled="!canOperate" @click="emit('select',file,$event)" @dblclick="emit('enter',file)" @keydown="emit('keys',$event,file)">
        <span class="file-cell-name"><app-icon :name="file.directory?'folder':'file'"/><span>{{file.name}}</span></span>
        <span class="file-cell-size">{{file.directory?t('filesView.folder'):file.link?t('filesView.link'):fileBytes(file.size)}}</span>
        <span class="file-cell-modified">{{modified(file.modified)}}</span>
      </button>
      <p v-if="!rows.length&&!pane.loading" class="file-empty">{{pane.filter?t('filesView.noMatchFiles'):t('filesView.emptyDir')}}</p>
    </div>
    <footer class="file-footer"><span>{{pane.loading?t('filesView.reading'):pane.error?t('filesView.notRead'):!pane.loaded?t('filesView.waitingDir'):pane.filter?t('filesView.filteredCount',{shown:rows.length,total:pane.entries.length}):t('filesView.itemCount',{count:pane.entries.length})}}</span><span v-if="pane.selected.length&&!pane.error">{{t('filesView.selectedCount',{count:pane.selected.length})}}</span><span v-else class="selection-tip">{{t('filesView.selectionTip')}}</span></footer>
  </section>
</template>

<style scoped>
.live-file-column{display:flex;flex-direction:column;flex:1;min-width:0;overflow:hidden;container:file-column / inline-size;background:var(--surface)}
.file-column-title{display:flex;justify-content:space-between;align-items:center;padding:6px 8px 6px 12px;min-height:36px;flex-shrink:0;border-bottom:1px solid var(--line)}
.file-column-title>div{display:flex;align-items:center;gap:8px}.file-column-title h2{font-size:13px;font-weight:600;margin:0}.file-column-title svg{color:var(--muted)}.navigation-tools{gap:2px!important}
.file-path{display:flex;gap:4px;padding:8px 8px 4px;flex-shrink:0}.file-path :deep(.n-input){min-width:0;flex:1}.file-path :deep(.n-button){padding:0 8px}
.file-operations{display:flex;padding:0 6px 4px;gap:2px;flex-shrink:0}.file-operations :deep(.n-button){padding:0 5px}
.file-filter{padding:0 8px 8px;flex-shrink:0}.file-filter svg{width:14px;height:14px;color:var(--muted)}
.file-grid{display:grid;grid-template-columns:minmax(0,1fr) 76px 122px;align-items:center;gap:12px;padding:0 12px}
.file-table-head{height:29px;flex-shrink:0;background:var(--raised);border-block:1px solid var(--line)}
.file-table-head button{padding:0;border:0;background:transparent;color:var(--muted);font-size:11px;text-align:left;white-space:nowrap;height:100%}.file-table-head button:hover{color:var(--text)}.file-table-head button span{margin-left:6px;color:var(--accent)}.file-table-head .file-cell-size{text-align:right}
.file-list{overflow:auto;flex:1;min-height:0;background:var(--bg)}
.file-row{width:100%;border:0;min-height:32px;background:transparent;color:var(--text);font-size:12px;text-align:left}
.file-row:hover{background:color-mix(in srgb,var(--raised) 60%,transparent)}.file-row.selected{background:var(--raised);box-shadow:inset 2px 0 var(--accent)}.file-row:focus-visible{outline:1px solid var(--accent);outline-offset:-1px}.file-row:disabled{cursor:default;opacity:.65}
.file-cell-name{display:flex;align-items:center;gap:8px;min-width:0}.file-cell-name>span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.file-cell-name svg{color:var(--muted);flex-shrink:0;width:16px;height:16px}
.file-cell-size,.file-cell-modified{color:var(--muted);font-size:11px;white-space:nowrap;font-variant-numeric:tabular-nums}.file-cell-size{text-align:right}
.file-footer{display:flex;gap:12px;justify-content:space-between;padding:6px 10px;border-top:1px solid var(--line);font-size:11px;color:var(--muted);flex-shrink:0;white-space:nowrap}
.file-empty{padding:24px 12px;color:var(--muted);font-size:12px;text-align:center;flex:1}.directory-error{padding:16px 12px;line-height:1.6;overflow-wrap:anywhere;flex:1}.directory-error p{font-size:12px;color:var(--muted);margin:6px 0 12px}
@container file-column (max-width:440px){.file-grid{grid-template-columns:minmax(0,1fr) 68px;gap:8px}.file-cell-modified{display:none}}
@container file-column (max-width:240px){.file-grid{padding-inline:8px;grid-template-columns:minmax(0,1fr) 60px;gap:6px}.selection-tip{display:none}.file-operations{gap:0}.file-operations :deep(.n-button){font-size:11px}}
</style>
