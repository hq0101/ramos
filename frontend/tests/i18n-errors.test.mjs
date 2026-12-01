import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule} from 'node:vm'
import ts from 'typescript'
const source=await readFile(new URL('../src/i18n/errors.ts',import.meta.url),'utf8')
const code=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const module=new SourceTextModule(code)
await module.link(()=>{throw new Error('unexpected dependency')})
await module.evaluate()
const {localizedError,errorText}=module.namespace
const messages={
 'errors.authentication_failed':'认证未通过：{detail}',
 'errors.fingerprint_required':'请先确认 RDP 证书指纹',
 'errors.connection_eof':'远端接受连接后未响应即断开：主机可能已关机、服务未运行或拒绝接入。{detail}',
 'preferences.errors.conflict':'设置已被其他窗口修改，请重新加载后再保存',
}
const t=(key,named)=>(messages[key]??key).replace(/\{(\w+)\}/g,(_,name)=>named?.[name]??'')
const te=key=>Object.hasOwn(messages,key)

test('coded backend errors translate the category and keep the English detail',()=>{
  assert.equal(localizedError('RuntimeError: authentication_failed: unable to authenticate',t,te),'认证未通过：unable to authenticate')
  assert.equal(localizedError(new Error('connection_refused: dial tcp 192.0.2.1:22: connectex: No connection could be made'),t,te),'connection_refused: dial tcp 192.0.2.1:22: connectex: No connection could be made')
})
test('peer EOF at connect maps to the powered-off friendly category',()=>{
  assert.equal(localizedError('RuntimeError: connection_eof: ssh: handshake failed: EOF',t,te),'远端接受连接后未响应即断开：主机可能已关机、服务未运行或拒绝接入。ssh: handshake failed: EOF')
})
test('self-contained coded errors replace the detail entirely',()=>{
  assert.equal(localizedError('fingerprint_required: Confirm the RDP certificate fingerprint first',t,te),'请先确认 RDP 证书指纹')
})
test('preference keys translate; unknown and library errors pass through unchanged',()=>{
  assert.equal(localizedError('preferences.errors.conflict',t,te),'设置已被其他窗口修改，请重新加载后再保存')
  assert.equal(localizedError('Error: read frame: unexpected EOF',t,te),'read frame: unexpected EOF')
  assert.equal(localizedError('unknown_code: something',t,te),'unknown_code: something')
  assert.equal(localizedError('',t,te),'')
  assert.equal(localizedError(null,t,te),'')
})
test('errorText strips runtime wrappers only',()=>{
  assert.equal(errorText('Error: RuntimeError: boom'),'boom')
  assert.equal(errorText('RuntimeError: boom'),'boom')
  assert.equal(errorText('boom'),'boom')
})