'use strict'
if (location.origin==='http://127.0.0.1:18767' && ['/','/index.html'].includes(location.pathname)) {
  const send = msg=>chrome.runtime.sendMessage(msg)
  let revision=0, catalog
  async function read(){
    const r=await fetch('/api/catalog',{cache:'no-store',redirect:'error'})
    if(!r.ok) throw Error('catalog')
    return r.json()
  }
  async function refresh(){
    const seq=++revision
    try {
      const data=await read()
      const result=await send({kind:'status',apps:data.apps})
      if(seq!==revision || !result?.state)return
      catalog=data
      document.documentElement.dataset.auraBindings=JSON.stringify(result.bindings)
      document.documentElement.dataset.auraVault=result.state
      document.dispatchEvent(new Event('aura-vault-change'))
    } catch {
      if(seq!==revision || !document.documentElement)return
      catalog=null
      delete document.documentElement.dataset.auraVault
      delete document.documentElement.dataset.auraBindings
      document.dispatchEvent(new Event('aura-vault-change'))
    }
  }
  chrome.runtime.onMessage.addListener((m,s,reply)=>{
    if(m.kind==='catalog'){
      read().then(reply,()=>reply(null))
      return true
    }
    if(m.kind==='refresh')refresh()
  })
  document.addEventListener('aura-catalog-change',refresh)
  window.addEventListener('pageshow',refresh)
  function click(e){
    if(!e.isTrusted || e.isComposing || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || !chrome.runtime.id)return
    if(e.type==='keydown' && (e.key!=='Enter'||!e.target.matches('input[type=search]')))return
    if(e.target.closest('#logout')){send({kind:'lock'});return}
    const id=e.target.closest('[data-aura-bind]')?.dataset.auraBind
    if(id){send({kind:'edit',id});return}
    const tile=e.type==='keydown'?document.querySelector('a.app'):e.target.closest('a.app')
    if(!tile || !catalog || tile.dataset.auraProxy==='true')return
    const url=new URL(tile.href)
    const app=catalog.apps.find(a=>url.pathname==='/go/'+a.id)
    const mode=url.searchParams.get('mode')
    if(!app || !['assist','auto'].includes(app.loginMode) || url.origin!==location.origin)return
    if(!(mode==='auto'?(catalog.network==='内网'&&app.lan)||app.wan:app[mode]))return
    e.preventDefault()
    e.stopImmediatePropagation()
    send({kind:'launch',id:app.id,mode})
  }
  window.addEventListener('click',click,true)
  window.addEventListener('keydown',click,true)
}
