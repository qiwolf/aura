'use strict'
const $ = selector => document.querySelector(selector)
const nav = $('nav'), search = $('.search input'), mode = $('header select')
const tiles = $('.tiles'), dialog = $('dialog'), footer = $('footer')
const legacyOrder = ['主机','网络','存储','监控','开发','影音','应用','AI']
const builtins = 'proxmox proxmox proxmox portainer docker openwrt adguard-home nginx-proxy-manager cloudflare wireguard synology truenas nextcloud minio immich grafana prometheus uptime-kuma gitea vscode ollama vaultwarden jellyfin qbittorrent home-assistant'.split(' ')
const colors = 'fb793e fb793e fb793e e849bc 679aff 488eff 72df99 fd786e ff9638 e74464 bbbbbb 289aff 39acff f54b82 fa6e92 ff8833 e85c39 75ff96 8fce57 238df5 bbbbbb 85e8fa 996cff 62c0ff 22c2fc'.split(' ')
let catalog, tab = 0, page = 0, pages = 0, labels = [], busy = false, timer

function el(tag, text, cls) {
  const node = document.createElement(tag)
  if (text != null) node.textContent = text
  if (cls) node.className = cls
  return node
}
function button(text, action, cls) {
  const b = el('button', text, cls)
  b.type = 'button'
  b.onclick = action
  return b
}
function notify(text) {
  clearTimeout(timer)
  $('#status').textContent = text
  timer = setTimeout(() => { $('#status').textContent = '' }, 3500)
}
function report(err) {
  const text = err.message || '请求失败，请重试'
  if (dialog.open) {
    $('.error').textContent = text
    $('.error').scrollIntoView({block:'nearest'})
  } else notify(text)
}
function clock() {
  const d = new Date()
  $('time').textContent = d.toTimeString().slice(0,5)
  $('#date').textContent = d.toLocaleDateString('zh-CN',{month:'long',day:'numeric'}) + '　' + d.toLocaleDateString('zh-CN',{weekday:'long'})
}
async function api(path='/api/catalog', method='GET', data) {
  const options = {method, cache:'no-store'}
  if (data) {
    options.headers = {'Content-Type':'application/json','X-Aura':'1'}
    options.body = JSON.stringify(data)
  }
  const response = await fetch(path, options)
  if(response.status===401){security.signIn();throw new Error('请重新登录')}
  if(response.status===423){security.check(true);throw new Error('请先解锁 Aura')}
  if(response.headers.get('X-Aura-Signed-In')==='1'&&!$('#logout')){
    const logout=button('',async()=>{
      const res=await fetch('/logout',{method:'POST',headers:{'X-Aura':'1'}})
      if(res.ok)security.signIn()
      else notify('退出失败，请重试')
    })
    logout.id='logout'
    logout.title='退出 Aura（已打开的应用仍需单独退出）'
    logout.setAttribute('aria-label','退出 Aura')
    logout.innerHTML='<svg viewBox="0 0 24 24" width="19" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" fill="none"><path d="M10 3H4v18h6M9 12h12m-5-5 5 5-5 5"/></svg>'
    const account=button('',adminSettings)
    account.id='account'
    account.title='账号管理'
    account.setAttribute('aria-label','账号管理')
    account.innerHTML='<svg width="21" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.7" fill="none"><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a8 6 0 0116 0v1" stroke-linecap="round"/></svg>'
    $('header button').after(account,logout)
  }
  const status=response.status
  if(status===421)throw new Error('连接到了错误的站点（421），请重新打开 Aura 后重试。')
  if(!response.ok){
    // Keep Aura's validation messages, never render a proxy's error page.
    const type=response.headers.get('Content-Type')||''
    if(/^text\/plain\b/i.test(type)){
      const message=(await response.text()).trim()
      if(message && message.length<=240 && !/<[!?/a-z]/i.test(message))throw new Error(message)
    }
    if([502,503,504].includes(status))throw new Error('服务暂时不可用（'+status+'），请稍后重试。')
    throw new Error('请求失败（'+status+'），请稍后重试。')
  }
  try{return await response.json()}
  catch{throw new Error('服务返回了异常内容，请刷新页面后重试。')}
}
function network() {
  if (!catalog) return
  const auto = '自动 · ' + (catalog.publicGateway ? '外网' : catalog.network)
  mode.options[0].textContent = auto
  $('#net').textContent = mode.selectedOptions[0].textContent
  $('header label i').style.background = $('#net').textContent.includes('外网') ? '#a4caff' : ''
}
// Older catalogs only stored group names on the apps themselves.
function groupNames(data) {
  const used=new Set(data.apps.map(a=>a.group))
  const order=data.groups ?? legacyOrder.filter(g=>used.has(g))
  return [...new Set([...order,...used])]
}
function install(data) {
  const old = labels[tab]
  data.groups=groupNames(data)
  catalog = data
  document.dispatchEvent(new Event("aura-catalog-change"))
  const present = new Set(data.apps.map(a=>a.group))
  labels = ['常用','全部',...data.groups.filter(g=>present.has(g))]
  tab = old && labels.includes(old) ? labels.indexOf(old) : (data.apps.some(a=>a.favorite) ? 0 : 1)
  nav.replaceChildren(el('i'),...labels.map((name,i)=>button(name,()=>switchTo(i))))
  $('header button').disabled = false
  desktop.load()
  network()
  draw()
}
let refreshing = false
async function refresh() {
  if (security.covered() || busy || refreshing || desktop.active() || dialog.open) return
  const snapshot = catalog
  refreshing = true
  try {
    const data = await api()
    if (busy || snapshot !== catalog || desktop.active() || dialog.open) return
    if (snapshot && (data.network !== snapshot.network || data.publicGateway !== snapshot.publicGateway)) mode.value = 'auto'
    if (!snapshot || data.version !== snapshot.version || data.network !== snapshot.network ||
        data.publicGateway !== snapshot.publicGateway || data.autoProxy !== snapshot.autoProxy ||
        JSON.stringify(data.proxyApps)!==JSON.stringify(snapshot.proxyApps)) install(data)
  } catch (e) {
    if (!catalog) tiles.replaceChildren(empty('目录加载失败','重试',refresh))
    report(e)
  } finally {refreshing = false}
}
async function save(changes, after = () => dialog.close()) {
  if (busy) return
  busy = true
  dialog.inert = true
  try {
    const {publicGateway,proxyApps,autoProxy,...editable}=catalog
    install(await api('/api/catalog','PUT',{...editable,...changes}))
    after()
  } catch(e) {report(e)}
  finally {busy = false;dialog.inert = false}
}
const mobileTabs=matchMedia('(max-width:760px), (pointer:coarse) and (max-width:1100px)')
function switchTo(i) {
  if(mobileTabs.matches && i===tab && !search.value){
    align(true)
    return
  }
  tab=i
  search.value=''
  page=0
  draw()
}
function align(recenter=false) {
  if (!catalog) return
  const active = search.value.trim() ? 1 : tab
  const tabs=nav.querySelectorAll('button')
  const previous=nav.querySelector('button.active')
  tabs.forEach((b,i)=>{
    b.classList.toggle('active',i===active)
    b.setAttribute('aria-pressed',i===active)
  })
  const selected=tabs[active], marker=nav.firstElementChild
  if(mobileTabs.matches){
    // Only move the tab strip. scrollIntoView can move the whole document.
    const left=selected.offsetLeft+(selected.offsetWidth-nav.clientWidth)/2
    const animate=previous&&(previous!==selected||recenter)&&!matchMedia('(prefers-reduced-motion: reduce)').matches
    nav.scrollTo({left,behavior:animate?'smooth':'instant'})
    return
  }
  marker.style.width=selected.offsetWidth+'px'
  marker.style.transform='translate('+selected.offsetLeft+'px,'+selected.offsetTop+'px)'
}
const shapes = {
  pulse:['79ffdc','M3 13h5l3-9 4 16 2-7h4M3 5v14M21 5v14'],
  orbit:['ddbcff','M12 2 3 7v10l9 5 9-5V7zM3 7l9 5 9-5M12 12v10M8 4.5l9 5v5'],
  router:['5eeaff','M3 15h18v6H3zM6 18h1M10 18h1M5 6q7-7 14 0M8 9q4-4 8 0M12 12h.1'],
  cube:['ffc46d','M3 7l9-5 9 5-9 5zM3 12l9 5 9-5M3 17l9 5 9-5'],
  tools:['afeaff','M3 7h18v14H3zM8 7V3h8v4M3 12h18M11 11h2v3h-2z'],
  doc:['9baaff','M5 2h10l4 4v16H5zM9 10h6M9 14h6M9 18h4'],
  care:['ff94bc','M12 21C-6 10 5-1 12 7c7-8 18 3 0 14ZM9 12h6m-3-3v6'],
  check:['65d9ff','M5 3h14v18H5zM8 12l3 3 5-6M9 2h6v3H9z'],
  shield:['a1f5bb','M12 2 3 6q0 12 9 16 9-4 9-16zM8 12l3 3 5-6'],
  people:['ffcf77','M8 12a4 4 0 1 0 0-8 4 4 0 1 0 0 8M1 21q0-7 7-7t7 7M16 5q7 3 0 7M17 15q5 1 5 6']
}
// Light silhouettes are tinted by the glass tile. The original PNG stays untouched.
const auraIcons = new Map([
  ['proxmox-light',['Proxmox · 深色适配','ff882b']],
  ['aura-fnos',['飞牛 NAS · 流光','397cff','c4f6ff','66cdff','4984ff']],
  ['aura-jumpserver',['JumpServer · 流光','15bea8','ccfff2','5ff5cc','18c1ba']],
  ['aura-searxng',['SearXNG · 流光','5767ff','bcfaff','7ddaff','8682ff']],
  ['aura-emby',['Emby · 流光','40cc6c','e4ffaf','8fee73','22cb83']],
  ['aura-alist',['AList · 流光','19c5ce','afffe4','56ebde','33a8fc']],
  ['aura-gpu',['GPU 监控 · 流光','12ccab']],
  ['aura-token',['TokenGo · 流光','a569ff']],
  ['qbittorrent',['qBittorrent','458ffa']],
  ['firefox',['Firefox','fc5d45']]
])
const artwork = new Map([
  ['aura-gpu',`<path stroke="#55ddce" stroke-width="3.2" d="M15 4v5m9-5v5m9-5v5M15 39v5m9-5v5m9-5v5M4 15h5m-5 9h5m-5 9h5m30-18h5m-5 9h5m-5 9h5"/>
    <rect x="8" y="8" width="32" height="32" rx="8" fill="#064e56" stroke="#6ff9d7" stroke-width="3"/>
    <path d="M13 25h5l4-10 5 18 4-10h4" stroke="#cbffea" stroke-width="3.2"/>`],
  ['aura-token',`<g transform="rotate(-35 24 24)" stroke-width="5.5">
    <circle cx="17" cy="24" r="12.5" stroke="#ab96ff"/>
    <circle cx="31" cy="24" r="12.5" stroke="#ffafea"/>
    <path d="M17 11.5a12.5 12.5 0 0 1 12.5 12.5" stroke="#d6c3ff"/>
    </g>`]
])
// Fetch only on demand. Never pass portal cookies or the private portal URL to GitHub.
const domesticFeed='/api/android-releases'
const domesticRoot='https://aura.qlf.net.cn/android/'
const clientFeed='https://api.github.com/repos/qiwolf/aura/releases?per_page=100'
const clientReleases='https://github.com/qiwolf/aura/releases'
function clientVersion(releases){
  let best
  for(const release of releases){
    const tag=release?.tag_name||''
    const name=/^android-v([0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?)$/.exec(tag)?.[1]
    const meta=/^<!-- aura-android versionCode=(\d+) minSdk=(\d+) -->\s*$/m.exec(release.body||'')
    if(!name||release.draft||!meta||!Array.isArray(release.assets)||+meta[1]>2100000000||+meta[2]<1||!(+meta[1]>(best?.code||0)))continue
    const file='Aura-'+name+'.apk'
    const url=clientReleases+'/download/'+tag+'/'+file
    const asset=release.assets?.find(a=>a?.name===file&&a.browser_download_url===url)
    if(!asset||!/^sha256:[0-9a-f]{64}$/.test(asset.digest)||!(asset.size>0&&asset.size<=268435456))continue
    best={name,code:+meta[1],sdk:+meta[2],url,domestic:domesticRoot+file,hash:asset.digest.slice(7),size:asset.size}
  }
  return best
}
async function readClientVersion(domestic){
  const abort=new AbortController()
  const timeout=setTimeout(()=>abort.abort(),domestic?5000:7000)
  try{
    const res=await fetch(domestic?domesticFeed:clientFeed,{
      credentials:domestic?'same-origin':'omit',referrerPolicy:'no-referrer',
      redirect:'error',cache:'no-store',signal:abort.signal
    })
    if(domestic&&res.status===401){security.signIn();return}
    if(domestic&&res.status===423){security.check(true);return}
    if(!res.ok)throw Error()
    const version=clientVersion(await res.json())
    if(!version)throw Error()
    return version
  }finally{clearTimeout(timeout)}
}
async function clientDownload(){
  const box=el('section',null,'client-download')
  const info=el('div','正在查询国内下载节点…','client-info')
  info.setAttribute('role','status')
  const hint=el('p','在 Android 手机上打开 APK，按系统提示安装。升级时可直接覆盖安装，无需卸载。')
  const link=el('a','国内下载 APK','client-link')
  const backup=el('a','GitHub 备用下载','client-link client-backup')
  for(const a of [link,backup]){
    a.target='_blank'
    a.rel='noopener noreferrer'
    a.hidden=true
  }
  const details=el('details')
  details.hidden=true
  const digest=el('code')
  details.append(el('summary','查看 SHA-256'),digest)
  const check=button('重新检查',clientDownload)
  check.disabled=true
  box.append(info,hint,link,backup,details,row(button('返回',adminSettings),check))
  show('Android 客户端',box)
  try{
    let version
    try{
      version=await readClientVersion(true)
      if(!version)return
      link.href=version.domestic
      backup.href=version.url
      backup.hidden=false
    }catch{
      info.textContent='国内节点暂不可用，正在查询 GitHub…'
      version=await readClientVersion(false)
      link.textContent='GitHub 下载 APK'
      link.href=version.url
    }
    const os=version.sdk===28?'Android 9+':'Android API '+version.sdk+'+'
    info.replaceChildren(el('strong','Aura '+version.name),el('small',os+' · '+(version.size/1048576).toFixed(1)+' MB'))
    digest.textContent=version.hash
    details.hidden=false
  }catch{
    info.textContent='暂时无法查询最新版本，可重试或前往 GitHub 查看 Android 发布记录。'
    link.textContent='查看 Android 发布记录'
    link.href=clientReleases+'?q=android-v'
  }finally{
    check.disabled=false
    link.hidden=!link.hasAttribute('href')
  }
}

async function adminSettings() {
  try {
    const admin=await api('/api/admin')
    const user=field('管理员账号','username',admin.username)
    const old=field('当前密码','currentPassword','','password')
    const next=field('新密码','newPassword','','password')
    const again=field('确认新密码','confirm','','password')
    user.input.required=old.input.required=true
    user.input.autocomplete='username'
    old.input.autocomplete='current-password'
    next.input.autocomplete=again.input.autocomplete='new-password'
    next.input.placeholder='至少 12 个字符，仅改账号时留空'
    const note=el('p','保存后所有设备都需重新登录 Aura。浏览器密码库的主密码保持不变。','account-note')
    form('账号管理',[user.label,old.label,next.label,again.label,note],async()=>{
      if(next.input.value!==again.input.value)return report(new Error('两次输入的新密码不一致'))
      if(user.input.value.trim()===admin.username&&!next.input.value)return report(new Error('请修改账号或填写新密码'))
      const submit=old.input.form.querySelector('[type=submit]')
      submit.disabled=true
      try {
        await api('/api/admin','PUT',{username:user.input.value.trim(),currentPassword:old.input.value,newPassword:next.input.value})
        security.signIn()
      } catch(err) {
        if(submit.isConnected){submit.disabled=false;report(err)}
      }
    })
    const back=user.input.form.querySelector('button')
    back.textContent='取消'
    back.onclick=()=>dialog.close()
    user.input.form.before(row(button('登录与安全',security.settings),button('立即锁定',security.lock)),row(button('下载 Android 客户端',clientDownload,'client-entry')))
  } catch(err){report(err)}
}

let brandRequest
const brands=new Map()
function loadBrands(){
  if(!brandRequest)brandRequest=new Promise((resolve,reject)=>{
    const script=el('script')
    script.src='/brands.js'
    script.onload=()=>{
      for(const entry of brandIcons)brands.set(entry.id,entry)
      resolve()
    }
    script.onerror=()=>{brandRequest=null;script.remove();reject(new Error('图标库未能加载，请重试'))}
    document.head.append(script)
  })
  return brandRequest
}
function paintBrand(box,entry){
  if(!entry)return
  const image=el('img')
  image.alt=''
  image.decoding='async'
  image.className=entry.file.endsWith('.webp')?'logo-color':'logo-vector'
  image.onerror=()=>box.textContent=entry.name[0]
  box.style.setProperty('--c',entry.color+'72')
  box.replaceChildren(image)
  image.dataset.src='/marks/'+entry.file
  if(!box.hasAttribute('data-defer'))image.src=image.dataset.src
}
function iconName(id){
  if(!id)return '名称首字'
  if(id==='subhd')return 'SubHD'
  if(id.startsWith('site-'))return '网站图标'
  return brands.get(id)?.name||auraIcons.get(id)?.[0]||id
}
async function iconLibrary(selected,name,onSelect){
  const pane=el('dialog',null,'library')
  pane.setAttribute('aria-label','应用图标库')
  const heading=el('h3','应用图标库')
  const close=button('×',()=>pane.close())
  close.setAttribute('aria-label','关闭图标库')
  heading.append(close)
  const field=el('input')
  field.id='iconSearch'
  field.placeholder='搜索软件名或别名'
  field.setAttribute('aria-label','搜索图标')
  const category=el('select')
  category.setAttribute('aria-label','图标分类')
  const stats=el('small','正在加载…')
  stats.setAttribute('role','status')
  const grid=el('div',null,'icon-grid')
  pane.append(heading,row(field,category),stats,grid)
  document.body.append(pane)
  const observer=new IntersectionObserver(records=>{
    for(const r of records)if(r.isIntersecting){
      r.target.src=r.target.dataset.src
      observer.unobserve(r.target)
    }
  },{root:grid,rootMargin:'110px'})
  pane.onclose=()=>{observer.disconnect();pane.remove()}
  pane.showModal()
  field.focus()
  let warning=''
  try{await loadBrands()}catch(err){warning=err.message+' · '}
  if(!pane.open)return
  const extras=[...new Set(['',...auraIcons.keys(),...Object.keys(shapes),...catalog.icons,selected])].filter(id=>!brands.has(id))
  const entries=[...brands.values(),...extras.map(id=>({id,name:iconName(id),category:id.startsWith('site-')?'网站提取':'基础图标'}))]
  category.add(new Option('全部分类',''))
  for(const group of new Set(entries.map(item=>item.category)))category.add(new Option(group,group))
  function render(){
    const term=clean(field.value)
    const list=entries.filter(item=>(!category.value||item.category===category.value)&&
      clean([item.name,item.aliases,item.id,item.category].join(' ')).includes(term))
    stats.textContent=warning+(list.length?'共 '+list.length+' 个图标':'没有匹配项，请更换关键词或分类')
    observer.disconnect()
    grid.replaceChildren(...list.map(item=>{
      const pick=button('',()=>{onSelect(item.id);pane.close()})
      pick.title=item.name
      pick.setAttribute('aria-pressed',String(selected===item.id))
      if(brands.has(item.id))pick.dataset.brand=item.id
      pick.append(symbol({name:name||'A',icon:item.id},true),el('span',item.name))
      return pick
    }))
    grid.scrollTop=0
    grid.querySelectorAll('img[data-src]').forEach(img=>observer.observe(img))
  }
  field.oninput=category.onchange=render
  field.onkeydown=e=>{
    if(e.key==='Enter'&&!e.isComposing&&grid.childElementCount===1)grid.firstElementChild.click()
  }
  render()
}

function symbol(app,defer=false) {
  const box = el('b')
  if(defer)box.dataset.defer=''
  box.setAttribute('aria-hidden','true')
  if(app.icon?.startsWith('brand-')){
    box.textContent=Array.from(app.name.trim()||'A')[0]
    if(brands.has(app.icon))paintBrand(box,brands.get(app.icon))
    else loadBrands().then(()=>paintBrand(box,brands.get(app.icon))).catch(()=>{})
    return box
  }
  const palette = auraIcons.get(app.icon)
  if (artwork.has(app.icon)) {
    // Static artwork only. User input never enters SVG markup.
    box.innerHTML = '<svg viewBox="-1 -1 50 50" fill="none" stroke-linecap="round" stroke-linejoin="round">'+artwork.get(app.icon)+'</svg>'
    return box
  }
  if (palette?.length === 5) {
    const glyph = el('i',null,'glass-glyph')
    glyph.style.setProperty('--silhouette','url("/assets/'+app.icon+'.png")')
    glyph.style.backgroundImage='linear-gradient(145deg,#'+palette.slice(2).join(',#')+')'
    box.append(glyph)
    return box
  }
  const fallback=()=>{box.textContent=Array.from(app.name.trim() || 'A')[0].toUpperCase()}
  if(Object.hasOwn(shapes,app.icon)){
    const [color,path]=shapes[app.icon]
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
    svg.setAttribute('viewBox','0 0 24 24')
    const line=document.createElementNS(svg.namespaceURI,'path')
    for(const [k,v] of Object.entries({d:path,fill:'none',stroke:'#'+color,'stroke-width':'1.8','stroke-linecap':'round','stroke-linejoin':'round'}))line.setAttribute(k,v)
    svg.append(line);box.append(svg)
  } else if (!app.icon || !/^[\w-]+$/.test(app.icon)) fallback()
  else {
    const img=el('img')
    img.alt=''
    img.onerror=fallback
    img.src='/assets/'+encodeURIComponent(app.icon)+'.png'
    box.append(img)
  }
  return box
}
function proxyEnabled(app) {
  return !!(app.allowProxy && app.lan && catalog.proxyApps?.includes(app.id))
}
function target(app) {
  if (mode.value==='lan') return app.lan
  if (mode.value==='auto' && !catalog.publicGateway && catalog.network==='内网') return app.lan || app.wan
  return app.wan || (proxyEnabled(app) ? '通过 Aura 代理访问' : '')
}
// Address availability is independent of the current route and service health.
function entryIcon(app) {
  const wrap=el('div',null,'entry-icon')
  const wan=!!app.wan?.trim()
  wrap.dataset.access=wan?'wan':'lan'
  let access=wan?'已配置外网地址':'仅内网'
  if(proxyEnabled(app)){
    access=(wan?access:'仅配置内网地址')+' · 已允许 Aura 代理'
    wrap.dataset.proxy='true'
  }
  wrap.setAttribute('role','img')
  wrap.setAttribute('aria-label',access)
  wrap.title=app.description?.trim()||app.name
  wrap.append(symbol(app))
  return wrap
}
function tile(app) {
  const node=el('a',null,'app')
  node.dataset.id=app.id
  node.draggable=false
  node.href='/go/'+encodeURIComponent(app.id)+'?mode='+mode.value
  node.target='_blank'
  if(!app.wan && proxyEnabled(app) && mode.value!=='lan' &&
     (mode.value==='wan'||catalog.publicGateway||catalog.network!=='内网'))node.dataset.auraProxy='true'
  node.rel='noopener noreferrer'
  const icon=entryIcon(app)
  node.title=icon.title
  node.onclick=e=>{
    if (!target(app)) {
      e.preventDefault()
      notify(mode.value==='auto'?'该应用仅限内网，请先连接内网':'未设置所选网络的地址')
    }
  }
  node.oncontextmenu=e=>{if(!e.shiftKey){e.preventDefault();edit(app)}}
  const i=builtins.indexOf(app.icon)
  node.dataset.i=i
  const seed=app.name.codePointAt(0) || 0
  node.style.setProperty('--c','#'+(auraIcons.get(app.icon)?.[1] || shapes[app.icon]?.[0] || colors[i] || colors[seed%colors.length])+'80')
  node.append(icon,el('span',app.name))
  return node
}
function empty(text,action,fn) {
  const msg=el('div',text,'empty')
  msg.append(button(action,fn))
  return msg
}
const clean = s=>s.toLowerCase().replace(/\s+/g,'')
const sizes={auto:'自动 · 根据应用数量',large:'大 · 宽松',medium:'中 · 标准',small:'小 · 紧凑'}
let iconSize='auto', capacity=12
try {
  const stored=localStorage.getItem('aura.grid.size')
  if(Object.hasOwn(sizes,stored))iconSize=stored
}catch{}
function layout(count){
  const viewport=document.documentElement.clientWidth
  const phone=viewport<=760
  const compact=count>18 || (count>12 && innerHeight<850)
  const size=iconSize==='auto'?(count<=6?'large':compact?'small':'medium'):iconSize
  const i={small:0,medium:1,large:2}[size]
  const edge=(phone?[46,58,72]:[56,76,92])[i]
  const pitch=(phone?[72,89,102]:[104,142,166])[i]
  const rowGap=(phone?[16,23,28]:[17,32,38])[i]
  const gap=(phone?[7,9,11]:[8,12,14])[i]
  const width=Math.min(viewport*.94,[1090,894,1000][i])
  const snug=phone&&i===0?Math.min(6,Math.floor(width/56)):0
  const maxCols=Math.max(1,snug,Math.floor(width/pitch))
  // Balance partial rows without increasing their number, e.g. 7 apps become 4 + 3.
  let columns=Math.min(maxCols,Math.max(count,1))
  if(count>columns && count<=3*columns)columns=Math.ceil(count/Math.ceil(count/columns))
  const cell=Math.min(width/columns,pitch*1.2)
  tiles.style.width=Math.floor(cell*columns)+'px'
  tiles.style.setProperty('--cols',columns)
  tiles.style.setProperty('--edge',edge+'px')
  tiles.style.setProperty('--label-gap',gap+'px')
  tiles.style.setProperty('--row-gap',rowGap+'px')
  tiles.dataset.size=size
  const available=innerHeight-(tiles.getBoundingClientRect().top+scrollY)-12
  const stride=edge+gap+20+rowGap
  const rows=Math.floor((available+rowGap)/stride)
  const reserve=count>rows*columns ? 56:0
  const fit=Math.max(1,Math.floor((available+rowGap-reserve)/stride))
  const rowsPerPage=Math.min(8,fit)
  // Keep the dots still when the last page has fewer rows.
  tiles.style.minHeight=count>columns*rowsPerPage?(rowsPerPage*stride-rowGap)+'px':''
  return columns*rowsPerPage
}
// Animate only the grid. The header, tabs and pager keep their positions.
let stopPageMotion
function changePage(next, renderPage=draw) {
  next=Math.max(0,Math.min(pages-1,next))
  if(pages<2||next===page)return
  stopPageMotion?.()
  const direction=Math.sign(next-page)
  page=next
  const grid=tiles.hidden?$('#layoutBoard'):tiles
  if(matchMedia('(prefers-reduced-motion: reduce)').matches||!grid.animate){
    renderPage()
    return
  }
  const rect=grid.getBoundingClientRect()
  const old=grid.cloneNode(false)
  old.removeAttribute('id')
  old.classList.add('page-out')
  old.inert=true
  old.setAttribute('aria-hidden','true')
  Object.assign(old.style,{left:rect.left+'px',top:rect.top+'px',width:rect.width+'px'})
  // Reuse the outgoing nodes instead of fetching their images again.
  const previous=Array.from(grid.children)
  renderPage()
  if(grid===tiles)tiles.classList.add('page-static')
  old.append(...previous)
  document.body.append(old)
  document.documentElement.classList.add('paging')
  const shift=direction*Math.min(rect.width*.34,320)
  const frame=(x,opacity)=>({transform:'translate3d('+x+'px,0,0)',opacity})
  old.animate([frame(0,1),frame(-shift,0)],{duration:210,easing:'cubic-bezier(.35,0,.65,1)',fill:'forwards'})
  const incoming=grid.animate([frame(shift,0),frame(0,1)],{duration:360,easing:'cubic-bezier(.22,.8,.24,1)'})
  const clear=()=>{
    if(stopPageMotion!==clear)return
    stopPageMotion=null
    incoming.cancel()
    old.remove()
    document.documentElement.classList.remove('paging')
  }
  stopPageMotion=clear
  incoming.finished.then(clear,clear)
}
let pageApps=[]
function paintApps(root,at){
  const list=pageApps
  const icons=list.slice(at*capacity,(at+1)*capacity).map(tile)
  const cols=Number(tiles.style.getPropertyValue('--cols'))
  if(cols>2&&icons.length>cols&&icons.length%cols===1){
    // Center two balanced final rows without changing the page boundaries.
    const start=icons.length-cols-1, take=Math.ceil((cols+1)/2)
    const margin=(cols-take)*50/cols+'%'
    icons[start].style.marginInlineStart=margin
    icons[start+take-1].style.marginInlineEnd=margin
  }
  root.replaceChildren(...icons)
}
function draw(resize=false) {
  stopPageMotion?.()
  tiles.classList.remove('page-static')
  if (!catalog) return
  if(desktop.draw())return
  const q=clean(search.value)
  const list=catalog.apps.filter(a=>q ? clean([a.name,a.group,a.description,a.lan,a.wan].join(' ')).includes(q) :
    tab===0 ? a.favorite : tab===1 || a.group===labels[tab])
  const previous=capacity
  capacity=layout(list.length)
  if(resize)page=Math.floor(page*previous/capacity)
  pages=Math.ceil(list.length/capacity)
  page=Math.min(page,Math.max(0,pages-1))
  align()
  pageApps=list
  paintApps(tiles,page)
  if (!list.length) tiles.append(q ? empty('没有匹配的应用','清空搜索',()=>switchTo(tab)) :
    catalog.apps.length ? empty('还没有常用应用','选择应用',manage) : empty('目录为空','添加应用',()=>edit()))
  footer.replaceChildren()
  if (pages>1) for (let i=0;i<pages;i++) {
    const b=button('',()=>changePage(i),page===i?'active':'')
    b.setAttribute('aria-label','第'+(i+1)+'页')
    footer.append(b)
  }
}
function show(name,...nodes) {
  const heading=el('h3',name)
  heading.id='title'
  const close=button('×',()=>dialog.close())
  close.setAttribute('aria-label','关闭')
  heading.append(close)
  const error=el('div','','error')
  error.setAttribute('role','alert')
  dialog.replaceChildren(heading,...nodes,error)
  if (!dialog.open) dialog.showModal()
  dialog.scrollTop=0
}
function row(...children) {
  const r=el('div',null,'row')
  r.append(...children)
  return r
}
const loginModes={direct:'直接打开',assist:'辅助登录',auto:'自动登录'}
const loginProfiles={
  alist:'AList',easytier:'EasyTier',tokengo:'TokenGo',qbit:'qBittorrent',
  emby:'Emby',mtphotos:'MT Photos',fnnas:'飞牛 NAS',musictag:'Music·Tag',
  daoliyu:'道理鱼音乐',smartstrm:'SmartStrm',doccheck:'文档预查',hermes:'Hermes'
}
function vaultStatus(){
  const {auraVault,auraBindings}=document.documentElement.dataset
  const state=['open','locked','empty'].includes(auraVault)?auraVault:''
  let bindings
  try {bindings=JSON.parse(auraBindings||'{}')} catch {}
  return {state,bindings:bindings||{}}
}
function bindingLabel(state,bound){
  if (!state) return '未连接扩展'
  if (state==='locked') return '密码库已锁定'
  return bound==='yes'?'已绑定':bound==='stale'?'需重新绑定':'未绑定'
}
document.addEventListener('aura-vault-change',()=>{
  if(dialog.open)dialog.querySelectorAll('[data-binding-view]').forEach(node=>node.updateBinding())
})
// Keep the filter while navigating inside this dialog, independent of the home search.
let managerQuery=''
dialog.onclose=()=>{if(!dialog.open)managerQuery=''}
const normalizeTerm=s=>(s||'').normalize('NFKC').toLowerCase().replace(/[\p{P}\p{Z}\s]+/gu,'')
function inOrder(value,term) {
  let cursor=0
  for(const ch of term){
    const i=value.indexOf(ch,cursor)
    if(i<0)return false
    cursor=i+ch.length
  }
  return true
}
function manage() {
  if(!dialog.open)managerQuery=''
  const list=el('div',null,'choices')
  const entries=[]
  const input=el('input')
  input.type='search'
  input.id='manageSearch'
  input.placeholder='名称、分组、用途或地址'
  input.setAttribute('aria-label','搜索管理应用')
  input.autocomplete='off'
  input.value=managerQuery
  const clear=button('清空',()=>{input.value='';filter();input.focus()})
  clear.setAttribute('aria-label','清空管理搜索')
  const bar=el('div',null,'manage-search')
  bar.append(input,clear)
  const emptyResult=el('p','没有匹配的应用','manage-empty')
  emptyResult.setAttribute('role','status')
  function filter(){
    managerQuery=input.value
    clear.hidden=!managerQuery
    const terms=managerQuery.split(/\s+/).map(normalizeTerm).filter(Boolean)
    const matches=[],fuzzy=[]
    for(const {node,fields} of entries){
      if(terms.every(t=>fields.some(v=>v.includes(t))))matches.push(node)
      else if(terms.every(t=>fields.some(v=>inOrder(v,t))))fuzzy.push(node)
    }
    list.replaceChildren(...matches,...fuzzy)
    if(!list.childElementCount)list.append(emptyResult)
    list.scrollTop=0
  }
  input.oninput=filter
  input.onkeydown=e=>{
    if(e.isComposing||e.keyCode===229)return
    if(e.key==='Escape'&&input.value){e.preventDefault();clear.click()}
    if(e.key==='Enter'){e.preventDefault();list.querySelector('.edit')?.click()}
    if(e.key==='ArrowDown'){e.preventDefault();list.querySelector('.edit')?.focus()}
  }
  function editFromList(app) {
    const offset=list.scrollTop
    edit(app,()=>{
      manage()
      $('.choices').scrollTop=offset
    })
  }
  for (const a of catalog.apps) {
    const name=el('strong',a.name)
    const meta=el('small')
    name.append(meta)
    meta.dataset.bindingView=''
    meta.updateBinding=()=>{
      const {state,bindings}=vaultStatus()
      const bound=bindings[a.id], how=a.loginMode||'direct'
      const details=[loginModes[how]]
      if(how!=='direct'||bound==='yes'||bound==='stale')details.push(bindingLabel(state,bound))
      meta.replaceChildren(el('span',a.group),el('span',details.join(' · '),'method'))
      meta.title=[a.group,...details].join(' · ')
    }
    meta.updateBinding()
    const open=button('',()=>editFromList(a),'edit')
    open.dataset.i=builtins.indexOf(a.icon)
    open.append(entryIcon(a),name)
    const star=button(a.favorite?'★':'☆',()=>{
      const y=list.scrollTop
      save({apps:catalog.apps.map(b=>b.id===a.id?{...a,favorite:!a.favorite}:b)},()=>{
        manage()
        $('.choices').scrollTop=y
      })
    },'fav')
    star.setAttribute('aria-pressed',!!a.favorite)
    star.setAttribute('aria-label',(a.favorite?'移除常用 ':'标记常用 ')+a.name)
    const fields=[a.name,a.group,a.description,a.lan,a.wan].map(normalizeTerm)
    entries.push({node:row(open,star),fields})
  }
  const tools=row(button('添加应用',()=>editFromList(),'primary'),button('分组管理',manageGroups),button('内网网段',networks),button('备份恢复',backup))
  tools.classList.add('tools')
  const density=field('首页图标大小','iconSize','','select')
  density.input.id='iconSize'
  density.label.className='size-setting'
  for(const [id,name] of Object.entries(sizes))density.input.add(new Option(name,id))
  density.input.value=iconSize
  density.input.onchange=()=>{
    iconSize=density.input.value
    try{localStorage.setItem('aura.grid.size',iconSize)}catch{}
    draw(true)
  }
  filter()
  show('管理应用',tools,density.label,bar,list)
  if(matchMedia('(pointer:fine)').matches)input.focus({preventScroll:true})
}
function field(text,name,value='',kind='text') {
  const input=el(kind==='textarea'||kind==='select'?kind:'input')
  input.name=name
  if (input.tagName==='INPUT') input.type=kind
  const label=el('label',text)
  label.append(input)
  if (kind==='checkbox') {input.checked=!!value;label.className='check'}
  else input.value=value
  return {input,label}
}
function form(title,fields,submit,extra,back=manage) {
  const node=el('form')
  const saveButton=button('保存',null,'primary')
  saveButton.type='submit'
  const controls=row(button('返回',back),saveButton)
  if (extra) controls.prepend(extra)
  node.append(...fields,controls)
  node.onsubmit=e=>{e.preventDefault();submit()}
  show(title,node)
}
function orderGroup(list,from,to){
  if(busy||from===to||to<0||to>=catalog.groups.length)return
  const groups=[...catalog.groups]
  groups.splice(to,0,groups.splice(from,1)[0])
  const scroll=list.scrollTop
  save({groups},()=>{
    manageGroups()
    const next=dialog.querySelector('.group-list')
    next.scrollTop=scroll
    next.children[to].scrollIntoView({block:'nearest'})
  })
}
function groupGrip(list,index){
  const grip=el('span','⠿','group-grip')
  grip.title='拖动调整分组顺序'
  grip.onpointerdown=e=>{
    if(busy||e.button!==0||!e.isPrimary)return
    e.preventDefault()
    const pointer=e.pointerId,item=grip.parentElement
    grip.setPointerCapture(pointer)
    let to=index
    item.classList.add('moving')
    grip.onpointermove=ev=>{
      if(ev.pointerId!==pointer)return
      const box=list.getBoundingClientRect()
      if(ev.clientY<box.top+24)list.scrollTop-=12
      if(ev.clientY>box.bottom-24)list.scrollTop+=12
      const rows=Array.from(list.children)
      const at=rows.findIndex(n=>n.getBoundingClientRect().bottom>ev.clientY)
      to=at<0?rows.length-1:at
      rows.forEach((n,i)=>{
        n.classList.toggle('insert-before',i===to&&to<index)
        n.classList.toggle('insert-after',i===to&&to>index)
      })
    }
    grip.onlostpointercapture=()=>{
      grip.onpointermove=grip.onpointerup=grip.onlostpointercapture=null
      for(const n of list.children)n.classList.remove('moving','insert-before','insert-after')
    }
    grip.onpointerup=ev=>{
      if(ev.pointerId===pointer&&list.isConnected)orderGroup(list,index,to)
    }
  }
  return grip
}
function manageGroups() {
  const tools=row(button('返回',manage),button('新建分组',()=>editGroup(),'primary'))
  tools.classList.add('tools')
  const list=el('div',null,'choices group-list')
  const counts=new Map()
  for(const app of catalog.apps)counts.set(app.group,(counts.get(app.group)||0)+1)
  for(const [index,name] of catalog.groups.entries()){
    const count=counts.get(name)||0
    const label=el('strong',name)
    label.append(el('small',count+' 个应用'))
    const arrows=[-1,1].map(delta=>{
      const move=button(delta<0?'↑':'↓',()=>orderGroup(list,index,index+delta),'group-step')
      move.disabled=index+delta<0||index+delta>=catalog.groups.length
      move.title=(delta<0?'上移':'下移')+name
      move.setAttribute('aria-label',move.title)
      return move
    })
    const item=row(groupGrip(list,index),label,...arrows,button('改名',()=>editGroup(name)),button('删除',()=>removeGroup(name,count),'danger'))
    list.append(item)
  }
  show('分组管理',tools,el('p','拖动左侧手柄或点箭头排序，自动保存。空分组添加应用后显示在首页。','group-hint'),list)
  if(!catalog.groups.length)list.append(el('p','还没有分组','manage-empty'))
}
function saveGroupChange(groups,from,to) {
  const selected=from && labels[tab]===from
  const apps=catalog.apps.map(a=>a.group===from?{...a,group:to}:a)
  const layouts={...catalog.layouts}
  if(from && layouts['g:'+from]){
    if(to && !catalog.groups.includes(to))layouts['g:'+to]=layouts['g:'+from]
    delete layouts['g:'+from]
  }
  save({groups,apps,layouts},()=>{
    if(selected && labels.includes(to))switchTo(labels.indexOf(to))
    manageGroups()
  })
}
function editGroup(from) {
  const name=field('分组名称','groupName',from||'')
  name.input.required=true
  form(from?'修改分组名称':'新建分组',[name.label],()=>{
    const target=name.input.value.trim()
    if(!target || ['常用','全部'].includes(target))return report(new Error('请输入有效名称，“常用”和“全部”为系统标签'))
    if(catalog.groups.some(g=>g!==from && g.toLowerCase()===target.toLowerCase()))return report(new Error('分组名称已存在'))
    if(from===target)return manageGroups()
    saveGroupChange(from?catalog.groups.map(g=>g===from?target:g):[...catalog.groups,target],from,target)
  },null,manageGroups)
  name.input.focus()
  name.input.select()
}
function removeGroup(name,count) {
  const remaining=catalog.groups.filter(g=>g!==name)
  if(!count){
    if(confirm('确认删除空分组「'+name+'」？'))saveGroupChange(remaining,name)
    return
  }
  const hint=el('p','「'+name+'」中有 '+count+' 个应用。删除分组前，请选择接收这些应用的分组。','group-hint')
  if(!remaining.length){
    hint.textContent='「'+name+'」中有 '+count+' 个应用，请先新建一个分组来接收它们。'
    show('删除分组',hint,row(button('返回',manageGroups),button('新建分组',()=>editGroup(),'primary')))
    return
  }
  const dest=field('将应用移至','moveGroup','','select')
  dest.input.add(new Option('请选择目标分组',''))
  for(const g of remaining)dest.input.add(new Option(g,g))
  const remove=button('迁移并删除分组',()=>{
    if(remaining.includes(dest.input.value))saveGroupChange(remaining,name,dest.input.value)
  },'danger')
  remove.disabled=true
  dest.input.onchange=()=>{remove.disabled=!dest.input.value}
  const controls=row(button('取消',manageGroups),remove)
  controls.classList.add('tools')
  show('删除分组',hint,dest.label,controls)
}
function networks() {
  const cidrs=field('内网网段，每行一个 CIDR','cidrs',catalog.cidrs.join('\n'),'textarea')
  cidrs.input.rows=5
  form('内网网段',[cidrs.label],()=>save({cidrs:cidrs.input.value.split(/[\s,，]+/).filter(Boolean)}))
}
function loginSettings(app,lan,wan,stored=app) {
  const panel=el('section',null,'login-settings')
  const method=field('登录方式','loginMode','','select')
  const profile=field('应用类型','loginProfile','','select')
  for(const [id,name] of Object.entries(loginModes))method.input.append(new Option(name,id))
  profile.input.append(new Option('选择类型',''))
  for(const [id,name] of Object.entries(loginProfiles))profile.input.append(new Option(name,id))
  method.input.value=app.loginMode||'direct'
  profile.input.value=app.loginProfile||''
  const binding=el('div',null,'binding')
  const status=el('div')
  status.setAttribute('role','status')
  const action=button('')
  binding.append(status,action)
  const guide=el('details')
  const download=el('a','下载 Aura 扩展')
  download.href='/aura-extension.zip'
  download.download='aura-extension.zip'
  guide.append(el('summary','如何安装浏览器扩展？'),download,
    el('p','解压后打开 Chrome 的扩展程序管理页，启用开发者模式，选择“加载已解压的扩展程序”，选中包含 manifest.json 的文件夹。安装后刷新 Aura。'))
  const hint=el('p')
  panel.append(row(method.label,profile.label),hint,binding,guide)
  panel.dataset.bindingView=''
  const changed=()=>!stored.id||method.input.value!==(stored.loginMode||'direct')||
    profile.input.value!==(stored.loginProfile||'')||lan.input.value.trim()!==(stored.lan||'')||
    wan.input.value.trim()!==(stored.wan||'')
  panel.updateBinding=()=>{
    const {state,bindings}=vaultStatus()
    const bound=app.id&&bindings[app.id]
    const active=method.input.value!=='direct'
    const existing=bound==='yes'||bound==='stale'
    const pending=changed()
    profile.input.disabled=!active
    profile.input.required=active
    hint.textContent=active?(method.input.value==='assist'?'扩展填写账号和密码，由你确认登录。':'扩展填写并提交登录表单，额外验证仍需本人完成。'):
      '仅打开应用网址，不填写账号和密码。'
    binding.hidden=!active&&!existing&&!(state==='locked'&&app.id)
    guide.hidden=!!state
    action.hidden=true
    delete action.dataset.auraBind
    if (binding.hidden) return
    if (!state) {
      status.textContent='未连接扩展，当前只能打开网址。'
    } else if (pending) {
      status.textContent='保存应用设置后即可管理账号绑定。'
    } else {
      status.replaceChildren(el('strong',bindingLabel(state,bound)),
        el('span','账号与密码仅在扩展窗口中管理。'))
      action.textContent=state==='locked'?'解锁密码库':existing?'管理绑定':'绑定账号'
      action.dataset.auraBind=app.id
      action.hidden=false
    }
  }
  for(const {input} of [method,profile,lan,wan])input.addEventListener('input',panel.updateBinding)
  panel.updateBinding()
  return {panel,method,profile,changed}
}
function showRemoval(name,unstar,remove) {
  show('移除「'+name+'」',el('p','取消常用会保留应用。删除应用会从所有分组和图标夹移除它。'),
    row(button('取消',()=>dialog.close()),button('取消常用',unstar,'primary'),button('删除应用',remove,'danger')))
}
function groupPicker({input,label},groups){
  const box=el('div',null,'group-picker'),list=el('div',null,'group-options')
  list.id='group-options'
  list.setAttribute('role','listbox')
  list.setAttribute('aria-label','可选分组')
  box.append(label,list)
  input.autocomplete='off'
  input.setAttribute('role','combobox')
  input.setAttribute('aria-controls',list.id)
  input.setAttribute('aria-autocomplete','list')
  let active=-1
  function close(){
    list.hidden=true
    active=-1
    input.setAttribute('aria-expanded','false')
    input.removeAttribute('aria-activedescendant')
  }
  function choose(name){
    input.value=name
    close()
    input.dispatchEvent(new Event('change',{bubbles:true}))
  }
  function showGroups(query=''){
    close()
    const terms=query.split(/\s+/).map(normalizeTerm).filter(Boolean)
    const matches=groups.filter(g=>{
      const text=normalizeTerm(g)
      return terms.every(t=>inOrder(text,t))
    })
    list.replaceChildren()
    if(!matches.length)return
    matches.forEach((name,i)=>{
      const option=el('div',name)
      option.id=list.id+'-'+i
      option.setAttribute('role','option')
      option.setAttribute('aria-selected',String(name===input.value))
      option.onclick=()=>choose(name)
      list.append(option)
    })
    list.hidden=false
    list.scrollTop=0
    input.setAttribute('aria-expanded','true')
  }
  close()
  list.onmousedown=e=>e.preventDefault()
  input.onfocus=()=>{showGroups();input.select()}
  input.onclick=()=>{showGroups();input.select()}
  input.onblur=close
  input.oninput=()=>showGroups(input.value)
  input.onkeydown=e=>{
    if(e.isComposing||e.keyCode===229)return
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault()
      if(list.hidden)showGroups()
      const n=list.childElementCount
      if(!n)return
      list.children[active]?.classList.remove('active')
      active=e.key==='ArrowDown'?(active+1)%n:active<=0?n-1:active-1
      const option=list.children[active]
      option.classList.add('active')
      input.setAttribute('aria-activedescendant',option.id)
      option.scrollIntoView({block:'nearest'})
    }else if(!list.hidden&&(e.key==='Escape'||e.key==='Enter')){
      e.preventDefault()
      if(e.key==='Enter'&&active>=0)choose(list.children[active].textContent)
      else close()
    }
  }
  return box
}
function edit(app={},onComplete,saveDraft) {
  const availableGroups=saveDraft?[...new Set([...catalog.groups,...labels.slice(2)])]:catalog.groups
  const name=field('名称','name',app.name), group=field('分组','group',app.group || (tab>=2?labels[tab]:availableGroups.includes('应用')?'应用':availableGroups[0]||'应用'))
  name.input.required=group.input.required=true
  const lan=field('内网地址','lan',app.lan,'url'), wan=field('外网地址','wan',app.wan,'url')
  const proxy=field('允许代理','allowProxy',app.allowProxy,'checkbox')
  const proxyFields=[]
  if(catalog.autoProxy || Array.isArray(catalog.proxyApps)){
    const hint=el('small',null,'proxy-hint')
    hint.id='proxyHint'
    proxy.input.setAttribute('aria-describedby',hint.id)
    const updateProxy=event=>{
      const address=lan.input.value.trim()
      let reason=''
      if(wan.input.value.trim())reason='外网地址优先直连。清空外网地址后可开启代理。'
      else if(!address)reason='请先填写内网地址。'
      else if(!catalog.autoProxy){
        if(!catalog.proxyApps.includes(app.id))reason='此应用未列入服务器代理名单。'
        else if(address!==app.lan)reason='修改内网地址后需重新配置代理。'
      }
      proxy.input.disabled=!!reason
      if(reason || event?.target===lan.input)proxy.input.checked=false
      hint.textContent=reason || (catalog.autoProxy?'仅支持允许网段内的 IP 根地址。':'')+
        '从外网经 Aura 访问需先登录 Aura，扩展不会自动填写账号。'
    }
    for(const f of [lan,wan])f.input.addEventListener('input',updateProxy)
    updateProxy()
    proxyFields.push(proxy.label,hint)
  }
  const login=loginSettings(app,lan,wan,saveDraft?catalog.apps.find(a=>a.id===app.id)||{}:app)
  const description=field('用途','description',app.description), favorite=field('常用应用','favorite',app.favorite,'checkbox')
  const icon=field('图标','icon',app.icon||'','hidden')
  const choose=button('选择图标',()=>iconLibrary(icon.input.value,name.input.value,id=>{
    icon.input.value=id
    update()
  }))
  choose.id='chooseIcon'
  const summary=el('div',null,'icon-info')
  summary.append(el('strong','应用图标'),el('small'))
  const preview=()=>symbol({name:name.input.value,icon:icon.input.value})
  const extract=button('提取图标',async()=>{
    const url=catalog.network==='内网'?lan.input.value||wan.input.value:wan.input.value||lan.input.value
    if(!url)return report(new Error('请先填写网址'))
    extract.disabled=true;extract.textContent='提取中…'
    $('.error').textContent=''
    try {
      const result=await api('/api/icon','POST',{url})
      if(!catalog.icons.includes(result.icon))catalog.icons.push(result.icon)
      icon.input.value=result.icon
      update()
      const detail=(result.cached?'历史缓存':'本次下载')+' · '+result.width+' × '+result.height
      summary.lastElementChild.textContent=detail
      notify(detail+'，保存后生效')
    } catch(err) {if(extract.isConnected)report(err)}
    finally {extract.disabled=false;extract.textContent='提取图标'}
  })
  const icons=row(preview(),summary,choose,extract)
  icons.append(icon.input)
  icons.classList.add('iconRow')
  function update(){
    icons.firstElementChild.replaceWith(preview())
    summary.lastElementChild.textContent=iconName(icon.input.value)
  }
  update()
  if(icon.input.value.startsWith('brand-'))loadBrands().then(update).catch(()=>{})
  icon.input.onchange=name.input.oninput=update
  const remove=app.id && !saveDraft && button('删除',()=>{
    if(confirm('确认删除「'+app.name+'」？'))save({apps:catalog.apps.filter(a=>a.id!==app.id)},onComplete)
  },'danger')
  form(app.id?'编辑应用':'添加应用',[icons,row(name.label,groupPicker(group,availableGroups)),lan.label,wan.label,...proxyFields,login.panel,description.label,favorite.label],()=>{
    if(extract.disabled)return report(new Error('请等待图标提取完成'))
    const value={...app,id:app.id || 'app-'+Array.from(crypto.getRandomValues(new Uint8Array(8)),v=>v.toString(16).padStart(2,'0')).join(''),favorite:favorite.input.checked}
    for(const {input} of [name,group,lan,wan,description,icon,login.method,login.profile])value[input.name]=input.value.trim()
    if(proxyFields.length)value.allowProxy=proxy.input.checked
    else if(app.allowProxy && value.lan!==app.lan)value.allowProxy=false
    if(!Object.hasOwn(loginModes,value.loginMode))return report(new Error('请选择登录方式'))
    if(value.loginMode==='direct')value.loginProfile=''
    else if(!Object.hasOwn(loginProfiles,value.loginProfile))return report(new Error('请选择应用类型'))
    if(!value.name||!value.group||['常用','全部'].includes(value.group))return report(new Error('请输入名称和分组，分组不能为“常用”或“全部”'))
    value.group=availableGroups.find(g=>g.toLowerCase()===value.group.toLowerCase())||value.group
    if(!value.lan&&!value.wan)return report(new Error('至少填写一个地址'))
    if(saveDraft)return saveDraft(value)
    const groups=catalog.groups.includes(value.group)?catalog.groups:[...catalog.groups,value.group]
    save({groups,apps:app.id?catalog.apps.map(a=>a.id===app.id?value:a):[...catalog.apps,value]},()=>{
      if(!app.id&&!onComplete){switchTo(1);page=Math.floor((catalog.apps.length-1)/capacity);draw()}
      if(value.loginMode!=='direct'&&login.changed()){
        edit(catalog.apps.find(a=>a.id===value.id),onComplete)
        const panel=dialog.querySelector('.login-settings')
        panel.prepend(el('strong','应用设置已保存'))
        panel.scrollIntoView({block:'center'})
        return
      }
      if(onComplete)onComplete()
      else dialog.close()
      notify('已保存')
    })
  },remove,saveDraft?()=>dialog.close():manage)
  if(saveDraft){
    dialog.querySelector('form').prepend(el('small','返回桌面后点「完成」保存改动。绑定账号前请先完成整理。','group-hint'))
  }
}
function backup() {
  const exportButton=button('导出 JSON',()=>{
    const {apps,cidrs,groups,layouts}=catalog
    const link=el('a')
    link.href=URL.createObjectURL(new Blob([JSON.stringify({apps,cidrs,groups,layouts},null,2)],{type:'application/json'}))
    link.download='Aura.json'
    link.click()
    setTimeout(()=>URL.revokeObjectURL(link.href),1000)
  })
  const picker=el('input')
  picker.type='file';picker.accept='.json';picker.hidden=true
  picker.onchange=async()=>{
    const file=picker.files[0]
    if(!file)return
    try {
      const {apps,cidrs,groups,layouts={}}=JSON.parse(await file.text())
      if(!Array.isArray(apps)||!Array.isArray(cidrs)||(groups!==undefined&&!Array.isArray(groups)))throw new Error('无效的备份文件')
      for(const app of apps) delete app.allowProxy
      if(picker.isConnected&&confirm('将用 '+apps.length+' 个应用和 '+cidrs.length+' 个网段覆盖当前目录并关闭代理授权。确定恢复？'))save({apps,cidrs,layouts,groups:groupNames({apps,groups})})
    } catch(err) {report(err)}
    picker.value=''
  }
  show('备份恢复',el('p','备份包含桌面布局、图标夹、分组、应用地址、内网网段、登录方式及图标名称。扩展绑定的账号、密码和图标文件不在备份中。'),row(exportButton,button('导入 JSON',()=>picker.click())),picker)
}
mode.onchange=()=>{network();draw()}
search.oninput=()=>{page=0;draw()}
$('header button').onclick=manage
dialog.oncancel=e=>{if(busy)e.preventDefault()}
dialog.onclick=e=>{
  if(e.target!==dialog||busy)return
  const r=dialog.getBoundingClientRect()
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)dialog.close()
}
document.onkeydown=e=>{
  if(!catalog||desktop.active()||dialog.open||e.isComposing||e.ctrlKey||e.metaKey||e.altKey||document.activeElement===mode)return
  if(e.key==='/'&&document.activeElement!==search){e.preventDefault();search.focus()}
  if(e.key==='Escape'){switchTo(tab);search.blur()}
  if(e.key==='Enter'&&document.activeElement===search){e.preventDefault();$('.app')?.click()}
  if(e.target.closest('nav')&&['ArrowLeft','ArrowRight'].includes(e.key)){
    switchTo((labels.length+tab+(e.key==='ArrowLeft'?-1:1))%labels.length)
    $('nav .active').focus({preventScroll:true})
  }else if(pages>1&&document.activeElement!==search&&['ArrowLeft','ArrowRight'].includes(e.key)){
    e.preventDefault()
    changePage(page+(e.key==='ArrowLeft'?-1:1))
  }
}
// Keep just the current grid and one adjacent page alive during a swipe.
// Page content is prepared once per direction, never on every touchmove.
function bindSwipe(grid,enabled,paint,updatePager){
  let gesture
  function reset(){
    const g=gesture
    gesture=null
    if(!g?.active)return
    cancelAnimationFrame(g.frame)
    g.neighbor?.remove()
    grid.style.transform=''
    grid.style.willChange=''
    grid.style.transition=''
    document.documentElement.classList.remove('paging')
    if(stopPageMotion===reset)stopPageMotion=null
    clearTimeout(g.timer)
  }
  function move(g){
    const dir=-Math.sign(g.dx)
    if(dir!==g.dir){
      g.neighbor?.remove()
      g.neighbor=null
      g.dir=dir
      const to=page+dir
      if(dir&&to>=0&&to<pages){
        const layer=grid.cloneNode(false)
        layer.removeAttribute('id')
        layer.inert=true
        layer.classList.add('page-out','page-static')
        layer.setAttribute('aria-hidden','true')
        Object.assign(layer.style,{left:g.rect.left+'px',top:g.rect.top+'px',width:g.rect.width+'px'})
        document.body.append(layer)
        paint(layer,to)
        g.neighbor=layer
      }
    }
    const dx=g.neighbor?g.dx:g.dx*.18
    grid.style.transform='translate3d('+dx+'px,0,0)'
    if(g.neighbor)g.neighbor.style.transform='translate3d('+(dx+dir*g.width)+'px,0,0)'
  }
  grid.addEventListener('touchstart',e=>{
    reset()
    if(pages<2||!enabled()||e.touches.length!==1)return
    stopPageMotion?.()
    const t=e.touches[0]
    gesture={x:t.clientX,y:t.clientY,dx:0,time:e.timeStamp,v:0}
  },{passive:true})
  grid.addEventListener('touchmove',e=>{
    const g=gesture
    if(!g||g.settling)return
    if(!enabled()||e.touches.length!==1)return reset()
    const t=e.touches[0],dx=t.clientX-g.x,dy=t.clientY-g.y
    if(!g.active){
      if(Math.max(Math.abs(dx),Math.abs(dy))<12)return
      if(Math.abs(dx)<Math.abs(dy)*1.25)return reset()
      g.active=true
      g.width=innerWidth
      g.rect=grid.getBoundingClientRect()
      g.reduced=matchMedia('(prefers-reduced-motion: reduce)').matches
      stopPageMotion=reset
      document.documentElement.classList.add('paging')
      if(!g.reduced)grid.style.willChange='transform'
    }
    if(e.cancelable)e.preventDefault()
    g.v=(dx-g.dx)/Math.max(8,e.timeStamp-g.time)
    g.time=e.timeStamp
    g.dx=dx
    if(!g.reduced&&!g.frame)g.frame=requestAnimationFrame(()=>{g.frame=0;move(g)})
  },{passive:false})
  grid.addEventListener('touchend',e=>{
    const g=gesture
    if(!g?.active||!enabled())return reset()
    if(e.cancelable)e.preventDefault()
    cancelAnimationFrame(g.frame)
    const d=Math.abs(g.dx)
    const flick=d>=32&&e.timeStamp-g.time<100&&g.v*Math.sign(g.dx)>.45
    const commit=d>=Math.min(105,g.width*.22)||flick
    if(g.reduced){
      const next=page-Math.sign(g.dx)
      reset()
      if(commit&&next>=0&&next<pages){page=next;paint(grid,page);updatePager()}
      return
    }
    move(g)
    g.settling=true
    const incoming=g.neighbor
    const accept=commit&&incoming
    // Commit at release so a quick second swipe starts on the correct page.
    if(accept){
      page+=g.dir
      grid.classList.add('page-static')
      const previous=Array.from(grid.children)
      grid.replaceChildren(...incoming.children)
      incoming.replaceChildren(...previous)
      grid.style.minHeight=incoming.style.minHeight
      const start=grid.style.transform
      grid.style.transform=incoming.style.transform
      incoming.style.transform=start
      updatePager()
    }
    // Flush the final finger position once, then let the compositor settle both layers.
    grid.getBoundingClientRect()
    const duration=accept?220:160
    const transition='transform '+duration+'ms cubic-bezier(.2,.75,.26,1)'
    grid.style.transition=transition
    grid.style.transform='translate3d(0,0,0)'
    if(incoming){
      incoming.style.transition=transition
      incoming.style.transform='translate3d('+((accept?-1:1)*g.dir*g.width)+'px,0,0)'
    }
    g.timer=setTimeout(reset,duration+16)
  },{passive:false})
  grid.addEventListener('touchcancel',reset,{passive:true})
  window.addEventListener('blur',reset)
}
bindSwipe(tiles,()=>!tiles.hidden,paintApps,()=>{
  Array.from(footer.children).forEach((dot,i)=>dot.classList.toggle('active',i===page))
})
const desktop=createDesktop(tile,edit)
clock()
setInterval(clock,15000)
let resizeFrame
function resizeGrid(){
  cancelAnimationFrame(resizeFrame)
  resizeFrame=requestAnimationFrame(()=>draw(true))
}
new ResizeObserver(resizeGrid).observe(nav)
window.addEventListener('resize',resizeGrid)
security.start()
