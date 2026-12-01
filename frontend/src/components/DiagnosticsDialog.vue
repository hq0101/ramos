<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref} from 'vue'
import {NAlert,NButton,NModal} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {getDiagnostics,exportDiagnostics,isDesktop} from '../api'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const emit=defineEmits<{close:[]}>()
const report=ref<Awaited<ReturnType<typeof getDiagnostics>>>()
const loading=ref(false),exporting=ref(false),error=ref(''),notice=ref(''),onlyProblems=ref(false)
let disposed=false
const events=computed(()=>[...(report.value?.journal.events||[])].reverse().filter(e=>!onlyProblems.value||e.result==='failed'))
const time=(value:string)=>new Date(value).toLocaleTimeString('zh-CN',{hour12:false})
async function refresh(){
 if(loading.value||disposed)return
 loading.value=true;error.value=''
 try{const next=await getDiagnostics();if(!disposed)report.value=next}
 catch{if(!disposed)error.value='diagnostics.loadFailed'}
 finally{if(!disposed)loading.value=false}
}
async function save(){
 if(exporting.value||disposed)return
 exporting.value=true;error.value='';notice.value=''
 try{const name=await exportDiagnostics();if(!disposed&&name)notice.value=t('diagnostics.saved',{name})}
 catch{if(!disposed)error.value='diagnostics.exportFailed'}
 finally{if(!disposed)exporting.value=false}
}
onMounted(()=>{if(isDesktop)void refresh()})
onBeforeUnmount(()=>{disposed=true})
</script>

<template>
<n-modal :show="true" preset="card" :title="t('diagnostics.title')" class="diagnostics-dialog" style="width:920px;max-width:calc(100vw - 40px)" @update:show="v=>{if(!v)emit('close')}">
 <div class="diagnostics-intro">
  <p>{{t('diagnostics.intro')}}</p>
  <div class="diagnostics-actions"><n-button size="small" :loading="loading" :disabled="!isDesktop" @click="refresh">{{t('diagnostics.refresh')}}</n-button><n-button size="small" type="primary" :loading="exporting" :disabled="!isDesktop||!report" @click="save">{{t('diagnostics.export')}}</n-button></div>
 </div>
 <n-alert v-if="!isDesktop" type="info" :show-icon="false">{{t('diagnostics.desktopOnly')}}</n-alert>
 <n-alert v-if="error" type="error" :show-icon="false" class="diagnostics-feedback">{{localizedError(error,t,te)}}</n-alert>
 <p v-if="notice" role="status" class="diagnostics-feedback">{{notice}}</p>
 <template v-if="report">
  <div class="diagnostics-summary">
   <div><span>{{t('diagnostics.summaryTerminals')}}</span><strong>{{report.activeTerminals}} <small>{{t('diagnostics.tabsCount',{count:report.terminals})}}</small></strong></div>
   <div><span>{{t('diagnostics.summaryDesktops')}}</span><strong>{{report.remote.activeDesktops}} <small>{{t('diagnostics.tabsCount',{count:report.remote.desktops})}}</small></strong></div>
   <div><span>{{t('diagnostics.summaryTransfers')}}</span><strong>{{report.remote.transfers}} <small>{{t('diagnostics.inProgress')}}</small></strong></div>
   <div><span>{{t('diagnostics.summaryPending')}}</span><strong>{{report.remote.pending}} <small>{{t('diagnostics.inProgress')}}</small></strong></div>
  </div>
  <div class="diagnostics-meta">{{report.app.version}} · {{report.app.platform}} · Go {{report.app.goVersion.replace(/^go/,'')}}<span>{{t('diagnostics.collectedAt',{time:time(report.generatedAt)})}}</span></div>
  <div class="diagnostics-list-heading"><strong>{{t('diagnostics.journalTitle')}}</strong><span>{{t('diagnostics.capacity',{count:report.journal.capacity})}}<span v-if="report.journal.dropped">{{t('diagnostics.dropped',{count:report.journal.dropped})}}</span></span><label><input v-model="onlyProblems" type="checkbox">{{t('diagnostics.onlyProblems')}}</label></div>
  <div class="diagnostics-events" tabindex="0" :aria-label="t('diagnostics.listAria')" :aria-busy="loading">
   <table><thead><tr><th>{{t('diagnostics.colTime')}}</th><th>{{t('diagnostics.colOperation')}}</th><th>{{t('diagnostics.colProtocol')}}</th><th>{{t('diagnostics.colResult')}}</th><th>{{t('diagnostics.colMessage')}}</th><th>{{t('diagnostics.colDuration')}}</th></tr></thead>
    <tbody><tr v-for="event in events" :key="event.sequence"><td :title="event.time">{{time(event.time)}}<small>{{event.reference||t('common.application')}}</small></td><td>{{te('diagnostics.op.'+event.operation)?t('diagnostics.op.'+event.operation):event.operation}}</td><td>{{event.protocol==='Local'?t('common.local'):event.protocol==='App'?t('common.application'):event.protocol}}</td><td><span :class="['diagnostic-result',event.result]">{{t('diagnostics.result.'+event.result)}}</span></td><td :title="event.code">{{te('diagnostics.msg.'+event.code)?t('diagnostics.msg.'+event.code):event.message}}</td><td>{{event.durationMS?event.durationMS+' ms':'—'}}</td></tr></tbody>
   </table>
   <p v-if="!events.length" class="diagnostics-empty">{{onlyProblems?t('diagnostics.emptyProblems'):t('diagnostics.empty')}}</p>
  </div>
  <details class="diagnostics-details"><summary>{{t('diagnostics.resources')}}</summary><p>{{t('diagnostics.resourcesLine',{heap:(report.goHeapBytes/1048576).toFixed(1),goroutines:report.goroutines,active:report.remote.activeFilePanels,total:report.remote.filePanels})}}</p><p>{{t('diagnostics.resourcesNote')}}</p></details>
 </template>
 <p class="diagnostics-footnote">{{t('diagnostics.footnote')}}</p>
</n-modal>
</template>

<style scoped>
.diagnostics-intro{display:flex;align-items:flex-start;gap:20px}.diagnostics-intro p{margin:0;color:var(--muted);line-height:1.7;flex:1}.diagnostics-actions{display:flex;gap:8px;flex-shrink:0}.diagnostics-feedback{margin-top:12px}
.diagnostics-summary{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin:20px 0 12px}.diagnostics-summary>div{padding:12px;background:var(--surface);border:1px solid var(--line);border-radius:4px}.diagnostics-summary span{display:block;color:var(--muted);font-size:12px}.diagnostics-summary strong{display:block;font-size:21px;font-weight:500;margin-top:5px}.diagnostics-summary small{font-size:12px;color:var(--muted);font-weight:400}
.diagnostics-meta{display:flex;justify-content:space-between;color:var(--muted);font-size:12px}.diagnostics-list-heading{display:flex;gap:12px;align-items:center;margin:20px 0 10px}.diagnostics-list-heading>span{color:var(--muted);font-size:12px}.diagnostics-list-heading label{margin-left:auto;display:flex;align-items:center;gap:5px;font-size:12px}.diagnostics-events{max-height:39vh;overflow:auto;border:1px solid var(--line);border-radius:4px}.diagnostics-events table{width:100%;border-collapse:collapse;font-size:12px}.diagnostics-events th{position:sticky;top:0;background:var(--surface);color:var(--muted);text-align:left;font-weight:400;z-index:1}.diagnostics-events th,.diagnostics-events td{padding:9px 10px;border-bottom:1px solid var(--line)}.diagnostics-events td:not(:nth-child(5)){white-space:nowrap}.diagnostics-events td small{display:block;font:10px monospace;color:var(--muted);margin-top:3px}.diagnostic-result.failed{color:var(--error,#ee9494)}.diagnostic-result.cancelled{color:var(--muted)}.diagnostics-empty{text-align:center;color:var(--muted);padding:24px}.diagnostics-details{margin-top:14px;font-size:12px;color:var(--muted)}.diagnostics-details summary{cursor:pointer;width:max-content}.diagnostics-details p{margin:7px 0}.diagnostics-footnote{margin:14px 0 0;color:var(--muted);font-size:12px;line-height:1.6}
@media(max-width:720px){.diagnostics-intro{flex-direction:column;gap:12px}.diagnostics-summary{grid-template-columns:repeat(2,minmax(0,1fr))}.diagnostics-meta{flex-wrap:wrap;gap:6px}}
</style>
