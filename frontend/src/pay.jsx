import './renderer.js'
import {mountRegion} from './react-root.js'
import {createPortal, flushSync} from './react-dom.js'
import {$, makeID, input, notice, setPageLoading} from './ui.js'
import {request} from './commerce-request.js'
import {
  yuan,
  titleFor,
  parseCents,
  orderRows,
  networkWarning,
  paidAmount,
  priceSummary,
  paymentScenes,
} from './pay-common.js'
import {installI18n, t} from './i18n.js'

installI18n()
const content = $('#pay-body')
const message = $('#pay-message')
message.replaceChildren()
// A return URL selects an order. It is never evidence of payment.
const redirect = new URLSearchParams(location.search).get('order')
const initialOrder = /^HA[0-9a-f]{28}$/.test(redirect) ? redirect : ''
history.replaceState(null, '', location.pathname)

const checking = '正在核对订单…'
const signIn = '请返回用户中心登录后再充值。'
function settlement(order) {
  if (order?.delivery === 'imported_review' || order?.status === 'historical')
    return '此笔历史订单待原商户核实，请联系管理员。'
  if (order?.delivery === 'manual') return '已核实收款，发放待人工核对。请保留订单号。'
  if (order?.status === 'paid' && order.subscription)
    return order.delivery === 'completed' ? '套餐已发放，请返回用户中心查看。' : '已核实收款，正在发放权益。'
  if (order?.status === 'paid') return '渠道已确认，余额已入账。'
  if (order?.status === 'pending') return '订单待确认。已付款请等待渠道核验，勿重复支付。'
  if (order?.status === 'sandbox') return '已完成测试，余额未变动。'
  if (order?.status === 'error') return '创建订单失败，请核对渠道配置。'
  return ''
}
function channelHint(channel) {
  if (channel.inline) return '站内收银。请按订单显示的网络、收款地址和精确 USDT 数量支付。'
  if (channel.network) return networkWarning
  return channel.live ? '正式渠道。确认金额后再前往收银台。' : '测试渠道。即使支付成功也不会增加余额。'
}

// A quote belongs to the exact selection and to this form instance. A
// foreground check keeps the typed amount but always discards the quote.
function Recharge({snapshot, session, run, inform}) {
  const {channels, min_cents, max_cents, account} = snapshot
  const [draft, setDraft] = React.useState(() => {
    const saved = session.draft
    return saved && channels.some(c => c.kind === saved.provider)
      ? saved
      : {provider: channels[0].kind, value: '', scene: ''}
  })
  const [review, setReview] = React.useState(null)
  const channel = channels.find(c => c.kind === draft.provider)
  const scenes = paymentScenes(channel)
  const scene = scenes.some(([k]) => k === draft.scene) ? draft.scene : scenes[0]?.[0]
  function change(next) {
    if (account) session.draft = next
    session.intent = null
    setDraft(next)
    setReview(null)
  }
  function submit(event) {
    event.preventDefault()
    const form = event.currentTarget
    if (!account || !form.isConnected || session.task || session.retired || document.hidden) return
    let cents
    try {
      cents = parseCents(draft.value)
    } catch (error) {
      return inform(error.message, true)
    }
    if (cents < min_cents || cents > max_cents) return inform('请按显示的单笔范围填写金额。', true)
    if (channel.network && cents < 2) return inform('USDT 渠道的充值金额必须大于 0.01 元', true)
    const provider = draft.provider
    const fingerprint = JSON.stringify([account, provider, cents, scene])
    if (session.intent?.fingerprint !== fingerprint) session.intent = {fingerprint, id: makeID('pay')}
    const intent = session.intent
    const order = {provider, cents, request_id: intent.id, account}
    if (scene) order.scene = scene
    run(async (send, signal) => {
      if (scene && (!review || review.id !== intent.id)) {
        const preview = await send('/pay/preview', order)
        if (signal.aborted || !form.isConnected || session.intent !== intent) return
        setReview({...preview, id: intent.id})
        return {review: true}
      }
      if (scene) order.quote = review.quote
      try {
        const created = await send('/pay', order)
        return {chosen: created.id, created: true}
      } catch (error) {
        if (error.status === 409 && !signal.aborted && form.isConnected) {
          session.intent = null
          setReview(null)
        }
        throw error
      }
    })
  }
  return (
    <form id="pay-form" onSubmit={submit}>
      <label className="field">
        <span>支付方式</span>
        <select
          name="provider"
          value={draft.provider}
          onChange={e => change({...draft, provider: e.target.value, scene: ''})}
        >
          {channels.map(c => (
            <option key={c.kind} value={c.kind} data-i18n="">
              {titleFor(c)}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        <span>充值金额（人民币）</span>
        <input
          name="value"
          required
          inputMode="decimal"
          autoComplete="off"
          maxLength={10}
          placeholder="0.00"
          value={draft.value}
          onChange={e => change({...draft, value: e.target.value})}
        />
        <small>{'每笔 ¥' + yuan(min_cents) + ' – ¥' + yuan(max_cents)}</small>
      </label>
      <div id="pay-scene">
        {scenes.length > 0 && (
          <label className="field">
            <span>支付场景</span>
            <select name="scene" value={scene} onChange={e => change({...draft, scene: e.target.value})}>
              {scenes.map(([key, text]) => (
                <option key={key} value={key} data-i18n="">
                  {text}
                </option>
              ))}
            </select>
          </label>
        )}
      </div>
      <small id="mode-hint">{channelHint(channel)}</small>
      <div id="pay-review" aria-live="polite">
        {review && (
          <>
            {priceSummary(review.price)}
            <small data-i18n="">
              {'本地付款时限 ' + (review.payment_minutes || 30) + ' 分钟，入口可能提前失效。'}
            </small>
          </>
        )}
      </div>
      <button type="submit" className="btn primary" disabled={!account}>
        {review ? '确认创建付款单' : scene ? '核对金额' : '创建待支付订单'}
      </button>
    </form>
  )
}

function expired(order) {
  return (order?.expires > 0 || order?.usdt) && !(order.expires * 1000 > Date.now())
}
function Payments({snapshot, chosen, exact, run, lookup, session}) {
  const {orders, account} = snapshot
  const [copied, setCopied] = React.useState(null)
  const [now, setNow] = React.useState(Date.now)
  // Only a local display deadline. Settlement and cancellation remain on the server.
  React.useEffect(() => {
    let next = Infinity
    for (const row of orders) {
      const until = row.expires * 1000
      if (row.status === 'pending' && until > now) next = Math.min(until, next)
    }
    if (!Number.isFinite(next)) return
    const timer = setTimeout(() => setNow(Date.now()), Math.min(Math.max(1, next - Date.now()), 2147483647))
    return () => clearTimeout(timer)
  }, [orders, now])
  React.useLayoutEffect(() => {
    if (chosen) document.getElementById('order-' + chosen)?.scrollIntoView({block: 'nearest'})
  }, [chosen, orders])

  async function act(event) {
    const target = event.target.closest('button,a,summary')
    if (!target || !target.isConnected || session.task || session.retired || document.hidden) {
      if (target) event.preventDefault()
      return
    }
    const item = target.closest('.pay-row')
    const row = orders.find(o => 'order-' + o.id === item?.id)
    if (!row) return
    if (target.matches('a,summary,[data-confirm],[data-copy-quote]') && expired(row)) {
      event.preventDefault()
      setNow(Date.now())
      return
    }
    if (target.hasAttribute('data-copy-quote')) {
      if (!row.address || row.status !== 'pending' || !(row.expires * 1000 > Date.now())) return
      const address = target.dataset.copyQuote === 'address'
      let text
      try {
        await navigator.clipboard.writeText(address ? row.address : row.usdt)
        text = address ? '已复制地址，请核对粘贴结果。' : '已复制精确数量。'
      } catch {
        text = '无法访问剪贴板，请手动复制并核对。'
      }
      if (target.isConnected && !expired(row)) setCopied({id: row.id, text})
      return
    }
    const path = '/pay/orders/' + encodeURIComponent(row.id)
    if (target.hasAttribute('data-inquire')) {
      return run(async send => {
        await send(path + '/check', {account})
        return {chosen: row.id}
      })
    }
    if (target.hasAttribute('data-cancel')) {
      if (
        row.status !== 'pending' ||
        !window.confirm(
          t('仅在尚未付款时取消。这会释放本地预占，不会关闭支付平台订单或发起退款。若已付款，请先查单。'),
        ) ||
        !target.isConnected
      )
        return
      return run(send =>
        send(path + '/cancel', {account, revision: row.revision, confirm: true}).then(() => null),
      )
    }
    if (!target.hasAttribute('data-confirm')) return
    if (
      !window.confirm(
        t('确认从已授权的 PayPal 订单扣款') +
          ' ' +
          (row.price ? paidAmount(row.price) : '¥' + yuan(row.cents)) +
          '?',
      )
    )
      return
    if (!target.isConnected || expired(row)) return setNow(Date.now())
    run(async send => {
      await send(path + '/confirm', {})
      return {chosen: row.id}
    })
  }

  return (
    <section className="surface block">
      <div className="between">
        <h2 data-i18n="">最近收款与发放</h2>
        <button type="button" className="btn small" id="pay-refresh" data-i18n="" onClick={() => run()}>
          刷新订单
        </button>
      </div>
      {account && (
        <details className="fold" open={exact}>
          <summary data-i18n="">按单号查找</summary>
          <form
            id="pay-lookup"
            className="pay-history"
            autoComplete="off"
            onSubmit={e => {
              e.preventDefault()
              lookup(e.currentTarget.elements.lookup.value.trim())
            }}
          >
            {input('支付订单号', 'lookup', exact ? chosen : '', {
              required: true,
              minLength: 12,
              maxLength: 96,
              pattern: '[A-Za-z0-9_\\-]{12,96}',
              spellCheck: false,
            })}
            <button type="submit" className="btn small" data-i18n="">
              查找支付单
            </button>
            {exact && (
              <button
                type="button"
                id="pay-latest"
                className="btn small"
                data-i18n=""
                onClick={() => lookup('')}
              >
                最新订单
              </button>
            )}
          </form>
        </details>
      )}
      <div onClick={act}>
        {exact && !orders.length
          ? notice(<span data-i18n="">未找到可查看的支付单。</span>)
          : orderRows(orders, false, {chosen, now, copied})}
      </div>
    </section>
  )
}

// A tab may only display the account that opened it. Retain that identity
// through failed reads and bfcache suspension, never through a real sign-out.
function Checkout() {
  const session = React.useRef({
    chosen: initialOrder,
    exact: false,
    account: null,
    draft: null,
    intent: null,
    task: null,
    retired: false,
    loaded: false,
    version: 0,
  }).current
  const [view, setView] = React.useState({message: checking, busy: true})
  const inform = React.useCallback((text, bad = false) => {
    setView(old => ({...old, message: text, bad}))
  }, [])
  const suspend = React.useCallback(() => {
    session.task?.abort()
    session.task = null
    session.loaded = false
    flushSync(() => setView({message: checking, busy: true}))
  }, [session])
  const signOut = React.useCallback(() => {
    Object.assign(session, {
      account: null,
      draft: null,
      intent: null,
      chosen: '',
      exact: false,
      retired: true,
      loaded: false,
    })
    setView({message: signIn, bad: true})
  }, [session])
  const run = React.useCallback(
    async work => {
      if (session.task || session.retired) return
      const task = (session.task = new AbortController())
      const {signal} = task
      const send = (path, body) => request(path, body, body === undefined ? 'GET' : 'POST', {signal})
      setView(old => ({...old, busy: true, message: checking, bad: false}))
      try {
        const result = await work?.(send, signal)
        if (signal.aborted) return
        if (result?.review) {
          inform('请核对支付场景、手续费及实付金额。')
          return
        }
        if (result?.chosen) session.chosen = result.chosen
        if (result?.created) {
          session.exact = false
          session.intent = session.draft = null
        }
        const {chosen, exact} = session
        const next = await send(exact ? '/pay?id=' + encodeURIComponent(chosen) : '/pay')
        if (signal.aborted) return
        if (session.account && session.account !== next.account) return signOut()
        // A legacy, unbound response may describe available channels. It
        // must never expose orders, carry a draft forward or allow checkout.
        if (!next.account) {
          next.orders = []
          session.draft = session.intent = null
        } else if (!exact && chosen && !next.orders.some(o => o.id === chosen)) {
          const old = await send('/pay?id=' + encodeURIComponent(chosen))
          if (signal.aborted) return
          if (old.account !== next.account) return signOut()
          const match = old.orders.find(o => o.id === chosen)
          if (match) next.orders.unshift(match)
        }
        session.account = next.account
        session.loaded = true
        const current = next.orders.find(o => o.id === chosen)
        setView({snapshot: next, chosen, exact, version: ++session.version, message: settlement(current)})
      } catch (error) {
        if (signal.aborted) return
        if (error.status === 401 || error.status === 404) return signOut()
        // A proxy can return HTML for an expired session. Hide old orders
        // immediately, and offer a read-only retry without replaying a POST.
        if (!error.status || !session.loaded) {
          session.loaded = false
          setView({message: error.message, bad: true, retry: true})
        } else inform(error.message, true)
      } finally {
        if (session.task === task) {
          session.task = null
          setView(old => ({...old, busy: false}))
        }
      }
    },
    [session, inform, signOut],
  )

  function lookup(id) {
    if (session.retired || session.task) return
    session.chosen = id
    session.exact = !!id
    suspend()
    run()
  }
  React.useEffect(() => {
    const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('hopaxis-portal') : null
    const hide = () => {
      if (!session.retired) suspend()
    }
    const check = () => {
      if (session.retired) return
      suspend()
      if (!document.hidden) run()
    }
    const restore = e => {
      if (e.persisted) check()
    }
    channel?.addEventListener('message', check)
    window.addEventListener('focus', check)
    document.addEventListener('visibilitychange', check)
    window.addEventListener('pagehide', hide)
    window.addEventListener('pageshow', restore)
    if (!document.hidden) run()
    return () => {
      channel?.close()
      session.task?.abort()
      session.task = null
      window.removeEventListener('focus', check)
      document.removeEventListener('visibilitychange', check)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('pageshow', restore)
    }
  }, [session, suspend, run])
  React.useLayoutEffect(() => {
    if (!view.busy) setPageLoading(false)
    content.inert = !!view.busy
    message.hidden = !view.message
    message.classList.toggle('bad', !!view.bad)
    if (view.bad) message.scrollIntoView({block: 'nearest'})
  }, [view.message, view.bad, view.busy])
  const data = view.snapshot
  return (
    <>
      {createPortal(view.message, message)}
      {view.retry && (
        <button type="button" className="btn small" id="pay-refresh" data-i18n="" onClick={() => run()}>
          刷新订单
        </button>
      )}
      {data && (
        <>
          <section className="surface block">
            <h2 data-i18n="">新订单</h2>
            {data.channels.length ? (
              <Recharge key={view.version} snapshot={data} session={session} run={run} inform={inform} />
            ) : (
              <p data-i18n="">暂未开放充值，请联系管理员。</p>
            )}
            {notice(
              <span data-i18n="">
                支付渠道返回后，刷新订单查看到账状态。遇到延迟请保留订单号，先核对原订单，避免重复支付。
              </span>,
            )}
          </section>
          <Payments
            key={'payments-' + view.version}
            snapshot={data}
            chosen={view.chosen}
            exact={view.exact}
            session={session}
            run={run}
            lookup={lookup}
          />
        </>
      )}
    </>
  )
}

mountRegion(content, <Checkout />)
