import {mountRegion} from './react-root.js'
import {$, title, input, makeID, button, select, notice, status, empty} from './ui.js'
import {request} from './localized-request.js'
import {open, ask, close, notify} from './sheet.js'
import {t} from './i18n.js'
import {grantFields, bindGrant, readGrant} from './self-grant.js'
import {openRule, sourceCard} from './self-editor.js'
import {waiting, feedback, confirmRule, ruleGrid, bindRuleGrid, copyAddresses} from './self-list.js'

import {resetUsage} from './self-usage.js'
import {offers, offerEditor} from './self-metered.js'
const path = '/selfservice'
let selected,
  state,
  catalog,
  serial = 0,
  timer
document.addEventListener(
  'click',
  event => {
    if (event.target.closest('#batch-protected [data-do=page][data-id=selfservice]')) {
      const owner = $('#batch [name=filterOwner]')?.value
      if (owner && !owner.startsWith('owner/')) selected = owner
    }
  },
  true,
)
function view() {
  return (
    <>
      {' '}
      {title(
        '自助转发',
        '分配客户可用的线路与落地权限，查看规则和实际入口。',
        button('self-admin-refresh', '刷新', 'refresh'),
      )}
      <section className="surface block" id="self-admin">
        正在读取账户…
      </section>
    </>
  )
}
async function mount() {
  clearTimeout(timer)
  const box = $('#self-admin'),
    token = ++serial
  if (!box) return
  const list = await request(path)
  if (!box.isConnected || token !== serial) return
  if (!list.accounts.length) {
    mountRegion(box, empty('people', '暂无账户', '请先在用户与套餐中创建账户。'))
    return
  }
  const user = list.accounts.find(a => a.id === selected) || list.accounts[0]
  selected = user.id
  const data = await request(path + '?account=' + encodeURIComponent(selected))
  if (!box.isConnected || token !== serial) return
  if (data.revision !== list.revision) throw new Error(t('资源目录已更新，请刷新'))
  catalog = list
  state = data
  const {grant: g, rules} = data
  const busy = waiting(data)
  mountRegion(
    box,
    <>
      {' '}
      <div className="self-account">
        {select(
          '选择账户',
          'self-account',
          list.accounts.map(a => [a.id, a.email + (a.enabled ? '' : ' · ' + t('账户已停用'))]),
          selected,
        )}
        <div className="actions">
          {!busy && !!rules.length && button('self-admin-reset', '重置用量', 'refresh', 'plain')}
          {user.enabled && !busy && button('self-admin-edit', '配置授权', 'settings', 'primary')}
          {g.enabled && !busy && button('self-admin-disable', '禁用授权', 'lock')}
          {g.enabled && !busy && button('self-admin-revoke', '撤权并停用', 'pause', 'plain red')}
        </div>
      </div>
      <div className="between self-heading">
        <div className="inline">
          <h3 data-i18n="">资源授权</h3>
          {!g.enabled
            ? status('未授权', 'muted')
            : data.valid
              ? status('已授权', 'ok')
              : status('需重新核对', 'warn')}
        </div>
        {user.enabled &&
          !busy &&
          data.sources.some(s => s.valid && s.remaining > 0) &&
          button('self-admin-create', '代建只读规则', 'add', 'small')}
      </div>
      <div className="self-sources">
        {data.sources.filter(s => s.valid || s.expired || s.used).map(src => sourceCard(src, true))}
      </div>
      {feedback(data)}
      {!g.enabled &&
        rules.some(r => r.source === 'manual' && !r.disabled) &&
        notice(t('授权已关闭，仍有运行中的规则。请停用或回收。'), 'warn')}
      <div className="between self-heading">
        <h3 data-i18n="">现有规则</h3>
        {!!rules.length && !busy && (
          <div className="actions">
            {rules.some(r => !r.disabled) && button('self-admin-stop', '全部停用', 'pause', 'small')}
            {button('self-admin-delete', '全部回收', 'trash', 'small')}
          </div>
        )}
      </div>
      {ruleGrid(data, true)}
      {offers(data, true)}
    </>,
  )
  bindRuleGrid(box, data, true)
  $('[name=self-account]', box).onchange = e => {
    selected = e.target.value
    state = null
    mountRegion(box, t('正在读取授权…'))
    mount().catch(err => notify(err.message, true))
  }
  if (busy)
    timer = setTimeout(() => {
      if (box.isConnected) mount().catch(e => notify(e.message, true))
    }, 1800)
}
async function save({account, version, revision}, payload) {
  if (selected !== account) throw new Error(t('已切换账户，请重新核对。'))
  const result = await request(path, {account, version, revision, ...payload})
  close()
  notify(t(result.status === 'pending' ? '已提交，请等待节点确认' : '已保存'))
  await mount()
}
function edit() {
  const snapshot = state,
    list = catalog
  open({
    title: t('配置授权') + ' · ' + list.accounts.find(a => a.id === snapshot.account).email,
    apply: '保存并授权',
    wide: true,
    body: (
      <>
        {' '}
        {grantFields(snapshot.grant, list)}
        {snapshot.grant.allow_proxy && notice(t('撤回 PROXY 权限后，已有规则将恢复模板设置。'))}
      </>
    ),
    confirm: d => save(snapshot, {action: 'grant', grant: readGrant(d)}),
  })
  bindGrant($('#sheet .self-grant'))
}
async function confirmAction(action, text, message) {
  const snapshot = state
  const preview =
    action === 'revoke'
      ? await request(path, {
          account: snapshot.account,
          version: snapshot.version,
          revision: snapshot.revision,
          action,
          preview: true,
        })
      : null
  const affected = preview ? snapshot.rules.filter(v => preview.rules.includes(v.id)) : snapshot.rules
  ask(
    t(text),
    <>
      {' '}
      <strong data-i18n-skip="">{catalog.accounts.find(a => a.id === snapshot.account).email}</strong>
      {notice(t(message), 'warn')}
      {preview && (
        <>
          {' '}
          <p>
            {t('涉及规则')} {preview.count}
            {' · '}
            {t('正在运行')} {preview.active}
          </p>
          {affected.map((v, index) => (
            <p key={index} data-i18n-skip="">
              {v.name}
              {' · '}
              {v.port}
            </p>
          ))}
        </>
      )}
    </>,
    t('确认') + ' ' + t(text),
    () => save(snapshot, {action}),
  )
}
const actions = {
  'self-admin-rule-date': id => {
    const snapshot = state,
      rule = snapshot.rules.find(v => v.id === id),
      key = makeID('date')
    open({
      title: '补录创建日期 · ' + rule.name,
      apply: '保存',
      body: (
        <>
          {' '}
          {input('创建时间（含时区）', 'display_date', rule.created || '', {
            placeholder: '2026-01-01T12:00:00+08:00',
          })}
          {notice('仅用于展示，不改动原始创建记录、期限、用量、账单或审计历史。留空恢复原始日期。')}
        </>
      ),
      confirm: d =>
        save(snapshot, {action: 'display_date', id, key, display_date: d.get('display_date').trim()}),
    })
  },
  'self-admin-reset': () => resetUsage(state, save),
  'self-offer': id => offerEditor(state, catalog, id, save),
  'self-admin-refresh': mount,
  'self-admin-edit': edit,
  'self-admin-create': () => openRule(state, null, save, {admin: true}),
  'self-admin-rule-edit': id => openRule(state, id, save, {admin: true}),
  'self-admin-rule-address': (id, btn) => copyAddresses(state, id, btn),
  ...Object.fromEntries(
    ['stop', 'start', 'restart', 'delete'].map(action => [
      'self-admin-rule-' + action,
      id => confirmRule(state, action, id, save),
    ]),
  ),
  'self-admin-disable': () =>
    confirmAction(
      'disable',
      '禁用授权',
      '禁止新建、修改和启用。已提交的下发会继续执行，已有规则需另行停用或回收。',
    ),
  'self-admin-revoke': () =>
    confirmAction('revoke', '撤权并停用', '撤回此账户手动授权并停止相关规则。订阅和按量权益不受影响。'),
  'self-admin-stop': () =>
    confirmAction('stop_all', '全部停用', '将中断该账户全部自助转发。需由管理员解除强制停用。'),
  'self-admin-delete': () =>
    confirmAction('delete_all', '全部回收', '将永久删除该账户所有自助规则。若需禁止再次创建，请先禁用授权。'),
}
export default {
  id: 'selfservice',
  label: '自助转发',
  group: '账户与计费',
  icon: 'route',
  view,
  mount,
  actions,
}
