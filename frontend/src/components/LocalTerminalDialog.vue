<script setup lang="ts">
import {localGet,localSet} from '../localStore'
import { onBeforeUnmount,onMounted,ref } from 'vue'
import { NAlert,NButton,NInput,NModal,NSelect,NSwitch } from 'naive-ui'
import { isDesktop,listLocalShells } from '../api'
import type { LocalShell } from '../types'
import { useWorkspace } from '../stores/workspace'
import {useI18n} from 'vue-i18n'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const emit=defineEmits<{close:[]}>()
const store=useWorkspace(),shells=ref<LocalShell[]>([]),shell=ref(''),directory=ref(''),environment=ref(''),remember=ref(true),loading=ref(true),starting=ref(false),error=ref('')
let disposed=false
async function loadShells(){
  if(disposed)return
  loading.value=true;error.value=''
  if(!isDesktop){loading.value=false;return}
  try{const available=await listLocalShells();if(disposed)return;shells.value=available;let saved:{shell?:string;directory?:string}={};try{const value=JSON.parse(localGet('local-defaults')||'{}');if(value&&typeof value==='object'&&!Array.isArray(value))saved=value}catch{}
    shell.value=shells.value.find(s=>s.id===saved.shell)?.id||shells.value[0]?.id||'';directory.value=typeof saved.directory==='string'?saved.directory:''
  }catch(e){if(!disposed)error.value=String(e).replace(/^Error:\s*/,'')}finally{if(!disposed)loading.value=false}
}
onMounted(loadShells)
onBeforeUnmount(()=>{disposed=true})
async function start(){
  if(disposed||starting.value||loading.value||!isDesktop||!shell.value)return
  error.value='';const env:Record<string,string>=Object.create(null)
  for(const line of environment.value.split(/\r?\n/)){if(!line.trim())continue;const i=line.indexOf('=');const key=line.slice(0,i).trim();if(i<1||!/^[A-Za-z_][A-Za-z0-9_]*$/.test(key)){error.value='localDialog.envInvalid';return}env[key]=line.slice(i+1)}
  starting.value=true
  try{await store.openLocal({shell:shell.value,directory:directory.value.trim(),env,cols:80,rows:24},undefined,undefined,()=>disposed);if(disposed)return;if(remember.value){try{localSet('local-defaults',JSON.stringify({shell:shell.value,directory:directory.value.trim()}))}catch{}}emit('close')}
  catch(e){if(!disposed)error.value=String(e).replace(/^Error:\s*/,'')}finally{if(!disposed)starting.value=false}
}
</script>
<template>
  <n-modal :show="true" preset="card" :title="t('protocol.local')" :style="{width:'520px',maxWidth:'calc(100vw - 32px)'}" :mask-closable="!starting" :close-on-esc="!starting" :closable="!starting" @update:show="value=>{if(!value)emit('close')}">
    <n-alert v-if="!isDesktop" type="info">{{t('localDialog.desktopOnly')}}</n-alert>
    <form v-else @submit.prevent="start">
      <div class="form-grid">
        <label class="full">Shell<n-select v-model:value="shell" :options="shells.map(s=>({label:s.name,value:s.id}))" :loading="loading" :disabled="starting" :aria-label="t('localDialog.shellAria')"/></label>
        <label class="full">{{t('localDialog.directory')}}<n-input v-model:value="directory" :placeholder="t('localDialog.directoryPlaceholder')" :disabled="starting" :aria-label="t('localDialog.directory')"/></label>
        <label class="full">{{t('localDialog.environment')}}<n-input v-model:value="environment" type="textarea" :placeholder="t('localDialog.envPlaceholder')" :disabled="starting" :aria-label="t('localDialog.environmentAria')"/></label>
      </div>
      <p class="form-note"><n-switch v-model:value="remember" size="small" :disabled="starting" :aria-label="t('localDialog.rememberAria')"/> {{t('localDialog.remember')}}</p>
      <n-alert v-if="error" type="error" class="form-alert">{{localizedError(error,t,te)}}</n-alert>
      <p v-if="!loading&&!shells.length" class="form-note">{{error?t('localDialog.shellsLoadFailed'):t('localDialog.noShells')}}<n-button size="small" :disabled="starting" @click="loadShells">{{t('localDialog.redetect')}}</n-button></p>
      <div class="modal-footer"><n-button :disabled="starting" @click="emit('close')">{{t('common.cancel')}}</n-button><n-button type="primary" attr-type="submit" :loading="starting" :disabled="loading||!shell">{{t('localDialog.open')}}</n-button></div>
    </form>
  </n-modal>
</template>
