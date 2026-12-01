const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import {parse,compileScript} from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import * as pinia from 'pinia'
const transpile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const synthetic=values=>new SyntheticModule(Object.keys(values),function(){for(const [k,v] of Object.entries(values))this.setExport(k,v)})
const prefsModule=new SourceTextModule(transpile(await readFile(new URL('../src/preferences.ts',import.meta.url),'utf8')))
await prefsModule.link(()=>{throw new Error('unexpected dependency')});await prefsModule.evaluate()
const prefs=prefsModule.namespace
const errorsModule=new SourceTextModule(transpile(await readFile(new URL('../src/i18n/errors.ts',import.meta.url),'utf8')))
await errorsModule.link(()=>{throw new Error('unexpected dependency')});await errorsModule.evaluate()
const errors=errorsModule.namespace
const i18n={useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})}
const storeCode=transpile(await readFile(new URL('../src/stores/preferences.ts',import.meta.url),'utf8'))
async function setup(api){
 const module=new SourceTextModule(storeCode)
 const modules={vue,pinia,'../preferences':prefs,'../api':api,'../localStore':LS}
 await module.link(name=>synthetic(modules[name]));await module.evaluate()
 return module.namespace.usePreferences(pinia.createPinia())
}
test('failed saves leave active settings untouched and allow retry',async()=>{
 let fail=true,calls=0
 const store=await setup({isDesktop:false,getPreferences:async()=>({revision:1,values:prefs.defaultPreferences()}),savePreferences:async(values,revision)=>{calls++;if(fail)throw new Error('disk full');return{values,revision:revision+1}}})
 await store.load();const before={...store.values}
 await assert.rejects(store.save({...before,fontSize:18}));assert.deepEqual({...store.values},before);assert.equal(store.revision,1);assert.equal(store.busy,false)
 fail=false;await store.save({...before,fontSize:18});assert.equal(store.values.fontSize,18);assert.equal(store.revision,2);assert.equal(calls,2)
})
test('desktop imports only supported legacy settings on the first revision',async()=>{
 const old=globalThis.localStorage;globalThis.localStorage={getItem:key=>({'xterm-deck.theme':'light','xterm-deck.right-paste':'true','password':'secret'})[key]}
 try{
  let snapshot={revision:0,values:prefs.defaultPreferences()},writes=0
  const store=await setup({isDesktop:true,getPreferences:async()=>snapshot,savePreferences:async(values,revision)=>{assert.equal(revision,0);writes++;return snapshot={values,revision:1}}})
  await store.load();assert.equal(store.values.theme,'light');assert.equal(store.values.rightClickPaste,true);assert.equal('password' in store.values,false)
  await store.load();assert.equal(writes,1)
 }finally{globalThis.localStorage=old}
})
test('concurrent first-run migration accepts the winner instead of overwriting it',async()=>{
 let reads=0
 const latest={revision:1,values:{...prefs.defaultPreferences(),fontSize:20}}
 const store=await setup({isDesktop:true,getPreferences:async()=>++reads===1?{revision:0,values:prefs.defaultPreferences()}:latest,savePreferences:async()=>{throw new Error('conflict')}})
 assert.equal(await store.load(),true);assert.equal(store.values.fontSize,20);assert.equal(store.revision,1)
})
test('invalid or unreadable settings do not enable saving or silently restore defaults',async()=>{
 let writes=0
 const store=await setup({isDesktop:false,getPreferences:async()=>({revision:4,values:{...prefs.defaultPreferences(),version:2}}),savePreferences:async()=>{writes++}})
 assert.equal(await store.load(),false);assert.equal(store.ready,false);await assert.rejects(store.save(prefs.defaultPreferences()));assert.equal(writes,0)
 assert.ok(prefs.preferenceError({...prefs.defaultPreferences(),fontSize:null}));assert.ok(prefs.preferenceError({...prefs.defaultPreferences(),lineHeight:NaN}));assert.ok(prefs.preferenceError({...prefs.defaultPreferences(),scrollback:999999}));assert.ok(prefs.preferenceError({...prefs.defaultPreferences(),copyOnSelect:'yes'}))
})
test('load and save serialize writes and preserve the caller revision',async()=>{
 let release,called=0,expected
 const store=await setup({isDesktop:false,getPreferences:async()=>({revision:7,values:prefs.defaultPreferences()}),savePreferences:(values,revision)=>{expected=revision;called++;return new Promise(resolve=>release=()=>resolve({values,revision:8}))}})
 await store.load();const pending=store.save({...store.values,theme:'light'},6)
 await assert.rejects(store.save(store.values));assert.equal(await store.load(),false);assert.equal(called,1);assert.equal(expected,6)
 release();await pending;assert.equal(store.values.theme,'light')
 store.values.theme='system';store.systemDark=false;assert.equal(store.dark,false);store.systemDark=true;assert.equal(store.dark,true)
})
const {descriptor}=parse(await readFile(new URL('../src/components/SettingsDialog.vue',import.meta.url),'utf8'))
const dialogCode=transpile(compileScript(descriptor,{id:'settings-test'}).content)
async function dialog(store){
 const module=new SourceTextModule(dialogCode),events=[]
 const modules={vue,'naive-ui':Object.fromEntries(['NAlert','NButton','NInputNumber','NModal','NSelect','NSwitch'].map(k=>[k,{}])),'../stores/preferences':{usePreferences:()=>store},'../preferences':prefs,'../api':{isDesktop:true},'vue-i18n':i18n,'../i18n/errors':errors}
 await module.link(name=>synthetic(modules[name]));await module.evaluate()
 const scope=vue.effectScope();const form=scope.run(()=>module.namespace.default.setup({},{expose(){},emit:e=>events.push(e)}))
 return {form,events,dispose:()=>scope.stop()}
}
test('restore defaults edits a draft; cancel guards dirty changes without applying them',async()=>{
 const store=vue.reactive({values:{...prefs.defaultPreferences(),fontSize:20},revision:3,ready:true,busy:false,save(){throw new Error('must not save')}})
 const {form,events,dispose}=await dialog(store)
 form.restore();assert.equal(form.draft.value.fontSize,13);assert.equal(store.values.fontSize,20)
 form.close();assert.equal(form.confirmAction.value,'close');assert.deepEqual(events,[])
 form.discard();assert.deepEqual(events,['close']);assert.equal(store.values.fontSize,20);dispose()
})
test('settings save conflict retains the draft until explicit reload',async()=>{
 let revision
 const store=vue.reactive({values:prefs.defaultPreferences(),revision:3,ready:true,busy:false,error:'',save:async(_values,r)=>{revision=r;throw new Error('设置已被其他窗口修改')},load:async()=>{store.values={...prefs.defaultPreferences(),fontSize:22};store.revision=4;return true}})
 const {form,events,dispose}=await dialog(store);form.draft.value.fontSize=18
 await form.save();assert.equal(revision,3);assert.equal(form.draft.value.fontSize,18);assert.equal(store.values.fontSize,13);assert.match(form.error.value,/其他窗口/);assert.deepEqual(events,[])
 form.requestReload();assert.equal(form.confirmAction.value,'reload');form.discard();await vue.nextTick();await vue.nextTick();assert.equal(form.draft.value.fontSize,22);assert.equal(form.baseRevision.value,4);dispose()
})

const terminalDescriptor=parse(await readFile(new URL('../src/components/LocalTerminalPane.vue',import.meta.url),'utf8')).descriptor
const terminalCode=transpile(compileScript(terminalDescriptor,{id:'terminal-settings-test'}).content)
async function terminalSetup(preferences=prefs.defaultPreferences()){
 let mount,dispose,instance,created=0
 const pasted=[],sizes=[],copied=[]
 class Terminal {
  constructor(options){this.options={...options};this.cols=80;this.rows=24;instance=this;created++}
  loadAddon(){}open(){}onData(){}onBinary(){}onSelectionChange(fn){this.selectionHandler=fn}attachCustomKeyEventHandler(){}focus(){}dispose(){}registerLinkProvider(){}onScroll(){}
  hasSelection(){return !!this.selection}getSelection(){return this.selection||''}
  paste(text){pasted.push(text)}resize(cols,rows){this.cols=cols;this.rows=rows}
 }
 globalThis.ResizeObserver=class{observe(){}disconnect(){}}
 globalThis.cancelAnimationFrame=()=>{}
 const previousWindow=globalThis.window,previousDocument=globalThis.document
 const previousNavigator=Object.getOwnPropertyDescriptor(globalThis,'navigator')
 Object.defineProperty(globalThis,'navigator',{configurable:true,value:{clipboard:{writeText:async text=>{copied.push(text)}}}})
 globalThis.window={addEventListener(){},removeEventListener(){}}
 globalThis.document={hidden:false,querySelector:()=>null}
 const api={readTerminal:()=>new Promise(()=>{}),resizeTerminal:async(_id,cols,rows)=>sizes.push([cols,rows]),closeTerminal:async()=>{}}
 const modules={vue:{...vue,onMounted:fn=>mount=fn,onBeforeUnmount:fn=>dispose=fn},'@xterm/xterm':{Terminal},'@xterm/addon-fit':{FitAddon:class{fit(){}}},'@xterm/addon-search':{SearchAddon:class{}},'naive-ui':{NButton:{},NInput:{},NDropdown:{},NModal:{}},'@xterm/xterm/css/xterm.css':{},'@wailsio/runtime':{Browser:{OpenURL:async()=>{}}},'../api':api,'./ZmodemTransfer.vue':{default:{}},'../ui/commands':{multilinePaste:text=>/[\r\n]/.test(text)},'../preferences':prefs,'vue-i18n':i18n,'../i18n/errors':errors,'../types':{DISCONNECTED_BY_USER:'disconnected-by-user'},'../stores/preferences':{usePreferences:()=>({values:{desktopKeys:'fullscreen',desktopResolution:'session'}})}}
 const module=new SourceTextModule(terminalCode);await module.link(name=>{assert.ok(modules[name],name);return synthetic(modules[name])});await module.evaluate()
 const props=vue.reactive({session:{id:'test',name:'test',state:'running'},active:true,dark:true,preferences})
 const scope=vue.effectScope();const form=scope.run(()=>module.namespace.default.setup(props,{expose(){},emit(){}}))
 form.element.value={clientWidth:800,clientHeight:600,addEventListener(){},removeEventListener(){},setPointerCapture(){},querySelector:()=>null,getBoundingClientRect:()=>({left:0,top:0,width:800,height:600})};mount()
 return {form,props,instance,pasted,sizes,copied,created:()=>created,dispose:()=>{dispose();scope.stop();globalThis.window=previousWindow;globalThis.document=previousDocument;if(previousNavigator)Object.defineProperty(globalThis,'navigator',previousNavigator);else delete globalThis.navigator}}
}
test('saving appearance updates the same terminal and preserves its scrollback limit',async()=>{
 const {props,instance,created,form,dispose}=await terminalSetup({...prefs.defaultPreferences(),fontSize:16,scrollback:8000})
 assert.equal(instance.options.fontSize,16);assert.equal(instance.options.scrollback,8000)
 await form.perform('zoom-in');assert.equal(instance.options.fontSize,17)
 props.preferences={...props.preferences,fontSize:19,scrollback:12000,cursorStyle:'bar',cursorBlink:false,lineHeight:1.5};await vue.nextTick()
 assert.equal(created(),1);assert.equal(instance.options.fontSize,20);assert.equal(instance.options.scrollback,8000);assert.equal(instance.options.cursorStyle,'bar');assert.equal(instance.options.lineHeight,1.5)
 await form.perform('zoom-reset');assert.equal(instance.options.fontSize,19)
 dispose()
 const next=await terminalSetup({...prefs.defaultPreferences(),scrollback:12000});assert.equal(next.instance.options.scrollback,12000);next.dispose()
})
test('ctrl+wheel zooms the terminal font while plain wheel stays untouched',async()=>{
 const {instance,form,dispose}=await terminalSetup({...prefs.defaultPreferences(),fontSize:16})
 let prevented=0
 form.wheelZoom({ctrlKey:true,deltaY:-100,preventDefault(){prevented++}})
 assert.equal(instance.options.fontSize,17);assert.equal(prevented,1)
 form.wheelZoom({ctrlKey:true,deltaY:120,preventDefault(){prevented++}})
 assert.equal(instance.options.fontSize,16);assert.equal(prevented,2)
 form.wheelZoom({ctrlKey:false,deltaY:-100,preventDefault(){prevented++}})
 assert.equal(instance.options.fontSize,16);assert.equal(prevented,2)
 dispose()
})
test('copy on select writes the selection only while enabled',async()=>{
 const {props,instance,copied,dispose}=await terminalSetup({...prefs.defaultPreferences(),copyOnSelect:true})
 instance.selection='selected text';instance.selectionHandler();await vue.nextTick()
 assert.deepEqual(copied,['selected text'])
 props.preferences={...props.preferences,copyOnSelect:false};await vue.nextTick()
 instance.selection='ignored';instance.selectionHandler();await vue.nextTick()
 assert.deepEqual(copied,['selected text'])
 props.preferences={...props.preferences,copyOnSelect:true};await vue.nextTick()
 instance.selection='';instance.selectionHandler();await vue.nextTick()
 assert.deepEqual(copied,['selected text'])
 dispose()
})
test('turning off paste confirmation never sends an already pending paste',async()=>{
 const {props,form,pasted,dispose}=await terminalSetup()
 form.reviewPaste('echo one\necho two\n');assert.equal(form.pasteOpen.value,true);assert.deepEqual(pasted,[])
 props.preferences={...props.preferences,confirmMultilinePaste:false};await vue.nextTick();assert.deepEqual(pasted,[])
 form.cancelPaste();form.reviewPaste('echo allowed\n');assert.deepEqual(pasted,['echo allowed\n'])
 props.active=false;await vue.nextTick();form.reviewPaste('echo hidden\n');assert.equal(pasted.length,1);dispose()
})

test('per-session terminal overrides win over global and undefined inherits',()=>{
  const g={...prefs.defaultPreferences(),fontSize:13,scrollback:5000,cursorBlink:true}
  const e=prefs.effectiveTerminalSettings(g,{fontSize:16,cursorBlink:false})
  assert.equal(e.fontSize,16);assert.equal(e.cursorBlink,false);assert.equal(e.scrollback,5000)
  assert.deepEqual(prefs.effectiveTerminalSettings(g,undefined),g)
  assert.deepEqual(prefs.effectiveTerminalSettings(g,{}),g)
})
