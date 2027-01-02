import {mountRegion, prepareRenderer, emptyRegion} from './react-root.js'
import {$, $$, button, icon, setPageLoading} from './ui.js'
import {ui, request, loadState, activeJob} from './state.js'
import {close, notify, guarded, report} from './sheet.js'
import {installI18n, setTheme} from './console-preferences.js'

const shell = $('#shell')
const appearance = installI18n({ui})
let epoch = 0
let pollTimer
let panel, loading

function login(message = '') {
  setPageLoading(false)
  panel?.syncStaff(null)
  close()
  document.documentElement.classList.remove('staff-mode')
  epoch++
  clearTimeout(pollTimer)
  if (panel) panel.dismissResult()
  else
    try {
      sessionStorage.removeItem('hopaxis-current-job')
    } catch {}
  $('#toast').classList.remove('visible')
  Object.assign(ui, {
    state: null,
    setup: false,
    requiresSetup: false,
    earth: null,
    routePager: null,
    page: 'routes',
    current: '',
    resource: 'nodes',
    search: '',
    routeFilter: 'all',
    routeView: 'map',
    mapAccess: false,
    sort: 'name',
    descending: false,
    activity: 'nodes',
    traffic: 'host',
    period: 'month',
    nodeFilter: '',
    serviceFilter: '',
    mobileDetail: false,
  })
  document.title = '登录 HopAxis'
  const template = document.getElementById('admin-sign-in')
  if (template && !panel) {
    // Keep the initial password form usable without downloading the DOM
    // renderer. No HTML from the server or a user is interpolated here.
    const cold = template.content.cloneNode(true)
    cold.querySelector('[data-login-host]').textContent = location.host
    if (ui.portal === false) cold.querySelector('.portal-login').remove()
    const error = cold.querySelector('#login-error')
    error.hidden = !message
    error.textContent = message
    emptyRegion(shell)
    shell.append(cold)
  } else {
    const {AdminLogin} = panel
    mountRegion(
      shell,
      <AdminLogin
        message={message}
        host={location.host}
        portal={ui.portal !== false}
        dark={document.documentElement.dataset.dark === 'true'}
      />,
    )
  }
  const field = $('#password')
  // The browser cannot focus a form hidden during the first theme load.
  appearance.then(() => {
    if (field.isConnected) field.focus({preventScroll: true})
  })
}
window.addEventListener('session-expired', () => login('会话已过期，请重新登录。'))
document.addEventListener('submit', event => {
  if (event.target.id !== 'login') return
  event.preventDefault()
  guarded(async () => {
    const turn = epoch
    try {
      const otp = $('#admin-otp')
      const credentials = {username: $('#admin-name').value.trim(), password: $('#password').value}
      if (!otp.hidden) credentials.otp = otp.value.trim()
      await request('/login', credentials)
      if (turn !== epoch) return
      $('#password').value = ''
      otp.value = ''
    } catch (error) {
      if (turn !== epoch) return
      report(error)
      const otp = $('#admin-otp')
      if (error.status === 428 || !otp.hidden) {
        $('label[for=admin-otp]').hidden = false
        otp.hidden = false
        otp.required = true
        otp.value = ''
        otp.focus()
      } else $('#password').select()
      return
    }
    setPageLoading(true)
    try {
      await refresh()
    } finally {
      if (!ui.setup) setPageLoading(false)
    }
  })
})

// Moving the inert links in place preserves the cascade. Wait for all sheets,
// including staff restrictions, before mounting any application content.
function loadConsole() {
  const pending = [import('./console.js'), prepareRenderer()]
  for (const template of $$('template[data-console]')) {
    for (const link of $$('link', template.content)) {
      pending.push(
        new Promise((resolve, reject) => {
          link.onload = resolve
          link.onerror = reject
        }),
      )
    }
    template.replaceWith(template.content)
  }
  return Promise.all(pending)
}
async function loadError() {
  setPageLoading(false)
  try {
    await prepareRenderer()
  } catch {
    const text = document.createElement('p')
    text.setAttribute('role', 'alert')
    text.textContent = '控制台资源加载失败，请重新加载页面。'
    shell.replaceChildren(text)
    return
  }
  // An ES module fetch failure can be cached for the life of the document.
  // Offer a clean reload or sign out without asking for credentials again.
  mountRegion(
    shell,
    <main className="startup">
      <p role="alert" data-i18n="">
        控制台资源加载失败，请重新加载页面。
      </p>
      <div>
        {button('reload', '重新加载', 'refresh', 'primary')} {button('logout', '退出登录')}
      </div>
    </main>,
  )
  const reload = $('[data-do=reload]')
  appearance.then(() => reload.isConnected && reload.focus())
}

function schedule() {
  clearTimeout(pollTimer)
  if (!ui.state || ui.setup) return
  pollTimer = setTimeout(
    async () => {
      if (!canRefresh()) return schedule()
      try {
        await refresh(true)
      } catch (error) {
        if (error.status === 401) return login('会话已过期，请重新登录。')
        // refresh() preserves the previous state and displays the sync warning.
      }
      schedule()
    },
    activeJob() ? 1500 : 12000,
  )
}
function canRefresh() {
  return (
    !ui.setup &&
    !document.hidden &&
    !ui.busy &&
    !ui.editing &&
    !document.activeElement?.matches('input:not(#search),textarea,select') &&
    !window.getSelection()?.toString()
  )
}
async function refresh(background = false) {
  const turn = ++epoch
  let data
  try {
    data = await loadState(background)
  } catch (error) {
    if (turn !== epoch) return
    if (ui.state && error.status !== 401) {
      panel.unavailable()
      schedule()
    }
    throw error
  }
  if (turn !== epoch || (background && !canRefresh())) return
  if (!panel) {
    loading ??= loadConsole()
    try {
      const [loaded] = await loading
      if (turn !== epoch) return
      panel = loaded
    } catch {
      if (turn === epoch) loadError()
      return
    }
  }
  panel.update(data, background)
  if (!background && !ui.setup) setPageLoading(false)
  schedule()
}
ui.refresh = refresh

const actions = {
  reload: () => location.reload(),
  'toggle-password': async (_, el) => {
    await prepareRenderer()
    if (!el.isConnected) return
    const field = $('#password')
    const hidden = field.type === 'password'
    field.type = hidden ? 'text' : 'password'
    mountRegion(el, icon(hidden ? 'hide' : 'eye'))
    el.title = hidden ? '隐藏密码' : '显示密码'
    el.setAttribute('aria-label', el.title)
    field.focus()
  },
  theme: id => {
    setTheme(id)
    if (ui.state) panel.render(true)
    else $('.login-theme [data-do="theme"]')?.focus()
  },
  logout: async () => {
    await request('/logout', {})
    login()
  },
  refresh: async () => {
    await refresh()
    notify('状态已刷新')
  },
  // Pass the actual trigger. WebKit does not always focus a clicked button.
  period: (id, el) => {
    ui.period = id
    panel.render(true, el)
  },
  scope: (id, el) => {
    ui.traffic = id
    panel.render(true, el)
  },
}
document.addEventListener('click', event => {
  const el = event.target.closest('button[data-do]')
  if (!el || el.disabled) return
  const action = actions[el.dataset.do] || (ui.state && panel.actions[el.dataset.do])
  if (action) guarded(() => action(el.dataset.id, el))
})
document.addEventListener('change', event => {
  const el = event.target
  if (ui.state && el.matches('select[data-filter]')) {
    ui[el.dataset.filter] = el.value
    panel.render(true, el)
  }
})
document.addEventListener('visibilitychange', () => {
  if (ui.state && canRefresh() && Date.now() - ui.updated > 12000)
    refresh(true).catch(error => {
      if (error.status === 401) login('会话已过期，请重新登录。')
    })
})
window.addEventListener('pageshow', event => {
  if (event.persisted) location.reload()
})
refresh().catch(error => login(error.status === 401 ? '' : error.message))
