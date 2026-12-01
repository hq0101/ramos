<script setup lang="ts">
import {computed,nextTick,onMounted,onBeforeUnmount,ref,watch} from 'vue'
import {NButton,NInput,NPopover} from 'naive-ui'
import type {InputInst} from 'naive-ui'
import * as api from '../api'
import {desktopKey,desktopCombo,isSystemCombo,comboAllowed} from '../desktopKeys'
import {desktopDisconnect,desktopDisplaySize,desktopPoint,shouldAutoClipboard} from '../desktopView'
import type {DesktopViewMode} from '../desktopView'
import type {RemoteSession,DesktopInput} from '../types'
import {DISCONNECTED_BY_USER} from '../types'
import ProtocolIcon from './ProtocolIcon.vue'
import AppIcon from './AppIcon.vue'
import {useI18n} from 'vue-i18n'
import {localizedError} from '../i18n/errors'
import {usePreferences} from '../stores/preferences'
const {t,te}=useI18n()

const props=defineProps<{session:RemoteSession;active:boolean;globalActions?:boolean}>()
const emit=defineEmits<{state:[state:RemoteSession['state'],detail:string];reconnect:[];edit:[];disconnect:[]}>()
const canvas=ref<HTMLCanvasElement>(),viewport=ref<HTMLDivElement>()
const textInput=ref<InputInst>(),textTrigger=ref<InstanceType<typeof NButton>>()
const error=ref(''),received=ref(false),ended=ref(false),text=ref(''),sendingText=ref(false),showText=ref(false)
const mode=ref<DesktopViewMode>('fit')
const showClipboard=ref(false),clipboardBusy=ref(false),clipboardMessage=ref('')
const preferences=usePreferences()
const root=ref<HTMLDivElement>(),fullscreen=ref(false),barPinned=ref(false),barVisible=ref(false),showKeys=ref(false)
const viewOnly=ref(false),lastAutoClipboard=ref('')
const cursorCanvas=ref<HTMLCanvasElement>()
let cursorBitmap:ImageBitmap|null=null,cursorHot={x:0,y:0},cursorVisible=false
let autoClipboardTimer:ReturnType<typeof setInterval>|undefined
let barTimer:ReturnType<typeof setTimeout>|undefined
async function clipboard(action:'read'|'publish',silent=false){
 if(!canInteract.value||!props.active||clipboardBusy.value)return
 clipboardBusy.value=true;clipboardMessage.value=''
 try{const value=await api.desktopClipboard(props.session.id,action);if(disposed||!props.active||disconnected.value)return;if(action==='read')await api.setLocalClipboard(value);if(!silent)clipboardMessage.value=action==='read'?t('desktopView.clipboardCopied'):props.session.protocol==='VNC'?t('desktopView.clipboardSentVnc'):t('desktopView.clipboardSent')}catch(e){if(!disposed)clipboardMessage.value=String(e).replace(/^Error:\s*/,'')}finally{clipboardBusy.value=false}
}
const remoteSize=ref({width:0,height:0}),viewportSize=ref({width:0,height:0})
const disconnected=computed(()=>ended.value||['failed','exited'].includes(props.session.state))
const canInteract=computed(()=>received.value&&!disconnected.value)
const inputAllowed=computed(()=>canInteract.value&&!viewOnly.value)
const failure=computed(()=>props.session.detail===DISCONNECTED_BY_USER?{title:t('desktopView.disconnected'),message:t('desktopView.reconnectHere'),detail:t('session.disconnectedByUser')}:desktopDisconnect(error.value||props.session.detail,props.session.protocol,t))
const displaySize=computed(()=>desktopDisplaySize(remoteSize.value.width,remoteSize.value.height,viewportSize.value.width,viewportSize.value.height,mode.value))
const canvasStyle=computed(()=>({width:displaySize.value.width+'px',height:displaySize.value.height+'px'}))
const resolution=computed(()=>remoteSize.value.width?`${remoteSize.value.width} × ${remoteSize.value.height}`:t('desktopView.waitingFrame'))
const scaleLabel=computed(()=>remoteSize.value.width?`${Math.round(displaySize.value.width/remoteSize.value.width*100)}%`:'')
let disposed=false,after=0n,controller=new AbortController(),writing=false,queue:DesktopInput[]=[],pointer={x:0,y:0},frame=0
let observer:ResizeObserver|undefined
const held=new Map<string,{key:number;extended:boolean}>(),buttons=new Set<number>()

watch(disconnected,value=>{if(value){showClipboard.value=false;clipboardMessage.value=''}})
function fail(e:unknown) {
  if(disposed||ended.value)return
  ended.value=true
  error.value=desktopDisconnect(e,props.session.protocol,t).detail
  queue=[];held.clear();buttons.clear();cancelAnimationFrame(frame);frame=0;showText.value=false
  emit('state','failed',error.value)
  controller.abort()
  void api.closeRemote(props.session.id).catch(()=>{})
}
async function drain() {
  if(writing)return
  writing=true
  try {while(queue.length&&!ended.value)await api.sendDesktopInput(props.session.id,queue.shift()!)}
  catch(e){fail(e)}finally{writing=false}
}
function send(v:Partial<DesktopInput>&{kind:string}) {
  if(disposed||disconnected.value)return
  if(queue.length>=256){fail(t('desktopView.inputBacklog'));return}
  const input={x:0,y:0,button:0,down:false,key:0,extended:false,delta:0,text:'',...v}
  if(v.kind==='move'&&queue.at(-1)?.kind==='move')queue[queue.length-1]=input
  else queue.push(input)
  void drain()
}
function point(event:PointerEvent|WheelEvent) {
  const c=canvas.value
  if(!inputAllowed.value||!c)return false
  const mapped=desktopPoint(event.clientX,event.clientY,c.getBoundingClientRect(),c.width,c.height)
  if(!mapped)return false
  pointer=mapped
  drawCursor()
  return true
}
function move(event:PointerEvent) {
  if(!point(event)||frame)return
  frame=requestAnimationFrame(()=>{frame=0;send({kind:'move',...pointer})})
}
function button(event:PointerEvent,down:boolean) {
  if(!point(event))return
  event.preventDefault();canvas.value?.focus()
  const button=[1,3,2][event.button]
  if(!button)return
  if(down){buttons.add(button);canvas.value?.setPointerCapture(event.pointerId)}
  else {buttons.delete(button);if(!buttons.size&&canvas.value?.hasPointerCapture(event.pointerId))canvas.value.releasePointerCapture(event.pointerId)}
  send({kind:'button',button,down,...pointer})
}
function key(event:KeyboardEvent,down:boolean) {
  if(event.ctrlKey&&event.altKey&&event.code==='Enter'){if(down){event.preventDefault();void toggleFullscreen()}return}
  if(!inputAllowed.value||event.isComposing)return
  if(!comboAllowed(preferences.values.desktopKeys,fullscreen.value,isSystemCombo(event)))return
  const value=held.get(event.code)||desktopKey(props.session.protocol,event)
  if(!value)return
  event.preventDefault()
  if(down)held.set(event.code,value);else held.delete(event.code)
  send({kind:'key',...value,down})
}
function release() {
  cancelAnimationFrame(frame);frame=0
  for(const value of held.values())send({kind:'key',...value,down:false})
  held.clear()
  for(const button of buttons)send({kind:'button',button,down:false,...pointer})
  buttons.clear()
}
function wheel(event:WheelEvent) {
  if(!point(event))return
  event.preventDefault();send({kind:'wheel',delta:event.deltaY<0?120:-120,...pointer})
}
async function sendText() {
  if(!text.value||!inputAllowed.value||sendingText.value)return
  sendingText.value=true
  try {
    await api.sendDesktopInput(props.session.id,{kind:'text',text:text.value,x:0,y:0,button:0,down:false,key:0,extended:false,delta:0})
    text.value='';showText.value=false
    await nextTick()
    if(props.active&&canInteract.value)canvas.value?.focus()
  }catch(e){fail(e)}finally{sendingText.value=false}
}
function dismissText() {showText.value=false;textTrigger.value?.$el.focus()}
watch(showText,async show=>{if(show){await nextTick();textInput.value?.focus()}})
function measure() {
  const el=viewport.value
  if(el&&el.clientWidth&&el.clientHeight)viewportSize.value={width:el.clientWidth,height:el.clientHeight}
}
async function changeMode(value:DesktopViewMode) {
  release();mode.value=value
  await nextTick()
  viewport.value?.scrollTo({left:0,top:0});measure()
}
async function pump() {
  try {
    const transport=await api.getDesktopTransport(props.session.id)
    while(!disposed&&!ended.value) {
      if(!props.active){await new Promise(r=>setTimeout(r,200));continue}
      const response=await fetch(transport.url+'?after='+after,{headers:{Authorization:'Bearer '+transport.token},cache:'no-store',signal:controller.signal})
      if(response.status===204)continue
      if(!response.ok)throw new Error(await response.text())
      const b=await response.arrayBuffer()
      if(disposed)return
      const view=new DataView(b)
      if(b.byteLength<29||view.getUint32(0)!==0x58443031)throw new Error(t('desktopView.invalidFrameData'))
      const width=view.getUint32(4),height=view.getUint32(8),x=view.getUint32(12),y=view.getUint32(16)
      if(!width||!height||width>8192||height>8192||width*height>16000000)throw new Error(t('desktopView.invalidFrameSize'))
      const cursorLen=view.getUint32(28)
      if(b.byteLength<32+cursorLen)throw new Error(t('desktopView.invalidFrameData'))
      let off=32
      if(cursorLen>0){
        const cv=new DataView(b,32,cursorLen)
        if(cv.getUint32(0)===0x58433031){
          cursorHot={x:cv.getUint16(5),y:cv.getUint16(7)}
          if(cv.getUint8(4)){
            const n=cv.getUint32(9)
            if(cursorBitmap)cursorBitmap.close()
            cursorBitmap=await createImageBitmap(new Blob([b.slice(45,45+n)],{type:'image/png'}))
            cursorVisible=true
          }else{if(cursorBitmap)cursorBitmap.close();cursorBitmap=null;cursorVisible=false}
        }
        off=32+cursorLen
      }
      const bitmap=await createImageBitmap(new Blob([b.slice(off)],{type:'image/png'}))
      if(disposed){bitmap.close();return}
      const c=canvas.value!
      if(c.width!==width||c.height!==height){c.width=width;c.height=height}
      c.getContext('2d',{alpha:false})!.drawImage(bitmap,x,y);bitmap.close()
      drawCursor()
      after=view.getBigUint64(20);received.value=true
      if(remoteSize.value.width!==width||remoteSize.value.height!==height)remoteSize.value={width,height}
    }
  }catch(e){if(!disposed&&!controller.signal.aborted)fail(e)}
}
function drawCursor(){
 const cc=cursorCanvas.value;if(!cc)return
 if(cc.width!==canvas.value?.width||cc.height!==canvas.value?.height){cc.width=canvas.value?.width||0;cc.height=canvas.value?.height||0}
 const ctx=cc.getContext('2d')!;ctx.clearRect(0,0,cc.width,cc.height)
 if(cursorVisible&&cursorBitmap&&preferences.values.vncLocalCursor)ctx.drawImage(cursorBitmap,pointer.x-cursorHot.x,pointer.y-cursorHot.y)
}
function showBar(){barVisible.value=true;if(barTimer)clearTimeout(barTimer);barTimer=setTimeout(()=>{barVisible.value=false},3000)}
function syncFullscreen(){fullscreen.value=!!document.fullscreenElement;if(fullscreen.value)showBar();else barVisible.value=false}
async function toggleFullscreen(){try{if(document.fullscreenElement)await document.exitFullscreen();else await root.value?.requestFullscreen()}catch{}}
function barMove(event:MouseEvent){if(fullscreen.value&&!barPinned.value&&event.clientY<48)showBar()}
async function screenshot(){
 const c=canvas.value;if(!c||!received.value)return
 try{const path=await api.saveImage(props.session.name+'.png',c.toDataURL('image/png'));if(path)clipboardMessage.value=t('desktopView.screenshotSaved')}catch(e){clipboardMessage.value=String(e).replace(/^Error:\s*/,'')}
}
async function autoClipboard(){
 if(!shouldAutoClipboard(props.session.protocol,preferences.values,props.active,received.value,disconnected.value))return
 try{const value=await api.desktopClipboard(props.session.id,'read');if(value&&value!==lastAutoClipboard.value){lastAutoClipboard.value=value;await api.setLocalClipboard(value)}}catch{}
}
async function sendCombo(name:'sas'|'alttab'|'win'|'ctrlesc'){
 if(!inputAllowed.value)return
 showKeys.value=false
 for(const step of desktopCombo(props.session.protocol,name)){
  await api.sendDesktopInput(props.session.id,{kind:'key',key:step.key,extended:step.extended,down:step.down,x:0,y:0,button:0,delta:0,text:''})
 }
}
onMounted(()=>{
  window.addEventListener('blur',release)
  document.addEventListener('fullscreenchange',syncFullscreen)
  autoClipboardTimer=setInterval(()=>{void autoClipboard()},2000)
  observer=new ResizeObserver(measure)
  if(viewport.value)observer.observe(viewport.value)
  measure();void pump()
})
watch(()=>props.active,async active=>{
  if(!active){release();showText.value=false;showClipboard.value=false;clipboardMessage.value=''}
  else {await nextTick();measure()}
})
watch(()=>props.session.detail,detail=>{if(detail===DISCONNECTED_BY_USER){ended.value=true;controller.abort();queue=[];held.clear();buttons.clear();showText.value=false}})
onBeforeUnmount(()=>{release();disposed=true;controller.abort();observer?.disconnect();window.removeEventListener('blur',release);document.removeEventListener('fullscreenchange',syncFullscreen);if(barTimer)clearTimeout(barTimer);if(autoClipboardTimer)clearInterval(autoClipboardTimer)})
</script>

<template>
 <div ref="root" class="desktop-session" @mousemove="barMove">
  <div class="desktop-toolbar" role="group" :aria-label="t('desktopView.toolbarAria')">
   <div class="desktop-target" :title="session.protocol+' · '+session.address">
    <protocol-icon :protocol="session.protocol"/><span class="desktop-protocol">{{session.protocol}}</span>
    <span v-if="!globalActions" class="desktop-address">{{session.address}}</span>
   </div>
   <span v-if="received" class="desktop-resolution" :title="t(session.protocol==='VNC'?'desktopView.resolutionTitleVnc':'desktopView.resolutionTitleRdp',{resolution,scale:scaleLabel})">{{resolution}} · {{scaleLabel}}</span>
   <span v-if="!disconnected&&(!globalActions||!received)" class="desktop-status" :title="received?t('desktopView.statusOk'):t('desktopView.statusWaiting')"><span class="state-dot" :class="received?'running':'starting'"/>{{received?t('desktopView.connected'):t('desktopView.waitingFrame')}}</span>
   <div class="desktop-controls">
    <n-button v-if="!disconnected&&!globalActions" size="tiny" quaternary :aria-label="t('desktopView.disconnectAria')" @click="emit('disconnect')">{{t('desktopView.disconnect')}}</n-button>
    <div class="desktop-modes" role="group" :aria-label="t('desktopView.modesAria')">
     <button :class="{selected:mode==='fit'}" :aria-pressed="mode==='fit'" :title="t('desktopView.fitTitle')" @click="changeMode('fit')">{{t('desktopView.fit')}}</button>
     <button :class="{selected:mode==='original'}" :aria-pressed="mode==='original'" :title="t('desktopView.originalTitle')" @click="changeMode('original')">{{t('desktopView.original')}}</button>
    </div>
    <n-popover v-model:show="showClipboard" trigger="click" placement="bottom-end" :disabled="!canInteract">
     <template #trigger><n-button size="tiny" quaternary :disabled="!canInteract" :aria-label="t('desktopView.clipboard')" :aria-expanded="showClipboard"><template #icon><app-icon name="copy"/></template><span class="desktop-action-label">{{t('desktopView.clipboard')}}</span></n-button></template>
     <div class="desktop-clipboard-popover" @keydown.esc.stop.prevent="showClipboard=false">
      <strong>{{t('desktopView.clipboardTitle')}}</strong>
      <n-button size="small" :loading="clipboardBusy" :disabled="!canInteract" @click="clipboard('publish')">{{t('desktopView.clipboardPublish')}}</n-button>
      <n-button size="small" :disabled="clipboardBusy||!canInteract" @click="clipboard('read')">{{t('desktopView.clipboardRead')}}</n-button>
      <small>{{t('desktopView.clipboardNote')}}</small>
      <small v-if="session.protocol==='VNC'">{{t('desktopView.clipboardVncNote')}}</small>
      <p v-if="clipboardMessage" role="status">{{localizedError(clipboardMessage,t,te)}}</p>
     </div>
    </n-popover>
    <n-popover v-model:show="showText" trigger="click" placement="bottom-end" :disabled="!canInteract" :style="{maxWidth:'calc(100vw - 24px)'}">
     <template #trigger><n-button ref="textTrigger" size="tiny" quaternary :disabled="!canInteract" :aria-label="t('desktopView.sendText')" :title="t('desktopView.sendTextTitle')" :aria-expanded="showText"><template #icon><app-icon name="text"/></template><span class="desktop-action-label">{{t('desktopView.sendText')}}</span></n-button></template>
     <div class="desktop-text-popover" @keydown.esc.stop.prevent="dismissText">
      <label :for="'desktop-text-'+session.id">{{t('desktopView.sendTextLabel')}}</label>
      <n-input ref="textInput" v-model:value="text" type="textarea" :input-props="{id:'desktop-text-'+session.id}" :maxlength="1000" :placeholder="t('desktopView.sendTextPlaceholder')" :disabled="sendingText||!canInteract" :autosize="{minRows:3,maxRows:7}"/>
      <div class="desktop-text-footer"><span>{{t('desktopView.sendTextNote')}}</span><n-button size="small" type="primary" :loading="sendingText" :disabled="!text||!canInteract" @click="sendText">{{t('desktopView.send')}}</n-button></div>
     </div>
    </n-popover>
    <n-popover v-model:show="showKeys" trigger="click" placement="bottom-end" :disabled="!canInteract">
     <template #trigger><n-button size="tiny" quaternary :disabled="!canInteract" :aria-label="t('desktopView.specialKeys')" :aria-expanded="showKeys"><span class="desktop-action-label">{{t('desktopView.specialKeys')}}</span></n-button></template>
     <div class="desktop-keys-popover" @keydown.esc.stop.prevent="showKeys=false">
      <n-button size="small" :disabled="!canInteract" @click="sendCombo('sas')">{{t('desktopView.keySas')}}</n-button>
      <n-button size="small" :disabled="!canInteract" @click="sendCombo('alttab')">{{t('desktopView.keyAltTab')}}</n-button>
      <n-button size="small" :disabled="!canInteract" @click="sendCombo('win')">{{t('desktopView.keyWin')}}</n-button>
      <n-button size="small" :disabled="!canInteract" @click="sendCombo('ctrlesc')">{{t('desktopView.keyCtrlEsc')}}</n-button>
     </div>
    </n-popover>
    <n-button size="tiny" quaternary :disabled="!canInteract" :aria-pressed="viewOnly" :title="t('desktopView.viewOnlyTitle')" @click="viewOnly=!viewOnly"><span class="desktop-action-label">{{t('desktopView.viewOnly')}}</span></n-button>
    <n-button size="tiny" quaternary :disabled="!received" :title="t('desktopView.screenshotTitle')" @click="screenshot"><span class="desktop-action-label">{{t('desktopView.screenshot')}}</span></n-button>
    <n-button size="tiny" quaternary :aria-label="t('desktopView.fullscreen')" :title="t('desktopView.fullscreenTitle')" @click="toggleFullscreen"><span class="desktop-action-label">{{t('desktopView.fullscreen')}}</span></n-button>
    <n-button v-if="!globalActions" size="tiny" quaternary :aria-label="t('desktopView.propertiesAria')" :title="t('desktopView.editTitle')" @click="emit('edit')"><template #icon><app-icon name="edit"/></template><span class="desktop-action-label">{{t('desktopView.properties')}}</span></n-button>
   </div>
  </div>
  <div v-if="fullscreen" class="desktop-connection-bar" :class="{visible:barVisible||barPinned}" role="group" :aria-label="t('desktopView.connectionBar')">
   <n-button size="tiny" quaternary :aria-label="barPinned?t('desktopView.unpinBar'):t('desktopView.pinBar')" :aria-pressed="barPinned" @click="barPinned=!barPinned;showBar()">{{barPinned?t('desktopView.unpinBar'):t('desktopView.pinBar')}}</n-button>
   <span class="desktop-bar-name">{{session.name}}</span>
   <span v-if="received" class="desktop-resolution">{{resolution}} · {{scaleLabel}}</span>
   <span v-if="viewOnly" class="desktop-viewonly">{{t('desktopView.viewOnly')}}</span>
   <n-button size="tiny" quaternary :disabled="!canInteract" @click="sendCombo('sas')">{{t('desktopView.keySas')}}</n-button>
   <n-popover v-model:show="showKeys" trigger="click" placement="bottom-end" :disabled="!canInteract">
    <template #trigger><n-button size="tiny" quaternary :disabled="!canInteract" :aria-label="t('desktopView.specialKeys')">{{t('desktopView.specialKeys')}}</n-button></template>
    <div class="desktop-keys-popover" @keydown.esc.stop.prevent="showKeys=false">
     <n-button size="small" :disabled="!canInteract" @click="sendCombo('sas')">{{t('desktopView.keySas')}}</n-button>
     <n-button size="small" :disabled="!canInteract" @click="sendCombo('alttab')">{{t('desktopView.keyAltTab')}}</n-button>
     <n-button size="small" :disabled="!canInteract" @click="sendCombo('win')">{{t('desktopView.keyWin')}}</n-button>
     <n-button size="small" :disabled="!canInteract" @click="sendCombo('ctrlesc')">{{t('desktopView.keyCtrlEsc')}}</n-button>
    </div>
   </n-popover>
   <n-button size="tiny" quaternary :disabled="!canInteract" :aria-pressed="viewOnly" @click="viewOnly=!viewOnly">{{t('desktopView.viewOnly')}}</n-button>
   <n-button size="tiny" quaternary @click="toggleFullscreen">{{t('desktopView.exitFullscreen')}}</n-button>
  </div>
  <div v-if="disconnected" class="desktop-disconnect" role="alert">
   <div class="desktop-disconnect-copy"><strong>{{failure.title}}</strong><p>{{failure.message}}<span v-if="received"> {{t('desktopView.lastFrameNote')}}</span></p><details><summary>{{t('common.details')}}</summary><pre>{{localizedError(failure.detail,t,te)}}</pre></details></div>
   <n-button size="small" secondary type="primary" @click="emit('reconnect')"><template #icon><app-icon name="connect"/></template>{{t('common.reconnect')}}</n-button>
  </div>
  <div ref="viewport" class="desktop-viewport" :class="[mode,{disconnected}]" :tabindex="mode==='original'?0:-1" :aria-label="t('desktopView.viewportAria')">
   <div class="desktop-surface">
    <p v-if="!received&&!disconnected" class="desktop-waiting">{{t('desktopView.waitingFirstFrame')}}</p>
    <div class="desktop-canvas-wrap" :style="canvasStyle"><canvas ref="canvas" v-show="received" style="width:100%;height:100%" :tabindex="inputAllowed?0:-1" :aria-disabled="disconnected||viewOnly" :aria-label="disconnected?t('desktopView.canvasAriaDisconnected'):t('desktopView.canvasAria')" :title="disconnected?t('desktopView.canvasTitleDisconnected'):t('desktopView.canvasTitle')" @contextmenu.prevent @pointermove="move" @pointerdown="button($event,true)" @pointerup="button($event,false)" @pointercancel="release" @lostpointercapture="release" @keydown="key($event,true)" @keyup="key($event,false)" @blur="release" @wheel="wheel" :class="{'cursor-hidden':cursorVisible&&preferences.values.vncLocalCursor}"/><canvas ref="cursorCanvas" class="desktop-cursor-layer" :style="{cursor:'none'}"/></div>
   </div>
  </div>
 </div>
</template>

<style scoped>
.desktop-viewonly{color:#d03050;font-weight:600}.desktop-connection-bar{position:absolute;top:0;left:50%;transform:translateX(-50%) translateY(-100%);display:flex;align-items:center;gap:8px;padding:4px 10px;background:var(--surface);border:1px solid var(--line);border-top:0;border-radius:0 0 6px 6px;font-size:11px;z-index:30;transition:transform .15s}.desktop-connection-bar.visible{transform:translateX(-50%) translateY(0)}.desktop-bar-name{max-width:220px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.desktop-keys-popover{display:flex;flex-direction:column;gap:8px;width:180px}.desktop-session{position:relative}.desktop-clipboard-popover{display:flex;flex-direction:column;gap:10px;width:260px;max-width:calc(100vw - 48px);font-size:12px}.desktop-clipboard-popover small{color:var(--muted);line-height:1.6}.desktop-clipboard-popover p{line-height:1.6;overflow-wrap:anywhere}
.desktop-session{display:flex;flex:1;min-width:0;min-height:0;flex-direction:column;container-type:inline-size}
.desktop-toolbar{display:flex;align-items:center;flex-shrink:0;gap:12px;height:38px;padding:0 10px;border-bottom:1px solid var(--line);font-size:11px}
.desktop-target{display:flex;align-items:center;gap:7px;min-width:0;color:var(--muted)}
.desktop-protocol{flex-shrink:0}.desktop-address{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:Consolas,monospace}
.desktop-resolution{flex-shrink:0;color:var(--muted);font-variant-numeric:tabular-nums;white-space:nowrap}
.desktop-status{display:flex;align-items:center;gap:5px;margin-left:auto;flex-shrink:0;color:var(--muted);white-space:nowrap}
.desktop-controls{display:flex;align-items:center;gap:5px;margin-left:auto;flex-shrink:0}
.desktop-status+.desktop-controls{margin-left:0}
.desktop-modes{display:flex;gap:2px;border:1px solid var(--line);border-radius:4px;padding:2px;margin-right:5px}
.desktop-modes button{height:24px;padding:0 8px;border:0;border-radius:2px;background:transparent;color:var(--muted);font-size:12px;white-space:nowrap}
.desktop-modes button:hover{color:var(--text);background:var(--raised)}
.desktop-modes button.selected{color:var(--accent);background:color-mix(in srgb,var(--accent) 12%,var(--surface))}
.desktop-controls :deep(.n-button){height:26px;font-size:12px}.desktop-controls :deep(.n-button__icon){width:14px;margin-right:5px}.desktop-controls .app-icon{width:14px;height:14px}
.desktop-text-popover{width:310px;max-width:calc(100vw - 56px);display:flex;flex-direction:column;gap:10px}
.desktop-text-popover label{font-size:13px;font-weight:600}.desktop-text-footer{display:flex;justify-content:space-between;align-items:center;gap:10px}.desktop-text-footer>span{font-size:11px;color:var(--muted)}
.desktop-disconnect{display:flex;align-items:flex-start;gap:16px;padding:12px 14px;border-bottom:1px solid var(--line);border-left:3px solid var(--amber);background:color-mix(in srgb,var(--amber) 6%,var(--bg));max-height:45%;overflow:auto;flex-shrink:0}
.desktop-disconnect-copy{flex:1;min-width:0;font-size:12px}.desktop-disconnect-copy strong{font-size:13px;font-weight:600}.desktop-disconnect-copy p{margin-top:4px;color:var(--muted);line-height:1.6}
.desktop-disconnect-copy details{margin-top:6px;color:var(--muted);font-size:11px}.desktop-disconnect-copy summary{cursor:pointer;width:fit-content}.desktop-disconnect-copy pre{white-space:pre-wrap;overflow-wrap:anywhere;margin:6px 0 0;font:11px/1.5 Consolas,monospace}
.desktop-disconnect>.n-button{flex-shrink:0}
.desktop-viewport{flex:1;min-width:0;min-height:0;overflow:auto;background:#101214;position:relative}
.desktop-viewport.fit{overflow:hidden}
.desktop-canvas-wrap{position:relative}.desktop-cursor-layer{position:absolute;inset:0;width:100%;height:100%;pointer-events:none}.cursor-hidden{cursor:none}.desktop-surface{display:grid;place-items:center;width:max-content;height:max-content;min-width:100%;min-height:100%}
.desktop-waiting{color:#9ca8b6;font-size:12px}
canvas{display:block;max-width:none;max-height:none;outline:none;touch-action:none;flex-shrink:0}
canvas:focus{outline:1px solid var(--accent);outline-offset:-1px}
.disconnected canvas{opacity:.45;pointer-events:none}
@container(max-width:850px){.desktop-resolution{display:none}.desktop-toolbar{gap:8px}}
@container(max-width:640px){.desktop-status{display:none}.desktop-status+.desktop-controls{margin-left:auto}.desktop-action-label{display:none}.desktop-controls :deep(.n-button__icon){margin-right:0}}
@container(max-width:420px){.desktop-address{display:none}.desktop-toolbar{padding:0 7px;gap:7px}.desktop-controls{gap:2px}.desktop-modes{margin-right:2px}.desktop-modes button{padding:0 6px}.desktop-disconnect{gap:8px;padding:10px}.desktop-disconnect-copy p{font-size:11px}}
@container(max-width:300px){.desktop-target{display:none}.desktop-controls{margin-left:0}}
</style>
