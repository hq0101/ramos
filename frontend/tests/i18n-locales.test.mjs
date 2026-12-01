import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'
import {SourceTextModule} from 'node:vm'
import {createI18n} from 'vue-i18n'
import ts from 'typescript'
const transpile=source=>ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText

async function loadLocale(lang){
  const cache=new Map()
  async function load(url){
    const path=fileURLToPath(url)
    if(cache.has(path))return cache.get(path)
    const module=new SourceTextModule(transpile(await readFile(url,'utf8')),{identifier:path})
    cache.set(path,module)
    await module.link(specifier=>load(new URL(specifier.endsWith('.ts')?specifier:specifier+'.ts',url)))
    await module.evaluate()
    return module
  }
  const root=await load(new URL(`../src/i18n/locales/${lang}.ts`,import.meta.url))
  return root.namespace.default
}
const keyPaths=(value,prefix='')=>Object.entries(value).flatMap(([key,child])=>
  child&&typeof child==='object'?keyPaths(child,prefix+key+'.'):[prefix+key])

const [zhCN,zhTW,en]=await Promise.all(['zh-CN','zh-TW','en'].map(loadLocale))
test('all three locales expose identical key trees',()=>{
  const expected=keyPaths(zhCN).sort()
  assert.deepEqual(keyPaths(zhTW).sort(),expected)
  assert.deepEqual(keyPaths(en).sort(),expected)
})
test('every locale value is a non-empty string',()=>{
  for(const [name,messages] of [['zh-CN',zhCN],['zh-TW',zhTW],['en',en]]){
    const walk=(value,path)=>{for(const [key,child] of Object.entries(value)){
      if(child&&typeof child==='object')walk(child,path+key+'.')
      else assert.ok(typeof child==='string'&&child.length>0,`${name}:${path}${key}`)
    }}
    walk(messages,'')
  }
})
test('interpolation placeholders match across locales',()=>{
  const placeholders=value=>String(value).match(/\{(\w+)\}/g)?.sort()??[]
  const walk=(a,b,path)=>{for(const key of Object.keys(a)){
    if(a[key]&&typeof a[key]==='object')walk(a[key],b[key],path+key+'.')
    else assert.deepEqual(placeholders(a[key]),placeholders(b[key]),`${path}${key}`)
  }}
  walk(zhCN,zhTW,'zh-TW:')
  walk(zhCN,en,'en:')
})
test('every message compiles with the real vue-i18n compiler',()=>{
  for(const [name,messages] of [['zh-CN',zhCN],['zh-TW',zhTW],['en',en]]){
    const i18n=createI18n({legacy:false,locale:name,messages:{[name]:messages}})
    for(const path of keyPaths(messages)){
      const result=i18n.global.t(path)
      assert.ok(typeof result==='string'&&result!==path,`${name}:${path} failed to compile`)
    }
  }
})