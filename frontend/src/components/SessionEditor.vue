<script setup lang="ts">
import {computed,nextTick,onMounted,reactive,ref} from 'vue'
import {NAlert,NButton,NInput,NInputNumber,NModal,NSelect} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import CredentialFields from './CredentialFields.vue'
import ProtocolIcon from './ProtocolIcon.vue'
import AppIcon from './AppIcon.vue'
import SerialFields from './SerialFields.vue'
import SshNetworkFields from './SshNetworkFields.vue'
import {protocolDefaults,protocolLabels,defaultSerial,usesCredentials,UNGROUPED} from '../types'
import type {ConnectionInput,ConnectionSaveResult,Protocol} from '../types'
import {useWorkspace} from '../stores/workspace'
import {usePreferences} from '../stores/preferences'
import {fontOptions} from '../preferences'
import {isDesktop} from '../api'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const props=defineProps<{initial:ConnectionInput}>()
const emit=defineEmits<{close:[];saved:[result:ConnectionSaveResult,connect:boolean]}>()
const store=useWorkspace(),prefsStore=usePreferences(),form=reactive<ConnectionInput>(JSON.parse(JSON.stringify(props.initial))),credentials=ref<InstanceType<typeof CredentialFields>>()
if(form.protocol==='Serial')form.serial??=defaultSerial()
form.term??={}
const saving=ref(false),error=ref(''),discard=ref(false),errors=ref<Record<string,string>>({})
onMounted(()=>{nextTick(()=>{const sel=!props.initial.id?(form.protocol==='Serial'?'[data-field="device"] input':'[data-field="host"] input'):'[data-field="name"] input';document.querySelector<HTMLElement>(sel)?.focus()})})
const section=ref('connection'),initialSnapshot=JSON.stringify(form)
const needsUser=computed(()=>!['VNC','Telnet','Serial'].includes(form.protocol))
const sections=computed(()=>[
 {id:'connection',label:t('common.connect'),icon:'connect' as const},
 ...(form.protocol!=='Serial'?[{id:'authentication',label:t('sessionEditor.sectionAuthentication'),icon:'ssh' as const}]:[]),
 ...(['SSH','Telnet','Serial'].includes(form.protocol)?[{id:'terminal',label:t('sessionEditor.sectionTerminal'),icon:'text' as const}]:[]),
 ...(['SSH','SFTP'].includes(form.protocol)?[{id:'network',label:t('sessionEditor.sectionNetwork'),icon:'connect' as const}]:[]),
 ...(['RDP','VNC'].includes(form.protocol)?[{id:'display',label:t('sessionEditor.sectionDisplay'),icon:'rdp' as const}]:[])
])
const headings=computed<Record<string,string>>(()=>({connection:t('sessionEditor.headingConnection'),authentication:t('sessionEditor.sectionAuthentication'),terminal:t('sessionEditor.sectionTerminal'),display:t('sessionEditor.sectionDisplay'),network:t('sessionEditor.sectionNetwork')}))
const hints=computed<Record<string,string>>(()=>({connection:t('sessionEditor.hintConnection'),authentication:t('sessionEditor.hintAuthentication'),terminal:t('sessionEditor.hintTerminal'),display:t('sessionEditor.hintDisplay'),network:t('sessionEditor.hintNetwork')}))
const groupOptions=computed(()=>[...new Set([UNGROUPED,...store.profiles.map(p=>p.group),...store.emptyGroups])].map(value=>({label:value===UNGROUPED?t('library.ungrouped'):value,value})))
const resolution=computed({get:()=>form.desktopWidth?form.desktopWidth+'x'+form.desktopHeight:'window',set:(value:string)=>{const [w,h]=value==='window'?[0,0]:value.split('x').map(Number);form.desktopWidth=w;form.desktopHeight=h}})
const resolutions=computed(()=>{
 const options=[{label:t('sessionEditor.resolutionWindow'),value:'window'},...['1280x720','1920x1080','2560x1440','3840x2160'].map(value=>({label:value.replace('x',' × '),value}))]
 if(!options.some(p=>p.value===resolution.value))options.push({label:resolution.value.replace('x',' × '),value:resolution.value})
 return options
})
function change(protocol:Protocol){
 const old=protocolDefaults.find(p=>p.id===form.protocol)
 if(form.port===old?.port)form.port=protocolDefaults.find(p=>p.id===protocol)!.port
 form.protocol=protocol;errors.value={};error.value=''
 if(protocol==='Serial'){form.serial??=defaultSerial();form.host='';form.port=0}
 if(protocol==='FTPS')form.ftpsMode??='explicit'
 if(!sections.value.some(s=>s.id===section.value))section.value='connection'
}
function setTerm(key:string,value:unknown){form.term??={};if(value===undefined||value===null||value==='')delete (form.term as Record<string,unknown>)[key];else (form.term as Record<string,unknown>)[key]=value}
function changeTLS(mode:string){const old=form.ftpsMode==='implicit'?990:21;if(form.port===old)form.port=mode==='implicit'?990:21;form.ftpsMode=mode}
function close(){if(saving.value)return;if(JSON.stringify(form)!==initialSnapshot||credentials.value?.hasChanges()){discard.value=true;return}emit('close')}
function dismissDiscard(){discard.value=false}
function confirmDiscard(){discard.value=false;emit('close')}
function sectionKeys(event:KeyboardEvent,index:number){
 if(!['ArrowDown','ArrowUp','Home','End'].includes(event.key))return
 event.preventDefault()
 const n=sections.value.length,next=event.key==='Home'?0:event.key==='End'?n-1:(index+(event.key==='ArrowDown'?1:-1)+n)%n
 section.value=sections.value[next]!.id;nextTick(()=>document.getElementById('editor-tab-'+section.value)?.focus())
}
async function save(connect=false){
 if(saving.value)return
 errors.value={};error.value=''
 if(form.protocol==='Serial'){if(!form.serial?.device?.trim())errors.value.device=t('sessionEditor.deviceRequired')}else{
 if(!form.host.trim()||/[\s/@?#]/.test(form.host))errors.value.host=t('sessionEditor.hostInvalid')
 if(!Number.isInteger(form.port)||form.port<1||form.port>65535)errors.value.port=t('sessionEditor.portRange')
 }
 if(needsUser.value&&!form.username.trim())errors.value.username=t('sessionEditor.usernameRequired')
 if(form.name.trim().length>80)errors.value.name=t('sessionEditor.nameTooLong')
 if(form.note&&form.note.length>500)errors.value.note=t('sessionEditor.noteTooLong')
 if(form.term?.fontSize!==undefined&&(form.term.fontSize<10||form.term.fontSize>28)||form.term?.scrollback!==undefined&&(form.term.scrollback<500||form.term.scrollback>50000)||form.term?.lineHeight!==undefined&&(form.term.lineHeight<1||form.term.lineHeight>2))errors.value.term=t('sessionEditor.termRange')
 if(Object.keys(errors.value).length){
  const first=Object.keys(errors.value)[0]!
  section.value=first==='term'?'terminal':first==='note'?'connection':'connection';await nextTick()
  const field=document.querySelector<HTMLElement>('[data-field="'+first+'"]')
  field?.scrollIntoView({block:'nearest'});field?.querySelector('input')?.focus();return
 }
 saving.value=true
 try{
  let update
  try{update=credentials.value?.getUpdate()}catch(e){section.value='authentication';throw e}
  const host=form.protocol==='Serial'?form.serial!.device.trim():form.host.trim()
  const result=await store.save({...form,name:form.name.trim()||host,host,port:form.protocol==='Serial'?0:form.port,username:needsUser.value?form.username.trim():'',domain:form.protocol==='RDP'?form.domain.trim():'',desktopWidth:form.protocol==='RDP'?form.desktopWidth||0:0,desktopHeight:form.protocol==='RDP'?form.desktopHeight||0:0,serial:form.protocol==='Serial'?form.serial:undefined,jumpProfileID:['SSH','SFTP'].includes(form.protocol)?form.jumpProfileID||'':'',tunnels:form.protocol==='SSH'?form.tunnels||[]:[],ftpsMode:form.protocol==='FTPS'?form.ftpsMode||'explicit':'',note:(form.note||'').trim(),term:form.term&&Object.keys(form.term).length?form.term:undefined},update)
  emit('saved',result,connect)
 }catch(e){error.value=String(e).replace(/^Error:\s*/,'')}
 finally{saving.value=false}
}
</script>
<template>
<n-modal :show="true" preset="card" :title="initial.id?t('sessionEditor.propertiesTitle'):t('sessionEditor.newTitle')" class="connection-modal session-editor" :style="{width:'760px',maxWidth:'calc(100vw - 32px)',height:'min(720px, calc(100dvh - 32px))'}" :content-style="{display:'flex',overflow:'hidden',minHeight:'0',padding:'0'}" :mask-closable="false" :close-on-esc="!saving&&!discard" :closable="!saving" @update:show="v=>{if(!v)close()}">
 <form id="connection-editor" @submit.prevent="save(isDesktop)">
  <div class="editor-protocols" role="group" :aria-label="t('sessionEditor.protocolGroup')">
   <button v-for="p in protocolDefaults" :key="p.id" type="button" :class="{selected:form.protocol===p.id}" :disabled="saving" :aria-label="p.id+' '+t(protocolLabels[p.id])" :aria-pressed="form.protocol===p.id" @click="change(p.id)"><protocol-icon :protocol="p.id" :size="22"/><span>{{p.id}}</span></button>
  </div>
  <div class="editor-layout">
   <nav class="editor-sections" role="tablist" aria-orientation="vertical" :aria-label="t('sessionEditor.sectionsLabel')">
    <button v-for="(s,i) in sections" :id="'editor-tab-'+s.id" :key="s.id" type="button" role="tab" :aria-selected="section===s.id" :aria-controls="'editor-panel-'+s.id" :tabindex="section===s.id?0:-1" :class="{selected:section===s.id}" @click="section=s.id" @keydown="sectionKeys($event,i)"><app-icon :name="s.icon"/>{{s.label}}<span v-if="s.id==='connection'&&(errors.host||errors.port||errors.username||errors.name)||s.id==='terminal'&&errors.term" class="editor-error-dot"/></button>
    <div class="editor-protocol-note">{{t(protocolLabels[form.protocol])}}<small>{{form.protocol}}</small></div>
   </nav>
   <div class="editor-content">
    <header><h3>{{headings[section]}}</h3><p>{{hints[section]}}</p></header>
    <section v-show="section==='connection'" id="editor-panel-connection" role="tabpanel" aria-labelledby="editor-tab-connection">
     <serial-fields v-if="form.protocol==='Serial'&&form.serial" :options="form.serial" :disabled="saving"/>
     <small v-if="errors.device" class="field-error">{{errors.device}}</small>
     <div v-if="form.protocol!=='Serial'" class="form-grid">
      <label data-field="name" class="full">{{t('sessionEditor.nameLabel')}}<n-input v-model:value="form.name" :placeholder="t('sessionEditor.namePlaceholder')" :disabled="saving" :status="errors.name?'error':undefined" :aria-label="t('sessionEditor.nameAria')"/><small v-if="errors.name" class="field-error">{{errors.name}}</small></label>
      <label data-field="host" class="full">{{t('sessionEditor.host')}}<n-input v-model:value="form.host" :placeholder="t('sessionEditor.hostPlaceholder')" :disabled="saving" :status="errors.host?'error':undefined" :aria-invalid="!!errors.host" :aria-label="t('sessionEditor.host')"/><small v-if="errors.host" class="field-error">{{errors.host}}</small></label>
      <label data-field="port">{{t('sessionEditor.port')}}<n-input-number v-model:value="form.port" :min="1" :max="65535" :precision="0" :show-button="false" :disabled="saving" :status="errors.port?'error':undefined" :aria-label="t('sessionEditor.port')"/><small v-if="errors.port" class="field-error">{{errors.port}}</small></label>
      <label v-if="needsUser" data-field="username">{{t('sessionEditor.username')}}<n-input v-model:value="form.username" :placeholder="t('sessionEditor.usernamePlaceholder')" :disabled="saving" :status="errors.username?'error':undefined" :aria-invalid="!!errors.username" :aria-label="t('sessionEditor.username')"/><small v-if="errors.username" class="field-error">{{errors.username}}</small></label>
      <label v-if="form.protocol==='RDP'" class="full">{{t('sessionEditor.domain')}}<n-input v-model:value="form.domain" :disabled="saving" :placeholder="t('sessionEditor.domainPlaceholder')" :aria-label="t('sessionEditor.domainAria')"/></label>
      <label v-if="form.protocol==='FTPS'" class="full">{{t('sessionEditor.tlsMode')}}<n-select :value="form.ftpsMode||'explicit'" @update:value="changeTLS" :options="[{value:'explicit',label:t('sessionEditor.tlsExplicit')},{value:'implicit',label:t('sessionEditor.tlsImplicit')}]" :disabled="saving" :aria-label="t('sessionEditor.tlsModeAria')"/><small>{{t('sessionEditor.tlsHint')}}</small></label>
      <label class="full">{{t('sessionEditor.group')}}<n-select v-model:value="form.group" :options="groupOptions" filterable tag :disabled="saving" :aria-label="t('sessionEditor.group')"/><small>{{t('sessionEditor.groupHint')}}</small></label>
      <label class="full">{{t('sessionEditor.noteLabel')}}<n-input v-model:value="form.note" type="textarea" :autosize="{minRows:1,maxRows:3}" :placeholder="t('sessionEditor.notePlaceholder')" :disabled="saving" :aria-label="t('sessionEditor.noteLabel')"/></label>
     </div>
     <n-alert v-if="form.protocol==='FTP'" type="warning" style="margin-top:16px">{{t('sessionEditor.ftpWarning')}}</n-alert>
     <div v-if="form.protocol!=='Serial'" class="editor-next"><span>{{form.protocol==='Telnet'?t('sessionEditor.telnetLoginNote'):t('sessionEditor.credentialsNote')}}</span><n-button v-if="usesCredentials(form.protocol)" size="small" text @click="section='authentication'">{{t('sessionEditor.setCredentials')}}</n-button></div>
    </section>
    <section v-show="section==='authentication'" id="editor-panel-authentication" role="tabpanel" aria-labelledby="editor-tab-authentication"><credential-fields ref="credentials" :profile="form" :busy="saving"/><p v-if="form.protocol==='Telnet'" class="form-note">{{t('sessionEditor.telnetWarning')}}</p></section>
    <section v-if="['SSH','Telnet','Serial'].includes(form.protocol)" v-show="section==='terminal'" id="editor-panel-terminal" role="tabpanel" aria-labelledby="editor-tab-terminal"><div class="form-grid">
     <label>{{t('sessionEditor.termFontSize')}}<n-input-number :value="form.term?.fontSize??null" @update:value="v=>setTerm('fontSize',v)" :min="10" :max="28" :precision="0" :show-button="false" :placeholder="t('sessionEditor.globalValue',{value:prefsStore.values.fontSize})" :disabled="saving" :aria-label="t('sessionEditor.termFontSize')"/></label>
     <label>{{t('sessionEditor.termScrollback')}}<n-input-number :value="form.term?.scrollback??null" @update:value="v=>setTerm('scrollback',v)" :min="500" :max="50000" :precision="0" :show-button="false" :placeholder="t('sessionEditor.globalValue',{value:prefsStore.values.scrollback})" :disabled="saving" :aria-label="t('sessionEditor.termScrollback')"/></label>
     <label>{{t('sessionEditor.termFontFamily')}}<n-select :value="form.term?.fontFamily||''" @update:value="v=>setTerm('fontFamily',v||undefined)" :options="[{label:t('sessionEditor.inherit'),value:''},...fontOptions]" :disabled="saving" :aria-label="t('sessionEditor.termFontFamily')"/></label>
     <label>{{t('sessionEditor.termLineHeight')}}<n-input-number :value="form.term?.lineHeight??null" @update:value="v=>setTerm('lineHeight',v)" :min="1" :max="2" :step="0.05" :show-button="false" :placeholder="t('sessionEditor.globalValue',{value:prefsStore.values.lineHeight})" :disabled="saving" :aria-label="t('sessionEditor.termLineHeight')"/></label>
     <label>{{t('sessionEditor.termCursorStyle')}}<n-select :value="form.term?.cursorStyle||''" @update:value="v=>setTerm('cursorStyle',v||undefined)" :options="[{label:t('sessionEditor.inherit'),value:''},{label:'Block',value:'block'},{label:'Bar',value:'bar'},{label:'Underline',value:'underline'}]" :disabled="saving" :aria-label="t('sessionEditor.termCursorStyle')"/></label>
     <label>{{t('sessionEditor.termCursorBlink')}}<n-select :value="form.term?.cursorBlink===undefined?'':(form.term.cursorBlink?'on':'off')" @update:value="v=>setTerm('cursorBlink',v===''?undefined:v==='on')" :options="[{label:t('sessionEditor.inherit'),value:''},{label:t('sessionEditor.cursorOn'),value:'on'},{label:t('sessionEditor.cursorOff'),value:'off'}]" :disabled="saving" :aria-label="t('sessionEditor.termCursorBlink')"/></label>
    </div><small v-if="errors.term" class="field-error">{{errors.term}}</small><p class="form-note">{{t('sessionEditor.termHint')}}</p></section>
    <section v-if="['SSH','SFTP'].includes(form.protocol)" v-show="section==='network'" id="editor-panel-network" role="tabpanel" aria-labelledby="editor-tab-network"><ssh-network-fields :profile="form" :profiles="store.profiles" :disabled="saving"/></section>
    <section v-if="['RDP','VNC'].includes(form.protocol)" v-show="section==='display'" id="editor-panel-display" role="tabpanel" aria-labelledby="editor-tab-display">
     <div v-if="form.protocol==='RDP'" class="form-grid"><label class="full">{{t('sessionEditor.resolution')}}<n-select v-model:value="resolution" :options="resolutions" :disabled="saving" :aria-label="t('sessionEditor.resolution')"/><small>{{t('sessionEditor.resolutionHint')}}</small></label></div>
     <div v-else class="display-source"><protocol-icon protocol="VNC" :size="30"/><div><strong>{{t('sessionEditor.vncResolutionTitle')}}</strong><p>{{t('sessionEditor.vncResolutionHint')}}</p></div></div>
     <p class="display-note">{{t('sessionEditor.displayNote')}}</p>
    </section>
   </div>
  </div>
 </form>
 <template #footer>
  <n-alert v-if="error" type="error" role="alert" class="editor-error">{{localizedError(error,t,te)}}</n-alert>
  <div class="editor-footer"><span>{{initial.id?t('sessionEditor.editNotice'):t('sessionEditor.createNotice')}}</span><n-button :disabled="saving" @click="close">{{t('common.cancel')}}</n-button><n-button :loading="saving" :type="isDesktop?'default':'primary'" @click="save()">{{t('common.save')}}</n-button><n-button v-if="isDesktop" type="primary" :loading="saving" @click="save(true)">{{t('sessionEditor.saveAndConnect')}}</n-button></div>
 </template>
</n-modal>
<n-modal :show="discard" preset="dialog" type="warning" :title="t('sessionEditor.discardTitle')" :content="t('sessionEditor.unsavedChanges')" :positive-text="t('sessionEditor.discardChanges')" :negative-text="t('sessionEditor.keepEditing')" :positive-button-props="{type:'warning'}" :mask-closable="false" @positive-click="confirmDiscard" @negative-click="dismissDiscard" @update:show="v=>{if(!v)dismissDiscard()}"/>
</template>
<style scoped>
#connection-editor{display:flex;flex-direction:column;flex:1;min-height:0;min-width:0}
.editor-protocols{display:flex;flex-wrap:wrap;flex-shrink:0;gap:8px;padding:0 20px 16px;border-bottom:1px solid var(--line)}
.editor-protocols button{display:flex;align-items:center;justify-content:center;gap:8px;flex:1;padding:11px 7px;background:transparent;color:var(--muted);border:1px solid var(--line);border-radius:5px;font-size:13px}
.editor-protocols button:hover{background:var(--raised)}.editor-protocols button.selected{border-color:var(--accent);color:var(--text);background:color-mix(in srgb,var(--accent) 9%,transparent)}
.editor-layout{display:grid;grid-template-columns:152px minmax(0,1fr);flex:1;min-height:0;overflow:hidden}
.editor-sections{display:flex;flex-direction:column;gap:4px;overflow-y:auto;padding:16px 10px;background:color-mix(in srgb,var(--bg) 50%,transparent);border-right:1px solid var(--line)}
.editor-sections>button{display:flex;align-items:center;gap:9px;border:0;border-radius:4px;background:transparent;color:var(--muted);padding:10px;font-size:13px;text-align:left}
.editor-sections>button.selected{background:var(--raised);color:var(--text);box-shadow:inset 2px 0 var(--accent)}.editor-sections>button:hover{background:var(--raised)}
.editor-protocol-note{margin-top:auto;padding:22px 10px 0;color:var(--muted);font-size:11px}.editor-protocol-note small{display:block;margin-top:5px;font:11px Consolas,monospace}
.editor-content{padding:22px 26px 26px;min-width:0;min-height:0;overflow-y:auto;overscroll-behavior:contain}.editor-content>header{margin-bottom:22px}.editor-content h3{font-size:15px;font-weight:600}.editor-content header p{margin-top:5px;color:var(--muted);font-size:12px}
.editor-content :deep(.credentials){margin:0;padding:0;border:0}.editor-content :deep(.credential-heading){display:none}
.editor-content small{font-size:12px;line-height:1.6;color:var(--muted)}.editor-content .field-error{color:#d87173}
.editor-next{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin-top:24px;padding-top:16px;border-top:1px solid var(--line);font-size:12px;color:var(--muted)}
.editor-footer{display:flex;align-items:center;gap:10px}.editor-footer>span{margin-right:auto;font-size:12px;color:var(--muted)}
.editor-error{margin-bottom:12px}.editor-error-dot{margin-left:auto;width:5px;height:5px;border-radius:50%;background:#e58a88}
.display-source{display:flex;gap:14px;align-items:flex-start}.display-source strong{font-size:13px}.display-source p,.display-note{font-size:12px;line-height:1.8;color:var(--muted);margin-top:10px}.display-note{margin-top:25px;border-top:1px solid var(--line);padding-top:14px}
@media(max-width:600px){.editor-layout{grid-template-columns:112px minmax(0,1fr)}.editor-content{padding:16px}.editor-protocols{gap:4px;padding:0 10px 12px}.editor-protocols button{flex-direction:column;gap:4px}.editor-footer>span{display:none}.editor-sections{padding:12px 4px}.editor-sections>button{padding:10px 7px;font-size:12px}}
</style>
