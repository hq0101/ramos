'use strict';
const $ = id => document.getElementById(id);
const escapeHTML = value => String(value).replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
const protocols = {
  SSH: {port:22,icon:'>_',help:'正式版支持密码与私钥认证；终端旁可打开 SFTP 文件面板。'},
  RDP: {port:3389,icon:'▣',help:'正式版使用 openrdp，支持域账号、桌面画面与键鼠输入。'},
  VNC: {port:5900,icon:'▤',help:'正式版先验证 RFB 3.8 与 VNC Authentication；兼容性取决于服务端配置。'},
  Telnet: {port:23,icon:'>│',help:'Telnet 为明文协议，登录信息和内容不加密。正式连接前将明确提示。'},
  SFTP: {port:22,icon:'⇅',help:'正式版使用 SSH 安全传输，提供本地与远程双栏文件管理。'}
};
const profiles = [
  {id:'dev',name:'dev-api-01',host:'192.0.2.24',port:22,protocol:'SSH',username:'deploy',group:'开发环境'},
  {id:'win',name:'win-build-01',host:'192.0.2.48',port:3389,protocol:'RDP',username:'Administrator',group:'开发环境'},
  {id:'linux',name:'linux-desktop',host:'192.0.2.56',port:5900,protocol:'VNC',username:'',group:'开发环境'},
  {id:'prod',name:'prod-gateway',host:'198.51.100.10',port:22,protocol:'SSH',username:'ops',group:'生产环境'},
  {id:'files',name:'release-storage',host:'198.51.100.32',port:22,protocol:'SFTP',username:'release',group:'生产环境'},
  {id:'switch',name:'lab-switch-01',host:'203.0.113.8',port:23,protocol:'Telnet',username:'',group:'网络设备'}
];
const state = {active:'dev',tabs:['dev','win','files'],files:true,transfers:[],collapsed:new Set(),disconnected:new Set(),cleared:new Set(),paths:{},histories:{},protocol:'SSH'};
const profile = () => profiles.find(p => p.id === state.active);
const icon = p => `<span class="protocol-icon ${p.protocol.toLowerCase()}" aria-hidden="true">${protocols[p.protocol].icon}</span>`;
let toastTimer;
function toast(message) { $('toast').textContent = message; $('toast').hidden = false; clearTimeout(toastTimer); toastTimer = setTimeout(() => {$('toast').hidden = true;},4000); }
function renderConnections() {
  const query = $('search').value.toLowerCase().trim();
  const filtered = profiles.filter(p => [p.name,p.host,p.protocol,p.group].some(s => s.toLowerCase().includes(query)));
  $('connection-count').textContent = profiles.length;
  $('connections').innerHTML = ['开发环境','生产环境','网络设备'].map(group => {
    const rows = filtered.filter(p => p.group === group);
    if (!rows.length) return '';
    const collapsed = !query && state.collapsed.has(group);
    return `<section class="group"><button class="group-title" data-group="${group}" aria-expanded="${!collapsed}"><span>${collapsed?'›':'⌄'}</span>${group}<span class="count">${rows.length}</span></button>${collapsed?'':rows.map(p => `<button class="connection ${p.id===state.active?'active':''}" data-open="${p.id}" aria-label="打开 ${escapeHTML(p.name)} ${p.protocol}" ${p.id===state.active?'aria-current="true"':''}>${icon(p)}<span class="connection-copy"><strong>${escapeHTML(p.name)}</strong><small>${p.protocol} · ${escapeHTML(p.host)}</small></span>${state.tabs.includes(p.id)&&!state.disconnected.has(p.id)?'<span class="online-dot" aria-label="演示会话已打开"></span>':''}</button>`).join('')}</section>`;
  }).join('') || '<p class="empty-hint">没有匹配的连接</p>';
}
function openSession(id) { if(!state.tabs.includes(id))state.tabs.push(id); state.active=id; render(); }
function closeSession(id) {
  const index=state.tabs.indexOf(id); state.tabs=state.tabs.filter(tab=>tab!==id);
  if(state.active===id)state.active=state.tabs[Math.min(index,state.tabs.length-1)]||null;
  state.disconnected.delete(id); render();
}
function renderTabs() {
  $('tabs').innerHTML=state.tabs.map(id=>{
    const p=profiles.find(p=>p.id===id);
    return `<div class="tab ${id===state.active?'active':''}" role="presentation"><button class="tab-main" role="tab" id="tab-${id}" aria-selected="${id===state.active}" aria-controls="stage" data-open="${id}"><span class="tab-code">${p.protocol}</span><span>${escapeHTML(p.name)}</span></button><button class="tab-close" data-close="${id}" aria-label="关闭 ${escapeHTML(p.name)}">×</button></div>`;
  }).join('');
}
function terminalMarkup(p) {
  const telnet=p.protocol==='Telnet';
  const history=state.histories[p.id]||'';
  return `<section class="terminal" aria-label="${p.protocol} 终端演示"><div class="terminal-kicker"><span class="online-dot"></span> ${p.protocol} SESSION <span> / ${escapeHTML(p.name)}</span></div>${telnet?'<div class="notice">明文连接 · Telnet 不加密登录信息和会话内容</div>':''}<pre class="terminal-output">${telnet?'<span class="term-muted">Network device console · demo</span>\n\nConnection opened.\nTerminal type: xterm\nWindow size negotiation ready.\n':`<span class="term-muted">Welcome to Ubuntu 24.04 LTS (GNU/Linux x86_64)</span>\n\n<span class="term-green">${escapeHTML(p.username)}@${escapeHTML(p.name)}</span>:<span class="term-blue">~</span>$ systemctl status api-server\n<span class="term-green">●</span> api-server.service — API application\n     Loaded: loaded (/etc/systemd/system/api-server.service)\n     Active: <span class="term-green">active (running)</span>\n   Main PID: 1842 (api-server)\n\n<span class="term-muted">Oct 18 09:41:02</span> ${escapeHTML(p.name)} api-server[1842]: server ready\n<span class="term-muted">Oct 18 09:41:02</span> ${escapeHTML(p.name)} api-server[1842]: listening on :8080\n\n<span class="term-green">${escapeHTML(p.username)}@${escapeHTML(p.name)}</span>:<span class="term-blue">~</span>$ ls\n<span class="term-blue">apps/     backups/     configs/     logs/</span>\nREADME.md  deploy.sh\n`}</pre><pre class="terminal-output" id="terminal-history">${escapeHTML(history)}</pre><form class="term-prompt" id="terminal-form"><label for="terminal-input">${telnet?`${escapeHTML(p.name)}#`:`${escapeHTML(p.username)}@${escapeHTML(p.name)}:~$`}</label><input id="terminal-input" aria-label="演示命令输入" autocomplete="off" spellcheck="false"></form><p class="terminal-note">演示终端 · 输入 help、ls、pwd 或 clear 体验交互<br>此原型不会连接设备或执行系统命令。</p></section>`;
}
const remoteEntries=[{name:'apps',dir:true},{name:'backups',dir:true},{name:'configs',dir:true},{name:'logs',dir:true},{name:'README.md',size:'2.4 KB'},{name:'deploy.sh',size:'1.8 KB'}];
const localEntries=[{name:'releases',dir:true},{name:'configs',dir:true},{name:'fleetdeck.zip',size:'18.6 MB'},{name:'release-notes.md',size:'3.2 KB'}];
function filesMarkup(p,local=false) {
  const key=`${p.id}-${local?'local':'remote'}`;
  const path=state.paths[key]|| (local?'~/Downloads':`/home/${p.username||'demo'}`);
  const base=local?'~/Downloads':`/home/${p.username||'demo'}`;
  const entries=path===base?(local?localEntries:remoteEntries):[{name:'config.yaml',size:'1.2 KB'},{name:'notes.txt',size:'840 B'}];
  return `<aside class="files-panel" aria-label="${local?'本地':'远程'}文件演示"><div class="files-heading"><h2>${local?'本地文件':'远程文件'}</h2><span class="small-tag">${local?'LOCAL':'SFTP'}</span></div><div class="path">${escapeHTML(path)}</div><div class="file-list">${path!==base?`<button class="file-row" data-up="${key}" data-base="${escapeHTML(base)}"><span class="file-icon">↰</span><span class="file-name">上一级</span></button>`:''}${entries.map(file=>`<button class="file-row" ${file.dir?`data-folder="${file.name}" data-path-key="${key}" data-path="${escapeHTML(path)}"`:`data-transfer="${file.name}" data-direction="${local?'上传':'下载'}"`} aria-label="${file.dir?'打开目录':local?'模拟上传':'模拟下载'} ${file.name}"><span class="file-icon">${file.dir?'▱':'≡'}</span><span class="file-name">${file.name}</span><small>${file.dir?'—':file.size}</small></button>`).join('')}</div><div class="files-hint">${local?'演示位置 · 本地文件未被读取':'演示目录 · 点击文件模拟下载'}<br>${local?'点击文件可体验上传队列。':'正式版在此浏览远端文件。'}<button data-transfer="${local?'release-notes.md':'README.md'}" data-direction="${local?'上传':'下载'}">${local?'↑ 模拟上传':'↓ 模拟下载'}</button></div></aside>`;
}
function desktopMarkup(p) {
  const vnc=p.protocol==='VNC';
  return `<section class="desktop-view" aria-label="${p.protocol} 远程桌面示意"><div class="desktop-caption"><span>${p.protocol} · ${escapeHTML(p.name)}</span><span>画面示意 / 真实协议尚未接入</span></div><div class="remote-screen ${vnc?'vnc':''}"><div class="remote-label">${vnc?'LINUX WORKSPACE':'WINDOWS WORKSPACE'}</div><div class="remote-watermark">${vnc?'Linux':'Windows'}</div><div class="remote-window"><div class="remote-title"><span>${vnc?'系统信息':'服务器管理器'}</span><span aria-hidden="true">─ □ ×</span></div><div class="remote-body"><h2>${vnc?'开发桌面，随时就绪。':'构建环境，一目了然。'}</h2><p>${escapeHTML(p.name)} · 桌面布局示意</p><div class="remote-grid"><div><span>计算机名称</span><b>${escapeHTML(p.name)}</b></div><div><span>操作系统</span><b>${vnc?'Ubuntu 24.04':'Windows Server'}</b></div><div><span>连接方式</span><b>${p.protocol} / ${p.port}</b></div><div><span>演示分辨率</span><b>1920 × 1080</b></div><div><span>显示模式</span><b>适应窗口</b></div><div><span>输入设备</span><b>键盘与鼠标</b></div></div></div></div><div class="remote-taskbar"><span aria-hidden="true">▦</span><span>文件</span><span>终端</span><span>设置</span><span class="remote-clock">09:41 · 示例</span></div></div><div class="desktop-foot"><span>${vnc?'VNC 桌面视图':'RDP 桌面视图'} · 演示画面</span><span>正式版：焦点内的键鼠输入发送至远端</span></div></section>`;
}
function renderStage() {
  const p=profile();
  if(!p){
    $('stage').removeAttribute('aria-labelledby');
    $('stage').innerHTML='<div class="blank"><span class="brandmark">&gt;_</span><h2>你的下一次连接，从这里开始。</h2><p>从左侧选择设备，或新建一个连接。</p><button class="button primary" data-new>＋ 新建连接</button></div>';
    $('session-identity').textContent='个人工作区';$('session-actions').innerHTML='';$('connection-status').textContent='没有打开的会话';$('session-meta').textContent='';return;
  }
  $('stage').setAttribute('aria-labelledby',`tab-${p.id}`);
  $('session-identity').innerHTML=`<b>${escapeHTML(p.username?p.username+'@':'')}${escapeHTML(p.host)}</b>:${p.port} <span> / ${p.protocol}</span>`;
  const disconnected=state.disconnected.has(p.id);
  $('session-actions').innerHTML=`${p.protocol==='SSH'?`<button class="tool-button ${state.files?'selected':''}" data-files ${disconnected?'disabled':''}>▱ 文件面板</button>`:''}${['RDP','VNC'].includes(p.protocol)?'<button class="tool-button" data-demo-keys>⌨ 发送组合键</button>':''}<button class="tool-button" data-disconnect>${disconnected?'↻ 重新连接':'⏻ 断开'}</button>`;
  $('connection-status').textContent=disconnected?'○ 已断开 · 演示':'● 演示会话';
  $('session-meta').textContent=['SSH','Telnet'].includes(p.protocol)?`${p.protocol} · UTF-8`:p.protocol==='SFTP'?'SFTP · 文件工作区':`${p.protocol} · 适应窗口`;
  if(disconnected){$('stage').innerHTML='<div class="blank"><h2>会话已断开</h2><p>连接配置仍在连接库中，可以重新打开。</p><button class="button primary" data-disconnect>重新连接演示会话</button></div>';return;}
  if(p.protocol==='SSH'||p.protocol==='Telnet')$('stage').innerHTML=terminalMarkup(p)+(p.protocol==='SSH'&&state.files?filesMarkup(p):'');
  else if(p.protocol==='SFTP')$('stage').innerHTML=`<div class="file-workspace">${filesMarkup(p,true)}${filesMarkup(p)}</div>`;
  else $('stage').innerHTML=desktopMarkup(p);
  if(state.cleared.has(p.id)&&$('stage').querySelector('.terminal-output'))$('stage').querySelector('.terminal-output').textContent='';
}
function renderTransfers() {
  $('transfer-count').textContent=state.transfers.length;
  $('transfer-badge').textContent=state.transfers.filter(t=>t.progress<100&&!t.cancelled).length;
  $('transfer-list').innerHTML=state.transfers.map(t=>`<div class="transfer-row"><span class="term-green">${t.direction==='上传'?'↑':'↓'}</span><div class="transfer-name"><strong>${escapeHTML(t.name)}</strong><small>${escapeHTML(t.host)} · 模拟${t.direction}</small></div><progress max="100" value="${t.progress}" aria-label="${escapeHTML(t.name)} 模拟进度"></progress><span class="transfer-state">${t.cancelled?'已取消':t.progress===100?'模拟完成':`${t.progress}%`}</span>${t.progress<100&&!t.cancelled?`<button class="icon-button" data-cancel-transfer="${t.id}" aria-label="取消 ${escapeHTML(t.name)} 模拟传输">×</button>`:'<span style="width:30px"></span>'}</div>`).join('')||'<p class="empty-hint">暂无传输任务 · 在文件面板点击文件体验模拟传输</p>';
}
function render(){renderConnections();renderTabs();renderStage();renderTransfers();}
function setProtocol(value) {
  const previous=state.protocol;state.protocol=value;
  const form=$('connect-form');
  if(Number(form.elements.port.value)===protocols[previous].port||!form.elements.port.value)form.elements.port.value=protocols[value].port;
  $('protocol-options').innerHTML=Object.keys(protocols).map(p=>`<button type="button" class="protocol-choice" data-protocol="${p}" aria-pressed="${p===value}">${p}</button>`).join('');
  $('username-field').hidden=['Telnet','VNC'].includes(value);
  $('protocol-help').textContent=protocols[value].help;
  $('protocol-help').classList.toggle('warning',value==='Telnet');
}
function openDialog(){$('connect-form').reset();state.protocol='SSH';setProtocol('SSH');$('connect-dialog').showModal();}
function transfer(name,direction) {
  const p=profile();if(!p)return;
  const task={id:String(Date.now()),name,direction,host:p.name,progress:0,cancelled:false};
  state.transfers.push(task);$('transfers').hidden=false;renderTransfers();
  const timer=setInterval(()=>{if(task.cancelled){clearInterval(timer);return;}task.progress=Math.min(100,task.progress+8);renderTransfers();if(task.progress===100)clearInterval(timer);},350);
}
$('connections').addEventListener('click',event=>{
  const group=event.target.closest('[data-group]');if(group){state.collapsed.has(group.dataset.group)?state.collapsed.delete(group.dataset.group):state.collapsed.add(group.dataset.group);renderConnections();}
});
document.addEventListener('click',event=>{
  const el=event.target.closest('button');if(!el)return;
  if(el.dataset.open)openSession(el.dataset.open);
  if(el.dataset.close)closeSession(el.dataset.close);
  if(el.hasAttribute('data-new'))openDialog();
  if(el.dataset.protocol)setProtocol(el.dataset.protocol);
  if(el.hasAttribute('data-files')){state.files=!state.files;renderStage();}
  if(el.hasAttribute('data-disconnect')){const id=state.active;state.disconnected.has(id)?state.disconnected.delete(id):state.disconnected.add(id);render();}
  if(el.hasAttribute('data-demo-keys'))toast('组合键菜单设计：Ctrl + Alt + Del / Win / 释放全部按键。原型不发送输入。');
  if(el.dataset.folder){state.paths[el.dataset.pathKey]=`${el.dataset.path}/${el.dataset.folder}`;renderStage();}
  if(el.dataset.up){state.paths[el.dataset.up]=el.dataset.base;renderStage();}
  if(el.dataset.transfer)transfer(el.dataset.transfer,el.dataset.direction);
  if(el.dataset.cancelTransfer){const task=state.transfers.find(t=>t.id===el.dataset.cancelTransfer);if(task){task.cancelled=true;renderTransfers();}}
});
$('stage').addEventListener('submit',event=>{
  if(event.target.id!=='terminal-form')return;event.preventDefault();
  const p=profile(),input=$('terminal-input'),command=input.value.trim();
  if(command==='clear'){state.cleared.add(p.id);state.histories[p.id]='';$('stage').querySelector('.terminal-output').textContent='';$('terminal-history').textContent='';}
  else{
    const response=command==='help'?'演示命令：help / ls / pwd / clear。所有输出均为本地示例。':command==='ls'?'apps/  backups/  configs/  logs/  README.md  deploy.sh':command==='pwd'?`/home/${p.username||'demo'}`:command?`原型未执行命令：${command}。输入 help 查看演示命令。`:'';
    state.histories[p.id]=(state.histories[p.id]||'')+`${p.protocol==='Telnet'?'#':'$'} ${command}\n${response}\n`;
    $('terminal-history').textContent=state.histories[p.id];
  }
  input.value='';input.scrollIntoView({block:'nearest'});
});
$('search').addEventListener('input',renderConnections);
$('new-connection').addEventListener('click',openDialog);$('add-tab').addEventListener('click',openDialog);
$('close-dialog').addEventListener('click',()=>$('connect-dialog').close());$('cancel-dialog').addEventListener('click',()=>$('connect-dialog').close());
$('connect-form').addEventListener('submit',event=>{
  event.preventDefault();const data=new FormData(event.target),host=data.get('host').trim(),name=data.get('name').trim();
  if(!name||!host||/[\s/@?#]/.test(host)){toast('请输入名称和主机名或 IP 地址，不要填写 URL、账号或密码。');return;}
  const id=`new-${Date.now()}`;
  profiles.push({id,name,host,port:Number(data.get('port')),protocol:state.protocol,username:['VNC','Telnet'].includes(state.protocol)?'':data.get('username').trim(),group:data.get('group')});
  $('search').value='';state.collapsed.delete(data.get('group'));$('connect-dialog').close();openSession(id);toast('已创建演示连接；刷新页面后清除。');
});
$('theme').addEventListener('click',()=>{const light=document.documentElement.dataset.theme!=='light';document.documentElement.dataset.theme=light?'light':'dark';$('theme').setAttribute('aria-label',light?'切换深色主题':'切换浅色主题');});
$('toggle-transfers').addEventListener('click',()=>{$('transfers').hidden=!$('transfers').hidden;});$('hide-transfers').addEventListener('click',()=>{$('transfers').hidden=true;});
$('tabs').addEventListener('keydown',event=>{if(!['ArrowLeft','ArrowRight'].includes(event.key))return;event.preventDefault();const offset=event.key==='ArrowRight'?1:-1,index=state.tabs.indexOf(state.active);openSession(state.tabs[(index+offset+state.tabs.length)%state.tabs.length]);$(`tab-${state.active}`).focus();});
document.querySelector('.brand').addEventListener('click',event=>{event.preventDefault();openSession('dev');});
render();
