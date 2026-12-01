const LS={localGet:k=>{try{const s=globalThis.localStorage;const v=s.getItem('ramos.'+k);return v!==null?v:s.getItem('xterm-deck.'+k)}catch{return null}},localSet:(k,v)=>{try{globalThis.localStorage.setItem('ramos.'+k,v)}catch{}},localRemove:k=>{try{globalThis.localStorage.removeItem('ramos.'+k);globalThis.localStorage.removeItem('xterm-deck.'+k)}catch{}}}
import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import {parse,compileScript} from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'

const transpile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const typesModule=()=>new SyntheticModule(['UNGROUPED','LOCAL_PROTOCOL','DISCONNECTED_BY_USER','connectionAddress'],function(){this.setExport('UNGROUPED','未分组');this.setExport('LOCAL_PROTOCOL','Local');this.setExport('DISCONNECTED_BY_USER','disconnected-by-user');this.setExport('connectionAddress',p=>`${p.host}:${p.port}`)})
const vueModule=()=>new SyntheticModule(Object.keys(vue),function(){for(const [key,value] of Object.entries(vue))this.setExport(key,value)})
const groupsModule=new SourceTextModule(transpile(await readFile(new URL('../src/composables/useSessionGroups.ts',import.meta.url),'utf8')))
await groupsModule.link(name=>{assert.ok(name==='../types'||name==='vue','unexpected dependency '+name);return name==='../types'?typesModule():vueModule()})
await groupsModule.evaluate()
const i18n={useI18n:()=>({t:key=>key,te:()=>false})}
const profile=(id,group='dev',protocol='SSH')=>({id,name:id,group,protocol,host:`${id}.example.test`,port:22,username:'test',domain:'',updatedAt:''})
const rows=list=>list.map(row=>row.kind==='group'?['group',row.node.path,row.depth]:['profile',row.profile.id,row.depth])
const keyEvent=(key,rowkey,extra={})=>({key,isComposing:false,keyCode:0,shiftKey:false,prevented:false,preventDefault(){this.prevented=true},target:{dataset:{rowkey}},...extra})

async function tree(t,items=[profile('api','prod/web'),profile('bastion','prod'),profile('desktop','dev','RDP'),profile('local','')],{save}={}){
  const selects=[],saves=[],events=[]
  const store=vue.reactive({profiles:items,selectedID:null,remotes:[],locals:[],activeRemote:null,activeLocal:null,loading:false,loadError:'',error:'',emptyGroups:[],createGroup:async()=>{},renameEmptyGroups:async()=>{},pruneEmptyGroups:async()=>{},
    selectProfile(id){selects.push(id);this.selectedID=id},
    async save(input){saves.push(input);if(save)return save(input,saves.length);const next={...input,updatedAt:''},i=this.profiles.findIndex(p=>p.id===input.id);if(i<0)this.profiles.push(next);else this.profiles.splice(i,1,next);this.selectedID=input.id;return {profile:next}}})
  const {descriptor}=parse(await readFile(new URL('../src/components/SessionTree.vue',import.meta.url),'utf8'))
  const module=new SourceTextModule(transpile(compileScript(descriptor,{id:'SessionTree.vue'}).content))
  const deps={vue:{...vue},'naive-ui':Object.fromEntries(['NButton','NDropdown','NInput','NModal'].map(k=>[k,{}])),'vue-i18n':i18n,'../stores/workspace':{useWorkspace:()=>store},'../composables/useSessionGroups':groupsModule.namespace,'./ProtocolIcon.vue':{default:{}},'./AppIcon.vue':{default:{}},'../localStore':LS}
  await module.link(name=>{
    if(name==='../types')return typesModule()
    const values=deps[name];assert.ok(values,'unexpected dependency '+name)
    return new SyntheticModule(Object.keys(values),function(){for(const [k,v] of Object.entries(values))this.setExport(k,v)})
  })
  await module.evaluate()
  const scope=vue.effectScope(),props=vue.reactive({query:''})
  const form=scope.run(()=>module.namespace.default.setup(props,{expose(){},emit:(...e)=>events.push(e)}))
  t.after(()=>scope.stop())
  return {form,props,store,events,selects,saves}
}

test('renders nested rows with depth and filters through the query prop',async t=>{
  const c=await tree(t)
  assert.deepEqual(rows(c.form.visible.value),[
    ['group','prod',0],['profile','bastion',1],['group','prod/web',1],['profile','api',2],
    ['group','dev',0],['profile','desktop',1],['group','未分组',0],['profile','local',1],
  ])
  c.props.query='api';await vue.nextTick()
  assert.deepEqual(rows(c.form.visible.value),[['group','prod',0],['group','prod/web',1],['profile','api',2]])
  c.props.query='';await vue.nextTick()
  assert.equal(c.form.visible.value.length,8)
})

test('single click only selects; dblclick and context menu emit without selecting',async t=>{
  const c=await tree(t),p=c.store.profiles[0]
  c.form.rowClick(p)
  assert.deepEqual(c.selects,['api'])
  assert.equal(c.store.selectedID,'api')
  assert.deepEqual(c.events,[])
  c.form.rowDblclick(p)
  assert.deepEqual(c.events,[['connect',p]])
  const evt={clientX:3,clientY:4}
  c.form.rowContext(evt,p)
  assert.deepEqual(c.events[1],['context',evt,p])
  assert.deepEqual(c.selects,['api'])
})

test('group toggle collapses and restores the subtree',async t=>{
  const c=await tree(t)
  c.form.toggle('prod')
  assert.deepEqual(rows(c.form.visible.value),[['group','prod',0],['group','dev',0],['profile','desktop',1],['group','未分组',0],['profile','local',1]])
  c.form.toggle('prod')
  assert.equal(c.form.visible.value.length,8)
})

test('drag start tags the profile and drop saves a new group only when it differs',async t=>{
  const c=await tree(t),p=c.store.profiles[0]
  const data=[]
  const start={dataTransfer:{setData:(kind,value)=>data.push([kind,value]),effectAllowed:''}}
  c.form.dragStart(start,p)
  assert.deepEqual(data,[['application/x-ramos-profile','api']])
  assert.equal(start.dataTransfer.effectAllowed,'move')
  const drop={dataTransfer:{getData:kind=>kind==='application/x-ramos-profile'?'api':''}}
  c.form.dragOver({dataTransfer:{dropEffect:''}},'dev')
  assert.equal(c.form.dropPath.value,'dev')
  await c.form.drop(drop,'dev')
  assert.equal(c.saves.length,1)
  assert.equal(c.saves[0].id,'api')
  assert.equal(c.saves[0].group,'dev')
  assert.equal(c.store.profiles.find(p=>p.id==='api').group,'dev')
  assert.equal(c.form.dropPath.value,'')
  await c.form.drop(drop,'dev')
  assert.equal(c.saves.length,1)
  c.form.dragOver({},'prod');c.form.dragEnd()
  assert.equal(c.form.dropPath.value,'')
})

test('rename validates the label and saves every member including descendants',async t=>{
  const c=await tree(t,[profile('api','prod/web'),profile('deep','prod/web/c'),profile('bastion','prod'),profile('desktop','dev')])
  const node=c.form.tree.value[0].children[0]
  c.form.groupContext({clientX:5,clientY:6},node)
  assert.equal(c.form.menuShow.value,true)
  c.form.groupAction('rename')
  assert.equal(c.form.renaming.value.path,node.path)
  assert.equal(c.form.renameLabel.value,'web')
  for(const bad of ['bad/name','   ','未分组']){
    c.form.renameLabel.value=bad
    await c.form.rename()
    assert.equal(c.form.renameError.value,'groupMenu.renameInvalid')
    assert.equal(c.saves.length,0)
  }
  c.form.renameLabel.value=' api '
  await c.form.rename()
  assert.deepEqual(c.saves.map(s=>[s.id,s.group]),[['api','prod/api'],['deep','prod/api/c']])
  assert.equal(c.form.renaming.value,undefined)
  assert.equal(c.form.busy.value,false)
  assert.equal(c.store.profiles.find(p=>p.id==='deep').group,'prod/api/c')
  assert.equal(c.store.profiles.find(p=>p.id==='bastion').group,'prod')
})

test('rename stops on the first save error and keeps the modal open',async t=>{
  const c=await tree(t,[profile('api','prod/web'),profile('deep','prod/web/c')],{save:async(input,n)=>{if(n===2)throw new Error('boom')}})
  c.form.menuNode.value=c.form.tree.value[0].children[0]
  c.form.groupAction('rename')
  c.form.renameLabel.value='api'
  await c.form.rename()
  assert.equal(c.saves.length,2)
  assert.match(c.store.error,/boom/)
  assert.ok(c.form.renaming.value)
  assert.equal(c.form.busy.value,false)
})

test('delete keeps sessions and moves all members to UNGROUPED',async t=>{
  const c=await tree(t,[profile('api','prod/web'),profile('deep','prod/web/c'),profile('bastion','prod'),profile('desktop','dev')])
  const node=c.form.tree.value[0]
  c.form.groupContext({clientX:1,clientY:2},node)
  c.form.groupAction('delete')
  assert.equal(c.form.deleting.value.path,node.path)
  assert.equal(c.form.deleteCount.value,3)
  await c.form.deleteGroup()
  assert.deepEqual(c.saves.map(s=>[s.id,s.group]),[['api','未分组'],['deep','未分组'],['bastion','未分组']])
  assert.equal(c.store.profiles.length,4)
  assert.equal(c.form.deleting.value,undefined)
  assert.equal(c.store.profiles.find(p=>p.id==='desktop').group,'dev')
})

test('group menu create emits the group path; UNGROUPED only offers create',async t=>{
  const c=await tree(t)
  const node=c.form.tree.value[0].children[0]
  c.form.groupContext({clientX:9,clientY:9},node)
  assert.deepEqual(c.form.menuOptions.value.map(o=>o.key),['create','newsub','rename','delete'])
  c.form.groupAction('create')
  assert.deepEqual(c.events,[['create','prod/web']])
  assert.equal(c.form.menuShow.value,false)
  const ungrouped=c.form.tree.value[2]
  c.form.groupContext({clientX:0,clientY:0},ungrouped)
  assert.deepEqual(c.form.menuOptions.value.map(o=>o.key),['create'])
  c.form.groupAction('create')
  assert.deepEqual(c.events[1],['create','未分组'])
})

test('keyboard arrows expand, move focus, connect and open row menus',async t=>{
  const c=await tree(t)
  c.form.toggle('prod')
  const right=keyEvent('ArrowRight','g:prod')
  c.form.onKeydown(right)
  assert.equal(right.prevented,true)
  assert.equal(c.form.isExpanded('prod'),true)
  c.form.onKeydown(keyEvent('ArrowRight','g:prod'))
  assert.equal(c.form.focusedKey.value,'p:bastion')
  c.form.onKeydown(keyEvent('ArrowLeft','p:bastion'))
  assert.equal(c.form.focusedKey.value,'g:prod')
  c.form.onKeydown(keyEvent('ArrowLeft','g:prod'))
  assert.equal(c.form.isExpanded('prod'),false)
  c.form.onKeydown(keyEvent('ArrowDown','g:prod'))
  assert.equal(c.form.focusedKey.value,'g:dev')
  c.form.onKeydown(keyEvent('End','g:dev'))
  assert.equal(c.form.focusedKey.value,'p:local')
  c.form.onKeydown(keyEvent('Home','p:local'))
  assert.equal(c.form.focusedKey.value,'g:prod')
  c.form.toggle('prod')
  const enter=keyEvent('Enter','p:bastion')
  c.form.onKeydown(enter)
  assert.equal(enter.prevented,true)
  assert.deepEqual(c.events,[['connect',c.store.profiles[1]]])
  const menu=keyEvent('F10','p:bastion',{shiftKey:true})
  c.form.onKeydown(menu)
  assert.equal(menu.prevented,true)
  assert.equal(c.events[1][0],'context')
  assert.equal(c.events[1][2],c.store.profiles[1])
  const composing=keyEvent('ArrowDown','g:prod',{isComposing:true})
  c.form.onKeydown(composing)
  assert.equal(composing.prevented,false)
  const ime=keyEvent('ArrowDown','g:prod',{keyCode:229})
  c.form.onKeydown(ime)
  assert.equal(ime.prevented,false)
})

test('selection reveals collapsed ancestors of the selected profile',async t=>{
  const c=await tree(t)
  c.form.toggle('prod');c.form.toggle('prod/web')
  c.store.selectedID='api'
  await vue.nextTick()
  assert.equal(c.form.isExpanded('prod'),true)
  assert.equal(c.form.isExpanded('prod/web'),true)
  assert.equal(c.form.isExpanded('dev'),true)
})

test('empty library exposes the empty state and flat mode drops group headers',async t=>{
  const c=await tree(t,[])
  assert.equal(c.form.tree.value.length,0)
  assert.equal(c.form.visible.value.length,0)
  c.store.profiles.push(profile('solo',''))
  await vue.nextTick()
  assert.equal(c.form.flat.value,true)
  assert.deepEqual(rows(c.form.visible.value),[['profile','solo',0]])
})