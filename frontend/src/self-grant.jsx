import {input, notice, check, select} from './ui.js'
import {t} from './i18n.js'
import './selfservice-en.js'

// Translate only built-in options. Account names and operator aliases use
// the regular select helper and must always retain the original spelling.
export function enumSelect(label, name, items, selected) {
  return (
    <label className="field">
      <span>{label}</span>
      <select name={name} defaultValue={selected}>
        {items.map(([value, text], index) => (
          <option key={index} value={value ?? ''} data-i18n="">
            {text}
          </option>
        ))}
      </select>
    </label>
  )
}

const list = value =>
  String(value || '')
    .split(/[,，\n]/)
    .map(s => s.trim())
    .filter(Boolean)
const aliases = {templates: '线路模板', destinations: '固定落地'}
const number = (label, name, value, max, min = 1) =>
  input(label, name, value, {
    type: 'number',
    step: '1',
    inputMode: 'numeric',
    min: min,
    max: max,
    required: true,
  })
export const modes = [
  ['fixed', '仅固定落地'],
  ['custom', '仅自定义落地'],
  ['both', '固定和自定义均可'],
]
export const protocols = [
  ['tcp', 'TCP'],
  ['udp', 'UDP'],
  ['both', 'TCP + UDP'],
]
export const strategies = [
  ['failover', '主备'],
  ['round_robin', '轮询'],
  ['random', '随机'],
  ['ip_hash', '来源 IP 哈希'],
]

export function grantFields(g = {}, catalog = {}, prefix = '', product = false, reserve = 0) {
  const key = field => prefix + field
  const access = (catalog.access_groups || []).map(v => [v.id, v.label || v.name])
  function options(kind) {
    const entries = catalog[kind] || []
    return (
      <section className="self-options" data-self-options={kind ?? ''}>
        <h3 data-i18n="">{aliases[kind]}</h3>
        {!entries.length &&
          notice(t(kind === 'templates' ? '请先创建线路模板。' : '本模式需要至少一项固定落地。'), 'warn')}
        {entries.map((item, i) => {
          const current = g[kind]?.find(x => x.id === item.id)
          const narrow = g.restrictions?.find(x => x.template === item.id)
          return (
            <div key={i} className="self-option">
              <div className="fields">
                <label className="check">
                  <input type="checkbox" name={key(kind)} defaultValue={i ?? ''} defaultChecked={!!current} />
                  <span data-i18n-skip="">
                    {item.label || item.name || item.id}
                    {' · '}
                    {item.id}
                  </span>
                </label>
                <input type="hidden" name={key(kind + 'Ref' + i)} defaultValue={item.id ?? ''} />
                {input('公开别名', key(kind + i), current?.label, {maxLength: '60', spellCheck: 'false'})}
              </div>
              {kind === 'templates' && (
                <details className="self-narrow fold">
                  <summary>本模板的附加限制</summary>
                  <small data-i18n="">附加限制只会缩小账户授权，留空沿用授权。</small>
                  {enumSelect(
                    '模板可用协议',
                    key('narrowMode' + i),
                    [['', '沿用授权'], ...protocols],
                    narrow?.protocols?.[0] || '',
                  )}
                  <div data-self-custom="">
                    {input('模板允许的 IP 或 CIDR', key('narrowIP' + i), narrow?.addresses?.join(','))}
                    {input('模板允许的目标端口', key('narrowPorts' + i), narrow?.ports)}
                  </div>
                </details>
              )}
            </div>
          )
        })}
      </section>
    )
  }
  return (
    <section className="self-grant" data-self-prefix={prefix ?? ''}>
      <div className="fields">
        {enumSelect('目标模式', key('destination_mode'), modes, g.destination_mode || 'fixed')}
        {number('规则上限（含已停用）', key('limit'), g.templates?.length ? (g.limit ?? 1) : 1, 5000, 0)}
        {product && number('连续保留端口数', 'self_product_reserve', reserve, 65535, 0)}
        {number('起始端口', key('first'), g.first || '', 65535)}
        {number('结束端口', key('last'), g.last || '', 65535)}
      </div>
      {product ? (
        <small data-i18n="">
          规则上限填 0 不限条数。连续保留填 0 按实时空闲分配，其他值会为每份订阅在全部入口预留同一段端口。
        </small>
      ) : (
        <small data-i18n="">规则上限填 0 表示本授权不限条数，仍受账户、端口池和系统容量限制。</small>
      )}
      <div className="self-checks">
        {check('允许手动选择入口端口', key('manual'), g.manual || !g.destination_mode)}
        {check('允许自动分配入口端口', key('auto'), g.auto)}
        {check('允许随机选号与换号', key('random'), g.random)}
      </div>
      <small data-i18n="">自动取首个空闲端口，编辑时优先保号。只勾随机即可禁止手填和自动取首个。</small>
      <h3 data-i18n="">可用协议</h3>
      <div className="self-checks">
        {protocols.map(([value, label]) =>
          check(label, key('allow_' + value), !g.protocols?.length || g.protocols.includes(value)),
        )}
      </div>
      <div data-self-custom="">
        <div className="fields">
          {enumSelect(
            '允许的目标地址',
            key('address_mode'),
            [
              ['allow', '仅明确允许的 IP 或 CIDR'],
              ['group', '使用访问规则组'],
              ['public', '安全策略允许的公网 IP'],
            ],
            g.address_mode || 'allow',
          )}
          {input(
            '目标端口范围',
            key('target_ports'),
            g.target_ports,
            {placeholder: '443,8443,9000-9010', maxLength: '2048'},
            '目标端口独立于入口端口。',
          )}
        </div>
        <div data-self-access="">
          {select(
            t('落地访问规则组'),
            key('target_access_group'),
            [['', t('请选择规则组')], ...access],
            g.target_access_group || '',
          )}
          {!access.length && notice(t('请先到「线路与策略 → 访问控制」新建规则组。'), 'warn')}
          <small>
            {t('仅允许规则组命中的安全公网地址。客户填写域名时，仍须授权下方域名并核验全部解析地址。')}
          </small>
        </div>
        <div data-self-list="">
          {input(
            '允许的 IP 或 CIDR',
            key('addresses'),
            g.addresses?.join(','),
            {spellCheck: 'false'},
            '用英文逗号分隔。拒绝私网、回环、管理端点和保留地址。',
          )}
        </div>
        <div className="fields">
          {number('每条规则最多目标数', key('max_targets'), g.max_targets || 1, 11)}
          {input(
            '域名及其子域名（可选）',
            key('domains'),
            g.domains?.join(','),
            {spellCheck: 'false'},
            '留空禁用域名。实际拨号节点须验证全部解析结果。',
          )}
        </div>
      </div>
      {notice(t('公开别名对用户可见，请勿填写内部地址、主机编号或密钥。'))}
      {options('templates')}
      {options('destinations')}
      <details className="fold self-permissions">
        <summary>单独授权与使用限制</summary>
        {check(
          '允许规则覆盖向目标发送的 PROXY Protocol',
          key('allow_proxy'),
          g.allow_proxy,
          '只支持获权 TCP 规则，不改变入口接收与可信来源。',
        )}
        {check('允许自测本人规则', key('allow_test'), g.allow_test)}
        {check(
          '允许使用另行授权的网络测试台',
          key('allow_looking_glass'),
          g.allow_looking_glass,
          '还须单独授予主机访问范围。',
        )}
        {!product && (
          <>
            {' '}
            {input(
              '授权到期时间（选填）',
              key('expires_at'),
              g.expires_at,
              {placeholder: '2027-12-31T23:59:59+08:00'},
              '须包含时区，留空长期有效。',
            )}
            <div className="fields">
              {number(
                prefix === 'pay_' ? '分配前上传上限（Mbit/s）' : '单入口上传上限（Mbit/s）',
                key('up'),
                g.up || 0,
                1000000,
                0,
              )}
              {number(
                prefix === 'pay_' ? '分配前下载上限（Mbit/s）' : '单入口下载上限（Mbit/s）',
                key('down'),
                g.down || 0,
                1000000,
                0,
              )}
              {number(
                '授权共享额度（字节）',
                key('quota'),
                g.limits?.quota_bytes || 0,
                Number.MAX_SAFE_INTEGER,
                0,
              )}
              {enumSelect(
                '计量方向',
                key('direction'),
                [
                  ['total', '双向合计'],
                  ['upload', '上传'],
                  ['download', '下载'],
                  ['max', '较大方向'],
                ],
                g.limits?.direction || 'total',
              )}
              {number('扣量倍率（千分数）', key('multiplier'), g.limits?.multiplier_milli || 1000, 1000000)}
              {enumSelect(
                '重置周期',
                key('reset'),
                [
                  ['never', '不重置'],
                  ['daily', '每日'],
                  ['weekly', '每周'],
                  ['monthly', '每月'],
                ],
                g.limits?.reset || 'never',
              )}
              {number('每月重置日（UTC）', key('reset_day'), g.limits?.reset_day || 1, 31)}
            </div>
            <small data-i18n="">限速与额度填 0 表示不额外限制。已有账户和套餐限制仍生效。</small>
          </>
        )}
      </details>
    </section>
  )
}

export function bindGrant(section) {
  const name = field => section.dataset.selfPrefix + field
  const field = key => section.querySelector('[name="' + name(key) + '"]')
  function sync() {
    const mode = field('destination_mode').value
    const custom = mode !== 'fixed'
    const visible = (selector, enabled) => {
      for (const el of section.querySelectorAll(selector)) {
        el.hidden = !enabled
        for (const input of el.querySelectorAll('input,select,textarea')) input.disabled = !enabled
      }
    }
    visible('[data-self-options="destinations"]', mode !== 'custom')
    visible('[data-self-custom]', custom)
    visible('[data-self-list]', custom && field('address_mode').value === 'allow')
    visible('[data-self-access]', custom && field('address_mode').value === 'group')
    field('target_access_group').required = custom && field('address_mode').value === 'group'
    field('target_ports').required = custom
    field('addresses').required = custom && field('address_mode').value === 'allow'
    for (const el of section.querySelectorAll('.self-option')) {
      const selected = el.querySelector('input[type=checkbox]').checked && !el.hidden
      const alias = el.querySelector('input[maxlength="60"]')
      alias.required = selected
      if (section.dataset.selfPrefix === 'sp_') alias.closest('label').hidden = !selected
      const more = el.querySelector('details')
      if (more) more.hidden = !selected
    }
  }
  section.addEventListener('change', sync)
  sync()
  return sync
}

export function readGrant(form, prefix = '', product = false) {
  const data = form instanceof FormData ? form : new FormData(form)
  const text = key => String(data.get(prefix + key) || '').trim()
  const pick = key => data.has(prefix + key)
  const indices = key => data.getAll(prefix + key)
  const options = kind => indices(kind).map(i => ({id: text(kind + 'Ref' + i), label: text(kind + i)}))
  const mode = text('destination_mode')
  const grant = {
    destination_mode: mode,
    first: +text('first'),
    last: +text('last'),
    limit: +text('limit'),
    templates: options('templates'),
    destinations: mode === 'custom' ? [] : options('destinations'),
    manual: pick('manual'),
    auto: pick('auto'),
    random: pick('random'),
    allow_proxy: pick('allow_proxy'),
    allow_test: pick('allow_test'),
    allow_looking_glass: pick('allow_looking_glass'),
    protocols: protocols.map(([k]) => k).filter(k => pick('allow_' + k)),
  }
  if (!grant.templates.length) throw new Error(t('请至少选择一个线路模板。'))
  if (!grant.manual && !grant.auto && !grant.random) throw new Error(t('请至少选择一种入口端口分配方式。'))
  if (!grant.protocols.length) throw new Error(t('请至少授权一种协议。'))
  if (mode !== 'custom' && !grant.destinations.length) throw new Error(t('本模式需要至少一项固定落地。'))
  if (mode !== 'fixed')
    Object.assign(grant, {
      address_mode: text('address_mode'),
      target_ports: text('target_ports'),
      addresses: list(text('addresses')),
      max_targets: +text('max_targets'),
      domains: list(text('domains')),
    })
  if (grant.address_mode === 'group') {
    grant.target_access_group = text('target_access_group')
    if (!grant.target_access_group) throw new Error(t('请选择规则组'))
  }
  grant.restrictions = indices('templates')
    .map(i => ({
      template: text('templatesRef' + i),
      addresses: list(text('narrowIP' + i)),
      ports: text('narrowPorts' + i),
      protocols: list(text('narrowMode' + i)),
    }))
    .filter(r => r.addresses.length || r.ports || r.protocols.length)
  if (!product) {
    grant.expires_at = text('expires_at')
    grant.up = +text('up')
    grant.down = +text('down')
    if (+text('quota'))
      grant.limits = {
        quota_bytes: +text('quota'),
        direction: text('direction'),
        multiplier_milli: +text('multiplier'),
        reset: text('reset'),
        reset_day: text('reset') === 'monthly' ? +text('reset_day') : 0,
      }
  }
  return grant
}
