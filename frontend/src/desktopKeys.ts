// Physical IBM set-1 keys for RDP; VNC uses X11 keysyms.
const scan:Record<string,number>={Escape:1,Digit1:2,Digit2:3,Digit3:4,Digit4:5,Digit5:6,Digit6:7,Digit7:8,Digit8:9,Digit9:10,Digit0:11,Minus:12,Equal:13,Backspace:14,Tab:15,KeyQ:16,KeyW:17,KeyE:18,KeyR:19,KeyT:20,KeyY:21,KeyU:22,KeyI:23,KeyO:24,KeyP:25,BracketLeft:26,BracketRight:27,Enter:28,ControlLeft:29,KeyA:30,KeyS:31,KeyD:32,KeyF:33,KeyG:34,KeyH:35,KeyJ:36,KeyK:37,KeyL:38,Semicolon:39,Quote:40,Backquote:41,ShiftLeft:42,Backslash:43,KeyZ:44,KeyX:45,KeyC:46,KeyV:47,KeyB:48,KeyN:49,KeyM:50,Comma:51,Period:52,Slash:53,ShiftRight:54,NumpadMultiply:55,AltLeft:56,Space:57,CapsLock:58,F1:59,F2:60,F3:61,F4:62,F5:63,F6:64,F7:65,F8:66,F9:67,F10:68,NumLock:69,ScrollLock:70,Numpad7:71,Numpad8:72,Numpad9:73,NumpadSubtract:74,Numpad4:75,Numpad5:76,Numpad6:77,NumpadAdd:78,Numpad1:79,Numpad2:80,Numpad3:81,Numpad0:82,NumpadDecimal:83,F11:87,F12:88}
const extended:Record<string,number>={ControlRight:29,AltRight:56,NumpadEnter:28,NumpadDivide:53,Home:71,ArrowUp:72,PageUp:73,ArrowLeft:75,ArrowRight:77,End:79,ArrowDown:80,PageDown:81,Insert:82,Delete:83,MetaLeft:91,MetaRight:92,ContextMenu:93}
const keysyms:Record<string,number>={Backspace:0xff08,Tab:0xff09,Enter:0xff0d,Escape:0xff1b,Delete:0xffff,Home:0xff50,ArrowLeft:0xff51,ArrowUp:0xff52,ArrowRight:0xff53,ArrowDown:0xff54,PageUp:0xff55,PageDown:0xff56,End:0xff57,Insert:0xff63,Shift:0xffe1,Control:0xffe3,CapsLock:0xffe5,Meta:0xffeb,Alt:0xffe9,NumLock:0xff7f,ScrollLock:0xff14}
export function desktopKey(protocol:string,event:Pick<KeyboardEvent,'code'|'key'|'location'>):{key:number;extended:boolean}|undefined{
 if(protocol==='RDP'){const key=scan[event.code]||extended[event.code];return key?{key,extended:!!extended[event.code]}:undefined}
 let key=keysyms[event.key];if(/^F([1-9]|1[0-2])$/.test(event.key))key=0xffbd+Number(event.key.slice(1))
 if(['Shift','Control','Meta','Alt'].includes(event.key)&&event.location===2)key++
 if(!key&&[...event.key].length===1){key=event.key.codePointAt(0)!;if(key>255)key|=0x01000000}
 return key?{key,extended:false}:undefined
}

export type KeyPolicy='local'|'remote'|'fullscreen'
export function isSystemCombo(e:{metaKey:boolean;altKey:boolean;ctrlKey:boolean;key:string}):boolean{
 return e.metaKey||e.key==='Meta'||(e.altKey&&(e.key==='Tab'||e.key==='Escape'||e.key===' '))||(e.ctrlKey&&e.key==='Escape')
}
export function comboAllowed(policy:KeyPolicy,fullscreen:boolean,combo:boolean):boolean{
 if(!combo)return true
 return policy==='remote'||(policy==='fullscreen'&&fullscreen)
}
const K=(key:number,down:boolean,extended=false)=>({key,down,extended})
export function desktopCombo(protocol:string,name:'sas'|'alttab'|'win'|'ctrlesc'):{key:number;down:boolean;extended:boolean}[]{
 if(protocol==='RDP'){
  if(name==='sas')return[K(29,true),K(56,true),K(83,true,true),K(83,false,true),K(56,false),K(29,false)]
  if(name==='alttab')return[K(56,true),K(15,true),K(15,false),K(56,false)]
  if(name==='win')return[K(91,true,true),K(91,false,true)]
  return[K(29,true),K(1,true),K(1,false),K(29,false)]
 }
 if(name==='sas')return[K(0xffe3,true),K(0xffe9,true),K(0xffff,true),K(0xffff,false),K(0xffe9,false),K(0xffe3,false)]
 if(name==='alttab')return[K(0xffe9,true),K(0xff09,true),K(0xff09,false),K(0xffe9,false)]
 if(name==='win')return[K(0xffeb,true),K(0xffeb,false)]
 return[K(0xffe3,true),K(0xff1b,true),K(0xff1b,false),K(0xffe3,false)]
}
