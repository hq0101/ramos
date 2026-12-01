import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule} from 'node:vm'
import ts from 'typescript'

const compile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const load=async path=>{const module=new SourceTextModule(compile(await readFile(new URL(path,import.meta.url),'utf8')),{identifier:path});await module.link(()=>{throw new Error('unexpected import')});await module.evaluate();return module.namespace}

function fakeStorage(initial={}){
  const map=new Map(Object.entries(initial))
  return {map,getItem:k=>map.has(k)?map.get(k):null,setItem:(k,v)=>map.set(k,String(v)),removeItem:k=>map.delete(k)}
}

test('localGet migrates a legacy key once and drops it',async()=>{
  const storage=fakeStorage({'xterm-deck.sidebar':'hidden'})
  globalThis.localStorage=storage
  const {localGet}=await load('../src/localStore.ts')
  assert.equal(localGet('sidebar'),'hidden')
  assert.equal(storage.map.get('ramos.sidebar'),'hidden')
  assert.equal(storage.map.has('xterm-deck.sidebar'),false)
  assert.equal(localGet('sidebar'),'hidden')
})

test('localGet prefers the new key and leaves legacy untouched',async()=>{
  const storage=fakeStorage({'ramos.sidebar':'visible','xterm-deck.sidebar':'hidden'})
  globalThis.localStorage=storage
  const {localGet}=await load('../src/localStore.ts')
  assert.equal(localGet('sidebar'),'visible')
  assert.equal(storage.map.get('xterm-deck.sidebar'),'hidden')
})

test('localSet writes only the new key and clears legacy',async()=>{
  const storage=fakeStorage({'xterm-deck.recent':'[]'})
  globalThis.localStorage=storage
  const {localSet}=await load('../src/localStore.ts')
  localSet('recent','[{"id":"a","at":1}]')
  assert.equal(storage.map.get('ramos.recent'),'[{"id":"a","at":1}]')
  assert.equal(storage.map.has('xterm-deck.recent'),false)
})

test('localRemove clears both prefixes and missing keys are null',async()=>{
  const storage=fakeStorage({'ramos.pane-widths':'{}','xterm-deck.pane-widths':'{}'})
  globalThis.localStorage=storage
  const {localGet,localRemove}=await load('../src/localStore.ts')
  localRemove('pane-widths')
  assert.equal(storage.map.size,0)
  assert.equal(localGet('pane-widths'),null)
})

test('getItem-only storage still migrates reads without throwing',async()=>{
  const map=new Map([['xterm-deck.theme','light']])
  globalThis.localStorage={getItem:k=>map.has(k)?map.get(k):null}
  const {localGet}=await load('../src/localStore.ts')
  assert.equal(localGet('theme'),'light')
})

test('legacyPreferences absorbs migrated theme and paste keys',async()=>{
  const storage=fakeStorage({'xterm-deck.theme':'dark','xterm-deck.right-paste':'true'})
  const {legacyPreferences}=await load('../src/preferences.ts')
  const result=legacyPreferences(storage)
  assert.equal(result.theme,'dark')
  assert.equal(result.rightClickPaste,true)
  assert.equal(storage.map.get('ramos.theme'),'dark')
  assert.equal(storage.map.has('xterm-deck.theme'),false)
})