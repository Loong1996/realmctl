import {ListenerFields, listenerPayload, DockerNotice} from './channel-listeners.js'
import {request, ui, name} from './state.js'
import {title, status, details, icon, button, input, check, select, notice, size} from './ui.js'
import {open, close, notify} from './sheet.js'
import {t} from './console-preferences.js'
import {english} from './i18n-en.js'
import {securityLabels} from './security-records-en.js'

Object.assign(english, securityLabels)
const archive = '/security/records'
const channels = '/security/channels'
const kinds = {
  connection: '连接记录',
  lease: '端口归属',
  dispatch: '调度记录',
  change: '操作记录',
  gap: '采集缺口',
}
const phases = {
  open: '已建连',
  closed: '已结束',
  denied: '来源拒绝',
  limited: '限制拒绝',
  filtered: '策略拒绝',
  capacity: '容量限制',
  setup_failed: '协商失败',
  dial_failed: '连接失败',
}
const modeNames = {
  mtls: 'mTLS',
  wss: 'WSS · mTLS',
  tcp: 'TCP · SSH',
  http: 'HTTP Upgrade · SSH',
  https: 'HTTPS Upgrade · SSH',
}
const clock = at => (at ? new Date(at).toISOString().replace('T', ' ').replace('Z', '') : '—')
const local = ms => new Date(ms - new Date(ms).getTimezoneOffset() * 60000).toISOString().slice(0, 19)
const safe = x => <span translate="no">{x || '—'}</span>
function Act({onClick, children, glyph, primary = false, disabled = false, id}) {
  return (
    <button
      type="button"
      data-record-action={id}
      className={'btn small ' + (primary ? 'primary' : '')}
      onClick={onClick}
      disabled={disabled}
    >
      {glyph && icon(glyph)}
      {children}
    </button>
  )
}
function useStatus(path) {
  const [value, setValue] = React.useState(null)
  const [error, setError] = React.useState('')
  const generation = React.useRef(0)
  const reload = React.useCallback(async () => {
    const token = ++generation.current
    try {
      const data = await request(path)
      if (generation.current === token) {
        setValue(data)
        setError('')
      }
    } catch (e) {
      if (generation.current === token) setError(e.message)
    }
  }, [path])
  React.useEffect(() => {
    reload()
    return () => {
      generation.current++
    }
  }, [reload])
  return [value, error, reload]
}
function credentials() {
  return <>{check(t('我已核对操作范围并确认授权'), 'confirm', false)}</>
}
function approval(data) {
  if (!data.has('confirm')) throw new Error(t('请先核对并确认授权'))
  return {confirm: true}
}
export function AuditPlugin({policy: p, reload}) {
  const operate = () => {
    const action = p.installed ? 'uninstall' : 'install'
    const label = t(p.installed ? '卸载连接审计' : '安装连接审计')
    open({
      title: label,
      apply: label,
      danger: p.installed,
      body: (
        <>
          {notice(
            t(
              p.installed
                ? '保留已保存的记录，重新安装后可查阅。卸载期间暂停自动清理。'
                : '安装后默认关闭。请在审计中心选择采集节点和留存方式。',
            ),
          )}
          {credentials()}
        </>
      ),
      confirm: async d => {
        await request(archive, {action, reason: label, policy: p, ...approval(d)})
        close()
        await ui.refresh()
        window.dispatchEvent(new CustomEvent('configuration-saved', {detail: 'apps'}))
        await reload()
        notify(t(p.installed ? '已卸载，档案已保留' : '已安装，可在审计中心设置采集范围'))
      },
    })
  }
  return (
    <article className="record plugin-package" data-audit-plugin="">
      <div className="between">
        <div className="inline">
          {icon('lock')}
          <h2>{t('连接审计')}</h2>
          {status(t(!p.installed ? '未安装' : p.enabled ? '采集中' : '未采集'), p.enabled ? 'ok' : 'muted')}
        </div>
        <div className="actions">
          {p.installed && button('page', t('审计中心'), 'lock', 'small primary', 'security-records')}
          <Act id="plugin" disabled={p.enabled} primary={!p.installed} onClick={operate}>
            {t(p.installed ? '卸载' : '安装')}
          </Act>
        </div>
      </div>
      <p>{t('记录入口、IX 和指定落地的连接信息。支持集中归档和节点本地留存。')}</p>
      <small>
        {p.enabled
          ? t('卸载前请在审计中心停止采集。')
          : t('安装后默认关闭。请在审计中心选择采集节点和留存方式。')}
      </small>
    </article>
  )
}

function AuditScope({p}) {
  const [all, setAll] = React.useState(!p.nodes?.length && p.version > 0)
  const [modes, setModes] = React.useState({})
  return (
    <>
      <h3>{t('采集节点')}</h3>
      <label className="check">
        <input type="checkbox" name="all" checked={all} onChange={e => setAll(e.target.checked)} />
        <span>{t('全部节点，含未来接入的节点')}</span>
      </label>
      <small>{t('集中归档会上传记录。本地留存仅按需查询，节点损坏可能导致记录丢失。')}</small>
      <div className="sec-targets">
        {ui.state.catalog.nodes.map(n => {
          const local = p.local?.includes(n.id)
          const active = all || p.nodes?.includes(n.id)
          return (
            <div key={n.id}>
              <label className="field">
                <span>{safe(n.name || n.id)}</span>
                <select
                  name={'mode-' + n.id}
                  value={
                    all && modes[n.id] === 'off'
                      ? 'central'
                      : (modes[n.id] ?? (local ? 'local' : active ? 'central' : 'off'))
                  }
                  onChange={e => setModes({...modes, [n.id]: e.target.value})}
                >
                  {!all && <option value="off">{t('关闭')}</option>}
                  <option value="central">{t('集中归档')}</option>
                  <option value="local">{t('本地留存')}</option>
                </select>
              </label>
            </div>
          )
        })}
      </div>
    </>
  )
}
function purgeRecords(p, reload) {
  open({
    title: t('清除历史档案'),
    danger: true,
    apply: t('确认清除'),
    body: (
      <>
        {notice(t('清除所选位置的全部历史记录。保全中的记录会阻止清除。操作无法撤销。'), 'warn')}
        {select(t('存储位置'), 'where', [['', t('集中归档')], ...(p.local || []).map(id => [id, id])], '')}
        {input(t('输入 DELETE 确认'), 'ref', '', {required: true, pattern: 'DELETE'})}
        {input(t('事由'), 'reason', '', {required: true, minLength: 2, maxLength: 120})}
        {credentials()}
      </>
    ),
    confirm: async d => {
      await request(archive, {
        action: 'purge',
        ref: d.get('ref'),
        local: d.get('where'),
        reason: d.get('reason'),
        policy: p,
        ...approval(d),
      })
      close()
      notify(t('清理完成'))
      reload()
    },
  })
}
function editPolicy(info, reload) {
  const p = info.policy
  open({
    title: t('采集与留存'),
    wide: true,
    apply: t('保存设置'),
    body: (
      <>
        {notice(
          t(
            '只在有权处理的节点上启用。记录连接元数据和相关端口归属，不采集业务正文。停止后节点在下次同步或最长 60 秒后终止采集。',
          ),
          'warn',
        )}
        {check(t('启用连接审计'), 'enabled', p.enabled)}
        {input(
          t('留存月数'),
          'months',
          p.months,
          {type: 'number', min: 1, max: 60, step: 1, required: true},
          t('按 UTC 自然月计算。缩短期限会清理到期记录，保全中的记录除外。'),
        )}
        <AuditScope p={p} />
        {ui.state.catalog.services?.length > 0 && (
          <details className="fold">
            <summary>
              {t('限定采集线路')} · {p.services?.length || t('全部')}
            </summary>
            <small>{t('不勾选时包含所有线路。限定线路时跳过无法单独确认归属的共享监听。')}</small>
            <div className="checks sec-targets">
              {ui.state.catalog.services.map(v => (
                <label className="check" key={v.id}>
                  <input
                    type="checkbox"
                    name="service"
                    value={v.id}
                    defaultChecked={p.services?.includes(v.id)}
                  />
                  {safe(v.name || v.id)}
                </label>
              ))}
            </div>
          </details>
        )}
        <details className="fold">
          <summary>{t('高级设置')}</summary>
          {input(
            t('每节点上报限速（Kbps）'),
            'limit',
            p.limit_kbps || 0,
            {type: 'number', min: 0, max: 10000000},
            t('0 表示不限速。限速过低可能积压记录。'),
          )}
          {input(
            t('集中档案容量预警（GiB）'),
            'warn',
            p.warn_gib || 0,
            {type: 'number', min: 0, max: 10000000},
            t('达到设定值后提示，0 表示关闭预警。'),
          )}
        </details>
        {input(t('变更说明'), 'reason', '', {required: true, maxLength: 180})}
        {credentials()}
      </>
    ),
    confirm: async d => {
      const nodes = ui.state.catalog.nodes.map(n => n.id)
      const policy = {
        enabled: d.has('enabled'),
        nodes: d.has('all') ? [] : nodes.filter(id => ['central', 'local'].includes(d.get('mode-' + id))),
        local: nodes.filter(id => d.get('mode-' + id) === 'local'),
        services: d.getAll('service'),
        limit_kbps: +d.get('limit'),
        warn_gib: +d.get('warn'),
        months: +d.get('months'),
        version: p.version,
      }
      if (policy.enabled && !d.has('all') && !policy.nodes.length)
        throw new Error(t('请选择至少一个采集节点'))
      await request(archive, {action: 'policy', policy, reason: d.get('reason'), ...approval(d)})
      close()
      notify(t('审计设置已更新'))
      reload()
    },
  })
}

function listenerDialog(info, reload) {
  let v = info.listeners
  function Editor() {
    const [value, update] = React.useState(v)
    return (
      <ListenerFields
        value={value}
        onChange={next => {
          v = next
          update(next)
        }}
      />
    )
  }
  open({
    title: t('管理监听设置'),
    apply: t('保存设置'),
    body: (
      <>
        <Editor />
        {credentials()}
      </>
    ),
    confirm: async d => {
      if (!v.tcp.edited && !v.http.edited) {
        close()
        return
      }
      const saved = await request('/security/listeners', {...listenerPayload(v), ...approval(d)})
      close()
      notify(
        t(
          saved.docker?.busy
            ? '正在更新端口映射，面板将短暂断开。'
            : '监听已更新，节点仍使用原地址，需单独切换。',
        ),
      )
      reload()
    },
  })
}
function canSwitch(info, n) {
  const live = info.live?.[n.id]
  return live?.available ?? !!ui.state.nodes.find(v => v.id === n.id)?.drivers?.includes('secure-link-v1')
}
function channelHint(info, n, node, live, target) {
  const locked = {
    address: '本机已固定管理地址',
    mode: '本机已固定管理协议',
    proxy: '管理代理正在生效',
    relay: '请在管理中继中设置',
  }
  const failures = {
    dns: '域名解析失败',
    timeout: '连接超时，请检查端口映射和防火墙',
    refused: '连接被拒绝，请检查监听和端口映射',
    route: '网络不可达',
    handshake: '握手失败，请核对协议和目标端口',
    proof: '控制器核验失败',
    config: '管理地址配置无效',
    storage: '节点无法保存设置',
  }
  if (!canSwitch(info, n))
    return t(locked[live?.restriction] || (node?.enrolled ? '请升级节点或检查本机限制' : '等待节点接入'))
  if (!(live?.online ?? node?.online)) return t('离线')
  if (target && target.version !== live?.version) {
    if (live?.attempt === target.version && failures[live.failure])
      return t(failures[live.failure]) + ' · ' + t('保留原连接，将自动重试')
    return t('等待节点核验新地址')
  }
  return t(target ? '已确认' : '当前连接')
}
function channelDialog(info, n, reload) {
  const desired = n && info.desired[n.id]
  const targets = ui.state.catalog.nodes.filter(x => canSwitch(info, x))
  const port = info.listeners.tcp.address.split(':').at(-1)
  const suggestion = 'tcp://' + location.hostname + ':' + port
  open({
    title: t('独立管理地址'),
    apply: t('核对并下发'),
    body: (
      <>
        {n ? (
          <strong translate="no">{n.name || n.id}</strong>
        ) : (
          <>
            <strong>{t('选择要切换的节点')}</strong>
            <div className="checks sec-targets">
              {targets.map(v => (
                <label className="check" key={v.id}>
                  <input type="checkbox" name="target" value={v.id} />
                  {safe(v.name || v.id)}
                </label>
              ))}
            </div>
          </>
        )}
        {notice(
          t(
            '新地址必须连接同一控制器。节点先核验指纹并测试往返，失败时保留现有链路。只使用经授权的管理网络。',
          ),
        )}
        {input(
          t('目标管理地址'),
          'address',
          desired?.address || '',
          {maxLength: 300, autoComplete: 'off', placeholder: suggestion},
          t('连接到控制器的地址，不能填写 0.0.0.0。留空恢复原路径。'),
        )}
        <div className="actions">
          {info.tcp && (
            <Act
              onClick={e => {
                e.currentTarget.form.elements.address.value = suggestion
              }}
            >
              TCP · {port}
            </Act>
          )}
          <Act
            onClick={e => {
              e.currentTarget.form.elements.address.value = ''
            }}
          >
            {t('恢复原管理路径')}
          </Act>
        </div>
        <details className="fold">
          <summary>{t('高级设置')}</summary>
          <p>{t('支持 tcp://、http:// 或 https://。留空恢复原管理路径。')}</p>
        </details>
        {credentials()}
      </>
    ),
    confirm: async d => {
      await request(channels, {
        ...(n
          ? {node: n.id, version: desired?.version || 0}
          : {nodes: Object.fromEntries(d.getAll('target').map(id => [id, info.desired[id]?.version || 0]))}),
        address: d.get('address').trim(),
        ...approval(d),
      })
      close()
      notify(t('等待节点核验新地址'))
      reload()
    },
  })
}
function ChannelView() {
  const [info, error, reload] = useStatus(channels)
  React.useEffect(() => {
    const timer = setInterval(reload, info?.listeners?.docker?.busy ? 3000 : 12000)
    return () => clearInterval(timer)
  }, [reload, info?.listeners?.docker?.busy])
  return (
    <>
      {title(
        t('节点管理通道'),
        t('节点到控制器的连接独立于客户业务路径。'),
        <Act onClick={reload} glyph="refresh">
          {t('刷新')}
        </Act>,
      )}
      {error && notice(error, 'warn')}
      {info && (
        <section className="surface block sec-records">
          <div className="between">
            <h2>{t('管理监听')}</h2>
            <div className="actions">
              {button('page', t('管理通信'), 'pulse', 'small', 'management-traffic')}
              <Act
                id="listeners"
                disabled={info.listeners.docker?.busy}
                onClick={() => listenerDialog(info, reload)}
                primary
                glyph="edit"
              >
                {t('修改监听')}
              </Act>
            </div>
          </div>
          <div className="sec-strip">
            <div>
              <small>mTLS · TLS 1.3</small>
              <strong>
                {t('默认通道')} · {info.listeners.panel_port}
              </strong>
            </div>
            <div>
              <small>TCP · SSH</small>
              <strong>{info.tcp || t('未开启')}</strong>
            </div>
            <div>
              <small>TCP · {t('连接数')}</small>
              <strong>{info.listeners.tcp.connections}</strong>
            </div>
            <div>
              <small>TCP · {t('收发合计')}</small>
              <strong>{size(info.listeners.tcp.rx + info.listeners.tcp.tx)}</strong>
            </div>
          </div>
          <DockerNotice v={info.listeners} />
          {info.listeners.docker?.managed && (
            <small>
              {t('宿主机端口映射')} · mTLS {info.listeners.docker.panel} → {info.listeners.panel_port}
              {['tcp', 'http'].map(
                k =>
                  info.listeners[k].active && (
                    <span key={k}>
                      {' '}
                      · {k.toUpperCase()}{' '}
                      {info.listeners.docker[k + '_port']
                        ? t('已发布') + ' ' + info.listeners.docker[k + '_port']
                        : t('仅容器内监听')}
                    </span>
                  ),
              )}
            </small>
          )}
          {['tcp', 'http'].map(
            k =>
              info.listeners[k].enabled &&
              !info.listeners[k].active && (
                <div key={k}>
                  {notice(k.toUpperCase() + ' · ' + t('监听失败，请检查本机地址和端口占用。'), 'warn')}
                </div>
              ),
          )}
          <details className="fold">
            <summary>{t('高级设置')} · HTTP / HTTPS</summary>
            <p>
              HTTP Upgrade · SSH　{info.http || t('未开启')}　
              {size(info.listeners.http.rx + info.listeners.http.tx)}
            </p>
            <p>HTTPS Upgrade · SSH　{t('复用面板端口')}</p>
            <p>
              {t(
                '三种独立通道都使用 SSH 传输库加密，只允许节点管理消息。HTTP 和 HTTPS 入口需支持 WebSocket 升级。',
              )}
            </p>
            <p>{t('已固定本机地址、使用代理或中继、版本不支持时，无法在此切换。')}</p>
          </details>
          <div className="between">
            <small>{t('仅供节点接入。切换协议前请确认节点可以访问新地址。')}</small>
            <Act
              id="bulk-links"
              onClick={() => channelDialog(info, null, reload)}
              disabled={!ui.state.catalog.nodes.some(n => canSwitch(info, n))}
            >
              {t('批量设置地址')}
            </Act>
          </div>
          {ui.state.catalog.nodes.map(n => {
            const node = ui.state.nodes.find(v => v.id === n.id),
              live = info.live?.[n.id],
              target = info.desired[n.id]
            return (
              <div key={n.id} className="sec-channel">
                <div>
                  <strong>{safe(n.name || n.id)}</strong>
                  <small translate="no">{n.id}</small>
                </div>
                <div>
                  <strong>
                    {modeNames[live?.mode] || '—'}
                    {live?.latency_ms ? ' · ' + live.latency_ms + ' ms' : ''}
                  </strong>
                  <small>{live ? clock(live.seen) + ' UTC' : t('等待上报')}</small>
                </div>
                <div>
                  {safe(target?.address || t('使用节点设置'))}
                  <small>{channelHint(info, n, node, live, target)}</small>
                </div>
                <Act
                  id={'link-' + n.id}
                  onClick={() => channelDialog(info, n, reload)}
                  disabled={!canSwitch(info, n)}
                  glyph="edit"
                >
                  {t('设置地址')}
                </Act>
              </div>
            )
          })}
        </section>
      )}
    </>
  )
}

function detail(row, lookup) {
  const v = row.connection
  open({
    title: t(kinds[row.kind]) + ' · #' + row.seq,
    wide: true,
    body: (
      <div className="sec-detail">
        {v && (
          <div className="inline">
            {row.role === 'transit' && (
              <Act id="upstream" onClick={() => lookup(v, 'outgoing', v.peer, v.local)}>
                {t('匹配上游连接')}
              </Act>
            )}
            {row.role === 'entry' &&
              row.paths?.[0]?.ix &&
              !row.paths[0].mapping &&
              v.outbound &&
              v.remote && (
                <Act id="downstream" onClick={() => lookup(v, 'incoming', v.outbound, v.remote)}>
                  {t('匹配下一跳连接')}
                </Act>
              )}
          </div>
        )}
        {row.note && notice(row.note, 'warn')}
        {details([
          [t('开始时间') + ' UTC', clock(row.at_ms)],
          [
            t('结束时间') + ' UTC',
            row.kind === 'lease' && !row.until_ms
              ? t('当前分配')
              : v?.phase === 'open'
                ? t('本条为建连事件')
                : clock(row.until_ms),
          ],
          [t('接收时间') + ' UTC', clock(row.received_ms)],
          [t('节点'), safe(row.node)],
          [t('配置版本'), row.revision || '—'],
          ...(row.held ? [[t('保全编号'), safe(row.held)]] : []),
          ...(v
            ? [
                [t('会话编号'), safe(v.session)],
                [t('监听编号'), safe(v.listener)],
                [t('实际来源'), safe(v.peer)],
                [t('可信代理声明'), safe(v.declared)],
                [t('本机监听'), safe(v.local)],
                [t('本机出站'), safe(v.outbound)],
                [t('实际连接对端'), safe(v.remote)],
                [t('实际分支'), safe(v.branch)],
                [t('最近活动') + ' UTC', clock(v.last_ms)],
                [t('业务字节'), '↑ ' + (v.up || 0) + '  ↓ ' + (v.down || 0)],
              ]
            : []),
          ...(row.actor
            ? [
                [t('操作者'), safe(row.actor)],
                [t('操作'), safe(row.action)],
                [t('对象'), safe(row.object)],
              ]
            : []),
        ])}
        {(row.paths || []).map((p, i) => (
          <div key={i}>
            <h3>{t('当时的线路配置')}</h3>
            {details([
              [t('入口'), safe(p.entry + ' · ' + p.public)],
              [t('线路'), safe(p.label + ' · ' + p.service)],
              [t('所属账户'), safe(p.account)],
              [t('订阅编号'), safe(p.subscription)],
              [t('套餐'), safe(p.plan)],
              ['IX', safe([p.ix, p.ix_endpoint].filter(Boolean).join(' · '))],
              [t('商家映射'), safe(p.mapping)],
              [t('指定落地'), safe(p.target)],
              [t('当时的前置白名单'), safe(p.fronts?.join(' · '))],
            ])}
          </div>
        ))}
        {notice(
          t('端口分配和来源地址只能说明使用线索。共享出口、NAT 或用户自备前置时，需要结合其他记录核对。'),
        )}
      </div>
    ),
  })
}
const num = n => Number(n || 0).toLocaleString()
const category = v => Object.entries(v).map(([k, s]) => [k, t(s)])
function AuditView() {
  const [info, error, reload] = useStatus(archive)
  const [busy, setBusy] = React.useState(false)
  const [storage, setStorage] = React.useState('')
  const [result, setResult] = React.useState()
  const generation = React.useRef(0)
  const form = React.useRef(null)
  function reset() {
    generation.current++
    setBusy(false)
    setResult(null)
  }
  React.useEffect(() => {
    const hide = () => {
      if (document.hidden) {
        reset()
        form.current?.reset()
        if (document.querySelector('#sheet .sec-detail')) close()
      }
    }
    document.addEventListener('visibilitychange', hide)
    return () => {
      generation.current++
      document.removeEventListener('visibilitychange', hide)
    }
  }, [])
  async function query(filter, reason, history = []) {
    if (storage && !ui.state.nodes.some(n => n.id === storage && n.online)) {
      notify(t('该节点离线，恢复连接后才能查询本地记录。'), true)
      return
    }
    const g = ++generation.current
    setBusy(true)
    try {
      const res = await request(archive, {action: 'search', local: storage, filter, reason})
      if (g === generation.current) setResult({...res, filter, reason, history})
    } catch (e) {
      if (g === generation.current) notify(e.message, true)
    } finally {
      if (g === generation.current) setBusy(false)
    }
  }
  function neighbor(v, leg_side, leg_from, leg_to) {
    close()
    query(
      {
        from: v.start_ms - 5000,
        until: v.start_ms + 20000,
        protocol: v.protocol,
        kind: 'connection',
        leg_side,
        leg_from,
        leg_to,
      },
      result.reason,
    )
  }
  function submit(e) {
    e.preventDefault()
    const d = new FormData(form.current)
    const f = {
      from: new Date(d.get('from')).getTime(),
      until: d.get('until') ? new Date(d.get('until')).getTime() : Date.now() + 1,
      port: Number(d.get('port')),
    }
    for (const k of [
      'kind',
      'ip',
      'service',
      'account',
      'node',
      'ix',
      'protocol',
      'phase',
      'session',
      'case',
      'actor',
      'action',
    ])
      if (d.get(k)?.trim()) f[k] = d.get(k).trim()
    query(f, d.get('reason'))
  }
  function protect(row) {
    const action = row.held ? 'release' : 'hold'
    open({
      title: t(row.held ? '解除保全' : '保全记录') + ' · #' + row.seq,
      apply: t('确认'),
      body: (
        <>
          {notice(t('仅处理所选事件。保全后跳过自动清理，解除时须填写原保全编号。'))}
          {input(t('保全编号'), 'ref', '', {required: true, maxLength: 100, autoComplete: 'off'})}
          {input(t('事由'), 'reason', result.reason, {required: true, maxLength: 180})}
          {credentials()}
        </>
      ),
      confirm: async d => {
        await request(archive, {
          action,
          ref: d.get('ref'),
          reason: d.get('reason'),
          ids: [row.seq],
          local: storage,
          ...approval(d),
        })
        close()
        reload()
        query(result.filter, result.reason, result.history)
      },
    })
  }
  function exportRows() {
    const filter = {...result.filter}
    delete filter.before
    open({
      title: t('导出调查记录'),
      apply: t('生成并下载'),
      body: (
        <>
          {notice(t('将导出上次查询的全部匹配项，最多 5000 条。包内含完整地址，请妥善保管。'), 'warn')}
          {details([
            [t('起始时间') + ' UTC', clock(filter.from)],
            [t('截至时间') + ' UTC', clock(filter.until)],
          ])}
          <code translate="no">{JSON.stringify(filter)}</code>
          {input(t('调查编号'), 'ref', '', {required: true, maxLength: 100, autoComplete: 'off'})}
          {input(t('事由'), 'reason', result.reason, {required: true, maxLength: 180})}
          {credentials()}
        </>
      ),
      confirm: async d => {
        const pkg = await request(archive, {
          action: 'export',
          local: storage,
          ref: d.get('ref'),
          reason: d.get('reason'),
          filter,
          ...approval(d),
        })
        const b = Uint8Array.from(atob(pkg.file), c => c.charCodeAt(0))
        const url = URL.createObjectURL(new Blob([b], {type: 'application/zip'}))
        const a = document.createElement('a')
        a.href = url
        a.download = 'HopAxis-Audit-' + Date.now() + '.zip'
        a.click()
        setTimeout(() => URL.revokeObjectURL(url), 30000)
        close()
        open({
          title: t('已生成导出包'),
          body: (
            <>
              {details([
                [t('记录数'), pkg.count],
                ['SHA-256', safe(pkg.sha256)],
              ])}
            </>
          ),
        })
      },
    })
  }
  const p = info?.policy,
    summary = info?.summary
  return (
    <>
      {title(
        t('审计中心'),
        t('按连接、端口和生效时间核对入口到指定落地的路径。'),
        <div className="actions">
          <Act onClick={reload} glyph="refresh">
            {t('刷新')}
          </Act>
          <Act
            id="settings"
            primary
            glyph="settings"
            disabled={!info}
            onClick={() =>
              editPolicy(info, () => {
                reset()
                reload()
              })
            }
          >
            {t('采集与留存')}
          </Act>
        </div>,
      )}
      {error && notice(error, 'warn')}
      {info && (
        <div className="sec-records">
          <section className="surface block">
            <div className="between">
              <div className="inline">
                <h2>{t('连接档案')}</h2>
                {status(t(p.enabled ? '采集中' : '未采集'), p.enabled ? 'ok' : 'muted')}
              </div>
              <small>
                {t('留存月数')} · {p.months}
              </small>
            </div>
            {p.warn_gib > 0 &&
              summary.bytes >= p.warn_gib * 2 ** 30 &&
              notice(t('集中档案已达到容量预警值。'), 'warn')}
            {Object.values(info.sources).some(x => x.fault || x.queued >= 800 || x.delay_ms > 30000) &&
              notice(t('节点存储异常或补报积压，请展开查看。'), 'warn')}
            {info.fault && notice(t('审计库暂不可用或历史同步失败，请检查磁盘与权限。'), 'warn')}
            <div className="sec-strip">
              {[
                [t('归档记录'), num(summary.total)],
                [t('采集节点'), p.enabled ? p.nodes?.length || t('全部') : '—'],
                [t('保全中'), num(summary.held)],
                [t('缺口事件'), num(summary.gaps)],
              ].map(([a, b]) => (
                <div key={a}>
                  <small>{a}</small>
                  <strong>{b}</strong>
                </div>
              ))}
            </div>
            <div className="between">
              <small>
                {t(info.remote ? '独立审计服务器' : '控制器本机')} · {size(summary.bytes || 0)}
                {summary.earliest && summary.latest - summary.earliest >= 60000
                  ? ' · ' +
                    t('预计 30 天') +
                    ' ' +
                    size((summary.bytes * 2592000000) / (summary.latest - summary.earliest))
                  : ''}
              </small>
              {!p.enabled && p.version > 0 && (
                <Act
                  id="purge"
                  onClick={() =>
                    purgeRecords(p, () => {
                      reset()
                      reload()
                    })
                  }
                >
                  {t('清除历史档案')}
                </Act>
              )}
            </div>
            <details className="fold">
              <summary>{t('节点覆盖与补报')}</summary>
              {ui.state.catalog.nodes.map(n => {
                const s = info.sources[n.id],
                  eligible = ui.state.nodes.find(v => v.id === n.id)?.drivers?.includes('connection-audit-v1')
                return (
                  <div className="sec-channel" key={n.id}>
                    <div>
                      {safe(n.name || n.id)}
                      <small>{t(p.local?.includes(n.id) ? '本地留存' : '集中归档')}</small>
                    </div>
                    <small>
                      {!eligible
                        ? t('未授权或版本不支持')
                        : !p.enabled || (p.nodes?.length && !p.nodes.includes(n.id))
                          ? t('未采集')
                          : s && Date.now() - s.at < 60000
                            ? t('近期有回执')
                            : t('等待上报')}
                    </small>
                    <small>{s ? clock(s.at) + ' UTC' : '—'}</small>
                    <small>
                      {s?.local ? size(s.bytes || 0) : t('待补报批次') + ' ' + (s?.queued ?? '—')}
                      {s && (
                        <>
                          <br />
                          {t('已上传')} {size(s.sent || 0)} · {Math.ceil((s.delay_ms || 0) / 1000)} s
                        </>
                      )}
                      {s?.fault && status(t('写入失败'), 'bad')}
                    </small>
                  </div>
                )
              })}
              <small>
                {t('仅覆盖受支持的用户态转发。商家内部、系统内核转发与指定落地之后的连接不在采集范围内。')}
              </small>
            </details>
          </section>
          <section className="surface block">
            <div className="between">
              <h2>{t('调查检索')}</h2>
              {p.local?.length > 0 && (
                <label className="field">
                  <span>{t('存储位置')}</span>
                  <select
                    value={storage}
                    onChange={e => {
                      setStorage(e.target.value)
                      reset()
                    }}
                  >
                    <option value="">{t('集中归档')}</option>
                    {p.local.map(id => (
                      <option value={id} key={id}>
                        {t('本地留存')} · {id}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {button('view-audit', t('最近的管理操作'), 'history', 'small')}
            </div>
            {!p.version ? (
              notice(t('尚未建立连接档案。启用前请确认采集依据、节点范围和留存期限。'))
            ) : (
              <>
                <form className="sec-query" key={p.version} autoComplete="off" ref={form} onSubmit={submit}>
                  <div className="sec-fields">
                    {input(t('起始时间（本地）'), 'from', local(Date.now() - 86400000), {
                      type: 'datetime-local',
                      step: 1,
                      required: true,
                    })}
                    {input(t('截至时间（留空为现在）'), 'until', '', {type: 'datetime-local', step: 1})}
                    {select(t('记录类型'), 'kind', [['', t('全部')], ...category(kinds)], '')}
                    {input('IP', 'ip', '', {placeholder: 'IPv4 / IPv6'})}
                    {input(t('端口'), 'port', '', {type: 'number', min: 1, max: 65535})}
                    {!storage && input(t('节点 ID'), 'node')}
                    {!storage && input(t('账户 ID'), 'account')}
                    {!storage && input(t('线路 ID'), 'service')}
                  </div>
                  <details className="fold">
                    <summary>{t('IX、会话与保全条件')}</summary>
                    <div className="sec-fields">
                      {!storage && input(t('IX 或映射 ID'), 'ix')}
                      {input(t('会话编号'), 'session')}
                      {select(
                        t('协议'),
                        'protocol',
                        [
                          ['', t('全部')],
                          ['tcp', 'TCP'],
                          ['udp', 'UDP'],
                        ],
                        '',
                      )}
                      {select(t('连接阶段'), 'phase', [['', t('全部')], ...category(phases)], '')}
                      {input(t('保全编号'), 'case')}
                      {!storage && input(t('操作者'), 'actor')}
                      {!storage && input(t('操作代码'), 'action')}
                    </div>
                  </details>
                  <div className="sec-query-line">
                    {input(t('查询事由'), 'reason', '', {
                      required: true,
                      minLength: 2,
                      maxLength: 180,
                      placeholder: t('如工单编号或事件说明'),
                    })}
                    <button className="btn primary" type="submit" disabled={busy}>
                      {icon('search')}
                      {t('查询')}
                    </button>
                    <Act
                      onClick={() => {
                        reset()
                        form.current.reset()
                      }}
                    >
                      {t('清空')}
                    </Act>
                  </div>
                  <small>
                    {t(
                      '查询和导出会留下操作记录。IP 与端口匹配记录中的任一关联地址或端口，结果时间均为 UTC。',
                    )}
                  </small>
                </form>
                {result && (
                  <div className="sec-results">
                    {result.filter.leg_side &&
                      notice(
                        <>
                          {t(
                            '相邻连接候选，仅按协议、时间和两端地址匹配。NAT 或时钟误差会影响结果。重新提交上方表单可返回原查询。',
                          )}{' '}
                          {safe(result.filter.leg_from + ' → ' + result.filter.leg_to)}
                        </>,
                        'warn',
                      )}
                    <div className="between">
                      <h3>
                        {t('本页记录')} · {result.rows.length}
                      </h3>
                      <Act
                        id="export"
                        glyph="download"
                        disabled={!result.rows.length || busy}
                        onClick={exportRows}
                      >
                        {t('导出调查记录')}
                      </Act>
                    </div>
                    {!result.rows.length && notice(t('未找到匹配记录。请核对时间、授权范围和采集缺口。'))}
                    {result.rows.map(r => {
                      const v = r.connection,
                        path = r.paths?.[0]
                      return (
                        <article key={r.seq} className="sec-row">
                          <div>
                            <strong>{t(kinds[r.kind])}</strong>
                            <small translate="no">
                              #{r.seq} · {clock(r.at_ms)}
                            </small>
                            {r.held && status(t('保全中'), 'warn')}
                          </div>
                          <div>
                            <strong translate="no">
                              {v
                                ? v.peer + ' → ' + v.local
                                : path
                                  ? path.public + ' → ' + path.target
                                  : r.action || r.note}
                            </strong>
                            <small translate="no">
                              {[r.node, path?.service, path?.account, path?.ix, r.actor, r.action && r.object]
                                .filter(Boolean)
                                .join(' · ')}
                            </small>
                            {r.note && r.kind !== 'gap' && <small>{r.note}</small>}
                          </div>
                          <div>
                            {v ? (
                              <>
                                <strong>
                                  {v.protocol.toUpperCase()} · {t(phases[v.phase])}
                                </strong>
                                <small>
                                  ↑ {size(v.up || 0)} · ↓ {size(v.down || 0)}
                                </small>
                              </>
                            ) : r.kind === 'lease' ? (
                              t(r.until_ms ? '已回收或变更' : '当前分配')
                            ) : r.kind === 'gap' ? (
                              num(r.lost)
                            ) : null}
                          </div>
                          <div className="actions">
                            <Act id="inspect" onClick={() => detail(r, neighbor)}>
                              {t('详情')}
                            </Act>
                            <Act id="preserve" onClick={() => protect(r)}>
                              {t(r.held ? '解除保全' : '保全')}
                            </Act>
                          </div>
                        </article>
                      )
                    })}
                    <div className="between">
                      <Act
                        disabled={busy || !result.history.length}
                        onClick={() =>
                          query(
                            {...result.filter, before: result.history.at(-1)},
                            result.reason,
                            result.history.slice(0, -1),
                          )
                        }
                      >
                        {t('上一页')}
                      </Act>
                      <Act
                        disabled={busy || !result.more}
                        onClick={() =>
                          query({...result.filter, before: result.rows.at(-1).seq}, result.reason, [
                            ...result.history,
                            result.filter.before || 0,
                          ])
                        }
                      >
                        {t('下一页')}
                      </Act>
                    </div>
                  </div>
                )}
              </>
            )}
          </section>
        </div>
      )}
    </>
  )
}
export const securityRecords = {
  id: 'security-records',
  label: '审计中心',
  group: '安全与审计',
  icon: 'lock',
  view: AuditView,
}
export const secureChannels = {
  id: 'secure-channels',
  label: '节点管理通道',
  group: '节点运维',
  icon: 'link',
  view: ChannelView,
}
