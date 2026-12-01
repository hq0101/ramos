import type { AppInfo, ConnectionInput, ConnectionProfile, ProtocolInfo } from './types'
import { protocolDefaults } from './types'
import {
  GetAppInfo, ListConnections, ListProtocols, SaveConnectionWithCredential, GetCredentialStatus,
  ListLocalShells, OpenLocalTerminal, ReadTerminal, WriteTerminal, ResizeTerminal, CloseTerminal,
  ProbeRemoteIdentity, ConnectRemote, CancelRemoteConnect, PendingRemoteChallenge, RespondRemoteChallenge, CloseRemote, ListLocalFiles, ListRemoteFiles,
  StartFileTransfer, ListFileTransfers, CancelFileTransfer,
  GetDesktopTransport, SendDesktopInput,
  GetZmodemStatus, ChooseZmodemFiles, CancelZmodem,
  DeleteConnection, OpenSessionFiles, GetFileStatus, FileOperation,
  ChoosePrivateKey, ListSerialPorts,
  ListConfigurationBackups, CreateConfigurationBackup, ExportConfiguration, PreviewConfigurationImport,
  PreviewConfigurationRestore, ApplyConfigurationPreview, DiscardConfigurationPreview,
  RetryFileTransfer, DesktopClipboard, SetLocalClipboard, StartTerminalLog, StopTerminalLog, ChooseTerminalLogPath, SaveImage, ListGroups, SaveGroups,
  GetDiagnostics, ExportDiagnostics, GetPreferences, SavePreferences,
} from '../bindings/ramos/app'
import type * as connection from '../bindings/ramos/internal/connection/models'
import type { CredentialUpdate, CredentialStatus, ConnectionSaveResult } from './types'
import type { LocalOptions, LocalShell } from './types'
import type { RemoteRequest } from './types'
import type { SerialPortInfo } from './types'
import type { BackupInfo, ConfigurationPreview, ConfigurationResult, ImportAction } from './configuration'
import { defaultPreferences } from './preferences'
import type { Preferences, PreferenceSnapshot } from './preferences'

// v3 bindings expose plain interfaces; fill required defaults at the boundary.
const toInput = (input: ConnectionInput): connection.Input => ({
  ...input,
  protocol: input.protocol as connection.Protocol,
  desktopWidth: input.desktopWidth ?? 0,
  desktopHeight: input.desktopHeight ?? 0,
})

export const openSessionFiles = OpenSessionFiles
export const getFileStatus = GetFileStatus
export const fileOperation = FileOperation
export async function deleteConnection(id: string) { if (isDesktop) return DeleteConnection(id); previewConnections = previewConnections.filter(p => p.id !== id); return '' }
export const getZmodemStatus = GetZmodemStatus
export const chooseZmodemFiles = ChooseZmodemFiles
export const cancelZmodem = CancelZmodem
export const getDesktopTransport = GetDesktopTransport
export const sendDesktopInput = SendDesktopInput
export const probeRemoteIdentity = (id: string, input: ConnectionInput) => ProbeRemoteIdentity(id, toInput(input))
export async function connectRemote(request: RemoteRequest) {
  if (!isDesktop) throw new Error('api.desktopOnly.connect')
  return ConnectRemote({
    useSavedCredential: request.useSavedCredential ?? false,
    requestID: request.requestID,
    profile: toInput(request.profile),
    credentials: {...request.credentials, interactive: request.credentials.interactive ?? false},
    remember: request.remember,
    identityDecision: request.identityDecision ?? '',
    cols: request.cols,
    rows: request.rows,
    desktopWidth: request.desktopWidth ?? 0,
    desktopHeight: request.desktopHeight ?? 0,
  })
}
export const cancelRemoteConnect = CancelRemoteConnect
export const pendingRemoteChallenge = PendingRemoteChallenge
export const respondRemoteChallenge = RespondRemoteChallenge
export const closeRemote = CloseRemote
export async function listLocalFiles(dir: string) { const d = await ListLocalFiles(dir); return {path: d.path, entries: d.entries ?? []} }
export async function listRemoteFiles(id: string, dir: string) { const d = await ListRemoteFiles(id, dir); return {path: d.path, entries: d.entries ?? []} }
export const startFileTransfer = StartFileTransfer
export async function listFileTransfers(id: string) { return (await ListFileTransfers(id)) ?? [] }
export const cancelFileTransfer = CancelFileTransfer

export async function listLocalShells(): Promise<LocalShell[]> { return isDesktop ? (await ListLocalShells() ?? []) : [] }
export async function openLocalTerminal(options: LocalOptions) { if (!isDesktop) throw new Error('api.desktopOnly.local'); return OpenLocalTerminal(options) }
export const startTerminalLog = StartTerminalLog
export const stopTerminalLog = StopTerminalLog
export const chooseTerminalLogPath = ChooseTerminalLogPath
export const saveImage = SaveImage
export async function listGroups(): Promise<string[]> { return (await ListGroups()) ?? [] }
export const saveGroups = SaveGroups
export const readTerminal = ReadTerminal
export const writeTerminal = WriteTerminal
export const resizeTerminal = ResizeTerminal
export const closeTerminal = CloseTerminal

// Browser preview is deliberately ephemeral and never opens network sessions.
export const isDesktop = Boolean((window as unknown as { _wails?: unknown })._wails)
const samples: ConnectionProfile[] = [
  {id:'sample-ssh',name:'dev-api-01',protocol:'SSH',host:'192.0.2.24',port:22,username:'deploy',domain:'',group:'开发环境',updatedAt:''},
  {id:'sample-rdp',name:'win-build-01',protocol:'RDP',host:'192.0.2.48',port:3389,username:'Administrator',domain:'',group:'开发环境',updatedAt:''},
  {id:'sample-vnc',name:'linux-desktop',protocol:'VNC',host:'192.0.2.56',port:5900,username:'',domain:'',group:'开发环境',updatedAt:''},
  {id:'sample-sftp',name:'release-storage',protocol:'SFTP',host:'198.51.100.32',port:22,username:'release',domain:'',group:'生产环境',updatedAt:''},
  {id:'sample-telnet',name:'lab-switch-01',protocol:'Telnet',host:'203.0.113.8',port:23,username:'',domain:'',group:'网络设备',updatedAt:''}
]
let previewConnections = [...samples]
export async function getAppInfo(): Promise<AppInfo> {
  return isDesktop ? GetAppInfo() : {name:'Ramos',version:'0.1.0',platform:'browser-preview',goVersion:'—',storageReady:false,protocolConnectionsReady:false}
}
export async function listProtocols(): Promise<ProtocolInfo[]> {
  return isDesktop ? await ListProtocols() as ProtocolInfo[] : protocolDefaults
}
export async function listConnections(): Promise<ConnectionProfile[]> {
  return isDesktop ? await ListConnections() as ConnectionProfile[] : [...previewConnections]
}
export async function getCredentialStatus(input: ConnectionInput): Promise<CredentialStatus> {
  return isDesktop ? GetCredentialStatus(toInput(input)) : {available:false,method:'',scope:''}
}
export async function saveConnection(input: ConnectionInput, update?: CredentialUpdate): Promise<ConnectionSaveResult> {
  if (isDesktop) return await SaveConnectionWithCredential(toInput(input), update || {action:'keep',scope:'session',secret:{method:'password',password:'',privateKey:'',passphrase:''}}) as ConnectionSaveResult
  if (update?.action === 'replace') throw new Error('api.desktopOnly.credential')
  const profile = {...input, id: input.id || crypto.randomUUID(), updatedAt: new Date().toISOString()}
  previewConnections = [...previewConnections.filter(p => p.id !== profile.id), profile]
  return {profile, credential:{available:false,method:'',scope:''}, warning:''}
}

export async function choosePrivateKey() { if (!isDesktop) throw new Error('api.desktopOnly.privateKey'); return ChoosePrivateKey() }

export async function listSerialPorts(): Promise<SerialPortInfo[]> { return isDesktop ? (await ListSerialPorts() ?? []) : [] }

export async function listConfigurationBackups(): Promise<BackupInfo[]> { return (await ListConfigurationBackups()) ?? [] }
export async function createConfigurationBackup(): Promise<BackupInfo> { return CreateConfigurationBackup() }
export const exportConfiguration = ExportConfiguration
export async function previewConfigurationImport(): Promise<ConfigurationPreview> { return await PreviewConfigurationImport() as ConfigurationPreview }
export async function previewConfigurationRestore(id: string): Promise<ConfigurationPreview> { return await PreviewConfigurationRestore(id) as ConfigurationPreview }
export async function applyConfigurationPreview(token: string, actions: Record<string, ImportAction>, preferences: boolean): Promise<ConfigurationResult> { return ApplyConfigurationPreview(token, Object.entries(actions).map(([id, action]) => ({id, action})), preferences) }
export const discardConfigurationPreview = DiscardConfigurationPreview

export const retryFileTransfer = RetryFileTransfer

export const desktopClipboard = DesktopClipboard
export const setLocalClipboard = SetLocalClipboard

export const getDiagnostics = GetDiagnostics
export const exportDiagnostics = ExportDiagnostics

let previewPreferences: PreferenceSnapshot = {revision: 0, values: defaultPreferences()}
export async function getPreferences(): Promise<PreferenceSnapshot> {
  return isDesktop ? await GetPreferences() as PreferenceSnapshot : structuredClone(previewPreferences)
}
export async function savePreferences(values: Preferences, revision: number): Promise<PreferenceSnapshot> {
  if (isDesktop) return await SavePreferences(values, revision) as PreferenceSnapshot
  if (revision !== previewPreferences.revision) throw new Error('preferences.errors.conflict')
  previewPreferences = {revision: revision + 1, values: {...values}}
  return structuredClone(previewPreferences)
}