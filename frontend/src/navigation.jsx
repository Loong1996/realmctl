import {Rail} from './navigation-rail.js'
import {favorites, editFavorites, FavoriteToggle} from './menu-favorites.js'
import {VersionTools} from './version-tools.js'
import {textPart} from './react-root.js'
import {qinglan, brush} from './qinglan.js'
import {inAppHub} from './app-hub.js'
import {menuFold, expandMenu} from './menu-fold.js'
import {pageLinks} from './site-links.js'
import {modules, moduleById} from './modules.js'
import {icon, status, tool, symbol, title, $, $$} from './ui.js'
import {ui, activeJob} from './state.js'

// Pages retain their routes, actions and original search labels. Only the
// navigation groups change. New modules still inherit their registered group.
const sections = [
  [
    '线路与策略',
    [
      ['page', 'routes', '转发线路', 'routes'],
      ['select-resource', 'templates', '线路模板', 'layers'],
      ['select-resource', 'destinations', '落地资源', 'target'],
      ['select-resource', 'mappings', '商家映射', 'mapping'],
    ],
  ],
  ['节点运维', [['page', 'resources', '节点管理', 'node']]],
  [
    '监控与用量',
    [
      ['page', 'traffic', '流量统计', 'flow'],
      ['page', 'activity', '节点诊断', 'pulse'],
    ],
  ],
  ['客户与计费', []],
  [
    '系统运维',
    [
      ['activity', 'jobs', '变更作业', 'stack'],
      ['activity', 'history', '配置历史', 'history'],
    ],
  ],
  ['应用与外观', []],
]
const groupIcons = {
  常用: 'star',
  线路与策略: 'routes',
  节点运维: 'node',
  监控与用量: 'pulse',
  客户与计费: 'card',
  系统运维: 'tools',
  应用与外观: 'grid',
}
const domains = {
  转发管理: '线路与策略',
  网络资源: '线路与策略',
  运行监控: '监控与用量',
  账户与计费: '客户与计费',
  通知与集成: '系统运维',
  安全与审计: '系统运维',
}
const destinations = {
  'external-services': '节点运维',
  'managed-wg': '节点运维',
  'stream-profiles': '节点运维',
  notifications: '监控与用量',
  bulletins: '客户与计费',
}
for (const {id, label, icon, group} of modules) {
  const domain = destinations[id] || domains[group] || group
  const [, items] =
    sections.find(([name]) => name === domain) || sections.find(([name]) => name === '系统运维')
  items.push(['page', id, label, icon])
}
// Registration order controls module initialization, not the order in which
// users need these actions. Unlisted entries keep their registration order.
const firstInGroup = [
  'routes',
  'templates',
  'map',
  'forward-groups',
  'access',
  'target-policy',
  'resources',
  'ssh-installs',
  'node-packages',
  'maintenance',
  'kernels',
  'dispatch-quota',
  'host-overview',
  'traffic',
  'logical-usage',
  'activity',
  'observe',
  'commerce',
  'selfservice',
  'account-limits',
  'accounting',
  'jobs',
  'history',
  'database',
  'handoff',
  'merge-panel',
  'updates',
]
const priority = new Map(firstInGroup.map((id, i) => [id, i]))
for (const [, items] of sections)
  items.sort((a, b) => (priority.get(a[1]) ?? priority.size) - (priority.get(b[1]) ?? priority.size))

ui.appMenu = () =>
  visibleSections().flatMap(([, items]) =>
    items.filter(([, id]) => !inAppHub(id)).map(([, id, label]) => ({id, label})),
  )
export function customizeFavorites(trigger, saved) {
  return editFavorites(visibleSections(true), saved, trigger)
}
export function canOpen(id) {
  if (ui.state?.disabled_pages?.includes(id)) return false
  const staff = ui.state?.staff
  if (!staff || id === 'staff' || id === 'more') return true
  const can = action => staff.permissions?.includes(action)
  if (['routes', 'resources', 'templates', 'mappings', 'destinations', 'ports', 'map', 'nodes'].includes(id))
    return can('routes.read')
  if (['activity', 'observe'].includes(id)) return can('observe.read')
  if (['history', 'jobs'].includes(id)) return can('jobs.read')
  if (id === 'traffic') return can('usage.read')
  return false
}
function visibleSections(side = false) {
  const visible = id =>
    canOpen(id) &&
    (!side || (!inAppHub(id) && !(id === 'staff' && ui.state.staff) && !ui.state.hidden_pages?.includes(id)))
  return sections
    .map(([label, items]) => [label, items.filter(([, id]) => visible(id))])
    .filter(([, items]) => items.length)
}
const settings = ['page', 'settings', '系统设置', 'settings']
const keywords = {
  'ssh-installs': 'SSH 自动接入 安装 远程 凭据 跳板 批量部署 CSV',
  kernels: '转发内核管理 升级 检测 修复 卸载 版本 Realm GOST Native NAT kernel',
  'management-traffic':
    '失联保护 离线策略 断线 限速 待补报用量 对账 采样 落盘 管理流量 心跳 offline policy heartbeat queue',
  'managed-wg': 'WireGuard 专网 WG 隧道 对等连接 peer network',
  database:
    '主备 自动接管 HA 备份 数据库 恢复 迁移 主库 数据位置 换机 mysql postgres sqlite failover backup restore',
  'management-relays': '管理中继 前置 IX 专线 内网 SSH 主备回连 relay',
  'node-packages': '准备节点安装包 安装器 镜像 国内 下载 缓存 离线 分发 mirror cache',
  'external-services':
    '外置服务 本机固定转发服务 外部服务 固定回环 固定出口 传输检查 external service fixed egress',
  handoff: '控制器交接 迁移 数据库 备份 handoff',
  updates: '更新中心 版本 升级 回滚 回退 备份 Docker update release upgrade rollback',
  routes: '转发管理 批量 新建 复制 地址 导入 导出 限速 分组 入口 拓扑 list batch import export',
  templates: '转发管理 中转 IX 多跳 GOST Realm 隧道 反向 协议 WireGuard UDP TCP 负载均衡 转发',
  resources:
    '网络资源 接入节点 添加节点 节点配置 服务器 注册 添加 公网 IP 令牌 身份 证书 node add enroll connect configuration',
  destinations: '网络资源 目标 终点 target',
  mappings: '网络资源 供应商 IX NAT',
  ports: 'IX 端口 占用 自动分配 port',
  activity: '运行监控 诊断 状态 离线 健康 异常',
  traffic: '运行监控 用量 计量 统计 流速 预警 quota',
  observe: '延迟 资源 CPU 内存 磁盘 网络质量 丢包 ping speed',
  jobs: '任务 撤销 取消 失败',
  history: '版本 回滚 回退 rollback',
  notifications: '告警 邮件 Telegram Webhook Discord SMTP',
  dns: '域名 动态DNS DDNS 服务商 配置 凭据 解析 Cloudflare DNSPod 阿里云 华为云 provider',
  statusboard: '公开 匿名 在线率 可用性 uptime',
  maintenance: '代理 版本升级 版本回退 分波升级 分波回滚 滚动维护 批量接入 移除预检 proxy upgrade waves',
  access: '来源 规则组 允许 拒绝 黑名单 白名单 域名 IPv4 IPv6 地域 运营商 ASN ACL',
  'dispatch-quota': 'IX 调度额度 配额 dispatch quota',
  groups: 'IX 可复用 入口组 出口组 成员 多入口 多出口',
  'member-rollout': '扩容 增量 重试',
  apps: '轻量 完整 菜单 组件 应用 市场 扩展 安装 app modules',
  'account-limits': '用户 共享 总量 额度 动态限速',
  market: '应用市场 签名目录 业务模块 独立模块 导入 market catalog',
  themes: '主题市场 Xboard 青岚渡 青岚 Qinglan 品牌 布局 theme appearance',
  assistant: 'MCP 模型 AI',
  plugins: '插件商店 插件市场 随附应用 BBR plugin',
  settings: '备份 恢复 日志 审计 API 密钥 主题 语言 品牌 backup',
  staff: '管理员 权限 验证器 账号 role',
  selfservice: '授权 自助 端口 用户 规则',
  metered: '流量 账单 阶梯 按量 扣费 离线预留 额度 复核 解冻 metered reserve',
  renewals: '自动续费 一次性流量包 叠加',
  accounting: '运营 经营 收支 余额 排名 流量排行 报表 账务 充值 扣费 退款 overview',
  commerce:
    '账户 ID 用户 ID 客户目录 登录邮箱 更换邮箱 换邮箱 customer account user id change email 工单 订阅 订单 返佣 提现 账户 积分 优惠券 赠送 充值 余额 ticket',
  payments: '支付宝 微信 Stripe USDT PayPal 易支付 微信支付',
}

const compactMenu = matchMedia('(max-width:1000px)')
const watchMenuSize = changed => {
  compactMenu.addEventListener('change', changed)
  return () => compactMenu.removeEventListener('change', changed)
}
function mobileFavorites(pinned) {
  const shortcuts = pinned.slice()
  if (canOpen('apps')) shortcuts.push(['page', 'apps', '应用中心', 'grid'])
  if (canOpen('settings')) shortcuts.push(settings)
  return (
    <section className="surface block feature-favorites">
      {menuFold(
        'shortcuts',
        '常用',
        'star',
        shortcuts.map(([action, id, label, glyph]) => (
          <button type="button" key={id} data-id={id} data-do={action}>
            {icon(glyph)}
            <span data-i18n="">{label}</span>
          </button>
        )),
        {expanded: true},
      )}
      <button
        className="favorite-edit"
        type="button"
        data-do="favorites"
        title="编辑常用"
        aria-label="编辑常用"
      >
        {icon('edit')}
      </button>
    </section>
  )
}

export function morePage() {
  const groups = visibleSections()
  if (canOpen('settings')) groups.find(([label]) => label === '系统运维')[1].push(settings)
  const small = React.useSyncExternalStore(watchMenuSize, () => compactMenu.matches)
  const compact = small && !ui.state.staff
  const pinned = favorites(visibleSections(true))
  React.useLayoutEffect(() => {
    const query = $('#feature-search')?.value
    if (query) filterFeatures(query)
  }, [compact])
  return (
    <>
      {' '}
      {title('全部功能')}
      <label className="search feature-search">
        {icon('search')}
        <input
          id="feature-search"
          type="search"
          autoComplete="off"
          aria-label="搜索功能"
          placeholder="搜索功能，如限速、备份、工单"
        />
      </label>
      <div className="feature-browser" data-accordion={compact ? '' : undefined}>
        {compact && mobileFavorites(pinned)}
        <div className="feature-groups">
          {groups.map(([g, items]) => {
            const links = items.map(([action, id, label, glyph]) => (
              <div className="feature-row" key={id}>
                <button
                  className="module-link"
                  data-do={action ?? ''}
                  data-id={id ?? ''}
                  type="button"
                  data-keywords={
                    textPart(label) +
                    ' ' +
                    textPart(g) +
                    ' ' +
                    textPart(keywords[id] || '') +
                    ' ' +
                    textPart(moduleById.get(id)?.group || '') +
                    ' ' +
                    textPart(id === 'apps' && !canOpen('themes') ? keywords.themes : '')
                  }
                >
                  {symbol(glyph)}
                  {label}
                  {icon('next')}
                </button>
                {!ui.state.staff &&
                  id !== 'settings' &&
                  !inAppHub(id) &&
                  !ui.state.hidden_pages?.includes(id) && (
                    <FavoriteToggle id={id} label={label} pinned={pinned.some(row => row[1] === id)} />
                  )}
              </div>
            ))
            // Search saves expansion on the disclosure itself. Keep the
            // desktop grid's state out of the compact accordion on resize.
            const foldID = (compact ? 'mobile-' : 'all-') + groupIcons[g]
            return (
              <section key={foldID} className="surface block module-group">
                {menuFold(foldID, g, groupIcons[g], links, {expanded: !compact})}
              </section>
            )
          })}
          {canOpen('plugins') && <hopaxis-plugin-links mobile=""></hopaxis-plugin-links>}
          {pageLinks(ui.state.site_pages, 'all')}
        </div>
      </div>
      <p id="no-feature" role="status" data-i18n="" hidden>
        未找到匹配的功能，请换个关键词。
      </p>
    </>
  )
}

export function filterFeatures(query) {
  const normalized = value => value.normalize('NFKC').toLowerCase().trim()
  const terms = normalized(query).split(/\s+/)
  const shortcuts = $('.feature-favorites')
  if (shortcuts) shortcuts.hidden = !!query.trim()
  let any = false
  for (const group of $$('.feature-groups .module-group')) {
    let found = false
    for (const item of $$('.module-link', group)) {
      const index = normalized(
        [item.dataset.keywords, item.dataset.id, item.textContent, $('h2', group).textContent].join(' '),
      )
      item.hidden = !terms.every(t => index.includes(t))
      if (!item.hidden) found = true
    }
    const fold = $('.menu-toggle', group)
    if (fold && query.trim()) {
      fold.dataset.previous ??= fold.getAttribute('aria-expanded')
      if (found) expandMenu(fold)
      fold.tabIndex = -1
    } else if (fold?.dataset.previous) {
      expandMenu(fold, fold.dataset.previous === 'true')
      delete fold.dataset.previous
      fold.removeAttribute('tabindex')
    }
    any ||= found
    group.hidden = !found
  }
  $('#no-feature').hidden = any
}

const tabs = [
  ['routes', '线路', 'routes'],
  ['resources', '节点', 'node'],
  ['traffic', '流量', 'flow'],
  ['activity', '诊断', 'pulse'],
  ['more', '更多', 'more'],
]
export function currentPage() {
  if (ui.page === 'resources') return ui.resource === 'nodes' ? 'resources' : ui.resource
  if (ui.page === 'activity') return ui.activity === 'nodes' ? 'activity' : ui.activity
  return ui.page
}
export function showSection(key) {
  const record = /^market\/([a-z][a-z0-9-]{0,31})$/.exec(key)
  ui.marketRecord = record && canOpen('market') ? record[1] : ''
  if (record) key = 'market'
  if (!key) key = 'routes'
  if (!canOpen(key)) key = 'more'
  if (['resources', 'mappings', 'templates', 'destinations'].includes(key)) {
    ui.page = 'resources'
    ui.resource = key === 'resources' ? 'nodes' : key
  } else if (['activity', 'history', 'jobs'].includes(key)) {
    ui.page = 'activity'
    ui.activity = key === 'activity' ? 'nodes' : key
  } else
    ui.page = moduleById.has(key) || ['routes', 'traffic', 'settings', 'more'].includes(key) ? key : 'routes'
  ui.mobileDetail = false
}
export function pageHash() {
  return '#' + currentPage() + (ui.page === 'market' && ui.marketRecord ? '/' + ui.marketRecord : '')
}
export function rememberPage(replace = false) {
  const hash = pageHash()
  if (location.hash === hash) return
  try {
    history[replace ? 'replaceState' : 'pushState'](null, '', hash)
  } catch (error) {
    // WebKit can throttle repeated History API calls. A normal fragment
    // navigation keeps the address and the selected section in sync.
    if (error.name !== 'SecurityError') throw error
    if (replace) location.replace(hash)
    else location.hash = hash
  }
}
function QuickActions({children, page}) {
  const menu = React.useRef(null)
  React.useLayoutEffect(() => {
    menu.current.open = false
  }, [page])
  React.useEffect(() => {
    const el = menu.current
    const outside = e => {
      if (!el.contains(e.target)) el.open = false
    }
    const escape = e => {
      if (!el.open || e.key !== 'Escape') return
      el.open = false
      el.querySelector('summary').focus({preventScroll: true})
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [])
  return (
    <details
      ref={menu}
      className="ql-quick"
      onClick={e => {
        if (e.target.closest('button')) menu.current.open = false
      }}
    >
      <summary aria-label="更多">{brush('menu')}</summary>
      <div>{children}</div>
    </details>
  )
}

export function navigation(themeTool, failed) {
  const {nodes, catalog, version} = ui.state
  const online = nodes.filter(n => n.online).length
  const errors = nodes.filter(n => n.enrolled && (!n.online || n.error || n.meter_error)).length
  const badges = {routes: catalog.services.length, resources: nodes.length, activity: errors}
  const brand = (
    <div className="brand">
      <img src="/assets/logo.svg" alt="" width="38" height="38" />
      HopAxis
    </div>
  )
  const tools = (
    <div className="tools">
      {tool('refresh', '刷新状态', 'refresh')}
      {themeTool}
      {tool('logout', '退出登录', 'logout')}
    </div>
  )
  const landscape = qinglan()
  const current = currentPage()
  const selected = inAppHub(current) ? 'apps' : current
  function item([action, id, label, glyph]) {
    return (
      <button
        key={id}
        type="button"
        data-do={action ?? ''}
        data-id={id ?? ''}
        aria-current={(selected === id ? 'page' : 'false') ?? ''}
      >
        {landscape && id === 'settings'
          ? brush('tools')
          : landscape && id === 'apps'
            ? brush('grid')
            : icon(glyph)}
        <span data-i18n="">{label}</span>
        {badges[id] > 0 && <small className={(id === 'activity' ? 'warn' : '') ?? ''}>{badges[id]}</small>}
        {id === 'jobs' && activeJob() && <span className="live-job" aria-label="有作业执行中"></span>}
      </button>
    )
  }
  const groups = visibleSections(true)
  const related = landscape && groups.find(([, items]) => items.some(([, id]) => id === selected))?.[1]
  return (
    <>
      {' '}
      <aside className="side-panel">
        {brand}
        <nav className="sidebar" aria-label="控制台">
          <button
            type="button"
            className="feature-jump"
            aria-current={(ui.page === 'more' ? 'page' : 'false') ?? ''}
            data-do="page"
            data-id="more"
            aria-keyshortcuts="Control+k Meta+k"
          >
            {icon('search')}
            <span data-i18n="">全部功能</span>
            <kbd>{/Mac|iPad|iPhone/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K'}</kbd>
          </button>
          <Rail groups={groups} selected={selected} item={item} errors={errors} icons={groupIcons}>
            {canOpen('plugins') && !ui.state.hidden_pages?.includes('plugins') && (
              <hopaxis-plugin-links></hopaxis-plugin-links>
            )}
            {pageLinks(ui.state.site_pages, 'desktop')}
          </Rail>
          <div className="nav-group preference">
            {canOpen('apps') && item(['page', 'apps', '应用中心', 'grid'])}
            {canOpen('settings') ? item(settings) : item(['page', 'staff', '我的账号', 'people'])}
          </div>
        </nav>
        <div className="side-base">
          <button
            className="fleet"
            type="button"
            data-do="page"
            data-id={(canOpen('activity') ? 'activity' : 'more') ?? ''}
          >
            {failed
              ? status('同步中断', 'warn')
              : nodes.length
                ? status(
                    online + ' / ' + nodes.length + ' 个节点在线',
                    online === nodes.length ? 'ok' : 'warn',
                  )
                : status('控制器已连接', 'ok')}
            {icon('next')}
          </button>
          <VersionTools
            version={version}
            enabled={!ui.state.staff && canOpen('updates')}
            themeTool={themeTool}
          />
        </div>
      </aside>
      <header className="compact-header">
        {brand}
        {landscape ? (
          <QuickActions page={ui.page}>
            {tools}
            <button type="button" data-i18n="" data-do="page" data-id="more">
              全部功能
            </button>
          </QuickActions>
        ) : (
          tools
        )}
      </header>
      {related && (
        <nav className="ql-related" aria-label="控制台">
          {related.map(item)}
        </nav>
      )}
      <nav className="tab-bar" aria-label="控制台">
        {tabs
          .filter(([id]) => canOpen(id))
          .map(([id, label, glyph]) => (
            <button
              key={id}
              type="button"
              data-do="page"
              data-id={id ?? ''}
              aria-current={
                (ui.page === id || (id === 'more' && (moduleById.has(ui.page) || ui.page === 'settings'))
                  ? 'page'
                  : 'false') ?? ''
              }
            >
              {icon(glyph)}
              {label}
              {id === 'activity' && (activeJob() || errors > 0) && (
                <i className="live-job" aria-label="有进行中的作业或节点异常"></i>
              )}
            </button>
          ))}
      </nav>
    </>
  )
}
