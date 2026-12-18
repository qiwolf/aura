'use strict'
importScripts('vault.js','profiles.js')
const home='http://127.0.0.1:18767/'
const account=chrome.runtime.getURL('account.html')
const session=chrome.storage.session
const key=id=>'flow:'+id
const readFlow=async id=>(await session.get(key(id)))[key(id)]
const clear=id=>session.remove(key(id))
const remember=(id,data)=>session.set({[key(id)]:data})
const fail=message=>{throw Error(message)}
function refresh(){
  chrome.tabs.query({}).then(tabs=>{
    for(const tab of tabs)chrome.tabs.sendMessage(tab.id,{kind:'refresh'}).catch(()=>{})
  })
}
async function lock(){
  await Vault.lock()
  await session.remove(Object.keys(await session.get(null)).filter(k=>k.startsWith('flow:')))
  chrome.runtime.sendMessage({kind:'locked'}).catch(()=>{})
  refresh()
  return {ok:true}
}
async function lookup(flow){
  const data=await chrome.tabs.sendMessage(flow.parent,{kind:'catalog'},{documentId:flow.source}).catch(()=>null)
  const app=data?.apps?.find(a=>a.id===flow.id)
  if(!app)fail('请回到 Aura 刷新后重新打开应用')
  const target=flow.mode==='auto'?(data.network==='内网'&&app.lan)||app.wan:app[flow.mode]
  return {app,target}
}
async function open(m,sender){
  if(m.kind==='launch'&&!['lan','wan','auto'].includes(m.mode))return
  const flow={parent:sender.tab.id,source:sender.documentId,kind:m.kind,id:m.id,mode:m.mode,until:Date.now()+300000}
  const {app}=await lookup(flow)
  flow.signature=describe(app).signature
  const tab=await chrome.tabs.create({url:'about:blank'})
  await remember(tab.id,flow)
  if(flow.kind==='launch' && await Vault.state()!=='locked')return launch(tab.id,flow)
  await chrome.tabs.update(tab.id,{url:account})
  return {ok:true}
}
async function launch(id,flow){
  const {app,target}=await lookup(flow)
  const record=await Vault.state()==='open' && await Vault.get(app.id)
  const url=loginURL(app,target)
  await clear(id)
  let dest=home+'go/'+encodeURIComponent(app.id)+'?mode='+flow.mode
  if(url && record && flow.signature===record.signature && describe(app).signature===record.signature &&
      flow.until>Date.now() && ['assist','auto'].includes(app.loginMode)){
    dest=url
    await remember(id,{...flow,kind:'fill',url,profile:app.loginProfile,until:Date.now()+90000})
  }
  await chrome.tabs.update(id,{url:dest})
  return {navigating:true}
}
async function view(id,flow){
  const state=await Vault.state()
  if(state!=='open')return {state}
  if(flow?.kind==='launch')return launch(id,flow)
  if(flow?.kind==='edit'){
    const {app}=await lookup(flow)
    if(describe(app).signature!==flow.signature)fail('应用设置已改变，请重新打开绑定页')
    return {state,app:describe(app,await Vault.get(app.id))}
  }
  const items=Object.entries(await Vault.records()).map(([id,{name,username}])=>({id,name,username}))
  return {state,items}
}
async function manage(m,id){
  const flow=await readFlow(id)
  switch(m.kind){
    case 'lock':return lock()
    case 'view':return view(id,flow)
    case 'unlock':
      await Vault.unlock(m.password)
      refresh()
      return view(id,flow)
    case 'change':
      await Vault.change(m.old,m.password)
      return {ok:true}
    case 'forget':
      await Vault.remove(m.id)
      refresh()
      return {ok:true}
    case 'bind':{
      if(flow?.kind!=='edit')fail('请从应用管理重新打开')
      const {app}=await lookup(flow)
      const old=await Vault.get(app.id)
      const info=describe(app,old)
      if(!info.targets.length||!['assist','auto'].includes(app.loginMode)||
         info.signature!==m.signature||m.signature!==flow.signature)fail('请重新确认应用设置')
      const password=m.password||(info.username===m.username&&old?.password)
      if(!m.username||!password)fail('请填写账号和密码')
      await Vault.put(app.id,{scope:info.scope,signature:info.signature,name:app.name,username:m.username,password})
      refresh()
      return {ok:true}
    }
  }
}
async function dispatch(m,s){
  if(s.id!==chrome.runtime.id||s.frameId!==0||!s.tab)return
  const id=s.tab.id
  if(s.url===account)return manage(m,id)
  const source=new URL(s.url)
  if(source.origin+'/'===home && ['/','/index.html'].includes(source.pathname)){
    if(m.kind==='edit'||m.kind==='launch')return open(m,s)
    if(m.kind==='lock')return lock()
    if(m.kind==='status'){
      const state=await Vault.state()
      const records=state==='open'?await Vault.records():Object.create(null)
      const bindings=Object.create(null)
      for(const a of m.apps){
        const r=records[a.id]
        bindings[a.id]=!r?'no':r.signature===describe(a).signature?'yes':'stale'
      }
      return {state,bindings}
    }
  }
  if(m.kind!=='claim')return
  const job=await readFlow(id)
  if(job?.kind!=='fill'||job.until<Date.now()||job.doc!==s.documentId||!atLogin(job,s.url)||!atLogin(job,m.page))return
  await clear(id)
  const {app,target}=await lookup(job)
  if(describe(app).signature!==job.signature||loginURL(app,target)!==job.url)return
  const record=await Vault.get(job.id)
  if(record?.signature!==job.signature)return
  return {username:record.username,password:record.password,submit:app.loginMode==='auto'}
}
// Serialize consumption, including lock and tab close, across async storage calls.
let queue=Promise.resolve()
function enqueue(fn){
  const next=queue.then(fn)
  queue=next.catch(()=>{})
  return next
}
chrome.runtime.onMessage.addListener((m,s,reply)=>{
  enqueue(()=>dispatch(m,s)).then(reply,e=>reply(s.url===account?{error:e.message}:null))
  return true
})
chrome.action.onClicked.addListener(()=>chrome.tabs.create({url:account}))
chrome.tabs.onRemoved.addListener(id=>enqueue(()=>clear(id)))
chrome.tabs.onUpdated.addListener((id,change,tab)=>{
  if(change.status!=='complete'||!tab.url)return
  enqueue(async()=>{
    const job=await readFlow(id)
    if(job?.kind!=='fill'||job.doc||!atLogin(job,tab.url))return
    if(job.until<Date.now())return clear(id)
    const [result]=await chrome.scripting.executeScript({target:{tabId:id},files:['profiles.js','fill.js']})
    await remember(id,{...job,doc:result.documentId})
    await chrome.tabs.sendMessage(id,{kind:'start',profile:job.profile,url:job.url},{documentId:result.documentId})
  })
})
