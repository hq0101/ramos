export type DesktopViewMode = 'fit' | 'original'

// CSS pixels only: changing the view must never resize the backing framebuffer.
export function desktopDisplaySize(width:number,height:number,availableWidth:number,availableHeight:number,mode:DesktopViewMode) {
  if (width<=0||height<=0) return {width:0,height:0}
  if (mode==='original') return {width,height}
  if (availableWidth<=0||availableHeight<=0) return {width:0,height:0}
  const scale=Math.min(availableWidth/width,availableHeight/height)
  return {width:Math.floor(width*scale),height:Math.floor(height*scale)}
}

export function desktopPoint(x:number,y:number,rect:{left:number;top:number;width:number;height:number},width:number,height:number) {
  if (rect.width<=0||rect.height<=0||width<=0||height<=0) return null
  return {
    x:Math.max(0,Math.min(width-1,Math.floor((x-rect.left)*width/rect.width))),
    y:Math.max(0,Math.min(height-1,Math.floor((y-rect.top)*height/rect.height))),
  }
}

export function shouldAutoClipboard(protocol:string,values:{vncAutoClipboard:boolean;rdpAutoClipboard:boolean},active:boolean,received:boolean,disconnected:boolean):boolean{
 if(!active||!received||disconnected)return false
 if(protocol==='VNC')return values.vncAutoClipboard
 if(protocol==='RDP')return values.rdpAutoClipboard
 return false
}
export function desktopDisconnect(error:unknown,protocol:string,t:(key:string,named?:Record<string,unknown>)=>string) {
  const detail=(error instanceof Error?error.message:String(error??'')).replace(/^(?:Error:\s*)+/,'').replace(/^RuntimeError:\s*/,'').trim()
  const eof=/(?:^|:\s*)(?:unexpected )?EOF$/i.test(detail)
  return {
    title:t('desktop.disconnectedTitle',{protocol}),
    message:eof?t('desktop.disconnectedEof'):t('desktop.disconnectedGeneric'),
    detail:detail||t('desktop.sessionEnded'),
  }
}
