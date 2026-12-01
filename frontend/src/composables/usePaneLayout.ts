import {localGet,localSet} from '../localStore'
import { computed,onBeforeUnmount,onMounted,ref,watch,type Ref } from 'vue'
import { filePanelBounds } from '../ui/fileBrowser'

export function usePaneLayout(hostVisible:Ref<boolean>,filesVisible:Ref<boolean>){
  const container=ref<HTMLElement|null>(null),stage=ref<HTMLElement|null>(null)
  const width=ref(window.innerWidth),stageWidth=ref(800)
  let saved:{host?:number;files?:number;split?:number;version?:number}={}
  try{saved=JSON.parse(localGet('pane-widths')||'{}')||{}}catch{}
  const valid=(value:unknown,fallback:number,min:number,max:number)=>typeof value==='number'&&Number.isFinite(value)?Math.max(min,Math.min(max,value)):fallback
  const preferredHost=ref(valid(saved.host,246,180,520)),preferredFiles=ref(valid(saved.version===2?saved.files:undefined,Math.round(Math.max(640,Math.min(960,width.value*.48))),240,Infinity)),split=ref(valid(saved.split,.5,0,1))
  const centerMin=computed(()=>Math.min(320,width.value*.4))
  const hostMin=computed(()=>Math.min(180,Math.floor(width.value*.25)))
  const hostMax=computed(()=>Math.max(hostMin.value,Math.min(520,width.value-centerMin.value-(filesVisible.value?Math.min(480,width.value*.38):0)-26)))
  const hostWidth=computed({get:()=>Math.min(preferredHost.value,hostMax.value),set:(v:number)=>{preferredHost.value=v}})
  const filesBounds=computed(()=>filePanelBounds(width.value,hostVisible.value?hostWidth.value+8:18))
  const filesMin=computed(()=>filesBounds.value.min)
  const filesMax=computed(()=>filesBounds.value.max)
  const filesWidth=computed({get:()=>Math.max(filesMin.value,Math.min(preferredFiles.value,filesMax.value)),set:(v:number)=>{preferredFiles.value=v}})
  const splitMin=computed(()=>Math.min(180,Math.floor((stageWidth.value-8)*.3)))
  const splitMax=computed(()=>Math.max(splitMin.value,stageWidth.value-8-splitMin.value))
  const splitWidth=computed({get:()=>Math.round(Math.max(splitMin.value,Math.min(splitMax.value,(stageWidth.value-8)*split.value))),set:(v:number)=>{split.value=v/Math.max(1,stageWidth.value-8)}})
  let observer:ResizeObserver|undefined,timer:ReturnType<typeof setTimeout>|undefined
  function persist(){try{localSet('pane-widths',JSON.stringify({version:2,host:preferredHost.value,files:preferredFiles.value,split:split.value}))}catch{}}
  watch([preferredHost,preferredFiles,split],()=>{clearTimeout(timer);timer=setTimeout(persist,200)})
  onMounted(()=>{observer=new ResizeObserver(entries=>{for(const entry of entries){if(entry.target===container.value)width.value=entry.contentRect.width;if(entry.target===stage.value)stageWidth.value=entry.contentRect.width}});if(container.value)observer.observe(container.value);if(stage.value)observer.observe(stage.value)})
  watch(stage,(next,previous)=>{if(previous)observer?.unobserve(previous);if(next)observer?.observe(next)})
  onBeforeUnmount(()=>{observer?.disconnect();clearTimeout(timer);persist()})
  return {container,stage,hostWidth,hostMin,hostMax,filesWidth,filesMin,filesMax,splitWidth,splitMin,splitMax}
}
