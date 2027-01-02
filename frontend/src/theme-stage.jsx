import {mountRegion, textPart} from './react-root.js'
// No customer records or active documents are used in previews. The parent
// supplies static markup and the same local stylesheets as the running app.
// The empty sandboxed frame has no scripts, forms, storage or navigation.
import {$, $$, icon, status} from './ui.js'
import {t} from './i18n.js'
import {styleBounds, templates} from './theme-runtime.js'
import {brush} from './qinglan.js'

function symbol(layout, n = 38) {
  return (
    <img
      width={n}
      height={n}
      src={layout === 'qinglan' ? '/assets/qinglan.svg' : '/assets/logo.svg'}
      alt=""
    />
  )
}
const logo = (layout, brand) => (
  <div className="brand">
    {symbol(layout)}
    {brand}
  </div>
)
function consoleScreen(layout, brand, phone) {
  const links = [
    [t('常用'), 'star'],
    [t('线路与策略'), 'routes'],
    [t('节点运维'), 'node'],
    [t('监控与用量'), 'pulse'],
    [t('客户与计费'), 'card'],
    [t('系统运维'), 'tools'],
  ]
  const tabs = ['转发线路', '线路模板', '节点管理'].map((key, i) => (
    <button key={key} type="button" aria-current={(i ? 'false' : 'page') ?? ''}>
      <span>{t(key)}</span>
    </button>
  ))
  const q = layout === 'qinglan'
  return (
    <section className="console">
      <aside className="side-panel">
        {logo(layout, brand)}
        <nav className="sidebar">
          <button className="feature-jump">
            {icon('search')} {t('全部功能')}
          </button>
          <div className="nav-scroll">
            {links.map(([label, glyph], i) => (
              <div key={i} className="nav-group">
                <h2>
                  <button className="menu-toggle" aria-expanded={(i ? 'false' : 'true') ?? ''}>
                    {q ? brush(glyph) : icon(glyph)}
                    <span>{label}</span>
                    {icon('next')}
                  </button>
                </h2>
                {!i && <div className="menu-items">{tabs}</div>}
              </div>
            ))}
          </div>
          <div className="nav-group preference">
            <button>
              {icon('grid')}
              {t('应用中心')}
            </button>
          </div>
        </nav>
      </aside>
      <header className="compact-header">
        {logo(layout, brand)}
        {icon('more')}
      </header>
      {q && phone && <nav className="ql-related">{tabs}</nav>}
      <section className="content">
        <main>
          <div className="title">
            <div>
              <h1>{t('转发线路')}</h1>
            </div>
            <button className="btn primary">
              {icon('add')}
              {t('新建线路')}
            </button>
          </div>
          <div className="stage-metrics">
            <span>{status('3 / 3 ' + t('在线节点'), 'ok')}</span>
            <span>
              {'2 '}
              {t('已启用')}
            </span>
            <span>
              {t('本月入口用量')}
              {' 48.7 GiB'}
            </span>
          </div>
          <section className={'surface block ' + textPart(q ? 'ql-overview' : '')}>
            <div className="stage-panel">
              <div className="between">
                <div className="tabs">
                  {['全部', '已启用', '已停用'].map((v, i) => (
                    <button key={i} aria-pressed={i === 0}>
                      {t(v)}
                    </button>
                  ))}
                </div>
                {icon('search')}
              </div>
              <table className="stage-grid">
                <thead>
                  <tr>
                    <th>{t('线路名称')}</th>
                    <th>{t('入口端口')}</th>
                    {!phone && (
                      <>
                        {' '}
                        <th>{t('传输协议')}</th>
                        <th>{t('本月入口用量')}</th>
                      </>
                    )}
                    <th>{t('状态')}</th>
                  </tr>
                </thead>
                <tbody>
                  {['Tokyo · A', 'Hong Kong · B', 'Singapore · C'].map((name, i) => (
                    <tr key={name}>
                      <td>
                        <strong>{name}</strong>
                      </td>
                      <td>{10000 + i}</td>
                      {!phone && (
                        <>
                          {' '}
                          <td>{['TCP + UDP', 'TCP', 'UDP'][i]}</td>
                          <td>{['31.2 GiB', '17.5 GiB', '—'][i]}</td>
                        </>
                      )}
                      <td>{i === 2 ? status(t('已停用'), 'muted') : status(t('已启用'), 'ok')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </main>
      </section>
    </section>
  )
}
function example({dest, brand, layout, design}, phone) {
  switch (dest) {
    case 'login':
      return (
        <main className="login-shell">
          <section className="glass login" id="login">
            {symbol(layout, 64)}
            <h1>{brand}</h1>
            <p>{design.login || t('登录转发控制台')}</p>
            <label>{t('管理员账号')}</label>
            <div className="stage-input">admin</div>
            <label>{t('管理员密码')}</label>
            <div className="stage-input">••••••••••</div>
            <button className="btn primary">{t('登录')}</button>
          </section>
        </main>
      )
    case 'portal':
      return (
        <main className="biz-page" id="portal">
          <header className="portal-header">{logo(layout, brand)}</header>
          <section className="glass portal-shell">
            <div className="biz-account">
              <div className="portal-identity">
                <strong>{t('用户中心')}</strong>
                <small>demo@example.test</small>
              </div>
              <div className="portal-wallet">
                <small>{t('余额')}</small>
                <h2>¥128.00</h2>
              </div>
              <div className="actions">
                <button className="btn primary">{t('充值')}</button>
              </div>
            </div>
            <nav id="portal-nav">
              <div className="tabs">
                {['我的订阅', '选购套餐', '自助转发'].map((key, i) => (
                  <button key={key} aria-pressed={i === 0}>
                    {t(key)}
                  </button>
                ))}
              </div>
            </nav>
            <div className="portal-detail">
              <section className="biz-section" id="portal-content">
                <h1>{t('我的订阅')}</h1>
                <div className="portal-overview">
                  <div>
                    <small>{t('套餐')}</small>
                    <strong>Pro 100</strong>
                  </div>
                  <div>
                    <small>{t('状态')}</small>
                    {status(t('已启用'), 'ok')}
                  </div>
                  <div>
                    <small>{t('流量')}</small>
                    <strong>43 / 100 GiB</strong>
                  </div>
                </div>
                <div className="biz-row">
                  <strong>Tokyo · A</strong>
                  <code>example.test:10000</code>
                </div>
              </section>
            </div>
          </section>
        </main>
      )
    case 'pay':
      return (
        <main className="pay-portal">
          {logo(layout, brand)}
          <h1>{t('收银台')}</h1>
          <section className="pay-columns">
            <div className="surface block">
              <h2>{t('充值')}</h2>
              <div className="pay-pricing">
                <span>{t('金额')}</span>
                <strong>¥50.00</strong>
              </div>
              <button className="btn primary">{t('确认支付')}</button>
            </div>
            <div className="surface block">
              <h2>{t('订单')}</h2>
              <div className="pay-row">
                Pro 100<strong>¥50.00</strong>
                {status(t('待支付'), 'warn')}
              </div>
            </div>
          </section>
        </main>
      )
    case 'status':
      return (
        <main className="sb-public">
          <header>{logo(layout, brand)}</header>
          <section className="surface block sb-root">
            <h1>{t('服务状态')}</h1>
            <div className="sb-cards">
              {['Tokyo', 'Singapore', 'London', 'Paris'].map(name => (
                <div key={name} className="sb-uptime">
                  <div className="between">
                    <h3>{name}</h3>
                    {status(t('正常'), 'ok')}
                  </div>
                  <div className="stage-uptime">
                    {Array.from({length: 30}, () => (
                      <i></i>
                    ))}
                  </div>
                  <small>99.99%</small>
                </div>
              ))}
            </div>
          </section>
        </main>
      )
    default:
      return consoleScreen(layout, brand, phone)
  }
}

const styles = [
  'style',
  'console',
  'commerce',
  'portal',
  'payments',
  'statusboard',
  'mobile',
  'i18n',
  'themes',
  'xboard',
  'theme-surface',
  'qinglan',
  'theme-example',
]
export function stageControls() {
  const toggles = (name, items) => (
    <div className="tabs" role="group" aria-label={t(name) ?? ''}>
      {items.map(([key, label]) => (
        <button key={key} type="button" data-stage={key ?? ''} data-i18n="">
          {label}
        </button>
      ))}
    </div>
  )
  return (
    <>
      {' '}
      <div className="theme-screen-control">
        {toggles('预览尺寸', [
          ['desktop', '桌面预览'],
          ['phone', '手机预览'],
        ])}
        {toggles('主题模式', [
          ['light', '浅色'],
          ['dark', '深色'],
        ])}
      </div>
      <hopaxis-theme-stage></hopaxis-theme-stage>
    </>
  )
}

class ThemeStage extends HTMLElement {
  phone = matchMedia('(max-width:680px)').matches
  dark = document.documentElement.dataset.dark === 'true'
  connectedCallback() {
    const frame = (this.frame = document.createElement('iframe'))
    frame.setAttribute('sandbox', 'allow-same-origin')
    frame.title = t('主题预览')
    frame.inert = true
    frame.tabIndex = -1
    this.replaceChildren(frame)
    this.observer = new ResizeObserver(() => {
      cancelAnimationFrame(this.resize)
      this.resize = requestAnimationFrame(() => this.fit())
    })
    this.observer.observe(this)
    const controls = this.previousElementSibling
    controls.onclick = event => {
      const key = event.target.closest('[data-stage]')?.dataset.stage
      if (!key) return
      if (key === 'desktop' || key === 'phone') this.phone = key === 'phone'
      else this.dark = key === 'dark'
      this.paint()
    }
    // WebKit finalizes the blank frame after insertion. Bind to the document
    // that will actually paint it, including after a nested sheet is restored.
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        if (this.frame !== frame || !this.isConnected) return
        const doc = frame.contentDocument
        if (!doc) {
          this.replaceChildren(t('预览不可用'))
          return
        }
        for (const key of styles) {
          const link = doc.createElement('link')
          link.rel = 'stylesheet'
          link.href = new URL('/assets/' + key + '.css', location.href).href
          doc.head.append(link)
        }
        this.paint()
      }),
    )
  }
  disconnectedCallback() {
    cancelAnimationFrame(this.resize)
    this.observer.disconnect()
    this.frame = null
  }
  fit() {
    if (!this.frame || !this.clientWidth) return
    const [width, height] = this.phone ? [390, 710] : [1190, 708]
    const max = this.closest('.theme-editor') ? 385 : Math.max(260, innerHeight * 0.64)
    const scale = Math.min(this.clientWidth / width, max / height, 1)
    this.style.height = Math.ceil(scale * height) + 'px'
    Object.assign(this.frame.style, {
      width: width + 'px',
      height: height + 'px',
      transform: 'translateX(-50%) scale(' + scale + ')',
    })
  }
  show(model) {
    this.model = model
    this.paint()
  }
  paint() {
    if (!this.model || !this.isConnected || !this.frame) return
    const {layout, palette, design, dest} = this.model
    for (const button of $$('[data-stage]', this.previousElementSibling)) {
      button.setAttribute(
        'aria-pressed',
        String(
          [this.phone ? 'phone' : 'desktop', this.dark ? 'dark' : 'light'].includes(button.dataset.stage),
        ),
      )
    }
    this.fit()
    const doc = this.frame.contentDocument
    if (!doc?.body || !doc.head.children.length) return
    const root = doc.documentElement
    root.lang = document.documentElement.lang
    root.dataset.dark = String(this.dark)
    root.dataset.brandColor = 'custom'
    root.dataset.themeLayout = layout
    root.dataset.themeShape = design.shape || 'soft'
    root.style.setProperty('--custom-light', palette.light)
    root.style.setProperty('--custom-dark', palette.dark)
    for (const key of Object.keys(styleBounds)) {
      const v = design.styles?.[key]
      root.toggleAttribute('data-theme-' + key, !!v)
      if (v) root.style.setProperty('--theme-' + key, v + 'px')
      else root.style.removeProperty('--theme-' + key)
    }
    for (const key of Object.keys(templates)) {
      const value = design.template?.[key] || (key === 'login' && layout === 'xboard' ? 'split' : '')
      if (value) root.setAttribute('data-theme-' + key, value)
      else root.removeAttribute('data-theme-' + key)
    }
    if (['dawn', 'orbit'].includes(design.wallpaper)) root.dataset.themeWallpaper = design.wallpaper
    else delete root.dataset.themeWallpaper
    mountRegion(doc.body, example(this.model, this.phone))
    const images = this.closest('#theme-demo')?.querySelector('.theme-pictures')
    if (!images) return
    for (const role of ['logo', 'background']) {
      const source = $('[data-role="' + role + '"] canvas', images)
      if (!source || (role === 'background' && dest !== 'login' && design.wallpaper !== 'site')) continue
      // Only the normalized local canvas is copied; no uploaded URL or markup
      // is ever supplied to the blank document.
      const canvas = doc.createElement('canvas')
      canvas.width = source.width
      canvas.height = source.height
      canvas.getContext('2d').drawImage(source, 0, 0)
      canvas.className = 'stage-' + role
      if (role === 'background') doc.body.prepend(canvas)
      else doc.querySelector('.brand img,.login img')?.replaceWith(canvas)
    }
  }
}
customElements.define('hopaxis-theme-stage', ThemeStage)
