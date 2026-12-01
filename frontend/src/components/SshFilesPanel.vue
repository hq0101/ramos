<script setup lang="ts">
import {NButton} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import ProtocolIcon from './ProtocolIcon.vue'
import type {ConnectionProfile} from '../types'
const {t}=useI18n()
defineProps<{profile:ConnectionProfile}>()
const emit=defineEmits<{open:[]}>()
</script>
<template>
 <div class="ssh-tools"><div class="panel-title"><protocol-icon protocol="SFTP"/><h2>{{t('filesView.transfer')}}</h2></div><div class="ssh-tools-content"><h3>{{t('filesView.sftpManage')}}</h3><p class="tool-address">{{profile.host}}</p><p>{{t('filesView.sftpDescription')}}</p><n-button size="small" secondary @click="emit('open')">{{t('filesView.openSftp')}}</n-button><div class="tool-section"><h3>{{t('filesView.terminalTransfer')}}</h3><p>{{t('filesView.terminalTransferHint')}}</p><dl><div><dt>rz</dt><dd>{{t('filesView.rzDescription')}}</dd></div><div><dt>{{t('filesView.szCommand')}}</dt><dd>{{t('filesView.szDescription')}}</dd></div></dl></div></div></div>
</template>
