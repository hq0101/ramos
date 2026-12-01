<script setup lang="ts">
import {NAlert,NButton,NSpin} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import {localizedError} from '../i18n/errors'
import type {RemoteSession} from '../types'
const {t,te}=useI18n()
defineProps<{session:RemoteSession}>()
defineEmits<{retry:[];abort:[];edit:[]}>()
</script>
<template>
  <div class="connect-state">
    <template v-if="session.state==='failed'">
      <n-alert type="error" :title="t('connect.failedTitle')" class="connect-error">{{localizedError(session.detail,t,te)}}</n-alert>
      <div class="connect-actions">
        <n-button type="primary" @click="$emit('retry')">{{t('common.reconnect')}}</n-button>
        <n-button @click="$emit('edit')">{{t('toolbar.properties')}}</n-button>
        <n-button @click="$emit('abort')">{{t('common.close')}}</n-button>
      </div>
    </template>
    <template v-else>
      <n-spin size="small"/>
      <strong>{{t('connect.connectingTitle')}}</strong>
      <span>{{t(session.detail)}}</span>
      <div class="connect-actions"><n-button @click="$emit('abort')">{{t('common.cancel')}}</n-button></div>
    </template>
  </div>
</template>
<style scoped>
.connect-state{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:14px;flex:1;min-height:0;padding:32px;text-align:center}
.connect-state>strong{font-size:14px;font-weight:600}
.connect-state>span{color:var(--muted);font-size:12px}
.connect-error{width:100%;max-width:560px;text-align:left}
.connect-actions{display:flex;gap:10px;margin-top:6px}
</style>