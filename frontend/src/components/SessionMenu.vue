<script setup lang="ts">
import {computed,h,ref} from 'vue'
import {NButton,NDropdown} from 'naive-ui'
import {useI18n} from 'vue-i18n'
import AppIcon from './AppIcon.vue'
import ProtocolIcon from './ProtocolIcon.vue'
import {protocolDefaults,protocolLabels,LOCAL_PROTOCOL} from '../types'
import type {Protocol} from '../types'
const {t}=useI18n()
const props=withDefaults(defineProps<{label?:string;disabled?:boolean;primary?:boolean;show?:boolean}>(),{label:'会话',disabled:false,primary:false,show:undefined})
const emit=defineEmits<{create:[protocol:Protocol];local:[];'update:show':[value:boolean]}>()
const internalShow=ref(false)
const displayLabel=computed(()=>props.label==='会话'?t('sessionMenu.label'):props.label)
const menuOpen=computed({get:()=>props.show??internalShow.value,set:value=>{internalShow.value=value;emit('update:show',value)}})
const options=computed(()=>[
 {type:'group',key:'remote',label:t('sessionMenu.newSession'),children:protocolDefaults.map(p=>({key:p.id,disabled:props.disabled,label:()=>h('span',{class:'session-menu-option'},[h(ProtocolIcon,{protocol:p.id}),h('span',{class:'session-menu-protocol'},p.id),h('span',{class:'session-menu-description'},t(protocolLabels[p.id])+'…')])}))},
 {type:'divider',key:'divider'},
 {key:'local',label:()=>h('span',{class:'session-menu-option'},[h(ProtocolIcon,{protocol:LOCAL_PROTOCOL}),h('span',t('sessionMenu.localTerminal'))])}
])
function select(key:string){menuOpen.value=false;if(key==='local')emit('local');else emit('create',key as Protocol)}
</script>
<template>
 <n-dropdown v-model:show="menuOpen" trigger="click" placement="bottom-start" size="small" :options="options" @select="select">
  <n-button size="small" :disabled="disabled" :title="label==='＋'?t('sessionMenu.newSessionShortcut'):displayLabel" :quaternary="!primary" :type="primary?'primary':'default'" :aria-label="label==='＋'?t('sessionMenu.newSession'):displayLabel" aria-haspopup="menu" :aria-expanded="menuOpen" class="session-menu" :class="{compact:label==='＋',opened:menuOpen}" @keydown.down.prevent="menuOpen=true" @keydown.esc="menuOpen=false" @keydown.tab="menuOpen=false"><template v-if="label==='＋'"><span class="plus">＋</span></template><template v-else><app-icon v-if="primary" name="new"/><span>{{displayLabel}}</span><app-icon v-if="label!=='会话'" name="chevron-down" class="menu-chevron"/></template></n-button>
 </n-dropdown>
</template>
<style scoped>
.session-menu{flex-shrink:0}.session-menu :deep(.n-button__content){gap:7px}.session-menu.opened{background:var(--raised)}.menu-chevron{width:12px;height:12px;opacity:.7}.compact{width:28px;height:26px;padding:0}.plus{font-size:16px;font-weight:300}
</style>
<style>.session-menu-option{display:flex;align-items:center;gap:10px;min-width:194px;padding:3px 0}.session-menu-option>span{font-size:12px}.session-menu-protocol{width:43px;flex-shrink:0}.session-menu-description{color:var(--muted)}</style>
