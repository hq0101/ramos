<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,onMounted,ref,watch,h} from 'vue'
import {NButton,NDropdown} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {useWorkspace} from '../stores/workspace'
import AppIcon from './AppIcon.vue'
import ProtocolIcon from './ProtocolIcon.vue'
import SessionMenu from './SessionMenu.vue'
import {LOCAL_PROTOCOL} from '../types'
import type {Protocol} from '../types'
import {closeTargets} from '../ui/commands'
const {t}=useI18n()
const store=useWorkspace(),strip=ref<HTMLElement>(),overflow=ref(false),dragged=ref('')
const emit=defineEmits<{close:[id:string];create:[p:Protocol];local:[];command:[key:string,id:string]}>()
const contextID=ref(''),contextOpen=ref(false),contextX=ref(0),contextY=ref(0)
const contextOptions=computed(()=>{
 const id=contextID.value,remote=store.remotes.find(s=>s.id===id),local=store.locals.find(s=>s.id===id),busy=store.closing.includes(id)
 return [
  {label:t('tabs.duplicate'),key:'duplicate',disabled:busy||!remote&&!local?.options},
  {label:remote?t('common.reconnect'):t('tabs.restart'),key:'reconnect',disabled:busy||!remote&&!local?.options},
  {label:t('common.disconnect'),key:'disconnect',disabled:busy||!store.running(id)},
  ...(remote?[{label:t('tabs.properties'),key:'properties'}]:[]),
  {type:'divider',key:'line'},
  {label:t('tabs.closeTab'),key:'close',disabled:busy},
  {label:t('tabs.closeOthers'),key:'close-others',disabled:!closeTargets(store.tabs,id,'others',store.running).length},
  {label:t('tabs.closeRight'),key:'close-right',disabled:!closeTargets(store.tabs,id,'right',store.running).length},
  {label:t('tabs.closeEnded'),key:'close-ended',disabled:!closeTargets(store.tabs,id,'ended',store.running).length},
  {type:'divider',key:'line2'},{label:t('tabs.closeAll'),key:'close-all'}
 ]
})
function context(event:MouseEvent,id:string){contextID.value=id;contextX.value=event.clientX;contextY.value=event.clientY;contextOpen.value=true}
function contextKey(event:KeyboardEvent,id:string){if(event.key!=='ContextMenu'&&!(event.shiftKey&&event.key==='F10'))return;event.preventDefault();event.stopPropagation();const r=(event.currentTarget as HTMLElement).getBoundingClientRect();contextID.value=id;contextX.value=r.left+12;contextY.value=r.bottom;contextOpen.value=true}
function contextAction(key:string){contextOpen.value=false;emit('command',key,contextID.value)}
function state(id:string){return [...store.remotes,...store.locals].find(s=>s.id===id)?.state||'exited'}
function protocolText(id:string){const p=store.tabProtocol(id);return p===LOCAL_PROTOCOL?t('protocol.local'):p}
const options=computed(()=>store.tabs.map(id=>({key:id,label:store.tabName(id)+' · '+t('status.'+state(id)),icon:()=>h(ProtocolIcon,{protocol:store.tabProtocol(id)})})))
function ensure(){const el=document.getElementById('tab-'+(store.activeID||'home'));(el?.closest('.session-tab')||el)?.scrollIntoView({block:'nearest',inline:'nearest'});if(strip.value)overflow.value=strip.value.scrollWidth>strip.value.clientWidth+1}
watch(()=>[store.activeID,...store.tabs],async()=>{await nextTick();ensure()})
function keys(e:KeyboardEvent){if(e.isComposing||e.altKey||e.ctrlKey||e.metaKey||!(e.target as HTMLElement)?.matches('[role="tab"]')||!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;e.preventDefault();const ids=[null,...store.tabs],i=ids.indexOf(store.activeID),index=e.key==='Home'?0:e.key==='End'?ids.length-1:(i+(e.key==='ArrowRight'?1:-1)+ids.length)%ids.length;const id=ids[index];if(id)store.open(id,'tabs');else store.home();nextTick(()=>document.getElementById('tab-'+(id||'home'))?.focus())}
function drop(id:string){if(!dragged.value||dragged.value===id)return;const from=store.tabs.indexOf(dragged.value),to=store.tabs.indexOf(id);if(from>=0&&to>=0){store.tabs.splice(from,1);store.tabs.splice(to,0,dragged.value)}dragged.value=''}
let observer:ResizeObserver
onMounted(()=>{observer=new ResizeObserver(ensure);if(strip.value)observer.observe(strip.value);ensure()})
onBeforeUnmount(()=>observer?.disconnect())
</script>
<template>
<div class="tabstrip">
  <button v-if="overflow" class="tab-scroll" :aria-label="t('tabs.scrollLeft')" @click="strip?.scrollBy({left:-240,behavior:'smooth'})">‹</button>
  <div ref="strip" class="session-tabs" role="tablist" :aria-label="t('tabs.tablist')" @keydown="keys">
    <button id="tab-home" class="home-tab" :class="{active:!store.activeID}" role="tab" :aria-label="t('tabs.home')" :title="t('tabs.home')" :aria-selected="!store.activeID" aria-controls="panel-home" :tabindex="store.activeID?-1:0" @click="store.home"><app-icon name="home"/></button>
    <div v-for="id in store.tabs" :key="id" class="session-tab" :class="{active:store.activeID===id}" draggable="true" @dragstart="dragged=id" @dragover.prevent @drop.prevent="drop(id)" @dragend="dragged=''" @contextmenu.prevent="context($event,id)" @keydown="contextKey($event,id)" @auxclick.middle.prevent="emit('close',id)">
      <button :id="'tab-'+id" role="tab" :tabindex="store.activeID===id?0:-1" :aria-selected="store.activeID===id" :aria-label="protocolText(id)+' '+store.tabName(id)+' · '+t('status.'+state(id))" :aria-controls="'panel-'+id" :title="store.tabName(id)+' · '+t('status.'+state(id))" @click="store.open(id)"><protocol-icon :protocol="store.tabProtocol(id)"/><span class="tab-name">{{store.tabName(id)}}</span><span class="state-dot" :class="state(id)"/></button>
      <button class="close-tab" :disabled="store.closing.includes(id)" :aria-label="t('tabs.closeNamed',{name:store.tabName(id)})" :title="t('tabs.closeSession')" @click="emit('close',id)"><app-icon name="close"/></button>
    </div>
  </div>
  <button v-if="overflow" class="tab-scroll" :aria-label="t('tabs.scrollRight')" @click="strip?.scrollBy({left:240,behavior:'smooth'})">›</button>
  <session-menu label="＋" :disabled="store.loading" @create="p=>emit('create',p)" @local="emit('local')"/>
  <n-dropdown v-if="store.tabs.length" trigger="click" :options="options" @select="id=>store.open(id)"><n-button quaternary size="small" :aria-label="t('tabs.allSessions')" :title="t('tabs.allSessions')" class="all-tabs"><app-icon name="chevron-down"/></n-button></n-dropdown>
  <n-dropdown trigger="manual" :show="contextOpen" :x="contextX" :y="contextY" :options="contextOptions" @select="contextAction" @clickoutside="contextOpen=false"/>
</div>
</template>
<style scoped>.session-tabs{flex:0 1 auto}.tab-scroll{border:0;background:transparent;color:var(--muted);width:24px;height:32px;flex-shrink:0;font-size:20px}.tab-scroll:hover{background:var(--raised)}.all-tabs{margin-left:auto;margin-right:5px;flex-shrink:0}.session-tab[draggable]{cursor:grab}</style>
