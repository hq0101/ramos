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
const {descriptor}=parse(await readFile(new URL('../src/components/DiagnosticsDialog.vue',import.meta.url),'utf8'))
const code=ts.transpileModule(compileScript(descriptor,{id:'diagnostics-tests'}).content,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
async function setup(getDiagnostics,exportDiagnostics=async()=>'',isDesktop=true){
 let dispose=()=>{},mount=()=>{}
 const modules={vue:{...vue,onMounted:fn=>mount=fn,onBeforeUnmount:fn=>dispose=fn},'naive-ui':{NAlert:{},NButton:{},NModal:{}},'../api':{getDiagnostics,exportDiagnostics,isDesktop},'vue-i18n':i18n,'../i18n/errors':errors}
 const module=new SourceTextModule(code)
 await module.link(name=>{const values=modules[name];assert.ok(values);return new SyntheticModule(Object.keys(values),function(){for(const [k,v] of Object.entries(values))this.setExport(k,v)})})
 await module.evaluate()
 const form=module.namespace.default.setup({},{expose(){},emit(){}})
 return {form,dispose:()=>dispose(),mount:()=>mount()}
}
test('diagnostic refresh ignores late results after closing the dialog',async()=>{
 let resolve,calls=0
 const {form,dispose}=await setup(()=>{calls++;return new Promise(r=>resolve=r)})
 const pending=form.refresh();await form.refresh();assert.equal(calls,1)
 dispose();resolve({journal:{events:[]}});await pending
 assert.equal(form.report.value,undefined)
})
test('failed refresh preserves the last snapshot and never displays raw errors',async()=>{
 let fail=false
 const snapshot={journal:{events:[{sequence:1,result:'failed'},{sequence:2,result:'success'}]}}
 const {form}=await setup(async()=>{if(fail)throw new Error('sensitive raw server error');return snapshot})
 await form.refresh();assert.equal(form.events.value[0].sequence,2)
 form.onlyProblems.value=true;assert.deepEqual(form.events.value.map(e=>e.sequence),[1])
 fail=true;await form.refresh();assert.ok(form.report.value);assert.equal(form.error.value,'diagnostics.loadFailed');assert.doesNotMatch(form.error.value,/sensitive/);assert.equal(form.loading.value,false)
})
test('cancelled diagnostic export is silent and closing discards late success',async()=>{
 const {form}=await setup(async()=>({}),async()=>'')
 await form.save();assert.equal(form.notice.value,'');assert.equal(form.exporting.value,false)
 let resolve
 const next=await setup(async()=>({}),()=>new Promise(r=>resolve=r))
 const pending=next.form.save();next.dispose();resolve('late.json');await pending
 assert.equal(next.form.notice.value,'')
})
test('browser preview never calls desktop diagnostics on mount',async()=>{
 let calls=0
 const {mount}=await setup(async()=>{calls++},undefined,false)
 mount();assert.equal(calls,0)
})
