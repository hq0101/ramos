const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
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
const i18n={useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})}
const {descriptor}=parse(await readFile(new URL('../src/components/SessionEditor.vue',import.meta.url),'utf8'))
const editorCode=compile(compileScript(descriptor,{id:'protocol-editor'}).content)
const profile={id:'saved',name:'server',protocol:'SSH',host:'example.test',port:22,username:'user',domain:'',group:'test'}
async function setup(initial={...profile}){
 const saved=[],events=[]
 const store={profiles:[],save:async p=>{saved.push(p);return{profile:p,warning:'',credential:{available:false}}}}
 const modules={vue,'naive-ui':{NAlert:{},NButton:{},NInput:{},NInputNumber:{},NModal:{},NSelect:{}},'../stores/workspace':{useWorkspace:()=>store},'../api':{isDesktop:false},'vue-i18n':i18n,'../i18n/errors':errorsModule.namespace,'../preferences':{fontOptions:[],defaultPreferences:()=>({fontSize:13,scrollback:5000,lineHeight:1.35,fontFamily:'consolas',cursorStyle:'block',cursorBlink:true}),effectiveTerminalSettings:g=>g,terminalAppearance:()=>({}),terminalFontSize:()=>13},'../stores/preferences':{usePreferences:()=>({values:{fontSize:13,scrollback:5000,lineHeight:1.35}})},'../localStore':LS}
 const module=new SourceTextModule(editorCode)
 await module.link(name=>{
  if(name==='../types')return types
  const values=modules[name]||(name.endsWith('.vue')?{default:{}}:null)
  assert.ok(values,name)
  return new SyntheticModule(Object.keys(values),function(){for(const [key,value]of Object.entries(values))this.setExport(key,value)})
 })
 await module.evaluate()
 const form=module.namespace.default.setup({initial},{expose(){},emit(...args){events.push(args)}})
 return{form,saved,events}
}

test('serial saves device settings without a network endpoint or credentials',async()=>{
 const {form,saved}=await setup({...profile,id:'',name:''})
 form.change('Serial');form.form.serial.device='COM7';form.form.serial.baudRate=9600
 await form.save()
 assert.equal(saved.length,1);assert.equal(saved[0].host,'COM7');assert.equal(saved[0].port,0)
 assert.equal(saved[0].username,'');assert.equal(saved[0].serial.baudRate,9600)
 assert.equal(saved[0].name,'COM7');assert.deepEqual(saved[0].tunnels,[])
})

test('TLS mode changes only its default port, retaining a deliberate custom port',async()=>{
 const {form}=await setup({...profile,protocol:'FTPS',port:21,ftpsMode:'explicit'})
 form.changeTLS('implicit');assert.equal(form.form.port,990)
 form.changeTLS('explicit');assert.equal(form.form.port,21)
 form.form.port=2121;form.changeTLS('implicit');assert.equal(form.form.port,2121)
})

test('editing nested settings leaves the saved profile and active snapshot untouched',async()=>{
 const initial={...profile,tunnels:[{id:'one',kind:'local',name:'web',bindHost:'127.0.0.1',bindPort:8080,targetHost:'localhost',targetPort:80}]}
 const {form}=await setup(initial)
 form.form.tunnels[0].targetPort=443
 assert.equal(initial.tunnels[0].targetPort,80)
 form.close();assert.equal(form.discard.value,true)
})

test('dirty close asks for confirmation; dismiss keeps editing, confirm closes',async()=>{
 const {form,events}=await setup({...profile,id:'',name:''})
 form.close();assert.deepEqual(events,[['close']])
 form.form.host='changed.example'
 form.close();assert.equal(form.discard.value,true);assert.equal(events.length,1)
 form.dismissDiscard();assert.equal(form.discard.value,false);assert.equal(events.length,1)
 form.close();assert.equal(form.discard.value,true)
 form.confirmDiscard();assert.equal(form.discard.value,false);assert.deepEqual(events,[['close'],['close']])
})

test('changing protocol discards incompatible jump and tunnel settings when saving',async()=>{
 const {form,saved}=await setup({...profile,jumpProfileID:'jump',tunnels:[{id:'one',kind:'dynamic',bindHost:'127.0.0.1',bindPort:1080}]})
 form.section.value='network';form.change('FTP');await form.save()
 assert.equal(form.section.value,'connection');assert.equal(saved[0].jumpProfileID,'')
 assert.deepEqual(saved[0].tunnels,[]);assert.equal(saved[0].port,21)
 assert.equal(saved[0].ftpsMode,'')
})

test('editor first screen merges naming into connection; organize section removed',async()=>{
  const {form}=await setup({...profile,id:'',name:''})
  const ids=form.sections.value.map(s=>s.id)
  assert.equal(ids[0],'connection')
  assert.ok(!ids.includes('organize'))
  assert.ok(ids.includes('authentication'))
})

test('save carries note and terminal overrides; empty term omitted',async()=>{
  const {form,saved}=await setup({...profile,id:'',name:''})
  form.form.note='  owner: ops  '
  form.setTerm('fontSize',16)
  form.setTerm('cursorBlink',false)
  await form.save()
  assert.equal(saved[0].note,'owner: ops')
  assert.deepEqual(saved[0].term,{fontSize:16,cursorBlink:false})
  const second=await setup({...profile,id:'',name:''})
  await second.form.save()
  assert.equal(second.saved[0].term,undefined)
  assert.equal(second.saved[0].note,'')
})
