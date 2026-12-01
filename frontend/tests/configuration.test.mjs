import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import {parse,compileScript} from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
const compile=s=>ts.transpileModule(s,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const configuration=new SourceTextModule(compile(await readFile(new URL('../src/configuration.ts',import.meta.url),'utf8')))
await configuration.link(()=>{throw Error('unexpected import')});await configuration.evaluate()
const helpers=configuration.namespace
const errorsModule=new SourceTextModule(compile(await readFile(new URL('../src/i18n/errors.ts',import.meta.url),'utf8')))
await errorsModule.link(()=>{throw Error('unexpected import')});await errorsModule.evaluate()
const errors=errorsModule.namespace
const i18n={useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})}
const rows=[{id:'new',name:'New',conflict:'',profile:{name:'New',protocol:'SSH',host:'a',port:22,username:'user',group:'g'}},{id:'old',name:'Old',conflict:'相同标识',canReplace:true,profile:{name:'Old',protocol:'SSH',host:'b',port:22,username:'user',group:'g'}}]
const preview={token:'one',kind:'import',filename:'test.json',rows,hasPreferences:true,currentCount:3,credentialCount:0}
const {descriptor}=parse(await readFile(new URL('../src/components/ConfigurationDialog.vue',import.meta.url),'utf8'))
const code=compile(compileScript(descriptor,{id:'configuration-test'}).content)
async function setup(overrides={}){
 let mount,dispose;const calls=[],events=[]
 const api={isDesktop:true,listConfigurationBackups:async()=>[],previewConfigurationImport:async()=>structuredClone(preview),previewConfigurationRestore:async()=>({...structuredClone(preview),kind:'restore'}),discardConfigurationPreview:async token=>calls.push(['discard',token]),applyConfigurationPreview:async(...args)=>{calls.push(['apply',...args]);return{counts:{added:1,replaced:0,skipped:1},backup:{id:'before.db'},restored:false}},...overrides}
 const modules={vue:{...vue,onMounted:f=>mount=f,onBeforeUnmount:f=>dispose=f},'naive-ui':Object.fromEntries(['NAlert','NButton','NCheckbox','NInput','NModal'].map(k=>[k,{}])),'../api':api,'./ProtocolIcon.vue':{default:{}},'vue-i18n':i18n,'../i18n/errors':errors}
 const module=new SourceTextModule(code)
 await module.link(name=>{if(name==='../configuration')return configuration;const values=modules[name];assert.ok(values,name);return new SyntheticModule(Object.keys(values),function(){for(const [k,v]of Object.entries(values))this.setExport(k,v)})});await module.evaluate()
 const scope=vue.effectScope();const form=scope.run(()=>module.namespace.default.setup({},{expose(){},emit:e=>events.push(e)}))
 return{form,calls,events,mount,dispose:()=>{dispose();scope.stop()}}
}
test('import defaults skip conflicts and count all rows, including filtered-out entries',()=>{
 const actions=helpers.defaultImportActions(rows);assert.deepEqual({...actions},{new:'add',old:'skip'})
 actions.old='copy';assert.deepEqual({...helpers.importCounts(rows,actions)},{added:2,replaced:0,skipped:0})
})
test('replacing requires explicit confirmation and changing choices invalidates it',async()=>{
 const {form,calls,dispose}=await setup();await form.choose();assert.equal(form.includePreferences.value,false)
 form.actions.value.old='replace';await vue.nextTick();assert.equal(form.canApply.value,false);await form.apply();assert.equal(calls.length,0)
 form.confirmed.value=true;assert.equal(form.canApply.value,true)
 form.actions.value.new='skip';await vue.nextTick();assert.equal(form.confirmed.value,false);dispose()
})
test('failed apply preserves the preview and retry uses same reviewed token',async()=>{
 let fail=true
 const {form,calls,events,dispose}=await setup({applyConfigurationPreview:async token=>{calls.push(['apply',token]);if(fail)throw Error('配置已变化');return{counts:{added:1,replaced:0,skipped:1},backup:{id:'before.db'}}}})
 await form.choose();await form.apply();assert.equal(form.preview.value.token,'one');assert.match(form.error.value,/配置已变化/);assert.equal(form.busy.value,'');assert.deepEqual(events,[])
 fail=false;await form.apply();assert.equal(form.preview.value,undefined);assert.deepEqual(events,['applied']);assert.equal(calls.filter(c=>c[0]==='apply').length,2);dispose()
})
test('restore cannot apply without confirmation; cancellation never applies',async()=>{
 const {form,calls,dispose}=await setup();await form.choose('backup.db');assert.equal(form.canApply.value,false)
 await form.apply();assert.equal(calls.length,0);await form.back();assert.deepEqual(calls,[['discard','one']]);assert.equal(form.preview.value,undefined);dispose()
})
test('closing a pending file chooser discards a late preview without changing data',async()=>{
 let finish
 const {form,calls,dispose}=await setup({previewConfigurationImport:()=>new Promise(r=>finish=r)})
 const pending=form.choose();dispose();finish(structuredClone(preview));await pending
 assert.equal(form.preview.value,undefined);assert.deepEqual(calls,[['discard','one']])
})
test('only importing settings is permitted after skipping all sessions',async()=>{
 const {form,dispose}=await setup();await form.choose();form.actions.value.new='skip';await vue.nextTick()
 assert.equal(form.canApply.value,false);form.includePreferences.value=true;assert.equal(form.canApply.value,true);dispose()
})
