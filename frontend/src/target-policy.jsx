import {mountRegion} from './react-root.js'
import {$, $$, title, input, button, notice, status, select, empty, stamp} from './ui.js'
import {t} from './i18n.js'
import {ui, request} from './state.js'
import {open, ask, close, notify} from './sheet.js'

const resource = '/target-policy'
const kind = {
  method: '转发方式',
  primary: '主目标',
  alternate: '备用目标',
  mapping: '商家映射',
  resolution: '域名可用范围（需重新确认出口限制）',
}
const actions = {stop: '停用', restore: '恢复', set: '保存名单', retry: '重试联动', keep: '改为人工停用'}
const modes = [
  ['manual', '手动审核'],
  ['ordinary', '自动联动普通线路'],
  ['managed', '自动联动普通线路和托管线路'],
]
const mode = data => (data.managed ? 'managed' : data.automatic ? 'ordinary' : 'manual')
const modeLabel = data => modes.find(([value]) => value === mode(data))[1]
const states = {
  pending: '下发中',
  rolling_back: '回退中',
  failed: '已失败并回退',
  partial: '部分成功',
  succeeded: '已完成',
  skipped: '已跳过',
  unknown: '待核对',
}
const pageSize = 40

function methodNames(data, list) {
  return list?.map(id => t(data.method_options?.find(v => v.id === id)?.label || id)) || []
}
function methodPanel(data) {
  if (!data.method_options?.length) return ''
  const disabled = new Set(data.disabled_methods)
  const section = (key, label) => (
    <>
      {' '}
      <h3>{label}</h3>
      <div className="fields">
        {data.method_options
          .filter(v => v.id.startsWith(key + '/'))
          .map((v, index) => (
            <label key={index} className="check">
              <input
                type="checkbox"
                name="block_method"
                defaultValue={v.id ?? ''}
                defaultChecked={!!disabled.has(v.id)}
              />
              <span>{t(v.label)}</span>
            </label>
          ))}
      </div>
    </>
  )
  return (
    <details className="fold" open={!!disabled.size} id="method-options">
      <summary>全站停用转发方式</summary>
      <p>
        勾选要停用的项目。只要命中其中一项，系统就会阻止新建、修改、启用和购买。双协议线路同时受 TCP 和 UDP
        限制。
      </p>
      {section('driver', '转发内核')}
      {section('mode', '隧道与路径')}
      {section('protocol', '业务协议')}
    </details>
  )
}
function view() {
  return (
    <>
      {' '}
      {title(
        '禁止转发目标',
        '全局按主机和端口精确匹配。保存名单后，新建、修改和启用线路都会检查主目标、备用目标和商家映射。',
        button('refresh', '刷新', 'refresh'),
      )}
      <div id="target-policy" aria-live="polite">
        正在核对转发目标…
      </div>
    </>
  )
}

function service(row, editable = false) {
  const action = row.action
  return (
    <article className="record">
      <div className="between">
        <div className="inline">
          {editable && action && (
            <input
              type="checkbox"
              defaultValue={row.id ?? ''}
              data-target-action={action ?? ''}
              aria-label={actions[action] + ' ' + (row.name || row.id)}
            />
          )}
          <strong translate="no">{row.name || row.id}</strong>
          {row.name && <small translate="no">{row.id}</small>}
          {row.disabled
            ? status(row.automatic ? '联动已停用' : row.stopped ? '策略已停用' : '原已停用', 'muted')
            : status('已启用', row.hits?.length ? 'bad' : 'ok')}
          {row.protected && status('受保护', 'warn')}
          {row.planned
            ? status('将' + actions[row.planned], row.planned === 'stop' ? 'warn' : 'ok')
            : row.skip
              ? status('本次跳过', 'warn')
              : action === 'restore' && status('可恢复', 'ok')}
        </div>
        {editable && (
          <div className="inline">
            {row.automatic && !row.protected && button('target-keep', actions.keep, 'lock', 'small', row.id)}
            {action &&
              button(
                'target-one',
                '预览' + actions[action],
                action === 'stop' ? 'pause' : 'play',
                'small',
                row.id,
              )}
          </div>
        )}
      </div>
      <small>
        {'主目标　'}
        <code translate="no">{row.target}</code>
      </small>
      {row.hits?.map(hit => (
        <div>
          {hit.kind === 'resolution' ? t('需复核域名可能解析的目标') : '命中' + kind[hit.kind]}
          {'　'}
          <code translate="no">{hit.target}</code>
        </div>
      ))}
      {row.cleared?.map(hit => (
        <div>
          {hit.kind === 'resolution' ? t('已解除域名可能解析的目标') : '解除' + kind[hit.kind]}
          {'　'}
          <code translate="no">{hit.target}</code>
        </div>
      ))}
      {row.skip ? <small>{row.skip}</small> : row.protected && !row.planned && <small>{row.protected}</small>}
    </article>
  )
}

function summary(list) {
  const active = list.filter(row => row.hits?.length && !row.disabled)
  const protectedCount = active.filter(row => row.protected).length
  const recoverable = list.filter(row => row.action === 'restore').length
  return (
    <div className="inline">
      {status('已启用且命中 ' + active.length, active.length ? 'bad' : 'ok')}
      {status('其中受保护 ' + protectedCount, protectedCount ? 'warn' : 'muted')}
      {status('可恢复 ' + recoverable, recoverable ? 'ok' : 'muted')}
    </div>
  )
}

function addresses(label, targets) {
  if (!targets?.length) return ''
  return (
    <label className="field">
      <span>
        {label}
        {' · '}
        {targets.length}
      </span>
      <textarea translate="no" readOnly spellCheck="false" rows={Math.min(6, targets.length)}>
        {targets.join('\n')}
      </textarea>
    </label>
  )
}

function lastRun(last) {
  if (!last) return ''
  const skipped = Object.entries(last.skipped || {})
  const changes = Object.entries(last.actions || {})
  return (
    <section className="surface block" id="target-last">
      <div className="between">
        <h2>最近一次联动</h2>
        {status(
          states[last.state] || '待核对',
          last.state === 'succeeded' ? 'ok' : last.state === 'failed' ? 'bad' : 'warn',
        )}
      </div>
      <small>
        {'名单版本 '}
        {last.version}
        {' · 下发 '}
        {changes.length}
        {' 条 · 跳过 '}
        {skipped.length}
        {' 条'}
      </small>
      {last.job && (
        <>
          {' '}
          <div>
            {'作业 '}
            <code translate="no">{last.job}</code>
          </div>
          <small>
            {last.state === 'rolling_back' || last.state === 'failed' ? '回退确认' : '节点确认'}{' '}
            {last.completed}
            {' / '}
            {last.total}
            {last.node && (
              <>
                {' '}
                {' · 等待 '}
                <code translate="no">{last.node}</code>
              </>
            )}
          </small>
        </>
      )}
      {notice(last.advice, last.state === 'succeeded' ? '' : 'warn')}
      {last.error && <p translate="no">{last.error}</p>}
      {addresses(
        '跳过原因',
        skipped.map(([id, reason]) => id + ' · ' + reason),
      )}
      {!!changes.length && (
        <details className="fold">
          <summary>查看本次下发</summary>
          {addresses(
            '线路及操作',
            changes.map(([id, action]) => id + ' · ' + actions[action]),
          )}
        </details>
      )}
    </section>
  )
}

async function mount() {
  const box = $('#target-policy')
  if (!box) return
  const data = await request(resource)
  if (!box.isConnected) return
  box.report = data
  const rows = data.services
  mountRegion(
    box,
    <>
      {' '}
      <section className="surface block">
        <div className="between">
          <h2>
            {'禁止列表 · '}
            {data.targets.length}
          </h2>
          {button('target-edit', '编辑名单', 'edit', 'primary small')}
        </div>
        <small>
          {'名单版本 '}
          {data.version}
          {' · 目录版本 '}
          {data.revision}
        </small>
        {data.method_options?.length > 0 && (
          <>
            {' '}
            <div className="between">
              <strong>全站转发方式</strong>
              {button('method-edit', '设置转发方式', 'settings', 'small')}
            </div>
            {data.disabled_methods?.length
              ? addresses('全站已停用', methodNames(data, data.disabled_methods))
              : notice('所有转发方式均可按权限使用。')}
          </>
        )}
        {data.targets.length ? (
          addresses('当前禁止的目标', data.targets)
        ) : (
          <p>名单为空。可添加域名、IPv4 或带方括号的 IPv6 地址和端口。</p>
        )}
        {data.automatic ? (
          <>
            {' '}
            <div className="between">
              {status(modeLabel(data), 'warn')}
              {!['pending', 'rolling_back'].includes(data.last?.state) &&
                rows.some(
                  row => (row.automatic && !row.hits?.length) || (!row.disabled && row.hits?.length),
                ) &&
                button('target-retry', '预览重试', 'refresh', 'small')}
            </div>
            {notice(
              '确认名单变更后按预览下发。重试会重新审核全部仍启用的命中线路和已解除限制的联动停用线路。',
              'warn',
            )}
          </>
        ) : (
          notice(
            '保存名单不会自动停用或恢复线路。现有连接仍可能转发，请核对下方命中记录，再单独确认停用。',
            'warn',
          )
        )}
      </section>
      {lastRun(data.last)}
      <section className="surface block">
        <h2>线路审核</h2>
        {summary(rows)}
        {!rows.length ? (
          empty('target', '暂无待处理线路', '命中名单、由策略停用及可恢复的线路会显示在这里。')
        ) : (
          <>
            {' '}
            <div className="fields">
              {input('查找线路或目标', 'target_search', '', {
                type: 'search',
                placeholder: '线路名、ID 或目标地址',
                autoComplete: 'off',
              })}
              {select(
                '处理状态',
                'target_filter',
                [
                  ['', '全部'],
                  ['stop', '可停用'],
                  ['restore', '可恢复'],
                  ['protected', '受保护'],
                  ['disabled', '已停用'],
                ],
                '',
              )}
            </div>
            <div id="target-results"></div>
          </>
        )}
      </section>
    </>,
  )
  if (!rows.length) return
  const search = $('[name=target_search]', box)
  const filter = $('[name=target_filter]', box)
  const results = $('#target-results', box)
  let page = 0
  function render() {
    const q = search.value.trim().toLowerCase()
    const state = filter.value
    const found = rows.filter(
      row =>
        (!state ||
          (state === 'protected'
            ? row.protected
            : state === 'disabled'
              ? row.disabled
              : row.action === state)) &&
        (!q ||
          [row.id, row.name, row.target, ...(row.hits || []).map(h => h.target)].some(v =>
            v.toLowerCase().includes(q),
          )),
    )
    const items = found.slice(page * pageSize, (page + 1) * pageSize)
    const pages = Math.max(1, Math.ceil(found.length / pageSize))
    mountRegion(
      results,
      <>
        {' '}
        <div className="between">
          <small>
            {'共 '}
            {found.length}
            {' 条 · 第 '}
            {page + 1}
            {' / '}
            {pages}
            {' 页'}
          </small>
          <div className="inline">
            {page > 0 && button('target-page', '上一页', 'back', 'small', -1)}
            {page + 1 < pages && button('target-page', '下一页', 'next', 'small', 1)}
          </div>
        </div>
        {items.some(v => v.action) && (
          <div className="between">
            <label className="check">
              <input type="checkbox" name="target_all" />
              选择本页可操作的线路
            </label>
            <div className="inline" id="target-batch"></div>
          </div>
        )}
        {items.map(row => service(row, true))}
        {!items.length && notice('没有匹配的线路。')}
      </>,
    )
    const all = $('[name=target_all]', results)
    const checks = $$('[data-target-action]', results)
    if (!all) return
    const update = () => {
      const checked = checks.filter(el => el.checked)
      all.checked = checks.length === checked.length
      all.indeterminate = !!checked.length && !all.checked
      mountRegion(
        $('#target-batch', results),
        ['stop', 'restore'].map(action => {
          const count = checked.filter(el => el.dataset.targetAction === action).length
          return (
            count > 0 &&
            button(
              'target-selected',
              '预览' + actions[action] + ' · ' + count,
              action === 'stop' ? 'pause' : 'play',
              'small',
              action,
            )
          )
        }),
      )
    }
    all.onchange = () => {
      for (const el of checks) el.checked = all.checked
      update()
    }
    for (const el of checks) el.onchange = update
  }
  search.oninput = filter.onchange = () => {
    page = 0
    render()
  }
  box.turn = step => {
    page += step
    render()
  }
  render()
}

function edit(showMethods = false) {
  const data = $('#target-policy').report
  open({
    title: '编辑禁止列表',
    apply: '预览名单变更',
    body: (
      <>
        {' '}
        {methodPanel(data)}
        <label className="field">
          <span>每行一个主机和端口，最多 4096 项</span>
          <textarea
            name="targets"
            rows="10"
            translate="no"
            autoCapitalize="off"
            spellCheck="false"
            placeholder={'example.org:443\n192.0.2.10:8080\n[2001:db8::10]:443'}
          >
            {data.targets.join('\n')}
          </textarea>
          <small>
            域名忽略大小写和末尾的点。仅匹配填写的主机和端口，不解析 DNS，不支持通配符、CIDR 或端口范围。
          </small>
        </label>
        {notice('删除一行即可解除该目标的限制。留空并确认将清空整份名单。')}
        {select('保存时的处理方式', 'target_mode', modes, mode(data))}
        <p>
          自动联动会停用新命中的线路。解除最后一项限制时，仅恢复由联动停用、原配置与授权仍有效的线路。切回手动后，已停用的线路保持停用。
        </p>
        {notice(
          '授权托管线路将同时处理订阅、自助和按量线路。暂停期间订阅期限继续计算，计费授权保留。请在下一步核对实际动作。',
          'warn',
        )}
      </>
    ),
    confirm: form =>
      preview(data, {
        action: 'set',
        disabled_methods: data.method_options?.length ? form.getAll('block_method') : undefined,
        targets: form
          .get('targets')
          .split(/\r?\n/)
          .map(s => s.trim())
          .filter(Boolean),
        automatic: ['ordinary', 'managed'].includes(form.get('target_mode')),
        managed: form.get('target_mode') === 'managed',
      }),
  })
  const options = $('#method-options')
  if (showMethods === true && options) options.open = true
}

function selectServices(action, id) {
  const box = $('#target-policy')
  const data = box.report
  if (id) action = data.services.find(v => v.id === id).action
  const services = id
    ? [id]
    : $$('[data-target-action]:checked', box)
        .filter(el => el.dataset.targetAction === action)
        .map(el => el.value)
  return preview(data, {action, services})
}

async function preview(data, command) {
  const p = await request(resource + '/preview', {revision: data.revision, version: data.version, ...command})
  const action = command.action
  const editing = action === 'set'
  const automatic = (editing || action === 'retry') && p.automatic
  const planned = p.services.filter(row => row.planned)
  const hasRules = p.targets.length || p.disabled_methods?.length
  const label = editing
    ? automatic
      ? hasRules
        ? '保存并联动'
        : '清空并联动'
      : hasRules
        ? '保存名单'
        : '清空名单'
    : action === 'retry' || action === 'keep'
      ? actions[action]
      : actions[action] + ' ' + p.services.length + ' 条线路'
  const warning = automatic
    ? '名单立即生效。下发将中断停用线路的全部入口，恢复会重新开放入口。跳过或回退的线路维持原状，仍可能转发。'
    : action === 'keep'
      ? '将取消自动恢复资格。移出名单后该线路仍会保持停用，需在转发线路中手动启用。'
      : editing
        ? '只更新全局名单。已启用的命中线路仍在转发，需另行停用。解除限制后线路也会保持停用。'
        : action === 'stop'
          ? '所选线路的所有入口都将停用，包括未命中的目标。现有连接可能中断。'
          : '将重新开放下列线路的入口。请确认分配到的端口及访问范围。'
  ask(
    '确认' + label,
    <>
      {' '}
      {notice(warning, 'warn')}
      {editing && (
        <>
          {' '}
          {addresses('停用转发方式', methodNames(p, p.suspended))}
          {addresses('重新允许的转发方式', methodNames(p, p.resumed))}
          {addresses('新增禁止', p.added)}
          {addresses('解除禁止', p.removed)}
        </>
      )}
      {automatic ? (
        <>
          {' '}
          <h3>{modeLabel(p)}</h3>
          <div className="inline">
            {status('将停用 ' + planned.filter(row => row.planned === 'stop').length, 'warn')}
            {status('将恢复 ' + planned.filter(row => row.planned === 'restore').length, 'ok')}
            {status('跳过 ' + p.services.filter(row => row.skip).length, 'muted')}
          </div>
          {!planned.length && notice('本次没有可下发的线路。')}
        </>
      ) : (
        editing && (
          <>
            {' '}
            <h3>保存后的线路状态</h3>
            {summary(p.services)}
          </>
        )
      )}
      {!!p.nodes?.length && (
        <small>
          {'涉及节点 · '}
          <span translate="no">{p.nodes.join('、')}</span>
        </small>
      )}
      {p.services.length > 40 ? (
        <label className="field">
          {'审核线路 · '}
          {p.services.length}
          <textarea rows="12" readOnly translate="no">
            {p.services
              .map(v =>
                [
                  v.id,
                  v.name,
                  v.disabled ? '已停用' : '已启用',
                  v.planned ? '将' + actions[v.planned] : v.skip ? '跳过 · ' + v.skip : v.protected,
                  ...(v.hits || []).map(h => kind[h.kind] + ' ' + h.target),
                  ...(v.cleared || []).map(h => '解除 ' + h.target),
                ]
                  .filter(Boolean)
                  .join(' · '),
              )
              .join('\n')}
          </textarea>
        </label>
      ) : (
        p.services.map(v => service(v))
      )}
      {p.changes?.length && (
        <details className="fold" open>
          <summary>
            {'监听变更 · '}
            {p.changes.length}
          </summary>
          {p.changes.map((line, index) => (
            <p key={index} translate="no">
              {line}
            </p>
          ))}
        </details>
      )}
      <small>
        {'预览有效至 '}
        {stamp(p.expires_at)}
      </small>
    </>,
    '确认' + label,
    async () => {
      const result = await request(resource + '/apply', {ticket: p.ticket})
      close()
      notify(
        action === 'keep'
          ? '已改为人工停用'
          : automatic && result.last
            ? '联动结果 · ' + states[result.last.state]
            : editing
              ? '已更新禁止列表，线路状态未变'
              : result.status === 'succeeded'
                ? '线路变更已完成'
                : '已提交作业，请等待节点确认',
      )
      await ui.refresh()
    },
  )
}

export default {
  id: 'target-policy',
  label: '禁止转发目标',
  group: '转发管理',
  icon: 'lock',
  view,
  mount,
  actions: {
    'method-edit': () => edit(true),
    'target-edit': edit,
    'target-one': id => selectServices('', id),
    'target-selected': action => selectServices(action),
    'target-retry': () => preview($('#target-policy').report, {action: 'retry'}),
    'target-keep': id => preview($('#target-policy').report, {action: 'keep', services: [id]}),
    'target-page': step => $('#target-policy').turn(Number(step)),
  },
}
