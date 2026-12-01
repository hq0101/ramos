<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {NAlert,NCheckbox,NInput,NSelect} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import * as api from '../api'
import PrivateKeyField from './PrivateKeyField.vue'
import {localizedError} from '../i18n/errors'
import type {ConnectionInput,CredentialStatus,CredentialUpdate} from '../types'
import {usesCredentials} from '../types'
const {t,te}=useI18n()
const props=defineProps<{profile:ConnectionInput;busy:boolean}>()
const mode=ref('password'),password=ref(''),privateKey=ref(''),passphrase=ref(''),persist=ref(false)
const keyPicking=ref(false)
const status=ref<CredentialStatus>(),loading=ref(false),error=ref('')
const initial={...props.profile}
let disposed=false
const ssh=computed(()=>['SSH','SFTP'].includes(props.profile.protocol))
const binding=(p:ConnectionInput)=>JSON.stringify([p.host,p.port,p.username,p.domain,p.protocol==='SFTP'?'SSH':p.protocol,p.jumpProfileID||'',p.ftpsMode||''])
const changed=computed(()=>binding(initial)!==binding(props.profile))
const options=computed(()=>[
 ...(status.value?.available?[{label:t('credential.keep'),value:'keep'}]:[]),
 {label:t('credential.password'),value:'password'},...(ssh.value?[{label:t('credential.privateKey'),value:'key'}]:[]),
 {label:status.value?.available?t('credential.removeLater'):t('credential.later'),value:'later'}
])
function clear(){password.value='';privateKey.value='';passphrase.value='';persist.value=false}
watch(()=>props.profile.protocol,()=>{clear();mode.value=status.value?.available?'keep':'password'})
watch(mode,clear)
onMounted(async()=>{
 if(!api.isDesktop||!initial.id||!usesCredentials(initial.protocol))return
 loading.value=true
 try{const result=await api.getCredentialStatus(initial);if(!disposed){status.value=result;if(result.available)mode.value='keep'}}
 catch(e){if(!disposed)error.value=String(e)}finally{loading.value=false}
})
onBeforeUnmount(()=>{disposed=true;clear()})
function getUpdate():CredentialUpdate{
 if(keyPicking.value)throw new Error(t('credential.errKeyPick'))
 if(loading.value)throw new Error(t('credential.errLoading'))
 const empty:CredentialUpdate={action:'keep',scope:'session',secret:{method:'password',password:'',privateKey:'',passphrase:''}}
 if(!api.isDesktop)return empty
 if(!usesCredentials(props.profile.protocol)||mode.value==='later')return {...empty,action:'remove'}
 if(mode.value==='keep')return empty
 // Blank optional fields do not prevent creating a profile without credentials.
 if(mode.value==='password'&&!password.value&&!status.value?.available&&!persist.value)return empty
 if(mode.value==='password'&&!password.value)throw new Error(t('credential.errPasswordRequired'))
 if(mode.value==='key'&&!privateKey.value.trim())throw new Error(t('credential.errKeyRequired'))
 return {action:'replace',scope:persist.value?'system':'session',secret:{method:mode.value==='key'?'key':'password',password:mode.value==='password'?password.value:'',privateKey:mode.value==='key'?privateKey.value:'',passphrase:mode.value==='key'?passphrase.value:''}}
}
function hasChanges(){return !!password.value||!!privateKey.value||!!passphrase.value||persist.value||mode.value==='later'&&!!status.value?.available}
defineExpose({getUpdate,hasChanges})
</script>
<template>
 <section v-if="usesCredentials(profile.protocol)" class="credentials" :aria-label="t('credential.sectionAria')">
  <div class="credential-heading"><strong>{{t('credential.title')}}</strong><span>{{t('credential.subtitle')}}</span></div>
  <n-alert v-if="!api.isDesktop" type="info" :show-icon="false">{{t('credential.desktopOnly')}}</n-alert>
  <n-alert v-if="error" type="warning">{{localizedError(error,t,te)}}{{t('credential.errorSuffix')}}</n-alert>
  <div class="form-grid">
   <label class="full">{{t('credential.method')}}<n-select v-model:value="mode" :options="options" :disabled="busy||loading" :aria-label="t('credential.methodAria')"/></label>
   <template v-if="mode==='password'"><label class="full">{{profile.protocol==='VNC'?t('credential.vncPassword'):t('credential.loginPassword')}}<n-input v-model:value="password" type="password" show-password-on="click" autocomplete="new-password" :disabled="!api.isDesktop||busy||loading" :placeholder="profile.protocol==='VNC'?t('credential.vncPlaceholder'):t('credential.passwordPlaceholder')" :aria-label="t('credential.savedPasswordAria')"/></label></template>
   <template v-if="mode==='key'"><private-key-field v-model="privateKey" :disabled="busy||loading" @busy="keyPicking=$event"/><label class="full">{{t('credential.passphrase')}}<n-input v-model:value="passphrase" :placeholder="t('credential.passphrasePlaceholder')" type="password" autocomplete="new-password" :disabled="!api.isDesktop||busy||loading" :aria-label="t('credential.savedPassphraseAria')"/></label></template>
  </div>
  <p v-if="mode==='keep'" class="form-note">{{t('credential.configured',{method:t(status?.method==='key'?'credential.privateKey':'credential.password'),scope:t(status?.scope==='system'?'credential.scopeSystem':'credential.scopeSessionValid')})}}</p>
  <n-alert v-if="mode==='keep'&&changed" type="warning" :show-icon="false">{{t('credential.bindingChanged')}}</n-alert>
  <p v-if="mode==='later'&&status?.available" class="form-note">{{t('credential.removeNote')}}</p>
  <template v-if="mode==='password'||mode==='key'">
   <p class="form-note"><n-checkbox v-model:checked="persist" :disabled="!api.isDesktop||busy||loading">{{t('credential.persist')}}</n-checkbox></p>
   <p class="form-note">{{persist?t('credential.persistSystemNote'):t('credential.persistSessionNote')}}</p>
  </template>
 </section>
 <p v-else class="form-note">{{profile.protocol==='Serial'?t('credential.serialNone'):t('credential.telnetNone')}}</p>
</template>
<style scoped>
.credentials{margin-top:20px;padding-top:16px;border-top:1px solid var(--line)}
.credential-heading{display:flex;gap:12px;align-items:baseline;flex-wrap:wrap;margin-bottom:12px}
.credential-heading span{font-size:12px;color:var(--muted)}
.credentials .form-grid{margin-top:12px}
</style>
