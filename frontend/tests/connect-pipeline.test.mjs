const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'
import * as pinia from 'pinia'

const compile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const load=async path=>{const module=new SourceTextModule(compile(await readFile(new URL(path,import.meta.url),'utf8')),{identifier:path});return module}
const synthetic=values=>new SyntheticModule(Object.keys(values),function(){for(const [key,value] of Object.entries(values))this.setExport(key,value)})
const flush=()=>new Promise(r=>setImmediate(r))
const profile={id:'saved',name:'server',protocol:'SSH',host:'192.0.2.1',port:22,username:'test',domain:'',group:'test',updatedAt:''}
const identity=over=>({address:'',algorithm:'ED25519',fingerprint:'FP',known:true,changed:false,previous:'',subject:'',notBefore:'',notAfter:'',...over})

async function setup(overrides={}){
  let serial=0
  const calls={requests:[],cancels:[],closed:[]}
  const api={isDesktop:true,
    probeRemoteIdentity:async()=>identity(),
    getCredentialStatus:async()=>({available:true,method:'password',scope:'session'}),
    connectRemote:async request=>{calls.requests.push(request);return{id:`backend-${++serial}`,name:request.profile.name,protocol:request.profile.protocol,address:request.profile.host,profileID:request.profile.id}},
    cancelRemoteConnect:async id=>{calls.cancels.push(id)},
    closeRemote:async id=>{calls.closed.push(id)},
    pendingRemoteChallenge:async()=>null,
    respondRemoteChallenge:async()=>{},
    ...overrides}
  const types=await load('../src/types.ts')
  await types.link(()=>{throw new Error('unexpected import')});await types.evaluate()
  const workspace=await load('../src/stores/workspace.ts')
  await workspace.link(name=>{
    if(name==='../types')return types
    const values={vue,pinia,'../api':api,'../composables/useSessionGroups':{groupPath:g=>(g||'').split('/').map(x=>x.trim()).filter(Boolean).join('/')||'未分组'},'../localStore':LS}[name]
    assert.ok(values,name)
    return synthetic(values)
  })
  await workspace.evaluate()
  const pipelineModule=await load('../src/composables/useConnectPipeline.ts')
  await pipelineModule.link(name=>{
    if(name==='../types')return types
    if(name==='../composables/useSessionGroups')return synthetic({groupPath:g=>(g||'').split('/').map(x=>x.trim()).filter(Boolean).join('/')||'未分组'})
    if(name==='../stores/workspace')return workspace
    if(name==='../stores/preferences')return new SyntheticModule(['usePreferences'],function(){this.setExport('usePreferences',()=>({values:{desktopResolution:'session',desktopKeys:'fullscreen'}}))})
    const values={vue,'../api':api}[name]
    assert.ok(values,name)
    return synthetic(values)
  })
  await pipelineModule.evaluate()
  const store=workspace.namespace.useWorkspace(pinia.createPinia())
  const pipeline=pipelineModule.namespace.useConnectPipeline()
  return {store,pipeline,calls}
}
const payload=over=>({useSaved:false,method:'password',password:'',privateKey:'',passphrase:'',remember:true,fingerprint:'FP',...over})

test('connect intent opens a pending tab before any backend session exists',async()=>{
  const {store,pipeline,calls}=await setup()
  const tabID=pipeline.start({...profile})
  assert.equal(store.tabs.length,1);assert.equal(store.activeID,tabID)
  const session=store.remotes[0]
  assert.equal(session.pending,true);assert.equal(session.state,'starting');assert.equal(session.detail,'connect.stageIdentity')
  assert.equal(calls.requests.length,0)
  await flush()
  assert.equal(calls.requests.length,1)
  assert.equal(store.remotes[0].id,'backend-1');assert.equal(store.remotes[0].pending,undefined)
  assert.equal(store.remotes[0].state,'running');assert.equal(store.remotes[0].instance,1)
  assert.deepEqual([...store.tabs],['backend-1'])
})

test('probe failure lands in the tab as failed with the raw error',async()=>{
  const {store,pipeline,calls}=await setup({probeRemoteIdentity:async()=>{throw new Error('connection_refused: dial tcp 192.0.2.1:22')}})
  pipeline.start({...profile})
  await flush()
  const session=store.remotes[0]
  assert.equal(session.state,'failed');assert.equal(session.pending,true)
  assert.match(session.detail,/connection_refused/)
  assert.equal(calls.requests.length,0);assert.equal(store.tabs.length,1)
})

test('retry re-runs the pipeline in the same tab and swaps in the backend id',async()=>{
  let broken=true
  const {store,pipeline}=await setup({probeRemoteIdentity:async()=>{if(broken)throw new Error('connection_timeout: i/o timeout');return identity()}})
  pipeline.start({...profile})
  await flush()
  const tabID=store.remotes[0].id
  assert.equal(store.remotes[0].state,'failed')
  broken=false
  pipeline.retry(store.remotes[0])
  assert.equal(store.remotes[0].id,tabID);assert.equal(store.remotes[0].state,'starting')
  await flush()
  assert.deepEqual([...store.tabs],['backend-1']);assert.equal(store.remotes[0].state,'running')
})

test('unknown identity opens the decision modal instead of connecting',async()=>{
  const {store,pipeline,calls}=await setup({probeRemoteIdentity:async()=>identity({known:false})})
  const tabID=pipeline.start({...profile})
  await flush()
  assert.ok(pipeline.decision.value);assert.equal(pipeline.decision.value.tabID,tabID)
  assert.equal(store.remotes[0].detail,'connect.stageDecision')
  assert.equal(calls.requests.length,0)
  pipeline.decide(payload({password:'pw'}))
  assert.equal(pipeline.decision.value,null)
  await flush()
  assert.equal(calls.requests[0].credentials.password,'pw')
  assert.equal(calls.requests[0].credentials.fingerprint,'FP')
  assert.equal(calls.requests[0].useSavedCredential,false)
  assert.equal(store.remotes[0].state,'running')
})

test('changed identity forwards the picked decision and blocks by default',async()=>{
  const {pipeline,calls}=await setup({probeRemoteIdentity:async()=>identity({known:true,changed:true,previous:'OLD'})})
  pipeline.start({...profile})
  await flush()
  assert.ok(pipeline.decision.value)
  pipeline.decide(payload())
  await flush()
  assert.equal(calls.requests[0].identityDecision,undefined)
  const second=await setup({probeRemoteIdentity:async()=>identity({known:true,changed:true,previous:'OLD'})})
  second.pipeline.start({...profile})
  await flush()
  second.pipeline.decide(payload({identityDecision:'replace'}))
  await flush()
  assert.equal(second.calls.requests[0].identityDecision,'replace')
})

test('cancelling the decision aborts the pending tab and cancels the request',async()=>{
  const {store,pipeline,calls}=await setup({probeRemoteIdentity:async()=>identity({known:false})})
  const tabID=pipeline.start({...profile})
  await flush()
  pipeline.cancelDecision()
  assert.equal(pipeline.decision.value,null)
  assert.deepEqual(calls.cancels,[tabID])
  assert.equal(store.tabs.length,0);assert.equal(store.remotes.length,0);assert.equal(store.activeID,null)
  assert.equal(calls.closed.length,0)
})

test('abort during an in-flight connect closes the late backend session',async()=>{
  let finish
  const {store,pipeline,calls}=await setup({connectRemote:request=>{calls.requests.push(request);return new Promise(r=>finish=r)}})
  const tabID=pipeline.start({...profile})
  await flush()
  assert.equal(calls.requests.length,1)
  pipeline.abort(tabID)
  assert.equal(store.tabs.length,0)
  finish({id:'late',name:'server',protocol:'SSH',address:'192.0.2.1',profileID:'saved'})
  await flush()
  assert.deepEqual(calls.closed,['late'])
  assert.equal(store.remotes.length,0)
})

test('closing a pending tab through the store aborts without a backend close',async()=>{
  const {store,pipeline,calls}=await setup({probeRemoteIdentity:async()=>identity({known:false})})
  const tabID=pipeline.start({...profile})
  await flush()
  assert.equal(await store.close(tabID),true)
  assert.deepEqual(calls.cancels,[tabID])
  assert.equal(calls.closed.length,0);assert.equal(store.tabs.length,0)
})

test('reconnect of an exited session converts the tab without closing a backend session',async()=>{
  const {store,pipeline,calls}=await setup()
  pipeline.start({...profile})
  await flush()
  const remote=store.remotes[0]
  remote.state='exited';remote.detail='exit code 0'
  pipeline.retry(remote)
  assert.equal(remote.pending,true);assert.equal(remote.state,'starting')
  await flush()
  assert.deepEqual([...store.tabs],['backend-2'])
  assert.equal(store.remotes[0].state,'running')
  assert.equal(calls.closed.length,0)
})

test('missing saved credential opens the decision even with a known identity',async()=>{
  const {store,pipeline,calls}=await setup({getCredentialStatus:async()=>({available:false,method:'',scope:''})})
  pipeline.start({...profile})
  await flush()
  assert.ok(pipeline.decision.value)
  assert.equal(calls.requests.length,0)
  pipeline.decide(payload({useSaved:false,password:'pw'}))
  await flush()
  assert.equal(calls.requests[0].useSavedCredential,false)
  assert.equal(store.remotes[0].state,'running')
})

test('non-identity protocols skip the probe and connect directly',async()=>{
  const {store,pipeline,calls}=await setup({probeRemoteIdentity:async()=>{throw new Error('must not probe')}})
  pipeline.start({...profile,protocol:'VNC',port:5900})
  await flush()
  assert.equal(calls.requests.length,1)
  assert.equal(store.remotes[0].state,'running')
})

const wait=ms=>new Promise(r=>setTimeout(r,ms))
const prompt1={name:'OTP',instruction:'Enter the code from your authenticator',questions:[{text:'Verification code:',echo:false}]}
const session=over=>({id:'backend-1',name:'server',protocol:'SSH',address:'192.0.2.1',profileID:'saved',...over})

test('auto-connect sends interactive=false for the password method',async()=>{
  const {pipeline,calls}=await setup()
  pipeline.start({...profile})
  await flush()
  assert.equal(calls.requests[0].credentials.interactive,false)
})

test('interactive method sends the flag without secrets',async()=>{
  const {pipeline,calls}=await setup({probeRemoteIdentity:async()=>identity({known:false})})
  pipeline.start({...profile})
  await flush()
  pipeline.decide(payload({method:'interactive'}))
  await flush()
  assert.equal(calls.requests[0].credentials.interactive,true)
  assert.equal(calls.requests[0].credentials.password,'')
  assert.equal(calls.requests[0].credentials.privateKey,'')
})

test('a parked challenge opens the dialog and answering completes the connect',async()=>{
  let finish
  const {store,pipeline,calls}=await setup({
    connectRemote:request=>{calls.requests.push(request);return new Promise(r=>finish=r)},
    pendingRemoteChallenge:async()=>prompt1,
    respondRemoteChallenge:async(id,answers)=>{calls.answers.push({id,answers});finish(session())},
  })
  calls.answers=[]
  const tabID=pipeline.start({...profile})
  await wait(320)
  assert.ok(pipeline.challenge.value)
  assert.deepEqual(pipeline.challenge.value.prompt,prompt1)
  assert.equal(pipeline.challenge.value.tabID,tabID)
  await pipeline.answerChallenge(['123456'])
  await flush()
  assert.deepEqual(calls.answers,[{id:tabID,answers:['123456']}])
  assert.equal(pipeline.challenge.value,null)
  assert.equal(store.remotes[0].state,'running')
})

test('multi-round challenges surface each prompt in turn',async()=>{
  let finish,round=0
  const prompts=[prompt1,{name:'OTP',instruction:'',questions:[{text:'Token:',echo:false},{text:'PIN:',echo:true}]}]
  const {store,pipeline,calls}=await setup({
    connectRemote:request=>{calls.requests.push(request);return new Promise(r=>finish=r)},
    pendingRemoteChallenge:async()=>round<prompts.length?prompts[round]:null,
    respondRemoteChallenge:async(id,answers)=>{calls.answers.push(answers);round++;if(round===prompts.length)finish(session())},
  })
  calls.answers=[]
  pipeline.start({...profile})
  await wait(320)
  assert.deepEqual(pipeline.challenge.value.prompt,prompts[0])
  await pipeline.answerChallenge(['123456'])
  await wait(320)
  assert.deepEqual(pipeline.challenge.value.prompt,prompts[1])
  await pipeline.answerChallenge(['654321','42'])
  await flush()
  assert.deepEqual(calls.answers,[['123456'],['654321','42']])
  assert.equal(store.remotes[0].state,'running')
  assert.equal(pipeline.challenge.value,null)
})

test('cancelling the challenge aborts the request and closes a late session',async()=>{
  let finish
  const {store,pipeline,calls}=await setup({
    connectRemote:request=>{calls.requests.push(request);return new Promise(r=>finish=r)},
    pendingRemoteChallenge:async()=>prompt1,
  })
  const tabID=pipeline.start({...profile})
  await wait(320)
  assert.ok(pipeline.challenge.value)
  pipeline.cancelChallenge()
  assert.equal(pipeline.challenge.value,null)
  assert.deepEqual(calls.cancels,[tabID])
  assert.equal(store.tabs.length,0)
  finish(session({id:'late'}))
  await flush()
  assert.deepEqual(calls.closed,['late'])
})

test('closing the pending tab stops the challenge watcher and dialog',async()=>{
  const {store,pipeline}=await setup({
    connectRemote:()=>new Promise(()=>{}),
    pendingRemoteChallenge:async()=>prompt1,
  })
  const tabID=pipeline.start({...profile})
  await wait(320)
  assert.ok(pipeline.challenge.value)
  await store.close(tabID)
  await wait(320)
  assert.equal(pipeline.challenge.value,null)
  assert.equal(store.tabs.length,0)
})

test('non-SSH protocols never poll for challenges',async()=>{
  let polled=0
  const {store,pipeline}=await setup({pendingRemoteChallenge:async()=>{polled++;return null}})
  pipeline.start({...profile,protocol:'VNC',port:5900})
  await wait(320)
  assert.equal(polled,0)
  assert.equal(store.remotes[0].state,'running')
})