<script setup lang="ts">
import { computed,onBeforeUnmount,onMounted,ref,watch,nextTick } from 'vue'
import { Terminal, type ILink } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import {SearchAddon} from '@xterm/addon-search'
import {NButton,NInput,NDropdown,NModal} from 'naive-ui'
import type {InputInst} from 'naive-ui'
import '@xterm/xterm/css/xterm.css'
import * as api from '../api'
import {DISCONNECTED_BY_USER,type LocalSession} from '../types'
import ZmodemTransfer from './ZmodemTransfer.vue'
import {multilinePaste} from '../ui/commands'
import type {TerminalCommand} from '../ui/commands'
import {defaultPreferences,terminalAppearance,terminalFontSize,effectiveTerminalSettings} from '../preferences'
import type {Preferences} from '../preferences'
import {useI18n} from 'vue-i18n'
import {Browser} from '@wailsio/runtime'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const props=defineProps<{session:LocalSession;dark:boolean;active:boolean;focusOnActivate?:boolean;zmodem?:boolean;preferences?:Preferences;rightClickPaste?:boolean;globalActions?:boolean}>()
const settings=computed(()=>props.preferences||defaultPreferences())
const effective=computed(()=>effectiveTerminalSettings(settings.value,(props.session as {profile?:{term?:Parameters<typeof effectiveTerminalSettings>[1]}}).profile?.term))
let zoomOffset=0
function zoom(command:string){
 if(!terminal)return
 const base=effective.value.fontSize
 zoomOffset=command==='zoom-reset'?0:Math.min(28,Math.max(10,terminalFontSize(effective.value,zoomOffset)+(command==='zoom-in'?1:-1)))-base
 terminal.options.fontSize=terminalFontSize(effective.value,zoomOffset);void resize()
}
const emit=defineEmits<{state:[state:LocalSession['state'],detail:string];transfers:[count:number];reconnect:[];selection:[value:boolean];edit:[];close:[]}>()
const searchAddon=new SearchAddon(),searchOpen=ref(false),query=ref(''),searchInput=ref<InputInst>(),searchResult=ref(''),feedback=ref('')
async function openSearch(){searchOpen.value=true;await nextTick();searchInput.value?.focus()}
function find(previous=false){if(!query.value){searchResult.value='';return};const found=previous?searchAddon.findPrevious(query.value):searchAddon.findNext(query.value);searchResult.value=found?'':t('localTerminal.noMatch')}
function searchFieldKeys(event:KeyboardEvent){if(event.key==='Enter'){event.preventDefault();find(event.shiftKey)}else if(event.key==='Escape'){event.stopPropagation();searchOpen.value=false;terminal?.focus()}}
function searchKeys(event:KeyboardEvent){
 if(event.isComposing||event.keyCode===229||event.altKey)return
 const mod=event.ctrlKey||event.metaKey
 if(mod&&event.shiftKey&&event.code==='KeyF'){event.preventDefault();event.stopImmediatePropagation();void openSearch()}
 else if(mod&&event.shiftKey&&event.code==='KeyE'){event.preventDefault();event.stopImmediatePropagation();composeOpen.value=!composeOpen.value}
 else if(mod&&['Equal','Minus','Digit0','NumpadAdd','NumpadSubtract'].includes(event.code)){event.preventDefault();event.stopImmediatePropagation();zoom(event.code==='Digit0'?'zoom-reset':['Minus','NumpadSubtract'].includes(event.code)?'zoom-out':'zoom-in')}
}
const element=ref<HTMLDivElement|null>(null)
const transferring=ref(false),finished=ref(false)
const composeOpen=ref(false),composeText=ref(''),composeHistory=ref<string[]>([]),composeIndex=ref(-1)
const locked=ref(false),logging=ref(false)
const blockRect=ref<Record<string,string>|null>(null)
let blockDrag:{row:number;col:number}|undefined,blockCell={w:8,h:16}
const hasSelection=ref(false),contextOpen=ref(false),contextX=ref(0),contextY=ref(0),pasteText=ref(''),pasteOpen=ref(false)
const isLocal=computed(()=>'options' in props.session)
const pending=computed(()=>!!(props.session as {pending?:boolean}).pending)
const ready=computed(()=>isLocal.value?(props.session.state==='starting'||props.session.state==='running'):(props.session.state==='running'&&!pending.value))
const writable=computed(()=>ready.value&&!finished.value&&!transferring.value&&props.session.state!=='failed'&&props.session.state!=='exited')
function addressText(){return (props.session as {address?:string}).address||props.session.name}
function writeLine(text:string,kind:'info'|'ok'|'red'){if(!terminal)return;terminal.writeln((kind==='red'?'\x1b[31m':kind==='ok'?'\x1b[32m':'\x1b[36m')+text+'\x1b[0m')}
const contextOptions=computed(()=>[
 {label:t('localTerminal.copy'),key:'copy',disabled:!hasSelection.value},{label:t('localTerminal.paste'),key:'paste',disabled:!writable.value},{type:'divider',key:'line'},
 {label:t('localTerminal.selectAll'),key:'select-all'},{label:t('localTerminal.find'),key:'find'},{type:'divider',key:'line2'},
 {label:t('localTerminal.compose'),key:'compose'},{label:logging.value?t('localTerminal.stopLog'):t('localTerminal.startLog'),key:'log'},{type:'divider',key:'line3'},
 {label:t('localTerminal.zoomIn'),key:'zoom-in'},{label:t('localTerminal.zoomOut'),key:'zoom-out'},{label:t('localTerminal.zoomReset'),key:'zoom-reset'}
])
function reviewPaste(text:string){
 if(disposed||ended||!writable.value||!props.active||!text||document.hidden||document.querySelector('.n-modal'))return
 if(new TextEncoder().encode(text).length>262144){feedback.value=t('localTerminal.pasteTooLarge');return}
 if(settings.value.confirmMultilinePaste&&multilinePaste(text)){pasteText.value=text;pasteOpen.value=true}
 else{terminal?.paste(text);focusTerminal()}
}
function applyPaste(){const text=pasteText.value;pasteOpen.value=false;pasteText.value='';if(!disposed&&!ended&&writable.value&&props.active){terminal?.paste(text);focusTerminal()}}
function cancelPaste(){pasteOpen.value=false;pasteText.value='';focusTerminal()}
function pasted(event:ClipboardEvent){event.preventDefault();event.stopPropagation();reviewPaste(event.clipboardData?.getData('text/plain')||'')}
async function perform(command:TerminalCommand){
 if(!terminal||disposed)return
 contextOpen.value=false
 if(command==='copy'){const selection=terminal.getSelection();if(selection)try{await navigator.clipboard.writeText(selection)}catch{feedback.value=t('localTerminal.clipboardUnavailable')}}
 else if(command==='paste'){if(!writable.value||!props.active)return;const generation=inputGeneration;try{const text=await navigator.clipboard.readText();if(generation===inputGeneration)reviewPaste(text)}catch{if(!disposed&&generation===inputGeneration)feedback.value=t('localTerminal.clipboardUnavailable')}}
 else if(command==='select-all')terminal.selectAll()
 else if(command==='find')await openSearch()
 else if(command==='compose'){composeOpen.value=!composeOpen.value}
 else if(command==='log'){void toggleLog()}
 else if(command==='clear'){terminal.clear();searchAddon.clearDecorations();searchResult.value='';if(props.active)terminal.focus()}
 else if(['zoom-in','zoom-out','zoom-reset'].includes(command)){zoom(command);if(props.active)terminal.focus()}
}
function context(event:MouseEvent){event.preventDefault();event.stopPropagation();if((props.preferences?settings.value.rightClickPaste:props.rightClickPaste)&&!event.ctrlKey&&!event.shiftKey&&!event.metaKey){void perform('paste');return}contextX.value=event.clientX;contextY.value=event.clientY;contextOpen.value=true}
function contextKeyboard(event:KeyboardEvent){if(event.key!=='ContextMenu'&&!(event.shiftKey&&event.key==='F10'))return;event.preventDefault();event.stopImmediatePropagation();const rect=element.value?.getBoundingClientRect();if(rect){contextX.value=rect.left+16;contextY.value=rect.top+24;contextOpen.value=true}}
function openUrl(url:string){if(api.isDesktop)void Browser.OpenURL(url);else window.open(url,'_blank','noopener')}
function sendCompose(){const text=composeText.value;if(!text||!writable.value)return;input(new TextEncoder().encode(text+'\r'));composeHistory.value=[text,...composeHistory.value.filter(x=>x!==text)].slice(0,20);composeIndex.value=-1;composeText.value=''}
function composeKeys(event:KeyboardEvent){
 if(event.key==='Enter'&&!event.shiftKey){event.preventDefault();sendCompose()}
 else if(event.key==='Escape'){event.stopPropagation();composeOpen.value=false}
 else if(event.key==='ArrowUp'&&!composeText.value&&composeHistory.value.length){event.preventDefault();composeIndex.value=Math.min(composeIndex.value+1,composeHistory.value.length-1);composeText.value=composeHistory.value[composeIndex.value]}
 else if(event.key==='ArrowDown'&&composeIndex.value>=0){event.preventDefault();composeIndex.value--;composeText.value=composeIndex.value<0?'':composeHistory.value[composeIndex.value]}
}
async function toggleLog(){
 if(logging.value){try{await api.stopTerminalLog(props.session.id)}catch(e){feedback.value=String(e)}logging.value=false;return}
 try{const path=await api.chooseTerminalLogPath(props.session.name+'.log');if(!path)return;await api.startTerminalLog(props.session.id,path);logging.value=true}catch(e){feedback.value=String(e).replace(/^Error:\s*/,'')}
}
function blockCellMetrics(){const row=element.value?.querySelector('.xterm-rows > div') as HTMLElement|null;const span=row?.querySelector('span') as HTMLElement|null;if(row&&span){const r=row.getBoundingClientRect(),c=span.getBoundingClientRect();if(r.height>0&&c.width>0)blockCell={w:c.width,h:r.height}}}
function blockPoint(event:PointerEvent){const screen=element.value?.querySelector('.xterm-screen')?.getBoundingClientRect();if(!screen||!terminal)return undefined;blockCellMetrics();return{row:Math.floor((event.clientY-screen.top)/blockCell.h)+terminal.buffer.active.viewportY,col:Math.floor((event.clientX-screen.left)/blockCell.w)}}
function blockDown(event:PointerEvent){if(!event.altKey||!terminal||disposed)return;const p=blockPoint(event);if(!p)return;event.preventDefault();event.stopPropagation();blockDrag=p;element.value?.setPointerCapture(event.pointerId);blockRect.value=null}
function blockMove(event:PointerEvent){if(!blockDrag||!terminal)return;const p=blockPoint(event);if(!p)return;const host=element.value!.getBoundingClientRect(),screen=element.value!.querySelector('.xterm-screen')!.getBoundingClientRect();const r0=Math.min(blockDrag.row,p.row),r1=Math.max(blockDrag.row,p.row),c0=Math.min(blockDrag.col,p.col),c1=Math.max(blockDrag.col,p.col);blockRect.value={left:(screen.left-host.left+c0*blockCell.w)+'px',top:(screen.top-host.top+(r0-terminal.buffer.active.viewportY)*blockCell.h)+'px',width:((c1-c0+1)*blockCell.w)+'px',height:((r1-r0+1)*blockCell.h)+'px'}}
function blockUp(event:PointerEvent){if(!blockDrag||!terminal)return;const p=blockPoint(event);const start=blockDrag;blockDrag=undefined;blockRect.value=null;if(!p)return;const r0=Math.min(start.row,p.row),r1=Math.max(start.row,p.row),c0=Math.min(start.col,p.col),c1=Math.max(start.col,p.col);const lines:string[]=[];for(let r=r0;r<=r1;r++){const line=terminal.buffer.active.getLine(r);if(line)lines.push(line.translateToString(true).slice(c0,c1+1))}const text=lines.join('\n');if(text.trim()){navigator.clipboard.writeText(text).then(()=>{feedback.value=t('localTerminal.blockCopied',{lines:lines.length})}).catch(()=>{feedback.value=t('localTerminal.clipboardUnavailable')})}}
defineExpose({perform,wheelZoom})
function wheelZoom(event:WheelEvent){if(!event.ctrlKey||disposed||!terminal)return;event.preventDefault();zoom(event.deltaY<0?'zoom-in':'zoom-out')}
function transferBusy(busy:boolean){emit('transfers',busy?1:0);if(transferring.value===busy)return;transferring.value=busy;if(terminal)terminal.options.disableStdin=busy||ended||!ready.value;if(busy){inputs=[];pendingBytes=0;inputGeneration++}else if(!ended&&ready.value)focusTerminal()}
let terminal:Terminal|undefined,observer:ResizeObserver|undefined,frame=0,disposed=false,ended=false
let inputGeneration=0
function invalidateInput(){inputGeneration++}
function focusTerminal(){if(!disposed&&props.active&&!document.hidden&&!document.querySelector('.n-modal'))terminal?.focus()}
const fit=new FitAddon()
let inputs:Uint8Array[]=[],pendingBytes=0,writing=false
let resizing=false,requestedSize:{cols:number;rows:number}|undefined
let finishWrite:(()=>void)|undefined
function palette(){return props.dark?{background:'#0e1418',foreground:'#d5e0e7',cursor:'#78dbbd'}:{background:'#fcfdfd',foreground:'#273c48',cursor:'#16775d'}}
function fail(error:unknown){if(disposed||ended)return;ended=true;finished.value=true;inputs=[];pendingBytes=0;terminal!.options.disableStdin=true;writeLine(localizedError(String(error),t,te),'red');emit('state','failed',String(error));void api.closeTerminal(props.session.id).catch(()=>{})}
async function drainInput(){
  if(writing)return;writing=true
  const id=props.session.id
  try{while(inputs.length&&!disposed&&!ended&&!transferring.value&&props.session.id===id){const data=inputs.shift()!;await api.writeTerminal(id,btoa(String.fromCharCode(...data)));pendingBytes=Math.max(0,pendingBytes-data.length)}}
  catch(e){if(props.session.id===id)fail(e)}finally{writing=false}
}
function input(data:Uint8Array){
  if(disposed||ended||transferring.value||!ready.value)return
  if(pendingBytes+data.length>262144){terminal?.writeln('\r\n'+t('localTerminal.inputOverflow'));return}
  pendingBytes+=data.length
  for(let i=0;i<data.length;i+=16384)inputs.push(data.slice(i,i+16384))
  void drainInput()
}
async function resize(){
  if(disposed||!terminal||!props.active||!element.value?.clientWidth||!element.value?.clientHeight)return
  fit.fit();if(ended||!ready.value)return
  requestedSize={cols:Math.min(500,Math.max(2,terminal!.cols)),rows:Math.min(300,Math.max(1,terminal!.rows))}
  if(terminal!.cols!==requestedSize.cols||terminal!.rows!==requestedSize.rows)terminal!.resize(requestedSize.cols,requestedSize.rows)
  if(resizing)return;resizing=true
  try{while(requestedSize&&!disposed&&!ended){const size=requestedSize;requestedSize=undefined;await api.resizeTerminal(props.session.id,size.cols,size.rows)}}
  catch(e){if(!ended&&!disposed)fail(e)}finally{resizing=false}
}
let pumpGen=0
function startPump(){const gen=++pumpGen;void pump(gen)}
function stopPump(){pumpGen++}
function beginLive(){ended=false;finished.value=false;inputs=[];pendingBytes=0;if(terminal)terminal.options.disableStdin=false;emit('state','running','');startPump();void resize()}
async function pump(gen:number){
  try{
    while(!disposed&&!ended&&gen===pumpGen){
      const output=await api.readTerminal(props.session.id)
      if(disposed||ended||gen!==pumpGen)return
      if(output.data){const bytes=Uint8Array.from(atob(output.data),c=>c.charCodeAt(0));await new Promise<void>(resolve=>{finishWrite=resolve;terminal!.write(bytes,resolve)});finishWrite=undefined;if(disposed)return}
      if(output.exited){ended=true;finished.value=true;terminal!.options.disableStdin=true;const detail=output.error||t('localTerminal.exitCode',{code:output.exitCode});if(output.error)writeLine(localizedError(output.error,t,te),'red');else terminal!.writeln('\r\n'+t('localTerminal.processExited',{detail}));emit('state',output.error?'failed':'exited',detail)}
    }
  }catch(e){if(gen===pumpGen)fail(e)}
}
onMounted(()=>{
  terminal=new Terminal({...terminalAppearance(effective.value),scrollback:effective.value.scrollback,theme:palette(),allowProposedApi:false})
  terminal.loadAddon(fit);terminal.loadAddon(searchAddon);terminal.open(element.value!)
  terminal.onData(data=>input(new TextEncoder().encode(data)))
  terminal.onBinary(data=>input(Uint8Array.from(data,c=>c.charCodeAt(0))))
  terminal.onSelectionChange(()=>{hasSelection.value=terminal!.hasSelection();emit('selection',hasSelection.value);if(settings.value.copyOnSelect&&hasSelection.value){const selection=terminal!.getSelection();if(selection)navigator.clipboard.writeText(selection).catch(()=>{})}})
  // Leave Ctrl+C to the shell. Explicit terminal copy/paste shortcuts only.
  terminal.attachCustomKeyEventHandler(event=>{
    if(event.isComposing||event.keyCode===229)return true
    const copy=(event.ctrlKey&&event.shiftKey&&event.code==='KeyC')||(event.metaKey&&event.code==='KeyC')
    const paste=(event.ctrlKey&&event.shiftKey&&event.code==='KeyV')||(event.metaKey&&event.code==='KeyV')||(event.shiftKey&&event.code==='Insert')
    if(!copy&&!paste)return true
    if(event.type==='keydown'){event.preventDefault();void perform(copy?'copy':'paste')}
    return false
  })
  terminal.registerLinkProvider({provideLinks:(y,callback)=>{
  if(!settings.value.urlLinks){callback(undefined);return}
  const line=terminal!.buffer.active.getLine(y);if(!line){callback(undefined);return}
  const text=line.translateToString(true);const re=/https?:\/\/[^\s<>"')\]]+/g;const links:ILink[]=[];let m:RegExpExecArray|null
  while((m=re.exec(text))){const start=m.index,end=start+m[0].length,url=m[0];links.push({range:{start:{x:start+1,y},end:{x:end,y}},text:url,decorations:{pointerCursor:true,underline:true},activate:()=>openUrl(url)})}
  callback(links.length?links:undefined)
 }})
 terminal.onScroll(()=>{const b=terminal!.buffer.active;locked.value=b.viewportY<b.baseY})
 element.value!.addEventListener('pointerdown',blockDown)
 element.value!.addEventListener('pointermove',blockMove)
 element.value!.addEventListener('pointerup',blockUp)
 observer=new ResizeObserver(()=>{cancelAnimationFrame(frame);frame=requestAnimationFrame(()=>void resize())});observer.observe(element.value!)
  window.addEventListener('blur',invalidateInput)
  terminal.options.disableStdin=!ready.value
  if(pending.value){writeLine(t('localTerminal.connectingLine',{address:addressText()}),'info');if(props.session.state==='failed')writeLine(localizedError(props.session.detail,t,te),'red');else if(props.session.detail&&props.session.detail.startsWith('connect.stage'))writeLine(t(props.session.detail),'info')}
  if(ready.value)beginLive()
  if(props.focusOnActivate!==false)focusTerminal()
})
watch(()=>props.dark,()=>{if(terminal)terminal.options.theme=palette()})
watch(()=>terminalAppearance(effective.value,zoomOffset),appearance=>{if(terminal){Object.assign(terminal.options,appearance);void resize()}},{deep:true})
watch(()=>props.active,()=>inputGeneration++,{flush:'sync'})
watch(()=>[props.active,props.focusOnActivate],async()=>{if(props.active){await nextTick();void resize();if(props.focusOnActivate!==false)focusTerminal()}else{contextOpen.value=false;pasteOpen.value=false;pasteText.value=''}})
watch(writable,value=>{if(!value){pasteOpen.value=false;pasteText.value=''}})
watch(finished,value=>{if(value&&logging.value){void api.stopTerminalLog(props.session.id).catch(()=>{});logging.value=false}})
watch(()=>props.session.detail,detail=>{
 if(detail===DISCONNECTED_BY_USER){ended=true;finished.value=true;inputs=[];pendingBytes=0;if(terminal){terminal.options.disableStdin=true;writeLine(t('status.disconnectedByUser'),'info')}return}
 if(pending.value&&detail&&detail.startsWith('connect.stage'))writeLine(t(detail),'info')
})
watch(()=>props.session.state,state=>{if(state==='failed'&&pending.value)writeLine(localizedError(props.session.detail,t,te),'red');else if(state==='starting'&&pending.value)writeLine(t('localTerminal.connectingLine',{address:addressText()}),'info')})
watch(ready,(value,old)=>{
 if(value){if(!isLocal.value&&old===false)writeLine(t('localTerminal.establishedLine',{address:addressText()}),'ok');beginLive()}
 else{stopPump();if(terminal)terminal.options.disableStdin=true}
})
onBeforeUnmount(()=>{disposed=true;inputGeneration++;window.removeEventListener('blur',invalidateInput);observer?.disconnect();cancelAnimationFrame(frame);finishWrite?.();terminal?.dispose()})
</script>
<template><div class="live-terminal" @keydown.capture="searchKeys">
<div v-if="searchOpen" class="terminal-search"><n-input ref="searchInput" v-model:value="query" size="small" :placeholder="t('localTerminal.searchPlaceholder')" :aria-label="t('localTerminal.searchPlaceholder')" @keydown="searchFieldKeys"/><n-button size="tiny" @click="find(true)">{{t('localTerminal.searchPrev')}}</n-button><n-button size="tiny" @click="find()">{{t('localTerminal.searchNext')}}</n-button><n-button size="tiny" :aria-label="t('localTerminal.closeSearchAria')" @click="searchOpen=false;terminal?.focus()">{{t('common.close')}}</n-button><span>{{searchResult}}</span></div>
<div v-if="session.state==='failed'||session.state==='exited'" class="terminal-notice" role="status"><span>{{session.state==='failed'?t('localTerminal.connectionLost'):t('localTerminal.sessionEnded')}}</span><n-button size="small" @click="emit('reconnect')">{{pending&&session.state==='failed'?t('common.reconnect'):t('localTerminal.reopen')}}</n-button><template v-if="pending&&session.state==='failed'"><n-button size="small" @click="emit('edit')">{{t('toolbar.properties')}}</n-button><n-button size="small" @click="emit('close')">{{t('common.close')}}</n-button></template><details v-if="session.detail&&session.detail!==DISCONNECTED_BY_USER"><summary>{{t('common.details')}}</summary>{{localizedError(session.detail,t,te)}}</details></div>
<div v-if="feedback" class="terminal-notice" role="alert">{{feedback}}<n-button size="tiny" @click="feedback=''">{{t('common.close')}}</n-button></div>
<div ref="element" class="terminal-host" :aria-label="t('localTerminal.sessionAria',{name:session.name})" @contextmenu.capture="context" @keydown.capture="contextKeyboard" @paste.capture="pasted" @wheel="wheelZoom"></div>
<div v-if="blockRect" class="terminal-block-overlay" :style="blockRect"/>
<button v-if="locked" class="terminal-scrolllock" @click="terminal?.scrollToBottom()">{{t('localTerminal.scrollLocked')}} · {{t('localTerminal.jumpBottom')}}</button>
<span v-if="logging" class="terminal-logchip">{{t('localTerminal.logging')}}</span>
<div v-if="composeOpen" class="terminal-compose"><n-input type="textarea" v-model:value="composeText" :autosize="{minRows:1,maxRows:6}" :placeholder="t('localTerminal.composePlaceholder')" :aria-label="t('localTerminal.compose')" @keydown="composeKeys"/><n-button size="small" type="primary" :disabled="!writable" @click="sendCompose">{{t('localTerminal.composeSend')}}</n-button><n-button size="small" quaternary :aria-label="t('localTerminal.composeClose')" @click="composeOpen=false">{{t('common.close')}}</n-button></div>
<button v-if="!searchOpen" class="terminal-compose-toggle" :title="t('localTerminal.composeToggle')" @click="composeOpen=!composeOpen">{{t('localTerminal.compose')}}</button>
<button v-if="!searchOpen&&!globalActions" class="terminal-find" :title="t('localTerminal.searchTitle')" @click="openSearch">{{t('localTerminal.findButton')}}</button>
<zmodem-transfer v-if="zmodem" :session-i-d="session.id" :active="active" :ended="finished" @busy="transferBusy"/>
<n-dropdown trigger="manual" :show="contextOpen" :x="contextX" :y="contextY" :options="contextOptions" @select="key=>perform(key as TerminalCommand)" @clickoutside="contextOpen=false"/>
<n-modal :show="pasteOpen" preset="card" :title="t('localTerminal.pasteTitle')" style="width:560px;max-width:calc(100vw - 32px)" :mask-closable="false" @update:show="v=>{if(!v)cancelPaste()}"><p class="paste-description">{{t('localTerminal.pasteWarning',{name:session.name})}}</p><n-input type="textarea" :value="pasteText.slice(0,12000)" readonly :autosize="{minRows:3,maxRows:10}" :aria-label="t('localTerminal.pastePreviewAria')"/><p v-if="pasteText.length>12000" class="paste-description">{{t('localTerminal.pastePreviewLimit',{count:pasteText.length})}}</p><template #footer><div class="modal-footer" style="margin-top:0"><n-button @click="cancelPaste">{{t('common.cancel')}}</n-button><n-button type="primary" :disabled="!writable" @click="applyPaste">{{t('localTerminal.pasteConfirm')}}</n-button></div></template></n-modal>
</div></template>
<style scoped>.live-terminal{position:relative;display:flex;flex-direction:column;flex:1;min-height:0;min-width:0;height:100%;width:100%}.live-terminal>.terminal-host{flex:1;min-height:0}.terminal-search,.terminal-notice{display:flex;align-items:center;flex-wrap:wrap;gap:8px;padding:8px;background:var(--surface);color:var(--muted);font-size:12px;margin-bottom:6px}.terminal-search>.n-input{width:220px}.terminal-notice details{overflow-wrap:anywhere}.terminal-find{position:absolute;top:4px;right:16px;border:1px solid var(--line);border-radius:3px;background:var(--surface);color:var(--muted);padding:4px 8px;font-size:12px;opacity:0}.live-terminal:hover .terminal-find,.terminal-find:focus-visible{opacity:1}.terminal-compose{display:flex;gap:8px;align-items:flex-end;padding:8px;background:var(--surface);border-top:1px solid var(--line)}.terminal-compose>.n-input{flex:1}.terminal-compose-toggle{position:absolute;top:4px;right:86px;border:1px solid var(--line);border-radius:3px;background:var(--surface);color:var(--muted);padding:4px 8px;font-size:12px;opacity:0}.live-terminal:hover .terminal-compose-toggle,.terminal-compose-toggle:focus-visible{opacity:1}.terminal-scrolllock{position:absolute;bottom:12px;right:16px;border:1px solid var(--line);border-radius:3px;background:var(--surface);color:var(--muted);padding:4px 8px;font-size:12px}.terminal-logchip{position:absolute;top:4px;right:150px;color:#d03050;font-size:12px;padding:4px 8px}.terminal-block-overlay{position:absolute;border:1px solid #18a058;background:rgba(24,160,88,.15);pointer-events:none}</style>

<style scoped>.paste-description{font-size:13px;line-height:1.7;color:var(--muted);margin-bottom:12px}</style>
