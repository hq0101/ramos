<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NButton, NProgress } from 'naive-ui'
import * as api from '../api'
import type * as zmodem from '../../bindings/github.com/hq0101/zmodem-go/models'
import {useI18n} from 'vue-i18n'
import {localizedError} from '../i18n/errors'
const {t,te}=useI18n()
const props=defineProps<{sessionID:string;active:boolean;ended:boolean}>()
const emit=defineEmits<{busy:[value:boolean]}>()
const status=ref<zmodem.Status>(),error=ref(''),choosing=ref(false),hidden=ref('')
let disposed=false,timer:ReturnType<typeof setTimeout>|undefined,autoOpened=''
const busy=computed(()=>status.value?.phase==='waiting'||status.value?.phase==='transferring')
const visible=computed(()=>status.value?.id&&status.value.id!==hidden.value)
const action=computed(()=>status.value?.direction==='upload'?'upload':'download')
const phase=computed(()=>({waiting:t('zmodem.phaseWaiting'),transferring:t('zmodem.phaseTransferring',{action:t(action.value==='upload'?'zmodem.upload':'zmodem.download')}),completed:t('zmodem.phaseCompleted'),cancelled:t('zmodem.phaseCancelled'),failed:t('zmodem.phaseFailed')}[status.value?.phase??'']??''))
const percent=computed(()=>status.value?.size?Math.min(100,Math.round(status.value.bytes/status.value.size*100)):0)
function bytes(n:number){if(n<1024)return n+' B';if(n<1048576)return (n/1024).toFixed(1)+' KiB';return (n/1048576).toFixed(1)+' MiB'}
async function choose(){
  const id=status.value?.id;if(!id||choosing.value)return
  choosing.value=true;error.value='';autoOpened=id
  try{await api.chooseZmodemFiles(props.sessionID,id)}catch(e){if(!disposed)error.value=String(e)}finally{choosing.value=false}
}
async function cancel(){const id=status.value?.id;if(!id)return;try{await api.cancelZmodem(props.sessionID,id)}catch(e){error.value=String(e)}}
function maybeChoose(){if(props.active&&!props.ended&&status.value?.phase==='waiting'&&autoOpened!==status.value.id)void choose()}
async function poll(){
  try{
    const next=await api.getZmodemStatus(props.sessionID);if(disposed)return
    if(status.value?.id!==next.id)error.value=''
    status.value=next;emit('busy',busy.value);maybeChoose()
  }catch(e){if(!disposed&&!props.ended)error.value=String(e)}
  if(!disposed&&!props.ended)timer=setTimeout(()=>void poll(),300)
}
watch(()=>props.active,maybeChoose)
watch(()=>props.ended,ended=>{if(ended){clearTimeout(timer);emit('busy',false)}})
onMounted(()=>void poll())
onBeforeUnmount(()=>{disposed=true;clearTimeout(timer);emit('busy',false)})
</script>
<template>
  <div v-if="visible||error" class="zmodem-strip" :class="{'zmodem-strip--busy':busy}" aria-live="polite">
    <template v-if="visible">
      <div class="zmodem-info"><strong>ZMODEM · {{t(action==='upload'?'zmodem.upload':'zmodem.download')}} · {{phase}}</strong><span v-if="status?.name" :title="status.name">{{status.name}}</span><span v-if="status?.phase==='transferring'">{{bytes(status.bytes)}}<template v-if="status.size"> / {{bytes(status.size)}}</template></span><span v-if="!busy">{{t('zmodem.completedCount',{count:status?.completed})}}<span v-if="status?.skipped">{{t('zmodem.skippedCount',{count:status.skipped})}}</span></span></div>
      <n-progress v-if="status?.phase==='transferring'&&status.size" class="zmodem-progress" type="line" :percentage="percent" :show-indicator="false"/>
      <span v-if="status?.error||error" class="zmodem-error" role="alert">{{localizedError(status?.error||error,t,te)}}</span>
      <span v-if="status?.phase==='waiting'" class="zmodem-hint">{{action==='upload'?t('zmodem.uploadHint'):t('zmodem.downloadHint')}}</span>
      <div class="zmodem-actions"><n-button v-if="status?.phase==='waiting'" size="tiny" :loading="choosing" @click="choose">{{action==='upload'?t('zmodem.chooseFiles'):t('zmodem.chooseDirectory')}}</n-button><n-button v-if="busy" size="tiny" @click="cancel">{{t('zmodem.cancelTransfer')}}</n-button><n-button v-else size="tiny" quaternary @click="hidden=status!.id">{{t('zmodem.collapse')}}</n-button></div>
    </template>
    <template v-else><span>ZMODEM</span><span class="zmodem-hint">{{t('zmodem.idleHint')}}</span><span v-if="error" role="alert">{{localizedError(error,t,te)}}</span></template>
  </div>
</template>
<style scoped>
.zmodem-strip{display:flex;align-items:center;flex-wrap:wrap;gap:8px 14px;flex-shrink:0;padding:7px 12px;border-top:1px solid var(--line);font-size:12px;background:var(--surface);color:var(--muted)}
.zmodem-strip--busy{border-top-color:#52ad92}.zmodem-info{display:flex;align-items:center;gap:12px;min-width:0;flex-wrap:wrap}.zmodem-info span[title]{max-width:260px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.zmodem-info strong{font-weight:500;color:var(--text)}.zmodem-progress{width:120px;flex-shrink:0}.zmodem-actions{display:flex;gap:8px;margin-left:auto}.zmodem-error{color:#e3877e;overflow-wrap:anywhere}.zmodem-hint{opacity:.8}
</style>
