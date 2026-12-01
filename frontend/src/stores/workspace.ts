import {localGet,localSet} from '../localStore'
import {computed,ref,watch} from 'vue'
import {defineStore} from 'pinia'
import * as api from '../api'
import type {AppInfo,ConnectionInput,ConnectionProfile,ProtocolInfo,LocalSession,LocalOptions,RemoteSession,RemoteRequest,CredentialUpdate} from '../types'
import {protocolDefaults,LOCAL_PROTOCOL,DISCONNECTED_BY_USER,connectionAddress,UNGROUPED} from '../types'
import {groupPath} from '../composables/useSessionGroups'

export const useWorkspace=defineStore('workspace',()=>{
  const profiles=ref<ConnectionProfile[]>([]),protocols=ref<ProtocolInfo[]>(protocolDefaults),info=ref<AppInfo|null>(null)
  const tabs=ref<string[]>([]),activeID=ref<string|null>(null),selectedID=ref<string|null>(null)
  const loading=ref(true),loadError=ref(''),error=ref(''),closing=ref<string[]>([])
  const focusTarget=ref<'session'|'tabs'>('session')
  let initializing=false
  const restartingLocal=new Set<string>()
  const emptyGroups=ref<string[]>([])
  const locals=ref<LocalSession[]>([]),remotes=ref<RemoteSession[]>([]),recentEntries=ref<{id:string;at:number}[]>([]),lastTabs=ref<string[]>([])
  const recentIDs=computed(()=>recentEntries.value.map(e=>e.id))
  const transferCounts=ref<Record<string,number>>({}),filesOpen=ref<Record<string,boolean>>({})
  const serials=new Map<string,number>()
  try{const saved:unknown=JSON.parse(localGet('recent')||'[]');if(Array.isArray(saved)){const seen=new Set<string>();const entries:{id:string;at:number}[]=[];for(const item of saved){const id=typeof item==='string'?item:(item&&typeof item==='object'&&typeof (item as {id?:unknown}).id==='string'?(item as {id:string}).id:'');const at=typeof item==='object'&&item&&typeof (item as {at?:unknown}).at==='number'?(item as {at:number}).at:0;if(!id||id.length>80||seen.has(id))continue;seen.add(id);entries.push({id,at})}recentEntries.value=entries.slice(0,12)}}catch{}
  try{const saved:unknown=JSON.parse(localGet('lasttabs')||'[]');if(Array.isArray(saved))lastTabs.value=saved.filter((id):id is string=>typeof id==='string'&&id.length>0&&id.length<=80).slice(0,32)}catch{}
  const activeRemote=computed(()=>remotes.value.find(s=>s.id===activeID.value)||null)
  const activeLocal=computed(()=>locals.value.find(s=>s.id===activeID.value)||null)
  const active=computed(()=>activeID.value===null?profiles.value.find(p=>p.id===selectedID.value)||null:null)
  function running(id:string){return [...locals.value,...remotes.value].some(s=>s.id===id&&['running','starting'].includes(s.state))}
  function transferCount(id:string){return Object.entries(transferCounts.value).filter(([key])=>key.startsWith(id+':')).reduce((sum,[,n])=>sum+n,0)}
  async function saveEmptyGroups(list:string[]){await api.saveGroups(list);emptyGroups.value=list}
  async function createGroup(path:string){
    const label=path.includes('/')?path.slice(path.lastIndexOf('/')+1):path
    if(!label.trim()||label.includes('/')||label===UNGROUPED)throw new Error('groupMenu.renameInvalid')
    const existing=new Set([...emptyGroups.value,...profiles.value.map(x=>groupPath(x.group))])
    if(existing.has(path))throw new Error('groupMenu.exists')
    await saveEmptyGroups([...emptyGroups.value,path])
  }
  async function renameEmptyGroups(oldPath:string,next:string){
    const list=emptyGroups.value.map(x=>x===oldPath?next:x.startsWith(oldPath+'/')?next+x.slice(oldPath.length):x).filter((x,i,a)=>a.indexOf(x)===i)
    await saveEmptyGroups(list)
  }
  async function pruneEmptyGroups(path:string){await saveEmptyGroups(emptyGroups.value.filter(x=>x!==path&&!x.startsWith(path+'/')))}
  function remember(id:string){recentEntries.value=[{id,at:Date.now()},...recentEntries.value.filter(e=>e.id!==id)].slice(0,12);try{localSet('recent',JSON.stringify(recentEntries.value))}catch{}}
  watch(()=>remotes.value.map(r=>r.profileID).join(','),()=>{lastTabs.value=remotes.value.map(r=>r.profileID);try{localSet('lasttabs',JSON.stringify(lastTabs.value))}catch{}})
  function instanceFor(profile:ConnectionProfile){return remotes.value.find(s=>s.id===activeID.value&&s.profileID===profile.id&&s.protocol===profile.protocol)||remotes.value.find(s=>s.profileID===profile.id&&s.protocol===profile.protocol&&s.state==='running')||remotes.value.find(s=>s.profileID===profile.id&&s.protocol===profile.protocol)}
  // Xshell habit: single click only highlights; connecting/activating stays on dblclick/Enter.
  function selectProfile(id:string){selectedID.value=id}
  function open(id:string,focus:'session'|'tabs'='session'){
    if(profiles.value.some(p=>p.id===id)){selectProfile(id);return}
    if(!remotes.value.some(s=>s.id===id)&&!locals.value.some(s=>s.id===id))return
    if(!tabs.value.includes(id))tabs.value.push(id)
    focusTarget.value=focus;activeID.value=id
    const profileID=remotes.value.find(s=>s.id===id)?.profileID
    if(profileID)selectedID.value=profileID
  }
  function home(){activeID.value=null;selectedID.value=null}
  function tabName(id:string){
    const session=remotes.value.find(s=>s.id===id)||locals.value.find(s=>s.id===id)
    return session?session.name+(session.instance&&session.instance>1?' · '+session.instance:''):''
  }
  function tabProtocol(id:string){return remotes.value.find(s=>s.id===id)?.protocol||(locals.value.some(s=>s.id===id)?LOCAL_PROTOCOL:undefined)}
  function insertAfter(id:string,afterID?:string){
    const index=afterID?tabs.value.indexOf(afterID):-1
    if(index>=0)tabs.value.splice(index+1,0,id)
  }
  async function connect(request:RemoteRequest,cancelled:()=>boolean=()=>false,replaceID?:string,afterID?:string){
    const result=await api.connectRemote(request)
    if(cancelled()||(replaceID&&!tabs.value.includes(replaceID))){await api.closeRemote(result.id);return}
    const previous=remotes.value.find(s=>s.id===replaceID)
    if(previous&&!previous.pending){try{await api.closeRemote(previous.id)}catch(e){await api.closeRemote(result.id);throw e}}
    const key=request.profile.id+':'+request.profile.protocol
    const instance=previous?.instance||((serials.get(key)||0)+1);serials.set(key,Math.max(instance,serials.get(key)||0))
    const session:RemoteSession={...result,protocol:result.protocol as ConnectionProfile['protocol'],directory:result.address,profile:JSON.parse(JSON.stringify(request.profile)),state:'running',detail:'',instance,slot:previous?.slot||result.id}
    if(previous){
      const index=tabs.value.indexOf(previous.id)
      remotes.value=remotes.value.filter(s=>s.id!==previous.id)
      tabs.value.splice(index,1,session.id)
      filesOpen.value[session.id]=!!filesOpen.value[previous.id]
      delete filesOpen.value[previous.id];for(const id of Object.keys(transferCounts.value))if(id.startsWith(previous.id+':'))delete transferCounts.value[id]
    }
    remotes.value.push(session);if(!previous)insertAfter(session.id,afterID);open(session.id);remember(request.profile.id)
  }
  async function openLocal(options:LocalOptions,replaceID?:string,afterID?:string,cancelled:()=>boolean=()=>false){
    if(replaceID&&restartingLocal.has(replaceID))return
    if(replaceID)restartingLocal.add(replaceID)
    try{
    const snapshot={...options,env:{...options.env}}
    const result=await api.openLocalTerminal(snapshot)
    if(cancelled()||(replaceID&&!tabs.value.includes(replaceID))){await api.closeTerminal(result.id);return}
    const previous=locals.value.find(s=>s.id===replaceID)
    if(replaceID){
      try{await api.closeTerminal(replaceID)}catch(e){await api.closeTerminal(result.id);throw e}
      if(cancelled()||!tabs.value.includes(replaceID)){await api.closeTerminal(result.id);return}
      const index=tabs.value.indexOf(replaceID)
      locals.value=locals.value.filter(s=>s.id!==replaceID);tabs.value.splice(index,1,result.id)
    }
    const key='local:'+result.name,instance=previous?.instance||((serials.get(key)||0)+1)
    serials.set(key,Math.max(instance,serials.get(key)||0))
    locals.value.push({...result,state:'starting',detail:'',options:snapshot,instance})
    if(!replaceID)insertAfter(result.id,afterID)
    open(result.id)
    }finally{if(replaceID)restartingLocal.delete(replaceID)}
  }
  async function initialize(){
    if(initializing)return
    initializing=true;loading.value=true;loadError.value=''
    try{
      const [nextInfo,nextProtocols,nextProfiles,nextGroups]=await Promise.all([api.getAppInfo(),api.listProtocols(),api.listConnections(),api.listGroups().catch(()=>[] as string[])])
      info.value=nextInfo;protocols.value=nextProtocols;profiles.value=nextProfiles;emptyGroups.value=nextGroups??[];emptyGroups.value=nextGroups
    }catch(e){loadError.value=String(e).replace(/^Error:\s*/,'')}
    finally{initializing=false;loading.value=false}
  }
  async function reloadProfiles(){
    const next=await api.listConnections()
    profiles.value=next
    const ids=new Set(next.map(p=>p.id))
    recentEntries.value=recentEntries.value.filter(e=>ids.has(e.id))
    if(selectedID.value&&!ids.has(selectedID.value))selectedID.value=null
    try{localSet('recent',JSON.stringify(recentEntries.value))}catch{}
  }
  function drop(id:string){
    const index=tabs.value.indexOf(id)
    remotes.value=remotes.value.filter(s=>s.id!==id);locals.value=locals.value.filter(s=>s.id!==id)
    tabs.value=tabs.value.filter(t=>t!==id);delete transferCounts.value[id];delete filesOpen.value[id]
    if(activeID.value===id){activeID.value=tabs.value[Math.min(index,tabs.value.length-1)]||null;selectedID.value=null}
  }
  // Tab-first connect: the tab exists before the backend session; its id doubles as requestID until success swaps in the backend id.
  function beginConnect(profile:ConnectionProfile,opts:{afterID?:string;replaceID?:string}={}){
    const existing=opts.replaceID?remotes.value.find(s=>s.id===opts.replaceID):undefined
    if(existing){
      existing.pending=true;existing.state='starting';existing.detail='connect.stageIdentity'
      existing.profile=JSON.parse(JSON.stringify(profile));existing.profileID=profile.id;existing.protocol=profile.protocol
      existing.name=profile.name||profile.host;existing.address=connectionAddress(profile)
      for(const key of Object.keys(transferCounts.value))if(key.startsWith(existing.id+':'))delete transferCounts.value[key]
      open(existing.id);return existing.id
    }
    const id=crypto.randomUUID()
    remotes.value.push({id,name:profile.name||profile.host,protocol:profile.protocol,address:connectionAddress(profile),profileID:profile.id,profile:JSON.parse(JSON.stringify(profile)),state:'starting',detail:'connect.stageIdentity',pending:true,directory:'',slot:id})
    insertAfter(id,opts.afterID);open(id);return id
  }
  function setStage(id:string,detail:string){const s=remotes.value.find(x=>x.id===id);if(s?.pending)s.detail=detail}
  function failConnect(id:string,detail:string){const s=remotes.value.find(x=>x.id===id);if(s){s.state='failed';s.detail=detail}}
  function abortPending(id:string){
    const s=remotes.value.find(x=>x.id===id)
    if(!s?.pending)return false
    try{void Promise.resolve(api.cancelRemoteConnect(id)).catch(()=>{})}catch{}
    drop(id);return true
  }
  async function disconnect(id:string){
    if(remotes.value.some(s=>s.id===id&&s.pending))return abortPending(id)
    if(closing.value.includes(id))return false
    closing.value.push(id)
    try{
      if(remotes.value.some(s=>s.id===id))await api.closeRemote(id);else await api.closeTerminal(id)
      const session=[...remotes.value,...locals.value].find(s=>s.id===id)
      if(session){session.state='exited';session.detail=DISCONNECTED_BY_USER}
      for(const key of Object.keys(transferCounts.value))if(key.startsWith(id+':'))delete transferCounts.value[key];return true
    }catch(e){error.value=String(e);return false}
    finally{closing.value=closing.value.filter(v=>v!==id)}
  }
  async function close(id:string){
    if(remotes.value.some(s=>s.id===id&&s.pending))return abortPending(id)
    if(!await disconnect(id))return false
    drop(id)
    return true
  }
  async function save(input:ConnectionInput,update?:CredentialUpdate){
    const result=await api.saveConnection(input,update),index=profiles.value.findIndex(p=>p.id===result.profile.id)
    if(index<0)profiles.value.push(result.profile);else profiles.value.splice(index,1,result.profile)
    selectedID.value=result.profile.id
    return result
  }
  async function removeProfile(id:string){const warning=await api.deleteConnection(id);profiles.value=profiles.value.filter(p=>p.id!==id);recentEntries.value=recentEntries.value.filter(e=>e.id!==id);if(selectedID.value===id)selectedID.value=null;return warning}
  return {profiles,protocols,info,tabs,activeID,selectedID,active,loading,loadError,error,focusTarget,locals,activeLocal,remotes,activeRemote,connect,tabName,tabProtocol,openLocal,initialize,reloadProfiles,open,home,selectProfile,instanceFor,disconnect,close,save,removeProfile,running,closing,transferCounts,transferCount,filesOpen,recentIDs,recentEntries,lastTabs,emptyGroups,createGroup,renameEmptyGroups,pruneEmptyGroups,beginConnect,setStage,failConnect,abortPending}
})
