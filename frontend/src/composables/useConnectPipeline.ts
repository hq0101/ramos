import {ref} from 'vue'
import * as api from '../api'
import {useWorkspace} from '../stores/workspace'
import {usePreferences} from '../stores/preferences'
import {usesCredentials} from '../types'
import type {ConnectionProfile,CredentialStatus,InteractiveChallenge,RemoteRequest,RemoteSession,ServerIdentity} from '../types'

export interface ConnectDecision{profile:ConnectionProfile;tabID:string;identity?:ServerIdentity;saved?:CredentialStatus;credentialError:string}
export interface ConnectDecisionPayload{useSaved:boolean;method:'password'|'key'|'interactive';password:string;privateKey:string;passphrase:string;remember:boolean;identityDecision?:'once'|'replace';fingerprint:string}
export interface ChallengePrompt{tabID:string;profile:ConnectionProfile;prompt:InteractiveChallenge}

// Owns the connect lifecycle so the tab (not a dialog) carries connecting/failed state.
// One requestID spans probe and connect; the backend pending map only forbids concurrent reuse.
export function useConnectPipeline(){
  const store=useWorkspace()
  const decision=ref<ConnectDecision|null>(null)
  const challenge=ref<ChallengePrompt|null>(null)
  const aborted=new Set<string>()
  const pollers=new Map<string,()=>void>()
  const pending=(tabID:string)=>store.remotes.some(s=>s.id===tabID&&s.pending)
  const cancelled=(tabID:string)=>aborted.has(tabID)||!pending(tabID)
  function stopWatching(tabID:string){pollers.get(tabID)?.()}
  // Keyboard-interactive prompts are parked by the backend while probe/connect
  // blocks (jump hops can prompt during the probe). Poll them like every other
  // state in this pull-based app; one dialog at a time across tabs.
  function watchChallenges(tabID:string,profile:ConnectionProfile){
    if(!api.isDesktop||!['SSH','SFTP'].includes(profile.protocol)||pollers.has(tabID))return
    const timer=setInterval(()=>{
      if(cancelled(tabID)){stopWatching(tabID);return}
      if(challenge.value)return
      void api.pendingRemoteChallenge(tabID).then(prompt=>{
        if(prompt?.questions?.length&&!challenge.value&&!cancelled(tabID))challenge.value={tabID,profile,prompt}
      }).catch(()=>{})
    },250)
    pollers.set(tabID,()=>{clearInterval(timer);pollers.delete(tabID);if(challenge.value?.tabID===tabID)challenge.value=null})
  }
  async function answerChallenge(answers:string[]){
    const c=challenge.value;challenge.value=null
    if(c)try{await api.respondRemoteChallenge(c.tabID,answers)}catch{/* the blocking connect call surfaces the failure */}
  }
  function cancelChallenge(){
    const c=challenge.value;challenge.value=null
    if(c)abort(c.tabID)
  }
  async function connectNow(tabID:string,profile:ConnectionProfile,p:ConnectDecisionPayload){
    store.setStage(tabID,'connect.stageConnecting')
    const viewport=typeof document==='undefined'?undefined:document.querySelector('.workspace-main')?.getBoundingClientRect()
    const policy=usePreferences().values.desktopResolution
    const vw=Math.floor(viewport?.width||1280),vh=Math.floor((viewport?.height||793)-73)
    const sw=typeof window==='undefined'?0:Math.floor(window.screen?.width||0),sh=typeof window==='undefined'?0:Math.floor(window.screen?.height||0)
    const desktopWidth=Math.max(320,Math.min(4096,policy==='screen'&&sw?sw:policy==='window'?vw:(profile.desktopWidth||vw)))
    const desktopHeight=Math.max(200,Math.min(2160,policy==='screen'&&sh?sh:policy==='window'?vh:(profile.desktopHeight||vh)))
    const request:RemoteRequest={requestID:tabID,profile,useSavedCredential:p.useSaved,credentials:{password:p.password,privateKey:p.privateKey,passphrase:p.passphrase,fingerprint:p.fingerprint,interactive:p.method==='interactive'},remember:p.remember,identityDecision:p.identityDecision,cols:100,rows:30,desktopWidth,desktopHeight}
    watchChallenges(tabID,profile)
    try{await store.connect(request,()=>cancelled(tabID),tabID)}
    catch(e){if(!cancelled(tabID))store.failConnect(tabID,String(e))}
    finally{aborted.delete(tabID);stopWatching(tabID)}
  }
  async function run(tabID:string,profile:ConnectionProfile){
    aborted.delete(tabID)
    watchChallenges(tabID,profile)
    store.setStage(tabID,'connect.stageIdentity')
    const needsIdentity=['SSH','SFTP','RDP'].includes(profile.protocol)
    let identity:ServerIdentity|undefined,saved:CredentialStatus|undefined,credentialError=''
    try{
      const [probed,status]=await Promise.all([
        api.isDesktop&&needsIdentity?api.probeRemoteIdentity(tabID,profile):Promise.resolve(undefined),
        api.isDesktop&&usesCredentials(profile.protocol)?api.getCredentialStatus(profile).catch(e=>{credentialError=String(e);return undefined}):Promise.resolve(undefined),
      ])
      identity=probed;saved=status
    }catch(e){stopWatching(tabID);if(!cancelled(tabID))store.failConnect(tabID,String(e));return}
    if(cancelled(tabID)){stopWatching(tabID);return}
    const auto=api.isDesktop&&(!needsIdentity||(identity?.known&&!identity.changed))&&(saved?.available||!usesCredentials(profile.protocol))
    if(!auto){store.setStage(tabID,'connect.stageDecision');decision.value={profile,tabID,identity,saved,credentialError};return}
    await connectNow(tabID,profile,{useSaved:!!saved?.available,method:'password',password:'',privateKey:'',passphrase:'',remember:true,fingerprint:identity?.fingerprint||''})
  }
  function start(profile:ConnectionProfile,opts:{newInstance?:boolean;target?:string;afterID?:string}={}){
    const existing=store.instanceFor(profile)
    const replaceID=opts.target||(!opts.newInstance?existing?.id:undefined)
    const tabID=store.beginConnect(profile,{replaceID,afterID:opts.afterID})
    const snapshot=store.remotes.find(s=>s.id===tabID)!.profile
    void run(tabID,snapshot)
    return tabID
  }
  function retry(remote:RemoteSession){return start(store.profiles.find(p=>p.id===remote.profileID)||remote.profile,{target:remote.id})}
  function abort(tabID:string){
    aborted.add(tabID)
    if(decision.value?.tabID===tabID)decision.value=null
    stopWatching(tabID)
    store.abortPending(tabID)
  }
  function decide(payload:ConnectDecisionPayload){
    const d=decision.value;decision.value=null
    if(d)void connectNow(d.tabID,d.profile,payload)
  }
  function cancelDecision(){
    const d=decision.value;decision.value=null
    if(d)abort(d.tabID)
  }
  return {decision,challenge,start,retry,abort,decide,cancelDecision,answerChallenge,cancelChallenge}
}