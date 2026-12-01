<script setup lang="ts">
import {computed, nextTick, ref, watch} from 'vue'
import {NDropdown,NPopover} from 'naive-ui'
import type {DropdownOption} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import type {TerminalCommand} from '../ui/commands'
import type {ConnectionInput} from '../types'

const {t} = useI18n()
const props = defineProps<{
  sessionID: string
  active: boolean
  filesOpen: boolean
  transfers: number
  terminalReady: boolean
  busy: boolean
  network?:ConnectionInput
  connected?:boolean
}>()
const emit = defineEmits<{toggleFiles: []; command: [command: TerminalCommand]}>()
const toolbar = ref<HTMLElement>(), moreOpen = ref(false), focused = ref(0)
const toolsDisabled = computed(() => !props.terminalReady || props.busy)
const fileHint = computed(() => t('sshToolbar.filesHint', {action: props.filesOpen ? t('sshToolbar.collapse') : t('sshToolbar.expand')}) + (props.transfers ? t('sshToolbar.transfersHint', {count: props.transfers}) : ''))
const options = computed<DropdownOption[]>(() => [
  {label: t('sshToolbar.zoomIn'), key: 'zoom-in', disabled: toolsDisabled.value},
  {label: t('sshToolbar.zoomOut'), key: 'zoom-out', disabled: toolsDisabled.value},
  {label: t('sshToolbar.zoomReset'), key: 'zoom-reset', disabled: toolsDisabled.value},
  {type: 'divider', key: 'display-divider'},
  {label: t('sshToolbar.clear'), key: 'clear', disabled: toolsDisabled.value},
])
async function select(key: TerminalCommand) {
  moreOpen.value = false
  await nextTick()
  if (props.active && !toolsDisabled.value) emit('command', key)
}
function navigate(event: KeyboardEvent) {
  if (event.key === 'Escape') { moreOpen.value = false; return }
  if (event.key === 'Tab') { moreOpen.value = false; return }
  if (moreOpen.value || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  const buttons = [...(toolbar.value?.querySelectorAll<HTMLButtonElement>('.ssh-tool:not(:disabled)') || [])]
  const index = buttons.indexOf(event.target as HTMLButtonElement)
  if (index < 0) return
  event.preventDefault()
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : (index + (event.key === 'ArrowRight' ? 1 : -1) + buttons.length) % buttons.length
  buttons[next]?.focus()
}
watch(() => props.active, active => { if (!active) moreOpen.value = false })
watch(toolsDisabled, disabled => { if (disabled) { moreOpen.value = false; focused.value = 0 } })
</script>

<template>
  <div ref="toolbar" class="ssh-session-toolbar" role="toolbar" :aria-label="t('sshToolbar.aria')" @keydown="navigate">
    <button class="ssh-tool files-tool" :class="{selected:filesOpen}" :disabled="busy" :tabindex="focused===0?0:-1" :aria-label="t('sshToolbar.filesAria')" :aria-pressed="filesOpen" :aria-expanded="filesOpen" :aria-controls="'ssh-files-'+sessionID" :title="fileHint" @focus="focused=0" @click="emit('toggleFiles')">
      <app-icon name="sftp"/><span>{{t('sshToolbar.files')}}<span class="protocol-hint">{{t('sshToolbar.sftpHint')}}</span></span>
      <span v-if="transfers" class="transfer-count" :title="t('status.transfers',{count:transfers})">{{transfers}}</span>
      <span class="sr-only" role="status">{{transfers?t('status.transfers',{count:transfers}):''}}</span>
    </button>
    <span class="tool-separator" aria-hidden="true"/>
    <button class="ssh-tool" :disabled="toolsDisabled" :tabindex="focused===1?0:-1" :title="t('sshToolbar.findTitle')" @focus="focused=1" @click="emit('command','find')"><app-icon name="search"/><span>{{t('sshToolbar.find')}}</span></button>
    <n-dropdown :show="moreOpen" trigger="click" :options="options" size="small" placement="bottom-start" @update:show="moreOpen=$event" @select="select">
      <button class="ssh-tool" :class="{selected:moreOpen}" :disabled="toolsDisabled" :tabindex="focused===2?0:-1" :aria-label="t('sshToolbar.moreAria')" aria-haspopup="menu" :aria-expanded="moreOpen" :title="t('sshToolbar.moreTitle')" @focus="focused=2" @keydown.down.prevent="moreOpen=true"><app-icon name="more"/><span>{{t('sshToolbar.more')}}</span></button>
    </n-dropdown>
    <n-popover v-if="network?.jumpProfileID||network?.tunnels?.length" trigger="click" placement="bottom-end" :show-arrow="false">
      <template #trigger><button class="ssh-tool network-tool" :tabindex="focused===3?0:-1" @focus="focused=3" :title="t('sshToolbar.networkTitle')">{{network?.tunnels?.length?t('sshToolbar.tunnelCount',{count:network.tunnels.length}):t('sshToolbar.jump')}}</button></template>
      <div class="network-summary"><strong>{{connected?t('sshToolbar.running'):t('sshToolbar.stopped')}}</strong><p v-if="network?.jumpProfileID">{{t('sshToolbar.jumpActive')}}</p><div v-for="tunnel in network?.tunnels" :key="tunnel.id"><b>{{tunnel.name||t({local:'sshToolbar.kindLocal',remote:'sshToolbar.kindRemote',dynamic:'sshToolbar.kindDynamic'}[tunnel.kind])}}</b><code>{{tunnel.bindHost}}:{{tunnel.bindPort}}</code><small v-if="tunnel.kind!=='dynamic'">{{t('sshToolbar.target',{label:t(tunnel.kind==='local'?'sshToolbar.serverTarget':'sshToolbar.localTarget'),host:tunnel.targetHost,port:tunnel.targetPort})}}</small></div><p>{{t('sshToolbar.adjustNote')}}</p></div>
    </n-popover>
  </div>
</template>

<style scoped>
.ssh-session-toolbar{display:flex;align-items:center;gap:3px;height:32px;min-width:0;flex-shrink:0;padding:0 8px;background:var(--surface);border-bottom:1px solid var(--line)}
.network-tool{margin-left:auto}.network-summary{max-width:340px;font-size:12px;line-height:1.7}.network-summary>div{display:grid;gap:3px;padding:8px 0;border-bottom:1px solid var(--line)}.network-summary p,.network-summary small{color:var(--muted)}.network-summary p{margin-top:8px}.network-summary code{overflow-wrap:anywhere}
.ssh-tool{display:inline-flex;align-items:center;justify-content:center;gap:6px;height:25px;padding:0 8px;border:1px solid transparent;border-radius:3px;background:transparent;color:var(--muted);font-size:12px;white-space:nowrap;flex-shrink:0}
.ssh-tool:hover:not(:disabled){color:var(--text);background:var(--raised)}.ssh-tool.selected{color:var(--text);background:var(--raised)}
.files-tool.selected{color:var(--accent);background:color-mix(in srgb,var(--accent) 10%,transparent);border-color:color-mix(in srgb,var(--accent) 22%,transparent)}
.ssh-tool:disabled{opacity:.4;cursor:default}.ssh-tool:focus-visible{outline:1px solid var(--accent);outline-offset:1px}
.protocol-hint{font-size:11px;opacity:.8}.tool-separator{height:14px;width:1px;background:var(--line);margin:0 5px;flex-shrink:0}
.transfer-count{display:grid;place-items:center;min-width:17px;height:17px;padding:0 4px;border-radius:8px;background:var(--accent);color:var(--accent-ink);font-size:10px;font-weight:600;font-variant-numeric:tabular-nums}
@container(max-width:480px){.protocol-hint{display:none}.ssh-session-toolbar{padding-inline:5px}.ssh-tool{padding-inline:6px}.tool-separator{margin-inline:2px}}
</style>
