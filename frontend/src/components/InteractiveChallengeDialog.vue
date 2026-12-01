<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {NModal,NAlert,NButton,NInput} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import type {InteractiveChallenge} from '../types'
const {t}=useI18n()
// Answers the server's keyboard-interactive prompts mid-connect. Secret answers
// (echo=false) are masked and only sent to the blocking handshake, never saved.
const props=defineProps<{challenge:InteractiveChallenge;sessionName:string}>(),emit=defineEmits<{submit:[answers:string[]];cancel:[]}>()
const questions=computed(()=>props.challenge.questions??[])
const answers=ref<string[]>([]),error=ref('')
watch(questions,q=>{answers.value=q.map(()=>'');error.value=''},{immediate:true})
function submit(){
  if(answers.value.some(a=>!a)){error.value=t('challenge.required');return}
  emit('submit',[...answers.value])
}
</script>
<template>
  <n-modal :show="true" preset="card" :title="t('challenge.title')" :style="{width:'480px',maxWidth:'calc(100vw - 32px)'}" :mask-closable="false" @update:show="v=>{if(!v)emit('cancel')}">
    <p class="modal-description">{{t('challenge.subtitle',{name:sessionName})}}</p>
    <p v-if="challenge.name" class="challenge-name">{{challenge.name}}</p>
    <p class="form-note">{{challenge.instruction||t('challenge.instructionFallback')}}</p>
    <n-alert v-if="error" type="error">{{error}}</n-alert>
    <form @submit.prevent="submit">
      <div class="form-grid">
        <label v-for="(q,i) in questions" :key="i" class="full">{{q.text}}<n-input v-model:value="answers[i]" :type="q.echo?'text':'password'" :show-password-on="q.echo?undefined:'click'" :placeholder="q.echo?t('challenge.answerPlaceholder'):t('challenge.secretPlaceholder')" :autofocus="i===0" autocomplete="off" :aria-label="q.text"/></label>
      </div>
      <p class="form-note">{{t('challenge.timeoutNote')}}</p>
      <div class="modal-footer"><n-button @click="emit('cancel')">{{t('common.cancel')}}</n-button><n-button type="primary" attr-type="submit">{{t('challenge.submit')}}</n-button></div>
    </form>
  </n-modal>
</template>
<style scoped>.challenge-name{font-weight:600;margin:8px 0 0}</style>