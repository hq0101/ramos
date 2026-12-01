<script setup lang="ts">
import {computed,ref,toRef,watch} from 'vue'
import {NButton,NDropdown,NInput,NModal} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {useWorkspace} from '../stores/workspace'
import {groupMembers,renamedGroup,useSessionGroups,type SessionGroupNode,type SessionTreeRow} from '../composables/useSessionGroups'
import ProtocolIcon from './ProtocolIcon.vue'
import AppIcon from './AppIcon.vue'
import type {ConnectionProfile} from '../types'
import {UNGROUPED,connectionAddress} from '../types'

const props=defineProps<{query:string}>()
const emit=defineEmits<{connect:[profile:ConnectionProfile];context:[event:MouseEvent,profile:ConnectionProfile];create:[group:string]}>()
const {t}=useI18n(),store=useWorkspace()
const {tree,flat,searching,visible,isExpanded,toggle,expandAll,collapseAll,reveal}=useSessionGroups(()=>store.profiles,toRef(props,'query'),()=>store.emptyGroups)
const currentProfile=computed(()=>store.profiles.find(p=>p.id===store.selectedID)||null)
const groupLabel=(node:SessionGroupNode)=>node.path===UNGROUPED?t('library.ungrouped'):node.label
const rowKey=(row:SessionTreeRow)=>row.kind==='group'?'g:'+row.node.path:'p:'+row.profile.id
const nav=ref<HTMLElement|null>(null),focusedKey=ref('')
const activeKey=computed(()=>focusedKey.value||(visible.value[0]?rowKey(visible.value[0]):''))
function focusRow(index:number){
  const rows=visible.value;if(!rows.length)return
  const i=Math.max(0,Math.min(index,rows.length-1))
  focusedKey.value=rowKey(rows[i]!)
  nav.value?.querySelectorAll<HTMLElement>('[data-rowkey]')[i]?.focus()
}
function rowClick(p:ConnectionProfile){store.selectProfile(p.id)}
function rowDblclick(p:ConnectionProfile){emit('connect',p)}
function rowContext(event:MouseEvent,p:ConnectionProfile){emit('context',event,p)}
function parentIndex(index:number){
  const rows=visible.value,row=rows[index];if(!row)return -1
  for(let i=index-1;i>=0;i--){const prev=rows[i]!;if(prev.kind==='group'&&prev.depth===row.depth-1)return i}
  return -1
}
const menuNode=ref<SessionGroupNode|null>(null),menuShow=ref(false),menuX=ref(0),menuY=ref(0)
const menuOptions=computed(()=>{
  const node=menuNode.value;if(!node)return []
  const options=[{label:t('groupMenu.create'),key:'create'}]
  if(node.path!==UNGROUPED)options.push({label:t('groupMenu.newSub'),key:'newsub'},{label:t('groupMenu.rename'),key:'rename'},{label:t('groupMenu.delete'),key:'delete'})
  return options
})
function openGroupMenu(node:SessionGroupNode,x:number,y:number){menuNode.value=node;menuX.value=x;menuY.value=y;menuShow.value=true}
function groupContext(event:MouseEvent,node:SessionGroupNode){openGroupMenu(node,event.clientX,event.clientY)}
function rowMenu(index:number){
  const row=visible.value[index];if(!row)return
  const rect=nav.value?.querySelectorAll<HTMLElement>('[data-rowkey]')[index]?.getBoundingClientRect()
  const x=rect?.left??0,y=rect?.bottom??0
  if(row.kind==='group')openGroupMenu(row.node,x,y)
  else emit('context',{clientX:x,clientY:y} as MouseEvent,row.profile)
}
function onKeydown(event:KeyboardEvent){
  if(event.isComposing||event.keyCode===229)return
  const rows=visible.value;if(!rows.length)return
  const key=(event.target as HTMLElement|null)?.dataset?.rowkey
  let index=rows.findIndex(row=>rowKey(row)===key);if(index<0)index=0
  const row=rows[index]!
  if(event.key==='ArrowDown'){event.preventDefault();focusRow(index+1)}
  else if(event.key==='ArrowUp'){event.preventDefault();focusRow(index-1)}
  else if(event.key==='Home'){event.preventDefault();focusRow(0)}
  else if(event.key==='End'){event.preventDefault();focusRow(rows.length-1)}
  else if(event.key==='ArrowRight'&&row.kind==='group'){event.preventDefault();if(!isExpanded(row.node.path))toggle(row.node.path);else focusRow(index+1)}
  else if(event.key==='ArrowLeft'){event.preventDefault();if(row.kind==='group'&&isExpanded(row.node.path))toggle(row.node.path);else{const parent=parentIndex(index);if(parent>=0)focusRow(parent)}}
  else if(event.key==='Enter'){event.preventDefault();if(row.kind==='group')toggle(row.node.path);else emit('connect',row.profile)}
  else if(event.key==='ContextMenu'||event.shiftKey&&event.key==='F10'){event.preventDefault();rowMenu(index)}
}
const dropPath=ref('')
function dragStart(event:DragEvent,p:ConnectionProfile){if(!event.dataTransfer)return;event.dataTransfer.setData('application/x-ramos-profile',p.id);event.dataTransfer.effectAllowed='move'}
function dragOver(event:DragEvent,path:string){if(event.dataTransfer)event.dataTransfer.dropEffect='move';dropPath.value=path}
function dragLeave(path:string){if(dropPath.value===path)dropPath.value=''}
function dragEnd(){dropPath.value=''}
async function drop(event:DragEvent,path:string){
  dropPath.value=''
  const id=event.dataTransfer?.getData('application/x-ramos-profile');if(!id)return
  const profile=store.profiles.find(p=>p.id===id);if(!profile||profile.group===path)return
  try{await store.save({...profile,group:path});reveal(path)}catch(e){store.error=String(e)}
}
const creating=ref<{parent:string}|null>(null),newLabel=ref(''),newError=ref('')
function openCreate(parent:string){creating.value={parent};newLabel.value='';newError.value=''}
async function createGroup(){
  const c=creating.value;if(!c||busy.value)return
  const label=newLabel.value.trim()
  if(!label||label.includes('/')||label===UNGROUPED){newError.value='groupMenu.renameInvalid';return}
  const path=c.parent?c.parent+'/'+label:label
  busy.value=true
  try{await store.createGroup(path);creating.value=null;reveal(path)}catch(e){newError.value=String(e).replace(/^Error:\s*/,'')}finally{busy.value=false}
}
const renaming=ref<SessionGroupNode|undefined>(),renameLabel=ref(''),renameError=ref('')
const deleting=ref<SessionGroupNode|undefined>(),busy=ref(false)
const deleteCount=computed(()=>deleting.value?groupMembers(store.profiles,deleting.value.path).length:0)
function groupAction(key:string){
  menuShow.value=false;const node=menuNode.value;if(!node)return
  if(key==='create')emit('create',node.path)
  else if(key==='newsub')openCreate(node.path)
  else if(key==='rename'){renaming.value=node;renameLabel.value=node.label;renameError.value=''}
  else if(key==='delete')deleting.value=node
}
async function rename(){
  const node=renaming.value;if(!node||busy.value)return
  const label=renameLabel.value.trim()
  if(!label||label.includes('/')||label===UNGROUPED){renameError.value='groupMenu.renameInvalid';return}
  busy.value=true
  try{
    for(const update of renamedGroup(store.profiles,node.path,label))await store.save({...update.profile,group:update.group})
    const parent=node.path.includes('/')?node.path.slice(0,node.path.lastIndexOf('/')):''
    await store.renameEmptyGroups(node.path,parent?parent+'/'+label:label)
    renaming.value=undefined;reveal(parent?parent+'/'+label:label)
  }catch(e){store.error=String(e)}finally{busy.value=false}
}
async function deleteGroup(){
  const node=deleting.value;if(!node||busy.value)return
  busy.value=true
  try{for(const profile of groupMembers(store.profiles,node.path))await store.save({...profile,group:UNGROUPED});await store.pruneEmptyGroups(node.path);deleting.value=undefined}
  catch(e){store.error=String(e)}finally{busy.value=false}
}
watch(()=>store.selectedID,id=>{if(!id)return;const profile=store.profiles.find(p=>p.id===id);if(profile)reveal(profile.group||UNGROUPED)})
defineExpose({expandAll,collapseAll,reveal})
</script>
<template>
<div class="tree-toolbar"><n-button size="tiny" quaternary :aria-label="t('groupMenu.new')" @click="openCreate('')"><template #icon><app-icon name="folder"/></template>{{t('groupMenu.new')}}</n-button></div>
<nav ref="nav" class="connection-groups" role="tree" :aria-label="t('library.savedSessions')" @keydown="onKeydown">
  <template v-for="(row,index) in visible" :key="rowKey(row)">
    <button v-if="row.kind==='group'" class="group-toggle" :class="{'drop-target':dropPath===row.node.path}" role="treeitem" :aria-expanded="isExpanded(row.node.path)" :aria-level="row.depth+1" :data-rowkey="rowKey(row)" :data-path="row.node.path" :tabindex="activeKey===rowKey(row)?0:-1" :title="groupLabel(row.node)" :style="{paddingLeft:row.depth*14+4+'px'}" @click="toggle(row.node.path)" @focus="focusedKey=rowKey(row)" @contextmenu.prevent="groupContext($event,row.node)" @dragover.prevent="dragOver($event,row.node.path)" @dragleave="dragLeave(row.node.path)" @drop.prevent="drop($event,row.node.path)"><app-icon name="chevron-down" class="group-chevron" :class="{collapsed:!isExpanded(row.node.path)}"/><app-icon name="folder" class="group-folder"/><span class="group-name">{{groupLabel(row.node)}}</span><span class="group-count">· {{row.node.items.length}}<template v-if="searching">/{{row.node.total}}</template></span></button>
    <button v-else class="connection-row" :class="{active:currentProfile?.id===row.profile.id}" role="treeitem" :aria-level="row.depth+1" :data-rowkey="rowKey(row)" :data-path="row.profile.id" :tabindex="activeKey===rowKey(row)?0:-1" draggable="true" :title="row.profile.name+' · '+row.profile.protocol+' · '+connectionAddress(row.profile)+' · '+t('library.dblclickConnect')" :aria-label="t('library.selectSession',{name:row.profile.name,protocol:row.profile.protocol})" :aria-current="currentProfile?.id===row.profile.id?'true':undefined" :style="{paddingLeft:flat?'10px':row.depth*14+30+'px'}" @click="rowClick(row.profile)" @focus="focusedKey=rowKey(row)" @dblclick="rowDblclick(row.profile)" @contextmenu.prevent="rowContext($event,row.profile)" @dragstart="dragStart($event,row.profile)" @dragend="dragEnd"><protocol-icon :protocol="row.profile.protocol" :size="20"/><span class="connection-name">{{row.profile.name}}</span><span class="connection-protocol">{{row.profile.protocol}}</span><span v-if="store.remotes.some(s=>s.profileID===row.profile.id&&s.state==='running')" class="state-dot running" :title="t('library.runningSession')"/></button>
  </template>
  <p v-if="!tree.length" class="sidebar-empty" role="status">{{store.loading?t('library.loading'):store.loadError?t('library.loadFailed'):searching?t('library.noMatch'):t('library.empty')}}</p>
</nav>
<n-dropdown trigger="manual" placement="bottom-start" :x="menuX" :y="menuY" :show="menuShow" :options="menuOptions" @select="groupAction" @clickoutside="menuShow=false"/>
<n-modal :show="!!creating" preset="card" :title="t('groupMenu.newTitle')" style="width:400px;max-width:calc(100vw - 32px)" :closable="!busy" :close-on-esc="!busy" :mask-closable="false" @update:show="v=>{if(!v&&!busy)creating=null}"><label class="group-editor">{{t('groupMenu.newLabel')}}<n-input v-model:value="newLabel" :disabled="busy" :placeholder="creating&&creating.parent?creating.parent+' / …':''" :aria-label="t('groupMenu.newLabel')" @keydown.enter.prevent="createGroup"/></label><p v-if="newError" class="form-note" role="alert">{{t(newError)}}</p><template #footer><div class="modal-footer"><n-button :disabled="busy" @click="creating=null">{{t('common.cancel')}}</n-button><n-button type="primary" :loading="busy" @click="createGroup">{{t('common.save')}}</n-button></div></template></n-modal>
<n-modal :show="!!renaming" preset="card" :title="t('groupMenu.renameTitle')" style="width:400px;max-width:calc(100vw - 32px)" :closable="!busy" :close-on-esc="!busy" :mask-closable="false" @update:show="v=>{if(!v&&!busy)renaming=undefined}"><label class="group-editor">{{t('groupMenu.renameLabel')}}<n-input v-model:value="renameLabel" :disabled="busy" :aria-label="t('groupMenu.renameLabel')" @keydown.enter.prevent="rename"/></label><p v-if="renameError" class="form-note" role="alert">{{t(renameError)}}</p><template #footer><div class="modal-footer"><n-button :disabled="busy" @click="renaming=undefined">{{t('common.cancel')}}</n-button><n-button type="primary" :loading="busy" @click="rename">{{t('common.save')}}</n-button></div></template></n-modal>
<n-modal :show="!!deleting" preset="dialog" :title="t('groupMenu.deleteTitle')" :content="t('groupMenu.deleteBody',{name:deleting?groupLabel(deleting):'',count:deleteCount})" :positive-text="t('groupMenu.deleteAction')" :negative-text="t('common.cancel')" :loading="busy" :negative-button-props="{disabled:busy}" :closable="!busy" :close-on-esc="!busy" :mask-closable="false" @positive-click="deleteGroup" @negative-click="deleting=undefined" @close="deleting=undefined"/>
</template>
<style scoped>
.tree-toolbar{display:flex;justify-content:flex-end;padding:6px 4px 0}.connection-groups{overflow:auto;flex:1;min-height:0;margin:8px -4px 0}
.group-toggle{border:0;background:transparent;width:100%;height:29px;padding:0 8px 0 4px;display:flex;align-items:center;gap:6px;color:var(--muted);font-size:12px;text-align:left;border-radius:3px}
.group-toggle:hover{background:var(--raised)}
.group-toggle>.group-folder{width:16px;height:16px;opacity:.9}
.group-toggle>.group-chevron{width:12px;height:12px;transition:transform 120ms ease}
.group-chevron.collapsed{transform:rotate(-90deg)}
@media(prefers-reduced-motion:reduce){.group-toggle>.group-chevron{transition:none}}
.group-name{min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
.group-count{flex-shrink:0;font-size:11px;font-variant-numeric:tabular-nums;opacity:.8}
.group-toggle.drop-target{background:var(--raised);box-shadow:inset 0 0 0 1px var(--accent)}
.connection-row{display:flex;align-items:center;gap:8px;width:100%;height:34px;padding:0 9px 0 44px;text-align:left;border:0;color:var(--text);background:transparent;border-radius:3px;font-size:13px}
.connection-row:hover{background:color-mix(in srgb,var(--raised) 75%,transparent)}
.connection-row.active{background:var(--raised);box-shadow:inset 2px 0 var(--accent)}
.connection-name{min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;flex:1}
.connection-protocol{flex-shrink:0;color:var(--muted);font-size:11px}
.state-dot{width:6px;height:6px;border-radius:50%;flex:0 0 6px;display:inline-block;background:var(--muted);opacity:.65}
.state-dot.running{background:var(--accent);opacity:1}
.sidebar-empty{padding:20px 8px;font-size:12px;color:var(--muted);line-height:1.8}
.group-editor{display:flex;flex-direction:column;gap:12px}
.modal-footer{display:flex;justify-content:flex-end;gap:10px;margin-top:24px}
.form-note{font-size:12px;color:var(--muted);margin-top:12px;line-height:1.8}
</style>