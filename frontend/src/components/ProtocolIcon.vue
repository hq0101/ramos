<script setup lang="ts">
import {useI18n} from 'vue-i18n'
import {LOCAL_PROTOCOL} from '../types'
import type {Protocol} from '../types'
const {t}=useI18n()

// Lucide 1.17.0: monitor, screen-share, ethernet-port, folder-sync and
// terminal (SSH / local). SSH uses an inset glyph and a rounded frame.
// ISC / Feather MIT notices
// are preserved in public/third-party-notices.txt and bundled with the app.
withDefaults(defineProps<{protocol?:Protocol|typeof LOCAL_PROTOCOL;size?:number}>(),{size:16})
</script>
<template>
 <svg class="protocol-icon" :class="protocol?.toLowerCase()||'local'" :width="size" :height="size" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" role="img" :aria-label="protocol===LOCAL_PROTOCOL||!protocol?t('protocol.local'):protocol" focusable="false">
  <title>{{protocol===LOCAL_PROTOCOL||!protocol?t('protocol.local'):protocol}}</title>
  <template v-if="protocol==='SSH'">
   <rect class="ssh-frame" x="1" y="1" width="22" height="22" rx="5"/>
   <g transform="translate(3.6 3.6) scale(.7)" stroke-width="1.9"><path d="M12 19h8"/><path d="m4 17 6-6-6-6"/></g>
  </template>
  <template v-else-if="protocol==='RDP'">
   <rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/>
  </template>
  <template v-else-if="protocol==='VNC'">
   <path d="M13 3H4a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-3"/><path d="M8 21h8"/><path d="M12 17v4"/><path d="m17 8 5-5"/><path d="M17 3h5v5"/>
  </template>
  <template v-else-if="protocol==='Telnet'">
   <path d="m15 20 3-3h2a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h2l3 3z"/><path d="M6 8v1"/><path d="M10 8v1"/><path d="M14 8v1"/><path d="M18 8v1"/>
  </template>
  <template v-else-if="protocol==='Serial'">
   <path d="M5 5h14l2 4-2 7H5L3 9z"/><path d="M8 5V2m8 3V2M8 16v6m8-6v6"/><circle cx="8" cy="10" r=".6"/><circle cx="12" cy="10" r=".6"/><circle cx="16" cy="10" r=".6"/>
  </template>
  <template v-else-if="protocol==='FTP'||protocol==='FTPS'">
   <path d="M10 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4l2 3h10a2 2 0 0 1 2 2v2"/>
   <template v-if="protocol==='FTPS'"><rect x="13" y="15" width="9" height="7" rx="1.5"/><path d="M15 15v-2a2.5 2.5 0 0 1 5 0v2"/></template>
   <template v-else><path d="M13 14h9m-3-3 3 3-3 3M22 21h-9m3-3-3 3 3 3"/></template>
  </template>
  <template v-else-if="protocol==='SFTP'">
   <path d="M9 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v.5"/><path d="M12 10v4h4"/><path d="m12 14 1.535-1.605a5 5 0 0 1 8 1.5"/><path d="M22 22v-4h-4"/><path d="m22 18-1.535 1.605a5 5 0 0 1-8-1.5"/>
  </template>
  <template v-else><path d="M12 19h8"/><path d="m4 17 6-6-6-6"/></template>
 </svg>
</template>
<style scoped>
.protocol-icon{display:inline-block;flex-shrink:0;vertical-align:middle;color:var(--muted)}
.ssh-frame{fill:var(--terminal);stroke:color-mix(in srgb,var(--muted) 35%,var(--line));stroke-width:1}
.ssh{color:var(--accent);stroke-width:1.5}.rdp{color:var(--blue)}.vnc{color:var(--purple)}.sftp,.ftps{color:var(--cyan)}.telnet,.serial,.ftp{color:var(--amber)}
</style>
