// Test-only entry: real workbench with in-memory sample data, no desktop backend.
// This file is never imported by the production entry.
import {createApp,h} from 'vue'
import {i18n} from '../src/i18n'
import {createPinia} from 'pinia'
import App from '../src/App.vue'
import {useWorkspace} from '../src/stores/workspace'
import type {ConnectionProfile} from '../src/types'
import '../src/styles.css'

const pinia=createPinia(),store=useWorkspace(pinia)
const samples:ConnectionProfile[]=[
  {id:'fixture-api',name:'dev-api-01',protocol:'SSH',host:'192.0.2.24',port:22,username:'test',domain:'',group:'开发环境',updatedAt:''},
  {id:'fixture-rdp',name:'win-build-01',protocol:'RDP',host:'192.0.2.48',port:3389,username:'test',domain:'',group:'开发环境',updatedAt:''},
  {id:'fixture-sftp',name:'release-storage',protocol:'SFTP',host:'198.51.100.32',port:22,username:'test',domain:'',group:'生产环境',updatedAt:''},
]
store.initialize=async()=>{store.loading=false}
function scenario(flat:boolean){store.profiles=samples.map(p=>({...p,group:flat?'未分组':p.group}));store.activeID=null;store.tabs=[]}
scenario(false)
createApp({setup:()=>()=>h('div',[
  h('div',{class:'fixture-bar'},[
    h('span','分组交互验证 · 内存示例'),
    h('button',{onClick:()=>scenario(false)},'多个分组'),
    h('button',{onClick:()=>scenario(true)},'仅未分组'),
  ]),h(App)
])}).use(pinia).use(i18n).mount('#app')
