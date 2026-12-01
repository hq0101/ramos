<script setup lang="ts">
import {computed,ref} from 'vue'
import {NButton,NInput} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import ProtocolIcon from './ProtocolIcon.vue'
import AppIcon from './AppIcon.vue'
import type {ConnectionProfile,Protocol} from '../types'
import {connectionAddress,UNGROUPED} from '../types'
const {t}=useI18n()
const props=defineProps<{profiles:ConnectionProfile[];recentEntries:{id:string;at:number}[];lastTabs:string[];selected?:ConnectionProfile|null;running:number}>()
const emit=defineEmits<{edit:[p:ConnectionProfile];connect:[p:ConnectionProfile];local:[];create:[protocol:Protocol];restore:[]}>()
const address=connectionAddress
const query=ref('')
const recentProfiles=computed(()=>props.recentEntries.map(e=>{const p=props.profiles.find(x=>x.id===e.id);return p?{p,at:e.at}:null}).filter((x):x is {p:ConnectionProfile;at:number}=>!!x).slice(0,6))
const presets:Protocol[]=['SSH','RDP','VNC','Telnet']
const groups=computed(()=>{
 const q=query.value.trim().toLowerCase()
 const matched=props.profiles.filter(p=>!q||[p.name,p.host,p.username,p.group].some(v=>v.toLowerCase().includes(q)))
 const map=new Map<string,ConnectionProfile[]>()
 for(const p of matched){const g=p.group||UNGROUPED;const list=map.get(g)||[];list.push(p);map.set(g,list)}
 return [...map.entries()].map(([group,items])=>({group,items:items.sort((a,b)=>a.name.localeCompare(b.name))}))
})
function fmt(at:number){return at?new Date(at).toLocaleString():''}
</script>
<template>
<section id="panel-home" class="session-start" role="tabpanel" aria-labelledby="tab-home">
  <div class="start-heading"><div><h1>{{selected?t('start.savedTitle'):t('start.heading')}}</h1><p>{{selected?t('start.savedHint'):t('start.hint')}}</p></div></div>
  <div v-if="selected" class="selected-profile">
    <protocol-icon :protocol="selected.protocol" :size="28"/><div class="profile-summary"><strong>{{selected.name}}</strong><span>{{selected.protocol}} · {{address(selected)}}</span><small>{{selected.username?selected.username+' · ':''}}{{selected.group===UNGROUPED?t('library.ungrouped'):selected.group}}</small></div>
    <div class="profile-actions"><n-button type="primary" @click="emit('connect',selected)">{{t('common.connect')}}</n-button><n-button secondary @click="emit('edit',selected)">{{t('start.properties')}}</n-button></div>
  </div>
  <div class="start-grid">
    <div class="start-left">
      <div class="start-section-heading"><h2>{{t('start.quickActions')}}</h2></div>
      <div class="quick-actions">
        <n-button secondary @click="emit('local')"><template #icon><app-icon name="local"/></template>{{t('start.localTerminal')}}</n-button>
        <n-button secondary @click="emit('create','SSH')"><template #icon><app-icon name="new"/></template>{{t('start.newSession')}}</n-button>
        <n-button v-for="p in presets" :key="p" quaternary size="small" @click="emit('create',p)"><template #icon><protocol-icon :protocol="p" :size="14"/></template>{{p}}</n-button>
      </div>
      <div class="start-section-heading"><h2>{{t('start.recent')}}</h2><span v-if="running">{{t('start.runningCount',{count:running})}}</span><n-button v-if="lastTabs.length" size="tiny" secondary @click="emit('restore')">{{t('start.restore')}}</n-button></div>
      <div v-if="recentProfiles.length" class="recent-list"><div v-for="r in recentProfiles" :key="r.p.id" class="recent-row" role="button" tabindex="0" :title="r.p.name+' · '+address(r.p)" @click="emit('connect',r.p)" @keydown.enter="emit('connect',r.p)"><protocol-icon :protocol="r.p.protocol" :size="20"/><span>{{r.p.name}}<small>{{address(r.p)}}</small><small v-if="r.at" class="recent-time">{{t('start.lastUsed',{time:fmt(r.at)})}}</small></span><em>{{r.p.protocol}}</em><n-button class="row-edit" size="tiny" quaternary :aria-label="t('start.properties')" @click.stop="emit('edit',r.p)"><app-icon name="edit"/></n-button><app-icon name="connect"/></div></div>
      <div v-else class="start-empty">{{t('start.empty')}}</div>
    </div>
    <div class="start-right">
      <div class="start-section-heading"><h2>{{t('start.allSessions')}}</h2><span>{{profiles.length}}</span></div>
      <n-input v-model:value="query" size="small" clearable :placeholder="t('start.searchPlaceholder')" :aria-label="t('start.searchPlaceholder')"/>
      <div v-if="groups.length" class="all-list">
        <div v-for="g in groups" :key="g.group" class="all-group">
          <header>{{g.group===UNGROUPED?t('library.ungrouped'):g.group}}</header>
          <div v-for="p in g.items" :key="p.id" class="recent-row" role="button" tabindex="0" :title="p.name+' · '+address(p)" @click="emit('connect',p)" @keydown.enter="emit('connect',p)"><protocol-icon :protocol="p.protocol" :size="18"/><span>{{p.name}}<small>{{address(p)}}</small></span><em>{{p.protocol}}</em><n-button class="row-edit" size="tiny" quaternary :aria-label="t('start.properties')" @click.stop="emit('edit',p)"><app-icon name="edit"/></n-button><app-icon name="connect"/></div>
        </div>
      </div>
      <div v-else class="start-empty">{{t('start.emptyAll')}}</div>
    </div>
  </div>
  <div class="start-hints"><kbd>Ctrl Shift N</kbd><span>{{t('start.newSession')}}</span><kbd>Ctrl Tab</kbd><span>{{t('start.switchTabs')}}</span><kbd>Alt 1…9</kbd><span>{{t('help.altTabs')}}</span></div>
</section>
</template>
<style scoped>
.session-start{padding:24px;container-type:inline-size}.start-heading{margin-bottom:24px}.start-heading h1{font-size:20px}.selected-profile{display:flex;align-items:center;gap:16px;border:1px solid var(--line);border-radius:6px;background:var(--surface);padding:20px;margin-bottom:28px;max-width:800px}.profile-summary{display:flex;flex:1;min-width:0;flex-direction:column;gap:6px}.profile-summary strong{font-size:16px;overflow-wrap:anywhere}.profile-summary span,.profile-summary small{color:var(--muted);font-size:12px;overflow-wrap:anywhere}.profile-actions{display:flex;gap:8px}
.start-grid{display:grid;grid-template-columns:minmax(320px,440px) minmax(0,1fr);gap:28px;align-items:start}.start-section-heading{display:flex;align-items:center;gap:10px;margin:18px 0 10px}.start-section-heading h2{font-size:13px}.start-section-heading span{color:var(--muted);font-size:12px}.start-section-heading .n-button{margin-left:auto}
.quick-actions{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.recent-list,.all-list{border:1px solid var(--line);border-radius:5px;overflow:hidden}.all-list{max-height:380px;overflow-y:auto;margin-top:10px}.all-group header{padding:6px 16px;background:var(--raised);color:var(--muted);font-size:11px;border-bottom:1px solid var(--line)}
.recent-row{display:flex;align-items:center;gap:12px;background:transparent;color:var(--text);border:0;border-bottom:1px solid var(--line);padding:10px 16px;width:100%;text-align:left;cursor:pointer}.recent-row:last-child{border-bottom:0}.recent-row:hover{background:var(--raised)}.recent-row>span{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis}.recent-row small{display:block;margin-top:3px;color:var(--muted);font-size:12px}.recent-row .recent-time{font-size:11px}.recent-row em{font-style:normal;color:var(--muted);font-size:12px}.recent-row .row-edit{opacity:0}.recent-row:hover .row-edit,.recent-row:focus-within .row-edit{opacity:1}
.start-empty{border:1px dashed var(--line);padding:24px;color:var(--muted);line-height:1.8}.start-hints{display:flex;align-items:center;flex-wrap:wrap;gap:8px 12px;margin-top:24px;color:var(--muted);font-size:12px}kbd{font:11px 'Segoe UI',sans-serif;border:1px solid var(--line);border-radius:3px;padding:3px 6px}
@container(max-width:860px){.start-grid{grid-template-columns:1fr}}
@container(max-width:520px){.selected-profile{flex-wrap:wrap;padding:16px}.profile-actions{width:100%;justify-content:flex-end}.start-heading{flex-wrap:wrap;gap:16px}.start-hints{display:none}}
</style>