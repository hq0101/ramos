<script setup lang="ts">
import {computed,onMounted,onBeforeUnmount,reactive,ref,watch,nextTick} from 'vue'
import {localGet,localSet} from '../localStore'
import {NAlert,NButton,NInput,NModal} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import * as api from '../api'
import PaneDivider from './PaneDivider.vue'
import FileBrowserColumn from './FileBrowserColumn.vue'
import {visibleFiles,type FilePane,type FileSide,type FileSort} from '../ui/fileBrowser'
import {localizedError} from '../i18n/errors'
import type {FileEntry,FileTransfer,LocalSession,Protocol} from '../types'
const {t,te}=useI18n()
const props=withDefaults(defineProps<{id:string;active:boolean;compact?:boolean;ended?:boolean;protocol?:Protocol}>(),{protocol:'SFTP'})
const emit=defineEmits<{state:[state:LocalSession['state'],detail:string];transfers:[count:number];reconnect:[]}>()
type Side=FileSide
const sides=['local','remote'] as const
const panes=reactive<Record<Side,FilePane>>({
 local:{path:'',input:'',entries:[],loading:false,loaded:false,error:'',selected:[],anchor:'',filter:'',sort:'name',descending:false},
 remote:{path:'',input:'',entries:[],loading:false,loaded:false,error:'',selected:[],anchor:'',filter:'',sort:'name',descending:false}
})
const columns=ref<HTMLElement>(),width=ref(800),ratio=ref(.5)
const error=ref(''),connected=ref(true),ready=ref(!props.compact),initializing=ref(false),jobs=ref<FileTransfer[]>([])
const versions={local:0,remote:0},busy=ref(false)
let disposed=false,timer:ReturnType<typeof setTimeout>,observer:ResizeObserver,polling=false
const starting=ref(false)
try{const n=Number(localGet('live-file-split'));if(n>.1&&n<.9)ratio.value=n}catch{}
const splitMin=computed(()=>Math.min(220,(width.value-8)*.5)),splitMax=computed(()=>Math.max(splitMin.value,width.value-8-splitMin.value))
const splitWidth=computed({get:()=>Math.max(splitMin.value,Math.min(splitMax.value,(width.value-8)*ratio.value)),set:v=>{ratio.value=v/Math.max(1,width.value-8);try{localSet('live-file-split',String(ratio.value))}catch{}}})
const available=computed(()=>ready.value&&connected.value&&!props.ended)
const selectedFiles=(side:Side)=>visible(side).filter(f=>panes[side].selected.includes(f.name)&&!f.link)
const canTransfer=computed(()=>available.value&&!starting.value&&sides.every(side=>panes[side].loaded&&!panes[side].loading&&!panes[side].error))
const canBrowse=(side:Side)=>side==='local'||available.value
function visible(side:Side){return visibleFiles(panes[side])}
function filterFiles(side:Side,value:string){const p=panes[side];p.filter=value;const names=new Set(visible(side).map(f=>f.name));p.selected=p.selected.filter(name=>names.has(name));if(!names.has(p.anchor))p.anchor=''}
function sortFiles(side:Side,key:FileSort){const p=panes[side];p.descending=p.sort===key?!p.descending:key!=='name';p.sort=key}
const join=(dir:string,name:string)=>dir.replace(/[\\/]+$/,'')+(dir.includes('\\')?'\\':'/')+name
function parent(dir:string){const value=dir.replace(/[\\/]+$/,'');const i=Math.max(value.lastIndexOf('/'),value.lastIndexOf('\\'));return i<0?dir:value.slice(0,i+1)||'/'}
function detail(e:unknown){return String(e).replace(/^Error:\s*/,'')}
async function load(side:Side,dir=panes[side].path){
 if(disposed||side==='remote'&&!available.value)return
 const p=panes[side],v=++versions[side];p.loading=true;p.error='';p.input=dir
 try{const result=side==='local'?await api.listLocalFiles(dir):await api.listRemoteFiles(props.id,dir);if(disposed||v!==versions[side])return;const changed=p.path!==result.path;Object.assign(p,result,{input:result.path,loaded:true});if(changed){p.selected=[];p.anchor='';p.filter=''}else{p.selected=p.selected.filter(name=>result.entries.some(f=>f.name===name))}}
 catch(e){if(!disposed&&v===versions[side])p.error=detail(e)}
 finally{if(v===versions[side])p.loading=false}
}
async function initialize(){
 if(initializing.value)return
 void load('local');if(props.ended)return
 initializing.value=true;error.value=''
 try{if(props.compact)await api.openSessionFiles(props.id);ready.value=true;connected.value=true;await load('remote');void poll()}
 catch(e){error.value=t('filesView.openRemoteFailed',{detail:localizedError(e,t,te)})}
 finally{initializing.value=false}
}
function select(side:Side,file:FileEntry,e:MouseEvent|KeyboardEvent){
 const p=panes[side]
 if(e.shiftKey&&p.anchor){const names=visible(side).map(f=>f.name),a=names.indexOf(p.anchor),b=names.indexOf(file.name);p.selected=names.slice(Math.min(a<0?b:a,b),Math.max(a<0?b:a,b)+1)}
 else if(e.ctrlKey||e.metaKey){p.selected=p.selected.includes(file.name)?p.selected.filter(n=>n!==file.name):[...p.selected,file.name];p.anchor=file.name}
 else{p.selected=[file.name];p.anchor=file.name}
}
async function enter(side:Side,file:FileEntry){if(file.directory){panes[side].selected=[];await load(side,join(panes[side].path,file.name))}}
function keys(e:KeyboardEvent,side:Side,file:FileEntry){
 const rows=visible(side),i=rows.findIndex(f=>f.name===file.name)
 if(e.key==='Enter'){e.preventDefault();void enter(side,file)}
 else if(e.key===' '){e.preventDefault();select(side,file,{...e,ctrlKey:true} as KeyboardEvent)}
 else if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();const next=rows[Math.max(0,Math.min(rows.length-1,i+(e.key==='ArrowDown'?1:-1)))];if(next){select(side,next,e);nextTick(()=>document.getElementById(rowID(side,next.name))?.focus())}}
 else if((e.ctrlKey||e.metaKey)&&e.key==='a'){e.preventDefault();panes[side].selected=rows.map(f=>f.name)}
 else if(e.key==='Backspace'){e.preventDefault();void load(side,parent(panes[side].path))}
 else if(e.key==='F2'){e.preventDefault();operation(side,'rename')}
}
const rowID=(side:Side,name:string)=>'file-'+props.id+'-'+side+'-'+encodeURIComponent(name)
type Queued={directory?:boolean;local:string;remote:string;name:string;direction:'upload'|'download'}
const queue=ref<Queued[]>([]),collision=ref<{items:Queued[];names:string[]}>()
function report(){emit('transfers',props.ended?0:queue.value.length+jobs.value.filter(j=>j.state==='running').length)}
watch(()=>queue.value.length+jobs.value.filter(j=>j.state==='running').length,report)
async function startQueue(fromPoll=false){
 if(starting.value||polling&&!fromPoll||!available.value)return;starting.value=true
 try{while(queue.value.length&&jobs.value.filter(j=>j.state==='running').length<4&&available.value&&!disposed){const item=queue.value[0];try{const job=await api.startFileTransfer(props.id,item.direction,item.local,item.remote);jobs.value.push(job);queue.value.shift()}catch(e){queue.value.shift();error.value=t('filesView.transferFailed',{name:item.name,detail:localizedError(e,t,te)})}}}
 finally{starting.value=false;report()}
}
function transfer(direction:'upload'|'download'){
 if(!canTransfer.value)return
 const source=direction==='upload'?'local':'remote',destination=direction==='upload'?'remote':'local'
 if(!panes.local.loaded||!panes.remote.loaded||panes.local.error||panes.remote.error){error.value=t('filesView.loadDirsFirst');return}
 const items=selectedFiles(source).map(f=>({directory:f.directory,local:join(panes.local.path,f.name),remote:join(panes.remote.path,f.name),name:f.name,direction}))
 const names=panes[destination].entries.map(f=>f.name)
 if(items.some(i=>names.includes(i.name))){collision.value={items,names};return}
 queue.value.push(...items);void startQueue()
}
function collisions(mode:'skip'|'both'){
 const value=collision.value;if(!value)return
 const names=new Set(value.names),items:Queued[]=[]
 for(const item of value.items){
  let name=item.name
  if(names.has(name)){if(mode==='skip')continue;const dot=item.directory?-1:name.lastIndexOf('.'),stem=dot>0?name.slice(0,dot):name,ext=dot>0?name.slice(dot):'';let n=2;while(names.has(name))name=stem+' ('+(n++)+')'+ext}
  names.add(name);items.push({...item,local:item.direction==='download'?join(parent(item.local),name):item.local,remote:item.direction==='upload'?join(parent(item.remote),name):item.remote,name})
 }
 collision.value=undefined;queue.value.push(...items);void startQueue()
}
let lastCompleted=''
async function poll(){
 clearTimeout(timer);if(disposed||polling||!ready.value||props.ended)return
 if(starting.value){timer=setTimeout(()=>void poll(),250);return}polling=true
 try{
  const [status,transfers]=await Promise.all([api.getFileStatus(props.id),api.listFileTransfers(props.id)])
  if(disposed||props.ended)return
  jobs.value=transfers;connected.value=status.connected
  if(!status.connected){queue.value=[];error.value=status.detail?t('filesView.disconnectedDetail',{detail:localizedError(status.detail,t,te)}):t('filesView.disconnected');emit('state','failed',status.detail||t('filesView.disconnectedState',{protocol:props.protocol}))}
  const completed=transfers.filter(j=>j.state==='completed').map(j=>j.id).join()
  if(completed!==lastCompleted){lastCompleted=completed;if(props.active)await Promise.all(sides.map(side=>load(side)))}
  if(status.connected)await startQueue(true)
 }catch(e){if(!disposed)error.value=t('filesView.statusFailed',{detail:localizedError(e,t,te)})}
 finally{polling=false;report();if(!disposed&&!props.ended&&connected.value)timer=setTimeout(()=>void poll(),queue.value.length||jobs.value.some(j=>j.state==='running')?700:2000)}
}
const retrying=ref(new Set<string>())
async function retry(job:FileTransfer){
 if(!available.value||retrying.value.has(job.id))return
 retrying.value.add(job.id)
 try{const next=await api.retryFileTransfer(props.id,job.id);jobs.value.push(next);hiddenJobs.value.add(job.id);report();void poll()}catch(e){error.value=t('filesView.retryFailed',{detail:localizedError(e,t,te)})}finally{retrying.value.delete(job.id)}
}
async function cancel(id:string){try{await api.cancelFileTransfer(props.id,id);void poll()}catch(e){error.value=detail(e)}}
const op=ref<{side:Side;action:'mkdir'|'rename'|'delete';name:string}>(),opName=ref(''),opError=ref('')
function operation(side:Side,action:'mkdir'|'rename'|'delete'){
 if(!canBrowse(side)||!panes[side].loaded||panes[side].loading||panes[side].error)return
 const names=panes[side].selected;if(action!=='mkdir'&&names.length!==1)return
 op.value={side,action,name:action==='mkdir'?'':names[0]!};opName.value=action==='rename'?names[0]!:'';opError.value=''
}
async function execute(){
 const value=op.value;if(!value||busy.value)return
 const name=value.action==='mkdir'?opName.value:value.name
 if(!name||/[\\/]/.test(name)||name==='.'||name==='..'||value.action==='rename'&&(!opName.value||/[\\/]/.test(opName.value)||['.','..'].includes(opName.value))){opError.value=t('filesView.invalidName');return}
 busy.value=true;opError.value=''
 try{await api.fileOperation(props.id,value.side,value.action,panes[value.side].path,name,opName.value);op.value=undefined;await load(value.side)}
 catch(e){opError.value=detail(e)}finally{busy.value=false}
}
const visibleJobs=computed(()=>jobs.value.filter(j=>!hiddenJobs.value.has(j.id)))
const hiddenJobs=ref(new Set<string>())
function clearJobs(){hiddenJobs.value=new Set(jobs.value.filter(j=>j.state!=='running').map(j=>j.id))}
onMounted(()=>{observer=new ResizeObserver(entries=>{if(entries[0]?.contentRect.width)width.value=entries[0].contentRect.width});if(columns.value)observer.observe(columns.value);void initialize()})
watch(()=>props.active,v=>{if(v&&ready.value&&!props.ended)void Promise.all(sides.map(side=>load(side)))})
watch(()=>props.ended,v=>{if(v){queue.value=[];jobs.value=jobs.value.map(j=>j.state==='running'?{...j,state:'cancelled'}:j);clearTimeout(timer);report()}})
onBeforeUnmount(()=>{disposed=true;clearTimeout(timer);observer?.disconnect();emit('transfers',0)})
</script>
<template>
<div class="live-files" :class="{compact}">
  <div v-if="error||ended" class="file-error" role="alert"><span>{{ended?t('filesView.endedNotice'):localizedError(error,t,te)}}</span><n-button v-if="ended||!connected" size="tiny" @click="emit('reconnect')">{{t('common.reconnect')}}</n-button><n-button v-else-if="!ready" size="tiny" :loading="initializing" @click="initialize">{{t('common.retry')}}</n-button><n-button v-else-if="!ended&&connected" size="tiny" quaternary @click="error=''">{{t('filesView.dismiss')}}</n-button><details v-if="ended&&error"><summary>{{t('common.details')}}</summary>{{localizedError(error,t,te)}}</details></div>
  <div class="transfer-actions" role="toolbar" :aria-label="t('filesView.transfer')">
    <n-button size="small" :disabled="!canTransfer||!selectedFiles('local').length" :title="t('filesView.uploadTitle',{path:panes.remote.path})" @click="transfer('upload')">{{t('filesView.upload')}}<span v-if="selectedFiles('local').length"> {{selectedFiles('local').length}}</span><span aria-hidden="true"> →</span></n-button>
    <n-button size="small" :disabled="!canTransfer||!selectedFiles('remote').length" :title="t('filesView.downloadTitle',{path:panes.local.path})" @click="transfer('download')"><span aria-hidden="true">← </span>{{t('filesView.download')}}<span v-if="selectedFiles('remote').length"> {{selectedFiles('remote').length}}</span></n-button>
    <span class="transfer-hint">{{t('filesView.transferHint',{protocol})}}</span>
    <span v-if="protocol==='FTP'||protocol==='FTPS'" class="transfer-hint" :title="t('filesView.ftpWarningTitle')">{{t('filesView.ftpWarning')}}</span>
  </div>
  <div class="file-columns-scroll">
    <div ref="columns" class="live-file-columns">
      <template v-for="side in sides" :key="side">
        <pane-divider v-if="side==='remote'" v-model="splitWidth" :min="splitMin" :max="splitMax" :collapsible="false" :label="t('filesView.dividerLabel')" :controls="'live-local-'+id"/>
        <file-browser-column :id="id" :side="side" :pane="panes[side]" :available="canBrowse(side)" :initializing="initializing" :style="side==='local'?{flex:'0 0 '+splitWidth+'px'}:{}"
          @navigate="load(side,$event)" @parent="load(side,parent(panes[side].path))" @input="panes[side].input=$event" @filter="filterFiles(side,$event)" @sort="sortFiles(side,$event)"
          @select="(file,event)=>select(side,file,event)" @enter="enter(side,$event)" @keys="(event,file)=>keys(event,side,file)" @operation="operation(side,$event)"/>
      </template>
    </div>
  </div>
  <div v-if="visibleJobs.length||queue.length" class="transfer-list"><div class="transfer-heading"><span>{{t('filesView.queueHeading',{count:queue.length+jobs.filter(j=>j.state==='running').length})}}</span><n-button size="tiny" quaternary @click="clearJobs">{{t('filesView.clearFinished')}}</n-button><n-button v-if="queue.length" size="tiny" quaternary @click="queue=[]">{{t('filesView.cancelQueued')}}</n-button></div>
    <div v-for="(item,i) in queue" :key="'queue-'+i" class="transfer-row"><span>{{item.name}}</span><small>{{t('filesView.queued')}}</small></div>
    <div v-for="job in visibleJobs" :key="job.id" class="transfer-row"><span :title="job.name+(job.local?'\n'+t('filesView.localPath',{path:job.local})+'\n'+t('filesView.remotePath',{path:job.remote}):'')">{{job.direction==='upload'?'↑':'↓'}} {{job.name}}</span><small>{{te('filesView.state.'+job.state)?t('filesView.state.'+job.state):job.state}} {{job.total?Math.min(100,Math.round(job.bytes/job.total*100))+'%':''}}</small><n-button v-if="job.state==='running'" size="tiny" @click="cancel(job.id)">{{t('common.cancel')}}</n-button><small v-if="job.files">{{t('filesView.filesProgress',{done:job.completedFiles,total:job.files})}}</small><n-button v-if="['failed','cancelled'].includes(job.state)&&job.canRetry" size="tiny" :disabled="!available||starting||jobs.filter(j=>j.state==='running').length>=4" :loading="retrying.has(job.id)" :title="t('filesView.retryTitle')" @click="retry(job)">{{t('common.retry')}}</n-button><details v-if="job.error"><summary>{{t('filesView.failureReason')}}</summary>{{localizedError(job.error,t,te)}}</details></div>
  </div>
  <n-modal :show="!!collision" preset="card" :title="t('filesView.collisionTitle')" style="width:440px;max-width:calc(100vw - 32px)" @update:show="v=>{if(!v)collision=undefined}"><p>{{t('filesView.collisionBody')}}</p><p v-if="protocol==='FTP'||protocol==='FTPS'" class="form-note">{{t('filesView.collisionFtpNote')}}</p><template #footer><div class="modal-footer"><n-button @click="collision=undefined">{{t('common.cancel')}}</n-button><n-button @click="collisions('skip')">{{t('filesView.skipDuplicates')}}</n-button><n-button type="primary" @click="collisions('both')">{{t('filesView.keepBoth')}}</n-button></div></template></n-modal>
  <n-modal :show="!!op" preset="card" :title="op?.action==='mkdir'?t('filesView.newFolder'):op?.action==='rename'?t('filesView.rename'):t('filesView.deleteTitle')" style="width:440px;max-width:calc(100vw - 32px)" :mask-closable="false" :closable="!busy" @update:show="v=>{if(!v)op=undefined}">
    <p v-if="op?.action==='delete'">{{t('filesView.deleteConfirm',{name:op.name})}}</p>
    <form v-else @submit.prevent="execute"><n-input v-model:value="opName" :placeholder="t('filesView.namePlaceholder')" :aria-label="t('filesView.nameAria')" :disabled="busy"/></form>
    <n-alert v-if="opError" type="error" style="margin-top:12px">{{localizedError(opError,t,te)}}</n-alert>
    <template #footer><div class="modal-footer"><n-button :disabled="busy" @click="op=undefined">{{t('common.cancel')}}</n-button><n-button :type="op?.action==='delete'?'error':'primary'" :loading="busy" @click="execute">{{op?.action==='delete'?t('common.delete'):t('filesView.confirm')}}</n-button></div></template>
  </n-modal>
</div>
</template>
<style scoped>
.live-files{display:flex;flex:1;min-height:0;min-width:0;height:100%;flex-direction:column;container:files-panel / inline-size}
.transfer-actions{display:flex;align-items:center;gap:8px;padding:7px 10px;border-bottom:1px solid var(--line);flex-shrink:0;min-height:43px}
.transfer-hint{margin-left:auto;color:var(--muted);font-size:11px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.file-columns-scroll{flex:1;min-height:0;overflow:auto}
.live-file-columns{display:flex;height:100%;min-width:480px;min-height:0}
.file-error{display:flex;align-items:center;gap:8px;flex-wrap:wrap;padding:10px 12px;color:var(--text);background:var(--surface);line-height:1.7;overflow-wrap:anywhere;border-bottom:1px solid var(--line)}.file-error span{flex:1}
.transfer-list{max-height:180px;overflow:auto;border-top:1px solid var(--line);flex-shrink:0}
.transfer-heading{display:flex;align-items:center;gap:8px;padding:7px 10px;font-size:12px;background:var(--surface)}.transfer-heading>span{flex:1}
.transfer-row{display:flex;gap:8px;align-items:center;flex-wrap:wrap;padding:8px 10px;font-size:12px}.transfer-row>span{flex:1;min-width:80px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.transfer-row small{color:var(--muted)}.transfer-row details{width:100%;overflow-wrap:anywhere}
@container files-panel (max-width:680px){.transfer-hint{display:none}}
</style>
