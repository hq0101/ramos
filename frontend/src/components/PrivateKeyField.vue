<script setup lang="ts">
import {onBeforeUnmount,ref,watch} from 'vue'
import {NButton,NInput,NAlert} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {choosePrivateKey,isDesktop} from '../api'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const props=defineProps<{modelValue:string;disabled?:boolean}>()
const emit=defineEmits<{'update:modelValue':[value:string];busy:[value:boolean]}>()
const source=ref<'file'|'paste'>('file'),name=ref(''),encrypted=ref(false),error=ref(''),loading=ref(false)
let disposed=false,version=0
function changeSource(){version++;source.value=source.value==='file'?'paste':'file';name.value='';encrypted.value=false;error.value='';emit('update:modelValue','')}
async function choose(){
 if(loading.value||props.disabled||!isDesktop)return
 const request=++version;loading.value=true;emit('busy',true);error.value=''
 try{const result=await choosePrivateKey();if(disposed||request!==version||!result)return;name.value=result.name;encrypted.value=result.encrypted;emit('update:modelValue',result.content)}
 catch(e){if(!disposed&&request===version)error.value=String(e)}
 finally{loading.value=false;if(!disposed)emit('busy',false)}
}
watch(()=>props.modelValue,v=>{if(!v){name.value='';encrypted.value=false}})
onBeforeUnmount(()=>{disposed=true;version++;emit('busy',false)})
</script>
<template>
 <div class="private-key-field full">
  <div class="key-heading"><span>{{t('privateKey.title')}}</span><n-button size="tiny" text :disabled="disabled||loading||!isDesktop" @click="changeSource">{{source==='file'?t('privateKey.switchToPaste'):t('privateKey.switchToFile')}}</n-button></div>
  <div v-if="source==='file'" class="key-picker"><n-input :value="name" readonly :placeholder="t('privateKey.filePlaceholder')" :aria-label="t('privateKey.fileAria')"/><n-button :disabled="disabled||!isDesktop" :loading="loading" @click="choose">{{t('privateKey.chooseFile')}}</n-button></div>
  <n-input v-else :value="modelValue" type="textarea" :autosize="{minRows:3,maxRows:5}" :disabled="disabled||!isDesktop" :placeholder="t('privateKey.pastePlaceholder')" :aria-label="t('privateKey.contentAria')" @update:value="emit('update:modelValue',$event)"/>
  <small>{{encrypted?t('privateKey.encryptedHint'):t('privateKey.formatHint')}}</small>
  <n-alert v-if="error" type="error" :show-icon="false" role="alert">{{localizedError(error,t,te)}}</n-alert>
 </div>
</template>
<style scoped>
.private-key-field{display:flex;flex-direction:column;gap:7px;min-width:0}.key-heading{display:flex;align-items:center;justify-content:space-between;gap:12px}.key-picker{display:flex;gap:8px}.key-picker .n-input{min-width:0}.private-key-field small{font-size:12px;line-height:1.6;color:var(--muted)}
</style>
