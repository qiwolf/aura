'use strict'

const $ = id => document.getElementById(id)
let current, generation = 0
function notice(id, text = '') {
  $(id).textContent = text
  $(id).hidden = !text
}

async function send(kind, data = {}) {
  const result = await chrome.runtime.sendMessage({kind, ...data}).catch(() => null)
  if (!result || result.error) throw Error(result?.error || '无法连接扩展，请重新打开账号页')
  return result
}

// A lock notification invalidates any pending response, including a permission prompt.
async function run(action) {
  const version = ++generation
  notice('saved')
  notice('error')
  document.querySelectorAll('button').forEach(b => b.disabled = true)
  try {
    const result = await action(() => version === generation)
    if (version !== generation) return
    render(result)
  } catch (e) {
    if (version === generation) notice('error', e.message)
  } finally {
    if (version === generation) document.querySelectorAll('button').forEach(b => b.disabled = false)
  }
}

function reset() {
  current = null
  for (const form of document.forms) form.reset()
  for (const id of ['access', 'editor', 'manager', 'lock']) $(id).hidden = true
  $('settings').open = false
  $('items').replaceChildren()
  $('targets').replaceChildren()
  $('title').textContent = '本机密码库'
  $('hint').textContent = ''
}

function render({state, app, items, navigating, saved}) {
  reset()
  if (navigating) {
    $('title').textContent = '正在打开应用'
    return
  }
  if (state !== 'open') {
    const create = state === 'empty'
    $('title').textContent = create ? '创建本机密码库' : '解锁密码库'
    $('hint').textContent = create ? '请设置独立的主密码。忘记后无法找回已保存的应用密码。' : '输入主密码，解锁当前浏览器中的应用账号。'
    $('access').hidden = false
    $('repeat').hidden = !create
    $('confirm').required = create
    $('master').autocomplete = create ? 'new-password' : 'off'
    $('unlock').textContent = create ? '创建并解锁' : '解锁'
    $('master').focus()
    return
  }
  $('lock').hidden = false
  notice('saved', saved)
  if (app) {
    current = app
    $('title').textContent = app.name
    const direct = !['auto','assist'].includes(app.loginMode)
    for(const control of [document.querySelector('.addresses'),$('username').parentElement,$('password').parentElement,$('bind')])control.hidden=direct
    $('forget').hidden = !app.exists
    $('editor').hidden = false
    if(direct){
      $('warning').hidden = true
      $('hint').textContent = app.exists ? '当前为直接打开，已停用自动填写。可解除之前的账号绑定。' : '此应用未绑定账号。请先在 Aura 选择辅助登录或自动登录。'
      return
    }
    $('hint').textContent = app.exists && !app.username ? '绑定信息已变化，请核对登录地址并重新输入账号和密码。' : '请填写这个应用的登录账号和密码。'
    $('mode').textContent = app.loginMode === 'auto' ? '自动登录 · 填写并提交' : '辅助登录 · 填写后由你提交'
    let insecure = false
    for (const target of app.targets) {
      const url = new URL(target)
      const local = ['localhost', '[::1]'].includes(url.hostname) || /^127\./.test(url.hostname) && /^\d+(\.\d+){3}$/.test(url.hostname)
      if (url.protocol === 'http:' && !local) insecure = true
      const li = document.createElement('li')
      li.textContent = url.href
      $('targets').append(li)
    }
    $('warning').hidden = !insecure
    $('consent').required = insecure
    $('username').value = app.username || ''
    passwordRule()
    $('bind').textContent = app.exists ? '保存绑定' : '绑定账号'
  } else {
    $('title').textContent = '已绑定的应用'
    $('hint').textContent = items.length ? '请从 Aura 的应用管理页添加或更新账号。' : '还没有绑定账号。请从 Aura 的应用管理页开始绑定。'
    for (const item of items) {
      const row = document.createElement('div')
      row.className = 'item'
      const name = document.createElement('div')
      name.textContent = item.name
      const username = document.createElement('small')
      username.textContent = item.username
      name.append(username)
      const button = document.createElement('button')
      button.className = 'danger'
      button.textContent = '解除绑定'
      button.onclick = () => forget(item)
      row.append(name, button)
      $('items').append(row)
    }
    $('manager').hidden = false
  }
}

function passwordRule() {
  const keep = current?.username && current.username === $('username').value
  $('password').required = !keep
  $('password').placeholder = keep ? '留空保留原密码' : '请输入应用密码'
}
$('username').oninput = passwordRule

async function update(kind, data, saved) {
  await send(kind, data)
  reset()
  return {...await send('view'), saved}
}

function forget(item) {
  if (confirm('解除「' + item.name + '」的绑定并删除本机保存的账号密码？')) {
    run(() => update('forget', {id:item.id}, '已解除绑定'))
  }
}
$('forget').onclick = () => forget(current)

$('editor').onsubmit = event => {
  event.preventDefault()
  run(async active => {
    const {signature, targets} = current
    const username = $('username').value
    const password = $('password').value
    if (!username.trim() || (!password && username !== current.username)) throw Error('请填写应用账号和密码')
    if (!targets.length) throw Error('没有可用的登录地址')
    const origins = [...new Set(targets.map(target => {
      const url = new URL(target)
      return url.protocol + '//' + url.hostname + '/*'
    }))]
    // Keep the permission request in the submit gesture, before any worker request.
    const granted = await chrome.permissions.request({origins}).catch(() => false)
    if (!active()) return
    if (!granted) throw Error('未获得网站访问权限，账号绑定未更改')
    return update('bind', {signature, username, password}, '绑定已保存，可以关闭此页')
  })
}

$('access').onsubmit = event => {
  event.preventDefault()
  run(() => {
    const password = $('master').value
    if ($('confirm').required && password !== $('confirm').value) throw Error('两次输入的主密码不一致')
    $('access').reset()
    return send('unlock', {password})
  })
}
$('change').onsubmit = event => {
  event.preventDefault()
  run(() => {
    const old = $('old').value
    const password = $('next').value
    if (password !== $('again').value) throw Error('两次输入的新主密码不一致')
    $('change').reset()
    return update('change', {old, password}, '主密码已更新')
  })
}
$('lock').onclick = () => run(() => update('lock'))
function refresh() {
  reset()
  run(() => send('view'))
}
chrome.runtime.onMessage.addListener(message => {
  if (message.kind === 'locked') refresh()
})
refresh()
