'use strict'
// Each tab reports its own visibility. Decisions about locking and unlocking
// always come from Aura, never from a timer or another tab's message.
const security=(()=>{
  const page=Array.from(crypto.getRandomValues(new Uint8Array(16)),n=>n.toString(16).padStart(2,'0')).join('')
  const resume=new URLSearchParams(location.search).get('resume')||''
  const next=resume.length<=8192&&/^\/go\/[A-Za-z0-9_-]{1,128}(?:\?[^#\\\r\n]*)?$/.test(resume)?resume:''
  const channel=typeof BroadcastChannel==='function'?new BroadcastChannel('aura-session'):null
  let enabled=false,away=false,activity=false,version=0,blurTimer,checking=false
  let shield,clockTimer,signingIn=false
  // Only a local convenience hint. Never store the PIN or use this hint as proof.
  const hint='aura.pinLength'
  function rememberLength(n){
    try{if(n)localStorage.setItem(hint,String(n));else localStorage.removeItem(hint)}catch{}
  }
  function pinLength(){
    try{
      const n=Number(localStorage.getItem(hint))
      return n>=4&&n<=8?n:0
    }catch{return 0}
  }
  function covered(){return !!shield?.open}
  function signIn(){
    if(signingIn)return
    signingIn=true
    rememberLength(0)
    channel?.postMessage('check')
    location.replace('/login'+(next?'?next='+encodeURIComponent(next):''))
  }
  async function request(data){
    const options={cache:'no-store',signal:AbortSignal.timeout(12000)}
    if(data)Object.assign(options,{method:'POST',body:JSON.stringify(data),
      headers:{'Content-Type':'application/json','X-Aura':'1'},keepalive:data.action==='pulse'&&!data.visible})
    const r=await fetch('/api/security',options)
    if(r.status===401){signIn();throw Error('请重新登录 Aura')}
    if(!enabled&&!data&&r.status===204)return null // explicit -no-auth mode
    if(r.status===204)return {}
    const state=await r.json().catch(()=>null)
    if(r.status===423)return {locked:true}
    if(!r.ok||!state||typeof state.locked!=='boolean')throw Error(state?.error||'无法验证会话，请重试')
    return state
  }
  function curtain(){
    if(covered())return
    shield=el('dialog')
    shield.id='sessionLock'
    shield.setAttribute('aria-label','Aura 锁屏')
    shield.oncancel=e=>e.preventDefault()
    for(const type of ['keydown','click','pointerdown','touchstart'])shield.addEventListener(type,e=>e.stopPropagation())
    const brand=el('div','Aura ✦','lock-brand')
    const time=el('div',null,'lock-time'),date=el('div',null,'lock-date')
    const tick=()=>{
      const d=new Date()
      time.textContent=d.toTimeString().slice(0,5)
      date.textContent=d.toLocaleDateString('zh-CN',{month:'long',day:'numeric',weekday:'long'})
    }
    tick()
    clockTimer=setInterval(tick,15000)
    const body=el('div','正在验证会话…','lock-body')
    body.setAttribute('aria-live','polite')
    shield.append(brand,time,date,body)
    document.body.append(shield)
    shield.showModal()
  }
  function unavailable(message='暂时无法连接 Aura，恢复连接后才能继续。'){
    curtain()
    shield.dataset.view='retry'
    const retry=button('重新连接',()=>check(true),'primary')
    shield.querySelector('.lock-body').replaceChildren(el('p',message),row(retry))
  }
  function locked(hasPin){
    curtain()
    const view=hasPin?'pin':'password'
    if(shield.dataset.view===view)return
    shield.dataset.view=view
    document.querySelectorAll('dialog input[type=password]').forEach(n=>n.value='')
    const body=shield.querySelector('.lock-body')
    const password=button('使用密码登录',signIn,hasPin?'':'primary')
    body.replaceChildren(el('p',hasPin?'输入本机 PIN 解锁':'已锁定，请重新登录'))
    if(hasPin){
      const form=el('form'),input=el('input')
      Object.assign(input,{name:'pin',type:'password',inputMode:'numeric',autocomplete:'off',
        required:true,minLength:4,maxLength:8,pattern:'[0-9]{4,8}',placeholder:'4–8 位数字'})
      input.setAttribute('aria-label','解锁 PIN')
      const unlock=button('解锁',null,'primary')
      unlock.type='submit'
      const error=el('div','','lock-error')
      error.setAttribute('role','alert')
      form.append(input,row(unlock),error)
      input.oninput=()=>{
        if(input.value.length&&input.value.length===pinLength()&&input.validity.valid)form.requestSubmit()
      }
      form.onsubmit=async e=>{
        e.preventDefault()
        if(unlock.disabled)return
        unlock.disabled=true
        const pin=input.value
        input.value=''
        const seq=++version
        try{
          const state=await request({action:'unlock',pin})
          if(seq!==version)return
          if(state.locked)throw Error('请重新解锁')
          rememberLength(pin.length)
          channel?.postMessage('check')
          accept()
          pulse(true)
        }catch(err){
          rememberLength(0)
          error.textContent=err.message
          if(input.isConnected)input.focus()
        }finally{unlock.disabled=false}
      }
      body.append(form)
      input.focus({preventScroll:true})
    }
    body.append(row(password))
  }
  function accept(){
    if(away||document.hidden||signingIn)return
    if(next){location.replace(next);return}
    if(covered()){
      clearInterval(clockTimer)
      shield.close()
      shield.remove()
      shield=null
    }
    refresh()
  }
  async function check(mask=false){
    if(signingIn)return
    if(mask)curtain()
    const seq=++version
    checking=true
    try{
      const state=await request()
      if(seq!==version)return
      enabled=!!state
      if(enabled&&!state.pinSet)rememberLength(0)
      if(document.hidden&&enabled){away=true;curtain();return}
      if(state?.locked)locked(state.pinSet)
      else{
        accept()
        if(enabled&&!away&&!document.hidden)pulse(true)
      }
    }catch{
      if(seq===version)unavailable()
    }finally{if(seq===version)checking=false}
  }
  async function pulse(visible){
    if(!enabled||signingIn)return
    const seq=version
    const data={action:'pulse',page,visible,activity:visible&&activity}
    activity=false
    try{
      const state=await request(data)
      if(visible&&seq===version&&state.locked)check(true)
    }catch{
      if(visible&&seq===version)unavailable()
    }
  }
  function leave(){
    clearTimeout(blurTimer)
    if(away||!enabled)return
    away=true
    version++
    curtain()
    const input=shield.querySelector('input')
    if(input)input.value=''
    pulse(false)
  }
  function resumePage(){
    clearTimeout(blurTimer)
    if(document.hidden)return
    if(!enabled&&!covered()){if(!checking)refresh();return}
    if(!away&&enabled)return
    away=false
    check(true)
  }
  function start(){
    window.addEventListener('online',()=>check())
    window.addEventListener('pagehide',leave)
    window.addEventListener('pageshow',e=>{if(e.persisted)resumePage()})
    document.addEventListener('visibilitychange',()=>document.hidden?leave():resumePage())
    window.addEventListener('blur',()=>{
      if(matchMedia('(pointer:fine)').matches)blurTimer=setTimeout(leave,400)
    })
    window.addEventListener('focus',resumePage)
    for(const type of ['keydown','pointerdown','wheel','pointermove','touchmove']){
      document.addEventListener(type,e=>{if(e.isTrusted&&!covered()&&!away)activity=true},{passive:true})
    }
    channel?.addEventListener('message',()=>{if(enabled&&!away)check()})
    setInterval(()=>{
      if(away||document.hidden||checking||!enabled)return
      if(!covered())pulse(true)
      else if(shield.dataset.view==='retry')check()
    },10000)
    check()
  }
  async function deviceAction(action,id){
    if(action==='revoke'&&!confirm('注销这台设备？需要完整账号密码才能重新登录。'))return
    if(action==='revokeOthers'&&!confirm('注销除当前浏览器以外的所有设备？'))return
    try{
      const state=await request({action,id})
      channel?.postMessage('check')
      if(action==='lockAll'||(action==='lock'&&!id)||state.locked){
        dialog.close()
        await check(true)
      }else if(dialog.open)await settings()
    }catch(err){report(err)}
  }
  function duration(title,name,value,options){
    const {label,input}=field(title,name,'','select')
    for(const [n,text] of options)input.add(new Option(text,String(n)))
    input.add(new Option('自定义（秒）','custom'))
    const custom=field(title+'（秒）',name+'Seconds',value,'number')
    custom.input.min=name==='away'?5:1
    custom.input.max=86400
    input.value=options.some(([n])=>n===value)?String(value):'custom'
    const toggle=()=>{
      custom.label.hidden=custom.input.disabled=input.value!=='custom'
      custom.input.required=!custom.input.disabled
      if(+custom.input.value<+custom.input.min)custom.input.value=300
    }
    input.onchange=toggle
    toggle()
    return {label,custom:custom.label,read:()=>Number(input.value==='custom'?custom.input.value:input.value)}
  }
  async function settings(){
    try{
      const s=await request()
      if(s.locked)return check(true)
      if(!dialog.open)return
      const days=field('保持登录','days','','select')
      for(const n of [7,30,90])days.input.add(new Option(n+' 天',String(n)))
      days.input.value=String(s.days)
      const away=duration('离开后锁定','away',s.away,[[0,'立即（缓冲 5 秒）'],[30,'30 秒'],[60,'1 分钟'],[300,'5 分钟'],[900,'15 分钟'],[-1,'关闭']])
      const idle=duration('无操作后锁定','idle',s.idle,[[300,'5 分钟'],[900,'15 分钟'],[1800,'30 分钟'],[3600,'1 小时'],[-1,'关闭']])
      const pin=field(s.pinSet?'更换本机 PIN':'设置本机 PIN','pin','','password')
      const again=field('确认 PIN','confirmPin','','password')
      const remove=field('关闭本机 PIN','removePin',false,'checkbox')
      const pw=field('当前 Aura 密码','password','','password')
      pw.input.required=true
      pw.input.autocomplete='current-password'
      for(const f of [pin,again])Object.assign(f.input,{inputMode:'numeric',autocomplete:'new-password',
        minLength:4,maxLength:8,pattern:'[0-9]{4,8}',placeholder:'4–8 位数字'})
      pin.input.placeholder=s.pinSet?'留空保留当前 PIN':'可选，建议 6 位以上数字'
      remove.input.onchange=()=>{
        for(const f of [pin,again]){
          f.input.disabled=remove.input.checked
          f.input.value=''
        }
      }
      const timers=row(away.label,idle.label)
      timers.classList.add('security-timers')
      const fields=[days.label,el('small','活跃时自动续期，最长 90 天后需重新登录。','security-note'),
        pin.label,again.label,...(s.pinSet?[remove.label]:[]),
        el('small','PIN 仅用于本浏览器。启用后下方自动锁定才生效。连续输错 5 次需重新登录。','security-note'),
        timers,away.custom,idle.custom,pw.label]
      form('登录与安全',fields,async()=>{
        if(pin.input.value!==again.input.value)return report(Error('两次输入的 PIN 不一致'))
        const submit=pw.input.form.querySelector('[type=submit]')
        if(submit.disabled)return
        const payload={action:'settings',days:+days.input.value,away:away.read(),idle:idle.read(),password:pw.input.value}
        if(remove.input.checked||pin.input.value)payload.pin=pin.input.value
        submit.disabled=true
        try{
          const result=await request(payload)
          if(result.locked)return check(true)
          if(payload.pin!==undefined)rememberLength(payload.pin.length)
          channel?.postMessage('check')
          if(submit.isConnected){dialog.close();notify('登录与安全设置已保存')}
        }catch(err){if(submit.isConnected)report(err)}
        finally{
          submit.disabled=false
          pw.input.value=''
          pin.input.value=again.input.value=''
        }
      },null,adminSettings)
      const devices=el('section',null,'security-devices')
      devices.append(el('strong','登录设备'),row(button('锁定所有设备',()=>deviceAction('lockAll')),button('注销其他设备',()=>deviceAction('revokeOthers'),'danger')))
      for(const d of s.devices||[]){
        const detail=el('div')
        detail.append(el('strong',d.name+(d.current?' · 本机':'')),el('small',(d.locked?'已锁定':'最近活动')+' · '+new Date(d.lastSeen*1000).toLocaleString(),'security-note'))
        const actions=el('div')
        if(!d.locked)actions.append(button('锁定',()=>deviceAction('lock',d.current?undefined:d.id)))
        if(!d.current)actions.append(button('注销',()=>deviceAction('revoke',d.id),'danger'))
        devices.append(row(detail,actions))
      }
      dialog.append(devices)
    }catch(err){report(err)}
  }
  return {start,check,covered,settings,signIn,lock:()=>deviceAction('lock')}
})()
