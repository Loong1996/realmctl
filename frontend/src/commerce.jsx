import {mountRegion, appendRegion} from './react-root.js'
import {storeEditor, periodRow, readPeriods, updatePeriods, contractEditor} from './commerce-store.js'
import {accessName} from './access-fields.js'
import {t as tr} from './i18n.js'
import {statementDialog} from './commerce-statements.js'
import {commissionPanel, commissionActions, mountCommissions} from './commerce-commissions.js'
import {heldRows} from './meter-credit.js'
import {
  descriptionFields,
  bindDescription,
  readDescription,
  previewDescription,
  descriptionTree,
} from './commerce-description.js'
import {
  planPermissions,
  salesFields,
  bindSales,
  salesPolicy,
  meterFields,
  bindMeter,
  readLimits,
  previewEdit,
  syncActions,
} from './commerce-plan-sync.js'
import {grantTraffic} from './renewals-admin.js'
import {voucherActions, discountLabel, usesLabel} from './commerce-vouchers.js'
import {selfProductFields, bindSelfProduct, readSelfProduct, selfProductSummary} from './self-product.js'
import {nextAccountActions} from './commerce-next.js'
import {mountDirectory} from './customer-directory.js'
import {AccountID} from './customer-profile.js'
import {customerActions} from './customer-operations.js'
import {mountTickets} from './tickets.js'
import {$, button, check, details, input, select, status, notice, tabs, title} from './ui.js'
import {catalog, ui} from './state.js'
import {request} from './commerce-request.js'
import {open, ask, close, copyField, notify} from './sheet.js'
import {
  money,
  when,
  person,
  product,
  row,
  empty,
  subscriptions,
  orderRows,
  withdrawals,
  ledger,
  tickets,
  commonActions,
  amount,
  cents,
  key,
  planDetails,
} from './commerce-view.js'

const sections = {
  accounts: '账户',
  plans: '套餐',
  orders: '订阅与订单',
  billing: '流水与券码',
  tickets: '工单',
  withdrawals: '返佣提现',
}
let section = 'accounts',
  data
const integer = {type: 'number', min: '0', step: '1'}
const password = {type: 'password', minLength: '12', autoComplete: 'new-password', required: true}
const labels = items => items.map(i => [i.id, i.name || i.id])
const planOptions = account =>
  data.plans
    .filter(
      p =>
        p.enabled &&
        p.valid &&
        (p.inventory?.remaining !== 0 ||
          data.subscriptions.some(
            s =>
              s.account === account &&
              s.plan === p.id &&
              (p.inventory.mode === 'subscription'
                ? s.expires > 0
                : p.inventory.mode === 'active' && s.expires > Date.now() / 1000),
          )),
    )
    .map(p => [p.id, p.body.name])
function view() {
  return (
    <>
      {' '}
      {title(
        '用户与套餐',
        '用户门户独立登录，按账户和订阅分配入口。',
        <div className="actions">
          <a className="btn" href="/portal" target="_blank" rel="noopener">
            用户中心
          </a>
          {button('access-settings', '账户安全策略', 'lock')}
          {button('biz-settings', '设置', 'settings')}
        </div>,
      )}
      <section id="commerce" className="surface block biz-section">
        <p role="status" data-i18n="">
          读取账户资料…
        </p>
      </section>
    </>
  )
}
async function mount() {
  const container = $('#commerce')
  if (!container) return
  const current = section
  const first = current === 'accounts' ? await request('/commerce/directory', {size: 20}) : null
  const result = first ? {accounts: first.items, apps: first.apps} : await request('/commerce/state')
  if (container.isConnected && section === current) {
    data = result
    draw(first)
  }
}
function draw(first) {
  const root = $('#commerce')
  if (!root || !data) return
  if (section === 'tickets' && data.apps?.tickets === false) {
    section = 'accounts'
    return mount()
  }
  const show = {
    accounts: () => (
      <>
        {' '}
        <div className="between">
          <h3>
            {first.total}
            {' 个账户'}
          </h3>
          {button('biz-new', '添加用户', 'add', 'primary')}
        </div>
        <div id="customer-directory"></div>
        {!data.accounts.length && empty(tr('先添加用户，或在设置中开放注册。'))}
      </>
    ),
    plans: () => (
      <>
        {' '}
        <div className="between">
          <h3 data-i18n="">销售方案</h3>
          <div className="actions">
            {button('biz-store', '商店开关与排序', 'settings')}
            {button('biz-offer', '新建套餐', 'add', 'primary')}
          </div>
        </div>
        {data.store_closed && notice('商店已关闭，已暂停用户购买和续费。', 'warn')}
        {data.metered_closed && notice('按量计费已关闭，请核对停服回执。', 'warn')}
        {data.plans.map(({body: p, id, enabled, valid, inventory}) =>
          row(
            <>
              {' '}
              {p.name}
              {'　'}
              {status(
                !enabled ? '已下架' : !valid ? '需复核' : p.public ? '公开' : '需授权',
                valid && enabled ? 'ok' : 'warn',
              )}
            </>,
            <>
              {' '}
              {planDetails(p, inventory)}
              {data.plan_edit && (
                <>
                  {' '}
                  <br />v{p.version || 1}
                  {' · '}
                  {planPermissions(p)}
                </>
              )}
              <br />
              {'库存上限 '}
              {p.stock || '不限'}
              {' · '}
              {p.selfservice ? (
                selfProductSummary(p)
              ) : (
                <>
                  {' '}
                  {catalog().templates.find(t => t.id === p.template)?.name || '模板缺失'}
                  {' → '}
                  {catalog().destinations.find(d => d.id === p.destination)?.name || '落地缺失'}
                </>
              )}
            </>,
            <>
              {' '}
              {data.plan_edit && button('plan-edit', '编辑套餐', 'edit', 'small', id)}
              {data.plan_edit && p.version > 1 && button('plan-progress', '版本与进度', 'stack', 'small', id)}
              {inventory &&
                p.stock > 0 &&
                p.stock < (inventory.mode === 'active' ? 5000 : 1e9) &&
                button('biz-restock', '补货', 'add', 'small', id)}
              {button('biz-listing', enabled ? '下架' : '上架', enabled ? 'pause' : 'play', 'small', id)}
            </>,
          ),
        )}
        {!data.plans.length && empty(tr('先创建带端口池的线路模板，再选择固定线路或自助权益。'))}
      </>
    ),
    orders: () => (
      <>
        {' '}
        {subscriptions(data, true)}
        {orderRows(data, true)}
      </>
    ),
    billing: () => (
      <>
        {' '}
        <div className="between">
          <h3 data-i18n="">兑换与抵扣</h3>
          <div className="actions">
            {data.statement_export && button('statement-open', '导出 Excel 账单', 'backup')}
            {button('biz-issue', '发放券码', 'add')}
            {data.voucher_preview && (
              <>
                {' '}
                {button('voucher-list', '券码记录', 'search')}
                {button('voucher-issue', '批量发放券码', 'add', 'primary')}
              </>
            )}
          </div>
        </div>
        {data.codes.map(c =>
          row(
            c.kind === 'subscription'
              ? '套餐兑换码'
              : c.kind === 'credit'
                ? money(c.amount) + ' 余额兑换码'
                : '抵扣 ' + discountLabel(c),
            c.id.slice(0, 8) + ' · ' + usesLabel(c) + ' · ' + when(c.expires),
            c.expires > Date.now() / 1000 && button('biz-invalid', '撤销', 'close', 'small red', c.id),
          ),
        )}
        {ledger(data, true)}
      </>
    ),
    tickets: () => tickets(data, true),
    withdrawals: () => (
      <>
        {' '}
        {commissionPanel(data)}
        {data.commissions_enabled && <h3 data-i18n="">原有余额返佣</h3>}
        {notice(<span data-i18n="">这里只记录人工结算结果。请在线下完成付款并核对申请人后确认。</span>)}
        {withdrawals(data, true)}
      </>
    ),
  }
  mountRegion(
    root,
    <>
      {' '}
      {tabs(
        'biz-section',
        data.apps?.tickets === false
          ? Object.fromEntries(Object.entries(sections).filter(([key]) => key !== 'tickets'))
          : sections,
        section,
        '账户管理内容',
      )}
      {show[section]()}
    </>,
  )
  if (section === 'accounts') {
    mountDirectory($('#customer-directory', root), {
      multiple: true,
      initial: first,
      onPage: accounts => {
        data = {accounts, apps: first.apps}
      },
      render: (a, choice) => {
        return row(
          choice,
          <>
            {' '}
            {status(a.enabled ? '可登录' : '已禁用', a.enabled ? 'ok' : 'warn')}
            {' 余额 '}
            {money(a.cents)}
            {' · '}
            {when(a.created)}
          </>,
          <>
            {' '}
            {a.enabled && button('access-support', '进入门户', 'eye', 'small plain', a.id)}
            {button('biz-adjust', '调账', 'edit', 'small', a.id)}
            {a.enabled && a.subscribed && button('biz-traffic', '补流量', 'add', 'small', a.id)}
            {button('biz-account', '管理', 'next', 'small', a.id)}
          </>,
        )
      },
    })
  }
  if (section === 'withdrawals' && data.commissions_enabled) {
    const panel = $('#commission-panel')
    mountCommissions(data, mount, true).catch(e => {
      if (panel?.isConnected) panel.textContent = e.message
    })
  }
  if (section === 'tickets' && data.ticket_tools && data.settings.tickets) {
    const box = $('#ticket-desk')
    mountTickets(data, mount, true).catch(e => {
      if (box.isConnected) box.textContent = e.message
    })
  }
}
async function send(payload, message) {
  const result = await request('/commerce/action', payload)
  close()
  if (message) notify(message)
  await mount()
  return result
}
async function account(id) {
  const container = $('#commerce')
  const result = await request('/commerce/state')
  if (!container?.isConnected) return
  data = result
  const a = data.accounts.find(a => a.id === id)
  if (!a) throw new Error('客户已移除，请刷新。')
  const privateList = data.plans.filter(p => !p.body.public)
  open({
    title: a.email,
    body: (
      <>
        {' '}
        <AccountID id="managed-account-id" value={id} />
        {details([
          ['余额', money(a.cents)],
          ...heldRows(a),
          ['邀请码', a.invite],
          ['邀请人', a.sponsor ? person(data, a.sponsor) : '无'],
        ])}
        <div className="actions">
          {button('customer-edit', '资料与头像', 'people', 'small', id)}
          {button('biz-reset', '重设密码', 'key', 'small', id)}
          {button('customer-manage', '管理身份与账户恢复', 'key', 'small', id)}
          {a.enabled && button('customer-mail', '发送邮件', 'next', 'small', id)}
          {button('biz-lock', a.enabled ? '禁用登录' : '启用登录', 'lock', 'small', id)}
          {a.enabled && button('biz-gift', '赠送套餐', 'add', 'small', id)}
        </div>
        <h3 data-i18n="">专属套餐购买权限</h3>
        {privateList.map(p => {
          const granted = data.grants.some(g => g.plan === p.id && g.account === id)
          return row(
            p.body.name,
            granted ? '已授权购买' : '未授权',
            button(
              'biz-grant',
              granted ? '撤销授权' : '允许购买',
              granted ? 'close' : 'done',
              'small',
              id + '/' + p.id,
            ),
          )
        })}
        {!privateList.length && empty(tr('暂无需授权的套餐。'))}
      </>
    ),
  })
}
const actions = {
  ...nextAccountActions(() => data),
  ...customerActions(mount),
  ...commissionActions,
  'statement-open': () => statementDialog(data, true),
  ...voucherActions(() => data, mount),
  ...syncActions(() => data, mount),
  ...commonActions(() => data, send, true),
  'biz-subscriptions': () => {
    section = 'orders'
    ui.navigate('commerce')
  },
  'biz-section': id => {
    section = id
    return mount()
  },
  'biz-account': account,
  'biz-settings': async () => {
    data = await request('/commerce/state')
    const c = data.settings
    open({
      title: '用户中心设置',
      apply: '保存',
      body: (
        <>
          {' '}
          {data.commission_mode === 'online_cny' &&
            notice(
              <span data-i18n="">
                独立佣金按人民币在线套餐实付计入。下方原返佣比例仅在切回原有模式后用于新订单。
              </span>,
            )}
          {check('开放注册', 'registration', c.registration, '可在账户安全策略中配置邮箱及人机验证。')}
          {data.apps?.tickets === false
            ? notice(<span data-i18n="">请先在应用中心启用工单支持</span>)
            : check('开放工单', 'tickets', c.tickets)}
          {check(
            '允许使用和发放抵扣码',
            'discounts',
            !c.discounts_disabled,
            '关闭后不影响余额码、套餐兑换码和已预占优惠。',
          )}
          {input('邀请人返佣比例 (%)', 'rate', c.affiliate_bps / 100, {
            type: 'number',
            min: '0',
            step: '0.01',
            max: '100',
            required: true,
          })}
          {check('允许申请返佣提现', 'withdrawal', c.withdrawal, '实际付款由管理员线下完成。')}
        </>
      ),
      confirm: d =>
        send(
          {
            action: 'settings',
            settings: {
              discounts_disabled: !d.has('discounts'),
              registration: d.has('registration'),
              tickets: d.has('tickets'),
              withdrawal: d.has('withdrawal'),
              affiliate_bps: cents(d.get('rate')),
            },
          },
          '设置已保存',
        ),
    })
  },
  'biz-new': () =>
    open({
      title: '添加用户',
      apply: '创建账户',
      body: (
        <>
          {' '}
          {input('邮箱', 'email', '', {type: 'email', required: true})}
          {input('初始密码', 'password', '', password, '12–72 字节，请安全交付。')}
          {input('邀请码（可选）', 'invite')}
        </>
      ),
      confirm: async d => {
        await request('/commerce/accounts', Object.fromEntries(d))
        close()
        notify(tr('用户已创建'))
        await mount()
      },
    }),
  'biz-lock': account => {
    const enabled = !data.accounts.find(a => a.id === account).enabled
    ask(
      enabled ? '允许登录' : '禁用登录',
      notice(
        <span data-i18n="">
          禁用登录会注销当前会话。现有线路保持原有期限，如需停用请在「订阅与订单」单独操作。
        </span>,
      ),
      '确认',
      () => send({action: 'account', account, enabled}, '登录权限已更新'),
    )
  },
  'biz-grant': ref => {
    const [account, id] = ref.split('/')
    const enabled = !data.grants.some(g => g.account === account && g.plan === id)
    ask(
      enabled ? '授权购买' : '撤销购买权限',
      notice(person(data, account) + ' · ' + product(data, id) + '。不会变更现有订阅。'),
      '确认',
      () => send({action: 'grant', account, id, enabled}, '授权已更新'),
      !enabled,
    )
  },
  'biz-traffic': ref => grantTraffic(data, ref, mount),
  'biz-adjust': account => {
    const op = key(),
      a = data.accounts.find(v => v.id === account)
    open({
      title: '调整余额',
      body: (
        <>
          {' '}
          {details([['账户', a.email], ['当前余额', money(a.cents)], ...heldRows(a)])}
          {select('调账方式', 'mode', [
            ['adjust', '增减差额（扣款填负数）'],
            ['set_balance', '设为目标余额（可为零）'],
          ])}
          {amount('调账金额（元）', 'amount', '-1000000000')}
          {input('原因', 'text', '', {required: true, maxLength: '160'})}
        </>
      ),
      apply: '核对',
      confirm: d => {
        const action = d.get('mode'),
          value = cents(d.get('amount')),
          target = action === 'adjust' ? a.cents + value : value
        if (!Number.isSafeInteger(target) || target < 0 || target > 1e11 || target === a.cents)
          throw new Error(tr('请核对金额，余额须在 0–10 亿元内且发生变化。'))
        const change =
          action === 'adjust'
            ? {amount: value}
            : {target, expected_balance: a.cents, expected_seq: a.balance_seq}
        if (target < (a.reserved_cents || 0)) throw new Error(tr('按量离线预留不能用于其他支出。'))
        ask(
          '确认调账',
          details([
            ['账户', a.email],
            ['原余额', money(a.cents)],
            ['变动金额', money(target - a.cents)],
            [action === 'adjust' ? '预计余额' : '目标余额', money(target)],
            ['原因', d.get('text')],
          ]),
          '确认入账',
          () => send({action, account, ...change, text: d.get('text'), key: op}, '入账成功'),
        )
      },
    })
    const e = $('#sheet form').elements
    e.mode.addEventListener('change', () => {
      const target = e.mode.value === 'set_balance'
      e.amount.min = target ? '0' : '-1000000000'
      e.amount.closest('.field').querySelector('span').textContent = tr(
        target ? '目标余额（元）' : '调账金额（元）',
      )
    })
  },
  'biz-store': () => storeEditor(mount),
  'biz-contract': id => contractEditor(data, id, false, () => ui.refresh()),
  'biz-archive': id => contractEditor(data, id, true, () => ui.refresh()),
  'biz-add-period': () => {
    const list = $('#biz-periods')
    if (list.children.length >= 12) throw new Error(tr('最多添加 12 个周期。'))
    appendRegion(list, periodRow())
    updatePeriods(list.closest('form'))
    $('input', list.lastElementChild).focus()
  },
  'biz-remove-period': (_, el) => el.closest('.fields').remove(),
  'plan-edit': id => actions['biz-offer'](id),
  'biz-offer': id => {
    const current = id ? data.plans.find(plan => plan.id === id) : null
    const p = current?.body || {}
    const edit = !!current
    const stockMode = p.stock_mode || 'active'
    const limits = p.limits || {}
    // 模板、落地和版本取自同一次加载，确认时不读取可能已刷新的目录。
    const {
      revision,
      catalog: {templates, destinations},
    } = ui.state
    if (!templates.length) throw new Error(tr('请先创建线路模板。'))
    open({
      title: edit ? '编辑套餐' : '发布套餐',
      apply: edit ? '预览变更' : '核对套餐',
      wide: true,
      body: (
        <>
          {' '}
          {input('套餐名称', 'name', p.name || '', {required: true, maxLength: '56'})}
          {data.plan_edit && descriptionFields(p)}
          {selfProductFields(p)}
          <div className="fields">
            {select('线路模板', 'template', labels(templates), p.template)}
            {select('指定落地', 'destination', labels(destinations), p.destination, {required: true})}
            {input('售价（元）', 'price', edit ? (p.price / 100).toFixed(2) : '', {
              type: 'number',
              min: '0',
              max: '1000000000',
              step: '0.01',
              required: true,
            })}
            {input('每次购买天数', 'days', p.days || 30, {
              required: true,
              type: 'number',
              min: '1',
              max: '3650',
            })}
          </div>
          <div className="between">
            <h3 data-i18n="">可选周期</h3>
            {button('biz-add-period', '添加周期', 'add', 'small')}
          </div>
          <div id="biz-periods">{(p.periods || []).map(periodRow)}</div>
          <div className="fields">
            {input(
              '在线直付等待时间（分钟）',
              'payment_minutes',
              p.payment_minutes ?? '',
              {type: 'number', min: '0', max: '10080', step: '1', placeholder: '30'},
              '默认 30 分钟。填 0 不自动关闭，未付订单会持续占用库存。',
            )}
            {input(
              '每单最多购买期数',
              'max_quantity',
              p.max_quantity || 1,
              {required: true, type: 'number', min: '1', max: '3650'},
              '多期延长同一订阅，赠送和自动续费沿用默认周期。',
            )}
          </div>
          <div className="fields">
            {select(
              '库存计算方式',
              'stock_mode',
              [
                ['active', '在用订阅'],
                ['sold', '累计售出（按期）'],
                ['subscription', '累计新订阅（每份一次）'],
              ],
              stockMode,
              edit ? {disabled: true} : '',
            )}
            {input(
              '库存上限',
              'stock',
              p.stock || 0,
              <>
                {' '}
                {edit ? 'readonly' : ''}
                {' type="number" min="0" max="1000000000" step="1" required'}
              </>,
            )}
          </div>
          <small data-stock-hint="" />
          <h3 data-i18n="">带宽与额度</h3>
          <div className="fields">
            {input('上传 (Mbit/s)', 'up', p.up || 0, integer)}
            {input('下载 (Mbit/s)', 'down', p.down || 0, integer)}
            {input('同时使用 IP 数', 'ip', limits.max_ips || 0, integer)}
            {input('并发连接数', 'conn', limits.max_connections || 0, integer)}
            {input('每入口流量 (GiB)', 'quota', (limits.quota_bytes || 0) / 1024 ** 3, {
              type: 'number',
              min: '0',
              step: 'any',
            })}
          </div>
          {meterFields(limits)}
          {salesFields(p)}
          {edit &&
            select('影响范围', 'edit_mode', [
              ['future', '仅后续购买使用新权益'],
              ['sync', '同步已购用户并保留逐户回执'],
            ])}
          {notice(
            <span data-i18n="">
              限制填 0
              表示不限。固定套餐由管理员分配独立线路。自助权益按授权共享额度，速率按所选分配方式执行。
            </span>,
          )}
        </>
      ),
      confirm: async d => {
        const plan = {
          name: d.get('name'),
          template: d.get('template'),
          destination: d.get('destination'),
          price: cents(d.get('price')),
          days: +d.get('days'),
          up: +d.get('up'),
          down: +d.get('down'),
          stock: +d.get('stock'),
          public: d.has('public'),
          limits: readLimits(d, limits),
          sales: salesPolicy(d),
          description: readDescription(d),
        }
        const self = readSelfProduct(d)
        if (self) {
          plan.selfservice = self
          delete plan.template
          delete plan.destination
        }
        if ((edit ? stockMode : d.get('stock_mode')) !== 'active')
          plan.stock_mode = edit ? stockMode : d.get('stock_mode')
        else if (plan.stock > 5000) throw new Error(tr('最大在用订阅数为 5000。'))
        if (d.get('payment_minutes') !== '') plan.payment_minutes = Number(d.get('payment_minutes'))
        const periods = readPeriods(d)
        if (new Set([plan.days, ...periods.map(p => p.days)]).size !== periods.length + 1)
          throw new Error(tr('各周期天数不能重复，包括默认周期。'))
        if (periods.length) plan.periods = periods
        if (+d.get('max_quantity') > 1) plan.max_quantity = +d.get('max_quantity')
        if (edit)
          return previewEdit(
            data,
            {...plan, id: p.id, version: p.version || 0},
            revision,
            d.get('edit_mode'),
            mount,
          )
        const tree = await previewDescription(plan.description)
        const t = templates.find(t => t.id === plan.template),
          dest = destinations.find(x => x.id === plan.destination)
        ask(
          '确认发布',
          <>
            {' '}
            <h3>{plan.name}</h3>
            <p>{planDetails(plan)}</p>
            {details([
              ['配置版本', revision],
              [
                '库存计算方式',
                plan.stock_mode === 'subscription'
                  ? '累计新订阅'
                  : plan.stock_mode === 'sold'
                    ? '累计售出（按期）'
                    : '在用订阅',
              ],
              ['库存上限', plan.stock || '不限'],
              ['购买范围', plan.public ? '所有登录用户' : '仅指定用户'],
              ...(self
                ? []
                : [
                    ['模板', t.name],
                    ['允许来源', accessName(t)],
                    ['落地', dest.target],
                  ]),
            ])}
            {selfProductSummary(plan)}
            <p>{planPermissions(plan)}</p>
            {descriptionTree(tree)}
            {notice(
              self
                ? '购买后立即取得自助权益，创建规则后才开放监听。'
                : '用户购买后自动分配入口端口并提交配置。核实来源范围后再发布。',
              'warn',
            )}
          </>,
          '发布套餐',
          () => send({action: 'offer', revision, plan}, '套餐已发布'),
          false,
        )
      },
    })
    const form = $('#sheet form')
    if (!destinations.length && !edit) form.elements.self_product_type.value = 'selfservice'
    if (edit)
      for (const option of form.elements.self_product_type.options)
        option.disabled = option.value !== form.elements.self_product_type.value
    form.addEventListener('input', () => updatePeriods(form))
    updatePeriods(form)
    bindSales(form)
    bindMeter(form)
    bindDescription(form)
    bindSelfProduct(form)
    const stockHints = {
      active: '到期或停用后返还名额，上限 5000。',
      sold: '含续费和赠送，按售出期数累计，不返还。',
      subscription: '每份新订阅只占一席，续费不重复占用，到期不返还。',
    }
    const updateStock = () => {
      $('[data-stock-hint]', form).textContent = tr(stockHints[form.elements.stock_mode.value])
    }
    form.elements.stock_mode.addEventListener('change', updateStock)
    updateStock()
    const ipLabel = $('[name=ip]', form).closest('label').querySelector('span')
    const quotaLabel = $('[name=quota]', form).closest('label').querySelector('span')
    const syncLabel = () => {
      ipLabel.textContent = tr(
        form.elements.self_product_type.value === 'ix' ? '同时在线前置 IP 数' : '同时使用 IP 数',
      )
      quotaLabel.textContent = tr(
        form.elements.self_product_type.value !== 'fixed' ? '套餐共享流量 (GiB)' : '每入口流量 (GiB)',
      )
    }
    form.elements.self_product_type.addEventListener('change', syncLabel)
    syncLabel()
  },
  'biz-restock': id => {
    const {body: p, inventory} = data.plans.find(item => item.id === id),
      op = key()
    const max = (inventory.mode === 'active' ? 5000 : 1e9) - p.stock
    open({
      title: '套餐补货',
      apply: '核对补货',
      body: (
        <>
          {' '}
          <h3 translate="no">{p.name}</h3>
          <p>{planDetails(p, inventory)}</p>
          {input(inventory.mode === 'sold' ? '新增可购期数' : '新增订阅名额', 'amount', 1, {
            type: 'number',
            min: '1',
            max: max,
            step: '1',
            required: true,
          })}
        </>
      ),
      confirm: d => {
        const amount = Number(d.get('amount'))
        ask(
          '确认补货',
          details([
            ['套餐', p.name],
            ['库存上限', p.stock + ' → ' + (p.stock + amount)],
          ]),
          '确认补货',
          () => send({action: 'restock', key: op, id, expected_stock: p.stock, amount}, '已补货'),
          false,
        )
      },
    })
  },
  'biz-listing': id => {
    const item = data.plans.find(p => p.id === id),
      revision = ui.state.revision
    ask(
      item.enabled ? '下架套餐' : '上架套餐',
      notice(<span data-i18n="">不影响既有订阅。下架期间暂停新购和续费。</span>),
      '确认',
      () => send({action: 'listing', id, enabled: !item.enabled, revision}, '套餐状态已更新'),
      !!item.enabled,
    )
  },
  'biz-gift': account => {
    const choices = planOptions(account),
      op = key()
    if (!choices.length) throw new Error(tr('请核对已上架套餐和剩余库存。'))
    // The chosen plan is only known at submit time. Freeze this account's
    // versions for the entire selector now, alongside its options.
    const plans = new Map(data.plans.map(p => [p.id, p.body.version]))
    const versions = new Map(
      data.subscriptions.filter(s => s.account === account).map(s => [s.plan, s.version]),
    )
    open({
      title: '赠送给 ' + person(data, account),
      apply: '确认赠送',
      body: (
        <>
          {' '}
          {select('套餐', 'plan', choices)}
          {notice(
            <span data-i18n="">确认后开通或续期所选套餐，不扣余额。累计售出模式下赠送也扣减 1 期。</span>,
            'warn',
          )}
        </>
      ),
      confirm: d => {
        const id = d.get('plan')
        return send(
          {
            action: 'gift',
            id,
            account,
            plan_version: plans.get(id),
            subscription_version: versions.has(id)
              ? versions.get(id)
              : data.archive_versions?.[account + '/' + id] || '0',
            key: op,
          },
          '已提交赠送，等待节点确认',
        )
      },
    })
  },
  'biz-stop': ref => {
    const [account, id] = ref.split('/'),
      op = key()
    const sub = data.subscriptions.find(s => s.account === account && s.plan === id)
    const subscriptionVersion = sub ? sub.version : '0'
    ask(
      '停用订阅',
      <>
        {' '}
        {sub && details([['当前到期时间', when(sub.expires)]])}
        {notice(
          person(data, account) + ' · ' + product(data, id) + '。确认后停用对应线路，不会自动退费。',
          'warn',
        )}
      </>,
      '确认停用',
      () =>
        send(
          {action: 'stop', id, account, subscription_version: subscriptionVersion, key: op},
          '正在停用订阅',
        ),
    )
  },
  'biz-issue': () =>
    open({
      title: '发放券码',
      apply: '生成券码',
      body: (
        <>
          {' '}
          {select('类型', 'kind', [
            ['credit', '余额兑换码'],
            ...(!data.settings.discounts_disabled ? [['discount', '套餐抵扣码']] : []),
          ])}
          {amount('兑换金额（元）或抵扣比例 (%)')}
          {input(
            '发放数量',
            'qty',
            1,
            {type: 'number', min: '1', max: '10000', required: true},
            '同一券码每个账号只能使用一次。',
          )}
          {input('有效天数', 'days', 30, {type: 'number', min: '1', max: '3650', required: true})}
        </>
      ),
      confirm: async d => {
        const result = await request('/commerce/action', {
          action: 'issue',
          code: {
            kind: d.get('kind'),
            amount: cents(d.get('amount')),
            remaining: +d.get('qty'),
            expires: Math.floor(Date.now() / 1000) + 86400 * d.get('days'),
          },
        })
        open({title: '券码只显示一次', body: copyField('biz-code', '券码', result.code, true)})
        await mount()
      },
    }),
  'biz-invalid': id =>
    ask('撤销券码', notice(<span data-i18n="">已成功使用的记录不变。</span>), '确认', () =>
      send({action: 'invalidate', id}, '已撤销'),
    ),
  'biz-paid': id =>
    ask('确认已付款', notice(<span data-i18n="">仅在线下转账成功后确认。</span>, 'warn'), '确认已结算', () =>
      send({action: 'settle', id, enabled: true}, '提现已结算'),
    ),
  'biz-decline': id =>
    ask('退回申请', notice(<span data-i18n="">返佣将恢复到账户余额。</span>), '退回', () =>
      send({action: 'settle', id, enabled: false}, '已退回'),
    ),
}
export default {
  id: 'commerce',
  label: '用户与套餐',
  group: '账户与计费',
  icon: 'people',
  view,
  mount,
  actions,
}
