<script setup lang="ts">
import {computed} from 'vue'
import {NButton,NInput,NInputNumber,NSelect} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import type {ConnectionInput,ConnectionProfile} from '../types'
const {t}=useI18n()
const props=defineProps<{profile:ConnectionInput;profiles:ConnectionProfile[];disabled:boolean}>()
const hops=computed(()=>[{value:'',label:t('configuration.directConnect')},...props.profiles.filter(p=>p.protocol==='SSH'&&p.id!==props.profile.id).map(p=>({value:p.id,label:p.name+' · '+p.host}))])
const tunnelKinds=['local','remote','dynamic']
function add(){(props.profile.tunnels??=[]).push({id:crypto.randomUUID(),name:'',kind:'local',bindHost:'127.0.0.1',bindPort:8080,targetHost:'127.0.0.1',targetPort:80})}
</script>
<template>
 <div class="network-fields">
  <label>{{t('sshNetwork.jump')}}<n-select v-model:value="profile.jumpProfileID" :options="hops" :disabled="disabled" :placeholder="t('configuration.directConnect')" filterable :aria-label="t('sshNetwork.jump')"/></label>
  <p class="form-note">{{t('sshNetwork.jumpNote')}}</p>
  <template v-if="profile.protocol==='SSH'">
   <div class="tunnel-heading"><h4>{{t('sshNetwork.tunnels')}}</h4><n-button size="small" :disabled="disabled||(profile.tunnels?.length||0)>=8" @click="add">{{t('sshNetwork.addTunnel')}}</n-button></div>
   <p class="form-note">{{t('sshNetwork.tunnelsNote')}}</p>
   <div v-for="(tunnel,index) in profile.tunnels" :key="tunnel.id" class="tunnel-card">
    <header><strong>{{t('configuration.field.tunnel',{index:index+1})}}</strong><n-button size="tiny" :disabled="disabled" @click="profile.tunnels?.splice(index,1)" :aria-label="t('sshNetwork.removeTunnelAria',{index:index+1})">{{t('sshNetwork.remove')}}</n-button></header>
    <div class="form-grid">
     <label class="full">{{t('sshNetwork.nameOptional')}}<n-input v-model:value="tunnel.name" :disabled="disabled" maxlength="80" :aria-label="t('sshNetwork.nameAria',{index:index+1})"/></label>
     <label class="full">{{t('sshNetwork.kind')}}<n-select v-model:value="tunnel.kind" :options="tunnelKinds.map(kind=>({value:kind,label:t('configuration.tunnelKind.'+kind)+' · '+t('sshNetwork.kindDesc.'+kind)}))" :disabled="disabled" :aria-label="t('sshNetwork.kindAria',{index:index+1})"/></label>
     <label>{{tunnel.kind==='remote'?t('sshNetwork.serverBindHost'):t('sshNetwork.localBindHost')}}<n-select v-model:value="tunnel.bindHost" :options="[{label:t('sshNetwork.bindIpv4'),value:'127.0.0.1'},{label:t('sshNetwork.bindIpv6'),value:'::1'}]" :disabled="disabled" :aria-label="t('sshNetwork.bindHostAria',{index:index+1})"/></label>
     <label>{{t('sshNetwork.bindPort')}}<n-input-number v-model:value="tunnel.bindPort" :min="1" :max="65535" :precision="0" :disabled="disabled" :aria-label="t('sshNetwork.bindPortAria',{index:index+1})"/></label>
     <template v-if="tunnel.kind!=='dynamic'"><label>{{tunnel.kind==='local'?t('sshNetwork.serverTarget'):t('sshNetwork.localTarget')}}<n-input v-model:value="tunnel.targetHost" :disabled="disabled" :aria-label="t('sshNetwork.targetHostAria',{index:index+1})"/></label><label>{{t('sshNetwork.targetPort')}}<n-input-number v-model:value="tunnel.targetPort" :min="1" :max="65535" :precision="0" :disabled="disabled" :aria-label="t('sshNetwork.targetPortAria',{index:index+1})"/></label></template>
    </div>
    <p v-if="tunnel.kind==='dynamic'" class="form-note">{{t('sshNetwork.dynamicNote')}}</p>
   </div>
  </template>
 </div>
</template>
<style scoped>.network-fields>label{display:grid;gap:8px}.tunnel-heading,.tunnel-card header{display:flex;align-items:center;justify-content:space-between;gap:8px}.tunnel-heading{margin-top:24px}.tunnel-card{margin-top:12px;border:1px solid var(--line);border-radius:6px;padding:12px}.tunnel-card header{margin-bottom:12px;font-size:12px}.network-fields .form-note{line-height:1.7}</style>
