'use strict'

// The service worker is the only writer. No plaintext records or master
// passwords are cached between calls, even while the vault is unlocked.
const Vault = (() => {
  const local = chrome.storage.local
  const session = chrome.storage.session
  const diskKey = 'auraVault'
  const sessionKey = 'auraVaultKey'
  const encoder = new TextEncoder()
  const decoder = new TextDecoder('utf-8', {fatal:true})
  const aad = encoder.encode('Aura/v1/PBKDF2-SHA256/600000/AES-256-GCM')
  const invalid = '密码库格式异常或版本不受支持，已停止写入'
  const locked = '请先解锁密码库'
  const storageError = '浏览器存储操作失败，请检查扩展权限和可用空间'
  const fail = message => { throw new Error(message) }
  const random = count => crypto.getRandomValues(new Uint8Array(count))

  function encode(bytes) {
    let str = ''
    for (let i=0;i<bytes.length;i+=8192) {
      str += String.fromCharCode(...bytes.subarray(i,i+8192))
    }
    return btoa(str)
  }
  function decode(value, size) {
    try {
      const data = Uint8Array.from(atob(value),c=>c.charCodeAt(0))
      if (typeof value==='string' && (size ? data.length===size : data.length>=16) && encode(data)===value) return data
    } catch {}
    fail(invalid)
  }

  // Serialize reads, writes and lock transitions, including after rejections.
  let queue = Promise.resolve()
  let restricted = false
  const serial = fn => (...args) => {
    const job = queue.then(async()=>{
      if (!restricted) {
        try {
          await Promise.all([local,session].map(area=>area.setAccessLevel({accessLevel:'TRUSTED_CONTEXTS'})))
          restricted = true
        } catch { fail(storageError) }
      }
      return fn(...args)
    })
    queue = job.then(()=>{},()=>{})
    return job
  }
  async function storage(op) {
    try { return await op() } catch { fail(storageError) }
  }
  async function read() {
    const data = await storage(()=>local.get(diskKey))
    if (!Object.hasOwn(data,diskKey)) return null
    const doc = data[diskKey]
    if (doc?.version!==1) fail(invalid)
    return {salt:decode(doc.salt,16),iv:decode(doc.iv,12),cipher:decode(doc.cipher)}
  }
  function validateNew(password) {
    if (typeof password!=='string' || password.trim().length<12) fail('主密码至少需要 12 个字符')
  }
  async function derive(password,salt) {
    if (typeof password!=='string' || !password) fail('请输入主密码')
    const input = encoder.encode(password)
    try {
      const base = await crypto.subtle.importKey('raw',input,'PBKDF2',false,['deriveBits'])
      return new Uint8Array(await crypto.subtle.deriveBits(
        {name:'PBKDF2',hash:'SHA-256',salt,iterations:600000},base,256))
    } finally { input.fill(0) }
  }
  const importKey = raw => crypto.subtle.importKey('raw',raw,'AES-GCM',false,['encrypt','decrypt'])
  const params = iv => ({name:'AES-GCM',iv,additionalData:aad,tagLength:128})
  async function decrypt(doc,key) {
    let bytes
    try {
      bytes = new Uint8Array(await crypto.subtle.decrypt(params(doc.iv),key,doc.cipher))
      const records = JSON.parse(decoder.decode(bytes))
      if (records && typeof records==='object' && !Array.isArray(records)) {
        return Object.assign(Object.create(null),records)
      }
    } catch {} finally { bytes?.fill(0) }
    fail('主密码不正确或密码库已损坏')
  }
  async function save(salt,key,records) {
    const iv = random(12)
    let bytes, cipher
    try {
      bytes = encoder.encode(JSON.stringify(records))
      cipher = await crypto.subtle.encrypt(params(iv),key,bytes)
    } catch { fail('无法加密账号记录') } finally { bytes?.fill(0) }
    const doc = {version:1,salt:encode(salt),iv:encode(iv),cipher:encode(new Uint8Array(cipher))}
    await storage(()=>local.set({[diskKey]:doc}))
  }
  const forget = () => storage(()=>session.remove(sessionKey))
  async function remember(salt,raw) {
    const value = {salt:encode(salt),key:encode(raw)}
    await storage(()=>session.set({[sessionKey]:value}))
  }
  async function currentKey(doc) {
    const cached = (await storage(()=>session.get(sessionKey)))[sessionKey]
    if (!cached || cached.salt!==encode(doc.salt)) return null
    const raw = decode(cached.key,32)
    try { return await importKey(raw) } finally { raw.fill(0) }
  }
  async function open() {
    const doc = await read()
    const key = doc && await currentKey(doc)
    if (!key) fail(locked)
    return {salt:doc.salt,key,records:await decrypt(doc,key)}
  }
  async function initialize(password,records) {
    validateNew(password)
    const salt = random(16)
    const raw = await derive(password,salt)
    try {
      await save(salt,await importKey(raw),records)
      // A failed session write cannot undo an already committed password change.
      try { await remember(salt,raw) }
      catch { fail('新主密码已保存，请用新主密码重新解锁') }
    } finally { raw.fill(0) }
  }
  function checkId(id) {
    if (typeof id!=='string' || !id) fail('缺少应用标识')
  }
  return Object.freeze({
    state:serial(async()=>{
      const doc = await read()
      if (!doc) return 'empty'
      return await currentKey(doc) ? 'open' : 'locked'
    }),
    unlock:serial(async password=>{
      const doc = await read()
      if (!doc) return initialize(password,Object.create(null))
      const raw = await derive(password,doc.salt)
      try {
        await decrypt(doc,await importKey(raw))
        await remember(doc.salt,raw)
      } finally { raw.fill(0) }
    }),
    lock:serial(forget),
    change:serial(async(oldPassword,nextPassword)=>{
      const doc = await read()
      if (!doc || !await currentKey(doc)) fail(locked)
      validateNew(nextPassword)
      const raw = await derive(oldPassword,doc.salt)
      try {
        const records = await decrypt(doc,await importKey(raw))
        await initialize(nextPassword,records)
      } finally { raw.fill(0) }
    }),
    records:serial(async()=>(await open()).records),
    ids:serial(async()=>Object.keys((await open()).records)),
    get:serial(async id=>{
      checkId(id)
      return (await open()).records[id] ?? null
    }),
    put:serial(async(id,record)=>{
      checkId(id)
      if (!record || typeof record!=='object' || Array.isArray(record)) fail('账号记录无效')
      const {salt,key,records} = await open()
      records[id] = record
      await save(salt,key,records)
    }),
    remove:serial(async id=>{
      checkId(id)
      const {salt,key,records} = await open()
      if (Object.hasOwn(records,id)) {
        delete records[id]
        await save(salt,key,records)
      }
    })
  })
})()
