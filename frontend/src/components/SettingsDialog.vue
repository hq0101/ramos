<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {NAlert,NButton,NInputNumber,NModal,NSelect,NSwitch} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {usePreferences} from '../stores/preferences'
import {defaultPreferences,fontFamily,fontOptions,preferenceError} from '../preferences'
import {localizedError} from '../i18n/errors'
import {isDesktop} from '../api'
const {t,te}=useI18n()
const emit=defineEmits<{close:[];saved:[]}>()
const settings=usePreferences()
const draft=ref({...settings.values}),base=ref({...settings.values}),baseRevision=ref(settings.revision)
const section=ref('appearance'),error=ref(''),confirmAction=ref<'close'|'reload'>()
const sections=[{id:'appearance',label:'settingsDialog.sectionAppearance'},{id:'terminal',label:'settingsDialog.sectionTerminal'},{id:'interaction',label:'settingsDialog.sectionInteraction'}]
const fontSelectOptions=computed(()=>fontOptions.map(option=>({label:t(option.label),value:option.value})))
const dirty=computed(()=>JSON.stringify(draft.value)!==JSON.stringify(base.value))
watch(()=>[settings.ready,settings.revision],()=>{if(!dirty.value){draft.value={...settings.values};base.value={...settings.values};baseRevision.value=settings.revision}})
const invalid=computed(()=>preferenceError(draft.value))
const previewDark=computed(()=>draft.value.theme==='system'?settings.systemDark:draft.value.theme==='dark')
function close(){if(settings.busy)return;if(dirty.value)confirmAction.value='close';else emit('close')}
function restore(){draft.value=defaultPreferences();error.value=''}
async function reload(){
  if(await settings.load()){draft.value={...settings.values};base.value={...settings.values};baseRevision.value=settings.revision;error.value=''}
}
function requestReload(){if(dirty.value)confirmAction.value='reload';else void reload()}
function discard(){const action=confirmAction.value;confirmAction.value=undefined;if(action==='close')emit('close');else void reload()}
async function save(){
  if(invalid.value||settings.busy)return
  error.value=''
  try{await settings.save(draft.value,baseRevision.value);emit('saved');emit('close')}catch(e){error.value=String(e).replace(/^Error: /,'')}
}
function navigate(event:KeyboardEvent,index:number){
  if(!['ArrowUp','ArrowDown','Home','End'].includes(event.key))return
  event.preventDefault()
  const next=event.key==='Home'?0:event.key==='End'?2:(index+(event.key==='ArrowDown'?1:-1)+3)%3
  section.value=sections[next]!.id;document.getElementById('settings-tab-'+section.value)?.focus()
}
</script>
<template>
<n-modal show preset="card" :title="t('settingsDialog.title')" class="settings-dialog" :mask-closable="false" :closable="!settings.busy" :close-on-esc="!settings.busy" @update:show="value=>{if(!value)close()}">
  <div class="settings-layout">
    <nav class="settings-nav" role="tablist" :aria-label="t('settingsDialog.navLabel')" aria-orientation="vertical">
      <button v-for="(item,i) in sections" :id="'settings-tab-'+item.id" :key="item.id" role="tab" :aria-controls="'settings-panel-'+item.id" :aria-selected="section===item.id" :tabindex="section===item.id?0:-1" @click="section=item.id" @keydown="navigate($event,i)">{{t(item.label)}}</button>
    </nav>
    <div class="settings-content">
      <n-alert v-if="!isDesktop" type="info" :show-icon="false">{{t('settingsDialog.previewNotice')}}</n-alert>
      <n-alert v-if="error||settings.error" type="error" :show-icon="false">{{localizedError(error||settings.error,t,te)}}<div><n-button size="small" :loading="settings.busy" @click="requestReload">{{t('settingsDialog.reloadSettings')}}</n-button></div></n-alert>
      <n-alert v-if="!settings.ready&&!settings.error" type="info" :show-icon="false">{{t('settingsDialog.loading')}}</n-alert>
      <section v-show="section==='appearance'" id="settings-panel-appearance" role="tabpanel" aria-labelledby="settings-tab-appearance">
        <h3>{{t('settingsDialog.sectionAppearance')}}</h3><p class="settings-description">{{t('settingsDialog.appearanceDescription')}}</p>
        <label class="settings-field">{{t('settingsDialog.theme')}}<n-select v-model:value="draft.theme" :aria-label="t('settingsDialog.theme')" :options="[{label:t('settingsDialog.themeDark'),value:'dark'},{label:t('settingsDialog.themeLight'),value:'light'},{label:t('settingsDialog.themeSystem'),value:'system'}]" :disabled="settings.busy"/></label>
        <label class="settings-field">{{t('settingsDialog.language')}}<n-select v-model:value="draft.language" :aria-label="t('settingsDialog.language')" :options="[{label:t('settingsDialog.languageSystem'),value:'system'},{label:'简体中文',value:'zh-CN'},{label:'繁體中文',value:'zh-TW'},{label:'English',value:'en'}]" :disabled="settings.busy"/></label>
        <div class="theme-sample" :class="{light:!previewDark}"><div class="sample-tabs">{{t('settingsDialog.sampleTab')}} <span>{{t('settingsDialog.sampleTabName')}}</span></div><div class="sample-output"><span>user@server</span>:~$ ls<br/>documents&nbsp; downloads<br/>$ <span class="sample-cursor">&nbsp;</span></div></div>
        <p class="settings-note">{{t('settingsDialog.appearanceNote')}}</p>
      </section>
      <section v-show="section==='terminal'" id="settings-panel-terminal" role="tabpanel" aria-labelledby="settings-tab-terminal">
        <h3>{{t('settingsDialog.sectionTerminal')}}</h3><p class="settings-description">{{t('settingsDialog.terminalDescription')}}</p>
        <label class="settings-field">{{t('settingsDialog.font')}}<n-select v-model:value="draft.fontFamily" :aria-label="t('settingsDialog.fontAria')" :options="fontSelectOptions" :disabled="settings.busy"/></label>
        <p class="settings-note">{{t('settingsDialog.fontNote')}}</p>
        <div class="settings-grid"><label class="settings-field">{{t('settingsDialog.fontSize')}}<n-input-number v-model:value="draft.fontSize" :aria-label="t('settingsDialog.fontSizeAria')" :min="10" :max="28" :precision="0" :disabled="settings.busy"/></label><label class="settings-field">{{t('settingsDialog.lineHeight')}}<n-input-number v-model:value="draft.lineHeight" :aria-label="t('settingsDialog.lineHeightAria')" :min="1" :max="2" :step="0.05" :precision="2" :disabled="settings.busy"/></label></div>
        <div class="settings-grid"><label class="settings-field">{{t('settingsDialog.cursorStyle')}}<n-select v-model:value="draft.cursorStyle" :aria-label="t('settingsDialog.cursorStyle')" :options="[{label:t('settingsDialog.cursorBlock'),value:'block'},{label:t('settingsDialog.cursorBar'),value:'bar'},{label:t('settingsDialog.cursorUnderline'),value:'underline'}]" :disabled="settings.busy"/></label><div class="settings-field">{{t('settingsDialog.cursorBlink')}}<n-switch v-model:value="draft.cursorBlink" :aria-label="t('settingsDialog.cursorBlink')" :disabled="settings.busy"/></div></div>
        <div class="font-sample" :class="{light:!previewDark}" :style="{fontFamily:fontFamily(draft),fontSize:(draft.fontSize||13)+'px',lineHeight:draft.lineHeight||1.35}"><span>user@server</span>:~$ ls -la<br/>{{t('settingsDialog.terminalSample')}}<br/>$ <span class="cursor-preview" :class="[draft.cursorStyle,{blink:draft.cursorBlink}]">&nbsp;</span></div>
        <label class="settings-field">{{t('settingsDialog.scrollback')}}<n-input-number v-model:value="draft.scrollback" :aria-label="t('settingsDialog.scrollback')" :min="500" :max="50000" :step="500" :precision="0" :disabled="settings.busy"/></label>
        <p class="settings-note">{{t('settingsDialog.scrollbackNote')}}</p>
      </section>
      <section v-show="section==='interaction'" id="settings-panel-interaction" role="tabpanel" aria-labelledby="settings-tab-interaction">
        <h3>{{t('settingsDialog.sectionInteraction')}}</h3><p class="settings-description">{{t('settingsDialog.interactionDescription')}}</p>
        <div class="settings-switch"><div><label id="copy-select-label">{{t('settingsDialog.copyOnSelect')}}</label><p>{{t('settingsDialog.copyOnSelectHint')}}</p></div><n-switch v-model:value="draft.copyOnSelect" aria-labelledby="copy-select-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="right-paste-label">{{t('settingsDialog.rightClickPaste')}}</label><p>{{t('settingsDialog.rightClickPasteHint')}}</p></div><n-switch v-model:value="draft.rightClickPaste" aria-labelledby="right-paste-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="multiline-label">{{t('settingsDialog.multilineConfirm')}}</label><p>{{t('settingsDialog.multilineConfirmHint')}}</p></div><n-switch v-model:value="draft.confirmMultilinePaste" aria-labelledby="multiline-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="url-links-label">{{t('settingsDialog.urlLinks')}}</label><p>{{t('settingsDialog.urlLinksHint')}}</p></div><n-switch v-model:value="draft.urlLinks" aria-labelledby="url-links-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="desktop-keys-label">{{t('settingsDialog.desktopKeys')}}</label><p>{{t('settingsDialog.desktopKeysHint')}}</p></div><n-select v-model:value="draft.desktopKeys" :options="[{label:t('settingsDialog.keysLocal'),value:'local'},{label:t('settingsDialog.keysRemote'),value:'remote'},{label:t('settingsDialog.keysFullscreen'),value:'fullscreen'}]" aria-labelledby="desktop-keys-label" :disabled="settings.busy" style="width:190px"/></div>
        <div class="settings-switch"><div><label id="desktop-res-label">{{t('settingsDialog.desktopResolution')}}</label><p>{{t('settingsDialog.desktopResolutionHint')}}</p></div><n-select v-model:value="draft.desktopResolution" :options="[{label:t('settingsDialog.resSession'),value:'session'},{label:t('settingsDialog.resWindow'),value:'window'},{label:t('settingsDialog.resScreen'),value:'screen'}]" aria-labelledby="desktop-res-label" :disabled="settings.busy" style="width:190px"/></div>
        <div class="settings-switch"><div><label id="vnc-clipboard-label">{{t('settingsDialog.vncAutoClipboard')}}</label><p>{{t('settingsDialog.vncAutoClipboardHint')}}</p></div><n-switch v-model:value="draft.vncAutoClipboard" aria-labelledby="vnc-clipboard-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="rdp-clipboard-label">{{t('settingsDialog.rdpAutoClipboard')}}</label><p>{{t('settingsDialog.rdpAutoClipboardHint')}}</p></div><n-switch v-model:value="draft.rdpAutoClipboard" aria-labelledby="rdp-clipboard-label" :disabled="settings.busy"/></div>
        <div class="settings-switch"><div><label id="vnc-compression-label">{{t('settingsDialog.vncCompression')}}</label><p>{{t('settingsDialog.vncCompressionHint')}}</p></div><n-input-number v-model:value="draft.vncCompression" :min="0" :max="9" :disabled="settings.busy" aria-labelledby="vnc-compression-label" style="width:110px"/></div>
        <div class="settings-switch"><div><label id="vnc-quality-label">{{t('settingsDialog.vncQuality')}}</label><p>{{t('settingsDialog.vncQualityHint')}}</p></div><n-input-number v-model:value="draft.vncQuality" :min="0" :max="9" :disabled="settings.busy" aria-labelledby="vnc-quality-label" style="width:110px"/></div>
        <div class="settings-switch"><div><label id="vnc-cursor-label">{{t('settingsDialog.vncLocalCursor')}}</label><p>{{t('settingsDialog.vncLocalCursorHint')}}</p></div><n-switch v-model:value="draft.vncLocalCursor" aria-labelledby="vnc-cursor-label" :disabled="settings.busy"/></div>
        <p class="settings-note">{{t('settingsDialog.interactionNote')}}</p>
      </section>
    </div>
  </div>
  <template #footer><div class="settings-footer"><div class="settings-footer-note" role="status">{{invalid?t(invalid):t('settingsDialog.footerNote')}}</div><div class="settings-footer-actions"><n-button :disabled="settings.busy||!settings.ready" @click="restore">{{t('settingsDialog.restoreDefaults')}}</n-button><span/><n-button :disabled="settings.busy" @click="close">{{t('common.cancel')}}</n-button><n-button type="primary" :loading="settings.busy" :disabled="!settings.ready||!!invalid||!dirty" @click="save">{{t('common.save')}}</n-button></div></div></template>
</n-modal>
<n-modal :show="!!confirmAction" preset="dialog" :title="t('settingsDialog.discardTitle')" :content="t('settingsDialog.discardContent')" :positive-text="t('settingsDialog.discardConfirm')" :negative-text="t('settingsDialog.discardCancel')" :mask-closable="false" @positive-click="discard" @negative-click="confirmAction=undefined" @close="confirmAction=undefined"/>
</template>
<style>
.settings-dialog.n-card{width:760px;max-width:calc(100vw - 32px);max-height:calc(100dvh - 32px)}
.settings-dialog>.n-card-content{min-height:0;overflow:auto;padding:0!important}.settings-dialog>.n-card-header{flex-shrink:0;border-bottom:1px solid var(--line)}
.settings-dialog>.n-card__footer{flex-shrink:0;border-top:1px solid var(--line);padding:14px 22px}
</style>
<style scoped>
.settings-layout{display:flex;min-height:390px}.settings-nav{width:128px;flex-shrink:0;border-right:1px solid var(--line);padding:14px 8px;display:flex;flex-direction:column;gap:4px}.settings-nav button{padding:9px 14px;border:0;border-radius:4px;text-align:left;color:var(--muted);background:transparent}.settings-nav button[aria-selected=true]{color:var(--accent);background:var(--raised)}.settings-nav button:hover{background:var(--raised)}
.settings-content{flex:1;min-width:0;padding:18px 24px}.settings-content h3{margin:0 0 4px;font-size:16px}.settings-description,.settings-note{color:var(--muted);font-size:12px;line-height:1.7;margin:4px 0 16px}.settings-field{display:flex;flex-direction:column;align-items:stretch;gap:6px;font-size:13px;margin:14px 0}.settings-field>.n-switch{align-self:flex-start;margin-top:4px}.settings-grid{display:grid;grid-template-columns:1fr 1fr;gap:18px}.settings-grid .settings-field{min-width:0;margin-top:0}.settings-switch{display:flex;justify-content:space-between;gap:24px;padding:18px 0;border-bottom:1px solid var(--line);align-items:center}.settings-switch p{font-size:12px;line-height:1.7;color:var(--muted);margin:6px 0 0}.settings-switch label{font-size:13px}.settings-switch>.n-switch{flex-shrink:0}.settings-footer-note{font-size:12px;color:var(--muted);margin-bottom:12px}.settings-footer-actions{display:flex;gap:8px;align-items:center}.settings-footer-actions>span{flex:1}.theme-sample,.font-sample{border:1px solid var(--line);border-radius:5px;background:#0e1418;color:#d5e0e7;overflow:hidden}.theme-sample.light,.font-sample.light{background:#fcfdfd;color:#273c48}.sample-tabs{padding:8px 14px;border-bottom:1px solid var(--line);font:12px 'Segoe UI',sans-serif}.sample-tabs span{margin-left:24px}.sample-output{padding:18px;font:13px/1.6 monospace}.font-sample{padding:14px;min-height:86px;white-space:nowrap;overflow:auto}.sample-output>span,.font-sample>span{color:#78dbbd}.light .sample-output>span,.font-sample.light>span{color:#16775d}.sample-cursor,.cursor-preview{display:inline-block;width:.65em;height:1em;background:currentColor;vertical-align:-.12em}.cursor-preview.bar{width:2px}.cursor-preview.underline{height:2px;vertical-align:-.15em}.cursor-preview.blink{animation:settings-cursor 1s step-end infinite}@keyframes settings-cursor{50%{opacity:0}}@media(prefers-reduced-motion:reduce){.cursor-preview.blink{animation:none}}@media(max-width:580px){.settings-nav{width:82px;padding:10px 4px}.settings-nav button{padding:9px 10px}.settings-content{padding:16px}.settings-grid{gap:10px}}
</style>
