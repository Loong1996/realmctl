import {HostLinks} from './host-links.js'
import {mountRegion} from './react-root.js'
import {accessName} from './access-fields.js'
import {$, button, details, empty, notice, select, stamp, status, title} from './ui.js'
import {ui, request, protocolName, jobStatus} from './state.js'
import {ask, close, guarded, notify} from './sheet.js'

const resource = '/external-services'
const nodeLabel = {
  ready: '已上报',
  invalid: '清单无效',
  offline: '节点离线',
  stale: '上报已过期',
  diverged: '节点版本不一致',
  unreported: '等待授权清单',
}
const health = {
  tcp_open: ['本机 TCP 可连接', 'ok'],
  tcp_failed: ['本机 TCP 连接失败', 'bad'],
  unchecked: ['未探测', 'muted'],
  unknown: ['检查未完成', 'warn'],
  conflict: ['监听端口冲突', 'bad'],
}
const labels = {enable: '接入或恢复', reload: '重载监听', stop: '停用线路'}
const pageSize = 25
let chosen = '',
  filter = '',
  page = 0

function view() {
  return (
    <>
      {' '}
      {title(
        '外置服务',
        '把入口流量交给节点上已有的本地服务，由它转发到固定目标。这里只控制 HopAxis 入口，不会启停外部进程。',
        <div className="inline">
          {button('view-audit', '管理审计', 'history')}
          {button('refresh', '刷新', 'refresh')}
        </div>,
      )}
      <div id="external-services" aria-live="polite">
        正在读取本机授权状态…
      </div>
    </>
  )
}

function line(row, profile) {
  const available = row.matches && profile && ['unchecked', 'tcp_open'].includes(profile.health)
  return (
    <article className="record">
      <div className="between">
        <div className="inline">
          <strong translate="no">{row.name || row.id}</strong>
          {status(row.disabled ? '已停用' : '已启用', row.disabled ? 'muted' : 'ok')}
          {!row.matches && status(profile ? '授权不匹配' : '未确认授权', 'warn')}
          {row.protected && status('受管线路', 'muted')}
        </div>
        <div className="inline">
          {button('show-line', '查看线路', 'route', 'small', row.id)}
          {!row.protected &&
            available &&
            (row.disabled
              ? button('external-enable', labels.enable, 'play', 'small primary', row.id)
              : button('external-reload', labels.reload, 'refresh', 'small', row.id))}
          {!row.protected && !row.disabled && button('external-stop', labels.stop, 'pause', 'small', row.id)}
        </div>
      </div>
      <small>
        <code translate="no">{row.id}</code>
        {' · 配置 '}
        <code translate="no">{row.profile}</code>
        {' · '}
        {protocolName(row.protocol)}
        {' · '}
        {row.entries}
        {' 个入口'}
      </small>
    </article>
  )
}

function render(box, data) {
  const node = data.nodes.find(n => n.id === data.node)
  if (!node) {
    mountRegion(
      box,
      empty(
        'node',
        '暂无外置服务',
        '使用内置转发时可跳过。已有固定转发服务时，请在「节点配置」登记回环端口、协议和目标，等待节点确认。',
        <div className="inline">
          <HostLinks node="" group="source" />
          {button('view-nodes', '查看节点', 'node')}
        </div>,
      ),
    )
    return
  }
  const byName = new Map(data.profiles.map(p => [p.name, p]))
  const names = [...new Set([...byName.keys(), ...data.services.map(s => s.profile)])].sort()
  if (!names.includes(filter)) filter = ''
  const profiles = data.profiles.filter(p => !filter || p.name === filter)
  const rows = data.services.filter(v => !filter || v.profile === filter)
  const count = Math.max(1, Math.ceil(rows.length / pageSize))
  page = Math.max(0, Math.min(page, count - 1))
  const last = ui.state.jobs.find(j => j.actor === 'external:admin')
  mountRegion(
    box,
    <>
      {' '}
      <section className="surface block">
        <div className="between">
          {select(
            '入口节点',
            'external-node',
            data.nodes.map(n => [n.id, (n.name || n.id) + ' · ' + nodeLabel[n.state]]),
            node.id,
          )}
          {select('授权名称', 'external-profile', [['', '全部配置'], ...names.map(n => [n, n])], filter)}
          <div>
            {status(nodeLabel[node.state], node.state === 'ready' ? 'ok' : 'warn')}
            <small>
              {' 接收于 '}
              {stamp(node.seen)}
            </small>
          </div>
        </div>
        {node.state !== 'ready' &&
          notice(
            '当前没有有效授权状态。请核对节点版本、连接和本机私有文件权限。停用前请检查同节点的其他引用。',
            'warn',
          )}
        <HostLinks node={node.id} group="source" />
        <div className="between inventory">
          <h2>
            {'授权目录 · '}
            {profiles.length}
          </h2>
          {button('view-templates', '线路模板', 'layers', 'small')}
        </div>
        {profiles.map((p, index) => (
          <div key={index} className="inventory-row">
            <div className="inline">
              <strong translate="no">{p.name}</strong>
              {protocolName(p.protocol)}
              {status(...health[p.health])}
              {p.changed && status('本机授权已变更', 'warn')}
            </div>
            <div className="inline">
              <small>
                {'运行监听 '}
                {p.active}
              </small>
              {button('external-filter', '查看关联', 'link', 'small', p.name)}
            </div>
          </div>
        ))}
        <small>TCP 仅检查已获本机授权的回环端口，无法确认服务身份或实际落地。UDP 不发送探测报文。</small>
      </section>
      <section className="surface block inventory">
        <div className="between">
          <h2>
            {'关联线路 · '}
            {rows.length}
          </h2>
          {filter && button('external-filter', '清除筛选', 'close', 'small')}
        </div>
        {last && (
          <div className="between">
            <div className="inline">
              {'最近一次变更 '}
              {jobStatus(last)}
              <small>{stamp(last.updated_at)}</small>
            </div>
            {button('view-jobs', '查看作业', 'stack', 'small')}
          </div>
        )}
        {rows.length
          ? rows.slice(page * pageSize, (page + 1) * pageSize).map(row => line(row, byName.get(row.profile)))
          : notice(
              '在「线路模板」中选择本机传输服务，填写相同的授权名称和协议。沿用固定目标并单独核对允许来源后创建线路。',
            )}
        {count > 1 && (
          <div className="inline">
            {page > 0 && button('external-page', '上一页', 'back', 'small', '-1')}
            {page + 1}
            {' / '}
            {count}
            {page + 1 < count && button('external-page', '下一页', 'next', 'small', '1')}
          </div>
        )}
      </section>
    </>,
  )
  $('select[name="external-node"]', box).onchange = event =>
    guarded(async () => {
      chosen = event.target.value
      filter = ''
      page = 0
      await mount()
    })
  $('select[name="external-profile"]', box).onchange = event => choose(event.target.value)
}

async function mount() {
  const box = $('#external-services')
  if (!box) return
  const selection = chosen
  let data
  try {
    data = await request(resource + (selection ? '?node=' + encodeURIComponent(selection) : ''))
  } catch (error) {
    if (error.status !== 404 || !selection) throw error
    data = await request(resource)
  }
  if (!box.isConnected || selection !== chosen) return
  chosen = data.node
  box.directory = data
  render(box, data)
}

function choose(value) {
  filter = value
  page = 0
  turn(0)
}

function turn(step) {
  const box = $('#external-services')
  page += Number(step)
  render(box, box.directory)
}

async function preview(service_id, action) {
  const {revision} = $('#external-services').directory
  const plan = await request(resource + '/preview', {revision, service_id, action})
  const warning =
    action === 'enable'
      ? '将按现有来源范围开放以下入口。请先在本机核实服务身份和固定出口。'
      : action === 'stop'
        ? '将停用这条线路的全部入口并断开现有会话。外置进程仍由本机管理员维护。'
        : '将重新读取本机清单并替换这条线路的全部入口监听，现有会话会断开。请核对本机端口变更。'
  ask(
    '确认' + labels[action],
    <>
      {' '}
      {notice(warning, 'warn')}
      {details([
        ['线路', plan.service_id],
        ['授权名称', plan.profile],
        ['协议', protocolName(plan.protocol)],
        ['固定目标', plan.target],
        ['允许来源', accessName(plan)],
      ])}
      {plan.entries.map((e, index) => (
        <div key={index} className="record between">
          <code translate="no">
            {e.node}
            {' · '}
            {e.port}
          </code>
          {e.health && status(...health[e.health])}
        </div>
      ))}
      {plan.shared?.length > 0 &&
        notice(
          '以下线路共用已变更的回环端点，其相关监听也会重载并断开会话。' + plan.shared.join('、'),
          'warn',
        )}
      <small>
        {'目录版本 '}
        {plan.revision}
        {' · 预览有效至 '}
        {stamp(plan.expires_at)}
      </small>
    </>,
    '确认' + labels[action],
    async () => {
      await request(resource + '/apply', {ticket: plan.ticket, confirm: true})
      close()
      notify('已提交变更，请等待节点确认')
      await ui.refresh()
    },
  )
}

export default {
  id: 'external-services',
  label: '外置服务',
  group: '网络资源',
  icon: 'node',
  view,
  mount,
  actions: {
    'external-filter': choose,
    'external-page': turn,
    'external-enable': id => preview(id, 'enable'),
    'external-reload': id => preview(id, 'reload'),
    'external-stop': id => preview(id, 'stop'),
  },
}
