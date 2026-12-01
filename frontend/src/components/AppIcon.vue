<script setup lang="ts">
defineProps<{ name: keyof typeof paths }>()
const paths = {
  copy: 'M7 2h10v12H7V2ZM3 6v12h10',
  check: 'm4 10 4 4 8-8',
  more: 'M4 9.5h.01M10 9.5h.01M16 9.5h.01M4 10.5h.01M10 10.5h.01M16 10.5h.01',
  stop: 'M5 5h10v10H5Z',
  reconnect: 'M16 7a6.5 6.5 0 1 0 .3 5M16 3v4h-4',
  file: 'M4 2h7l5 5v11H4V2Zm7 0v5h5M7 11h6M7 14h6',
  text: 'M4 4h12M10 4v12M7 16h6M4 4v3M16 4v3',
  'chevron-down': 'm5 7 5 5 5-5',
  folder: 'M2 5h6l2 2h8v10H2V5Z',
  home: 'm2 9 8-7 8 7M4 8v9h4v-5h4v5h4V8',
  search: 'M13 8a5 5 0 1 1-10 0 5 5 0 0 1 10 0Zm-1 4 5 5',
  new: 'M8 3H4a1 1 0 0 0-1 1v12a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-4M13 2v8M9 6h8',
  edit: 'M12.5 3.5a2.12 2.12 0 0 1 3 3L7 15l-4 1 1-4 8.5-8.5ZM11 5l3 3M10 17h7',
  connect: 'm7 4 9 6-9 6V4Z',
  close: 'm5 5 10 10M15 5 5 15',
  sidebar: 'M3 3h14v14H3V3ZM8 3v14',
  files: 'M2 5h6l2 2h8v10H2V5Z',
  sun: 'M13.5 10a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0ZM10 1.5v2M10 16.5v2M1.5 10h2M16.5 10h2M4 4l1.4 1.4M14.6 14.6 16 16M4 16l1.4-1.4M14.6 5.4 16 4',
  moon: 'M17.5 11.1A7.7 7.7 0 0 1 8.9 2.5a7.7 7.7 0 1 0 8.6 8.6Z',
  local: 'M3 3h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Zm2 4 3 3-3 3m5 0h5',
  ssh: 'M3 4h9M3 4a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h8M5 7l3 3-3 3m5 0h2M15 3l3 1v4c0 2-1.5 3.3-3 4-1.5-.7-3-2-3-4V4l3-1Z',
  rdp: 'M3 3h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Zm4 14h6m-3-3v3M6 7h8m-3-3 3 3-3 3',
  vnc: 'M3 3h14a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1Zm4 15h6m-3-3v3M5 9s2-3 5-3 5 3 5 3-2 3-5 3-5-3-5-3Zm6.3 0a1.3 1.3 0 1 1-2.6 0 1.3 1.3 0 0 1 2.6 0Z',
  telnet: 'M2 5h16v10H2V5Zm3 3 2 2-2 2m4 0h2m3-3h1m1 0h1M5 17h10',
  sftp: 'M2 4h6l2 2h8v11H2V4Zm4 10V8m-2 2 2-2 2 2m5-1v6m-2-2 2 2 2-2',
}
</script>

<template>
  <svg class="app-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path :d="paths[name]"/></svg>
</template>

<style scoped>
.app-icon { width: 16px; height: 16px; flex-shrink: 0; vertical-align: middle; }
</style>
