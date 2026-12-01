// Standalone, explicitly labelled UI fixture. Vite's production entry never
// imports this file. No remote connection or native file access occurs here.
import {createApp,h,ref} from 'vue'
import {i18n} from '../src/i18n'
import {NConfigProvider,darkTheme} from 'naive-ui'
import '../src/styles.css'
let state={id:'',direction:'upload',phase:'idle',name:'',size:0,bytes:0,count:0,completed:0,skipped:0,error:''}
const pickerCount=ref(0),inputCount=ref(0),active=ref(true),dark=ref(true),narrow=ref(false)
let serial=0,initial=true
const encode=(s:string)=>btoa(String.fromCharCode(...new TextEncoder().encode(s)))
;(window as unknown as {go:unknown}).go={main:{App:{
  GetZmodemStatus:async()=>({...state}),
  ChooseZmodemFiles:async(_id:string,requestID:string)=>{if(requestID!==state.id)throw new Error('stale');pickerCount.value++;state={...state,phase:'transferring',name:'部署包 2026.tar.gz',size:8388608,bytes:3145728,count:2}},
  CancelZmodem:async()=>{state={...state,phase:'cancelled'}},
  ReadTerminal:async()=>{await new Promise(r=>setTimeout(r,150));if(initial){initial=false;return {data:encode('Ramos · SSH\r\n\r\n这是界面验证夹具，不连接服务器。\r\n\r\nops@example:~$ rz\r\n'),exited:false}}return {data:'',exited:false}},
  WriteTerminal:async()=>{inputCount.value++},ResizeTerminal:async()=>{},CloseTerminal:async()=>{}
}}}
const {default:Pane}=await import('../src/components/LocalTerminalPane.vue')
const next=(direction:string)=>{state={...state,id:String(++serial),direction,phase:'waiting',name:'',bytes:0,size:0,completed:0,skipped:0,error:''}}
const button=(name:string,fn:()=>void)=>h('button',{onClick:fn,style:'padding:6px 10px;margin:4px;color:var(--text);background:var(--raised);border:1px solid var(--line)'},name)
createApp({setup(){return()=>h(NConfigProvider,{theme:dark.value?darkTheme:null},()=>h('main',{style:'padding:20px;color:var(--text);background:var(--bg);height:100vh;box-sizing:border-box'},[
  h('p','ZMODEM UI fixture · 模拟传输状态，不连接服务器或读取文件'),
  h('div',[
    button('模拟 rz 上传',()=>next('upload')),button('模拟 sz 下载',()=>next('download')),
    button('完成',()=>{state={...state,phase:'completed',bytes:state.size,completed:2}}),
    button('模拟失败',()=>{state={...state,phase:'failed',error:'无法保存 部署包 2026.tar.gz（不会覆盖同名文件）'}}),
    button('切换活动标签',()=>{active.value=!active.value}),button('切换主题',()=>{dark.value=!dark.value;document.documentElement.dataset.theme=dark.value?'dark':'light'}),button('切换窄窗口',()=>{narrow.value=!narrow.value})
  ]),
  h('p',`文件选择调用 ${pickerCount.value} 次 · 终端输入 ${inputCount.value} 次 · ${active.value?'活动':'后台'}标签`),
  h('section',{style:`width:${narrow.value?'460px':'100%'};max-width:100%;height:520px;border:1px solid var(--line)`},[h(Pane,{session:{id:'fixture-ssh',name:'SSH fixture',directory:'',state:'running',detail:''},dark:dark.value,active:active.value,zmodem:true})])
]))}}).use(i18n).mount('#app')
