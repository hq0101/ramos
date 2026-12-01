import type {ConnectionInput,Protocol} from './types'
export type ImportAction='add'|'skip'|'replace'|'copy'
export interface BackupInfo {id:string;createdAt:string;size:number;reason:string}
export interface ImportRow {id:string;name:string;protocol:Protocol;address:string;group:string;jumpName:string;conflict:string;existingID:string;existingName:string;existingAddress:string;canReplace:boolean;profile:ConnectionInput;existingProfile?:ConnectionInput}
export interface ConfigurationPreview {token:string;kind:string;filename:string;rows:ImportRow[];hasPreferences:boolean;currentCount:number;credentialCount:number}
export interface ConfigurationResult {counts:{added:number;replaced:number;skipped:number};backup:BackupInfo;restored:boolean}
export function defaultImportActions(rows:ImportRow[]):Record<string,ImportAction>{return Object.fromEntries(rows.map(row=>[row.id,row.conflict?'skip':'add']))}
export function importCounts(rows:ImportRow[],actions:Record<string,ImportAction>){return rows.reduce((counts,row)=>{const action=actions[row.id];if(action==='add'||action==='copy')counts.added++;else if(action==='replace')counts.replaced++;else counts.skipped++;return counts},{added:0,replaced:0,skipped:0})}
export function profileDetails(p:ConnectionInput,t:(key:string,named?:Record<string,unknown>)=>string):[string,string][]{
 const fields:[string,string][]=[[t('configuration.field.protocol'),p.protocol],[t('configuration.field.nameGroup'),p.name+' / '+p.group]]
 if(p.protocol==='Serial'&&p.serial){fields.push([t('configuration.field.device'),p.serial.device],[t('configuration.field.serialParams'),t('configuration.serialParams',{baud:p.serial.baudRate,dataBits:p.serial.dataBits,stopBits:p.serial.stopBits,parity:p.serial.parity})]);return fields}
 fields.push([t('configuration.field.hostPort'),`${p.host} : ${p.port}`],[t('configuration.field.username'),p.username||'—'])
 if(p.domain)fields.push([t('configuration.field.domain'),p.domain])
 if(p.protocol==='FTPS')fields.push([t('configuration.field.tlsMode'),p.ftpsMode==='implicit'?t('configuration.implicitTls'):t('configuration.explicitTls')])
 if(p.protocol==='RDP')fields.push([t('configuration.field.desktopSize'),p.desktopWidth?`${p.desktopWidth} × ${p.desktopHeight}`:t('configuration.desktopSizeAuto')])
 fields.push([t('configuration.field.jump'),p.jumpProfileID||t('configuration.directConnect')])
 for(const [i,tunnel]of(p.tunnels||[]).entries())fields.push([t('configuration.field.tunnel',{index:i+1}),`${t('configuration.tunnelKind.'+tunnel.kind)} · ${tunnel.bindHost}:${tunnel.bindPort}${tunnel.kind==='dynamic'?'':` → ${tunnel.targetHost}:${tunnel.targetPort}`}`])
 return fields
}
