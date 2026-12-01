<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue'
import { NModal,NAlert,NButton,NCheckbox,NInput,NRadioGroup,NRadio } from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {isDesktop} from '../api'
import PrivateKeyField from './PrivateKeyField.vue'
import {localizedError} from '../i18n/errors'
import type { ConnectionProfile,ServerIdentity,CredentialStatus } from '../types'
import type {ConnectDecisionPayload} from '../composables/useConnectPipeline'
import {usesCredentials,connectionAddress} from '../types'
const {t,te}=useI18n()
// Decision-only modal: the connect pipeline owns probe/connect/cancel and the tab carries progress and errors.
const props=defineProps<{profile:ConnectionProfile;identity?:ServerIdentity;saved?:CredentialStatus;credentialError?:string}>(),emit=defineEmits<{decided:[payload:ConnectDecisionPayload];cancel:[]}>()
const keyPicking=ref(false)
const identity=computed(()=>props.identity),saved=computed(()=>props.saved)
const error=ref(''),confirmed=ref(props.identity?.known??false),remember=ref(true),decision=ref<'block'|'once'|'replace'>('block'),method=ref<'password'|'key'|'interactive'>('password'),password=ref(''),key=ref(''),passphrase=ref('')
const needsIdentity=computed(()=>['SSH','SFTP','RDP'].includes(props.profile.protocol))
const sshAuth=computed(()=>['SSH','SFTP'].includes(props.profile.protocol))
const useSaved=ref(props.saved?.available??false)
const identityBlocked=computed(()=>needsIdentity.value&&(!identity.value||(identity.value.changed?decision.value==='block':!confirmed.value)))
const connectDisabled=computed(()=>keyPicking.value||identityBlocked.value)
function clearSecrets(){password.value='';key.value='';passphrase.value=''}
watch([method,useSaved],clearSecrets)
function submit(){
 if(connectDisabled.value)return
 if(!useSaved.value&&sshAuth.value&&method.value==='key'&&!key.value.trim()){error.value='connect.keyRequired';return}
 emit('decided',{useSaved:useSaved.value,method:method.value,password:!useSaved.value&&method.value==='password'?password.value:'',privateKey:!useSaved.value&&method.value==='key'?key.value:'',passphrase:!useSaved.value&&method.value==='key'?passphrase.value:'',remember:remember.value,identityDecision:identity.value?.changed&&decision.value!=='block'?decision.value:undefined,fingerprint:identity.value?.fingerprint||''})
 clearSecrets()
}
onBeforeUnmount(clearSecrets)
</script>
<template>
  <n-modal :show="true" preset="card" :title="t('connect.title',{name:profile.name})" :style="{width:'580px',maxWidth:'calc(100vw - 32px)',maxHeight:'calc(100dvh - 32px)'}" :content-style="{overflowY:'auto'}" :mask-closable="false" @update:show="value=>{if(!value)emit('cancel')}">
    <n-alert v-if="!isDesktop" type="info">{{t('connect.desktopOnly')}}</n-alert>
    <template v-else>
      <p class="modal-description">{{profile.protocol}} · {{profile.username?profile.username+'@':''}}{{connectionAddress(profile)}}</p>
      <p v-if="profile.jumpProfileID" class="form-note">{{t('connect.jumpNote')}}</p>
      <n-alert v-if="error" type="error">{{localizedError(error,t,te)}}</n-alert>
      <n-alert v-if="identity" :type="identity.changed?'error':identity.known?'success':'warning'" :title="identity.changed?(decision==='block'?t('connect.identityChangedBlocked'):t('connect.identityChangedWarn')):identity.known?t('connect.identityKnown'):t('connect.identityFirst')">
        <div class="fingerprint">{{identity.algorithm}}<br>{{identity.fingerprint}}</div>
        <p v-if="identity.changed" class="fingerprint">{{t('connect.previousFingerprint',{fingerprint:identity.previous})}}</p>
        <p v-if="identity.notBefore" class="form-note">{{t('connect.certSubject',{subject:identity.subject})}}<br>{{t('connect.certValidity',{from:identity.notBefore.slice(0,10),to:identity.notAfter.slice(0,10)})}}</p>
      </n-alert>
      <form v-if="!needsIdentity||identity" @submit.prevent="submit">
        <n-alert v-if="profile.protocol==='Telnet'" type="warning">{{t('connect.telnetWarning')}}</n-alert>
        <template v-if="identity"><p v-if="!identity.known&&!identity.changed" class="form-note"><n-checkbox v-model:checked="confirmed">{{t('connect.confirmFingerprint')}}</n-checkbox></p>
        <p v-if="!identity.changed" class="form-note"><n-checkbox v-model:checked="remember">{{t('connect.rememberIdentity')}}</n-checkbox></p>
        <template v-if="identity.changed">
          <n-alert type="warning">{{t('connect.identityChangedBody')}}</n-alert>
          <n-radio-group v-model:value="decision" class="form-note decision-group">
            <n-radio value="block">{{t('connect.decisionBlock')}}</n-radio>
            <n-radio value="once">{{t('connect.decisionOnce')}}</n-radio>
            <n-radio value="replace">{{t('connect.decisionReplace')}}</n-radio>
          </n-radio-group>
        </template></template>
        <n-alert v-if="profile.protocol==='VNC'" type="warning">{{t('connect.vncWarning')}}</n-alert>
        <n-alert v-if="profile.protocol==='FTP'" type="warning">{{t('connect.ftpWarning')}}</n-alert>
        <p v-if="profile.protocol==='FTPS'" class="form-note">{{t(profile.ftpsMode==='implicit'?'configuration.implicitTls':'configuration.explicitTls')}} · {{t('connect.ftpsNote')}}</p>
        <p v-if="profile.protocol==='Serial'" class="form-note">{{t('connect.serialNote',{baud:profile.serial?.baudRate,dataBits:profile.serial?.dataBits,stopBits:profile.serial?.stopBits})}}</p>
        <template v-if="usesCredentials(profile.protocol)">
        <n-alert v-if="credentialError" type="warning">{{localizedError(credentialError,t,te)}}{{t('connect.credentialErrorSuffix')}}</n-alert>
        <p v-if="saved?.available" class="form-note"><n-checkbox v-model:checked="useSaved">{{t('connect.useSaved',{method:t(saved.method==='key'?'credential.privateKey':'credential.password'),scope:t(saved.scope==='system'?'credential.scopeSystem':'credential.scopeSession')})}}</n-checkbox></p>
        <template v-if="!useSaved">
        <n-radio-group v-if="sshAuth" v-model:value="method" class="form-note"><n-radio value="password">{{t('credential.password')}}</n-radio><n-radio value="key">{{t('credential.privateKey')}}</n-radio><n-radio value="interactive">{{t('connect.interactive')}}</n-radio></n-radio-group>
        <div class="form-grid" style="margin-top:16px">
          <label v-if="method==='password'" class="full">{{t('credential.password')}}<n-input v-model:value="password" type="password" show-password-on="click" autocomplete="off" :aria-label="t('connect.passwordAria')"/></label>
          <template v-else-if="method==='key'"><private-key-field v-model="key" @busy="keyPicking=$event"/><label class="full">{{t('credential.passphrase')}}<n-input v-model:value="passphrase" :placeholder="t('credential.passphrasePlaceholder')" type="password" autocomplete="off" :aria-label="t('credential.passphrase')"/></label></template>
        </div>
        <p v-if="method==='interactive'" class="form-note">{{t('connect.interactiveNote')}}</p>
        <p class="form-note">{{t('connect.sessionInputNote')}}</p></template>
        <p v-else class="form-note">{{t('connect.savedCredentialNote')}}</p></template>
        <div class="modal-footer"><n-button @click="emit('cancel')">{{t('common.cancel')}}</n-button><n-button type="primary" attr-type="submit" :disabled="connectDisabled">{{t('common.connect')}}</n-button></div>
      </form>
    </template>
  </n-modal>
</template>
<style scoped>.fingerprint{font:12px Consolas,monospace;overflow-wrap:anywhere;line-height:1.8}.decision-group{display:grid;gap:8px;margin-top:12px}</style>