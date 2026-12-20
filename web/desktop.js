'use strict'
// The editor holds a draft. Only Done commits it through the versioned catalog API.
function createDesktop(appTile,openEditor){
const $=s=>document.querySelector(s), $$=s=>Array.from(document.querySelectorAll(s)), copy=o=>JSON.parse(JSON.stringify(o))
const icons={grid:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',edit:'M14 5l5 5M4 20l5-1L21 7l-5-5L4 14z',undo:'M9 5l-6 6 6 6M3 11h11q7 0 7 8',sort:'M3 5h12M3 11h9M3 17h6M18 8v13m-4-4 4 4 4-4',close:'M5 5l14 14M5 19L19 5',more:'M5 12h.1M12 12h.1M19 12h.1',move:'M9 5h.1M15 5h.1M9 12h.1M15 12h.1M9 19h.1M15 19h.1',plus:'M12 4v16M4 12h16',down:'M5 9l7 7 7-7',prev:'M15 5l-7 7 7 7',next:'M9 5l7 7-7 7',folder:'M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2z'}
const ico=k=>'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="'+(['move','more'].includes(k)?3.3:1.7)+'" stroke-linecap="round" stroke-linejoin="round"><path d="'+icons[k]+'"/></svg>'
const esc=s=>String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
const btn=(a,t,c='',extra='')=>'<button type="button" class="'+c+'" data-act="'+a+'" '+extra+'>'+t+'</button>'

const board=$('#layoutBoard'),pop=$('#layoutPopup'),bottom=$('#layoutBottom'),tools=$('#layoutTools')
const controls=el('div',null,'desk-controls')
tools.after(controls)
const organize=button('',start)
organize.id='organize'
organize.innerHTML=ico('grid')+'<span>整理桌面</span>'
organize.setAttribute('aria-label','整理桌面')
organize.title='整理桌面'
organize.disabled=true
$('header>div:nth-child(2)').append(organize)
// Management and account actions remain reachable during editing. Never
// overwrite the layout draft with a catalog returned by another form.
$('header').addEventListener('click',e=>{
 const b=e.target.closest('button')
 if(!edit||!b||b===organize)return
 if(busy||(historyList.length&&!confirm('放弃尚未保存的桌面更改并继续？'))){
   e.preventDefault();e.stopPropagation();return
 }
 finish(false)
},true)
document.addEventListener('dragstart',e=>{
 if(e.target.closest('.app,.desk-row'))e.preventDefault()
})
const toast=notify
const row=(items,align='center')=>({items,align})
let data=[],apps=[],byID=new Map(),all=[],edit=false,historyList=[],folder='',fp=0,lines=[],cols=5,limit=3,drag=null,menuActions=[],uid=Date.now()
const desk=()=>data[tab],folders=()=>desk().folders,blank=id=>id.startsWith('b:')
const label=id=>byID.get(id)?.name||folders()[id]?.name||'空位'
const topIds=()=>desk().rows.flatMap(r=>r.items)
const viewKey=i=>i===0?'fav':i===1?'all':'g:'+labels[i]
const members=i=>apps.filter(a=>i===0?a.favorite:i===1||a.group===labels[i]).map(a=>a.id)
function initial(i){
 const ids=members(i)
 return {mode:'auto',order:'manual',cols:5,gap:0,rows:ids.length?[row(ids)]:[],folders:{__proto__:null}}
}
function load(){
 edit=false;folder='';historyList=[];dismiss();pop.replaceChildren()
 setApps(copy(catalog.apps))
 data=labels.map((_,i)=>{
   const saved=catalog.layouts?.[viewKey(i)]
   if(!saved)return initial(i)
   const d=copy(saved)
   d.rows??=[];d.folders={__proto__:null,...d.folders}
   const used=new Set(d.rows.flatMap(r=>r.items.flatMap(id=>d.folders[id]?.items||[id])))
   const added=members(i).filter(id=>!used.has(id))
   if(added.length)d.rows.push(row(added))
   return d
 })
 nav.querySelectorAll('button').forEach((b,i)=>b.dataset.tab=i)
 organize.disabled=!apps.length
}
function setApps(list){
 apps=list
 byID=new Map(apps.map(a=>[a.id,a]))
 all=apps.map(a=>a.id)
}
function drawLayout(){
 const custom=!!catalog.layouts?.[viewKey(tab)]&&members(tab).length>0
 const active=edit||(!search.value.trim()&&custom)
 document.body.classList.toggle('organizing',edit)
 board.hidden=bottom.hidden=!active
 tiles.hidden=footer.hidden=active
 if(!active){
   board.replaceChildren();bottom.replaceChildren();tools.replaceChildren();controls.replaceChildren()
   return false
 }
 tiles.replaceChildren()
 footer.replaceChildren()
 if((!pop.firstElementChild||(edit&&!controls.childElementCount))&&(!drag||!board.childElementCount||!controls.childElementCount))render()
 return true
}
const cmp=new Intl.Collator('zh-CN-u-co-pinyin',{numeric:true,sensitivity:'base'})
function newest(id){return Math.max(...(folders()[id]?.items||[id]).map(k=>all.indexOf(k)))}
function sorted(a,order){return [...a].sort((x,y)=>order==='new'?newest(y)-newest(x):(order==='desc'?-1:1)*cmp.compare(label(x),label(y)))}

function head(){
 align()
 controls.innerHTML=edit?btn('undo',ico('undo'),'round','aria-label="撤销" title="撤销" '+(historyList.length?'':'disabled'))+btn('add','添加','action')+btn('cancel','取消','action')+btn('done','完成','primary'):''
 const d=desk(),mode={auto:'自动布局',free:'自由布局',fixed:'每行 '+d.cols+' 个'}[d.mode]
 tools.innerHTML=edit?'<div class="tools">'+btn('layout',ico('grid')+mode+ico('down'))+'<i class="sep"></i>'+btn('sort',ico('sort')+({manual:'排序',asc:'名称升序',desc:'名称降序',new:'最近添加'}[d.order]))+'<i class="sep"></i>'+btn('settings',ico('more'),'','aria-label="更多布局设置"')+'</div>':''
}

// Mount actual application links only outside edit mode. Keep the existing
// launch checks, proxy badges and extension event handling on these links.
function tile(id){return '<span data-mount="'+esc(id)+'"></span>'}
function mount(root){
 for(const slot of root.querySelectorAll('[data-mount]')){
   const id=slot.dataset.mount,f=folders()[id]
   if(blank(id)&&!edit){slot.replaceWith(el('div',null,'space'));continue}
   let node
   if(!edit&&!f){
     const app=byID.get(id)
     node=appTile(app)
     if(folder)node.oncontextmenu=e=>{
       if(!e.shiftKey){e.preventDefault();folder='';pop.replaceChildren();openEditor(app)}
     }
     node.querySelector('.entry-icon').classList.add('icon')
   }else{
     node=button('',null,'app')
     node.dataset.act='tile'
     const text=el('span',label(id))
     if(blank(id)){
       const placeholder=el('b',null,'icon vacancy')
       placeholder.innerHTML=ico('plus')
       node.append(placeholder,text)
     }else if(f){
       const grid=el('div',null,'icon folder')
       grid.style.setProperty('--n',f.cover?1:f.items.length<=4?2:3)
       for(const k of f.cover?[f.cover]:f.items.slice(0,9)){
         const mini=appTile(byID.get(k))
         const glyph=mini.querySelector('b')
         glyph.style.setProperty('--c',mini.style.getPropertyValue('--c'))
         grid.append(glyph)
       }
       node.append(grid,text)
     }else{
       const app=appTile(byID.get(id))
       node.style.setProperty('--c',app.style.getPropertyValue('--c'))
       const glyph=app.querySelector('.entry-icon')
       glyph.classList.add('icon')
       node.append(glyph,text)
     }
   }
   node.classList.add('tile')
   node.dataset.id=id
   node.setAttribute('aria-label',label(id))
   if(edit&&(byID.has(id)||blank(id))){
     const holder=el('div',null,'editable-app')
     const removeButton=button('',null,'remove-app')
     if(blank(id)){
       removeButton.dataset.act='removeBlank'
       removeButton.setAttribute('aria-label','移除此空位')
     }else{
       removeButton.onclick=()=>requestRemoval(id)
       removeButton.setAttribute('aria-label',(tab===0?'移除':'删除')+label(id))
     }
     removeButton.innerHTML=ico('close')
     holder.append(node,removeButton)
     slot.replaceWith(holder)
   }else slot.replaceWith(node)
 }
}
function layout(reveal){
 const viewport=document.documentElement.clientWidth
 const d=desk(),phone=viewport<=760,free=d.mode==='free'
 let list=topIds()
 const ordered=d.order!=='manual'
 if(!free||ordered)list=list.filter(id=>!blank(id))
 if(ordered)list=sorted(list,d.order)
 const compact=list.length>18||(list.length>12&&innerHeight<850)
 const sizeIndex=iconSize==='auto'?(list.length<=6?2:compact?0:1):['small','medium','large'].indexOf(iconSize)
 const desired=(phone?[46,58,72]:[56,76,92])[sizeIndex]
 const width=Math.min(1110,viewport*.96,viewport-(edit?(phone?60:112):20))
 const base=(phone?[72,89,102]:[104,142,166])[sizeIndex]
 const max=free?Math.max(1,...d.rows.map(r=>r.items.length)):d.mode==='fixed'?d.cols:Math.max(1,Math.min(list.length,Math.floor(width/base)))
 // Keep six intentional slots at 360px, including the editor's row controls.
 // Limit the compressed pitch to six columns and preserve larger desktop grids.
 const normal=Math.floor(width/(phone?64:96))
 const snug=phone?Math.min(6,Math.floor(width/(edit?50:56))):0
 cols=Math.min(max,Math.max(1,normal,snug))
 if(phone&&d.mode==='auto'&&sizeIndex===0)cols=Math.min(list.length||1,Math.max(cols,snug))
 if(d.mode==='fixed'&&d.cols>cols)cols=Math.ceil(d.cols/Math.ceil(d.cols/cols))
 if(free&&max===cols+1&&cols>2)cols=Math.max(Math.ceil(max/2),...d.rows.map(r=>r.items.length<max?r.items.length:0))
 if(d.mode==='auto'&&list.length>cols&&list.length<=3*cols)cols=Math.ceil(list.length/Math.ceil(list.length/cols))
 const pitch=Math.min(width/cols,base*1.15)
 const size=Math.min(pitch*.74,desired)
 const preferred=d.gap||(phone?[16,23,28]:[17,32,38])[sizeIndex]
 const gap=edit?Math.max(26,preferred):preferred
 const style=document.body.style
 for(const [k,v] of Object.entries({pitch,size,wide:cols*pitch,gap}))style.setProperty('--'+k,v+'px')
 let n=0
 lines=[]
 for(const [i,r] of (free?d.rows:[row(list)]).entries()){
  const seq=ordered&&free?list.slice(n,n+r.items.filter(x=>!blank(x)).length):r.items
  n+=seq.length
  for(let j=0;j<seq.length;){
    // Balance only the wrapped tail of this row. Never borrow from the next manual row.
    const take=seq.length-j===cols+1&&cols>2?Math.ceil((cols+1)/2):cols
    lines.push({i,j,items:seq.slice(j,j+take),align:r.align})
    j+=take
  }
 }
 const y=board.getBoundingClientRect().top+scrollY
 const stride=size+(phone?25:31)+(edit?(phone?12:20):0)+gap
 const space=innerHeight-y-(edit?84:15)
 let fit=Math.max(1,Math.floor((space+gap)/stride))
 if(lines.length>fit)fit=Math.max(1,Math.floor((space+gap-46)/stride))
 limit=fit;pages=Math.max(1,Math.ceil(lines.length/limit));page=Math.min(page,pages-1)
 if(reveal){
   const index=lines.findIndex(line=>line.items.includes(reveal))
   if(index>=0)page=Math.floor(index/limit)
 }

}
function pager(n,p,prefix){
 if(n<2)return ''
 return '<div class="pages">'+btn(prefix+'prev',ico('prev'),'','aria-label="上一页" '+(!p?'disabled':''))+Array.from({length:n},(_,i)=>btn(prefix+i,'<i></i>',i===p?'on':'','aria-label="第 '+(i+1)+' 页"')).join('')+btn(prefix+'next',ico('next'),'','aria-label="下一页" '+(p===n-1?'disabled':''))+'</div>'
}
function positions(){return new Map($$('.tile').map(t=>[t.dataset.id,t.getBoundingClientRect()]))}
function animate(node,frames,duration=320){if(node&&!matchMedia('(prefers-reduced-motion: reduce)').matches)return node.animate(frames,{duration,easing:'cubic-bezier(.2,.8,.25,1)',fill:'none'})}
function flip(old){
 for(const t of $$('.tile')){
  const a=old.get(t.dataset.id),b=t.getBoundingClientRect()
  if(!a){animate(t,[{opacity:0,transform:'scale(.68)'},{opacity:1,transform:'none'}]);continue}
  if(a.width&&b.width)animate(t,[{transform:'translate('+(a.left-b.left)+'px,'+(a.top-b.top)+'px)'},{transform:'none'}],380)
 }
}
function paintRows(root,indexPage){
 const screenLines=lines.slice(indexPage*limit,(indexPage+1)*limit)
 const split=idx=>'<div class="between" data-break="'+idx+'">'+(edit?btn('split',ico('plus'),'new','aria-label="在此插入新行"'):'')+'</div>'
 root.innerHTML=screenLines.map((r,k)=>{
 const index=k+indexPage*limit
 return (k?split(index):'')+'<div class="desk-row" data-row="'+index+'" style="--align:'+r.align+'">'+(edit?btn('grip',ico('move'),'handle grip','aria-label="拖动整行"'):'')+r.items.map(id=>'<div class="slot">'+tile(id)+'</div>').join('')+(edit?btn('opts',ico('more'),'handle opts','aria-label="行设置"'):'')+'</div>'
 }).join('')+(edit&&screenLines.length?split(indexPage*limit+screenLines.length):'')+(lines.length?'':'<div class="hint">'+'当前页面为空'+'</div>')
 mount(root)
 root.style.minHeight=''
 if(pages>1&&screenLines.length<limit){
   const height=root.querySelector('.desk-row').getBoundingClientRect().height
   const gap=parseFloat(document.body.style.getPropertyValue('--gap'))
   root.style.minHeight=(limit*(height+gap)-(edit?0:gap))+'px'
 }
}
function render(motion=false,reveal){
 stopPageMotion?.()
 const old=motion?positions():null
 document.body.classList.toggle('organizing',edit)
 head();layout(reveal)
 paintRows(board,page)
 bottom.innerHTML=pager(pages,page,'pg')+(edit?'<div class="desk-tip">'+(pages>1?'拖到屏幕两侧或页码翻页 · ':'拖到边缘排序 · ')+'停在图标中心合并 · 点击图标换行或留空</div>':'')
 if(folder&&folders()[folder])showFolder(false);else{folder='';pop.replaceChildren()}
 if(old)flip(old)
}

function start(){
 if(edit||busy||!catalog||dialog.open)return
 historyList=[];edit=true;search.value=''
 for(const group of catalog.groups){
   ensureGroup(group)
 }
 draw()
}
function ensureGroup(group){
 if(labels.includes(group))return
 const index=labels.push(group)-1
 data.push(initial(index))
 const b=button(group,()=>switchTo(index))
 b.dataset.tab=index
 nav.append(b)
}
function revealApp(id){
 folder=Object.keys(folders()).find(key=>folders()[key].items.includes(id))||''
 fp=folder?Math.floor(folders()[folder].items.indexOf(id)/9):0
 render(false,folder||id)
 const tile=(folder?pop:board).querySelector('[data-id="'+id+'"]')
 tile?.scrollIntoView({block:'nearest'})
 return tile
}
function saveDraftApp(app){
 dialog.close()
 mark()
 const previous=byID.get(app.id)
 ensureGroup(app.group)
 setApps(previous?apps.map(a=>a.id===app.id?app:a):[...apps,app])
 const belongs=(a,i)=>a&&(i===1||(i===0?a.favorite:a.group===labels[i]))
 data.forEach((d,i)=>{
   if(!belongs(app,i)){
     if(belongs(previous,i))detach(d,app.id)
   }else if(!belongs(previous,i)){
     if(d.mode==='free'||!d.rows.length)d.rows.push(row([app.id]))
     else d.rows.at(-1).items.push(app.id)
   }
 })
 if(!belongs(app,tab))tab=labels.indexOf(app.group)
 revealApp(app.id)
 toast((previous?'已修改':'已添加')+'「'+app.name+'」，点击完成保存')
}
function detach(d,id){
 for(const r of d.rows)r.items=r.items.filter(k=>k!==id)
 for(const f of Object.values(d.folders))f.items=f.items.filter(k=>k!==id)
 compact(d)
}
function requestRemoval(id){
 if(!edit||busy||drag||!byID.has(id)||performance.now()<blockClick)return
 const name=label(id)
 function apply(unstar){
   if(dialog.open)dialog.close()
   change(()=>{
     if(unstar){
       byID.get(id).favorite=false
       detach(data[0],id)
     }else{
       setApps(apps.filter(app=>app.id!==id))
       for(const d of data)detach(d,id)
     }
   })
   toast('「'+name+'」'+(unstar?'已取消常用':'已移除')+'，可撤销，点击完成保存')
 }
 if(tab!==0)return apply(false)
 showRemoval(name,()=>apply(true),()=>apply(false))
}
async function finish(ok){
 if(busy)return
 if(!ok){install(catalog);return}
 const layouts={...catalog.layouts}
 data.forEach((d,i)=>{
   const k=viewKey(i)
   if(JSON.stringify(initial(i))===JSON.stringify(d))delete layouts[k]
   else layouts[k]=d
 })
 document.body.classList.add('saving-layout')
 try{
   const groups=[...new Set([...catalog.groups,...apps.map(a=>a.group)])]
   await save({apps,layouts,groups},()=>notify('桌面布局已保存'))
 }finally{document.body.classList.remove('saving-layout')}
}
function mark(){
 historyList.push({data:copy(data),apps:apps.map(a=>({...a})),tab,page,folder,fp})
 if(historyList.length>30)historyList.shift()
}
function undo(){
 const v=historyList.pop();if(!v)return
 ;({data,tab,page,folder,fp}=v)
 data.forEach(d=>Object.setPrototypeOf(d.folders,null))
 setApps(v.apps)
 while(labels.length>data.length){labels.pop();nav.lastElementChild.remove()}
 render(true)
}
function manual(){
 const d=desk()
 if(d.mode!=='free'||d.order!=='manual')d.rows=lines.map(r=>row([...r.items],r.align))
 d.mode='free';d.order='manual'
}
function compact(d=desk()){
 for(const [id,f] of Object.entries(d.folders)){
  if(f.cover&&!f.items.includes(f.cover))delete f.cover
  if(f.items.length>1)continue
  for(const r of d.rows)r.items=r.items.flatMap(k=>k===id?f.items:[k])
  delete d.folders[id]
 }
 d.rows=d.rows.filter(r=>r.items.length)
}
function change(fn,convert=false){
 mark()
 if(convert)manual()
 fn();compact();render(true)
}
function locate(id){return desk().rows.find(r=>r.items.includes(id))}
function remove(id){
 const f=Object.values(folders()).find(f=>f.items.includes(id))
 const r=f||locate(id)
 if(r)r.items.splice(r.items.indexOf(id),1)
}
function insert(id,target,after){
 const r=locate(target)
 if(r)r.items.splice(r.items.indexOf(target)+Number(after),0,id)
}
function showFolder(opening){
 const f=folders()[folder];if(!f)return
 const n=Math.ceil(f.items.length/9);fp=Math.min(fp,n-1)
 const origin=board.querySelector('[data-id="'+folder+'"] .icon')?.getBoundingClientRect()
 pop.innerHTML='<div class="popup"><div class="folder-shade"></div><section class="desk-panel" role="dialog" aria-label="图标夹"><div class="flex">'+(edit?btn('folderMenu',ico('more'),'soft round','aria-label="图标夹选项"'):btn('folderEdit',ico('edit'),'soft round','aria-label="编辑图标夹"'))+(edit?'<input aria-label="图标夹名称" maxlength="18" value="'+esc(f.name)+'">':'<h2>'+esc(f.name)+'</h2>')+btn('close',ico('close'),'soft round','aria-label="关闭图标夹"')+'</div><div class="inside">'+f.items.slice(fp*9,fp*9+9).map(tile).join('')+'</div>'+pager(n,fp,'fp')+(edit?'<p>点击名称改名 · 将图标拖到面板外移出</p>'+btn('close','返回桌面','primary overlayBtn'):'')+'</section></div>'
 mount(pop)
 const field=pop.querySelector('input')
 if(field){
  field.onfocus=()=>{mark();field.select()}
  field.oninput=()=>{if(field.value.trim())f.name=field.value.trim()}
  field.onkeydown=e=>{if(e.key==='Enter')field.blur()}
  field.onblur=()=>{field.value=f.name}
 }
 if(opening){
  animate($('.folder-shade'),[{opacity:0},{opacity:1}],300)
  animate($('.desk-panel'),[originFrame(origin),{transform:'none',opacity:1}],360)
 }
}
function originFrame(r){return {transform:r?'translate('+(r.left+r.width/2-innerWidth/2)+'px,'+(r.top+r.height/2-innerHeight/2)+'px) scale(.18)':'scale(.75)',opacity:.1}}
function closeFolder(){
 const layer=pop.firstElementChild
 if(!layer||layer.inert)return
 const id=folder,source=board.querySelector('[data-id="'+id+'"]')
 const origin=source?.querySelector('.icon').getBoundingClientRect()
 const panel=layer.querySelector('.desk-panel'),shade=layer.querySelector('.folder-shade')
 const close=()=>{
   if(layer!==pop.firstElementChild)return
   // Keep the original grid mounted: no entrance animation, refocus or reflow.
   if(source)source.querySelector(':scope > span').textContent=label(id)
   if(edit&&historyList.length)controls.querySelector('[data-act=undo]').disabled=false
   source?.setAttribute('aria-label',label(id))
   layer.remove()
   source?.focus({preventScroll:true})
 }
 // Release the folder before the inert closing layer passes clicks through.
 folder=''
 if(matchMedia('(prefers-reduced-motion: reduce)').matches){close();return}
 layer.inert=true
 const start=getComputedStyle(panel)
 const current={transform:start.transform,opacity:start.opacity}
 const timing={duration:320,easing:'cubic-bezier(.3,0,.16,1)',fill:'forwards'}
 const end=originFrame(origin)
 panel.animate([current,{...end,opacity:0}],timing)
 const fade=shade.animate([{opacity:getComputedStyle(shade).opacity},{opacity:0}],timing)
 fade.finished.then(close,close)
}
function dismiss(){$('#layoutMenus').replaceChildren()}
function menu(anchor,entries){
 const r=anchor.getBoundingClientRect()
 menuActions=entries
 $('#layoutMenus').innerHTML='<div class="menu">'+entries.map((e,i)=>typeof e==='string'?e?'<small>'+esc(e)+'</small>':'<hr>':btn('choice'+i,esc(e[0])+(e[2]?' ✓':''),e[2]?'selected':'')).join('')+'</div>'
 const m=$('.menu'),w=m.offsetWidth,h=m.offsetHeight
 m.style.left=Math.max(8,Math.min(innerWidth-w-8,r.left+r.width/2-w/2))+'px'
 m.style.top=Math.max(8,Math.min(innerHeight-h-8,r.bottom+h+10<innerHeight?r.bottom+6:r.top-h-6))+'px'
}
function menuLayout(a){
 const d=desk()
 const mode=(m,c)=>change(()=>{d.mode=m;if(c)d.cols=c;page=0})
 menu(a,[['自由布局',()=>mode('free'),d.mode==='free'],['自动布局',()=>mode('auto'),d.mode==='auto'],'规则布局 · 窄屏自动折行',...[2,3,4,5,6,8,10].map(n=>['每行 '+n+' 个',()=>mode('fixed',n),d.mode==='fixed'&&d.cols===n])])
}
function menuSort(a){
 const d=desk()
 menu(a,['当前页面',...[['manual','自定义顺序'],['asc','名称升序'],['desc','名称降序'],['new','最近添加']].map(([key,text])=>[text,()=>change(()=>{d.order=key;page=0}),d.order===key]),'',['按名称整理一次',()=>change(()=>{
 const entries=sorted(topIds().filter(id=>!blank(id)),'asc')
 d.order='manual';for(const r of d.rows)r.items=r.items.map(id=>blank(id)?id:entries.shift())
 },true)]])
}
function rowMenu(a,index){
 const items=[...lines[index].items],id=items[0]
 const spaces=items.filter(blank)
 const actions=[]
 if(spaces.length)actions.push([spaces.length===items.length?'删除空行':'清除本行空位',()=>change(()=>spaces.forEach(remove),true)])
 if(index&&spaces.length<items.length)actions.push(['与上一行合并',()=>change(()=>{
   const r=locate(id),idx=desk().rows.indexOf(r)
   if(idx){
     const prev=desk().rows[idx-1]
     if(prev.items.every(blank))prev.items=[]
     prev.items.push(...r.items);r.items=[]
   }
 },true)])
 menu(a,['本行对齐',...[['flex-start','左对齐'],['center','居中'],['flex-end','右对齐']].map(([k,t])=>[t,()=>change(()=>locate(id).align=k,true),lines[index].align===k]),'',['行末留空',()=>change(()=>locate(id).items.push('b:'+uid++),true)],['下方新增一行',()=>newRow(index+1)],...actions])
}
function newRow(idx){
 const l=lines[idx-1]
 change(()=>{
 const r=locate(l.items.at(-1)),rows=desk().rows,at=rows.indexOf(r)
 const tail=r.items.splice(r.items.indexOf(l.items.at(-1))+1)
 rows.splice(at+1,0,row(['b:'+uid++]),...(tail.length?[row(tail,r.align)]:[]))
 },true)
 toast('把图标拖到空位即可放置')
}
function unpack(id){
 change(()=>{const r=locate(id),f=folders()[id];r.items.splice(r.items.indexOf(id),1,...f.items);delete folders()[id];folder=''},true)
}
function moveOut(id){
 change(()=>{remove(id);insert(id,folder,true);folder=''},true)
}
function itemMenu(a,id){
 if(blank(id)){menu(a,[['删除空位',()=>change(()=>remove(id),true)]]);return}
 const editAction=['编辑',()=>openEditor(byID.get(id),null,saveDraftApp)]
 if(folder){
 const f=folders()[folder]
 menu(a,[label(id),editAction,['移出图标夹',()=>moveOut(id)],['设为封面',()=>change(()=>f.cover=id)],['移到最前',()=>change(()=>{remove(id);f.items.unshift(id)})]])
 return
 }
 const actions=[label(id)]
 if(!folders()[id])actions.push(editAction)
 if(folders()[id])actions.push(['打开图标夹',()=>open(id)],['解散图标夹',()=>unpack(id)],'')
 actions.push(['从这里换行',()=>change(()=>{
 const r=locate(id),at=r.items.indexOf(id)
 if(at)desk().rows.splice(desk().rows.indexOf(r)+1,0,row(r.items.splice(at),r.align))
 else toast('已经是本行第一个')
 },true)],['在前面留空',()=>change(()=>insert('b:'+uid++,id,false),true)],['在后面留空',()=>change(()=>insert('b:'+uid++,id,true),true)])
 if(!folders()[id]){
 const options=Object.keys(folders())
 if(options.length)actions.push('移入图标夹',...options.map(k=>[label(k),()=>change(()=>{remove(id);folders()[k].items.push(id)},true)]))
 }
 menu(a,actions)
}

function open(id){if(folders()[id]){folder=id;fp=0;showFolder(true)}}
function turn(dir){
 if(folder)fp=Math.max(0,Math.min(Math.ceil(folders()[folder].items.length/9)-1,fp+dir))
 else return changePage(page+dir,render)
 render()
}
let blockClick=0
document.addEventListener('click',e=>{
 if(busy||performance.now()<blockClick)return
 const a=e.target.closest('[data-act]'),act=a?.dataset.act
 if($('.menu')&&!e.target.closest('.menu')){dismiss();return}
 if(act?.startsWith('choice')){const fn=menuActions[+act.slice(6)][1];dismiss();fn();return}
 if(e.target.matches('.popup,.folder-shade')){closeFolder();return}
 if(!act)return

 if(/^(pg|fp)/.test(act)){
  const arg=act.slice(2)
  if(arg==='prev'||arg==='next')turn(arg==='prev'?-1:1)
  else if(folder){fp=+arg;render()}
  else changePage(+arg,render)
  return
 }
 const id=a.dataset.id
 switch(act){
 case 'removeBlank':{
  const key=a.previousElementSibling.dataset.id
  if(edit&&key&&blank(key))change(()=>remove(key),true)
  break
 }
 case 'tile':if(edit&&!folders()[id])itemMenu(a,id);else open(id);break
 case 'edit': case 'folderEdit':start();break
 case 'add':openEditor({favorite:tab===0},null,saveDraftApp);break
 case 'done':finish(true);break
 case 'cancel':finish(false);break
 case 'undo':undo();break
 case 'close':closeFolder();break
 case 'layout':menuLayout(a);break
 case 'sort':menuSort(a);break
 case 'settings':menu(a,['行间距',...[['紧凑',16],['标准',26],['宽松',42]].map(([t,n])=>[t,()=>change(()=>desk().gap=n),desk().gap===n]),'',['恢复本页默认布局',()=>change(()=>{data[tab]=initial(tab);page=0})]]);break
 case 'opts':rowMenu(a,+a.parentNode.dataset.row);break
 case 'split':newRow(+a.parentNode.dataset.break);break
 case 'folderMenu':{
 const f=folders()[folder]
 menu(a,[['重命名',()=>$('.desk-panel input').focus()],['按名称排序',()=>change(()=>f.items=sorted(f.items,'asc'))],['恢复缩略图封面',()=>change(()=>delete f.cover)],['解散图标夹',()=>unpack(folder)]]);break}
 }
})

document.addEventListener('contextmenu',e=>{
 const finger=e.pointerType==='touch'||e.sourceCapabilities?.firesTouchEvents
 if(drag?.finger||(finger&&e.target.closest('.tile,.grip,.tiles a.app'))){
   e.preventDefault();e.stopPropagation();return
 }
 if(drag?.searching&&e.target.closest('.tiles a.app')){
   e.preventDefault();e.stopPropagation()
 }
},true)
document.addEventListener('contextmenu',e=>{
 const a=e.target.closest('.tile')
 if(!a||!edit)return
 e.preventDefault()
 if(drag?.active)return
 if(drag)endDrag(true)
 itemMenu(a,a.dataset.id)
})
document.addEventListener('keydown',e=>{
 if(dialog.open||busy||(!edit&&!folder)||e.isComposing)return
 if(e.key==='Escape'){
  if(drag)endDrag(true)
  else if($('.menu'))dismiss()
  else if(folder)closeFolder()
  else finish(false)
  return
 }
 if(drag?.active||e.target.matches('input'))return
 if(e.key==='ArrowLeft'||e.key==='ArrowRight')turn(e.key==='ArrowRight'?1:-1)
 if(edit&&(e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='z'){e.preventDefault();undo()}
})
function highlight(target,cls){
 $$('.before,.after,.merge,.over').forEach(n=>n.classList.remove('before','after','merge','over'))
 if(target)target.classList.add(cls)
}
function activate(p){
 if(!drag||p!==drag||busy||!p.node.isConnected||dialog.open)return
 const node=p.node
 p.active=true
 if(document.documentElement.setPointerCapture)document.documentElement.setPointerCapture(p.pointer)
 const g=node.cloneNode(true),r=node.getBoundingClientRect()
 if(g.matches('a')){g.removeAttribute('href');g.classList.add('tile')}
 g.classList.add('ghost');g.removeAttribute('data-id');g.removeAttribute('data-row')
 g.querySelectorAll('[data-id]').forEach(x=>x.removeAttribute('data-id'))
 g.style.width=r.width+'px';g.style.height=r.height+'px';g.style.margin='0'
 p.dx=p.x-r.left;p.dy=p.y-r.top
 p.ghost=g
 if(p.searching){
   tab=1
   start()
   p.node=revealApp(p.id)
   p.node.classList.add('search-hit')
   const hit=p.node
   setTimeout(()=>hit.classList.remove('search-hit'),2200)
 }else if(!edit){
 start()
 const offset=lines.findIndex(l=>l.items.includes(p.id))
 if(offset>=0&&Math.floor(offset/limit)!==page){page=Math.floor(offset/limit);render()}
 p.node=(folder?pop:board).querySelector('[data-id="'+p.id+'"]')||node
}
 p.originPage=page
 if(!folder&&pages>1){
  p.zone=Math.min(112,Math.max(30,innerWidth*.08))
  p.cues=el('div',null,'drag-cues')
  p.cues.setAttribute('aria-hidden','true')
  p.cues.innerHTML='<i>'+ico('prev')+'</i><i>'+ico('next')+'</i>'
  document.body.append(p.cues)
  updateCues(p)
 }
 document.body.classList.add('dragging')
 document.body.append(g);p.node.classList.add('source')
 positionGhost(p,p.x,p.y)
}
function positionGhost(p,x,y){p.ghost.style.left=x-p.dx+'px';p.ghost.style.top=y-p.dy+'px'}
document.addEventListener('pointerdown',e=>{
 if(e.pointerType==='touch'&&!e.isPrimary){endDrag(true);return}
 if(busy||dialog.open||drag||e.button!==0||$('.menu'))return
 let a=e.target.closest('.tile,.grip,.tiles a.app')
 if(!a)return
 const rowDrag=a.classList.contains('grip')
 if(rowDrag)a=a.closest('.desk-row')
 const p=drag={finger:e.pointerType==='touch',searching:!!search.value.trim(),x:e.clientX,y:e.clientY,id:a.dataset.id,row:rowDrag?+a.dataset.row:null,node:a,pointer:e.pointerId}
 if(!edit||p.finger)p.timer=setTimeout(()=>activate(p),p.finger?380:500)
})
// Capture on a persistent element: both the tile and the pager are rebuilt
// when turning a page. Repeat at screen edges, but keep explicit page targets single-shot.
function pageDrop(p,to){
 if(to<0||to>=pages||to===page)return
 clearTimeout(p.mergeTimer)
 p.hover=null
 highlight()
 changePage(to,render)
 const source=p.row===null?board.querySelector('[data-id="'+p.id+'"]'):board.querySelector('[data-row="'+p.row+'"]')
 if(source){p.node=source;source.classList.add('source')}
 p.op=null
 if(page===p.originPage)return
 const first=board.querySelector('.tile')
 if(!first)return
 if(p.row!==null){
  p.op={type:'row',pos:page*limit}
 }else{
  p.op={type:'insert',key:first.dataset.id,after:false}
 }
 highlight(first,'before')
}
function scheduleEdge(p,side){
 const to=page+(side==='next'?1:-1)
 if(to<0||to>=pages)return
 p.cues.dataset.active=side
 p.edgeTimer=setTimeout(()=>{
  if(drag!==p||p.edge!==side)return
  pageDrop(p,to)
  updateCues(p)
  scheduleEdge(p,side)
 },720)
}
function dragPager(p,x,y,hit){
 if(folder||pages<2)return false
 const button=hit?.closest('#layoutBottom [data-act^="pg"]')
 const side=x<=p.zone?'prev':x>=innerWidth-p.zone?'next':''
 // The outer strip must remain usable even when a tile fills the last column.
 const key=button?.dataset.act||(!hit?.closest('nav')&&(!hit?.closest('.tile')||Math.min(x,innerWidth-x)<18)?side:'')
 if(key!==p.edge){
  clearTimeout(p.edgeTimer)
  p.edge=key
  p.destination=null
  p.cues?.removeAttribute('data-active')
  bottom.querySelector('.drag-target')?.classList.remove('drag-target')
  if(key){
   const to=key==='prev'||key==='pgprev'?page-1:key==='next'||key==='pgnext'?page+1:Number(key.slice(2))
   if(to>=0&&to<pages&&to!==page){
    p.destination=to
    if(button)button.classList.add('drag-target')
    else p.cues.dataset.active=side
    p.edgeTimer=setTimeout(()=>{
     if(drag!==p||p.edge!==key)return
     p.destination=null
     pageDrop(p,to)
     updateCues(p)
     // No pending destination during repeats: release drops on the visible page.
     if(!button)scheduleEdge(p,side)
    },480)
   }
  }
 }
 if(!key)return false
 clearTimeout(p.mergeTimer)
 p.hover=null
 if(p.destination!==null||page===p.originPage){p.op=null;highlight()}
 return true
}
function updateCues(p){
 if(!p.cues)return
 p.cues.removeAttribute('data-active')
 p.cues.firstElementChild.hidden=page===0
 p.cues.lastElementChild.hidden=page===pages-1
}
function point(x,y){
 const p=drag;if(!p?.active)return
 p.lastX=x;p.lastY=y
 positionGhost(p,x,y)
 let hit=document.elementFromPoint(x,y)
 if(dragPager(p,x,y,hit))return
 if(stopPageMotion){
  stopPageMotion()
  hit=document.elementFromPoint(x,y)
 }
 const tile=hit?.closest('.tile'),r=hit?.closest('.desk-row'),gap=hit?.closest('.between'),tabBtn=hit?.closest('[data-tab]')
 const key=tile?.dataset.id
 let target,cls,op
 if(folder&&!hit?.closest('.desk-panel')){
  op={type:'out'};target=$('.desk-panel');cls='over'
 }else if(p.row!==null){
  if(gap||r){
   const pos=gap?+gap.dataset.break:+r.dataset.row+(y>r.getBoundingClientRect().top+r.offsetHeight/2?1:0)
   op={type:'row',pos};target=gap||r;cls='over'
  }
 }else if(tabBtn&&+tabBtn.dataset.tab!==tab&&!blank(p.id)){
  target=tabBtn;cls='over';op={type:'tab',to:+tabBtn.dataset.tab}
 }else if(gap){
  target=gap;cls='over';op={type:'new',pos:+gap.dataset.break}
 }else if(tile&&key!==p.id){
  const b=tile.getBoundingClientRect(),rel=(x-b.left)/b.width
  target=tile
  if(blank(key)){op={type:'replace',key};cls='over'}
  else{
   const center=Math.abs(rel-.5)<.23&&!folder&&!blank(p.id)&&!folders()[p.id]
   if(center){
    if(p.hover!==key){
     p.hover=key;clearTimeout(p.mergeTimer)
     p.mergeTimer=setTimeout(()=>{if(drag===p&&p.hover===key){p.op={type:'merge',key};highlight(tile,'merge')}},450)
    }
    if(p.op?.type==='merge'&&p.op.key===key){op=p.op;cls='merge'}
   }else p.hover=null
   if(!op){const after=rel>.5;op={type:'insert',key,after};cls=after?'after':'before'}
  }
 }else if(r&&!tile){
  const li=lines[+r.dataset.row].items
  const after=x>r.getBoundingClientRect().left+r.offsetWidth/2
  const k=after?li.at(-1):li[0]
  if(k!==p.id){
   target=r.querySelector('[data-id="'+k+'"]')
   if(blank(k)&&!blank(p.id)){op={type:'replace',key:k};cls='over'}
   else{op={type:'insert',key:k,after};cls=after?'after':'before'}
  }
 }
 if(!key||p.hover!==key){clearTimeout(p.mergeTimer);p.hover=null}
 p.op=op;highlight(target,cls)
}
document.addEventListener('pointermove',e=>{
 const p=drag;if(!p||p.pointer!==e.pointerId)return
 if(!p.active){
  if(Math.hypot(p.x-e.clientX,p.y-e.clientY)<(p.finger?12:7))return
  clearTimeout(p.timer)
  if(!edit&&p.finger){endDrag(true);return}
  activate(p)
  if(!p.active)return
 }
 e.preventDefault();point(e.clientX,e.clientY)
},{passive:false})

// A drag into 常用 changes the favorite bit. Moving to a named group
// changes the actual membership and drops stale placements in the old group.
function moveToTab(id,to){
 if(to===1){toast('全部已包含所有应用');return}
 const target=data[to],f=folders()[id]
 const ids=(f?.items||[id]).filter(k=>{const a=byID.get(k);return to===0?!a.favorite:a.group!==labels[to]})
 if(!ids.length){toast('目标页面已有这些应用');return}
 change(()=>{
   for(const k of ids){
     const app=byID.get(k)
     if(to===0)app.favorite=true
     else{
       const source=data[labels.indexOf(app.group)]
       if(source)detach(source,k)
       app.group=labels[to]
     }
   }
   if(f&&ids.length>1){
     const k='f:'+uid++
     target.folders[k]={name:f.name,items:ids}
     target.rows.push(row([k]))
   }else target.rows.push(row(ids))
 })
 toast((to===0?'已添加到常用':'已移至「'+labels[to]+'」')+'，点击完成保存')
}
// A wide saved row can span multiple visible lines. A deliberate cross-line
// drop makes the touched lines independent, without freezing other wraps.
function separateDropLines(id,key){
 const source=lines.find(l=>l.items.includes(id))
 const target=key&&lines.find(l=>l.items.includes(key))
 if(!source||source===target)return
 for(const line of [source,target]){
   if(!line)continue
   const first=line.items[0],r=locate(first)
   if(r.items.length===line.items.length)continue
   const start=r.items.indexOf(first),end=start+line.items.length
   const parts=[r.items.slice(0,start),line.items,r.items.slice(end)]
   const rows=desk().rows
   rows.splice(rows.indexOf(r),1,...parts.filter(a=>a.length).map(a=>row([...a],r.align)))
 }
}
function applyDrop(p){
 const {id,op}=p
 if(!op)return
 const {key,type,after,pos,to}=op
 if(type==='out'){moveOut(id);return}
 if(type==='tab'){moveToTab(id,to);return}
 if(type==='row'&&(p.row===pos||p.row+1===pos))return
 change(()=>{
  const d=desk(),rows=d.rows
  if(folder){
   const f=folders()[folder]
   remove(id);f.items.splice(f.items.indexOf(key)+Number(after),0,id);return
  }
  separateDropLines(type==='row'?lines[p.row].items[0]:id,key)
  if(type==='row'||type==='new'){
   const ref=lines[pos]?.items[0]
   let idx=ref?rows.indexOf(locate(ref)):rows.length
   if(ref){
    const r=locate(ref),at=r.items.indexOf(ref)
    if(at)rows.splice(++idx,0,row(r.items.splice(at),r.align))
   }
   if(type==='new'){remove(id);rows.splice(idx,0,row([id]))}
   else{
    const src=lines[p.row],srcRow=locate(src.items[0])
    const dest=rows[idx]
    const moving=src.items.slice()
    moving.forEach(remove)
    rows.splice(dest?rows.indexOf(dest):rows.length,0,row(moving,srcRow.align))
   }
   return
  }
  remove(id)
  if(type==='replace'){insert(id,key,false);remove(key)}
  if(type==='insert')insert(id,key,after)
  if(type==='merge'){
   if(folders()[key])folders()[key].items.push(id)
   else{
    const k='f:'+uid++,r=locate(key)
    folders()[k]={name:'新建图标夹',items:[key,id]}
    r.items[r.items.indexOf(key)]=k
   }
  }
 },true)
 // Reflow may move a full row across a page boundary. Follow the item.
 if(!folder&&page!==p.originPage&&p.row===null){
  const moved=lines.findIndex(l=>l.items.some(k=>k===id||folders()[k]?.items.includes(id)))
  if(moved>=0&&Math.floor(moved/limit)!==page){page=Math.floor(moved/limit);render()}
 }
 if(type==='merge')toast('已合并 · 点击图标夹可改名')
}
function endDrag(cancel){
 const p=drag;if(!p)return
 drag=null;clearTimeout(p.timer);clearTimeout(p.mergeTimer);clearTimeout(p.edgeTimer)
 if(!p.active)return
 if(document.documentElement.hasPointerCapture?.(p.pointer))document.documentElement.releasePointerCapture(p.pointer)
 if(!cancel&&p.destination!=null)pageDrop(p,p.destination)
 p.cues?.remove()
 bottom.querySelector('.drag-target')?.classList.remove('drag-target')
 p.ghost.remove();p.node.classList.remove('source');highlight()
 if(cancel&&!folder&&page!==p.originPage)changePage(p.originPage,render)
 document.body.classList.remove('dragging');blockClick=performance.now()+140
 if(!cancel){
  const merge=p.op?.type==='merge'
  const old=merge?document.querySelector('[data-id="'+p.op.key+'"] .icon')?.getBoundingClientRect():null
  applyDrop(p)
  if(merge&&old){
   const target=Object.keys(folders()).find(k=>folders()[k].items.includes(p.id))
   const dest=board.querySelector('[data-id="'+target+'"] .icon')
   if(dest){
    const b=dest.getBoundingClientRect()
    const fly=p.ghost.querySelector('.icon,.entry-icon')
    fly.classList.add('ghost')
    Object.assign(fly.style,{left:(p.lastX-b.width/2)+'px',top:(p.lastY-b.height/2)+'px'})
    document.body.append(fly)
    const effect=animate(fly,[{transform:'scale(1)'},{transform:'translate('+(b.left+b.width/2-p.lastX)+'px,'+(b.top+b.height/2-p.lastY)+'px) scale(.27)',opacity:.1}],260)
    if(effect)effect.onfinish=()=>fly.remove();else fly.remove()
    animate(dest,[{transform:'scale(.83)'},{transform:'scale(1.12)',offset:.65},{transform:'scale(1)'}],360)
   }
  }
 }
}
document.addEventListener('pointerup',e=>{if(drag?.pointer===e.pointerId)endDrag(false)})
document.addEventListener('pointercancel',e=>{if(drag?.pointer===e.pointerId)endDrag(true)})

window.addEventListener('blur',()=>endDrag(true))
// Touch Events keep their original target even when start() rebuilds the grid.
// Block native panning only after the hold, leaving quick swipes to the browser.
for(const root of [tiles,board,pop])root.addEventListener('touchstart',e=>{
 const p=drag
 if(!p?.finger||e.touches.length!==1)return
 const stop=ev=>{if(p.active&&ev.cancelable)ev.preventDefault()}
 const target=e.target
 // A delayed browser callout can still be sent to the detached anchor.
 const anchor=target.closest('a.app')
 if(anchor)anchor.addEventListener('contextmenu',stopMenu,true)
 function stopMenu(ev){ev.preventDefault();ev.stopImmediatePropagation()}
 function cleanup(ev){
   anchor?.removeEventListener('contextmenu',stopMenu,true)
   stop(ev)
   target.removeEventListener('touchmove',stop)
   target.removeEventListener('touchend',cleanup)
   target.removeEventListener('touchcancel',cleanup)
 }
 target.addEventListener('touchmove',stop,{passive:false})
 target.addEventListener('touchend',cleanup,{passive:false})
 target.addEventListener('touchcancel',cleanup)
},{capture:true,passive:false})
let touch
document.addEventListener('touchstart',e=>{touch=e.target.closest('.inside')?e.touches[0]:null},{passive:true})
document.addEventListener('touchend',e=>{
 if(edit||!touch)return
 const t=e.changedTouches[0],x=t.clientX-touch.clientX
 if(Math.abs(x)>50&&Math.abs(x)>Math.abs(t.clientY-touch.clientY)*1.5)turn(x<0?1:-1)
},{passive:true})
bindSwipe(board,()=>!edit&&!folder,paintRows,()=>{
   bottom.innerHTML=pager(pages,page,'pg')
 })
 return {load,draw:drawLayout,active:()=>edit||!!folder}
}
