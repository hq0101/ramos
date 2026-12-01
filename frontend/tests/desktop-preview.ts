// Isolated UI fixture using the actual workbench and PNG transport decoder.
// No server connection, credentials or persisted profile changes. Not bundled.
import {createApp,h,ref} from 'vue'
import {i18n} from '../src/i18n'
import {createPinia} from 'pinia'
import App from '../src/App.vue'
import {useWorkspace} from '../src/stores/workspace'
import type {ConnectionProfile,DesktopInput,RemoteSession} from '../src/types'
import '../src/styles.css'

const pinia=createPinia(),store=useWorkspace(pinia),lastInput=ref('尚无输入'),previewWidth=ref('100%')
const frames=new Map<string,{packet:Uint8Array;seq:bigint;error:string}>()
const profiles:ConnectionProfile[]=[
  {id:'preview-rdp',name:'Windows · RDP',protocol:'RDP',host:'192.0.2.48',port:3389,username:'test',domain:'',group:'未分组',updatedAt:''},
  {id:'preview-vnc',name:'Linux · VNC',protocol:'VNC',host:'192.0.2.56',port:5901,username:'',domain:'',group:'未分组',updatedAt:''},
]
let serial=0
async function frame(id:string,protocol:string,width:number,height:number) {
  const c=document.createElement('canvas');c.width=width;c.height=height
  const g=c.getContext('2d')!
  g.fillStyle=protocol==='RDP'?'#1c4052':'#38324e';g.fillRect(0,0,width,height)
  g.strokeStyle='#ffffff18';g.lineWidth=1
  for(let x=0;x<width;x+=80){g.beginPath();g.moveTo(x,0);g.lineTo(x,height);g.stroke()}
  for(let y=0;y<height;y+=80){g.beginPath();g.moveTo(0,y);g.lineTo(width,y);g.stroke()}
  g.strokeStyle='#8bdece';g.lineWidth=6;g.strokeRect(3,3,width-6,height-6)
  g.fillStyle='#e2f3f5';g.font='24px sans-serif';g.fillText('左上 (0, 0)',20,40)
  g.textAlign='right';g.fillText(`右下 (${width-1}, ${height-1})`,width-20,height-24)
  g.textAlign='center';g.font='32px sans-serif';g.fillText(`${protocol} · ${width} × ${height}`,width/2,height/2)
  g.font='18px sans-serif';g.fillText('交互验证用模拟画面',width/2,height/2+40)
  const blob=await new Promise<Blob>(resolve=>c.toBlob(b=>resolve(b!), 'image/png'))
  const bytes=new Uint8Array(await blob.arrayBuffer()),packet=new Uint8Array(28+bytes.length),view=new DataView(packet.buffer)
  const seq=(frames.get(id)?.seq||0n)+1n
  view.setUint32(0,0x58443031);view.setUint32(4,width);view.setUint32(8,height);view.setBigUint64(20,seq);packet.set(bytes,28)
  frames.set(id,{packet,seq,error:''})
}
async function session(profile:ConnectionProfile,fail=false) {
  const id=`fixture-${++serial}`
  await frame(id,profile.protocol,profile.protocol==='RDP'?1280:1920,profile.protocol==='RDP'?720:1080)
  if(fail)frames.get(id)!.error='EOF'
  return {id,profileID:profile.id,profile:{...profile},protocol:profile.protocol,name:profile.name,address:`${profile.host}:${profile.port}`,directory:'',state:'running',detail:''} as RemoteSession
}
store.initialize=async()=>{store.loading=false;store.profiles=profiles}
async function reset(){store.remotes=await Promise.all(profiles.map(p=>session(p)));store.tabs=store.remotes.map(s=>s.id);store.activeID=store.tabs[0]}
;(window as any).go={main:{App:{
  GetDesktopTransport:async(id:string)=>({url:`/__desktop_fixture/${id}`,token:'test-only'}),
  SendDesktopInput:async(id:string,input:DesktopInput)=>{lastInput.value=`${input.kind} ${input.kind==='text'?input.text:`${input.x},${input.y}`} ${input.kind==='key'?`${input.key} ${input.down?'down':'up'}`:''}`},
  CloseRemote:async()=>{},
  DesktopClipboard:async(_id:string,action:string)=>{lastInput.value=action==='read'?'已请求远端文本':'已发送本地模拟剪贴板';return action==='read'?'远端模拟文本':''},
  SetLocalClipboard:async()=>{lastInput.value='已复制远端文本（模拟，未改系统剪贴板）'},
}}}
const realFetch=window.fetch.bind(window)
window.fetch=async(input,init)=>{
  const url=new URL(String(input),location.href)
  if(!url.pathname.startsWith('/__desktop_fixture/'))return realFetch(input,init)
  await new Promise<void>((resolve,reject)=>{
    const signal=init?.signal
    const abort=()=>{clearTimeout(timer);reject(new DOMException('Aborted','AbortError'))}
    const timer=setTimeout(()=>{signal?.removeEventListener('abort',abort);resolve()},100)
    if(signal?.aborted)abort();else signal?.addEventListener('abort',abort,{once:true})
  })
  const data=frames.get(url.pathname.split('/').at(-1)!)!
  if(data.error)return new Response(data.error,{status:410})
  if(BigInt(url.searchParams.get('after')||0)===data.seq)return new Response(null,{status:204})
  return new Response(data.packet)
}
await reset()
createApp({setup:()=>()=>h('div',[
  h('div',{class:'fixture-bar'},[
    h('span','桌面交互验证 · 模拟会话'),
    h('button',{onClick:()=>void reset()},'重置'),
    h('button',{onClick:()=>previewWidth.value=previewWidth.value==='100%'?'540px':'100%'},'切换窄窗口'),
    h('button',{onClick:()=>{const s=store.activeRemote;if(s)void frame(s.id,s.protocol,640,360)}},'小画面'),
    h('button',{onClick:()=>{if(store.activeRemote)frames.get(store.activeRemote.id)!.error='EOF'}},'模拟 EOF'),
    h('button',{onClick:async()=>{const s=await session(profiles[1],true);store.remotes.push(s);store.tabs.push(s.id);store.activeID=s.id}},'首帧前断开'),
    h('output',lastInput.value),
  ]),h('div',{style:{width:previewWidth.value}},[h(App)]),
])}).use(pinia).use(i18n).mount('#app')
