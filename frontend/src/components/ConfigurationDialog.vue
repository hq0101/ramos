<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {NAlert,NButton,NCheckbox,NInput,NModal} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import * as api from '../api'
import ProtocolIcon from './ProtocolIcon.vue'
import {defaultImportActions,importCounts,profileDetails} from '../configuration'
import {localizedError} from '../i18n/errors'
import type {BackupInfo,ConfigurationPreview,ImportAction} from '../configuration'
const {t,te}=useI18n()
const emit=defineEmits<{close:[];applied:[]}>()
const backups=ref<BackupInfo[]>([]),preview=ref<ConfigurationPreview>(),actions=ref<Record<string,ImportAction>>({}),includePreferences=ref(false),confirmed=ref(false)
const busy=ref(''),error=ref(''),notice=ref(''),query=ref(''),page=ref(1)
let disposed=false
const counts=computed(()=>importCounts(preview.value?.rows||[],actions.value))
const restore=computed(()=>preview.value?.kind==='restore')
const filtered=computed(()=>(preview.value?.rows||[]).filter(row=>(row.name+' '+row.address+' '+row.group+' '+row.protocol).toLowerCase().includes(query.value.trim().toLowerCase())))
const pages=computed(()=>Math.max(1,Math.ceil(filtered.value.length/50)))
const visibleRows=computed(()=>filtered.value.slice((page.value-1)*50,page.value*50))
const canApply=computed(()=>!!preview.value&&!busy.value&&(restore.value?confirmed.value:(counts.value.added+counts.value.replaced>0||includePreferences.value)&&(!counts.value.replaced||confirmed.value)))
watch(query,()=>page.value=1)
watch(actions,()=>confirmed.value=false,{deep:true})
const reasons:Record<string,string>={manual:'configDialog.reason.manual',import:'configDialog.reason.import',restore:'configDialog.reason.restore',upgrade:'configDialog.reason.upgrade'}
const time=(v:string)=>new Date(v).toLocaleString('zh-CN',{hour12:false})
const size=(n:number)=>(n/1024).toFixed(1)+' KiB'
async function run(kind:string,action:()=>Promise<void>){
 if(busy.value||disposed)return
 busy.value=kind;error.value='';notice.value=''
 try{await action()}catch(e){if(!disposed)error.value=String(e).replace(/^Error:\s*/,'')}
 finally{if(!disposed)busy.value=''}
}
async function refresh(){const next=await api.listConfigurationBackups();if(!disposed)backups.value=next}
async function backup(){await run('backup',async()=>{const saved=await api.createConfigurationBackup();if(disposed)return;notice.value=t('configDialog.backupCreated',{id:saved.id});await refresh()})}
async function exportFile(){await run('export',async()=>{const name=await api.exportConfiguration();if(!disposed&&name)notice.value=t('configDialog.exported',{name})})}
async function choose(id?:string){await run('preview',async()=>{
 const next=id?await api.previewConfigurationRestore(id):await api.previewConfigurationImport()
 if(disposed){if(next.token)await api.discardConfigurationPreview(next.token);return}
 if(!next.token)return
 preview.value=next;actions.value=defaultImportActions(next.rows);includePreferences.value=next.kind==='restore';confirmed.value=false;query.value='';page.value=1
})}
async function back(){const token=preview.value?.token;preview.value=undefined;error.value='';if(token)try{await api.discardConfigurationPreview(token)}catch{error.value='configDialog.previewDiscardFailed'}}
async function apply(){
 if(!canApply.value||!preview.value)return
 const current=preview.value
 await run('apply',async()=>{
  const result=await api.applyConfigurationPreview(current.token,actions.value,includePreferences.value)
  if(disposed)return
  preview.value=undefined
  notice.value=(result.restored?t('configDialog.restoreDone'):t('configDialog.importDone',{added:result.counts.added,replaced:result.counts.replaced,skipped:result.counts.skipped}))+t('configDialog.backupKept',{id:result.backup.id})
  emit('applied');try{await refresh()}catch{error.value='configDialog.refreshFailed'}
 })
}
onMounted(()=>{if(api.isDesktop)void run('list',refresh)})
onBeforeUnmount(()=>{disposed=true;if(preview.value)void api.discardConfigurationPreview(preview.value.token).catch(()=>{})})
</script>
<template>
<n-modal :show="true" preset="card" :title="t('configDialog.title')" class="configuration-dialog" :style="{width:'980px',maxWidth:'calc(100vw - 32px)',height:'min(780px, calc(100dvh - 32px))'}" :content-style="{minHeight:'0',overflow:'auto'}" :mask-closable="false" :close-on-esc="!busy" :closable="!busy" @update:show="v=>{if(!v&&!busy)emit('close')}">
 <n-alert v-if="!api.isDesktop" type="info">{{t('configDialog.desktopOnly')}}</n-alert>
 <n-alert v-if="error" type="error" role="alert" class="config-feedback">{{localizedError(error,t,te)}}</n-alert>
 <n-alert v-if="notice" type="success" role="status" class="config-feedback">{{notice}}</n-alert>
 <template v-if="!preview">
  <div class="config-actions">
   <section><h3>{{t('configDialog.migrateTitle')}}</h3><p>{{t('configDialog.migrateDescription')}}</p><div><n-button :disabled="!api.isDesktop||!!busy" :loading="busy==='export'" @click="exportFile">{{t('configDialog.export')}}</n-button><n-button :disabled="!api.isDesktop||!!busy" :loading="busy==='preview'" type="primary" @click="choose()">{{t('configDialog.import')}}</n-button></div><small>{{t('configDialog.exportNote')}}</small></section>
   <section><h3>{{t('configDialog.restoreTitle')}}</h3><p>{{t('configDialog.restoreDescription')}}</p><n-button :disabled="!api.isDesktop||!!busy" :loading="busy==='backup'" @click="backup">{{t('configDialog.createBackup')}}</n-button><small>{{t('configDialog.backupNote')}}</small></section>
  </div>
  <div class="config-list-heading"><h3>{{t('configDialog.backupsTitle')}}</h3><span>{{t('configDialog.backupsMeta')}}</span><n-button size="small" :disabled="!api.isDesktop||!!busy" @click="run('list',refresh)">{{t('configDialog.refresh')}}</n-button></div>
  <div class="config-table" tabindex="0" :aria-label="t('configDialog.backupListAria')"><table><thead><tr><th>{{t('configDialog.colCreated')}}</th><th>{{t('configDialog.colReason')}}</th><th>{{t('configDialog.colSize')}}</th><th>{{t('configDialog.colActions')}}</th></tr></thead><tbody><tr v-for="item in backups" :key="item.id"><td :title="item.id">{{time(item.createdAt)}}</td><td>{{reasons[item.reason]?t(reasons[item.reason]):item.reason}}</td><td>{{size(item.size)}}</td><td><n-button size="small" :disabled="!!busy" @click="choose(item.id)">{{t('configDialog.previewRestore')}}</n-button></td></tr></tbody></table><p v-if="!backups.length" class="config-empty">{{busy==='list'?t('configDialog.loadingBackups'):t('configDialog.noBackups')}}</p></div>
  <p class="config-note">{{t('configDialog.storageNote')}}</p>
 </template>
 <template v-else>
  <div class="config-preview-heading"><h3>{{restore?t('configDialog.previewRestore'):t('configDialog.importPreviewTitle')}}</h3><span :title="preview.filename">{{preview.filename}}</span></div>
  <n-alert :type="restore?'warning':'info'" :show-icon="false">
   <template v-if="restore">{{t('configDialog.restoreWarning',{count:preview.rows.length,current:preview.currentCount,credentials:preview.credentialCount})}}</template>
   <template v-else>{{t('configDialog.importWarning')}}</template>
  </n-alert>
  <div class="config-preview-tools"><n-input v-model:value="query" :placeholder="t('configDialog.filterPlaceholder')" :aria-label="t('configDialog.filterAria')" clearable/><span>{{t('configDialog.sessionCount',{count:preview.rows.length})}}</span><n-checkbox v-if="!restore&&preview.hasPreferences" v-model:checked="includePreferences" :disabled="!!busy">{{t('configDialog.includePreferences')}}</n-checkbox></div>
  <div class="config-table import-table" tabindex="0" :aria-label="t('configDialog.previewListAria')"><table><thead><tr><th>{{t('configDialog.colSession')}}</th><th>{{t('configDialog.colTarget')}}</th><th v-if="!restore">{{t('configDialog.colConflict')}}</th></tr></thead><tbody><tr v-for="row in visibleRows" :key="row.id"><td><span class="import-name"><protocol-icon :protocol="row.protocol" :size="20"/>{{row.name}}</span><small>{{row.group}} · {{row.protocol}}</small></td><td><span>{{row.address}}</span><small v-if="row.profile.username">{{t('configDialog.user',{name:row.profile.username})}}</small><small v-if="row.jumpName">{{t('configDialog.jump',{name:row.jumpName})}}</small><details><summary>{{t('configDialog.viewParams')}}</summary><div class="config-details"><div><strong>{{t('configDialog.fileProfile')}}</strong><dl><template v-for="[label,value] in profileDetails(row.profile,t)" :key="label"><dt>{{label}}</dt><dd>{{value}}</dd></template></dl></div><div v-if="row.existingProfile"><strong>{{t('configDialog.currentProfile')}}</strong><dl><template v-for="[label,value] in profileDetails(row.existingProfile,t)" :key="label"><dt>{{label}}</dt><dd>{{value}}</dd></template></dl></div></div></details></td><td v-if="!restore"><small :class="{conflict:!!row.conflict}">{{row.conflict||t('configDialog.newSession')}}</small><small v-if="row.existingID">{{t('configDialog.current',{name:row.existingName,address:row.existingAddress})}}</small><select v-model="actions[row.id]" :disabled="!!busy" :aria-label="t('configDialog.actionAria',{name:row.name})"><option v-if="!row.conflict" value="add">{{t('configDialog.actionAdd')}}</option><option value="skip">{{t('configDialog.actionSkip')}}</option><option v-if="row.canReplace" value="replace">{{t('configDialog.actionReplace')}}</option><option value="copy">{{t('configDialog.actionCopy')}}</option></select></td></tr></tbody></table><p v-if="!visibleRows.length" class="config-empty">{{t('configDialog.noMatch')}}</p></div>
  <div class="config-pagination"><span>{{t('configDialog.pageStatus',{page,pages})}}</span><n-button size="small" :disabled="page<=1||!!busy" @click="page--">{{t('configDialog.prevPage')}}</n-button><n-button size="small" :disabled="page>=pages||!!busy" @click="page++">{{t('configDialog.nextPage')}}</n-button></div>
 </template>
 <template #footer>
  <template v-if="preview"><p class="config-note"><template v-if="!restore">{{t('configDialog.pendingSummary',{added:counts.added,replaced:counts.replaced,skipped:counts.skipped})}} </template>{{restore?t('configDialog.restoreBackupNote'):t('configDialog.importBackupNote')}}</p><n-checkbox v-if="restore||counts.replaced" v-model:checked="confirmed" :disabled="!!busy">{{restore?t('configDialog.confirmRestore'):t('configDialog.confirmReplace')}}</n-checkbox></template>
  <div class="config-footer"><n-button v-if="preview" :disabled="!!busy" @click="back">{{t('configDialog.backToList')}}</n-button><span/><n-button :disabled="!!busy" @click="emit('close')">{{t('common.close')}}</n-button><n-button v-if="preview" type="primary" :loading="busy==='apply'" :disabled="!canApply" @click="apply">{{restore?t('configDialog.applyRestore'):t('configDialog.applyImport')}}</n-button></div>
 </template>
</n-modal>
</template>
<style scoped>
.config-actions{display:grid;grid-template-columns:1fr 1fr;gap:16px}.config-actions section{border:1px solid var(--line);border-radius:6px;padding:18px}.config-actions h3,.config-list-heading h3,.config-preview-heading h3{font-size:15px;margin:0}.config-actions p,.config-note{font-size:12px;color:var(--muted);line-height:1.8}.config-actions p{margin:12px 0 16px}.config-actions section>div{display:flex;gap:10px;flex-wrap:wrap}.config-actions small{display:block;font-size:11px;color:var(--muted);line-height:1.8;margin-top:14px}.config-list-heading,.config-preview-heading,.config-preview-tools,.config-pagination,.config-footer{display:flex;align-items:center;gap:12px}.config-list-heading{margin:24px 0 12px}.config-list-heading>span,.config-preview-heading>span,.config-preview-tools>span,.config-pagination>span{color:var(--muted);font-size:12px}.config-list-heading .n-button{margin-left:auto}.config-preview-heading{margin-bottom:14px}.config-preview-heading span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.config-preview-tools{margin:16px 0;flex-wrap:wrap}.config-preview-tools>.n-input{width:280px}.config-preview-tools .n-checkbox{margin-left:auto}.config-table{border:1px solid var(--line);border-radius:5px;overflow:auto;max-height:300px}.import-table{max-height:none}.config-table table{width:100%;border-collapse:collapse;font-size:12px;text-align:left}.config-table th{background:var(--surface);position:sticky;top:0;z-index:1;color:var(--muted);font-weight:400}.config-table td,.config-table th{padding:10px 12px;border-bottom:1px solid var(--line);vertical-align:top}.config-table td{overflow-wrap:anywhere;max-width:340px}.config-table small{display:block;color:var(--muted);font-size:11px;line-height:1.6;margin-top:4px}.config-empty{text-align:center;color:var(--muted);padding:24px}.config-feedback{margin-bottom:16px;overflow-wrap:anywhere}.config-note{margin:12px 0}.config-footer{margin-top:14px}.config-footer>span{flex:1}.import-name{display:flex;gap:8px;align-items:center}.import-name svg{flex-shrink:0}.config-table .conflict{color:var(--warning,#caa45d)}.config-table select{background:var(--surface);color:var(--text);border:1px solid var(--line);border-radius:4px;padding:6px;margin-top:8px;max-width:100%}.config-table details{margin-top:8px;color:var(--muted)}.config-table summary{cursor:pointer}.config-details{display:flex;flex-wrap:wrap;gap:16px;margin-top:10px}.config-details>div{flex:1;min-width:160px}.config-details dl{display:grid;gap:4px;margin:10px 0}.config-details dt{font-size:11px}.config-details dd{margin:0 0 7px;color:var(--text)}.config-pagination{justify-content:flex-end;margin-top:12px}
@media(max-width:700px){.config-actions{grid-template-columns:1fr}.config-preview-tools .n-checkbox{margin-left:0}.config-table td,.config-table th{padding:8px}.config-preview-heading{align-items:flex-start;flex-direction:column;gap:5px}}
</style>
