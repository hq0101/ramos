import {computed,ref} from 'vue'
import {defineStore} from 'pinia'
import * as api from '../api'
import {defaultPreferences,legacyPreferences,preferenceError} from '../preferences'
import {localGet} from '../localStore'
import type {Preferences,PreferenceSnapshot} from '../preferences'

export const usePreferences=defineStore('preferences',()=>{
  const values=ref(defaultPreferences()),revision=ref(0),ready=ref(false),busy=ref(false),error=ref('')
  const systemDark=ref(true)
  const dark=computed(()=>values.value.theme==='system'?systemDark.value:values.value.theme==='dark')
  function accept(snapshot:PreferenceSnapshot){
    const merged={...defaultPreferences(),...snapshot.values}
    const invalid=preferenceError(merged)
    if(invalid||!Number.isSafeInteger(snapshot.revision)||snapshot.revision<0)throw new Error(invalid||'preferences.errors.revision')
    values.value=merged;revision.value=snapshot.revision;ready.value=true
  }
  async function load(){
    if(busy.value)return false
    busy.value=true;error.value=''
    try{
      let snapshot=await api.getPreferences()
      // Legacy keys migrate on every load; absorption into settings stays first-run only.
      try{localGet('theme');localGet('right-paste')}catch{}
      // Only the first desktop save imports the old browser preferences. Credentials
      // and shell history are never included in application settings.
      if(api.isDesktop&&snapshot.revision===0){
        let legacy:Partial<Preferences>={}
        try{legacy=legacyPreferences(localStorage)}catch{}
        const migrated={...defaultPreferences(),...snapshot.values,...legacy}
        try{snapshot=await api.savePreferences(migrated,0)}catch(e){
          const latest=await api.getPreferences()
          if(latest.revision===0)throw e
          snapshot=latest
        }
      }
      accept(snapshot);return true
    }catch(e){error.value=String(e).replace(/^Error: /,'');return false}
    finally{busy.value=false}
  }
  async function save(next:Preferences,expectedRevision=revision.value){
    if(!ready.value||busy.value)throw new Error('preferences.errors.notReady')
    const invalid=preferenceError(next);if(invalid)throw new Error(invalid)
    busy.value=true
    try{accept(await api.savePreferences({...next},expectedRevision));error.value=''}finally{busy.value=false}
  }
  return {values,revision,ready,busy,error,systemDark,dark,load,save}
})
