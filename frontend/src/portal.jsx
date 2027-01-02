import './renderer.js'
import {mountRegion, emptyRegion} from './react-root.js'
import {flushSync} from './react-dom.js'
import {
  commissionPanel,
  commissionActions,
  mountCommissions,
  rememberInvite,
  readInvite,
  clearInvite,
} from './commerce-commissions.js'
import {installWidgets} from './plugin-widgets-host.js'
import {menuFold, toggleMenu, revealTab} from './menu-fold.js'
import {useSiteTheme} from './theme-runtime.js'
import {pageLinks} from './site-links.js'
import {listingCopy} from './commerce-description.js'
import {startServiceUsage} from './management-traffic.js'
import {onlinePayment} from './commerce-checkout.js'
import {selfProductSummary} from './self-product.js'
import {
  accessOptions,
  accessActions,
  emailAction,
  challenge,
  loginExtras,
  supportStart,
  leaveSupport,
  supportBanner,
  showSupport,
  loginOnce,
} from './portal-auth.js'
import {subscriptionExtensions, billingExtensions, supportExtensions} from './portal-extensions.js'
import {mountTickets, newTicket} from './tickets.js'
import {loginActions, securityActions, loadSecurity, callback} from './federation.js'
import {editProfile, showProfile} from './customer-profile.js'
import {$, icon, button, notice, input, select, details, setPageLoading} from './ui.js'
import {open, close, notify, copyFrom, back, guarded, restoreAction} from './sheet.js'
import {ui} from './state.js'
import {request} from './commerce-request.js'
import {
  money,
  when,
  withdrawals,
  tickets,
  commonActions,
  amount,
  cents,
  key,
  planDetails,
  ticketBody,
} from './commerce-view.js'
import {
  homeSections,
  billingSection,
  homeActions,
  historySearch,
  canBuy,
  ticketsEnabled,
  pending,
  sameCustomer,
} from './portal-home.js'
import './portal-home-en.js'
import ledgerSection from './portal-ledger.js'
import {available as spendable} from './meter-credit.js'
import {installI18n, t} from './i18n.js'
import accountLimits from './account-limits-portal.js'
import renewals from './renewals.js'
import telegram from './tg-portal.js'
import discord from './discord-portal.js'
import metered from './metered-portal.js'
import selfservice from './selfservice-portal.js'
import bulletins from './bulletin-portal.js'
import notices from './customer-notice.js'

installI18n()
startServiceUsage()
const root = $('#portal')
let sessions, setScreen, stateRequest
const changed = <span data-i18n="">登录状态已变更，请重新登录。</span>
const rolledBack = '订单已回退，请核对余额。'
const password = {type: 'password', minLength: '12', autoComplete: 'new-password', required: true}
let onlineDraft,
  queuedTicket,
  paneVersion = 0
let data,
  registration = false,
  create = false,
  section = 'subs',
  timer,
  session = 0,
  revision = 0

function PortalHeader({data}) {
  return (
    <header className="portal-header">
      <div className="brand">
        <img alt="" width="35" height="35" src="/assets/logo.svg" />
        HopAxis
      </div>
      <button type="button" className="btn small plain" data-language="">
        {icon('globe')}语言
      </button>
      {data && (
        <div className="actions">
          {button('refresh', '刷新', 'refresh', 'small plain')}
          {!data.support && emailAction(data.accounts[0])}
          {!data.support && button('customer-profile', '个人资料', 'people', 'small plain')}
          {!data.support && button('security', '账户安全', 'lock', 'small plain')}
          {!data.support && button('password', '改密', 'key', 'small plain')}
          {!data.support && button('logout', '退出', 'logout', 'small plain')}
        </div>
      )}
    </header>
  )
}
// Public action modules read a single, validated account snapshot. Commit
// session transitions before actions restore focus or issue another request.
function display(view) {
  if (setScreen) flushSync(() => setScreen(view))
}

function clearSession() {
  onlineDraft = null
  queuedTicket = null
  session++
  revision++
  stateRequest?.abort()
  clearTimeout(timer)
  section = 'subs'
  data = null
  close()
  $('#toast').classList.remove('visible')
  emptyRegion($('#toast'))
}

function login(msg = '', success = false, email) {
  if (ui.supportTab) return leaveSupport()
  clearSession()
  display({kind: 'login', session, msg, success, email, create, registration})
}

function PortalLogin({msg, success, email, create, registration}) {
  const caption = useSiteTheme()?.design?.login
  const form = React.useRef(null)
  React.useLayoutEffect(() => {
    const host = form.current
    // The challenge has its own asynchronous region. Only attach it to
    // this exact form, never to the next account's sign-in attempt.
    queueMicrotask(() => {
      if (host.isConnected) challenge(host)
    })
    if (email === undefined) return
    const field = email ? host.elements.password : host.elements.email
    if (msg && !success) field.setAttribute('aria-describedby', 'login-error')
    field.focus()
  }, [])
  return (
    <>
      <PortalHeader />
      <form id="portal-login" ref={form} className="biz-auth glass" onSubmit={submitLogin}>
        <h1>{create ? '创建账户' : '用户登录'}</h1>
        {caption && (
          <p className="theme-tagline" translate="no">
            {caption}
          </p>
        )}
        {input('邮箱', 'email', email || '', {
          type: 'email',
          required: true,
          autoComplete: 'username',
          autoCapitalize: 'off',
          spellCheck: 'false',
        })}
        {input(
          '密码',
          'password',
          '',
          create ? password : {type: 'password', autoComplete: 'current-password', required: true},
          create ? '12–72 字节' : '',
        )}
        {create &&
          input(
            '邀请码（可选）',
            'invite',
            readInvite(),
            {autoComplete: 'off', maxLength: '96'},
            '邀请链接在本浏览器保存 30 天，提交前可修改或清空。',
          )}
        {loginExtras(create)}
        {!create && loginActions()}
        {success && (
          <div className="notice" role="status" data-i18n="">
            {msg}
          </div>
        )}
        <div id="login-error" role="alert" className="error" hidden={!!(!msg || success)}>
          {!success && msg}
        </div>
        <button className="btn primary" type="submit">
          {create ? '注册账户' : '登录'}
        </button>
        {registration && button('switch', create ? '已有账号，返回登录' : '创建账户', '', 'plain')}
      </form>
    </>
  )
}

function rewards(data) {
  const account = data.accounts[0]
  const legacy = data.commission_mode !== 'online_cny'
  return (
    <>
      {' '}
      {commissionPanel(data)}
      <div className="between">
        <h3 data-i18n="">邀请好友</h3>
        {button('biz-copy', '复制邀请码', 'copy', 'small', account.invite)}
      </div>
      {details([
        ['邀请码', account.invite],
        ['已邀请', account.invitations],
        ...(legacy ? [['返佣比例', data.settings.affiliate_bps / 100 + '%']] : []),
        ['原有返佣可提额度', money(Math.min(spendable(account), account.available_commission))],
      ])}
      {legacy && (
        <p data-i18n="">
          好友注册时填写邀请码，按其购买套餐实际使用的余额计算奖励。开通成功后奖励进入可用余额。
        </p>
      )}
      {data.settings.withdrawal &&
        (legacy || account.available_commission > 0) &&
        button('withdraw', '申请提现', 'next', 'plain')}
      {withdrawals(data, false)}
    </>
  )
}

// Compile-time section registration. See docs/portal.md for the customer
// snapshot, update(data, host) and async mount(data, refresh, host) contracts.
const groups = [
  {
    label: '订阅管理',
    icon: 'package',
    items: [
      ...homeSections,
      ...subscriptionExtensions,
      renewals,
      {
        ...selfservice,
        id: 'selfservice',
        label: '自助转发',
        view: data => selfservice.view(data.accounts[0].id),
      },
    ],
  },
  {
    label: '账户与计费',
    icon: 'card',
    items: [
      billingSection,
      ...billingExtensions,
      ledgerSection,
      metered,
      accountLimits,
      {
        id: 'rewards',
        label: '邀请奖励',
        view: rewards,
        mount: (data, refresh) => mountCommissions(data, refresh, false),
      },
    ],
  },
  {
    label: '消息与支持',
    icon: 'bell',
    items: [
      bulletins,
      ...supportExtensions,
      {...notices, badge: data => data.customer_notices?.unread},
      {
        id: 'tickets',
        label: '工单',
        view: data => tickets(data, false),
        mount: mountCustomerDesk,
        visible: ticketsEnabled,
      },
      {...telegram, visible: d => d.apps?.bots !== false},
      {...discord, visible: d => d.apps?.bots !== false},
    ],
  },
]
async function mountCustomerDesk(current, refresh, host) {
  const pending = queuedTicket
  queuedTicket = null
  await mountTickets(current, refresh, false)
  if (pending && host.isConnected && data?.accounts?.[0]?.id === pending.account) {
    try {
      await newTicket(send, {service: pending.service, diagnosis: pending.diagnosis})
    } catch (e) {
      if (e.status === 401) throw e
      notify(e.message, true)
    }
  }
}
function openCustomerTicket(event) {
  const {service, diagnosis} = event.detail || {}
  if (!data || data.support || !ticketsEnabled(data) || !data.ticket_tools)
    return notify(t('当前未启用工单支持。'), true)
  if (
    typeof service !== 'string' ||
    typeof diagnosis !== 'string' ||
    !service.startsWith('ss-') ||
    !diagnosis ||
    diagnosis.length > 100
  )
    return
  queuedTicket = {account: data.accounts[0].id, service, diagnosis}
  close()
  show('tickets', true)
}
const modules = groups.flatMap(group => group.items)
const supportSections = new Set([
  'subs',
  'plans',
  'selfservice',
  'renewals',
  'billing',
  'account-limits',
  'metered',
  'bulletins',
  'notices',
])
const available = (item, snapshot = data) =>
  (!snapshot.support || supportSections.has(item.id)) && (!item.visible || item.visible(snapshot))
const menuState = state =>
  JSON.stringify([
    state.site_pages,
    modules.map(item => [item.visible?.(state) ?? true, item.badge?.(state) ?? 0]),
  ])
function navigation(data, section) {
  return (
    <>
      {' '}
      {groups.map(group => {
        const items = group.items.filter(item => available(item, data))
        if (!items.length) return ''
        const tabs = items.map(item => {
          const count = item.badge?.(data)
          return (
            <button
              type="button"
              key={item.id}
              data-do="tab"
              data-id={item.id ?? ''}
              aria-pressed={String(item.id === section) ?? ''}
              aria-controls="portal-content"
            >
              {item.label}
              {count > 0 && <span className="portal-count">{count}</span>}
            </button>
          )
        })
        const current = items.some(item => item.id === section) ? section : ''
        const unread = items.reduce((n, item) => n + (item.badge?.(data) || 0), 0)
        return (
          <div key={group.icon} className="portal-group" role="group" aria-label={group.label ?? ''}>
            {menuFold('portal-group-' + group.icon, group.label, group.icon, tabs, {
              current,
              portal: true,
              badge: unread || '',
            })}
          </div>
        )
      })}
      {pageLinks(data.site_pages, 'portal')}
    </>
  )
}
function present(item, preserve = false) {
  const snapshot = data
  const version = ++paneVersion
  display(previous => ({
    kind: 'account',
    session,
    snapshot,
    pane:
      preserve && previous.pane?.item === item
        ? previous.pane
        : {
            item,
            snapshot,
            key: item.mount ? version : item.id,
          },
  }))
}
function show(id, navigate = false) {
  const item = modules.find(m => m.id === id && available(m))
  if (!item) return
  const changed = section !== id
  section = id
  present(item)
  if (navigate || changed) revealTab($('#portal-nav [aria-pressed=true]'))
  if (navigate) focusContent()
}

const PortalSection = React.memo(function PortalSection({pane, menu}) {
  const {item, snapshot} = pane
  const panel = React.useRef(null)
  React.useLayoutEffect(() => {
    const box = panel.current.lastElementChild
    if (!item.update && !item.mount) return
    let live = true
    queueMicrotask(() => {
      if (!live || !box?.isConnected) return
      item.update?.(snapshot, box)
      if (item.mount) mount(item, box, snapshot)
    })
    return () => {
      live = false
    }
  }, [pane])
  return (
    <section className="biz-section" id="portal-content" ref={panel} data-section={item.id}>
      <div className="between portal-heading">
        <h1 tabIndex={-1} data-i18n="">
          {item.label}
        </h1>
        <button
          type="button"
          className="btn small plain"
          data-do="portal-menu"
          onClick={() => menu.current()}
        >
          {icon('up')}返回菜单
        </button>
      </div>
      {item.view(snapshot)}
    </section>
  )
})

function focusContent() {
  const heading = $('#portal-content h1')
  heading.focus({preventScroll: true})
  const rect = heading.getBoundingClientRect()
  if (rect.top < 0 || rect.bottom > innerHeight / 2) heading.scrollIntoView({block: 'start'})
}
// Switching sections detaches the host. Neither a late error nor a callback
// from an old sheet may refresh, clear or replace the new section.
async function mount(item, box, snapshot) {
  try {
    await item.mount(snapshot, () => box.isConnected && refresh(), box)
  } catch (e) {
    if (!box.isConnected) return
    if (e.status === 401) login(changed)
    else
      mountRegion(
        box,
        <>
          {' '}
          <p className="error" role="alert">
            {e.message}
          </p>
          <div>{button('portal-retry', '重试', 'refresh', 'small')}</div>
        </>,
      )
  }
}
function focusCurrent() {
  const tab = $('#portal-nav [aria-pressed=true]')
  if (!tab) return
  revealTab(tab)
  tab.focus({preventScroll: true})
  tab.scrollIntoView({block: 'center'})
}

function PortalNavigation({children, reveal}) {
  const theme = useSiteTheme()
  const compact = theme?.layout === 'qinglan' || theme?.layout === 'xboard'
  const [open, setOpen] = React.useState(false)
  const menu = React.useRef(null)
  const nav = React.useRef(null)
  const keyboard = React.useRef(false)
  React.useImperativeHandle(
    reveal,
    () => () => {
      if (open || !menu.current?.offsetWidth) return focusCurrent()
      keyboard.current = true
      setOpen(true)
    },
    [open],
  )
  React.useLayoutEffect(() => {
    if (!open || !menu.current?.offsetWidth) return
    if (keyboard.current) return focusCurrent()
    menu.current.focus({preventScroll: true})
    const top = nav.current.getBoundingClientRect().top
    if (top < menu.current.getBoundingClientRect().bottom - 1 || top > innerHeight - 90)
      nav.current.scrollIntoView({block: 'start'})
  }, [open])
  function escape(event) {
    if (
      !open ||
      !menu.current?.offsetWidth ||
      event.key !== 'Escape' ||
      event.defaultPrevented ||
      event.nativeEvent.isComposing ||
      $('dialog[open]')
    )
      return
    setOpen(false)
    menu.current.focus({preventScroll: true})
  }
  function closeTab(event) {
    const tab = event.target.closest('button')
    if (tab && !tab.disabled && tab.dataset.do !== 'menu-toggle') setOpen(false)
  }
  return (
    <>
      {compact && (
        <button
          type="button"
          id="theme-menu"
          aria-controls="portal-nav"
          aria-expanded={open}
          ref={menu}
          onKeyDown={escape}
          onClick={event => {
            keyboard.current = event.detail === 0
            setOpen(value => !value)
          }}
        >
          {icon('rows')}
          <span data-i18n="">用户中心菜单</span>
          {icon('down')}
        </button>
      )}
      <nav id="portal-nav" aria-label="用户中心" ref={nav} onKeyDown={escape} onClick={closeTab}>
        {children}
      </nav>
    </>
  )
}

function PortalAccount({snapshot, pane}) {
  const menu = React.useRef(null)
  const account = snapshot.accounts[0]
  const support = !!snapshot.support
  const navigationKey = menuState(snapshot)
  const tabs = React.useMemo(() => navigation(snapshot, pane.item.id), [navigationKey, pane.item.id, support])
  React.useLayoutEffect(() => {
    root.toggleAttribute('data-support', support)
    if (!support) showProfile(account.id)
    return () => root.removeAttribute('data-support')
  }, [account.id, support])
  React.useEffect(() => {
    if (snapshot.widgets_revision && !support) return installWidgets('portal')
  }, [snapshot.widgets_revision, support])
  React.useEffect(() => {
    showSupport(snapshot)
    // A foreground page stops offering a route at expiry, even when there
    // are no pending orders or announcement timers.
    let delay = pending(snapshot) ? 3000 : Infinity
    if (snapshot.bulletins?.next_in > 0) delay = Math.min(delay, snapshot.bulletins.next_in * 1000)
    const now = Date.now()
    for (const sub of snapshot.subscriptions) {
      const left = sub.expires * 1000 - now
      if (left > 0) delay = Math.min(delay, left + 10, 3600000)
    }
    if (Number.isFinite(delay)) schedule(Math.min(2147483000, delay))
    return () => clearTimeout(timer)
  }, [snapshot])
  return (
    <>
      <PortalHeader data={snapshot} />
      {supportBanner(snapshot)}
      <section className="surface glass portal-shell">
        <div className="biz-account">
          <div className="portal-identity">
            <strong data-i18n="">欢迎回来</strong>
            <small translate="no" dir="auto">
              {account.email}
            </small>
          </div>
          <div className="portal-wallet">
            <small data-i18n="">余额</small>
            <h2 id="portal-balance">{money(account.cents)}</h2>
            <div id="portal-held">
              {account.reserved_cents > 0 && (
                <small>
                  <span data-i18n="">可用余额</span> {money(spendable(account))} ·{' '}
                  <span data-i18n="">按量预留</span> {money(account.reserved_cents)}
                </small>
              )}
            </div>
          </div>
          {!support && (
            <div className="actions">
              <a className="btn primary" href="/pay" hidden={snapshot.apps?.payments === false}>
                充值
              </a>
              {button('redeem', '兑换', 'add')}
            </div>
          )}
        </div>
        {button('portal-skip', '跳到内容', 'down', 'plain')}
        <PortalNavigation reveal={menu}>{tabs}</PortalNavigation>
        <div className="portal-detail">
          <div id="portal-order" role="status">
            {pending(snapshot) && notice(<span data-i18n="">订单已受理，等待节点确认。请勿重复下单。</span>)}
          </div>
          <bulletins.Banner key={account.id} data={snapshot} />
          <PortalSection key={pane.key} pane={pane} menu={menu} />
        </div>
      </section>
    </>
  )
}

function draw(previous, quiet) {
  if (!previous) {
    if (!data.support) clearInvite()
    create = false
  }
  const item = modules.find(item => item.id === section && available(item))
  if (!item) {
    close()
    show('subs')
    return
  }
  // Do not replace a nested extension's active form on an unrelated poll.
  const unreadChanged =
    previous?.customer_notices?.unread !== data.customer_notices?.unread ||
    previous?.bulletins?.version !== data.bulletins?.version
  const needsUpdate =
    ((section === 'notices' || section === 'bulletins') && unreadChanged) ||
    (section === 'renewals' && previous && pending(previous) !== pending(data))
  present(item, !!(previous && quiet && item.mount && (ui.editing || !needsUpdate)))
}

function unavailable(error, receipt = '') {
  clearTimeout(timer)
  close()
  display({kind: 'failure', error: error.message, receipt})
}
function PortalFailure({error, receipt}) {
  return (
    <>
      <PortalHeader />
      <div className="biz-auth surface">
        <h1 data-i18n="">用户中心</h1>
        {receipt && <p data-i18n="">{receipt}</p>}
        <p className="error" role="alert">
          {error}
        </p>
        {button('retry', '重试', 'refresh', 'primary')}
      </div>
    </>
  )
}
function schedule(delay = 100) {
  clearTimeout(timer)
  if (!data || document.hidden || !$('#portal-content')) return
  timer = setTimeout(() => (ui.busy ? schedule(400) : refresh(true)), delay)
}
async function refresh(quiet = false, receipt = '') {
  const version = ++revision
  clearTimeout(timer)
  let state
  stateRequest?.abort()
  stateRequest = new AbortController()
  try {
    state = await request('/portal/state', undefined, 'GET', {signal: stateRequest.signal})
  } catch (e) {
    if (version !== revision) return
    if (e.status === 401) {
      login(data ? changed : '')
      return false
    }
    unavailable(e, receipt)
    return
  }
  if (version !== revision) return
  if (!sameCustomer(state, data)) return login(changed)
  const previous = $('#portal-content') && data
  data = state
  const focused = quiet && document.activeElement
  draw(previous, quiet)
  // A focus check or order poll can rebuild a row or the navigation. Only
  // restore a unique action, never the button now occupying the same position.
  if (
    focused &&
    !focused.isConnected &&
    focused.matches('button[data-do]') &&
    document.activeElement === document.body
  ) {
    if (!restoreAction(focused, root)) focusContent()
  }
  if (quiet && previous && pending(previous)) {
    const failed = state.orders.some(
      o => o.state === 'failed' && previous.orders.some(p => p.id === o.id && p.state === 'pending'),
    )
    if (failed) notify(t(rolledBack), true)
  }
  return true
}
async function start() {
  const version = session
  try {
    if (await supportStart()) {
      if (version === session) await refresh()
      return
    }
    const [options, security] = await Promise.all([accessOptions(), loadSecurity()])
    if (version !== session) return
    registration = options.registration
    if (location.hash.startsWith('#invite=')) {
      const code = new URLSearchParams(location.hash.slice(1)).get('invite')
      history.replaceState(null, '', '/portal')
      if (rememberInvite(code) && registration) create = true
    }
    // The federation callback can also confirm a login with no existing cookie.
    if ((await refresh()) === undefined) return
    const afterLogin = () => {
      sessions?.postMessage(null)
      return refresh()
    }
    callback(security, afterLogin, security.signup ? readInvite() : '')
    loginOnce(afterLogin)
  } catch (e) {
    if (version === session) unavailable(e)
  }
}
// A transaction and the identity in its confirmation sheet use one snapshot.
function accountSheet({body, confirm, ...options}) {
  const {id, email} = data.accounts[0]
  open({
    ...options,
    body: (
      <>
        {' '}
        {details([['账户', email]])}
        {body}
      </>
    ),
    confirm: d => confirm(d, id),
  })
}
// Ignore late failures too. An old sheet's request must never write an error
// into a new login form through the shared submit handler.
async function post(path, payload, done) {
  const version = session
  let result
  try {
    result = await request(path, payload)
  } catch (e) {
    if (version === session) throw e
    return
  }
  if (version === session) return done(result)
}
function send(payload, msg) {
  return post('/portal/action', payload, async result => {
    close()
    const purchase =
      payload.action === 'purchase' || (payload.action === 'redeem' && result?.kind === 'redeem')
    if (purchase) section = 'billing'
    if (!(await refresh(false, purchase && result.state === 'failed' ? rolledBack : msg))) return
    if (purchase) focusContent()
    const order = purchase && data.orders.find(o => o.id === result.id)
    if (purchase && (order || result).state === 'failed') notify(t(rolledBack), true)
    else notify(msg)
  })
}
function signOut(path, payload, message) {
  return post(path, payload, () => {
    sessions?.postMessage(null)
    login(message, true)
  })
}
const commerceActions = commonActions(
  () => data,
  (payload, msg) => send({...payload, account: data.accounts[0].id}, msg),
  false,
  historySearch,
)
const actions = {
  ...securityActions,
  'customer-profile': () => !data.support && editProfile(data.accounts[0].id),
  ...commissionActions,
  ...accessActions(
    () => data,
    (message, email) => {
      sessions?.postMessage(null)
      create = false
      login(message, true, email)
    },
  ),
  ...Object.assign({}, ...modules.map(item => item.actions)),
  ...commerceActions,
  ...homeActions,
  'biz-copy': (value, btn) => {
    const sub = btn.closest('.portal-subscription')
    if (sub && Number(sub.dataset.expires) * 1000 <= Date.now()) return refresh()
    return commerceActions['biz-copy'](value, btn)
  },
  close,
  back,
  copy: copyFrom,
  'hide-toast': () => $('#toast').classList.remove('visible'),
  tab: id => (id === section ? focusContent() : show(id, true)),
  'portal-jump': id => show(id, true),
  'menu-toggle': toggleMenu,
  'portal-retry': () => show(section, true),
  'portal-skip': focusContent,
  browse: () => show('plans', true),
  retry: () => (data ? refresh() : start()),
  refresh: async () => {
    if (await refresh()) notify(t('用户中心已刷新'))
  },
  switch: () => {
    create = !create
    login('', false, $('#portal-login').elements.email.value)
  },
  logout: () => signOut('/portal/logout', {}, '已退出登录'),
  password: () =>
    accountSheet({
      title: '修改密码',
      apply: '保存',
      body: (
        <>
          {' '}
          {input('原密码', 'current', '', {
            type: 'password',
            required: true,
            autoComplete: 'current-password',
          })}
          {input('新密码', 'password', '', password, '12–72 字节，修改后需要重新登录。')}
        </>
      ),
      confirm: (d, account) =>
        signOut(
          '/portal/action',
          {action: 'password', ...Object.fromEntries(d), account},
          '密码已修改，请重新登录。',
        ),
    }),
  'pay-plan': (_, btn) => onlineDraft?.(btn.form),
  buy: id => {
    const plan = data.plans.find(item => item.id === id)
    if (!canBuy(data, plan) || pending(data, id)) return refresh()
    const p = {...plan.body, selfservice: plan.selfservice}
    // Focus and order polling can update data while the confirmation stays open.
    const sub = data.subscriptions.find(s => s.account === data.accounts[0].id && s.plan === id)
    const subscriptionVersion = sub ? sub.version : data.archive_versions?.[id] || '0'
    const op = key()
    const periods = [p, ...(p.periods || [])]
    const choose = periods.length > 1 || p.max_quantity > 1
    const selection = d => {
      const period = periods.find(v => v.days === +d.get('period_days'))
      const quantity = +(d.get('quantity') ?? 1)
      return {period_days: period.days, quantity, unit_price: period.price}
    }
    const owner = data.accounts[0]
    const balance = spendable(owner)
    const allowDirect = data.direct && data.apps?.payments !== false && !data.support
    onlineDraft = allowDirect
      ? form => {
          if (!form.reportValidity()) return
          const d = new FormData(form)
          return onlinePayment(
            plan,
            {
              plan: id,
              subscription_version: subscriptionVersion,
              account: owner.id,
              ...(choose ? selection(d) : {}),
              coupon: (d.get('coupon') || '').trim(),
              request_id: op,
            },
            owner,
            form,
          )
        }
      : null
    const funding = () => (
      <>
        {' '}
        <span data-i18n="">
          {data.settings.discounts_disabled
            ? '可用余额不足，请先兑换余额或充值。'
            : '抵扣前余额不足，可使用抵扣码或先兑换余额。'}
        </span>
        {data.apps?.payments !== false && (
          <a className="btn small" href="/pay">
            充值
          </a>
        )}
      </>
    )
    accountSheet({
      title: '确认购买',
      secondary: allowDirect && button('pay-plan', '在线直付', 'card', 'small'),
      body: (
        <>
          {' '}
          <h3 translate="no">{p.name}</h3>
          <p>{planDetails(p)}</p>
          {selfProductSummary(p)}
          {listingCopy(plan.description)}
          {details([['可用余额', money(balance)], ...(sub ? [['当前到期时间', when(sub.expires)]] : [])])}
          {sub &&
            notice(
              sub.expires
                ? '从当前到期时间和现在中较晚的时间起续期，已用流量不清零。直接追加额度失效，独立计量批次保留到各自截止日。'
                : '重新购买后，入口可能改变。',
            )}
          <div id="portal-funding" role="status" hidden={!!(p.price <= balance)}>
            {notice(funding(), 'warn')}
          </div>
          {choose && (
            <>
              {' '}
              <div className="fields">
                {select(
                  '购买周期',
                  'period_days',
                  periods.map(v => [v.days, v.days + ' 天 · ' + money(v.price)]),
                  p.days,
                )}
                {p.max_quantity > 1 &&
                  input('购买数量（期）', 'quantity', 1, {
                    type: 'number',
                    min: '1',
                    max: p.max_quantity,
                    step: '1',
                    required: true,
                  })}
              </div>
              <p id="buy-subtotal" role="status"></p>
              {notice(
                <span data-i18n="">
                  多期共用一条订阅，不增加入口或流量额度。自动续费和赠送仍按默认周期执行。
                </span>,
              )}
            </>
          )}
          {!data.settings.discounts_disabled &&
            input(
              '抵扣码（可选）',
              'coupon',
              '',
              {autoComplete: 'off', spellCheck: 'false', maxLength: '96'},
              '输入后先核对实付金额，再确认扣款。',
            )}
          {notice(
            allowDirect
              ? '可在线直付，或使用余额预扣折后金额。余额购买分配失败后返还。'
              : '确认后将从账户余额预扣套餐费用，抵扣码生效时仅扣减折后金额。分配失败并回退后返还。',
          )}
        </>
      ),
      apply: '确认使用余额',
      confirm: (d, account) => {
        const coupon = (d.get('coupon') || '').trim()
        const cmd = {
          action: 'purchase',
          account,
          id,
          plan_version: p.version,
          subscription_version: subscriptionVersion,
          ...(choose ? selection(d) : {}),
          coupon,
          key: op,
        }
        const buy = () => send(cmd, '订单已提交')
        if (!coupon) return buy()
        const form = $('#sheet form')
        return post(
          '/portal/codes/discount',
          {
            plan: id,
            account,
            plan_version: p.version,
            subscription_version: subscriptionVersion,
            ...(choose ? selection(d) : {}),
            coupon,
          },
          quote => {
            if (!form.isConnected) return
            open({
              push: true,
              title: '核对抵扣金额',
              body: (
                <>
                  {' '}
                  {details([
                    ['账户', owner.email],
                    ['套餐', p.name],
                    ['原价', money(quote.subtotal)],
                    ['优惠', money(quote.discount)],
                    ['应付', money(quote.due)],
                  ])}
                  {notice('优惠次数在提交订单时复核。下发失败并回退后，退回实付余额并释放次数。')}
                </>
              ),
              apply: '确认扣款',
              confirm: buy,
            })
          },
        )
      },
    })
    if (choose) {
      const form = $('#sheet form'),
        summary = $('#buy-subtotal')
      const update = () => {
        const {period_days, quantity, unit_price} = selection(new FormData(form))
        const valid = Number.isInteger(quantity) && quantity >= 1 && quantity <= (p.max_quantity || 1)
        const total = unit_price * quantity
        const error = !valid
          ? '请填写允许的购买期数。'
          : total > 100_000_000_000
            ? '订单总价超过上限，请减少数量。'
            : ''
        form.elements.quantity?.setCustomValidity(error)
        $('#portal-funding').hidden = !!error || total <= balance
        summary.textContent =
          error ||
          period_days +
            ' 天 × ' +
            quantity +
            ' 期，共 ' +
            period_days * quantity +
            ' 天 · 抵扣前合计 ' +
            money(total)
      }
      form.addEventListener('input', update)
      update()
    }
  },
  redeem: () =>
    accountSheet({
      title: data.voucher_preview ? '兑换余额或套餐' : '兑换余额',
      body: input('兑换码', 'coupon', '', {
        required: true,
        maxLength: '96',
        autoComplete: 'off',
        autoCapitalize: 'off',
        spellCheck: 'false',
      }),
      apply: data.voucher_preview ? '核对权益' : '兑换',
      confirm: (d, account) => {
        const coupon = d.get('coupon').trim(),
          op = key()
        if (!data.voucher_preview) return send({action: 'redeem', account, coupon}, '兑换成功')
        return post('/portal/codes/preview', {account, coupon}, preview => {
          const subscription = preview.kind === 'subscription'
          accountSheet({
            title: '确认兑换',
            push: true,
            body: (
              <>
                {' '}
                {subscription
                  ? details([
                      ['套餐', preview.plan],
                      ['权益', preview.renewal ? '续费' : '新购'],
                      ['兑换天数', preview.days],
                    ])
                  : details([['到账余额', money(preview.amount)]])}
                {subscription &&
                  notice(
                    <span data-i18n="">兑换后请在订阅与订单中查看发放进度。下发回退后会恢复使用次数。</span>,
                  )}
              </>
            ),
            apply: '兑换',
            confirm: () =>
              send(
                {
                  action: 'redeem',
                  account,
                  coupon,
                  key: op,
                  subscription_version: preview.subscription_version,
                },
                subscription ? '兑换订单已提交' : '兑换成功',
              ),
          })
        })
      },
    }),
  withdraw: () => {
    const op = key()
    accountSheet({
      title: '申请返佣提现',
      body: (
        <>
          {' '}
          {amount('金额（元）')}
          {notice(<span data-i18n="">申请金额从余额扣除，管理员拒绝时退回。实际结算需联系管理员。</span>)}
        </>
      ),
      apply: '提交申请',
      confirm: (d, account) =>
        send({action: 'withdraw', account, amount: cents(d.get('amount')), key: op}, '提现申请已提交'),
    })
  },
  'biz-new-ticket': () =>
    data.ticket_tools
      ? newTicket(send)
      : accountSheet({
          title: '提交工单',
          apply: '提交',
          body: (
            <>
              {' '}
              {input('主题', 'subject', '', {required: true, maxLength: '100'})}
              {ticketBody}
              {notice(<span data-i18n="">请勿粘贴支付密钥、密码或令牌。</span>)}
            </>
          ),
          confirm: (d, account) => send({action: 'create', ...Object.fromEntries(d), account}, '工单已提交'),
        }),
}
function handleAction(e) {
  const btn = e.target.closest('button[data-do]')
  if (!btn || !Object.hasOwn(actions, btn.dataset.do)) return
  const version = session
  guarded(async () => {
    try {
      if (btn.dataset.do === 'google-signup') {
        const field = $('#portal-login [name=invite]')
        if (field && field.value !== field.defaultValue) {
          if (!field.value.trim()) clearInvite()
          else if (!rememberInvite(field.value.trim())) throw new Error(t('邀请码无效'))
        }
      }
      const work = actions[btn.dataset.do](btn.dataset.id, btn)
      if (work?.then) btn.setAttribute('aria-busy', 'true')
      await work
    } catch (error) {
      if (version === session) throw error
    } finally {
      btn.removeAttribute('aria-busy')
      if (version !== session && !data && btn.dataset.do !== 'retry') close()
    }
  })
}
function submitLogin(e) {
  e.preventDefault()
  guarded(async () => {
    const version = session
    const d = Object.fromEntries(new FormData(e.target))
    if (create) {
      try {
        await request('/portal/register', d)
      } catch (error) {
        if (version !== session) return
        if (!d.verification_id) await challenge(e.target)
        if (version === session) throw error
        return
      }
      if (version === session) {
        clearInvite()
        create = false
        login('注册成功，请登录。', true, d.email)
      }
      return
    }
    try {
      await request('/portal/login', d)
    } catch (error) {
      if (version !== session) return
      await accessOptions()
      if (version !== session) return
      login(error.message, false, d.email)
      if (error.status === 403 || d.code) $('#portal-login details').open = true
      return
    }
    if (version !== session) return
    sessions?.postMessage(null)
    await refresh()
  })
}

function Portal() {
  const [view, setView] = React.useState({kind: 'loading'})
  React.useLayoutEffect(() => {
    if (view.kind !== 'loading') setPageLoading(false)
  }, [view.kind])
  React.useLayoutEffect(() => {
    setScreen = setView
    const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('hopaxis-portal') : null
    sessions = channel
    const check = () => schedule()
    const expire = () => login(changed)
    const hide = () => {
      clearSession()
      display({kind: 'hidden'})
    }
    const restore = event => {
      if (event.persisted) location.reload()
    }
    // Never adopt another tab's identity. Remove old account data even
    // while a write or a verification step is still in progress.
    const changedElsewhere = () => {
      if (!ui.supportTab && (data || ui.busy)) expire()
    }
    channel?.addEventListener('message', changedElsewhere)
    window.addEventListener('focus', check)
    document.addEventListener('visibilitychange', check)
    document.addEventListener('click', handleAction)
    document.addEventListener('customer-ticket', openCustomerTicket)
    window.addEventListener('session-expired', expire)
    window.addEventListener('pagehide', hide)
    window.addEventListener('pageshow', restore)
    queueMicrotask(() => {
      if (setScreen === setView) guarded(start)
    })
    return () => {
      setScreen = sessions = null
      channel?.close()
      clearTimeout(timer)
      stateRequest?.abort()
      session++
      revision++
      window.removeEventListener('focus', check)
      document.removeEventListener('visibilitychange', check)
      document.removeEventListener('click', handleAction)
      document.removeEventListener('customer-ticket', openCustomerTicket)
      window.removeEventListener('session-expired', expire)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('pageshow', restore)
    }
  }, [])
  switch (view.kind) {
    case 'account':
      return <PortalAccount key={view.session} snapshot={view.snapshot} pane={view.pane} />
    case 'login':
      return <PortalLogin key={view.session} {...view} />
    case 'failure':
      return <PortalFailure error={view.error} receipt={view.receipt} />
    case 'loading':
      return (
        <p role="status" data-i18n="">
          正在连接用户中心…
        </p>
      )
    default:
      return null
  }
}

mountRegion(root, <Portal />)
