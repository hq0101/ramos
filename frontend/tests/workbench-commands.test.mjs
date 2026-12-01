import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule} from 'node:vm'
import ts from 'typescript'
const source=await readFile(new URL('../src/ui/commands.ts',import.meta.url),'utf8')
const module=new SourceTextModule(ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText)
await module.link(()=>{throw new Error('unexpected dependency')});await module.evaluate()
const {closeTargets,multilinePaste}=module.namespace
const tabs=['ssh-1','rdp-2','local-3','vnc-4'],running=id=>id==='ssh-1'||id==='local-3'
test('close others/right use the context tab, not the active tab',()=>{
 assert.deepEqual(closeTargets(tabs,'rdp-2','others',running),['ssh-1','local-3','vnc-4'])
 assert.deepEqual(closeTargets(tabs,'rdp-2','right',running),['local-3','vnc-4'])
 assert.deepEqual(closeTargets(tabs,'vnc-4','right',running),[])
})
test('a removed context target never broadens into closing all sessions',()=>{
 for(const scope of ['others','right','current'])assert.deepEqual(closeTargets(tabs,'removed',scope,running),[])
})
test('ended cleanup preserves active sessions and batch scope is a snapshot',()=>{
 assert.deepEqual(closeTargets(tabs,null,'ended',running),['rdp-2','vnc-4'])
 const input=[...tabs],result=closeTargets(input,null,'all',running);input.push('new-session')
 assert.deepEqual(result,tabs)
})
test('paste review covers CRLF, LF and CR including trailing execution newline',()=>{
 for(const text of ['echo one\necho two','echo one\r\necho two','echo one\r','ls\n'])assert.equal(multilinePaste(text),true)
 for(const text of ['','echo one','中文内容'])assert.equal(multilinePaste(text),false)
})
