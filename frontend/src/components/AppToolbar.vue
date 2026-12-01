<script setup lang="ts">
import {computed,h,ref} from 'vue'
import {NDropdown} from 'naive-ui'
import type {DropdownOption} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import AppIcon from './AppIcon.vue'
const {t}=useI18n()
const props=defineProps<{enabled:Record<string,boolean>;sidebarVisible:boolean;filesVisible:boolean;dark:boolean;rightClickPaste:boolean}>()
const emit=defineEmits<{command:[key:string]}>()
const opened=ref<string|null>(null)
const menus=computed(()=>[{id:'session',label:t('toolbar.session')},{id:'edit',label:t('toolbar.edit')},{id:'view',label:t('toolbar.view')},{id:'tools',label:t('toolbar.tools')},{id:'help',label:t('toolbar.help')}])
const can=(key:string)=>props.enabled[key]!==false
const item=(key:string,label:string,shortcut='',checked?:boolean):DropdownOption=>({
 key,disabled:!can(key),label:()=>h('span',{class:'workbench-menu-item'},[
 h('span',label),shortcut?h('kbd',shortcut):checked!==undefined?h('span',{class:'menu-check'},checked?'✓':''):null])
})
const divider=(key:string):DropdownOption=>({type:'divider',key})
const menuOptions=computed<Record<string,DropdownOption[]>>(()=>({
 session:[item('new',t('toolbar.newSession'),'Ctrl Shift N'),item('local',t('toolbar.localTerminal')),divider('s1'),item('connect',t('toolbar.connectActivate')),item('duplicate',t('toolbar.duplicate')),item('reconnect',t('common.reconnect')),item('disconnect',t('common.disconnect')),divider('s2'),item('properties',t('toolbar.properties')),divider('s3'),item('close',t('toolbar.closeTab'),'Ctrl Shift W'),item('close-all',t('toolbar.closeAll'))],
 edit:[item('copy',t('toolbar.copy'),'Ctrl Shift C'),item('paste',t('toolbar.paste'),'Ctrl Shift V'),divider('e1'),item('select-all',t('toolbar.selectAll')),item('find',t('toolbar.find'),'Ctrl Shift F')],
 view:[item('home',t('toolbar.home')),item('sidebar',t('toolbar.sidebar'),'',props.sidebarVisible),item('files',t('toolbar.files'),'',props.filesVisible),divider('v1'),item('tree-expand',t('toolbar.expandAll')),item('tree-collapse',t('toolbar.collapseAll')),divider('v2'),item('zoom-in',t('toolbar.zoomIn'),'Ctrl +'),item('zoom-out',t('toolbar.zoomOut'),'Ctrl −'),item('zoom-reset',t('toolbar.zoomReset'),'Ctrl 0'),divider('v3'),item('theme',t('toolbar.lightTheme'),'',!props.dark)],
 tools:[item('settings',t('toolbar.settings'),'Ctrl / ⌘ ,'),item('configuration',t('toolbar.configuration')),divider('t1'),item('right-paste',t('toolbar.rightPaste'),'',props.rightClickPaste),item('close-ended',t('toolbar.closeEnded'))],
 help:[item('help',t('toolbar.shortcuts'),'F1'),item('diagnostics',t('toolbar.diagnostics')),divider('h1'),item('about',t('toolbar.about'))]
}))
function select(key:string){opened.value=null;emit('command',key)}
function navigate(event:KeyboardEvent,index:number){
 if(event.key==='Escape'||event.key==='Tab'){opened.value=null;return}
 if(event.key==='ArrowDown'){event.preventDefault();opened.value=menus.value[index]!.id;return}
 if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return
 event.preventDefault()
 const next=event.key==='Home'?0:event.key==='End'?menus.value.length-1:(index+(event.key==='ArrowRight'?1:-1)+menus.value.length)%menus.value.length
 document.getElementById('app-menu-'+menus.value[next]!.id)?.focus()
 if(opened.value)opened.value=menus.value[next]!.id
}
</script>
<template>
<header class="workbench-header">
 <nav class="application-menubar" :aria-label="t('toolbar.menuBar')">
  <div v-for="(menu,i) in menus" :key="menu.id" @mouseenter="opened&&(opened=menu.id)">
   <n-dropdown :show="opened===menu.id" trigger="click" :options="menuOptions[menu.id]" size="small" placement="bottom-start" @update:show="v=>{if(v)opened=menu.id;else if(opened===menu.id)opened=null}" @select="select">
    <button :id="'app-menu-'+menu.id" class="menubar-trigger" :class="{opened:opened===menu.id}" :aria-label="menu.label" aria-haspopup="menu" :aria-expanded="opened===menu.id" @keydown="navigate($event,i)">{{menu.label}}</button>
   </n-dropdown>
  </div>
  <div class="appearance-actions">
   <button class="chrome-button" :aria-label="sidebarVisible?t('toolbar.hideSidebar'):t('toolbar.showSidebar')" :aria-pressed="sidebarVisible" :title="sidebarVisible?t('toolbar.hideSidebar'):t('toolbar.showSidebar')" @click="select('sidebar')"><app-icon name="sidebar"/></button>
   <button class="chrome-button" :disabled="!can('theme')" :aria-label="dark?t('toolbar.switchLight'):t('toolbar.switchDark')" :title="dark?t('toolbar.switchLight'):t('toolbar.switchDark')" @click="select('theme')"><app-icon :name="dark?'sun':'moon'"/></button>
  </div>
 </nav>
</header>
</template>
<style scoped>
.workbench-header{flex-shrink:0;background:var(--surface);border-bottom:1px solid var(--line)}
.application-menubar{height:29px;display:flex;align-items:center;padding:0 7px;gap:2px}
.menubar-trigger{height:25px;padding:0 12px;border:0;border-radius:3px;background:transparent;color:var(--text);font-size:12px}
.menubar-trigger:hover,.menubar-trigger.opened,.chrome-button:hover{background:var(--raised)}
.chrome-button:disabled{opacity:.4;cursor:default;background:transparent}
.appearance-actions{margin-left:auto;display:flex;gap:4px}.chrome-button{display:grid;place-items:center;width:28px;height:25px;border:0;border-radius:3px;color:var(--muted);background:transparent}
</style>
<style>.workbench-menu-item{display:flex;align-items:center;justify-content:space-between;gap:26px;min-width:195px;font-size:13px}.workbench-menu-item kbd{font:11px 'Segoe UI',sans-serif;color:var(--muted)}.menu-check{color:var(--accent)}</style>
