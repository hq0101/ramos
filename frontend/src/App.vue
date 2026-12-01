<script setup lang="ts">
import {localGet,localSet} from './localStore'
import {computed,defineAsyncComponent,onBeforeUnmount,onMounted,ref,watch,shallowReactive} from 'vue'
import {NAlert,NButton,NConfigProvider,NDropdown,NInput,NModal,NSelect,darkTheme,zhCN,dateZhCN,zhTW,dateZhTW,enUS,dateEnUS} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {useWorkspace} from './stores/workspace'
import {usePreferences} from './stores/preferences'
import AppToolbar from './components/AppToolbar.vue'
import SshSessionToolbar from './components/SshSessionToolbar.vue'
import SessionTabs from './components/SessionTabs.vue'
import SessionEditor from './components/SessionEditor.vue'
import PaneDivider from './components/PaneDivider.vue'
import AppIcon from './components/AppIcon.vue'
import SessionStart from './components/SessionStart.vue'
import SessionTree from './components/SessionTree.vue'
import ConnectStatePane from './components/ConnectStatePane.vue'
import {usePaneLayout} from './composables/usePaneLayout'
import {useConnectPipeline} from './composables/useConnectPipeline'
import {isDesktop} from './api'
import {closeTargets} from './ui/commands'
import type {CloseScope,TerminalCommand,TerminalHandle} from './ui/commands'
import type {ConnectionInput,ConnectionProfile,ConnectionSaveResult,Protocol,RemoteSession} from './types'
import {connectionAddress,isFileProtocol,UNGROUPED,DISCONNECTED_BY_USER} from './types'
import {resolveLocale} from './i18n'
import {localizedError} from './i18n/errors'
const LocalTerminalPane=defineAsyncComponent(()=>import('./components/LocalTerminalPane.vue'))
const LocalTerminalDialog=defineAsyncComponent(()=>import('./components/LocalTerminalDialog.vue'))
const RemoteConnectDialog=defineAsyncComponent(()=>import('./components/RemoteConnectDialog.vue'))
const InteractiveChallengeDialog=defineAsyncComponent(()=>import('./components/InteractiveChallengeDialog.vue'))
const FileSessionPane=defineAsyncComponent(()=>import('./components/FileSessionPane.vue'))
const DesktopPane=defineAsyncComponent(()=>import('./components/DesktopPane.vue'))
const DiagnosticsDialog=defineAsyncComponent(()=>import('./components/DiagnosticsDialog.vue'))
const diagnostics=ref(false)
const SettingsDialog=defineAsyncComponent(()=>import('./components/SettingsDialog.vue'))
const ConfigurationDialog=defineAsyncComponent(()=>import('./components/ConfigurationDialog.vue'))
const configurationOpen=ref(false)
const preferences=usePreferences(),settingsOpen=ref(false)
const {t,te,locale}=useI18n()
watch(()=>preferences.values.language,v=>{locale.value=resolveLocale(v)},{immediate:true})
const naiveLocale=computed(()=>locale.value==='zh-TW'?zhTW:locale.value==='en'?enUS:zhCN)
const naiveDateLocale=computed(()=>locale.value==='zh-TW'?dateZhTW:locale.value==='en'?dateEnUS:dateZhCN)
const displayError=(raw:unknown)=>localizedError(raw,t,te)
const groupLabel=(name:string)=>name===UNGROUPED?t('library.ungrouped'):name
const rightClickPaste=computed(()=>preferences.values.rightClickPaste)
const store=useWorkspace(),editor=ref<ConnectionInput>(),showLocal=ref(false),help=ref(false)
const {decision:connectDecision,challenge:connectChallenge,start:startConnect,retry:retryConnect,abort:abortConnect,decide:decideConnect,cancelDecision:cancelConnectDecision,answerChallenge:answerConnectChallenge,cancelChallenge:cancelConnectChallenge}=useConnectPipeline()
const search=ref(''),notice=ref(''),sidebarVisible=ref(true)
const about=ref(false),terminalSelection=ref<Record<string,boolean>>({})
const terminalRefs=shallowReactive<Record<string,TerminalHandle|null>>({})
function registerTerminal(id:string,value:unknown){if(value)terminalRefs[id]=value as TerminalHandle;else {delete terminalRefs[id];delete terminalSelection.value[id]}}
const selected=computed(()=>store.profiles.find(p=>p.id===store.selectedID)||null)
const currentProfile=computed(()=>store.activeRemote?(store.profiles.find(p=>p.id===store.activeRemote!.profileID)||store.activeRemote.profile):store.activeLocal?null:selected.value)
const supportsFiles=computed(()=>store.activeRemote?.protocol==='SSH'&&!store.activeRemote.pending)
const filesVisible=computed({get:()=>!!store.activeID&&supportsFiles.value&&!!store.filesOpen[store.activeID],set:v=>{if(store.activeID)store.filesOpen[store.activeID]=v}})
const {container,hostWidth,hostMin,hostMax,filesWidth,filesMin,filesMax}=usePaneLayout(sidebarVisible,filesVisible)
const treeRef=ref<{expandAll:()=>void;collapseAll:()=>void;reveal:(path:string)=>void}|null>(null)
const runningCount=computed(()=>[...store.remotes,...store.locals].filter(s=>['running','starting'].includes(s.state)).length)
const transferCount=computed(()=>Object.values(store.transferCounts).reduce((a,b)=>a+b,0))
const labels=computed(()=>({starting:t('status.starting'),running:t('status.running'),exited:t('status.exited'),failed:t('status.failed')}))
const connected=computed(()=>!!store.activeID&&store.running(store.activeID))
const terminalActive=computed(()=>!!store.activeID&&!!terminalRefs[store.activeID])
const commandEnabled=computed<Record<string,boolean>>(()=>{
 const terminal=terminalActive.value,profile=!!currentProfile.value,session=!!store.activeID,busy=!!connectDecision.value||!!store.activeID&&store.closing.includes(store.activeID)
 return {theme:preferences.ready&&!preferences.busy,'right-paste':preferences.ready&&!preferences.busy,new:!store.loading,local:!store.loading,connect:!busy&&(profile||!!store.activeLocal?.options),duplicate:!busy&&session&&(!!store.activeRemote||!!store.activeLocal?.options),reconnect:!busy&&session&&(!!store.activeRemote||!!store.activeLocal?.options),disconnect:!busy&&connected.value,properties:profile,close:session&&!busy,'close-all':store.tabs.length>0,'close-ended':store.tabs.some(id=>!store.running(id)),files:supportsFiles.value,find:terminal,copy:terminal&&!!terminalSelection.value[store.activeID!],paste:terminal&&connected.value&&!store.transferCounts[store.activeID!+':terminal'],'select-all':terminal,'zoom-in':terminal,'zoom-out':terminal,'zoom-reset':terminal}
})
const contextAddress=computed(()=>store.activeRemote?.address||store.activeLocal?.directory||(selected.value?connectionAddress(selected.value):''))
const themes=computed(()=>({common:{primaryColor:preferences.dark?'#78dbbd':'#16775d',primaryColorHover:preferences.dark?'#94e7cd':'#21866b',primaryColorPressed:preferences.dark?'#55c7a6':'#105f49',borderRadius:'4px',fontSize:'13px',fontFamily:'Segoe UI, Microsoft YaHei UI, Microsoft YaHei, sans-serif',bodyColor:preferences.dark?'#181b20':'#f5f6f8',cardColor:preferences.dark?'#22262d':'#ffffff',popoverColor:preferences.dark?'#272c34':'#ffffff'},Button:{fontWeight:'400'}}))
function create(protocol:Protocol='SSH',group=UNGROUPED){editor.value={id:'',name:'',host:'',protocol,port:store.protocols.find(p=>p.id===protocol)?.port??22,username:'',domain:'',group,desktopWidth:0,desktopHeight:0}}
function createInGroup(group:string){create('SSH',group)}
async function restoreLast(){for(const id of store.lastTabs){const p=store.profiles.find(x=>x.id===id);if(!p)continue;if(store.instanceFor(p)?.state==='running')continue;await connect(p)}}
function edit(profile:ConnectionProfile){editor.value={...profile}}
function connect(profile:ConnectionProfile,newInstance=false,target?:string,afterID?:string){
  const existing=store.instanceFor(profile)
  if(!newInstance&&!target&&existing?.state==='running'){store.open(existing.id);return}
  startConnect(profile,{newInstance,target,afterID})
}
function reconnect(remote:RemoteSession){connect(store.profiles.find(p=>p.id===remote.profileID)||remote.profile,false,remote.id)}
async function restart(id:string){const remote=store.remotes.find(s=>s.id===id),local=store.locals.find(s=>s.id===id);if(remote)reconnect(remote);else if(local?.options)await store.openLocal(local.options,id)}
function saved(result:ConnectionSaveResult,start:boolean){editor.value=undefined;search.value='';treeRef.value?.reveal(result.profile.group);notice.value=result.warning||t('editor.savedNotice');if(start)connect(result.profile)}
const confirmation=ref<{title:string;message:string;action:string}>(),confirmBusy=ref(false)
let confirmedAction:(()=>Promise<void>)|undefined
function ask(title:string,message:string,action:string,run:()=>Promise<void>){confirmation.value={title,message,action};confirmedAction=run}
async function confirm(){if(confirmBusy.value||!confirmedAction)return;confirmBusy.value=true;try{await confirmedAction();confirmation.value=undefined}catch(e){store.error=String(e)}finally{confirmBusy.value=false}}
function live(id:string){const remote=store.remotes.find(s=>s.id===id);return remote?remote.state==='running':store.running(id)}
function closeSession(id:string,disconnectOnly=false){
  if(store.remotes.find(s=>s.id===id)?.pending){abortConnect(id);return}
  const run=async()=>{const ok=disconnectOnly?await store.disconnect(id):await store.close(id);if(!ok)throw new Error(store.error||t('common.operationFailed'))}
  if(!live(id)&&!store.transferCount(id)){void run().catch(e=>store.error=String(e));return}
  const transfers=store.transferCount(id)
  ask(t(disconnectOnly?'confirm.disconnectTitle':'confirm.closeTitle',{name:store.tabName(id)}),transfers?t('confirm.transfersRunning',{count:transfers}):t(disconnectOnly?'confirm.disconnectWarning':'confirm.closeWarning'),t(disconnectOnly?'common.disconnect':'confirm.closeSession'),run)
}
function closeGroup(scope:CloseScope,id:string|null){
 const targets=closeTargets(store.tabs,id,scope,live)
 if(!targets.length)return
 if(targets.length===1){closeSession(targets[0]!);return}
 const active=targets.filter(live).length,transfers=targets.reduce((n,id)=>n+store.transferCount(id),0)
 const run=async()=>{for(const target of targets)if(store.tabs.includes(target)&&!await store.close(target))throw new Error(store.error||t('confirm.closeIncomplete'))}
 if(!active&&!transfers){void run().catch(e=>store.error=String(e));return}
 ask(t('confirm.closeManyTitle',{count:targets.length}),t('confirm.closeManyRunning',{count:active})+(transfers?t('confirm.cancelTransfers',{count:transfers}):t('confirm.commandsInterrupted'))+' '+t('confirm.configsKept'),t('confirm.closeManyAction'),run)
}
async function command(key:string,target?:string){
 const id=target||store.activeID,remote=store.remotes.find(s=>s.id===id),local=store.locals.find(s=>s.id===id)
 const profile=remote?(store.profiles.find(p=>p.id===remote.profileID)||remote.profile):target?null:currentProfile.value
 if(!target&&commandEnabled.value[key]===false)return
 try{
  if(key==='new')create()
  else if(key==='local')showLocal.value=true
  else if(key==='connect'){if(remote&&remote.state!=='running')reconnect(remote);else if(profile)connect(profile);else if(local)await restart(local.id)}
  else if(key==='duplicate'){if(remote)connect(remote.profile,true,undefined,remote.id);else if(local?.options)await store.openLocal(local.options,undefined,local.id)}
  else if(key==='reconnect'&&id){const run=()=>restart(id);if(live(id)||store.transferCount(id))ask(t('confirm.reconnectTitle',{name:store.tabName(id)}),t('confirm.reconnectBody')+(store.transferCount(id)?t('confirm.reconnectTransfers',{count:store.transferCount(id)}):'')+t('confirm.period'),t('common.reconnect'),run);else await run()}
  else if(key==='disconnect'&&id)closeSession(id,true)
  else if(key==='properties'&&profile)edit(profile)
  else if(key==='close'&&id)closeSession(id)
  else if(key.startsWith('close-'))closeGroup(key.slice(6) as CloseScope,id)
  else if(key==='home')store.home()
  else if(key==='sidebar')sidebarVisible.value=!sidebarVisible.value
  else if(key==='tree-expand')treeRef.value?.expandAll()
  else if(key==='tree-collapse')treeRef.value?.collapseAll()
  else if(key==='files')filesVisible.value=!filesVisible.value
  else if(key==='settings')settingsOpen.value=true
  else if(key==='configuration')configurationOpen.value=true
  else if(key==='theme')await preferences.save({...preferences.values,theme:preferences.dark?'light':'dark'})
  else if(key==='right-paste')await preferences.save({...preferences.values,rightClickPaste:!rightClickPaste.value})
  else if(key==='help')help.value=true
  else if(key==='diagnostics')diagnostics.value=true
  else if(key==='about')about.value=true
  else if(id&&terminalRefs[id])await terminalRefs[id]!.perform(key as TerminalCommand)
 }catch(e){store.error=String(e)}
}
const contextProfile=ref<ConnectionProfile>(),contextMenu=ref(false),contextX=ref(0),contextY=ref(0)
async function configurationApplied(){
 try{await store.reloadProfiles();if(!await preferences.load())throw new Error(preferences.error);search.value=''}
 catch{store.error=t('configuration.refreshFailed')}
}
const contextOptions=computed(()=>[{label:t('menu.connectActivate'),key:'connect'},{label:t('menu.connectNewTab'),key:'new'},{type:'divider',key:'line'},{label:t('menu.properties'),key:'edit'},{label:t('menu.duplicate'),key:'duplicate'},{label:t('menu.moveToGroup'),key:'move'},{type:'divider',key:'line2'},{label:t('menu.deleteSaved'),key:'delete'}])
function context(event:MouseEvent,p:ConnectionProfile){contextProfile.value=p;contextX.value=event.clientX;contextY.value=event.clientY;contextMenu.value=true}
const moving=ref<ConnectionProfile>(),moveGroup=ref(''),moveBusy=ref(false)
const groupOptions=computed(()=>[...new Set([UNGROUPED,...store.profiles.map(p=>p.group)])].map(value=>({label:groupLabel(value),value})))
async function move(){if(!moving.value||moveBusy.value)return;moveBusy.value=true;try{await store.save({...moving.value,group:moveGroup.value});treeRef.value?.reveal(moveGroup.value);moving.value=undefined}catch(e){store.error=String(e)}finally{moveBusy.value=false}}
function contextAction(key:string){
  contextMenu.value=false;const p=contextProfile.value;if(!p)return
  if(key==='connect')connect(p)
  if(key==='new')connect(p,true)
  if(key==='edit')edit(p)
  if(key==='duplicate')editor.value={...p,id:'',name:p.name.slice(0,74)+t('editor.copySuffix')}
  if(key==='move'){moving.value=p;moveGroup.value=p.group}
  if(key==='delete')ask(t('confirm.deleteTitle'),t('confirm.deleteBody',{name:p.name}),t('confirm.deleteAction'),async()=>{notice.value=await store.removeProfile(p.id)||t('editor.deletedNotice')})
}
function updateState(session:{id:string;state:RemoteSession['state'];detail:string},state:RemoteSession['state'],detail:string){if(store.closing.includes(session.id)||session.detail===DISCONNECTED_BY_USER)return;session.state=state;session.detail=detail}
function shortcuts(event:KeyboardEvent){
  if(document.querySelector('.n-modal')||event.defaultPrevented||event.isComposing||event.keyCode===229)return
  // Remote desktop input stays with the remote OS while its canvas has focus.
  if((event.target as HTMLElement)?.tagName==='CANVAS')return
  if(event.altKey&&!event.ctrlKey&&!event.metaKey&&!event.shiftKey&&/^(Digit|Numpad)[1-9]$/.test(event.code)){const id=store.tabs[Number(event.code.slice(-1))-1];if(id){event.preventDefault();event.stopImmediatePropagation();store.open(id)}return}
  if(event.altKey)return
  const mod=event.ctrlKey||event.metaKey
  if(mod&&event.shiftKey&&event.code==='KeyN'){event.preventDefault();event.stopImmediatePropagation();create()}
  else if(mod&&event.key==='Tab'){event.preventDefault();event.stopImmediatePropagation();const ids=[null,...store.tabs],i=ids.indexOf(store.activeID),id=ids[(i+(event.shiftKey?-1:1)+ids.length)%ids.length];if(id)store.open(id);else store.home()}
  else if(mod&&event.shiftKey&&event.code==='KeyW'&&store.activeID){event.preventDefault();event.stopImmediatePropagation();closeSession(store.activeID)}
  else if(mod&&event.code==='Comma'){event.preventDefault();event.stopImmediatePropagation();settingsOpen.value=true}
  else if(event.key==='F1'){event.preventDefault();event.stopImmediatePropagation();help.value=true}
}
try{sidebarVisible.value=localGet('sidebar')!=='hidden'}catch{}
watch(sidebarVisible,v=>{try{localSet('sidebar',v?'visible':'hidden')}catch{}})
watch(()=>preferences.dark,v=>{document.documentElement.dataset.theme=v?'dark':'light'},{immediate:true})
const systemTheme=window.matchMedia('(prefers-color-scheme: dark)')
function updateSystemTheme(){preferences.systemDark=systemTheme.matches}
updateSystemTheme()
let timer:ReturnType<typeof setTimeout>
watch(notice,v=>{clearTimeout(timer);if(v)timer=setTimeout(()=>notice.value='',6500)})
onMounted(()=>{void store.initialize();void preferences.load();systemTheme.addEventListener('change',updateSystemTheme);window.addEventListener('keydown',shortcuts,true)})
onBeforeUnmount(()=>{clearTimeout(timer);systemTheme.removeEventListener('change',updateSystemTheme);window.removeEventListener('keydown',shortcuts,true)})
</script>
<template>
<n-config-provider :theme="preferences.dark?darkTheme:null" :theme-overrides="themes" :locale="naiveLocale" :date-locale="naiveDateLocale">
<diagnostics-dialog v-if="diagnostics" @close="diagnostics=false"/>
<configuration-dialog v-if="configurationOpen" @close="configurationOpen=false" @applied="configurationApplied"/>
<settings-dialog v-if="settingsOpen" @close="settingsOpen=false" @saved="notice=isDesktop?t('settings.savedDesktop'):t('settings.savedPreview')"/>
<div class="app-shell">
  <app-toolbar :enabled="commandEnabled" :files-visible="filesVisible" :sidebar-visible="sidebarVisible" :dark="preferences.dark" :right-click-paste="rightClickPaste" @command="command"/>
  <div ref="container" class="workspace-layout">
    <aside v-show="sidebarVisible" id="connection-library" class="sidebar" :style="{width:hostWidth+'px'}" :aria-label="t('library.hostTree')">
      <div class="sidebar-content">
        <n-input v-model:value="search" size="small" :placeholder="t('library.search')" :aria-label="t('library.search')" clearable><template #prefix><app-icon name="search"/></template></n-input>
        <session-tree ref="treeRef" :query="search" @connect="connect" @context="context" @create="createInGroup"/>
        <div class="sidebar-footnote">{{t('library.footnote',{count:store.profiles.length})}}</div>
      </div>
    </aside>
    <pane-divider v-model="hostWidth" :min="hostMin" :max="hostMax" :expanded="sidebarVisible" :label="t('library.hostTree')" controls="connection-library" @toggle="sidebarVisible=!sidebarVisible"/>
    <main class="workspace-main">
      <session-tabs @close="id=>closeSession(id)" @create="create" @local="showLocal=true" @command="command"/>
      <div v-if="store.loadError" class="notice-banner"><n-alert type="error" :title="t('library.loadFailedTitle')" role="alert">{{displayError(store.loadError)}}<n-button size="small" :loading="store.loading" @click="store.initialize">{{t('library.reloadSessions')}}</n-button></n-alert></div>
      <div v-if="preferences.error" class="notice-banner"><n-alert type="error" :title="t('settings.loadFailedTitle')">{{displayError(preferences.error)}}<n-button size="small" :loading="preferences.busy" @click="preferences.load">{{t('common.retry')}}</n-button></n-alert></div>
      <div v-if="store.error" class="notice-banner"><n-alert type="error" :title="t('common.operationFailed')" closable @close="store.error=''">{{displayError(store.error)}}<n-button v-if="!store.info" size="small" @click="store.initialize">{{t('common.reload')}}</n-button></n-alert></div>
      <div v-if="notice" class="notice-banner"><n-alert type="info" closable @close="notice=''">{{notice}}</n-alert></div>
      <section v-for="remote in store.remotes" v-show="store.activeID===remote.id" :id="'panel-'+remote.id" :key="remote.slot" class="local-session" role="tabpanel" :aria-labelledby="'tab-'+remote.id">
        <ssh-session-toolbar v-if="remote.protocol==='SSH'&&!remote.pending" :session-i-d="remote.id" :network="remote.profile" :connected="remote.state==='running'" :active="store.activeID===remote.id" :files-open="!!store.filesOpen[remote.id]" :transfers="store.transferCounts[remote.id+':files']||0" :terminal-ready="!!terminalRefs[remote.id]" :busy="store.closing.includes(remote.id)" @toggle-files="store.filesOpen[remote.id]=!store.filesOpen[remote.id]" @command="key=>command(key,remote.id)"/>
        <connect-state-pane v-if="remote.pending&&!['SSH','Telnet','Serial'].includes(remote.protocol)" :session="remote" @retry="retryConnect(remote)" @abort="abortConnect(remote.id)" @edit="edit(store.profiles.find(p=>p.id===remote.profileID)||remote.profile)"/>
        <file-session-pane v-else-if="isFileProtocol(remote.protocol)" :id="remote.id" :protocol="remote.protocol" :active="store.activeID===remote.id" :ended="remote.state==='exited'||remote.state==='failed'" @state="(state,detail)=>updateState(remote,state,detail)" @transfers="count=>store.transferCounts[remote.id+':files']=count" @reconnect="reconnect(remote)"/>
        <desktop-pane global-actions v-else-if="['RDP','VNC'].includes(remote.protocol)" :session="remote" :active="store.activeID===remote.id" @state="(state,detail)=>updateState(remote,state,detail)" @reconnect="reconnect(remote)" @disconnect="closeSession(remote.id,true)" @edit="edit(store.profiles.find(p=>p.id===remote.profileID)||remote.profile)"/>
        <div v-else class="session-stage">
          <div class="terminal-area"><local-terminal-pane global-actions :focus-on-activate="store.focusTarget==='session'" :ref="el=>registerTerminal(remote.id,el)" :preferences="preferences.values" @selection="value=>terminalSelection[remote.id]=value" :session="remote" :dark="preferences.dark" :active="store.activeID===remote.id" :zmodem="remote.protocol==='SSH'&&!remote.pending" @state="(state,detail)=>updateState(remote,state,detail)" @transfers="count=>store.transferCounts[remote.id+':terminal']=count" @reconnect="reconnect(remote)" @edit="edit(store.profiles.find(p=>p.id===remote.profileID)||remote.profile)" @close="closeSession(remote.id)"/></div>
          <pane-divider v-if="remote.protocol==='SSH'" v-model="filesWidth" :min="filesMin" :max="filesMax" side="right" :expanded="!!store.filesOpen[remote.id]" :label="t('files.panel')" :controls="'ssh-files-'+remote.id" @toggle="store.filesOpen[remote.id]=!store.filesOpen[remote.id]"/>
          <aside v-if="remote.protocol==='SSH'&&!remote.pending&&store.filesOpen[remote.id]!==undefined" v-show="store.filesOpen[remote.id]" :id="'ssh-files-'+remote.id" class="ssh-file-side" :style="{width:filesWidth+'px'}"><file-session-pane :id="remote.id" compact :active="store.activeID===remote.id&&!!store.filesOpen[remote.id]" :ended="remote.state==='exited'||remote.state==='failed'" @transfers="count=>store.transferCounts[remote.id+':files']=count" @reconnect="reconnect(remote)"/></aside>
        </div>
      </section>
      <section v-for="local in store.locals" v-show="store.activeID===local.id" :id="'panel-'+local.id" :key="local.id" class="local-session" role="tabpanel" :aria-labelledby="'tab-'+local.id">
        <div class="terminal-area"><local-terminal-pane global-actions :focus-on-activate="store.focusTarget==='session'" :ref="el=>registerTerminal(local.id,el)" :preferences="preferences.values" @selection="value=>terminalSelection[local.id]=value" @reconnect="command('reconnect',local.id)" :session="local" :dark="preferences.dark" :active="store.activeID===local.id" @state="(state,detail)=>updateState(local,state,detail)"/></div>
      </section>
      <session-start v-if="!store.activeID" :profiles="store.profiles" :recent-entries="store.recentEntries" :last-tabs="store.lastTabs" :selected="selected" :running="runningCount" @edit="edit" @connect="connect" @local="showLocal=true" @create="create" @restore="restoreLast"/>
    </main>
  </div>
  <footer class="statusbar"><span><span class="state-dot" :class="store.activeRemote?.state||store.activeLocal?.state||'saved'"/>{{store.loading?t('status.loading'):store.activeRemote?store.tabName(store.activeRemote.id)+' · '+labels[store.activeRemote.state]:store.activeLocal?store.tabName(store.activeLocal.id)+' · '+labels[store.activeLocal.state]:isDesktop?t('status.ready'):t('status.preview')}}</span><span v-if="store.activeID&&contextAddress" class="status-address" :title="contextAddress">{{contextAddress}}</span><span v-if="transferCount">{{t('status.transfers',{count:transferCount})}}</span><span v-else>{{t('status.connections',{count:runningCount})}}</span><button class="status-help" @click="help=true">{{t('status.shortcuts')}}</button></footer>
</div>
<local-terminal-dialog v-if="showLocal" @close="showLocal=false"/>
<remote-connect-dialog v-if="connectDecision" :profile="connectDecision.profile" :identity="connectDecision.identity" :saved="connectDecision.saved" :credential-error="connectDecision.credentialError" @decided="decideConnect" @cancel="cancelConnectDecision"/>
<interactive-challenge-dialog v-if="connectChallenge" :challenge="connectChallenge.prompt" :session-name="connectChallenge.profile.name||connectChallenge.profile.host" @submit="answerConnectChallenge" @cancel="cancelConnectChallenge"/>
<session-editor v-if="editor" :initial="editor" @close="editor=undefined" @saved="saved"/>
<n-dropdown trigger="manual" placement="bottom-start" :x="contextX" :y="contextY" :show="contextMenu" :options="contextOptions" @select="contextAction" @clickoutside="contextMenu=false"/>
<n-modal :show="!!confirmation" preset="dialog" :title="confirmation?.title" :content="confirmation?.message" :positive-text="confirmation?.action" :negative-text="t('common.cancel')" :loading="confirmBusy" :negative-button-props="{disabled:confirmBusy}" :closable="!confirmBusy" :close-on-esc="!confirmBusy" :mask-closable="false" @positive-click="confirm" @negative-click="confirmation=undefined" @close="confirmation=undefined"/>
<n-modal :show="!!moving" preset="card" :title="t('menu.moveToGroupTitle')" style="width:400px;max-width:calc(100vw - 32px)" @update:show="v=>{if(!v&&!moveBusy)moving=undefined}"><label class="group-editor">{{t('library.moveLabel')}}<n-select v-model:value="moveGroup" :options="groupOptions" filterable tag :aria-label="t('library.targetGroup')"/></label><template #footer><div class="modal-footer"><n-button :disabled="moveBusy" @click="moving=undefined">{{t('common.cancel')}}</n-button><n-button type="primary" :loading="moveBusy" @click="move">{{t('common.move')}}</n-button></div></template></n-modal>
<n-modal v-model:show="help" preset="card" :title="t('help.title')" style="width:520px;max-width:calc(100vw - 32px)"><dl class="shortcut-list"><dt>Ctrl / ⌘ + ,</dt><dd>{{t('help.settings')}}</dd><dt>Ctrl / ⌘ + Shift + N</dt><dd>{{t('help.newSession')}}</dd><dt>Ctrl + Tab / Ctrl + Shift + Tab</dt><dd>{{t('help.switchSession')}}</dd><dt>Ctrl / ⌘ + Shift + W</dt><dd>{{t('help.closeSession')}}</dd><dt>Ctrl + Shift + C / V</dt><dd>{{t('help.copyPaste')}}</dd><dt>Ctrl / ⌘ + Shift + F</dt><dd>{{t('help.find')}}</dd><dt>Ctrl / ⌘ + + / - / 0</dt><dd>{{t('help.zoom')}}</dd><dt>Alt + 1…9</dt><dd>{{t('help.altTabs')}}</dd><dt>Ctrl / ⌘ + Shift + E</dt><dd>{{t('help.compose')}}</dd><dt>Ctrl + Alt + Enter</dt><dd>{{t('help.fullscreen')}}</dd><dt>Ctrl + {{t('help.wheel')}}</dt><dd>{{t('help.wheelZoom')}}</dd></dl><p class="form-note">{{t('help.note')}}</p></n-modal>
<n-modal v-model:show="about" preset="card" :title="t('about.title')" style="width:400px;max-width:calc(100vw - 32px)"><p>{{t('about.tagline')}}</p><p class="form-note">{{t('about.version',{version:store.info?.version||'0.1.0'})}}</p><p class="form-note">SSH · SFTP · RDP · VNC · Telnet · Serial · FTP/FTPS · {{t('protocol.local')}}</p></n-modal>
</n-config-provider>
</template>