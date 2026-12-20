// Presentation only. The gateway checks authorization for every request even
// when the application CSP prevents this script from running.
;(() => {
  if (window !== window.top || !crypto.randomUUID) return
  const page = crypto.randomUUID()
  const send = window.fetch.bind(window)
  const endpoint = new URL('/_aura/presence', location.origin)
  let dirty = false, stopped = false, hidden = document.hidden
  function lock() {
    if (stopped) return
    stopped = true
    clearInterval(timer)
    // Never collect a PIN or password on the upstream application's origin.
    // Remove sensitive content; a fresh navigation re-enters the portal.
    const root = document.createElement('html')
    root.lang = 'zh-CN'
    const title = document.createElement('title')
    title.textContent = 'Aura · 已锁定'
    const body = document.createElement('body')
    const heading = document.createElement('h2')
    heading.textContent = 'Aura · 请重新验证'
    const link = document.createElement('a')
    link.href = location.origin + location.pathname
    link.textContent = '返回 Aura 验证并打开应用'
    body.append(heading,link)
    root.append(title,body)
    document.documentElement.replaceWith(root)
  }
  async function pulse(visible, activity = false) {
    if (stopped) return
    const controller = new AbortController()
    const timeout = setTimeout(() => controller.abort(), 6500)
    try {
      const response = await send(endpoint, {
        method:'POST', credentials:'same-origin', cache:'no-store', redirect:'error',
        keepalive:!visible, signal:controller.signal, headers:{'X-Aura-Presence':'1'},
        body:new URLSearchParams({page,visible:visible?'1':'0',activity:activity?'1':'0'})
      })
      if (response.status === 401 || response.status === 403) lock()
    } catch {
      // A restrictive connect-src policy or network outage is not a lock signal.
      // Authorization is always enforced by the proxy itself.
    } finally {
      clearTimeout(timeout)
    }
  }
  function visibility() {
    if (hidden === document.hidden) return
    hidden = document.hidden
    dirty = false
    pulse(!hidden)
  }
  for (const event of ['keydown','pointerdown','wheel','touchstart','pointermove']) {
    window.addEventListener(event,e => { if (e.isTrusted && !hidden) dirty = true },
      {capture:true,passive:true})
  }
  document.addEventListener('visibilitychange',visibility)
  window.addEventListener('pagehide',() => {
    if (!hidden) {hidden=true; pulse(false)}
  })
  window.addEventListener('pageshow',visibility)
  const timer = setInterval(() => {
    if (!hidden) pulse(true, dirty)
    dirty = false
  },10000)
  if (!hidden) pulse(true)
})()
