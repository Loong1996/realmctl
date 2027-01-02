import './renderer.js'
export {AdminLogin} from './admin-login.js'
export {dismissResult} from './feedback.js'
import {renderRegion} from './react-root.js'
import {showRouteHealth} from './route-health.js'
import {revealInRail} from './navigation-rail.js'
import {toggleMenu} from './menu-fold.js'
import {PanelSetup, panelWelcome} from './panel-setup.js'
import {configureJoinAddress} from './join-address.js'
import {budgetDetails} from './shared-budget.js'
import {$, $$, button, stamp, status} from './ui.js'
import {ui, request, labels, find} from './state.js'
import {
  open,
  close,
  back,
  copy,
  copyField,
  copyFrom,
  notify,
  guarded,
  report,
  restoreAction,
} from './sheet.js'
import {themeTool} from './console-preferences.js'
import './i18n.js'
import {
  navigation,
  showSection,
  rememberPage,
  pageHash,
  morePage,
  filterFeatures,
  canOpen,
  currentPage,
  customizeFavorites,
} from './navigation.js'
import {JobFeedback, syncResult, dismissResult, leaveSection} from './feedback.js'
import {routesPage, watchMaps, filterServices} from './routes.js'
import {resourcesPage, inspect, enroll, revoke} from './resources.js'
import {trafficPage, focusDay} from './traffic.js'
import {
  activityPage,
  settingsPage,
  jobDetails,
  newKey,
  deleteKey,
  cancelJob,
  downloadBackup,
  protectedBackup,
} from './admin.js'
import {edit, remove, toggle, rollback} from './changes.js'
import {editPath, updateEditor} from './editor.js'
import {modules, moduleById} from './modules.js'
import {installStaffScope} from './staff-scope.js'
import {adminFactorActions} from './admin-factor.js'
import {openBatch} from './batch.js'
import {openManagementRelay} from './management-relays.js'

const shell = $('#shell')
export const syncStaff = installStaffScope(ui)
let failed = false
const pages = {
  more: ['更多', 'more', morePage],
  ...Object.fromEntries(modules.map(m => [m.id, [m.label, m.icon, m.view]])),
  routes: ['线路', 'routes', routesPage],
  resources: ['资源', 'stack', resourcesPage],
  traffic: ['流量', 'flow', trafficPage],
  activity: ['诊断', 'pulse', activityPage],
  settings: ['设置', 'settings', settingsPage],
}

export function unavailable() {
  failed = true
  if (ui.state) render(true, document.activeElement, true)
}
export function update(data, background = false) {
  if (syncStaff(data)) return
  const first = !ui.state
  const previous = ui.state,
    page = currentPage()
  ui.state = data
  if (first) {
    const requested = new URLSearchParams(location.search).get('setup') === '1'
    ui.setup = !data.staff && ui.hasPanelSetup && (requested || ui.requiresSetup)
  }
  if (ui.setup) return render()
  if (first) showSection(location.hash.slice(1))
  if (!canOpen(currentPage())) showSection('more')
  if (ui.nodeFilter && !find('nodes', ui.nodeFilter)) ui.nodeFilter = ''
  if (ui.serviceFilter && !find('services', ui.serviceFilter)) ui.serviceFilter = ''
  failed = false
  ui.updated = Date.now()
  syncResult()
  const live =
    background &&
    !first &&
    page === currentPage() &&
    previous.fingerprint === data.fingerprint &&
    previous.revision === data.revision &&
    previous.version === data.version &&
    ['disabled_pages', 'hidden_pages', 'staff'].every(
      key => JSON.stringify(previous[key]) === JSON.stringify(data[key]),
    )
  render(true, document.activeElement, live)
  if (first && !data.staff && ui.hasPanelSetup) panelWelcome()
}

let viewID = 0,
  updateID = 0

function ConsoleNav({failed}) {
  return navigation(themeTool(), failed)
}

// Navigation and the shell keep their identity during background updates.
// The page only gets a new key when navigation or a full refresh requires
// a new draft. Do not let a delayed loader act on a different page.
function Console({page, data, offline, viewID, live, update}) {
  const {version, revision, nodes} = data
  const online = nodes.filter(n => n.online).length
  const [label, , Page] = pages[page]
  React.useLayoutEffect(() => {
    document.title = ($('main h1')?.textContent || label) + ' · HopAxis'
    watchMaps()
  }, [label, update])
  React.useEffect(() => {
    const section = moduleById.get(page)
    if (!section?.mount || (live && offline)) return
    const cycle = new AbortController()
    const current = () => !cycle.signal.aborted && !!ui.state && ui.page === page
    Promise.resolve()
      .then(() => {
        if (!current()) return
        if (live && section.poll) return section.poll()
        return section.mount()
      })
      .catch(error => {
        if (!current()) return
        if (error.status === 401) window.dispatchEvent(new Event('session-expired'))
        else report(error)
      })
    return () => cycle.abort()
  }, [page, update, live, offline])
  return (
    <div className="console">
      <ConsoleNav failed={offline} />
      <div className="content">
        <aside id="unavailable" role="alert" hidden={!offline}>
          无法同步控制器，正在显示上次获取的数据。{button('refresh', '重试', 'refresh', 'small plain')}
        </aside>
        <JobFeedback />
        <main key={page === 'features' ? page : viewID} tabIndex="-1">
          <Page />
        </main>
        <footer>
          <div>
            {nodes.length
              ? status(online + ' / ' + nodes.length + ' 个节点在线', online === nodes.length ? 'ok' : 'warn')
              : status('控制器已连接', 'ok')}
            <span>
              {version}
              {'　配置版本 '}
              {revision}
            </span>
          </div>
          <button
            type="button"
            className="sync-time"
            data-do="refresh"
            aria-label="刷新状态"
            title={stamp(ui.updated) ?? ''}
          >
            <time>
              {'更新于 '}
              {new Date(ui.updated).toLocaleTimeString('zh-CN', {hour12: false})}
            </time>
          </button>
        </footer>
      </div>
    </div>
  )
}

export function render(keep = false, active = document.activeElement, live = false) {
  if (!ui.state) return
  if (ui.setup) return renderRegion(shell, <PanelSetup />)
  const openSections = keep && !live ? $$('main details').map(d => d.open) : []
  const priorRail = $('.nav-scroll')
  const previousPosition = priorRail && [priorRail.scrollLeft, priorRail.scrollTop]
  const featureQuery = keep ? $('#feature-search')?.value : ''
  const scroll =
    keep && !live
      ? $$('.service-list,.map-scroll,.table-scroll').map(el => [el.scrollLeft, el.scrollTop])
      : []
  const search = keep &&
    ['search', 'feature-search'].includes(active?.id) && [active.selectionStart, active.selectionEnd]
  if (!live) viewID++
  renderRegion(
    shell,
    <Console
      page={ui.page}
      data={ui.state}
      offline={failed}
      viewID={viewID}
      live={live}
      update={++updateID}
    />,
  )
  $$('main details').forEach((d, i) => {
    if (openSections[i]) d.open = true
  })
  const rail = $('.nav-scroll')
  if (previousPosition) rail.scrollTo(...previousPosition)
  if (!keep || !previousPosition) revealInRail(rail, $('[aria-current=page]', rail))
  if (featureQuery && $('#feature-search')) {
    $('#feature-search').value = featureQuery
    filterFeatures(featureQuery)
  }
  $$('.service-list,.map-scroll,.table-scroll').forEach((el, i) => {
    if (scroll[i]) el.scrollTo(...scroll[i])
  })
  if (search && $('#' + active.id)) {
    const field = $('#' + active.id)
    field.focus({preventScroll: true})
    field.setSelectionRange(...search)
  } else if (keep && active?.dataset.filter && !ui.editing) {
    $$('select[data-filter]')
      .find(el => el.dataset.filter === active.dataset.filter)
      ?.focus({preventScroll: true})
  } else if (keep && !ui.editing && !active?.isConnected) restoreAction(active, shell)
  document.documentElement.classList.toggle('staff-mode', !!ui.state.staff)
  if (ui.state.staff) {
    for (const el of $$('main button[data-do=activity],main button[data-do=page]')) {
      const id = el.dataset.id === 'nodes' ? 'activity' : el.dataset.id
      if (!canOpen(id)) el.hidden = true
    }
  }
}
function changePage(page, persist = true) {
  if (!ui.state || ui.setup) return
  close()
  $('#toast').classList.remove('visible')
  leaveSection()
  showSection(page)
  if (persist) rememberPage()
  render()
  window.scrollTo(0, 0)
  $('main').focus({preventScroll: true})
}
window.addEventListener('popstate', () => {
  if (ui.setup || location.hash === pageHash()) return
  if (ui.editing) {
    rememberPage(true)
    return
  }
  changePage(location.hash.slice(1), false)
})

ui.redraw = () => render(true)
ui.navigate = changePage

export const actions = {
  'shared-budget': budgetDetails,
  'node-relays': id => openManagementRelay(id),
  ...adminFactorActions,
  ...Object.assign({}, ...modules.map(m => m.actions)),
  batch: openBatch,
  'backup-encrypted': protectedBackup,
  'menu-toggle': toggleMenu,
  favorites: (_, trigger) =>
    customizeFavorites(trigger, menu => {
      if (!ui.state || ui.state.staff) return
      ui.state.menu = menu
      render(true, document.activeElement, true)
    }),
  page: id => changePage(id),
  'back-to-list': () => {
    ui.mobileDetail = false
    render(true)
    window.scrollTo(0, 0)
  },
  'select-service': id => {
    leaveSection()
    ui.current = id
    ui.mobileDetail = true
    ui.routeView = 'map'
    render(true)
    window.scrollTo(0, 0)
    $('.service-head h2')?.focus({preventScroll: true})
  },
  'route-health': id => showRouteHealth(id),
  'map-access': () => {
    if (!ui.state.staff) {
      ui.mapAccess = !ui.mapAccess
      render(true)
    }
  },
  'route-view': id => {
    ui.routeView = id
    ui.mobileDetail = false
    render(true)
  },
  'route-sort': id => {
    ui.descending = ui.sort === id ? !ui.descending : id === 'usage'
    ui.sort = id
    render(true)
  },
  'route-filter': id => {
    ui.routeFilter = id
    ui.mobileDetail = false
    render(true)
  },
  'clear-search': () => {
    ui.search = ''
    ui.routeFilter = 'all'
    render()
    $('#search')?.focus()
  },
  'service-usage': id => {
    ui.nodeFilter = ''
    ui.traffic = 'entry'
    ui.serviceFilter = id
    ui.period = 'month'
    changePage('traffic')
  },
  'select-resource': id => changePage(id === 'nodes' ? 'resources' : id),
  'view-jobs': () => changePage('jobs'),
  'view-nodes': () => changePage('resources'),
  'view-templates': () => changePage('templates'),
  'use-template': id => edit('services', '', false, id),
  'show-line': id => {
    ui.current = id
    ui.routeFilter = 'all'
    ui.search = ''
    ui.routeView = 'map'
    changePage('routes')
    if (matchMedia('(max-width:800px)').matches) {
      ui.mobileDetail = true
      render(true)
    }
  },
  'job-details': jobDetails,
  'dismiss-result': dismissResult,
  'hide-toast': () => $('#toast').classList.remove('visible'),
  day: (_, el) => focusDay(el),
  activity: id => changePage(id === 'nodes' ? 'activity' : id),
  back,
  close,
  copy: copyFrom,
  'copy-address': async address => {
    const success = await copy(address)
    if (success) notify('已复制入口地址')
    else open({title: '复制入口地址', body: copyField('copy-endpoint', '入口地址', address)})
  },
  'show-address': id => open({title: '落地服务', body: copyField('copy-endpoint', '落地地址', id)}),
  enroll,
  revoke: id => revoke(id, ui.refresh),
  toggle,
  rollback,
  duplicate: id => edit('services', id, true),
  'view-audit': async () => {
    const events = await request('/audit')
    const names = {
      commit: '提交版本',
      apply: '应用变更',
      cancel: '取消作业',
      login: '登录',
      revoke: '撤销身份',
      enroll_token: '签发凭据',
      enrolled: '节点接入',
      renew: '续期',
      rolled_back: '已回退',
      create_key: '创建密钥',
      revoke_key: '撤销密钥',
      backup: '备份',
    }
    open({
      title: '最近的管理操作',
      wide: true,
      body: events?.length
        ? events.map((e, index) => (
            <div key={index} className="record">
              <div className="between">
                <strong>{Object.hasOwn(names, e.action) ? names[e.action] : e.action}</strong>
                <small>{stamp(e.at)}</small>
              </div>
              <p>
                {e.actor}
                {'　'}
                {e.object}
              </p>
            </div>
          ))
        : '暂无记录',
    })
  },
  'join-address': configureJoinAddress,
  'new-key': newKey,
  'delete-key': deleteKey,
  'cancel-job': cancelJob,
}
for (const kind in labels) {
  actions['new-' + kind] = () => edit(kind)
  actions['edit-' + kind] = id => edit(kind, id)
  actions['delete-' + kind] = id => remove(kind, id)
  actions['inspect-' + kind] = id => inspect(kind, id)
}
for (const key of ['add-path', 'remove-path', 'add-hop', 'remove-hop']) {
  actions[key] = (_, el) => editPath(key, el)
}

document.addEventListener('click', event => {
  const backup = event.target.closest('a[data-backup]')
  if (backup && ui.state) {
    event.preventDefault()
    guarded(() => downloadBackup(backup))
  }
})
matchMedia('(max-width: 800px)').addEventListener('change', () => {
  if (ui.page === 'routes' && ui.state) render(true)
})
document.addEventListener('keydown', event => {
  if (event.isComposing || ui.busy || ui.editing || !ui.state || ui.setup || $('dialog[open]')) return
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    if (ui.page !== 'more') changePage('more')
    $('#feature-search')?.select()
  } else if (
    ui.page === 'more' &&
    (event.target.id === 'feature-search' || event.target.closest?.('.feature-groups .module-link'))
  ) {
    const field = $('#feature-search')
    if (!field || event.metaKey || event.ctrlKey || event.altKey) return
    if (event.key === 'Escape') {
      event.preventDefault()
      field.value = ''
      filterFeatures('')
      field.focus()
    } else if (event.key === 'Enter' && event.target === field) {
      event.preventDefault()
      $$('.feature-groups .module-link:not([hidden])')
        .find(el => el.offsetWidth)
        ?.click()
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      const items = $$('.feature-groups .module-link:not([hidden])').filter(el => el.offsetWidth)
      if (!items.length) return
      event.preventDefault()
      const i = event.target === field ? -1 : items.indexOf(event.target)
      const next = event.key === 'ArrowDown' ? items[i + 1] : i < 0 ? items.at(-1) : items[i - 1]
      const target = next || field
      target.focus()
    }
  }
})
document.addEventListener('input', event => {
  if (event.target.id === 'feature-search') filterFeatures(event.target.value)
  if (event.target.id === 'search') {
    ui.search = event.target.value
    filterServices()
  }
})
document.addEventListener('change', event => {
  const el = event.target
  if (el.matches('select') && el.closest('.sheet-form')) updateEditor(el.form)
})
document.addEventListener('pointerover', event => focusDay(event.target))
document.addEventListener('focusin', event => focusDay(event.target))
