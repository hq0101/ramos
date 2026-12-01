<script setup lang="ts">
import {onMounted,ref} from 'vue'
import {NAlert,NButton,NInputNumber,NSelect} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {isDesktop,listSerialPorts} from '../api'
import {localizedError} from '../i18n/errors'
import type {SerialOptions} from '../types'
const {t,te}=useI18n()
defineProps<{options:SerialOptions;disabled:boolean}>()
const ports=ref<{label:string;value:string}[]>([]),loading=ref(false),error=ref('')
async function refresh(){
 if(!isDesktop)return
 loading.value=true;error.value=''
 try{ports.value=(await listSerialPorts()).map(p=>({value:p.device,label:p.device+(p.description?' · '+p.description:'')}))}
 catch(e){error.value=String(e)}finally{loading.value=false}
}
onMounted(refresh)
</script>
<template>
 <div class="form-grid serial-fields">
  <label class="full" data-field="device">{{t('serial.device')}}<div class="serial-device"><n-select v-model:value="options.device" :options="ports" filterable tag :placeholder="t('serial.devicePlaceholder')" :disabled="disabled" :aria-label="t('serial.device')"/><n-button :loading="loading" :disabled="disabled||!isDesktop" @click="refresh">{{t('serial.refresh')}}</n-button></div></label>
  <n-alert v-if="error" class="full" type="warning">{{localizedError(error,t,te)}}</n-alert>
  <p v-if="!loading&&!ports.length" class="full form-note">{{isDesktop?t('serial.emptyDesktop'):t('serial.emptyPreview')}}</p>
  <label>{{t('serial.baudRate')}}<n-input-number v-model:value="options.baudRate" :min="50" :max="4000000" :precision="0" :disabled="disabled" :aria-label="t('serial.baudRate')"/></label>
  <label>{{t('serial.dataBits')}}<n-select v-model:value="options.dataBits" :options="[5,6,7,8].map(value=>({value,label:String(value)}))" :disabled="disabled" :aria-label="t('serial.dataBits')"/></label>
  <label>{{t('serial.stopBits')}}<n-select v-model:value="options.stopBits" :options="['1','1.5','2'].map(value=>({value,label:value}))" :disabled="disabled" :aria-label="t('serial.stopBits')"/></label>
  <label>{{t('serial.parity')}}<n-select v-model:value="options.parity" :options="[{value:'none',label:t('serial.parityNone')},{value:'odd',label:t('serial.parityOdd')},{value:'even',label:t('serial.parityEven')},{value:'mark',label:t('serial.parityMark')},{value:'space',label:t('serial.paritySpace')}]" :disabled="disabled" :aria-label="t('serial.parity')"/></label>
  <p class="full form-note">{{t('serial.flowControlNote')}}</p>
 </div>
</template>
<style scoped>.serial-device{display:flex;gap:8px;align-items:center}.serial-device :deep(.n-select){min-width:0;flex:1}</style>
