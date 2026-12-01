<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue'
import {useI18n} from 'vue-i18n'
const {t}=useI18n()
const props=withDefaults(defineProps<{modelValue:number;min:number;max:number;side?:'left'|'right';expanded?:boolean;collapsible?:boolean;label:string;controls:string}>(),{side:'left',expanded:true,collapsible:true})
const emit=defineEmits<{'update:modelValue':[value:number];toggle:[]}>()
const dragging=ref(false)
const action=computed(()=>t(props.expanded?'pane.collapseAction':'pane.expandAction',{label:props.label}))
const pointsLeft=computed(()=>props.side==='left'?props.expanded:!props.expanded)
let target:HTMLElement|undefined,pointer=-1,startX=0,startWidth=0,oldCursor='',oldSelect=''
function clamp(value:number){return Math.round(Math.max(props.min,Math.min(props.max,value)))}
function finish(){
  if(!dragging.value)return
  dragging.value=false
  if(target?.hasPointerCapture(pointer))target.releasePointerCapture(pointer)
  document.body.style.cursor=oldCursor;document.body.style.userSelect=oldSelect
  window.removeEventListener('blur',finish);target=undefined
}
function start(event:PointerEvent){
  if(event.button!==0||!props.expanded||dragging.value)return
  event.preventDefault();target=event.currentTarget as HTMLElement;target.focus()
  pointer=event.pointerId;startX=event.clientX;startWidth=props.modelValue
  oldCursor=document.body.style.cursor;oldSelect=document.body.style.userSelect
  target.setPointerCapture(pointer);dragging.value=true
  document.body.style.cursor='col-resize';document.body.style.userSelect='none';window.addEventListener('blur',finish)
}
function move(event:PointerEvent){if(dragging.value&&event.pointerId===pointer)emit('update:modelValue',clamp(startWidth+(event.clientX-startX)*(props.side==='left'?1:-1)))}
function key(event:KeyboardEvent){
  if(event.key==='Enter'&&props.collapsible){event.preventDefault();emit('toggle');return}
  if(!props.expanded||!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return
  event.preventDefault();const delta=(event.key==='ArrowRight'?1:-1)*(props.side==='left'?1:-1)*(event.shiftKey?40:10)
  emit('update:modelValue',event.key==='Home'?props.min:event.key==='End'?props.max:clamp(props.modelValue+delta))
}
watch(()=>props.expanded,finish)
onBeforeUnmount(finish)
</script>
<template>
  <div class="pane-divider" :class="{dragging,collapsed:!expanded}">
    <div class="divider-grip" role="separator" tabindex="0" aria-orientation="vertical" :aria-label="t('pane.width',{label})" :aria-controls="controls" :aria-valuemin="expanded?min:0" :aria-valuemax="max" :aria-valuenow="expanded?modelValue:0" :title="expanded?t('pane.dragHint',{label}):action" @pointerdown="start" @pointermove="move" @pointerup="finish" @pointercancel="finish" @lostpointercapture="finish" @keydown="key"/>
    <button v-if="collapsible" class="divider-toggle" :aria-label="action" :title="action" :aria-expanded="expanded" :aria-controls="controls" @click="emit('toggle')"><svg viewBox="0 0 16 16" aria-hidden="true"><path :d="pointsLeft?'m10 4-4 4 4 4':'m6 4 4 4-4 4'"/></svg></button>
  </div>
</template>
<style scoped>
.pane-divider{position:relative;width:8px;flex:0 0 8px;align-self:stretch;background:var(--surface);z-index:2}
.divider-grip{position:absolute;inset:0;cursor:col-resize;touch-action:none;outline:none}
.divider-grip:after{content:'';position:absolute;top:0;bottom:0;left:3px;width:1px;background:var(--line)}
.divider-grip:hover:after,.divider-grip:focus-visible:after,.dragging .divider-grip:after{width:2px;background:var(--accent)}
.divider-toggle{position:absolute;top:50%;left:50%;transform:translate(-50%,-50%);width:18px;height:34px;display:grid;place-items:center;padding:0;background:var(--surface);border:1px solid var(--line);border-radius:3px;color:var(--muted);cursor:pointer}
.divider-toggle:hover,.divider-toggle:focus-visible{color:var(--accent);border-color:var(--accent)}
.divider-toggle svg{width:14px;height:14px;fill:none;stroke:currentColor;stroke-width:1.6;stroke-linecap:round;stroke-linejoin:round}
.collapsed{width:18px;flex-basis:18px}
.collapsed .divider-grip{cursor:default}
</style>
