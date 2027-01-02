import {iconPath} from './ui.js'
import {mountRegion, textPart, hasRenderer, prepareRenderer} from './react-root.js'
import {icon, tool} from './ui.js'
import {loginEnglish} from './console-login-en.js'
import {
  accentFields,
  libraryFields,
  bindThemes,
  defaultAccents,
  readable,
  localThemes,
  themeEnglish,
} from './theme-library.js'
import {siteTheme, applySiteTheme} from './theme-runtime.js'
import {bindLabels, registerThemeLabels} from './i18n-labels.js'

// The source language is also the fallback for individual missing keys.
const languages = {
  'zh-CN': {name: '简体中文', messages: {}},
  en: {name: 'English', messages: loginEnglish},
}
export function installEnglish(messages, format) {
  Object.assign(languages.en, {messages, format})
  registerThemeLabels(messages)
}
const themes = {system: '跟随系统', light: '浅色', dark: '深色'}
const colors = {site: '站点默认', blue: '蓝色', teal: '青色', violet: '紫色', custom: '自定义'}
const media = matchMedia('(prefers-color-scheme: dark)')
const root = document.documentElement
// In Chromium on Windows DPR also changes with Ctrl +/- . Estimate the
// browser's own zoom from the outer/inner width, then keep it independent.
const windowsDesktop =
  typeof window !== 'undefined' &&
  window.top === window &&
  /Windows NT/.test(navigator.userAgent) &&
  !/Mobile|Phone/.test(navigator.userAgent) &&
  CSS.supports('zoom', '1')
const fitKey = 'hopaxis-windows-fit'
let windowsFit = true
function readWindowsFit() {
  try {
    windowsFit = localStorage.getItem(fitKey) !== 'off'
  } catch {}
}
export function windowScale() {
  const dpr = window.devicePixelRatio || 1
  const browser = window.outerWidth && window.innerWidth ? window.outerWidth / window.innerWidth : 1
  const ratio = browser > 0.4 && browser < 5 ? dpr / browser : dpr
  const step = Math.round(ratio * 4) / 4
  const scale = Math.min(3, Math.abs(step - ratio) < 0.055 ? step : ratio)
  return scale
}
function fitWindows() {
  const scale = windowScale()
  const z = windowsFit && scale > 1.03 && screen.width * scale >= 1024 ? String(1 / scale) : ''
  if (root.style.zoom !== z) root.style.zoom = z
  // CSS zoom scales lengths expressed in viewport units as well.
  if (z) root.style.setProperty('--ha-viewport-height', 'calc(100dvh * ' + scale + ')')
  else root.style.removeProperty('--ha-viewport-height')
}
export {windowsDesktop, windowsFit}
export function setWindowsFit(enabled) {
  windowsFit = enabled
  try {
    localStorage.setItem(fitKey, enabled ? 'on' : 'off')
  } catch {}
  fitWindows()
}
if (windowsDesktop) {
  readWindowsFit()
  fitWindows()
  let frame
  window.addEventListener('resize', () => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(fitWindows)
  })
  window.addEventListener('storage', e => {
    if (!e.key || e.key === fitKey) {
      readWindowsFit()
      fitWindows()
    }
  })
}
const storage = {
  language: 'hopaxis-language',
  theme: 'hopaxis-theme',
  brand: 'hopaxis-brand',
  color: 'hopaxis-color',
  light: 'hopaxis-accent-light',
  dark: 'hopaxis-accent-dark',
}
function read(key) {
  try {
    return localStorage.getItem(storage[key])
  } catch {
    return null
  }
}
function brandName(value) {
  return (
    (value || '')
      .replace(/[\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/gu, '')
      .trim()
      .slice(0, 24) || 'HopAxis'
  )
}
function load() {
  const language = read('language'),
    theme = read('theme'),
    color = read('color')
  const light = read('light'),
    dark = read('dark')
  return {
    ...(readable(light, dark) ? {light, dark} : defaultAccents),
    language: Object.hasOwn(languages, language) ? language : 'zh-CN',
    theme: Object.hasOwn(themes, theme) ? theme : 'system',
    color: Object.hasOwn(colors, color) ? color : 'site',
    brand: brandName(read('brand')),
  }
}
const personal = load()
const prefs = {...personal}
const valid = ({language, theme, color}) =>
  [
    [languages, language],
    [themes, theme],
    [colors, color],
  ].every(([options, v]) => typeof v === 'string' && Object.hasOwn(options, v))
export const storedThemes = () => localThemes(valid)
let layoutPreview,
  published,
  inherited = false,
  siteName = '',
  themeFetch = 0
const qinglan = {
  implicit: true,
  layout: 'qinglan',
  light: '#12695e',
  dark: '#97e7cf',
  design: {template: {console: 'wide', login: 'split'}},
}

// Keep the local library intact when the controller publishes or withdraws
// branding. A slow initial request must not undo a subsequent publication.
export async function refreshBrand(preloaded) {
  const turn = ++themeFetch
  try {
    const response = await (preloaded ??
      fetch('/api/v2/public/theme', {
        mode: 'same-origin',
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
      }))
    if (!response?.ok) return
    const data = await response.json()
    if (turn !== themeFetch || !data) return
    const next = siteTheme(data)
    const builtIn = !next && response.headers.get('X-HopAxis-Default-Theme') === 'qinglan'
    const name = response.headers.get('X-HopAxis-Site-Name')
    const display = name ? brandName(decodeURIComponent(name)) : ''
    if (display === siteName && builtIn === inherited && JSON.stringify(next) === JSON.stringify(published))
      return
    siteName = display
    inherited = builtIn
    published = next
    applyPreferences()
  } catch {
    /* Retain the last usable palette when offline. */
  }
}
let updateLabels, admin, picker
const paths = new Map()

function themePath(glyph) {
  if (!paths.has(glyph)) {
    paths.set(glyph, iconPath(glyph))
  }
  return paths.get(glyph)
}

export function t(key) {
  const {messages, format} = languages[prefs.language]
  if (prefs.language === 'en' && Object.hasOwn(themeEnglish, key)) return themeEnglish[key]
  if (Object.hasOwn(messages, key)) return messages[key]
  return format ? format(key, t) : key
}

export function themeTool() {
  const dark = document.documentElement.dataset.dark === 'true'
  return tool('theme', dark ? '切换为浅色' : '切换为深色', dark ? 'sun' : 'moon', dark ? 'light' : 'dark')
}

function themeControl(el) {
  if (!el.matches('[data-do="theme"]')) return
  if (el.hasAttribute('aria-pressed')) {
    el.setAttribute('aria-pressed', String(el.dataset.id === prefs.theme))
  } else if (el.matches('.tool')) {
    const dark = root.dataset.dark === 'true'
    const label = t(dark ? '切换为浅色' : '切换为深色')
    el.dataset.id = dark ? 'light' : 'dark'
    if (el.title !== label) el.title = label
    if (el.getAttribute('aria-label') !== label) el.setAttribute('aria-label', label)
    const path = el.querySelector('svg.icon path')
    const d = themePath(dark ? 'sun' : 'moon')
    if (path && path.getAttribute('d') !== d) path.setAttribute('d', d)
  }
}
function applyTheme() {
  if (admin) admin.theme = prefs.theme
  root.dataset.dark = String(prefs.theme === 'dark' || (prefs.theme === 'system' && media.matches))
  document.querySelectorAll('[data-do="theme"]').forEach(themeControl)
}
function applyPreferences() {
  Object.assign(prefs, personal)
  if (siteName && personal.brand === 'HopAxis') prefs.brand = siteName
  const showQinglan = layoutPreview ? layoutPreview === 'qinglan' : inherited && personal.color === 'site'
  const skin = published || (showQinglan ? qinglan : null)
  if (skin) {
    const {brand = prefs.brand, layout, light, dark} = skin
    Object.assign(prefs, {brand, light, dark, color: 'custom'})
    root.dataset.themeLayout = layout
  } else delete root.dataset.themeLayout
  if (picker) picker.querySelector('#published-brand').hidden = !published
  root.lang = prefs.language
  root.dataset.brandColor = prefs.color
  root.style.setProperty('--custom-light', prefs.light)
  root.style.setProperty('--custom-dark', prefs.dark)
  applySiteTheme(skin, admin)
  applyTheme()
  updateLabels?.()
}
let languageChosen = false
function save(values) {
  if (values.language) languageChosen = true
  Object.assign(personal, values)
  try {
    for (const key of Object.keys(values)) localStorage.setItem(storage[key], personal[key])
  } catch {
    /* Private browsing can make these preferences page-local. */
  }
  applyPreferences()
}
// Preview either built-in layout without persisting a site publication.
export function previewSetupLayout(layout) {
  layoutPreview = layout
  applyPreferences()
}
export function classicAccent() {
  return personal.color === 'custom' ? personal.light : ''
}
export function setClassicAccent(light, dark) {
  if (light && readable(light, dark)) save({color: 'custom', light, dark})
  else save({color: 'site'})
}
export function setTheme(theme) {
  if (Object.hasOwn(themes, theme)) save({theme})
}
function subscribeLanguage(update) {
  const observer = new MutationObserver(update)
  observer.observe(document.documentElement, {attributes: true, attributeFilter: ['lang']})
  return () => observer.disconnect()
}

export function useLanguage() {
  return React.useSyncExternalStore(subscribeLanguage, () => document.documentElement.lang)
}
export function setupLanguage(controller, resuming) {
  // A replacement controller can share the previous site's origin. Keep
  // explicit choices for this installation, including on the sign-in page.
  const key = 'hopaxis-setup-controller'
  let previous
  try {
    previous = localStorage.getItem(key)
    if (previous !== controller) localStorage.setItem(key, controller)
  } catch {}
  const known = previous === controller || (!previous && resuming)
  if (!languageChosen && (!known || !Object.hasOwn(languages, read('language')))) setLanguage('en')
}
export function setLanguage(language) {
  if (Object.hasOwn(languages, language)) save({language})
}

function createPicker() {
  const dialog = document.createElement('dialog')
  dialog.id = 'language-picker'
  dialog.setAttribute('aria-labelledby', 'language-title')
  const choices = (items, name) => (
    <div className="language-options">
      {Object.entries(items).map(([key, label]) => (
        <label key={key}>
          <input type="radio" name={name} defaultValue={key ?? ''} required />
          <span>
            {name === 'color' && <i className={'swatch-' + textPart(key)}></i>}
            {label}
          </span>
        </label>
      ))}
    </div>
  )
  mountRegion(
    dialog,
    <form autoComplete="off">
      <h2 id="language-title">语言与外观</h2>
      <fieldset>
        <legend>界面语言</legend>
        <div className="language-options">
          {Object.entries(languages).map(([code, entry]) => (
            <label key={code}>
              <input type="radio" name="language" defaultValue={code ?? ''} required />
              <span lang={code} translate="no">
                {entry.name}
              </span>
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend>主题模式</legend>
        {choices(themes, 'theme')}
      </fieldset>
      {windowsDesktop && (
        <label className="check">
          <input type="checkbox" name="fitWindows" />
          <span>
            {t('原始大小')} · 100%{' '}
            <small>
              {t('关闭后跟随系统')}（{Math.round(windowScale() * 100)}%）
            </small>
          </span>
        </label>
      )}
      <small id="published-brand" data-i18n="" hidden>
        站点已统一品牌与配色，本地方案将在取消统一设置后生效。
      </small>
      <fieldset>
        <legend>品牌色</legend>
        {choices(colors, 'color')}
      </fieldset>
      {accentFields}
      <label className="field">
        <span>品牌名称</span>
        <input name="brand" maxLength="24" placeholder="HopAxis" spellCheck="false" />
        <small>仅保存在此浏览器，留空恢复 HopAxis。</small>
      </label>
      {libraryFields}
      <div className="language-actions">
        <button type="button" className="btn">
          取消
        </button>
        <button type="submit" className="btn primary">
          保存
        </button>
      </div>
    </form>,
  )
  dialog.querySelector('.language-actions [type=button]').onclick = () => dialog.close()
  dialog.resetDraft = bindThemes(dialog, {
    t,
    valid,
    brandName,
    save: values => {
      if (windowsDesktop) setWindowsFit(dialog.querySelector('[name=fitWindows]').checked)
      save(values)
    },
  })
  document.body.append(dialog)
  return dialog
}

export function openLanguage() {
  if (!hasRenderer()) return prepareRenderer().then(openLanguage)
  picker ??= createPicker()
  if (picker.open) return
  picker.resetDraft(personal)
  if (windowsDesktop) picker.querySelector('[name=fitWindows]').checked = windowsFit
  picker.querySelector('#published-brand').hidden = !published
  updateLabels?.(picker)
  picker.showModal()
  picker.querySelector('[name=language]:checked').focus()
}

export function installI18n({ui} = {}) {
  if (ui) admin = ui
  const start = document.getElementById('theme-start')
  if (!updateLabels) {
    updateLabels = bindLabels(t, prefs, themeControl)
    refreshBrand(start?.response).finally(start?.release)
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) refreshBrand()
    })
    media.addEventListener('change', applyTheme)
    window.addEventListener('storage', event => {
      if (event.key !== null && !Object.values(storage).includes(event.key)) return
      Object.assign(personal, load())
      applyPreferences()
    })
    document.addEventListener('click', event => {
      const trigger = event.target.closest('button[data-language]')
      if (!trigger || trigger.disabled) return
      // WebKit does not focus a clicked button. Give showModal a return point.
      trigger.focus({preventScroll: true})
      openLanguage()
    })
  }
  applyPreferences()
  return start?.ready ?? Promise.resolve()
}
