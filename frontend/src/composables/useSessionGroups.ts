import {computed,reactive,watch,type Ref} from 'vue'
import type {ConnectionProfile} from '../types'
import {UNGROUPED} from '../types'

export interface SessionGroupNode{path:string;label:string;items:ConnectionProfile[];children:SessionGroupNode[];total:number}
export type SessionTreeRow={kind:'group';node:SessionGroupNode;depth:number}|{kind:'profile';profile:ConnectionProfile;depth:number}

const segments=(group:string)=>group.split('/').map(part=>part.trim()).filter(Boolean)
export const groupPath=(group:string)=>segments(group).join('/')||UNGROUPED

export const groupMembers=(profiles:ConnectionProfile[],path:string)=>profiles.filter(p=>{const g=groupPath(p.group);return g===path||g.startsWith(path+'/')})
export function renamedGroup(profiles:ConnectionProfile[],oldPath:string,newLabel:string){
  const label=newLabel.trim(),parent=oldPath.includes('/')?oldPath.slice(0,oldPath.lastIndexOf('/')):''
  const next=parent?parent+'/'+label:label
  return groupMembers(profiles,oldPath).map(profile=>{const g=groupPath(profile.group);return {profile,group:g===oldPath?next:next+g.slice(oldPath.length)}})
}

export function useSessionGroups(profiles:()=>ConnectionProfile[],search:Ref<string>,emptyGroups:()=>string[]=()=>[]){
  const query=computed(()=>search.value.trim().toLowerCase())
  const searching=computed(()=>query.value.length>0)
  const collapsed=reactive(new Set<string>()),searchCollapsed=reactive(new Set<string>())
  const allTree=computed(()=>{
    const roots:SessionGroupNode[]=[],byPath=new Map<string,SessionGroupNode>()
    const ensure=(path:string,label:string,siblings:SessionGroupNode[])=>{
      let node=byPath.get(path)
      if(!node){node={path,label,items:[],children:[],total:0};byPath.set(path,node);siblings.push(node)}
      return node
    }
    for(const path of emptyGroups()){
      const parts=segments(path)
      let siblings=roots,parent=''
      for(const part of parts){const p=parent?parent+'/'+part:part;ensure(p,part,siblings);siblings=byPath.get(p)!.children;parent=p}
    }
    for(const path of emptyGroups()){
      const parts=segments(path)
      let siblings=roots,parent=''
      for(const part of parts){const pp=parent?parent+'/'+part:part;ensure(pp,part,siblings);siblings=byPath.get(pp)!.children;parent=pp}
    }
    for(const profile of profiles()){
      const parts=segments(profile.group)
      if(!parts.length){ensure(UNGROUPED,UNGROUPED,roots).items.push(profile);continue}
      let siblings=roots,parent='',node:SessionGroupNode|undefined
      for(const part of parts){const path=parent?parent+'/'+part:part;node=ensure(path,part,siblings);siblings=node.children;parent=path}
      node!.items.push(profile)
    }
    const sum=(node:SessionGroupNode):number=>{node.total=node.items.length+node.children.reduce((n,child)=>n+sum(child),0);return node.total}
    roots.forEach(sum)
    return roots
  })
  // Use the entire library, not search results, to decide whether grouping is redundant.
  const flat=computed(()=>allTree.value.length===1&&allTree.value[0]?.path===UNGROUPED)
  const tree=computed(()=>{
    if(!searching.value)return allTree.value
    const filter=(nodes:SessionGroupNode[]):SessionGroupNode[]=>nodes.flatMap(node=>{
      const items=node.items.filter(p=>[p.name,p.host,p.protocol,node.path].some(value=>value.toLowerCase().includes(query.value)))
      const children=filter(node.children)
      const selfMatch=node.path.toLowerCase().includes(query.value)
      return items.length||children.length||selfMatch?[{...node,items,children}]:[]
    })
    return filter(allTree.value)
  })
  // A new search starts expanded; browsing state is untouched by search toggles.
  watch(query,()=>searchCollapsed.clear(),{flush:'sync'})
  const isExpanded=(path:string)=>flat.value||!(searching.value?searchCollapsed:collapsed).has(path)
  function toggle(path:string){const state=searching.value?searchCollapsed:collapsed;if(state.has(path))state.delete(path);else state.add(path)}
  function expandAll(){(searching.value?searchCollapsed:collapsed).clear()}
  function collapseAll(){
    const state=searching.value?searchCollapsed:collapsed
    const add=(nodes:SessionGroupNode[])=>{for(const node of nodes){state.add(node.path);add(node.children)}}
    add(tree.value)
  }
  function reveal(path:string){
    const paths:string[]=[];let acc=''
    for(const part of segments(path)){acc=acc?acc+'/'+part:part;paths.push(acc)}
    if(!paths.length)paths.push(UNGROUPED)
    for(const p of paths){collapsed.delete(p);searchCollapsed.delete(p)}
  }
  const visible=computed(()=>{
    const rows:SessionTreeRow[]=[]
    const walk=(nodes:SessionGroupNode[],depth:number)=>{
      for(const node of nodes){
        if(!flat.value)rows.push({kind:'group',node,depth})
        if(isExpanded(node.path)){
          for(const profile of node.items)rows.push({kind:'profile',profile,depth:flat.value?0:depth+1})
          walk(node.children,flat.value?0:depth+1)
        }
      }
    }
    walk(tree.value,0)
    return rows
  })
  return {tree,flat,searching,visible,isExpanded,toggle,expandAll,collapseAll,reveal}
}