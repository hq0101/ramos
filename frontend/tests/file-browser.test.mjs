import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule} from 'node:vm'
import ts from 'typescript'
const source=await readFile(new URL('../src/ui/fileBrowser.ts',import.meta.url),'utf8')
const module=new SourceTextModule(ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText)
await module.link(()=>{throw new Error('unexpected dependency')});await module.evaluate()
const {visibleFiles,filePanelBounds}=module.namespace
const entry=(name,size,directory=false)=>({name,size,directory,link:false,modified:'2026-10-18T08:00:00Z'})
const entries=[entry('file10.txt',100),entry('folder',0,true),entry('file2.txt',200),entry('OTHER.log',300)]

test('each pane filters and sorts independently without reordering the directory data',()=>{
 const original=entries.map(e=>e.name)
 const local={entries,filter:'FILE',sort:'name',descending:false}
 const remote={entries,filter:'',sort:'size',descending:true}
 assert.deepEqual(visibleFiles(local).map(f=>f.name),['file2.txt','file10.txt'])
 assert.deepEqual(visibleFiles(remote).map(f=>f.name),['folder','OTHER.log','file2.txt','file10.txt'])
 assert.deepEqual(entries.map(e=>e.name),original)
})

test('folders stay first in both sort directions and natural file numbering is preserved',()=>{
 const pane={entries,filter:'',sort:'name',descending:true}
 assert.equal(visibleFiles(pane)[0].name,'folder')
 assert.deepEqual(visibleFiles({...pane,filter:'file'}).map(f=>f.name),['file10.txt','file2.txt'])
 assert.deepEqual(visibleFiles({...pane,filter:'missing'}),[])
})

test('large displays allow the file panel to grow beyond the old 520px cap',()=>{
 const medium=filePanelBounds(1280,254),large=filePanelBounds(3840,254)
 assert.ok(medium.max>520)
 assert.ok(large.max>3000)
 assert.equal(large.min,480)
 assert.ok(filePanelBounds(1280,18).max>medium.max)
})

test('narrow windows reserve terminal space with ordered nonnegative file bounds',()=>{
 for(const width of [700,1000,1280,1920,3840]){
  const {min,max}=filePanelBounds(width,254)
  assert.ok(min>=0&&min<=max)
  assert.ok(max+254+8+Math.min(320,width*.4)<=width)
 }
 assert.deepEqual(filePanelBounds(100,254),{min:0,max:0})
})
