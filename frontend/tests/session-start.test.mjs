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
const {descriptor}=parse(await readFile(new URL('../src/components/SessionStart.vue',import.meta.url),'utf8'))
const code=compile(compileScript(descriptor,{id:'session-start-test'}).content)
const i18n={useI18n:()=>({t:key=>key,te:()=>false,locale:vue.ref('zh-CN')})}
async function setup(props){
  const events=[]
  const module=new SourceTextModule(code)
  await module.link(name=>{
    if(name==='../types')return types
    const values={vue,'naive-ui':{NButton:{},NInput:{}},'vue-i18n':i18n}[name]||(name.endsWith('.vue')?{default:{}}:null)
    assert.ok(values,name)
    return new SyntheticModule(Object.keys(values),function(){for(const [k,v] of Object.entries(values))this.setExport(k,v)})
  })
  await module.evaluate()
  const bindings=module.namespace.default.setup(vue.reactive(props),{expose(){},emit(...args){events.push(args)}})
  return {bindings,events}
}
const profile=(over={})=>({id:'p1',name:'web-01',protocol:'SSH',host:'192.0.2.1',port:22,username:'u',domain:'',group:'prod',updatedAt:'',...over})

test('recent entries map to profiles with timestamps and drop deleted ones',async()=>{
  const {bindings}=await setup({profiles:[profile(),profile({id:'p2',name:'db-01'})],recentEntries:[{id:'p2',at:1700000000000},{id:'gone',at:1},{id:'p1',at:0}],lastTabs:[],selected:null,running:0})
  const recent=bindings.recentProfiles.value
  assert.deepEqual(recent.map(r=>r.p.id),['p2','p1'])
  assert.equal(recent[0].at,1700000000000)
  assert.equal(bindings.fmt(0),'')
  assert.ok(bindings.fmt(1700000000000).length>0)
})

test('all-sessions search filters by name, host and group and buckets by group',async()=>{
  const {bindings}=await setup({profiles:[profile(),profile({id:'p2',name:'db-01',host:'192.0.2.9',group:'prod/db'}),profile({id:'p3',name:'loose',group:''})],recentEntries:[],lastTabs:[],selected:null,running:0})
  assert.deepEqual(bindings.groups.value.map(g=>g.group),['prod','prod/db','未分组'])
  bindings.query.value='192.0.2.9'
  assert.deepEqual(bindings.groups.value.map(g=>g.items.map(p=>p.id)),[['p2']])
  bindings.query.value='PROD'
  assert.deepEqual(bindings.groups.value.map(g=>g.group),['prod','prod/db'])
  bindings.query.value='zzz'
  assert.deepEqual(bindings.groups.value,[])
})