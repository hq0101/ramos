const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import {parse,compileScript} from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
const errorsModule=new SourceTextModule(ts.transpileModule(await readFile(new URL('../src/i18n/errors.ts',import.meta.url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText)
await errorsModule.link(()=>{throw new Error('unexpected dependency')});await errorsModule.evaluate()
const errors=errorsModule.namespace
const i18n={useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})}

async function component(file,modules,props={}){
 let mount=()=>{},dispose=()=>{}
 const events=[]
 const {descriptor}=parse(await readFile(new URL('../src/components/'+file,import.meta.url),'utf8'))
 const code=ts.transpileModule(compileScript(descriptor,{id:file}).content,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
 const module=new SourceTextModule(code)
 const deps={vue:{...vue,onMounted:f=>mount=f,onBeforeUnmount:f=>dispose=f},...modules,'../localStore':LS}
 await module.link(name=>{const values=deps[name];assert.ok(values,'unexpected dependency '+name);return new SyntheticModule(Object.keys(values),function(){for(const [k,v]of Object.entries(values))this.setExport(k,v)})})
 await module.evaluate()
 const scope=vue.effectScope(),state=vue.reactive(props)
 const form=scope.run(()=>module.namespace.default.setup(state,{expose(){},emit:(...e)=>events.push(e)}))
 return{form,props:state,events,mount:()=>mount(),dispose:()=>{dispose();scope.stop()}}
}
function globals(t,values){
 const restore=[]
 for(const [key,value]of Object.entries(values)){
  const previous=Object.getOwnPropertyDescriptor(globalThis,key)
  Object.defineProperty(globalThis,key,{configurable:true,writable:true,value})
  restore.push(()=>{if(previous)Object.defineProperty(globalThis,key,previous);else delete globalThis[key]})
 }
 return()=>restore.forEach(f=>f())
}
async function localDialog(t,{shells=async()=>[{id:'shell',name:'Shell'}],open=async()=>{},saved='{}'}={}){
 const restore=globals(t,{localStorage:{getItem:()=>saved,setItem(){}}})
 const c=await component('LocalTerminalDialog.vue',{
  'naive-ui':Object.fromEntries(['NAlert','NButton','NInput','NModal','NSelect','NSwitch'].map(k=>[k,{}])),
  '@wailsio/runtime':{Browser:{OpenURL:async()=>{}}},
  '../api':{isDesktop:true,listLocalShells:shells},'../stores/workspace':{useWorkspace:()=>({openLocal:open})},'vue-i18n':i18n,'../i18n/errors':errors
 });t.after(()=>{c.dispose();restore()});return c
}

test('local terminal repeated Enter opens one process and preserves errors for retry',async t=>{
 let finish,calls=0
 const c=await localDialog(t,{open:()=>{calls++;return new Promise((resolve,reject)=>finish=reject)}})
 await c.mount();c.form.directory.value='/work';c.form.environment.value='TASK=value'
 const pending=c.form.start();await c.form.start();assert.equal(calls,1)
 finish(Error('启动失败'));await pending
 assert.equal(c.form.starting.value,false);assert.equal(c.form.directory.value,'/work');assert.equal(c.form.environment.value,'TASK=value');assert.match(c.form.error.value,/启动失败/);assert.equal(c.events.length,0)
})
test('local shell enumeration can retry and ignores malformed saved preferences',async t=>{
 let broken=true
 const c=await localDialog(t,{saved:'null',shells:async()=>{if(broken)throw Error('暂时不可用');return [{id:'shell',name:'Shell'}]}})
 await c.mount();assert.equal(c.form.loading.value,false);assert.match(c.form.error.value,/不可用/)
 broken=false;await c.form.loadShells();assert.equal(c.form.shell.value,'shell');assert.equal(c.form.error.value,'');assert.equal(c.form.directory.value,'')
})
test('closing local dialog ignores late enumeration',async t=>{
 let finish
 const c=await localDialog(t,{shells:()=>new Promise(r=>finish=r)})
 const pending=c.mount();c.dispose();finish([{id:'late'}]);await pending;assert.equal(c.form.shells.value.length,0)
})

async function terminal(t,{clipboard=async()=>'',modal=false,focusOnActivate=true}={}){
 let instance
 let lineText='see https://example.com/x now'
 const opened=[]
 const listeners=new Map(),document={hidden:false,querySelector:()=>modal?{}:null}
 const restore=globals(t,{document,window:{addEventListener:(k,f)=>listeners.set(k,f),removeEventListener:k=>listeners.delete(k)},navigator:{clipboard:{readText:clipboard}},ResizeObserver:class{observe(){}disconnect(){}},requestAnimationFrame:()=>0,cancelAnimationFrame:()=>{}})
 class Terminal{
  constructor(options){this.options=options;this.cols=80;this.rows=24;this.focuses=0;this.pastes=[];instance=this}
  loadAddon(){}open(){}onData(){}onBinary(){}onSelectionChange(){}attachCustomKeyEventHandler(){}registerLinkProvider(p){this.linkProvider=p}onScroll(){}
  focus(){this.focuses++}paste(text){this.pastes.push(text)}dispose(){}resize(c,r){this.cols=c;this.rows=r}
  get buffer(){return{active:{getLine:()=>({translateToString:()=>lineText}),viewportY:0,baseY:0}}}
 }
 const c=await component('LocalTerminalPane.vue',{
  '@xterm/xterm':{Terminal},'@xterm/addon-fit':{FitAddon:class{fit(){}}},'@xterm/addon-search':{SearchAddon:class{}},'@xterm/xterm/css/xterm.css':{},
  'naive-ui':Object.fromEntries(['NButton','NInput','NDropdown','NModal'].map(k=>[k,{}])),
  '@wailsio/runtime':{Browser:{OpenURL:async u=>{opened.push(u)}}},
  '../stores/preferences':{usePreferences:()=>({values:{desktopKeys:'fullscreen',desktopResolution:'session'}})},
  '../api':{isDesktop:true,readTerminal:()=>new Promise(()=>{}),resizeTerminal:async()=>{},closeTerminal:async()=>{}},'./ZmodemTransfer.vue':{default:{}},
  '../ui/commands':{multilinePaste:s=>/[\r\n]/.test(s)},'../preferences':{defaultPreferences:()=>({fontSize:14,scrollback:1000,confirmMultilinePaste:true,urlLinks:true}),terminalAppearance:()=>({fontSize:14}),terminalFontSize:()=>14,effectiveTerminalSettings:g=>g},
  'vue-i18n':i18n,'../i18n/errors':errors,'../types':{DISCONNECTED_BY_USER:'disconnected-by-user'}
 },{session:{id:'terminal',name:'Shell',state:'running',detail:''},active:true,dark:true,focusOnActivate})
 c.form.element.value={clientWidth:500,clientHeight:300,addEventListener(){},removeEventListener(){},setPointerCapture(){},querySelector:()=>null,getBoundingClientRect:()=>({left:0,top:0,width:500,height:300})};c.mount();t.after(()=>{c.dispose();restore()})
 return{...c,instance,listeners,opened,setModal:v=>modal=v,setLineText:v=>{lineText=v}}
}
test('terminal keyboard tab selection and open dialogs do not steal focus',async t=>{
 const c=await terminal(t,{focusOnActivate:false});assert.equal(c.instance.focuses,0)
 c.props.active=false;await vue.nextTick();c.props.active=true;await vue.nextTick();await vue.nextTick();assert.equal(c.instance.focuses,0)
 c.props.focusOnActivate=true;c.props.active=false;await vue.nextTick();c.setModal(true);c.props.active=true;await vue.nextTick();await vue.nextTick();assert.equal(c.instance.focuses,0)
 c.setModal(false);c.props.active=false;await vue.nextTick();c.props.active=true;await vue.nextTick();await vue.nextTick();assert.equal(c.instance.focuses,1)
})
test('late clipboard text is discarded even after returning to the original terminal',async t=>{
 let finish
 const c=await terminal(t,{clipboard:()=>new Promise(r=>finish=r)})
 const pending=c.form.perform('paste');c.props.active=false;c.props.active=true;finish('must-not-run');await pending
 assert.deepEqual(c.instance.pastes,[])
})
test('clipboard completion cannot paste behind a dialog or after window blur',async t=>{
 let finish
 const c=await terminal(t,{clipboard:()=>new Promise(r=>finish=r)})
 let pending=c.form.perform('paste');c.setModal(true);finish('dialog');await pending
 c.setModal(false);pending=c.form.perform('paste');c.listeners.get('blur')();finish('background');await pending
 assert.deepEqual(c.instance.pastes,[])
})
test('normal clipboard paste still works and input-method composition does not zoom',async t=>{
 const c=await terminal(t,{clipboard:async()=>'safe text'})
 await c.form.perform('paste');assert.deepEqual(c.instance.pastes,['safe text'])
 let intercepted=false;c.form.searchKeys({isComposing:true,ctrlKey:true,code:'Equal',preventDefault:()=>intercepted=true,stopImmediatePropagation(){}})
 assert.equal(intercepted,false)
})
test('url link provider scans ranges and opens the system browser',async t=>{
 const c=await terminal(t)
 const links=await new Promise(res=>c.instance.linkProvider.provideLinks(0,res))
 assert.equal(links.length,1)
 assert.equal(links[0].text,'https://example.com/x')
 assert.deepEqual(links[0].range,{start:{x:5,y:0},end:{x:25,y:0}})
 links[0].activate()
 await new Promise(r=>setImmediate(r))
 assert.deepEqual(c.opened,['https://example.com/x'])
 c.setLineText('url https://example.com/y). end')
 const l2=await new Promise(res=>c.instance.linkProvider.provideLinks(0,res))
 assert.equal(l2[0].text,'https://example.com/y')
 c.setLineText('no links here')
 const l3=await new Promise(res=>c.instance.linkProvider.provideLinks(0,res))
 assert.equal(l3,undefined)
})
