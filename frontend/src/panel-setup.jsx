import {$, button, icon, notice, details, status, stamp, setPageLoading} from './ui.js'
import {ui, request} from './state.js'
import {close, guarded} from './sheet.js'
import {panelHTTPS, approvalFields, approval} from './panel-tls.js'
import {ListenerFields, listenerPayload, rebuild} from './channel-listeners.js'
import {t, setLanguage, setTheme} from './i18n.js'
import {
  previewSetupLayout,
  setupLanguage,
  useLanguage,
  windowsDesktop,
  windowsFit,
  windowScale,
  setWindowsFit,
  classicAccent,
  setClassicAccent,
} from './console-preferences.js'
import './panel-setup-en.js'
import {importRecovery} from './recovery.js'

// Completed installations only need to resume an unconfirmed HTTPS trial.
// New installations render the wizard before mounting any dashboard page.
export async function panelWelcome() {
  const state = ui.state
  try {
    const setup = await request('/setup/status')
    if (setup.trial && state === ui.state && !ui.editing) await panelHTTPS()
  } catch {
    // A temporary status failure must not interrupt an existing installation.
  }
}

const steps = ['欢迎使用', '管理员安全', '面板设置', '节点通信', '功能选择', '完成设置']
const titles = [
  '欢迎使用 HopAxis',
  '保护管理员账号',
  '设置站点与管理入口',
  '选择节点管理通道',
  '选择使用场景',
  '完成设置',
]
const engines = {sqlite: 'SQLite', mysql: 'MySQL', postgres: 'PostgreSQL'}
const personalApps = ['observe']
const presets = [
  ['personal', '个人自用', '管理节点、线路和 IX 中转', personalApps],
  [
    'business',
    '商业运营',
    '用户、套餐、续费、订阅和工单',
    ['commerce', 'accounting', 'tickets', 'bulletins', 'notifications', 'observe'],
  ],
]
const layouts = [
  ['classic', '经典主题', '/assets/logo.svg'],
  ['qinglan', '青岚渡', '/assets/qinglan.svg'],
]
const brandArt = layout => layouts.find(v => v[0] === layout)?.[2] || layouts[0][2]
const zoneName = zone => zone || t('跟随浏览器时区')

async function readSetup() {
  const setup = await request('/setup/status')
  if (setup.trial) return {setup}
  const [panel, db, catalog, listeners] = await Promise.all([
    request('/panel/status'),
    request('/database/health'),
    request('/apps'),
    request('/security/listeners'),
  ])
  if (db.health.code !== 'ok') throw new Error(db.health.advice)
  const apps = catalog.apps.filter(a => a.id !== 'connection-audit')
  const missing = new Set((catalog.native || []).filter(item => item.state !== 'ready').map(item => item.id))
  const available = apps.filter(
    a => catalog.status[a.id] === 'enabled' || ![a.id, ...(a.requires || [])].some(id => missing.has(id)),
  )
  return {setup, panel, db, catalog, listeners, apps, available}
}

function Choice({label, hint, selected, onSelect, children, disabled = false}) {
  return (
    <button
      type="button"
      className="ps-choice"
      aria-pressed={selected}
      disabled={disabled}
      onClick={onSelect}
    >
      {children}
      <span>
        <strong>{t(label)}</strong>
        {hint && <small>{t(hint)}</small>}
      </span>
      {selected && icon('done')}
    </button>
  )
}

const accents = [
  ['冰川蓝', '#0959bc', '#9ac7ff'],
  ['靛青', '#4647b8', '#b7b6ff'],
  ['鸢尾紫', '#7837b4', '#d4acff'],
  ['玫瑰红', '#af2862', '#ffb1cf'],
  ['琥珀橙', '#a24207', '#ffc299'],
  ['松石绿', '#007052', '#82e3c3'],
  ['湖水青', '#006980', '#88deef'],
]
function Appearance({choice, patch}) {
  const [, refresh] = React.useReducer(n => n + 1, 0)
  const current = accents.find(v => v[1] === classicAccent()) || accents[0]
  React.useEffect(() => {
    window.addEventListener('resize', refresh)
    return () => window.removeEventListener('resize', refresh)
  }, [])
  const [appearance, mode] = React.useState(ui.theme || 'system')
  return (
    <>
      <p>{t('先确认语言与默认主题。安装后可随时在系统设置中调整。')}</p>
      <div className="fields">
        <div className="field">
          <span>{t('语言')}</span>
          <SetupLanguage />
        </div>
        <div className="field">
          <span>{t('外观')}</span>
          <div className="ps-language">
            {['system', 'light', 'dark'].map((key, i) => (
              <button
                key={key}
                type="button"
                aria-pressed={appearance === key}
                onClick={() => {
                  setTheme(key)
                  mode(key)
                }}
              >
                {t(['跟随系统', '浅色', '深色'][i])}
              </button>
            ))}
          </div>
        </div>
      </div>
      <div className="ps-options" role="group" aria-label={t('默认主题')}>
        {layouts.map(([id, label, art]) => (
          <Choice
            key={id}
            label={label}
            selected={choice.layout === id}
            onSelect={() => {
              patch({layout: id})
              if (id === 'qinglan') setClassicAccent()
            }}
          >
            <img src={art} width="40" height="40" alt="" />
          </Choice>
        ))}
      </div>
      {choice.layout === 'classic' && (
        <div className="ps-swatches">
          {accents.map(([name, c, d]) => (
            <button
              type="button"
              key={c}
              aria-label={t(name)}
              title={t(name)}
              style={{background: c}}
              aria-pressed={current[1] === c}
              onClick={() => {
                setClassicAccent(c, d)
                refresh()
              }}
            >
              {current[1] === c ? icon('done') : null}
            </button>
          ))}
          <small>{t(current[0])}</small>
        </div>
      )}
      {windowsDesktop && (
        <div className="ps-scaling">
          <label>
            {t('Windows 显示缩放')}
            <small>{t('仅对当前浏览器生效。')}</small>
          </label>
          <div className="ps-language">
            {[true, false].map(v => (
              <button
                type="button"
                key={String(v)}
                aria-pressed={v === windowsFit}
                onClick={() => {
                  setWindowsFit(v)
                  refresh()
                }}
              >
                {t(v ? '原始大小' : '跟随系统')} {v ? 100 : Math.round(windowScale() * 100)}%
              </button>
            ))}
          </div>
        </div>
      )}
      <small>{t('语言与明暗外观保存在此浏览器。站点已有发布主题时，优先显示已发布的主题。')}</small>
    </>
  )
}

function FirstFactor({otp, onEnabled, onError, pending}) {
  const [pair, update] = React.useState(null)
  const [codes, setCodes] = React.useState(null)
  const [busy, setBusy] = React.useState(false)
  React.useEffect(() => {
    pending(!!pair || busy)
    return () => pending(false)
  }, [pair, busy, pending])
  async function handle(code) {
    if (busy) return
    setBusy(true)
    onError('')
    try {
      if (!code) {
        update(await request('/admin/factor/setup', {first_setup: true}))
        return
      }
      const response = await request('/admin/factor/enable', {ticket: pair.ticket, otp: code})
      update(null)
      setCodes(response.recovery)
      onEnabled(true)
    } catch (e) {
      onError(t(e.message))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="ps-factor">
      <div className="between">
        <strong>{t('绑定验证器')}</strong>
        {otp ? (
          status(t('已开启'), 'ok')
        ) : (
          <button
            type="button"
            className="btn small"
            disabled={busy}
            onClick={() => {
              if (pair) {
                update(null)
                onError('')
              } else handle()
            }}
          >
            {t(pair ? '稍后绑定' : '设置验证器')}
          </button>
        )}
      </div>
      {!otp && !pair && <small>{t('两步验证可稍后开启，不影响继续安装。')}</small>}
      {pair && (
        <div className="ps-pair">
          <svg
            role="img"
            aria-label={t('验证器二维码')}
            viewBox={'0 0 ' + pair.matrix.length + ' ' + pair.matrix.length}
            shapeRendering="crispEdges"
          >
            <path
              d={pair.matrix
                .flatMap((row, y) => row.map((b, x) => (b ? 'M' + x + ' ' + y + 'h1v1h-1z' : '')))
                .join('')}
            />
          </svg>
          <div>
            <p>{t('扫码后输入一次动态码即可绑定。')}</p>
            <details>
              <summary>{t('手动添加')}</summary>
              <code>{pair.secret}</code>
            </details>
            <input
              aria-label={t('6 位动态码')}
              inputMode="numeric"
              maxLength={6}
              placeholder={t('6 位动态码')}
              autoComplete="one-time-code"
              disabled={busy}
              onChange={e => {
                const v = e.target.value.trim()
                if (/^[0-9]{6}$/.test(v)) {
                  e.target.value = ''
                  handle(v)
                }
              }}
            />
            <button className="btn plain small" type="button" disabled={busy} onClick={() => handle()}>
              {t('刷新二维码')}
            </button>
          </div>
        </div>
      )}
      {codes && (
        <>
          <p>{t('请单独保存以下一次性恢复码，仅显示一次。')}</p>
          <textarea readOnly rows="4" value={codes.join('\n')} onFocus={e => e.target.select()} />
        </>
      )}
    </div>
  )
}
function Password({value, onChange, required}) {
  const field = (label, key) => (
    <label className="field">
      <span>{t(label)}</span>
      <input
        name={key}
        type="password"
        autoComplete="new-password"
        value={value[key]}
        required={required || !!value.new_password || !!value.repeat}
        maxLength={72}
        onChange={e => onChange({...value, [key]: e.target.value})}
      />
    </label>
  )
  return (
    <>
      <div className="fields">
        {field('新主管理员密码', 'new_password')}
        {field('再次输入新密码', 'repeat')}
      </div>
      <small>{t('使用 12 至 72 字节的新密码，首尾不留空白。完成初始化后生效。')}</small>
    </>
  )
}
function verifyPassword(secret, required) {
  if (secret.new_password !== secret.repeat) throw new Error(t('两次新密码不一致。'))
  const size = new TextEncoder().encode(secret.new_password).length
  if (
    (required || size > 0) &&
    (size < 12 || size > 72 || secret.new_password.trim() !== secret.new_password)
  )
    throw new Error(t('请设置 12 至 72 字节的新密码，首尾不留空白。'))
}

function Site({choice, patch, panel, db}) {
  const database = mode =>
    guarded(async () => {
      const {selectTarget} = await import('./database.js')
      await selectTarget(mode, 'sqlite', true)
    })
  return (
    <>
      <div className="fields">
        <label className="field">
          <span>{t('站点名称')}</span>
          <input
            name="site_name"
            required
            maxLength={24}
            value={choice.name}
            onChange={e => patch({name: e.target.value})}
            autoComplete="off"
          />
        </label>
        <label className="field">
          <span>{t('面板显示时区')}</span>
          <select name="time_zone" value={choice.zone} onChange={e => patch({zone: e.target.value})}>
            {panel.zones.map(z => (
              <option key={z} value={z}>
                {zoneName(z)}
              </option>
            ))}
          </select>
        </label>
      </div>
      {details([
        [t('管理地址'), panel.origin || location.origin],
        [t('证书到期'), stamp(panel.certificate.expires)],
        [
          t('运行主库'),
          <span>
            {engines[db.driver]}　{status(t('连接正常'), 'ok')}
          </span>,
        ],
      ])}
      <div className="inline">{button('panel-https', t('管理地址与 HTTPS'), 'lock', 'small')}</div>
      <small>{t('可以继续使用当前地址。换域名或证书时，先试用新入口，未确认将自动回退。')}</small>
      {!db.ha?.active && (
        <details className="fold">
          <summary>{t('主库迁移或恢复')}</summary>
          <div className="inline">
            <button className="btn small" type="button" onClick={() => database('copy')}>
              {t('测试与切换')}
            </button>
            <button className="btn small" type="button" onClick={() => database('restore')}>
              {t('恢复备份')}
            </button>
          </div>
          <small>
            {t('更改主库后请重新登录，核对主库回执后继续。其他面板的合并和交接请在初始化后操作。')}
          </small>
          <div id="database-job" role="status" />
        </details>
      )}
      <button type="button" className="btn small plain ps-shortcut" onClick={importRecovery}>
        {icon('backup')}
        {t('导入节点认领灾备包')}
      </button>
      {db.receipt?.phase === 'active' && notice(t('已验证主库切换，请核对回执。') + ' ' + db.receipt.id)}
    </>
  )
}

function AppSelection({info, choice, patch}) {
  const {available, apps} = info
  const recommended = preset => preset[3].filter(id => available.some(a => a.id === id))
  const selected = presets.find(([id]) => id === choice.use_case)
  const names = available.filter(a => choice.enabled.includes(a.id)).map(a => t(a.name))
  // Switching between the two cards should not discard manual changes.
  const selections = React.useRef({})
  function choose(preset) {
    const [id] = preset
    if (id === choice.use_case) return
    selections.current[choice.use_case] = choice.enabled
    patch({use_case: id, enabled: selections.current[id] ?? recommended(preset)})
  }
  function toggle(id, enabled) {
    const chosen = new Set(choice.enabled)
    if (enabled) {
      chosen.add(id)
      for (const dep of available.find(a => a.id === id)?.requires || []) chosen.add(dep)
    } else {
      chosen.delete(id)
      for (const app of available) if (app.requires?.includes(id)) chosen.delete(app.id)
    }
    patch({enabled: [...chosen]})
  }
  return (
    <>
      <div className="ps-options ps-use-cases">
        {presets.map(preset => (
          <Choice
            key={preset[0]}
            label={preset[1]}
            hint={preset[2]}
            selected={selected === preset}
            disabled={preset[0] === 'business' && !available.some(a => a.id === 'commerce')}
            onSelect={() => choose(preset)}
          >
            <span className="ps-use-icon">{icon(preset[0] === 'personal' ? 'node' : 'people')}</span>
          </Choice>
        ))}
      </div>
      <div className="ps-recommendation">
        <strong>{t('默认常用入口')}</strong>
        <small>
          {t(
            choice.use_case === 'personal'
              ? '线路、节点和监控，另含入口与出口组、端口池和节点调度额度。'
              : '线路、节点和监控，另含用户与套餐、经营概览和自助转发。',
          )}
        </small>
        <small>{t('只显示已启用的功能。已编辑的常用入口会保留。')}</small>
      </div>
      <details className="fold ps-apps">
        <summary>
          {t('自定义应用')} · {choice.enabled.length} / {available.length}
        </summary>
        <div className="actions">
          <button
            className="btn small"
            type="button"
            onClick={() => patch({enabled: available.map(a => a.id)})}
          >
            {t('全选可用应用')}
          </button>
          <button
            className="btn small plain"
            type="button"
            onClick={() => patch({enabled: recommended(selected)})}
          >
            {t('恢复推荐')}
          </button>
        </div>
        <div className="ps-checks">
          {available.map(a => (
            <label className="check" key={a.id}>
              <input
                type="checkbox"
                name="enabled"
                value={a.id}
                checked={choice.enabled.includes(a.id)}
                onChange={e => toggle(a.id, e.target.checked)}
              />
              <span>{t(a.name)}</span>
            </label>
          ))}
        </div>
        <small>{t('勾选应用时会自动启用依赖项，取消依赖项会同时取消相关应用。')}</small>
      </details>
      <small aria-live="polite">
        {names.length ? t('将启用') + ' ' + names.join(' · ') : t('仅核心转发')}
      </small>
      {apps.length !== available.length && notice(t('部分功能缺少本机组件，完成设置后可在应用中心安装。'))}
      <small>{t('未选的应用会停用并保留数据。连接审计需在插件中心单独安装和授权。')}</small>
    </>
  )
}

function Summary({info, choice, listeners, otp, secret, setSecret, unchanged, editPassword}) {
  const {db, panel, setup, apps} = info
  const names = apps.filter(a => choice.enabled.includes(a.id)).map(a => t(a.name))
  const removed = apps
    .filter(a => info.catalog.status[a.id] === 'enabled' && !choice.enabled.includes(a.id))
    .map(a => t(a.name))
  const missingPassword = setup.defaults.required && !secret.new_password
  return (
    <>
      {details([
        [
          t('默认主题'),
          choice.layout === 'qinglan'
            ? t('青岚渡')
            : t('经典主题') + ' · ' + t((accents.find(a => a[1] === classicAccent()) || accents[0])[0]),
        ],
        ...(windowsDesktop ? [[t('Windows 显示缩放'), windowsFit ? '100%' : t('跟随系统')]] : []),
        [t('站点名称'), choice.name + ' · ' + zoneName(choice.zone)],
        [t('管理地址'), panel.origin || location.origin],
        [t('运行主库'), engines[db.driver]],
        [
          t('节点通信'),
          [
            'mTLS',
            listeners.tcp.enabled &&
              'TCP ' +
                listenerPayload({...listeners, tcp: {...listeners.tcp, locked: false, edited: true}}).tcp
                  .address,
            listeners.http.enabled &&
              'HTTP ' +
                listenerPayload({...listeners, http: {...listeners.http, locked: false, edited: true}}).http
                  .address,
          ]
            .filter(Boolean)
            .join(' · '),
        ],
        [t('使用场景'), t(presets.find(([id]) => id === choice.use_case)[1])],
        [t('启用应用'), names.join(' · ') || t('仅核心转发')],
        [t('两步验证'), otp ? t('已开启') : t('未开启')],
      ])}
      {removed.length > 0 && notice(t('以下应用将停用并保留数据') + '　' + removed.join(' · '), 'warn')}
      {missingPassword && notice(t('恢复进度时不会读取新密码，请重新输入。'))}
      {setup.defaults.required && secret.restored && (
        <Password value={secret} onChange={setSecret} required />
      )}
      {unchanged ? (
        notice(t('本次设置没有未保存的更改。'))
      ) : (
        <>
          {secret.new_password && !secret.restored && (
            <button className="btn small plain ps-shortcut" type="button" onClick={editPassword}>
              {t('修改新密码')}
            </button>
          )}
          {!setup.defaults.required && approvalFields(otp, t('已核对设置，确认保存并重新登录'))}
          {setup.defaults.required &&
            rebuild(listeners) &&
            notice(t('完成设置时更新端口映射，面板会短暂重启。'))}
        </>
      )}
    </>
  )
}

function currentUseCase(catalog) {
  return catalog.menu?.use_case || (catalog.status.commerce === 'enabled' ? 'business' : 'personal')
}
function initialSetup({setup, available, catalog}) {
  const first = setup.defaults.required
  if (first && setup.draft.step) {
    const saved = setup.draft.selection
    // Older drafts stored only the actual app list, including the former IX preset.
    return {
      ...saved,
      use_case: saved.use_case || (saved.enabled.includes('commerce') ? 'business' : 'personal'),
    }
  }
  return {
    name: setup.defaults.name || 'HopAxis',
    zone: setup.defaults.zone || '',
    layout: setup.defaults.layout || 'classic',
    use_case: first ? 'personal' : currentUseCase(catalog),
    enabled: available
      .filter(a => (first ? personalApps.includes(a.id) : catalog.status[a.id] === 'enabled'))
      .map(a => a.id),
  }
}
function Steps({info, source}) {
  const language = useLanguage()
  const {setup, panel, db, catalog} = info
  const required = setup.defaults.required
  const draft = required && setup.draft.step ? setup.draft : null
  const [step, setStep] = React.useState(draft?.step || 1)
  const [sequence, setSequence] = React.useState(draft?.sequence || 0)
  const [choice, setChoice] = React.useState(() => initialSetup(info))
  const [secret, setSecret] = React.useState({
    new_password: '',
    repeat: '',
    restored: !!draft && draft.step > 2,
  })
  const unchanged =
    !required &&
    !secret.new_password &&
    choice.name === (setup.defaults.name || 'HopAxis') &&
    choice.zone === (setup.defaults.zone || '') &&
    choice.layout === (setup.defaults.layout || 'classic') &&
    choice.use_case === currentUseCase(catalog) &&
    info.apps.every(a => (catalog.status[a.id] === 'enabled') === choice.enabled.includes(a.id))
  const [listeners, setListeners] = React.useState(() => {
    const v = draft?.listeners
    if (!v || v.version !== info.listeners.version) return info.listeners
    const result = {...info.listeners}
    for (const k of ['tcp', 'http'])
      if (v[k]) result[k] = {...result[k], ...v[k], edited: true, publish: !!v.ports?.[k + '_port']}
    return result
  })
  const edited = listeners.tcp.edited || listeners.http.edited
  const pendingListeners = () =>
    required && edited
      ? {...listenerPayload(listeners), rebuild: rebuild(listeners), interrupt: true}
      : undefined
  const [otp, setOTP] = React.useState(setup.otp)
  const [pairing, waitForCode] = React.useState(false)
  const [busy, setBusy] = React.useState(false)
  const [error, setError] = React.useState('')
  const patch = values => setChoice(current => ({...current, ...values}))
  React.useEffect(() => {
    previewSetupLayout(choice.layout)
  }, [choice.layout])
  React.useEffect(() => () => previewSetupLayout(), [])
  React.useEffect(() => {
    const sheet = $('#sheet')
    const refresh = () =>
      request('/admin/factor')
        .then(x => setOTP(x.enabled))
        .catch(() => {})
    sheet.addEventListener('close', refresh)
    return () => sheet.removeEventListener('close', refresh)
  }, [])
  React.useLayoutEffect(() => {
    document.title = t(titles[step - 1]) + ' · HopAxis'
  }, [step, language])
  React.useLayoutEffect(() => {
    $('#setup-title')?.focus({preventScroll: true})
    window.scrollTo(0, 0)
  }, [step])
  async function go(next, data) {
    if (busy) return
    if (next < step) {
      setError('')
      setStep(next)
      return
    }
    setError('')
    setBusy(true)
    try {
      if (step === 2) {
        if (pairing) throw new Error(t('请完成扫码或选择稍后绑定。'))
        verifyPassword(secret, required)
        setSecret({...secret, restored: false})
      }
      const deferred = pendingListeners()
      if (step === 4 && edited && !required) {
        const saved = await request('/security/listeners', {
          ...listenerPayload(listeners),
          ...approval(data),
        })
        setListeners(saved)
        if (saved.docker?.busy) {
          setError(t('正在更新端口映射，面板将短暂断开。'))
          let settled = false
          for (let attempts = 0; attempts < 75; attempts++) {
            await new Promise(r => setTimeout(r, 2500))
            let latest
            try {
              latest = await request('/security/listeners')
            } catch {
              continue
            }
            if (latest.docker?.busy) continue
            setListeners(latest)
            if (latest.version !== listeners.version + 1) throw new Error(t('端口映射未生效，已保留原设置。'))
            settled = true
            setError('')
            break
          }
          if (!settled) {
            location.reload()
            return
          }
        }
      }
      if (step === 6) {
        if (unchanged) return location.assign('/admin#settings')
        verifyPassword(secret, required)
        const auth = required ? {first_setup: true, listeners: deferred} : approval(data)
        if (secret.new_password && secret.new_password === auth.password)
          throw new Error(t('新密码须与当前密码不同。'))
        const fresh = await request('/database/health')
        if (
          fresh.health.code !== 'ok' ||
          fresh.driver !== db.driver ||
          fresh.profile !== db.profile ||
          fresh.revision !== db.revision ||
          fresh.last_switch !== db.last_switch
        )
          throw new Error(t('运行库或目录有变化，请重新检查。'))
        const result = await request('/setup/finish', {
          ...auth,
          sequence,
          new_password: secret.new_password,
          pending: setup.pending,
          driver: db.driver,
          profile: db.profile,
          revision: db.revision,
          apps_revision: catalog.revision,
          selection: choice,
        })
        history.replaceState(null, '', '/admin')
        close()
        window.dispatchEvent(new Event('session-expired'))
        const message = $('#login-error')
        if (message) {
          message.hidden = false
          message.textContent = result.port_error
            ? t('监听未能应用，请登录后重试。')
            : t('初始化已完成，请稍候，然后用当前有效密码重新登录。')
        }
        return
      }
      if (required) {
        const saved = await request('/setup/progress', {
          step: next,
          sequence,
          selection: choice,
          listeners: deferred,
        })
        setSequence(saved.sequence)
      }
      setStep(next)
    } catch (e) {
      if (e.status === 401) window.dispatchEvent(new Event('session-expired'))
      else setError(t(e.message))
    } finally {
      setBusy(false)
    }
  }
  return (
    <main className="panel-startup" data-layout={choice.layout}>
      <div className="ps-card">
        <aside className="ps-guide">
          <div className="ps-badge">
            <img width="45" height="45" src={brandArt(choice.layout)} alt="" />
            HopAxis
          </div>
          <ol aria-label={t('初始化向导')}>
            {steps.map((title, i) => (
              <li
                key={title}
                aria-label={t(title)}
                aria-current={step === i + 1 ? 'step' : undefined}
                className={step > i + 1 ? 'passed' : ''}
              >
                <b>{step > i + 1 ? icon('done') : i + 1}</b>
                <span>{t(title)}</span>
              </li>
            ))}
          </ol>
        </aside>
        <form
          className="ps-form"
          onSubmit={e => {
            e.preventDefault()
            go(step + 1, new FormData(e.currentTarget))
          }}
        >
          <div className="between ps-head">
            <span>
              {t('初始化向导')}　{step} / 6
            </span>
            {required ? (
              button('logout', t('退出登录'), 'logout', 'small plain')
            ) : (
              <a className="btn small plain" href="/admin#settings">
                {t('返回设置')}
              </a>
            )}
          </div>
          <h1 id="setup-title" tabIndex={-1}>
            {t(titles[step - 1])}
          </h1>
          <fieldset key={step} disabled={busy} className="ps-body">
            {step === 1 && <Appearance choice={choice} patch={patch} />}
            {step === 2 && (
              <>
                <p>
                  {required
                    ? t('为 admin 设置新密码。完成前仍使用安装时的初始密码。')
                    : t('可保留当前密码。仅在需要更换密码时填写下方两项。')}
                </p>
                <Password value={secret} onChange={setSecret} required={required} />
                {required ? (
                  <FirstFactor pending={waitForCode} otp={otp} onEnabled={setOTP} onError={setError} />
                ) : (
                  <>
                    <div className="between">
                      <strong>
                        {t('两步验证')}　{status(otp ? t('已开启') : t('未开启'), otp ? 'ok' : 'muted')}
                      </strong>
                      {button('admin-factor', t('管理验证器'), 'lock', 'small')}
                    </div>
                    <small>{t('开启后请妥善保管一次性恢复码。验证器设置会立即生效。')}</small>
                  </>
                )}
              </>
            )}
            {step === 3 && (
              <Site choice={choice} patch={patch} panel={{...panel, zones: setup.zones}} db={db} />
            )}
            {step === 4 && (
              <>
                <ListenerFields value={listeners} onChange={setListeners} first={required} />
                {required && edited && (
                  <button
                    className="btn plain"
                    type="button"
                    onClick={() => {
                      setListeners(info.listeners)
                      setError('')
                    }}
                  >
                    {t('保留原监听，稍后设置')}
                  </button>
                )}
                {!required && edited && (
                  <>
                    {notice(t('继续后监听立即生效。如仅使用 mTLS，无需开启额外端口。'))}
                    {approvalFields(otp, t('已核对监听地址和来源，确认立即应用'))}
                  </>
                )}
              </>
            )}
            {step === 5 && <AppSelection info={info} choice={choice} patch={patch} />}
            {step === 6 && (
              <Summary
                {...{info, choice, listeners, otp, secret, setSecret, unchanged}}
                editPassword={() => go(2)}
              />
            )}
          </fieldset>
          {error && (
            <div role="alert" className="error">
              {error}
            </div>
          )}
          <div className="ps-actions">
            {step === 1 && required && (
              <button
                type="button"
                className="btn plain"
                disabled={busy}
                onClick={() => source({step, sequence, selection: choice, listeners: pendingListeners()})}
              >
                {sourceLabel('安装方式', 'Installation options')}
              </button>
            )}
            {step > 1 && (
              <button type="button" className="btn" disabled={busy} onClick={() => go(step - 1)}>
                {icon('back')}
                {t('上一步')}
              </button>
            )}
            <button className="btn primary" type="submit" disabled={busy || pairing}>
              {busy
                ? t('正在保存…')
                : step === 6
                  ? t(unchanged ? '已完成' : '完成设置')
                  : !required && step === 4 && edited
                    ? t('应用监听并继续')
                    : t('下一步')}
              {icon(step === 6 ? 'done' : 'next')}
            </button>
          </div>
        </form>
      </div>
    </main>
  )
}

function SetupLanguage() {
  return (
    <div className="ps-language" role="group" aria-label={t('语言')} data-i18n-skip="">
      {[
        ['en', 'English'],
        ['zh-CN', '简体中文'],
      ].map(([id, label]) => (
        <button
          type="button"
          key={id}
          name="language"
          value={id}
          lang={id}
          translate="no"
          aria-pressed={document.documentElement.lang === id}
          onClick={() => setLanguage(id)}
        >
          {label}
        </button>
      ))}
    </div>
  )
}

const sourceLabel = (zh, en) => (document.documentElement.lang === 'en' ? en : zh)
function SetupSource({info, proceed}) {
  useLanguage()
  const tr = sourceLabel
  const {setup, db} = info
  const reuse = setup.reuse
  const [choice, choose] = React.useState(() => {
    try {
      if (!reuse && db.can_import && sessionStorage.getItem('hopaxis-import-next')) return 'import'
    } catch {}
    return reuse ? 'reuse' : 'new'
  })
  React.useEffect(() => {
    try {
      sessionStorage.removeItem('hopaxis-import-next')
    } catch {}
  }, [])
  const [driver, select] = React.useState(db.driver === 'sqlite' ? 'sqlite' : 'current')
  const [busy, setBusy] = React.useState('')
  const [error, setError] = React.useState('')
  const [confirmed, confirm] = React.useState(false)
  const old = choice === 'reuse'
  const restoring = choice === 'import'
  const localStorageLabel = [db.data_volume, db.driver === 'sqlite' ? db.db_path || db.data_dir : db.data_dir]
    .filter(Boolean)
    .join(' · ')
  const storage =
    db.driver === 'sqlite'
      ? localStorageLabel
      : db.db_volume || tr('自备数据库服务器', 'Your database server')
  const options = [
    ...(reuse
      ? [
          [
            'reuse',
            'stack',
            tr('复用本机数据', 'Reuse local data'),
            tr('保留原账号、节点、线路、套餐和用量。', 'Keep accounts, nodes, routes, plans and usage.'),
          ],
        ]
      : []),
    [
      'new',
      'add',
      tr('全新安装', 'Start fresh'),
      reuse
        ? tr('在独立目录创建空面板，保留原数据。', 'Create an empty panel in a separate directory.')
        : tr(
            '从空面板开始，接下来设置管理员和节点。',
            'Start with an empty panel and configure your administrator and nodes.',
          ),
    ],
    [
      'import',
      'backup',
      tr('导入完整备份', 'Import a backup'),
      tr(
        '使用旧面板的整站迁移包或加密主库快照。',
        'Use a site migration package or encrypted primary snapshot.',
      ),
    ],
  ]
  async function start(e) {
    e.preventDefault()
    if (busy) return
    setError('')
    try {
      if (reuse) {
        setBusy(tr('正在准备面板…', 'Preparing your panel…'))
        await request('/setup/source', {mode: old ? 'reuse' : 'new', confirm: confirmed})
        try {
          if (!old && restoring) sessionStorage.setItem('hopaxis-import-next', '1')
        } catch {}
        location.replace('/admin')
        return
      }
      if (!restoring && (driver === 'current' || driver === db.driver)) {
        const draft = await request('/setup/progress', {
          step: 1,
          sequence: setup.draft.sequence,
          selection: initialSetup(info),
          listeners: setup.draft.listeners,
        })
        return proceed(draft)
      }
      const data = await import('./database.js')
      if (restoring || driver === 'external')
        return await data.selectTarget(restoring ? 'import' : 'copy', 'sqlite', true)
      setBusy(
        tr(
          '正在准备数据库，首次拉取镜像可能需要几分钟…',
          'Preparing the database. The first image download can take several minutes…',
        ),
      )
      const target = driver === 'sqlite' ? 'sqlite' : await data.provision(driver)
      const {ticket} = await request('/database/test', {action: 'copy', target})
      setBusy(tr('正在校验并切换主库…', 'Checking and switching the primary…'))
      const job = await request('/database/apply', {ticket, target, action: 'copy', confirm: true})
      await data.followSetupJob(job)
    } catch (e) {
      setError(t(e.message))
    } finally {
      setBusy('')
    }
  }
  return (
    <main className="panel-startup" data-layout="classic">
      <form className="ps-source surface" data-setup-source="" onSubmit={start}>
        <header className="between">
          <div className="ps-badge">
            <img src={brandArt('classic')} width="36" height="36" alt="" /> HopAxis
          </div>
          <SetupLanguage />
        </header>
        <div>
          <h1>{tr('选择安装方式', 'Choose how to start')}</h1>
          <p>
            {reuse
              ? tr('已找到上次安装保留的本机数据。', 'We found data from a previous installation.')
              : tr(
                  '选择从空面板开始，或从旧面板迁移。',
                  'Start a new panel or move one from another server.',
                )}
          </p>
        </div>
        <fieldset disabled={!!busy} className="ps-sources">
          {options.map(([mode, image, name, note], i) => (
            <label className="ps-option" key={mode} data-selected={choice === mode}>
              <span className="ps-symbol">{icon(image)}</span>
              <span>
                <strong>{name}</strong>
                {i === 0 && <em>{tr('推荐', 'Recommended')}</em>}
                <small>{note}</small>
              </span>
              <input
                type="radio"
                name="source"
                value={mode}
                checked={choice === mode}
                disabled={!reuse && mode === 'import' && !db.can_import}
                onChange={() => {
                  choose(mode)
                  confirm(false)
                  setError('')
                }}
              />
            </label>
          ))}
        </fieldset>
        {reuse && !old ? (
          <label className="check">
            <input type="checkbox" required checked={confirmed} onChange={e => confirm(e.target.checked)} />
            {tr(
              '已备份并停止旧面板写入。新面板会更换身份，请用当前管理员账号重新登录。',
              'I have backed up the old panel and stopped writes. The new identity requires signing in again as the current admin.',
            )}
          </label>
        ) : !restoring && !old ? (
          <div className="ps-engine">
            <label htmlFor="setup-db">{tr('数据库', 'Database')}</label>
            <select id="setup-db" disabled={!!busy} value={driver} onChange={e => select(e.target.value)}>
              {db.driver !== 'sqlite' && (
                <option value="current">
                  {engines[db.driver]} · {tr('当前主库', 'Current')}
                </option>
              )}
              <option value="sqlite">SQLite · {tr('本机', 'Local')}</option>
              {db.managed_available &&
                ['mysql', 'postgres']
                  .filter(id => id !== db.driver)
                  .map(id => (
                    <option key={id} value={id}>
                      {id === 'mysql' ? 'MySQL 8.4' : 'PostgreSQL 17'} · {tr('自动部署', 'Managed')}
                    </option>
                  ))}
              <option value="external">{tr('连接外部数据库', 'Connect an external database')}</option>
            </select>
            <small>
              {driver === 'external'
                ? tr(
                    '使用已准备好的空库，远程连接需验证 TLS。',
                    'Use an empty database. Remote connections require verified TLS.',
                  )
                : ['mysql', 'postgres'].includes(driver)
                  ? tr(
                      '独立数据卷，不发布数据库端口。建议至少 2 GB 内存。',
                      'Dedicated volume with no published database port. 2 GB RAM recommended.',
                    ) +
                    ' · hopaxis-panel-' +
                    driver
                  : tr('数据位置', 'Storage') + ' · ' + (driver === 'sqlite' ? localStorageLabel : storage)}
            </small>
          </div>
        ) : (
          <small className="ps-storage">
            {icon('lock')}
            {old
              ? engines[db.driver] + ' · ' + storage
              : tr(
                  '下一步选择目标数据库，并在恢复前核对备份内容。',
                  'Choose a database and inspect the backup before restoring.',
                )}
          </small>
        )}
        {!reuse && !db.can_import && (
          <small role="status">
            {tr(
              '检测到本机已有数据。已阻止覆盖导入。',
              'Local data detected. Import is disabled to prevent overwriting it.',
            )}
          </small>
        )}
        {error && (
          <p className="bad" role="alert">
            {error}
          </p>
        )}
        {busy && <p role="status">{busy}</p>}
        <div id="database-job" role="status" />
        <footer className="between">
          <button type="button" className="btn plain" disabled={!!busy} onClick={importRecovery}>
            {tr('只有节点认领灾备包？', 'Only have a node recovery file?')}
          </button>
          <button className="btn primary" type="submit" disabled={!!busy}>
            {old
              ? tr('进入原面板', 'Open panel')
              : restoring
                ? tr('选择备份', 'Select backup')
                : tr('继续', 'Continue')}
            {icon('next')}
          </button>
        </footer>
      </form>
    </main>
  )
}

export function PanelSetup() {
  const [selecting, setSelecting] = React.useState(false)
  const [info, setInfo] = React.useState(null)
  const [error, setError] = React.useState('')
  React.useLayoutEffect(() => {
    if (info || error) setPageLoading(false)
  }, [info, error])
  React.useEffect(() => {
    let active = true
    readSetup()
      .then(data => {
        if (active) {
          if (data.setup.defaults.required)
            setupLanguage(ui.state.fingerprint, data.setup.draft.step || data.db?.last_switch)
          setInfo(data)
          if (data.setup.trial) guarded(panelHTTPS)
        }
      })
      .catch(e => {
        if (!active) return
        if (e.status === 401) window.dispatchEvent(new Event('session-expired'))
        else setError(t(e.message))
      })
    return () => {
      active = false
    }
  }, [])
  if (info && !info.setup.trial) {
    const {setup, db} = info
    if (selecting || setup.reuse || (setup.defaults.required && !setup.draft.step && !db.last_switch))
      return (
        <SetupSource
          info={info}
          proceed={draft => {
            setInfo({...info, setup: {...setup, draft}})
            setSelecting(false)
          }}
        />
      )
    return (
      <Steps
        info={info}
        source={draft => {
          setInfo({...info, setup: {...setup, draft}})
          setSelecting(true)
        }}
      />
    )
  }
  return (
    <main className="startup">
      <h1>{t(info?.setup.trial ? '管理入口试用中' : '初始化向导')}</h1>
      {info?.setup.trial ? (
        button('panel-https', t('核对管理入口'), 'lock', 'primary')
      ) : error ? (
        <p role="alert">{error}</p>
      ) : (
        <p role="status">{t('正在检查主库…')}</p>
      )}
      <div>
        {button('reload', t('刷新'), 'refresh')} {button('logout', t('退出登录'))}
      </div>
    </main>
  )
}

export const setupActions = {
  'panel-setup': () => location.assign('/admin?setup=1'),
  'panel-https': panelHTTPS,
}
