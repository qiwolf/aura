'use strict'
const routes={
  alist:'/@login',easytier:'/',tokengo:'/ui/',qbit:'/',emby:'/web/index.html',
  mtphotos:'/login',fnnas:'/login',musictag:'/login',daoliyu:'/login',
  smartstrm:'/login',doccheck:'/',hermes:'/login'
}
function loginURL(app,raw){
  if(!raw || !Object.hasOwn(routes,app.loginProfile))return ''
  const u=new URL(raw)
  if(!['https:','http:'].includes(u.protocol)||u.username||u.password)return ''
  if(u.pathname==='/'&&!u.search&&!u.hash)u.pathname=routes[app.loginProfile]
  return u.href
}
function atLogin(job,href){
  if(href===job.url)return true
  const u=new URL(href)
  if(u.username||u.password||u.search||u.origin+u.pathname!==job.url)return false
  return job.profile==='easytier'&&u.hash==='#/auth' ||
    job.profile==='emby'&&/^#!\/startup\/(manual)?login\.html(?:\?serverId=[a-z0-9-]+)?$/i.test(u.hash)
}
function describe(app,record){
  const {id,name,loginProfile,loginMode,lan,wan}=app
  const targets=[...new Set([lan,wan].map(raw=>loginURL(app,raw)).filter(Boolean))]
  const scope=JSON.stringify([id,loginProfile,lan,wan,targets])
  const signature=JSON.stringify([scope,loginMode])
  return {id,name,loginProfile,loginMode,lan,wan,targets,scope,signature,
    username:record?.scope===scope?record.username:'',exists:!!record}
}
