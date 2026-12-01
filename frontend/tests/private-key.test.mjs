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
const source=await readFile(new URL('../src/components/PrivateKeyField.vue',import.meta.url),'utf8')
const {descriptor}=parse(source)
const compiled=compileScript(descriptor,{id:'private-key-tests'})
const code=ts.transpileModule(compiled.content,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
async function setup(picker,initial='previous-key'){
 let dispose=()=>{}
 const events=[],props=vue.reactive({modelValue:initial,disabled:false})
 const modules={'vue':{...vue,onBeforeUnmount:fn=>{dispose=fn}},'naive-ui':{NButton:{},NInput:{},NAlert:{}},'../api':{choosePrivateKey:picker,isDesktop:true},'vue-i18n':i18n,'../i18n/errors':errors}
 const module=new SourceTextModule(code)
 await module.link(name=>{const exports=modules[name];assert.ok(exports);return new SyntheticModule(Object.keys(exports),function(){for(const [key,value] of Object.entries(exports))this.setExport(key,value)})})
 await module.evaluate()
 const form=module.namespace.default.setup(props,{expose(){},emit(event,value){events.push([event,value]);if(event==='update:modelValue')props.modelValue=value}})
 return {form,props,events,dispose:()=>dispose()}
}
test('cancelled private-key picker preserves the current credential',async()=>{
 const {form,props,events}=await setup(async()=>null)
 await form.choose()
 assert.equal(props.modelValue,'previous-key')
 assert.deepEqual(events,[['busy',true],['busy',false]])
})
test('selected encrypted key returns content without exposing it as the filename',async()=>{
 const {form,props}=await setup(async()=>({name:'id_ed25519',content:'fixture-only-key',encrypted:true}),'')
 await form.choose();await vue.nextTick()
 assert.equal(form.name.value,'id_ed25519');assert.equal(form.encrypted.value,true)
 assert.equal(props.modelValue,'fixture-only-key')
 form.changeSource();await vue.nextTick()
 assert.equal(props.modelValue,'');assert.equal(form.name.value,'')
})
test('closing a credential form discards a late native picker result',async()=>{
 let resolve
 const {form,props,dispose,events}=await setup(()=>new Promise(r=>resolve=r))
 const pending=form.choose();dispose();resolve({name:'late',content:'must-not-apply',encrypted:false});await pending
 assert.equal(props.modelValue,'previous-key');assert.ok(!events.some(([name])=>name==='update:modelValue'))
})
test('invalid file displays an error and unlocks the form without replacing the key',async()=>{
 const {form,props}=await setup(async()=>{throw new Error('请选择私钥，而非公钥')})
 await form.choose()
 assert.equal(props.modelValue,'previous-key');assert.match(form.error.value,/私钥/);assert.equal(form.loading.value,false)
})
