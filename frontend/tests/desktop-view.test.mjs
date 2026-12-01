import test from 'node:test'
import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {SourceTextModule} from 'node:vm'
import ts from 'typescript'

const source=await readFile(new URL('../src/desktopView.ts',import.meta.url),'utf8')
const code=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText
const module=new SourceTextModule(code)
await module.link(()=>{throw new Error('unexpected dependency')})
await module.evaluate()
const {desktopDisplaySize:size,desktopPoint:point,desktopDisconnect:disconnect}=module.namespace
const zhCN={
 'desktop.disconnectedTitle':'{protocol} 连接已断开',
 'desktop.disconnectedEof':'连接已结束，请确认远端桌面会话和网络状态后重新连接。',
 'desktop.disconnectedGeneric':'无法继续显示远程桌面，请重新连接；若再次发生，可查看详细信息。',
 'desktop.sessionEnded':'远程桌面会话已结束',
}
const t=(key,named)=>(zhCN[key]??key).replace(/\{(\w+)\}/g,(_,name)=>named?.[name]??'')

test('fit enlarges small desktops and shrinks large desktops without cropping',()=>{
  assert.deepEqual(size(1280,720,1920,1080,'fit'),{width:1920,height:1080})
  assert.deepEqual(size(1920,1080,800,600,'fit'),{width:800,height:450})
  assert.deepEqual(size(1280,720,1000,400,'fit'),{width:711,height:400})
})
test('original size is independent of viewport size, including hidden tabs',()=>{
  assert.deepEqual(size(1920,1080,800,600,'original'),{width:1920,height:1080})
  assert.deepEqual(size(1280,720,2400,1600,'original'),{width:1280,height:720})
  assert.deepEqual(size(1280,720,0,0,'original'),{width:1280,height:720})
})
test('fit tolerates missing frames and hidden viewports',()=>{
  assert.deepEqual(size(0,0,800,600,'fit'),{width:0,height:0})
  assert.deepEqual(size(1280,720,0,0,'fit'),{width:0,height:0})
})
test('pointer mapping follows both enlargement and reduction, and clamps captured drags',()=>{
  assert.deepEqual(point(1060,640,{left:100,top:100,width:1920,height:1080},1280,720),{x:640,y:360})
  assert.deepEqual(point(500,325,{left:100,top:100,width:800,height:450},1920,1080),{x:960,y:540})
  assert.deepEqual(point(-50,9999,{left:100,top:100,width:800,height:450},1920,1080),{x:0,y:1079})
})
test('original-size mapping respects a scrolled canvas and ignores zero-sized views',()=>{
  assert.deepEqual(point(200,150,{left:-300,top:-200,width:1920,height:1080},1920,1080),{x:500,y:350})
  assert.equal(point(200,150,{left:0,top:0,width:0,height:0},1920,1080),null)
})
test('EOF is explained without guessing the cause; raw detail stays available',()=>{
  const failure=disconnect(new Error('EOF\n'),'VNC',t)
  assert.equal(failure.title,'VNC 连接已断开')
  assert.equal(failure.detail,'EOF')
  assert.match(failure.message,/连接已结束/)
  assert.doesNotMatch(failure.message,/崩溃|密码/)
  assert.equal(disconnect('Error: read frame: unexpected EOF','RDP',t).detail,'read frame: unexpected EOF')
  assert.equal(disconnect('RuntimeError: connection_closed: remote desktop ended','RDP',t).detail,'connection_closed: remote desktop ended')
})
test('unknown errors retain diagnostic information without exposing it as the heading',()=>{
  const failure=disconnect('Error: VNC 矩形越界','VNC',t)
  assert.equal(failure.detail,'VNC 矩形越界')
  assert.equal(failure.title,'VNC 连接已断开')
  assert.match(failure.message,/详细信息/)
})
const keysModule=new SourceTextModule(ts.transpileModule(await readFile(new URL('../src/desktopKeys.ts',import.meta.url),'utf8'),{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText)
await keysModule.link(()=>{throw new Error('unexpected dependency')});await keysModule.evaluate()
const {desktopCombo,isSystemCombo,comboAllowed}=keysModule.namespace
test('system combos are recognized and gated by policy',()=>{
 assert.equal(isSystemCombo({metaKey:false,altKey:true,ctrlKey:false,key:'Tab'}),true)
 assert.equal(isSystemCombo({metaKey:true,altKey:false,ctrlKey:false,key:'a'}),true)
 assert.equal(isSystemCombo({metaKey:false,altKey:false,ctrlKey:true,key:'Escape'}),true)
 assert.equal(isSystemCombo({metaKey:false,altKey:false,ctrlKey:true,key:'c'}),false)
 assert.equal(comboAllowed('fullscreen',false,true),false)
 assert.equal(comboAllowed('fullscreen',true,true),true)
 assert.equal(comboAllowed('remote',false,true),true)
 assert.equal(comboAllowed('local',true,true),false)
 assert.equal(comboAllowed('local',false,false),true)
})
test('SAS and special key sequences use protocol-correct codes',()=>{
 const sas=desktopCombo('RDP','sas')
 assert.deepEqual(sas.map(k=>[k.key,k.down,k.extended]),[[29,true,false],[56,true,false],[83,true,true],[83,false,true],[56,false,false],[29,false,false]])
 const vsas=desktopCombo('VNC','sas')
 assert.deepEqual(vsas.map(k=>k.key),[0xffe3,0xffe9,0xffff,0xffff,0xffe9,0xffe3])
 assert.deepEqual(desktopCombo('RDP','alttab').map(k=>k.key),[56,15,15,56])
 assert.deepEqual(desktopCombo('VNC','win').map(k=>k.key),[0xffeb,0xffeb])
 assert.deepEqual(desktopCombo('RDP','win').map(k=>[k.key,k.extended]),[[91,true],[91,true]])
})
test('clipboard auto-sync policy gates by protocol, preference and liveness',()=>{
  const {shouldAutoClipboard}=module.namespace
  const on={vncAutoClipboard:true,rdpAutoClipboard:true},off={vncAutoClipboard:false,rdpAutoClipboard:false}
  assert.equal(shouldAutoClipboard('RDP',on,true,true,false),true)
  assert.equal(shouldAutoClipboard('VNC',on,true,true,false),true)
  assert.equal(shouldAutoClipboard('RDP',off,true,true,false),false)
  assert.equal(shouldAutoClipboard('VNC',off,true,true,false),false)
  assert.equal(shouldAutoClipboard('RDP',on,false,true,false),false)
  assert.equal(shouldAutoClipboard('RDP',on,true,false,false),false)
  assert.equal(shouldAutoClipboard('RDP',on,true,true,true),false)
  assert.equal(shouldAutoClipboard('SSH',on,true,true,false),false)
})
