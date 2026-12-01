export type Protocol = 'SSH' | 'RDP' | 'VNC' | 'Telnet' | 'SFTP' | 'Serial' | 'FTP' | 'FTPS'
// Internal sentinels, never translated: UNGROUPED is persisted in profiles,
// DISCONNECTED_BY_USER marks sessions closed locally, LOCAL_PROTOCOL tags local tabs.
export const UNGROUPED = '未分组'
export const LOCAL_PROTOCOL = 'Local'
export const DISCONNECTED_BY_USER = 'disconnected-by-user'
export interface SerialOptions {device:string;baudRate:number;dataBits:number;stopBits:string;parity:string;flowControl:string}
export interface SerialPortInfo {device:string;name:string;description:string}
export interface Tunnel {id:string;name:string;kind:'local'|'remote'|'dynamic';bindHost:string;bindPort:number;targetHost:string;targetPort:number}
export const defaultSerial=():SerialOptions=>({device:'',baudRate:115200,dataBits:8,stopBits:'1',parity:'none',flowControl:'none'})
export const isFileProtocol=(protocol:Protocol)=>['SFTP','FTP','FTPS'].includes(protocol)
export const usesCredentials=(protocol:Protocol)=>!['Serial','Telnet'].includes(protocol)
export const connectionAddress=(p:ConnectionInput)=>p.protocol==='Serial'?(p.serial?.device||p.host):`${p.host.includes(':')?'['+p.host+']':p.host}:${p.port}`
export interface LocalShell { id:string; name:string; path:string }
export interface LocalOptions { shell:string; directory:string; env:Record<string,string>; cols:number; rows:number }
export interface LocalSession { id:string; name:string; directory:string; state:'starting'|'running'|'exited'|'failed'; detail:string; options?:LocalOptions; instance?:number }
export interface RemoteSession extends LocalSession { protocol:Protocol; address:string; profileID:string; profile:ConnectionProfile; pending?:boolean; slot:string }
export interface ServerIdentity { address:string;algorithm:string;fingerprint:string;known:boolean;changed:boolean;previous:string;subject:string;notBefore:string;notAfter:string }
export interface InteractiveQuestion { text:string;echo:boolean }
export interface InteractiveChallenge { name:string;instruction:string;questions:InteractiveQuestion[]|null }
export interface TermOverride { fontSize?: number; fontFamily?: string; lineHeight?: number; cursorStyle?: string; cursorBlink?: boolean; scrollback?: number }
export interface RemoteCredentials { password:string;privateKey:string;passphrase:string;fingerprint:string;interactive?:boolean }
export interface RemoteRequest { requestID:string;profile:ConnectionProfile;credentials:RemoteCredentials;useSavedCredential?:boolean;remember:boolean;identityDecision?:'once'|'replace';cols:number;rows:number;desktopWidth?:number;desktopHeight?:number }
export interface CredentialSecret {method:'password'|'key';password:string;privateKey:string;passphrase:string}
export interface CredentialUpdate {action:'keep'|'replace'|'remove';scope:'session'|'system';secret:CredentialSecret}
export interface CredentialStatus {available:boolean;method:string;scope:string}
export interface ConnectionSaveResult {profile:ConnectionProfile;credential:CredentialStatus;warning:string}
export interface FileEntry {name:string;size:number;directory:boolean;link:boolean;modified:string}
export interface FileDirectory {path:string;entries:FileEntry[]}
export interface FileTransfer {id:string;name:string;direction:string;bytes:number;total:number;state:string;error:string;local?:string;remote?:string;canRetry?:boolean;files?:number;completedFiles?:number}
export interface DesktopInput {kind:string;x:number;y:number;button:number;down:boolean;key:number;extended:boolean;delta:number;text:string}
export interface ConnectionInput {
  id: string
  name: string
  protocol: Protocol
  host: string
  port: number
  username: string
  domain: string
  group: string
  desktopWidth?:number
  desktopHeight?:number
  serial?:SerialOptions
  jumpProfileID?:string
  tunnels?:Tunnel[]
  ftpsMode?:string
  note?: string
  term?: TermOverride
}
export interface ConnectionProfile extends ConnectionInput { updatedAt: string }
export interface ProtocolInfo { id: Protocol; port: number; view: string; ready: boolean }
export interface AppInfo {
  name: string; version: string; platform: string; goVersion: string
  storageReady: boolean; protocolConnectionsReady: boolean
}
export const protocolLabels: Record<Protocol,string> = { SSH:'protocol.SSH',RDP:'protocol.RDP',VNC:'protocol.VNC',Telnet:'protocol.Telnet',SFTP:'protocol.SFTP',Serial:'protocol.Serial',FTP:'protocol.FTP',FTPS:'protocol.FTPS' }
export const protocolIcons = { SSH:'ssh',RDP:'rdp',VNC:'vnc',Telnet:'telnet',SFTP:'sftp',Serial:'serial',FTP:'ftp',FTPS:'ftps' } as const satisfies Record<Protocol,string>
export const protocolDefaults: ProtocolInfo[] = [
  {id:'SSH',port:22,view:'terminal',ready:false},
  {id:'RDP',port:3389,view:'desktop',ready:false},
  {id:'VNC',port:5900,view:'desktop',ready:false},
  {id:'Telnet',port:23,view:'terminal',ready:false},
  {id:'SFTP',port:22,view:'files',ready:false},
  {id:'Serial',port:0,view:'terminal',ready:false},
  {id:'FTP',port:21,view:'files',ready:false},
  {id:'FTPS',port:21,view:'files',ready:false}
]
