// Isolated UI acceptance fixture. All files, credentials and connections are simulated.
import {createApp,h,ref} from 'vue'
import {i18n} from '../src/i18n'
import {createPinia} from 'pinia'
import {protocolDefaults} from '../src/types'
import {defaultPreferences} from '../src/preferences'
import type {Preferences} from '../src/preferences'
import type {ConnectionProfile,FileEntry,FileTransfer} from '../src/types'
import '../src/styles.css'
const width=ref('100%'),last=ref('模拟数据，不连接真实主机'),closed=new Set<string>(),sent=new Set<string>(),failDirectory=ref(false)
let serial=0
let preferenceSnapshot={revision:1,values:defaultPreferences()}
const preferenceFailure=ref(false),loadFailure=ref(false)
let profiles:ConnectionProfile[]=[
 {id:'ssh',name:'开发服务器',protocol:'SSH',host:'192.0.2.24',port:22,username:'demo',domain:'',group:'开发环境',updatedAt:''},
 {id:'sftp',name:'发布文件',protocol:'SFTP',host:'192.0.2.24',port:22,username:'demo',domain:'',group:'开发环境',updatedAt:''},
 {id:'rdp',name:'Windows 桌面',protocol:'RDP',host:'192.0.2.48',port:3389,username:'demo',domain:'',group:'桌面',updatedAt:''},
 {id:'vnc',name:'Linux 桌面',protocol:'VNC',host:'192.0.2.56',port:5901,username:'',domain:'',group:'桌面',updatedAt:''}
]
const files=(folder:string):FileEntry[]=>[{name:folder,size:0,directory:true,link:false,modified:'2026-10-18T08:00:00Z'},...['readme.txt','测试 文件.log','archive.zip'].map((name,i)=>({name,size:(i+1)*2048,directory:false,link:false,modified:'2026-10-18T08:00:00Z'}))]
const fs:Record<string,FileEntry[]>={'/local':files('documents'),'/remote':files('logs'),'/remote/logs':[], '/local/documents':[]}
const transfers:Record<string,FileTransfer[]>={}
const configBackups=[{id:'fixture-backup-1.db',createdAt:'2026-10-21T08:00:00Z',size:40960,reason:'manual'}]
const configSnapshots:Record<string,ConnectionProfile[]>={'fixture-backup-1.db':structuredClone(profiles.slice(0,2))}
let configPreview:any
function configBackup(reason:string){const b={id:'fixture-backup-'+(++serial+1)+'.db',createdAt:new Date().toISOString(),size:40960,reason};configBackups.unshift(b);configSnapshots[b.id]=structuredClone(profiles);return b}
function makeConfigPreview(kind:string,items:ConnectionProfile[]){configPreview={token:'preview-'+(++serial),kind,filename:kind==='restore'?'本机配置备份.db':'团队会话配置.json',hasPreferences:true,currentCount:profiles.length,credentialCount:0,rows:items.map(p=>{const existing=profiles.find(x=>x.id===p.id);return{id:p.id,name:p.name,protocol:p.protocol,address:p.host+':'+p.port,group:p.group,jumpName:'',conflict:existing?'相同标识':'',existingID:existing?.id||'',existingName:existing?.name||'',existingAddress:existing?existing.host+':'+existing.port:'',canReplace:!!existing,profile:p,existingProfile:existing}})};return structuredClone(configPreview)}
const bridge={
 ListConfigurationBackups:async()=>structuredClone(configBackups),
 CreateConfigurationBackup:async()=>{last.value='已创建模拟本机备份';return configBackup('manual')},
 ExportConfiguration:async()=>{last.value='模拟导出，不写入本机文件';return 'ramos-config-fixture.json'},
 PreviewConfigurationImport:async()=>makeConfigPreview('import',[{...profiles[0],host:'192.0.2.88'}, {id:'import-new',name:'新导入的文件服务',protocol:'SFTP',host:'192.0.2.99',port:22,username:'demo',domain:'',group:'导入示例',updatedAt:''}]),
 PreviewConfigurationRestore:async(id:string)=>makeConfigPreview('restore',configSnapshots[id]),
 DiscardConfigurationPreview:async(token:string)=>{if(configPreview?.token===token)configPreview=undefined},
 ApplyConfigurationPreview:async(token:string,choices:{id:string;action:string}[],includePreferences:boolean)=>{
  if(preferenceFailure.value)throw new Error('模拟备份失败，配置未修改')
  if(configPreview?.token!==token)throw new Error('预览已过期')
  const backup=configBackup(configPreview.kind),counts={added:0,replaced:0,skipped:0},restored=configPreview.kind==='restore'
  if(restored){profiles=configPreview.rows.map((r:any)=>({...r.profile}));counts.replaced=profiles.length}else{for(const c of choices){const row=configPreview.rows.find((r:any)=>r.id===c.id);if(c.action==='skip'){counts.skipped++;continue}const p={...row.profile};if(c.action==='replace'){profiles=profiles.filter(item=>item.id!==row.existingID);p.id=row.existingID;counts.replaced++}else{if(c.action==='copy'){p.id='copied-'+(++serial);p.name+=' (导入 1)'}counts.added++}profiles.push(p)}}
  if(includePreferences)preferenceSnapshot={revision:preferenceSnapshot.revision+1,values:{...preferenceSnapshot.values,fontSize:15}}
  configPreview=undefined;last.value=restored?'已模拟恢复配置':'已模拟导入配置';return{counts,backup,restored}
 },
 GetPreferences:async()=>structuredClone(preferenceSnapshot),
 SavePreferences:async(values:Preferences,revision:number)=>{if(preferenceFailure.value)throw new Error('模拟保存失败，请重试');if(revision!==preferenceSnapshot.revision)throw new Error('设置已被其他窗口修改，请重新加载后再保存');preferenceSnapshot={revision:revision+1,values:{...values}};return structuredClone(preferenceSnapshot)},
 GetDiagnostics:async()=>({schema:1,generatedAt:new Date().toISOString(),app:{name:'Ramos',version:'UI 模拟数据',platform:'windows/amd64',goVersion:'go1.27.2',storageReady:true,protocolConnectionsReady:true},terminals:2,activeTerminals:1,goroutines:38,goHeapBytes:12582912,remote:{pending:0,desktops:1,activeDesktops:0,filePanels:1,activeFilePanels:1,transfers:0},journal:{startedAt:new Date().toISOString(),capacity:500,dropped:0,events:[
  {sequence:1,time:new Date().toISOString(),operation:'connect',protocol:'SSH',reference:'a1b2c3d4e5f6',result:'success',code:'ok',message:'操作完成',durationMS:182},
  {sequence:2,time:new Date().toISOString(),operation:'files',protocol:'SFTP',reference:'a1b2c3d4e5f6',result:'success',code:'ok',message:'操作完成',durationMS:41},
  {sequence:3,time:new Date().toISOString(),operation:'connect',protocol:'VNC',reference:'987654abcdef',result:'failed',code:'connection_refused',message:'服务拒绝连接，请检查端口和服务状态',durationMS:2098},
  {sequence:4,time:new Date().toISOString(),operation:'cancel',protocol:'App',reference:'112233aabbcc',result:'cancelled',code:'cancelled',message:'已取消',durationMS:0}
 ]}}),
 ExportDiagnostics:async()=>{last.value='模拟导出，不写入本机文件';return 'fixture-diagnostics.json'},
 GetAppInfo:async()=>({name:'Ramos',version:'fixture',storageReady:true,platform:'fixture',goVersion:'',protocolConnectionsReady:true}),
 ListProtocols:async()=>protocolDefaults,
 ListSerialPorts:async()=>[{device:'COM7',name:'COM7',description:'模拟 USB 串口设备'}],
 ListConnections:async()=>{if(loadFailure.value)throw new Error('模拟配置读取失败');return profiles},
 SaveConnectionWithCredential:async(p:ConnectionProfile)=>{const value={...p,id:p.id||'new-'+(++serial),updatedAt:new Date().toISOString()};profiles=[...profiles.filter(item=>item.id!==value.id),value];last.value='已保存 '+value.name;return{profile:value,credential:{available:true,method:'password',scope:'session'},warning:''}},
 GetCredentialStatus:async()=>({available:true,method:'password',scope:'session'}),
 DeleteConnection:async(id:string)=>{profiles=profiles.filter(p=>p.id!==id);return ''},
 ProbeRemoteIdentity:async()=>({known:true,changed:false,algorithm:'fixture',fingerprint:'fixture',address:'fixture',previous:''}),
 ConnectRemote:async(r:any)=>{last.value='连接 '+r.profile.name+' / '+r.desktopWidth+'×'+r.desktopHeight;const id='session-'+(++serial);return{id,profileID:r.profile.id,name:r.profile.name,protocol:r.profile.protocol,address:r.profile.host+':'+r.profile.port}},
 CancelRemoteConnect:async()=>{},
 CloseRemote:async(id:string)=>{closed.add(id);last.value='关闭后端 '+id},
 CloseTerminal:async(id:string)=>{closed.add(id)},
 ReadTerminal:async(id:string)=>{await new Promise(resolve=>setTimeout(resolve,300));const data=sent.has(id)?'':btoa('Welcome to the test terminal\r\nConnected session stays alive across tabs.\r\n$ ');sent.add(id);return{data,exited:closed.has(id),exitCode:0,error:''}},
 WriteTerminal:async(_id:string,data:string)=>{last.value='已发送 '+atob(data).replace(/\r/g,'\\r').replace(/\n/g,'\\n')},ResizeTerminal:async()=>{},
 GetZmodemStatus:async()=>({id:'',phase:'',name:'',bytes:0,size:0,completed:0,skipped:0}),
 OpenSessionFiles:async()=>{last.value='复用 SSH 文件子系统'},
 GetFileStatus:async(id:string)=>({connected:!closed.has(id),detail:closed.has(id)?'EOF':''}),
 ListLocalFiles:async(dir:string)=>({path:dir||'/local',entries:fs[dir||'/local']||[]}),
 ListRemoteFiles:async(id:string,dir:string)=>{if(closed.has(id))throw new Error('EOF');if(failDirectory.value)throw new Error('Permission denied');return {path:dir||'/remote',entries:fs[dir||'/remote']||[]}},
 // Match the real JSON bridge: callers receive a snapshot, never the mock's live array.
 ListFileTransfers:async(id:string)=>(transfers[id]||[]).map(job=>({...job})),
 StartFileTransfer:async(id:string,direction:string,local:string,remote:string)=>{const job={id:'job-'+(++serial),name:(direction==='upload'?local:remote).split('/').at(-1)!,direction,bytes:1024,total:8192,state:'running',error:'',local,remote,canRetry:true,files:2,completedFiles:0};(transfers[id]??=[]).push(job);last.value=direction+' '+local+' → '+remote;return job},
 RetryFileTransfer:async(id:string,jobID:string)=>{const previous=transfers[id]?.find(j=>j.id===jobID);if(!previous)throw new Error('任务不存在');const next={...previous,id:'job-'+(++serial),bytes:0,state:'running'};transfers[id].push(next);last.value='已重试 '+previous.name;return {...next}},
 CancelFileTransfer:async(id:string,job:string)=>{const j=transfers[id]?.find(j=>j.id===job);if(j)j.state='cancelled'},
 FileOperation:async(_id:string,_side:string,action:string,dir:string,name:string,target:string)=>{const entries=fs[dir]??=[];if(action==='mkdir')entries.push({name,size:0,directory:true,link:false,modified:''});if(action==='rename'){const file=entries.find(f=>f.name===name);if(file)file.name=target}if(action==='delete')fs[dir]=entries.filter(f=>f.name!==name);last.value=action+' '+name},
 ListLocalShells:async()=>[{id:'fixture-shell',name:'测试终端',path:'/fixture/shell'}],
 OpenLocalTerminal:async(options:any)=>({id:'local-'+(++serial),name:'测试终端',directory:options.directory||'/local'})
}
;(window as any).go={main:{App:bridge}}
const {default:App}=await import('../src/App.vue')
const {useWorkspace}=await import('../src/stores/workspace')
const pinia=createPinia(),store=useWorkspace(pinia)
createApp({setup:()=>()=>h('div',[
 h('div',{class:'fixture-bar'},[h('span','验收用模拟环境'),h('button',{onClick:async()=>{loadFailure.value=!loadFailure.value;if(loadFailure.value)await store.initialize();last.value=loadFailure.value?'会话列表读取失败模式':'读取已恢复，请点击重新加载会话'}},'会话加载失败 / 恢复'),h('button',{onClick:()=>{preferenceFailure.value=!preferenceFailure.value;last.value=preferenceFailure.value?'设置保存失败模式':'设置可保存'}},'设置保存失败 / 恢复'),h('button',{onClick:()=>width.value=width.value==='100%'?'1000px':'100%'},'切换 1000px'),h('button',{onClick:()=>{failDirectory.value=!failDirectory.value;last.value=failDirectory.value?'目录拒绝访问':'目录已恢复'}},'目录失败 / 恢复'),h('button',{onClick:()=>{if(store.activeID)closed.add(store.activeID)}},'模拟断开'),h('button',{onClick:async()=>{for(let i=0;i<12;i++)await store.connect({requestID:'test',profile:{...profiles[0]!,protocol:'Telnet',name:'设备 '+(i+1)},credentials:{password:'',privateKey:'',passphrase:'',fingerprint:''},remember:false,cols:80,rows:24})}},'打开 12 个标签'),h('button',{onClick:()=>{const dt=new DataTransfer();dt.setData('text/plain','echo first\necho second\n');document.querySelector('#panel-'+store.activeID+' .terminal-host')?.dispatchEvent(new ClipboardEvent('paste',{clipboardData:dt,bubbles:true,cancelable:true}))}},'多行粘贴样例'),h('output',last.value)]),
 h('div',{class:'fixture-stage',style:{width:width.value}},[h(App)])
])}).use(pinia).use(i18n).mount('#app')
