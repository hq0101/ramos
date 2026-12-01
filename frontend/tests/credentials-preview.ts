// Test-only fixture: no real credentials, network, keyring or persistence.
// This file is never imported by the production entry.
import {createApp,h,ref} from 'vue'
import {i18n} from '../src/i18n'
import {createPinia} from 'pinia'
import {NConfigProvider,darkTheme} from 'naive-ui'
import type {ConnectionProfile,CredentialUpdate,RemoteRequest} from '../src/types'
import '../src/styles.css'
const base:ConnectionProfile={id:'fixture',name:'界面验证',protocol:'SSH',host:'example.test',port:22,username:'fixture',domain:'',group:'test',updatedAt:''}
const profile=ref({...base}),saved=ref(false),dark=ref(true),connect=ref(false),generation=ref(0),output=ref('等待操作')
const fields=ref<{getUpdate():CredentialUpdate}>()
let scope='session',method='password'
;(window as unknown as {go:unknown}).go={main:{App:{
 ChoosePrivateKey:async()=>({name:'id_ed25519（模拟）',content:'fixture-private-key-not-real',encrypted:true}),
 GetCredentialStatus:async()=>({available:saved.value,method,scope}),
 ProbeRemoteIdentity:async()=>({address:'example.test:22',algorithm:'测试指纹',fingerprint:'SHA256:UI-fixture-only',known:true,changed:false,previous:''}),
 ConnectRemote:async(r:RemoteRequest)=>{output.value=`连接请求：使用已配置凭据=${r.useSavedCredential}，请求内密码为空=${r.credentials.password===''}，指纹保留=${!!r.credentials.fingerprint}`;return {id:'fixture-session',name:'测试连接',protocol:'SSH',address:'example.test:22',profileID:'fixture'}},
 CancelRemoteConnect:async()=>{},CloseRemote:async()=>{}
}}}
const {default:Fields}=await import('../src/components/CredentialFields.vue')
const {default:Connect}=await import('../src/components/RemoteConnectDialog.vue')
function remount(existing:boolean){saved.value=existing;profile.value={...base};generation.value++}
const button=(name:string,onClick:()=>void)=>h('button',{onClick,style:'padding:8px;margin:4px'},name)
createApp({setup(){return()=>h(NConfigProvider,{theme:dark.value?darkTheme:null},()=>h('main',{style:'padding:20px;max-width:680px;margin:auto'},[
 h('h2','凭据 UI 验证夹具'),h('p','仅使用虚构数据；不会连接服务器、调用系统凭据库或保存密码。'),
 h('div',[button('新建场景',()=>remount(false)),button('编辑已有凭据',()=>remount(true)),button('切换私钥协议 VNC',()=>{profile.value.protocol='VNC';profile.value.username='';profile.value.port=5901}),button('更换主机',()=>{profile.value.host='changed.test'}),button('切换主题',()=>{dark.value=!dark.value;document.documentElement.dataset.theme=dark.value?'dark':'light'})]),
 h(Fields,{ref:fields,key:generation.value,profile:profile.value,busy:false}),
 h('div',[button('检查保存请求',()=>{try{const u=fields.value!.getUpdate();scope=u.scope;method=u.secret.method;output.value=`操作=${u.action}；范围=${u.scope}；方式=${u.secret.method}；含密码=${!!u.secret.password}；含私钥=${!!u.secret.privateKey}`}catch(e){output.value=String(e)}}),button('预览连接窗口',()=>{saved.value=false;connect.value=true})]),
 h('p',{role:'status'},output.value),
 connect.value?h(Connect,{profile:profile.value,onClose:()=>{connect.value=false}}):null
 ]))}}).use(createPinia()).use(i18n).mount('#app')
