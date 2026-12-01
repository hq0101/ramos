import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import {parse,compileScript} from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'

const compile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const types=new SourceTextModule(compile(await readFile(new URL('../src/types.ts',import.meta.url),'utf8')))
await types.link(()=>{throw new Error('unexpected import')});await types.evaluate()
const errorsModule=new SourceTextModule(compile(await readFile(new URL('../src/i18n/errors.ts',import.meta.url),'utf8')))
await errorsModule.link(()=>{throw new Error('unexpected import')});await errorsModule.evaluate()
const {descriptor}=parse(await readFile(new URL('../src/components/LocalTerminalPane.vue',import.meta.url),'utf8'))
const paneCode=compile(compileScript(descriptor,{id:'terminal-pane-test'}).content)
const flush=()=>new Promise(r=>setImmediate(r))
globalThis.document={hidden:false,querySelector:()=>null}
globalThis.window={addEventListener(){},removeEventListener(){}}
globalThis.ResizeObserver=class{observe(){}disconnect(){}}
globalThis.requestAnimationFrame=fn=>0
globalThis.cancelAnimationFrame=()=>{}

async function setup(session){
  const calls={read:0,write:[],resize:0,closed:[]}
  const events=[]
  const api={isDesktop:true,
    readTerminal:()=>{calls.read++;return new Promise(()=>{})},
    writeTerminal:async(id,data)=>{calls.write.push(id)},
    resizeTerminal:async()=>{calls.resize++},
    closeTerminal:async id=>{calls.closed.push(id)}}
  const modules={vue,'@xterm/xterm':{Terminal:class{}},'@xterm/xterm/css/xterm.css':{},'@xterm/addon-fit':{FitAddon:class{}},'@xterm/addon-search':{SearchAddon:class{}},
    'naive-ui':{NButton:{},NInput:{},NDropdown:{},NModal:{}},'@wailsio/runtime':{Browser:{OpenURL:async()=>{}}},
    '../api':api,'vue-i18n':{useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})},
    '../i18n/errors':errorsModule.namespace,'../ui/commands':{multilinePaste:()=>false},
    '../preferences':{defaultPreferences:()=>({fontSize:13,scrollback:1000}),terminalAppearance:()=>({}),terminalFontSize:()=>13,effectiveTerminalSettings:g=>g}}
  const module=new SourceTextModule(paneCode)
  await module.link(name=>{
    if(name==='../types')return types
    const values=modules[name]||(name.endsWith('.vue')?{default:{}}:null)
    assert.ok(values,name)
    return new SyntheticModule(Object.keys(values),function(){for(const [key,value] of Object.entries(values))this.setExport(key,value)})
  })
  await module.evaluate()
  const props=vue.reactive({session,dark:true,active:true,focusOnActivate:false})
  const bindings=module.namespace.default.setup(props,{expose(){},emit(...args){events.push(args)}})
  return {bindings,calls,events,props}
}
const remoteSession=over=>vue.reactive({id:'pending-1',name:'server',protocol:'SSH',address:'192.0.2.1:22',profileID:'saved',profile:{id:'saved'},state:'starting',detail:'connect.stageIdentity',pending:true,slot:'slot-1',directory:'',...over})

test('pending remote terminal accepts no input and starts no polling',async()=>{
  const {bindings,calls}=await setup(remoteSession())
  assert.equal(bindings.ready.value,false)
  assert.equal(bindings.writable.value,false)
  bindings.input(new Uint8Array([97,98]))
  await flush()
  assert.equal(calls.write.length,0)
  await bindings.pump(999)
  assert.equal(calls.read,0)
})

test('running remote terminal writes to the current backend id and rebinds after swap',async()=>{
  const session=remoteSession()
  const {bindings,calls}=await setup(session)
  session.state='running';session.pending=false;session.detail=''
  await vue.nextTick();await flush()
  assert.equal(bindings.ready.value,true)
  assert.equal(bindings.writable.value,true)
  bindings.input(new Uint8Array([97]))
  await flush()
  assert.deepEqual(calls.write,['pending-1'])
  session.id='backend-1'
  await vue.nextTick();await flush()
  bindings.input(new Uint8Array([98]))
  await flush()
  assert.deepEqual(calls.write,['pending-1','backend-1'])
})

test('local terminals are live from starting state',async()=>{
  const {bindings}=await setup(vue.reactive({id:'local-1',name:'Shell',state:'starting',detail:'',directory:'/tmp',options:{shell:'sh'}}))
  assert.equal(bindings.ready.value,true)
  assert.equal(bindings.writable.value,true)
})

test('user disconnect finishes the pane and blocks further input',async()=>{
  const session=remoteSession({state:'running',pending:false,detail:''})
  const {bindings,calls}=await setup(session)
  await vue.nextTick()
  session.detail='disconnected-by-user'
  await vue.nextTick();await flush()
  assert.equal(bindings.finished.value,true)
  assert.equal(bindings.writable.value,false)
  bindings.input(new Uint8Array([99]))
  await flush()
  assert.equal(calls.write.length,0)
})