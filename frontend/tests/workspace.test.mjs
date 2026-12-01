const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { SourceTextModule,SyntheticModule } from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'
import * as pinia from 'pinia'

// Exercise the real store with a deterministic backend; no Shell starts here.
async function setup(overrides={}){
  let serial=0,failClose=false,failConnect=false
  const closed=[]
  const api={listGroups:async()=>[],saveGroups:async()=>{},deleteConnection:async ()=>'',
    openLocalTerminal:async options=>({id:`local-${++serial}`,name:options.shell,directory:options.directory}),
    connectRemote:async request=>{if(failConnect)throw new Error('connection refused');return{id:`instance-${++serial}`,name:request.profile.name,protocol:request.profile.protocol,address:request.profile.host,profileID:request.profile.id}},
    closeRemote:async id=>{if(failClose)throw new Error('backend unavailable');closed.push(id)},
    closeTerminal:async id=>{if(failClose)throw new Error('backend unavailable');closed.push(id)},
    saveConnection:async input=>({profile:{...input,id:'remote-1',updatedAt:'now'},credential:{available:false},warning:''}),
    listConnections:async()=>[],getAppInfo:async()=>({name:'fixture'}),listProtocols:async()=>[],...overrides
  }
  const source=await readFile(new URL('../src/stores/workspace.ts',import.meta.url),'utf8')
  const code=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
  const modules={'vue':vue,'pinia':pinia,'../api':api,'../types':{protocolDefaults:[],LOCAL_PROTOCOL:'Local',DISCONNECTED_BY_USER:'disconnected-by-user',UNGROUPED:'未分组',connectionAddress:p=>p.host+':'+p.port},'../composables/useSessionGroups':{groupPath:g=>(g||'').split('/').map(x=>x.trim()).filter(Boolean).join('/')||'未分组'},'../localStore':LS}
  const module=new SourceTextModule(code)
  await module.link(name=>{const exports=modules[name];assert.ok(exports,`unexpected import ${name}`);return new SyntheticModule(Object.keys(exports),function(){for(const [key,value] of Object.entries(exports))this.setExport(key,value)})})
  await module.evaluate()
  const store=module.namespace.useWorkspace(pinia.createPinia())
  return {store,closed,fail:()=>{failClose=true},failConnect:()=>{failConnect=true}}
}
const options={shell:'test-shell',directory:'/tmp',env:{},cols:80,rows:24}
const profile={id:'saved',name:'server',protocol:'SSH',host:'192.0.2.1',port:22,username:'test',domain:'',group:'test',updatedAt:''}

test('failed workspace loading retains the previous snapshot and can retry',async()=>{
 let broken=true
 const {store}=await setup({listConnections:async()=>{if(broken)throw Error('配置读取失败');return [{...profile}]}})
 store.info={name:'previous'};store.profiles=[{...profile,name:'previous'}];store.error='separate operation'
 await store.initialize();assert.equal(store.loading,false);assert.match(store.loadError,/读取失败/);assert.equal(store.info.name,'previous');assert.equal(store.profiles[0].name,'previous');assert.equal(store.error,'separate operation')
 broken=false;await store.initialize();assert.equal(store.loadError,'');assert.equal(store.info.name,'fixture');assert.equal(store.profiles[0].name,'server')
})

test('repeated reload clicks share one pending load',async()=>{
 let finish,calls=0
 const {store}=await setup({listConnections:()=>{calls++;return new Promise(r=>finish=r)}})
 const pending=store.initialize();await store.initialize();assert.equal(calls,1);assert.equal(store.loading,true)
 finish([]);await pending;assert.equal(store.loading,false)
})

test('late local startup is cleaned up after its dialog was disposed',async()=>{
 let finish,cancelled=false
 const {store,closed}=await setup({openLocalTerminal:()=>new Promise(r=>finish=r)})
 const pending=store.openLocal(options,undefined,undefined,()=>cancelled);cancelled=true
 finish({id:'late-local',name:'Shell'});await pending
 assert.deepEqual(closed,['late-local']);assert.equal(store.locals.length,0);assert.equal(store.tabs.length,0)
})

test('repeated restart requests do not create extra processes',async()=>{
 let finish,calls=0
 const {store,closed}=await setup({openLocalTerminal:()=>{calls++;if(calls===1)return Promise.resolve({id:'original',name:'Shell'});return new Promise(r=>finish=r)}})
 await store.openLocal(options)
 const pending=store.openLocal(options,'original');await store.openLocal(options,'original');assert.equal(calls,2)
 finish({id:'replacement',name:'Shell'});await pending
 assert.deepEqual([...store.tabs],['replacement']);assert.deepEqual(closed,['original'])
})

test('keyboard tab activation retains focus intent while ordinary activation restores session input',async()=>{
 const {store}=await setup();await store.openLocal(options);const id=store.activeID
 store.open(id,'tabs');assert.equal(store.focusTarget,'tabs')
 store.open(id);assert.equal(store.focusTarget,'session')
})

test('invalid recent-session storage cannot break workspace rendering',async()=>{
 const previous=globalThis.localStorage
 try{
  globalThis.localStorage={getItem:()=>'{"invalid":true}'}
  assert.equal((await setup()).store.recentIDs.length,0)
  globalThis.localStorage={getItem:()=>JSON.stringify(['saved',null,7,'saved','other'])}
  assert.deepEqual([...(await setup()).store.recentIDs],['saved','other'])
 }finally{globalThis.localStorage=previous}
})

test('configuration refresh preserves running sessions and removes stale profile selection',async()=>{
 const {store,closed}=await setup();store.profiles=[{...profile}];await store.connect({profile});const id=store.activeID
 await store.reloadProfiles();assert.equal(store.profiles.length,0);assert.equal(store.selectedID,null);assert.equal(store.activeID,id);assert.equal(store.remotes[0].profile.host,profile.host);assert.equal(closed.length,0);assert.equal(store.recentIDs.length,0)
})

test('local processes remain independent while switching tabs',async()=>{
 const {store,closed}=await setup();await store.openLocal(options);const first=store.activeID;await store.openLocal(options);const second=store.activeID
 store.open(first);assert.equal(store.locals.length,2);assert.equal(closed.length,0)
 await store.close(first);assert.equal(closed[0],first);assert.equal(store.activeLocal.id,second)
})
test('failed close retains the session and makes retry possible',async()=>{
 const {store,fail}=await setup();await store.openLocal(options);const id=store.activeID;fail()
 assert.equal(await store.close(id),false);assert.equal(store.activeID,id);assert.equal(store.locals.length,1);assert.match(store.error,/backend unavailable/);assert.equal(store.closing.length,0)
})
test('single click only highlights a connected host without interrupting the active tab',async()=>{
 const {store}=await setup();store.profiles=[{...profile}];await store.connect({profile});const id=store.activeID;await store.openLocal(options);const local=store.activeID
 store.selectProfile(profile.id)
 assert.equal(store.activeID,local);assert.equal(store.selectedID,profile.id);assert.deepEqual([...store.tabs],[id,local])
 store.open(id);assert.equal(store.activeID,id)
})
test('selecting an offline host shows home selection without adding tabs',async()=>{
 const {store}=await setup();store.profiles=[{...profile}];store.selectProfile(profile.id)
 assert.equal(store.activeID,null);assert.equal(store.selectedID,profile.id);assert.equal(store.tabs.length,0);assert.equal(store.active.id,profile.id)
})
test('saving properties retains tab focus and an independent running snapshot',async()=>{
 const {store}=await setup();await store.connect({profile});const id=store.activeID
 await store.save({...profile,name:'renamed'},{action:'replace',secret:{password:'fixture-secret'}})
 assert.equal(store.activeID,id);assert.equal(store.remotes[0].profile.name,'server');assert.ok(!JSON.stringify(store.$state).includes('fixture-secret'))
})
test('reconnect replaces the old tab in place and closes the previous backend',async()=>{
 const {store,closed}=await setup();await store.connect({profile});const old=store.activeID;await store.openLocal(options);const local=store.activeID
 store.transferCounts[old+':files']=1;store.remotes[0].state='failed';await store.connect({profile},()=>false,old)
 assert.equal(store.tabs.length,2);assert.equal(store.tabs[1],local);assert.equal(store.tabs[0],store.activeID);assert.notEqual(store.activeID,old);assert.deepEqual(closed,[old]);assert.equal(store.remotes.length,1)
 assert.equal(store.transferCount(old),0)
})
test('late reconnect does not resurrect a user-closed tab',async()=>{
 const {store,closed}=await setup();await store.connect({profile},()=>false,'already-closed')
 assert.equal(store.tabs.length,0);assert.equal(store.remotes.length,0);assert.equal(closed.length,1)
})
test('late success after cancellation is cleaned up',async()=>{
 const {store,closed}=await setup();await store.connect({profile},()=>true)
 assert.equal(store.tabs.length,0);assert.equal(store.remotes.length,0);assert.equal(closed.length,1)
})
test('explicit instances have distinct labels; disconnect preserves tab and output owner',async()=>{
 const {store}=await setup();await store.connect({profile});const first=store.activeID;await store.connect({profile});const second=store.activeID
 assert.notEqual(store.tabName(first),store.tabName(second));await store.disconnect(first)
 assert.equal(store.tabs.length,2);assert.equal(store.remotes[0].state,'exited');assert.equal(store.activeID,second)
})
test('deleting saved settings leaves active connections intact',async()=>{
 const {store}=await setup();store.profiles=[{...profile}];await store.connect({profile});const id=store.activeID
 await store.removeProfile(profile.id);assert.equal(store.profiles.length,0);assert.equal(store.activeRemote.id,id);assert.equal(store.activeRemote.profile.host,profile.host)
})
test('terminal and SFTP transfer counts combine for close protection',async()=>{
 const {store}=await setup();await store.connect({profile});const id=store.activeID
 store.transferCounts[id+':files']=3;store.transferCounts[id+':terminal']=1
 assert.equal(store.transferCount(id),4);await store.disconnect(id);assert.equal(store.transferCount(id),0)
})

test('local restart replaces its tab and retains other sessions',async()=>{
 const {store,closed}=await setup();await store.openLocal(options);const old=store.activeID;await store.connect({profile});const other=store.activeID
 await store.openLocal(options,old)
 assert.equal(store.tabs.length,2);assert.equal(store.tabs[1],other);assert.notEqual(store.tabs[0],old);assert.deepEqual(closed,[old]);assert.equal(store.locals.length,1)
})

test('local restart after target closes cleans up the late new process',async()=>{
 const {store,closed}=await setup();await store.openLocal(options,'removed')
 assert.equal(store.locals.length,0);assert.equal(store.tabs.length,0);assert.equal(closed.length,1)
})

test('duplicated remote sessions are adjacent and closing a copy preserves its source for every protocol',async()=>{
 for(const protocol of ['SSH','SFTP','RDP','VNC','Telnet']){
  const {store,closed}=await setup();store.profiles=[{...profile,protocol}]
  await store.connect({profile:{...profile,protocol}});const original=store.activeID
  await store.openLocal(options);const other=store.activeID
  const source=store.remotes.find(s=>s.id===original)
  await store.connect({profile:{...source.profile}},()=>false,undefined,original);const copy=store.activeID
  assert.deepEqual([...store.tabs],[original,copy,other]);assert.deepEqual(closed,[])
  assert.equal(store.profiles.length,1);assert.equal(source.state,'running')
  assert.equal(store.activeRemote.profile.host,source.profile.host)
  assert.notEqual(store.activeRemote.profile,source.profile)
  assert.notEqual(store.tabName(copy),store.tabName(original))
  await store.close(copy)
  assert.deepEqual(closed,[copy]);assert.equal(source.state,'running');assert.deepEqual([...store.tabs],[original,other])
 }
})

test('duplicated local terminals keep independent options and processes',async()=>{
 const {store,closed}=await setup()
 await store.openLocal({...options,env:{TERM_TEST:'one'}});const original=store.activeID
 await store.connect({profile});const other=store.activeID
 const source=store.locals[0]
 await store.openLocal(source.options,undefined,original);const copy=store.activeID
 assert.deepEqual([...store.tabs],[original,copy,other]);assert.deepEqual(closed,[])
 assert.deepEqual({...store.activeLocal.options.env},{TERM_TEST:'one'})
 assert.notEqual(store.activeLocal.options.env,source.options.env)
 store.activeLocal.options.env.TERM_TEST='changed'
 assert.equal(source.options.env.TERM_TEST,'one')
 assert.notEqual(store.tabName(copy),store.tabName(original))
 await store.close(copy);assert.deepEqual(closed,[copy]);assert.equal(store.locals[0].id,original)
})

test('a failed or cancelled copy leaves the source and tab order intact',async()=>{
 const {store,closed,failConnect}=await setup()
 await store.connect({profile});const original=store.activeID
 await store.openLocal(options);const other=store.activeID
 await store.connect({profile},()=>true,undefined,original)
 assert.deepEqual([...store.tabs],[original,other]);assert.equal(store.activeID,other)
 assert.equal(closed.length,1);assert.notEqual(closed[0],original)
 failConnect()
 await assert.rejects(store.connect({profile},()=>false,undefined,original),/connection refused/)
 assert.deepEqual([...store.tabs],[original,other]);assert.equal(store.remotes[0].state,'running')
})

test('a copy can finish after its original tab closes without replacing an unrelated tab',async()=>{
 const {store,closed}=await setup();await store.openLocal(options);const other=store.activeID
 await store.connect({profile},()=>false,undefined,'source-already-closed')
 assert.deepEqual([...store.tabs],[other,store.activeID]);assert.deepEqual(closed,[])
})

test('pending remote tabs close without backend calls and fall back the active tab',async()=>{
  const {store,closed}=await setup()
  await store.openLocal(options)
  const localID=store.activeID
  const tabID=store.beginConnect({...profile})
  assert.equal(store.activeID,tabID)
  assert.equal(store.remotes[0].pending,true)
  assert.equal(await store.close(tabID),true)
  assert.deepEqual(closed,[])
  assert.equal(store.activeID,localID)
  assert.equal(store.abortPending(localID),false)
})

test('connect swap keeps the tab slot and skips backend close for pending predecessors',async()=>{
  const {store,closed}=await setup()
  const tabID=store.beginConnect({...profile})
  await store.connect({requestID:tabID,profile:{...profile},credentials:{password:'',privateKey:'',passphrase:'',fingerprint:''},remember:true,cols:80,rows:24},()=>false,tabID)
  assert.deepEqual(closed,[])
  assert.deepEqual([...store.tabs],['instance-1'])
  assert.equal(store.remotes[0].pending,undefined)
  assert.equal(store.remotes[0].state,'running')
})

test('connect swap preserves the stable pane slot',async()=>{
  const {store}=await setup()
  const tabID=store.beginConnect({...profile})
  const slot=store.remotes[0].slot
  assert.equal(slot,tabID)
  await store.connect({requestID:tabID,profile:{...profile},credentials:{password:'',privateKey:'',passphrase:'',fingerprint:''},remember:true,cols:80,rows:24},()=>false,tabID)
  assert.equal(store.remotes[0].slot,slot)
  assert.notEqual(store.remotes[0].id,slot)
})
