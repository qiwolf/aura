'use strict'
let job
function formFor(id) {
  if (!atLogin(job,location.href)) return
  const one = selector => {
    const nodes = [...document.querySelectorAll(selector)].filter(n=>n.getClientRects().length)
    return nodes.length === 1 ? nodes[0] : null
  }
  let user, pass, button
  if (id === 'alist') {
    user = one('input[name=username]')
    pass = one('input[type=password][name=password]')
    const matches = [...document.querySelectorAll('button[type=button]')].filter(b=>/^(login|登录|登入)$/i.test(b.textContent.trim()))
    if (matches.length !== 1) return
    button = matches[0]
  } else if (id === 'easytier') {
    if (location.hash !== '#/auth' || one('#api-host input, input#api-host')?.value !== location.origin) return
    user = one('form input#username')
    pass = one('form input[type=password]')
    button = one('form button[type=submit]')
  } else if (id === 'fnnas') {
    user = one('input#username[name=username]')
    pass = one('input#password[name=password][type=password]')
    button = one('button[type=submit]')
    if (button?.textContent.trim() !== '登录') return
  } else if (id === 'hermes') {
    user = one('form.provider-form[data-provider=basic] input[name=username]')
    pass = one('form.provider-form[data-provider=basic] input[type=password]')
    button = one('form.provider-form[data-provider=basic] button[type=submit]')
  } else if (id === 'daoliyu') {
    user = one('input[type=text][name=username]')
    pass = one('input[type=password][name=password]')
    // Agreement is a manual user decision. Never toggle the checkbox.
    if (!one('input[type=checkbox]:not([name]),input[type=checkbox][name=""]')?.checked) return
    button = one('button[type=submit]')
  } else if (id === 'smartstrm') {
    user = one('input[name=username][placeholder="用户名"]')
    pass = one('input[name=password][type=password]')
    button = one('button[type=submit]')
  } else if (id === 'musictag') {
    user = one('input[name=email]:not([type]),input[type=text][name=email]')
    pass = one('input[type=password][name=password]')
    button = [...document.querySelectorAll('button[type=submit]')].find(b=>/^(sign in|登录)$/i.test(b.textContent.trim()))
  } else if (id === 'mtphotos') {
    if (!one('input[name=rememberCheck]')) return
    user = one('input[type=text]')
    pass = one('input[type=password]')
    button = pass?.form?.querySelector('button[type=button]')
    if (!/^(sign in|登录)$/i.test(button?.textContent?.trim())) return
  } else if (id === 'emby') {
    user = one('form input.txtUserName[type=text]')
    pass = one('form input.txtPassword[type=password]')
    button = one('form button.paperSubmit[type=submit]')
  } else if (id === 'qbit') {
    user = one('input#username[name=username]')
    pass = one('input#password[type=password]')
    button = one('input#loginButton[type=submit]')
  } else if (id === 'doccheck') {
    user = one('#loginForm #loginUsername')
    pass = one('#loginForm #loginPassword[type=password]')
    button = one('#loginForm button[type=submit]')
  } else if (id === 'tokengo') {
    user = one('.account-auth-card form #account-username:not([readonly])')
    pass = one('.account-auth-card form #account-password[type=password][autocomplete=current-password]')
    button = one('.account-auth-card form button.auth-submit[type=submit]')
  }
  if (![user,pass,button].every(x=>x && x.getClientRects().length && (!x.disabled || (id==='fnnas'&&x===button)) && !x.readOnly)) return
  if (pass.form !== user.form || (pass.form && (new URL(pass.form.action).origin !== location.origin || button.form !== pass.form))) return
  if (document.querySelector('input[autocomplete=one-time-code],input[name=captcha]')) return
  if (button.hasAttribute('formaction') && new URL(button.formAction).origin!==location.origin) return
  return {user,pass,button}
}
async function tryOnce() {
  const id = job.profile
  let choseManual = false
  const end = Date.now()+85000
  while (Date.now()<end) {
    await new Promise(resolve=>setTimeout(resolve,200))
    if (id === 'emby' && !choseManual && location.hash.startsWith('#!/startup/login.html')) {
      const label = [...document.querySelectorAll('div,span')].find(n=>n.childElementCount===0 && /^(manual login|手动登录)$/i.test(n.textContent.trim()) && n.getClientRects().length)
      const control = label?.closest('[data-id], [data-type], .card')?.querySelector('button')
      if (!control) continue
      if (!atLogin(job,location.href)) return
      choseManual = true
      control.click()
      continue
    }
    const form = formFor(id)
    if (!form) continue
    if (form.user.value || form.pass.value) return
    const pair = await chrome.runtime.sendMessage({kind:'claim',page:location.href})
    if (!pair || !pair.username || !pair.password) return
    const current = formFor(id)
    if (!current || current.user !== form.user || current.pass !== form.pass || current.user.value || current.pass.value) return
    for (const [element,value] of [[current.user,pair.username],[current.pass,pair.password]]) {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(element,value)
      element.dispatchEvent(new Event('input',{bubbles:true}))
    }
    await new Promise(resolve=>setTimeout(resolve,50))
    const ready = formFor(id)
    if (pair.submit && ready && !ready.button.disabled && ready.button === form.button && ready.user === form.user && ready.pass === form.pass &&
        ready.user.value === pair.username && ready.pass.value === pair.password) ready.button.click()
    return
  }
}
chrome.runtime.onMessage.addListener((message,sender,reply)=>{
  if(message.kind!=='start'||job)return
  reply(true)
  job=message
  if(atLogin(job,location.href))tryOnce().catch(()=>{})
})
