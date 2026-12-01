import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule,SyntheticModule} from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'

const source=await readFile(new URL('../src/composables/useSessionGroups.ts',import.meta.url),'utf8')
const code=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const module=new SourceTextModule(code)
await module.link(name=>{
  if(name==='../types')return new SyntheticModule(['UNGROUPED','LOCAL_PROTOCOL','DISCONNECTED_BY_USER'],function(){this.setExport('UNGROUPED','未分组');this.setExport('LOCAL_PROTOCOL','Local');this.setExport('DISCONNECTED_BY_USER','disconnected-by-user')})
  assert.equal(name,'vue')
  return new SyntheticModule(Object.keys(vue),function(){for(const [key,value] of Object.entries(vue))this.setExport(key,value)})
})
await module.evaluate()
const {useSessionGroups,groupMembers,renamedGroup,groupPath}=module.namespace

const profile=(id,group='dev',protocol='SSH')=>({id,name:id,group,protocol,host:`${id}.example.test`,port:22,username:'test',domain:'',updatedAt:''})
function setup(t,items=[profile('api','prod/web'),profile('bastion','prod'),profile('desktop','dev','RDP'),profile('storage','prod/db','SFTP'),profile('local','')]){
  const profiles=vue.ref(items),search=vue.ref(''),scope=vue.effectScope()
  const api=scope.run(()=>useSessionGroups(()=>profiles.value,search))
  t.after(()=>scope.stop())
  return {...api,profiles,search}
}
const paths=nodes=>nodes.map(node=>node.path)
const rows=list=>list.map(row=>row.kind==='group'?['group',row.node.path,row.depth]:['profile',row.profile.id,row.depth])

test('builds a nested tree with first-appearance sibling order and recursive totals',t=>{
  const tree=setup(t)
  assert.deepEqual(paths(tree.tree.value),['prod','dev','未分组'])
  const prod=tree.tree.value[0]
  assert.deepEqual(paths(prod.children),['prod/web','prod/db'])
  assert.deepEqual(prod.items.map(p=>p.id),['bastion'])
  assert.deepEqual(prod.children[0].items.map(p=>p.id),['api'])
  assert.equal(prod.total,3)
  assert.equal(prod.children[0].total,1)
  assert.equal(prod.children[0].label,'web')
  assert.equal(tree.tree.value[2].total,1)
  tree.profiles.value.push(profile('edge',' prod / web /'),profile('trimmed','a//b/'))
  assert.deepEqual(paths(tree.tree.value),['prod','dev','未分组','a'])
  assert.deepEqual(tree.tree.value[0].children[0].items.map(p=>p.id),['api','edge'])
  assert.equal(tree.tree.value[3].children[0].path,'a/b')
  assert.equal(tree.tree.value[0].total,4)
})

test('empty, whitespace and slash-only groups land in the UNGROUPED root bucket',t=>{
  const tree=setup(t,[profile('a',''),profile('b','   '),profile('c','/')])
  assert.deepEqual(paths(tree.tree.value),['未分组'])
  assert.deepEqual(tree.tree.value[0].items.map(p=>p.id),['a','b','c'])
  assert.equal(tree.flat.value,true)
  assert.equal(groupPath(' / / '),'未分组')
})

test('only an entirely ungrouped library is flat, never a filtered subset',t=>{
  const tree=setup(t,[profile('api','未分组'),profile('desktop','')])
  assert.equal(tree.flat.value,true)
  assert.deepEqual(rows(tree.visible.value),[['profile','api',0],['profile','desktop',0]])
  tree.profiles.value.push(profile('storage','prod'))
  assert.equal(tree.flat.value,false)
  tree.search.value='api'
  assert.equal(tree.flat.value,false)
  tree.search.value=''
  tree.profiles.value=tree.profiles.value.filter(p=>p.id!=='storage')
  assert.equal(tree.flat.value,true)
  tree.profiles.value=[]
  assert.equal(tree.tree.value.length,0)
  assert.equal(tree.flat.value,false)
})

test('visible flattens expanded rows with depth and hides collapsed subtrees',t=>{
  const tree=setup(t)
  assert.deepEqual(rows(tree.visible.value),[
    ['group','prod',0],['profile','bastion',1],['group','prod/web',1],['profile','api',2],['group','prod/db',1],['profile','storage',2],
    ['group','dev',0],['profile','desktop',1],['group','未分组',0],['profile','local',1],
  ])
  tree.toggle('prod')
  assert.deepEqual(rows(tree.visible.value),[['group','prod',0],['group','dev',0],['profile','desktop',1],['group','未分组',0],['profile','local',1]])
  tree.toggle('prod')
  assert.equal(tree.visible.value.length,10)
})

test('search keeps only matching profiles plus ancestor folders, auto-expanded with full totals',t=>{
  const tree=setup(t)
  tree.toggle('prod')
  tree.search.value='api'
  assert.deepEqual(paths(tree.tree.value),['prod'])
  const prod=tree.tree.value[0]
  assert.deepEqual(prod.items,[])
  assert.deepEqual(paths(prod.children),['prod/web'])
  assert.equal(prod.total,3)
  assert.equal(tree.isExpanded('prod'),true)
  assert.deepEqual(rows(tree.visible.value),[['group','prod',0],['group','prod/web',1],['profile','api',2]])
  tree.search.value='  RDP  '
  assert.deepEqual(paths(tree.tree.value),['dev'])
  assert.deepEqual(tree.tree.value[0].items.map(p=>p.id),['desktop'])
  tree.search.value='API.EXAMPLE'
  assert.deepEqual(tree.tree.value[0].children[0].items.map(p=>p.id),['api'])
  tree.search.value='prod'
  assert.deepEqual(paths(tree.tree.value),['prod'])
  assert.equal(tree.tree.value[0].items.length,1)
  assert.equal(tree.tree.value[0].children.length,2)
  tree.search.value='未分组'
  assert.deepEqual(paths(tree.tree.value),['未分组'])
  tree.search.value='does-not-exist'
  assert.equal(tree.tree.value.length,0)
  assert.equal(tree.visible.value.length,0)
  assert.equal(tree.profiles.value.length,5)
})

test('search results can collapse immediately and clearing restores a previously collapsed group',t=>{
  const tree=setup(t)
  tree.toggle('prod')
  assert.equal(tree.isExpanded('prod'),false)
  tree.search.value='api'
  assert.equal(tree.isExpanded('prod'),true)
  tree.toggle('prod')
  assert.equal(tree.isExpanded('prod'),false)
  tree.toggle('prod')
  assert.equal(tree.isExpanded('prod'),true)
  tree.search.value=''
  assert.equal(tree.isExpanded('prod'),false)
})

test('collapsing search results does not collapse a normally expanded group',t=>{
  const tree=setup(t)
  tree.search.value='api';tree.toggle('prod')
  assert.equal(tree.isExpanded('prod'),false)
  tree.search.value=''
  assert.equal(tree.isExpanded('prod'),true)
})

test('a new query reveals its results and whitespace returns to browsing state',t=>{
  const tree=setup(t)
  tree.toggle('dev')
  tree.search.value='api';tree.toggle('prod')
  tree.search.value='desktop'
  assert.equal(tree.isExpanded('dev'),true)
  assert.deepEqual(tree.tree.value[0].items.map(p=>p.id),['desktop'])
  tree.search.value='   '
  assert.equal(tree.searching.value,false)
  assert.equal(tree.isExpanded('dev'),false)
  assert.equal(tree.tree.value.length,3)
})

test('reveal expands every ancestor of a group path without touching other groups',t=>{
  const tree=setup(t)
  tree.toggle('prod');tree.toggle('prod/web');tree.toggle('dev')
  tree.search.value='api';tree.toggle('prod');tree.search.value=''
  tree.reveal(' prod/web ')
  assert.equal(tree.isExpanded('prod'),true)
  assert.equal(tree.isExpanded('prod/web'),true)
  assert.equal(tree.isExpanded('dev'),false)
  tree.search.value='api';tree.toggle('prod');tree.toggle('prod/web')
  tree.reveal('prod/web')
  assert.equal(tree.isExpanded('prod'),true)
  assert.equal(tree.isExpanded('prod/web'),true)
})

test('expandAll and collapseAll act on the active mode only',t=>{
  const tree=setup(t)
  tree.collapseAll()
  assert.deepEqual(rows(tree.visible.value),[['group','prod',0],['group','dev',0],['group','未分组',0]])
  tree.expandAll()
  assert.equal(tree.visible.value.length,10)
  tree.toggle('dev')
  tree.search.value='api'
  tree.collapseAll()
  assert.deepEqual(rows(tree.visible.value),[['group','prod',0]])
  tree.expandAll()
  assert.equal(tree.visible.value.length,3)
  tree.search.value=''
  assert.equal(tree.isExpanded('dev'),false)
  assert.equal(tree.isExpanded('prod'),true)
})

test('groupMembers matches the exact path and descendants, never prefix collisions',()=>{
  const items=[profile('a','a'),profile('ab','ab'),profile('child','a/b'),profile('deep','a/b/c'),profile('none',''),profile('trimmed',' a / b ')]
  assert.deepEqual(groupMembers(items,'a').map(p=>p.id),['a','child','deep','trimmed'])
  assert.deepEqual(groupMembers(items,'a/b').map(p=>p.id),['child','deep','trimmed'])
  assert.deepEqual(groupMembers(items,'ab').map(p=>p.id),['ab'])
  assert.deepEqual(groupMembers(items,'未分组').map(p=>p.id),['none'])
})

test('renamedGroup replaces the prefix for members and descendants only',()=>{
  const items=[profile('api','prod/web'),profile('deep','prod/web/c'),profile('bastion','prod'),profile('other','dev')]
  const updates=renamedGroup(items,'prod/web',' api ')
  assert.deepEqual(updates.map(u=>[u.profile.id,u.group]),[['api','prod/api'],['deep','prod/api/c']])
  assert.equal(items[0].group,'prod/web')
  assert.deepEqual(renamedGroup(items,'dev','lab').map(u=>[u.profile.id,u.group]),[['other','lab']])
  assert.deepEqual(renamedGroup(items,'prod','cloud').map(u=>[u.profile.id,u.group]),[['api','cloud/web'],['deep','cloud/web/c'],['bastion','cloud']])
})

test('empty groups render as folders, survive search by name and break flat mode',t=>{
  const profiles=vue.ref([profile('api','prod/web'),profile('local','')]),search=vue.ref(''),scope=vue.effectScope()
  const tree=scope.run(()=>useSessionGroups(()=>profiles.value,search,()=>['staging','staging/empty-sub']))
  t.after(()=>scope.stop())
  assert.deepEqual(paths(tree.tree.value).sort(),['prod','staging','未分组'])
  const staging=tree.tree.value.find(n=>n.path==='staging')
  assert.equal(staging.total,0)
  assert.deepEqual(paths(staging.children),['staging/empty-sub'])
  assert.equal(tree.flat.value,false)
  search.value='empty-sub'
  assert.deepEqual(paths(tree.tree.value),['staging'])
  assert.deepEqual(paths(tree.tree.value[0].children),['staging/empty-sub'])
  assert.equal(tree.isExpanded('staging'),true)
  search.value='zzz'
  assert.deepEqual(tree.tree.value,[])
})
