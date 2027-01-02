import {attributeProps, textPart} from './react-root.js'
const icons = {
  star: 'm12 2.7 2.9 5.9 6.5.9-4.7 4.6 1.1 6.5L12 17.5l-5.8 3.1 1.1-6.5-4.7-4.6 6.5-.9Z',
  bell: 'M6 10a6 6 0 0 1 12 0c0 4 1 5 2 7H4c1-2 2-3 2-7ZM10 20q2 2 4 0M12 4V2',
  grid: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
  card: 'M5 5h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM3 10h18M6 15h3m3 0h1',
  people: 'M13 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM2 20a7 6 0 0 1 14 0m0-16a4 4 0 0 1 0 8m1 2a6 6 0 0 1 5 6',
  gauge: 'M4 18a10 10 0 1 1 16 0M5 18h14M12 14l5-6M8 10l-1-1M12 8V6M5 14h1m12 0h1',
  dns: 'M10 8H7a4 4 0 0 0 0 8h3m4-8h3a4 4 0 0 1 0 8h-3M8 12h8',
  display: 'M4 3h16a1 1 0 0 1 1 1v12H3V4a1 1 0 0 1 1-1ZM12 16v5m-4 0h8M6 10h2l2-3 3 6 2-3h3',
  tools: 'M21 8a6 6 0 0 1-8 6L6 21a2 2 0 0 1-3-3l7-7a6 6 0 0 1 6-8l-3 3 1 3 3 1 4-4z',
  assistant: 'M10 4Q9 12 2 13q7 1 8 8 1-7 8-8-7-1-8-9ZM18 2v6m-3-3h6m-2 12v4m-2-2h4',
  package: 'M12 2l9 5v10l-9 5-9-5V7l9-5Zm0 10L3 7m9 5 9-5m-9 5v10M7.5 4.5l9 5',
  route: 'M5 12V5m0 0 4 4M5 5 1 9m4 10h9c4 0 5-5 5-8M5 12c0 6 7 0 7-5 0-4 7-4 7 0',
  diagram: 'M3 4h5v5H3zM3 15h5v5H3zM16 9.5h5v5h-5zM8 6.5h2a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H8m4-5.5h4',
  rows: 'M3 5h18M3 12h18M3 19h18M8 5v14',
  routes: 'M3 6h3c6 0 6 12 12 12h3m-4-4 4 4-4 4M3 18h3c6 0 6-12 12-12h3m-4-4 4 4-4 4',
  stack: 'm12 2 10 5-10 5L2 7zM2 12l10 5 10-5M2 17l10 5 10-5',
  flow: 'M3 4v16h18M7 16v-5m6 5V5m6 11V8',
  pulse: 'M2 12h5l3-9 4 18 3-9h5',
  settings:
    'M3 6h4m4 0h10M3 12h11m4 0h3M3 18h5m4 0h9M7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0m7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0m-6 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0',
  node: 'M4 3h16a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Zm0 11h16a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2ZM6 6.5h1m-1 11h1',
  target: 'M7 19a5 5 0 0 1-1-9.9A7 7 0 0 1 19.5 10a4.5 4.5 0 0 1-1 9H7Z',
  globe: 'M2 12a10 10 0 1 1 20 0 10 10 0 1 1-20 0Zm6 0a4 10 0 1 1 8 0 4 10 0 1 1-8 0ZM2 12h20',
  mapping: 'M3 8h18l-5-5m5 13H3l5 5',
  link: 'M9 15l6-6m-7 1-3 3a5 5 0 0 0 7 7l3-3m1-3 3-3a5 5 0 0 0-7-7L9 7',
  key: 'M7 15a6 6 0 1 1 9-5l-3 3v3h-3v3H7v3H3v-4l5-5M15 6h.1',
  lock: 'M5 10h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1ZM7 10V7a5 5 0 0 1 10 0v3m-5 5v2',
  logout: 'M10 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h5m-1-9h12m-5-5 5 5-5 5',
  refresh: 'M20 4v6h-6M4 20v-6h6M4 9a8.5 8.5 0 0 1 16-1M4 16a8.5 8.5 0 0 0 16-1',
  search: 'M3 10a7 7 0 1 1 14 0 7 7 0 1 1-14 0Zm12 5 6 6',
  add: 'M12 5v14M5 12h14',
  close: 'M5 5l14 14M19 5 5 19',
  more: 'M4 12h.5m7.25 0h.5m7.25 0h.5',
  back: 'M15 5l-7 7 7 7',
  next: 'M9 5l7 7-7 7',
  forward: 'M3 12h18m-7-7 7 7-7 7',
  done: 'm4 12 5 5L20 6',
  alert: 'm10 4-8 14a2 2 0 0 0 2 3h16a2 2 0 0 0 2-3L14 4a2.3 2.3 0 0 0-4 0ZM12 9v4m0 4h.01',
  info: 'M2 12a10 10 0 1 1 20 0 10 10 0 1 1-20 0ZM12 11v5m0-9h.01',
  moon: 'M21 14.3A9.5 9.5 0 0 1 9.7 3 9.5 9.5 0 1 0 21 14.3Z',
  sun: 'M7 12a5 5 0 1 1 10 0 5 5 0 1 1-10 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5M19 19l-1.5-1.5M5 19l1.5-1.5M19 5l-1.5 1.5',
  system: 'M2 12a10 10 0 1 1 20 0 10 10 0 1 1-20 0Zm10-10v20m3-17v14m3-12v10',
  edit: 'M13 5l6 6m-16 10 6-1L21 8a2 2 0 0 0 0-3l-2-2a2 2 0 0 0-3 0L4 15z',
  copy: 'M8 10a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-9a2 2 0 0 1-2-2ZM3 15V5a2 2 0 0 1 2-2h10',
  play: 'M6 4a1 1 0 0 1 1.5-.8l13 8a1 1 0 0 1 0 1.6l-13 8A1 1 0 0 1 6 20z',
  pause: 'M6 4h3v16H6zm9 0h3v16h-3z',
  trash: 'M3 6h18m-13 0 1-3h6l1 3M5 6l1 14a1 1 0 0 0 1 1h10a1 1 0 0 0 1-1l1-14m-9 4v7m4-7v7',
  down: 'M12 3v18m-7-7 7 7 7-7',
  up: 'M12 21V3M5 10l7-7 7 7',
  backup: 'M12 2v12m-5-5 5 5 5-5M3 14v5a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-5',
  history: 'M3 4v6h6M3 10a9 9 0 1 1 1 7m8-10v6l4 2',
  layers: 'M8 3H4v18h16V3h-4M8 2h8v4H8zM8 11h8m-8 5h6',
  eye: 'M2 12C7 3 17 3 22 12 17 21 7 21 2 12ZM9 12a3 3 0 1 1 6 0 3 3 0 1 1-6 0Z',
  hide: 'M3 3l18 18M9 6c4-1.2 9 0 13 6l-3 4M5 8l-3 4q6 9 15 5',
}

export const iconPath = name => icons[name]
export const icon = name => <Icon name={name} />
export const Icon = ({name}) => (
  <svg viewBox="0 0 24 24" className="icon" aria-hidden="true">
    <path d={icons[name]} />
  </svg>
)
export const symbol = (name, tone = '') => <span className={'symbol ' + textPart(tone)}>{icon(name)}</span>
export const $ = (query, root = document) => root.querySelector(query)
export const $$ = (query, root = document) => Array.from(root.querySelectorAll(query))
export const setPageLoading = active => document.getElementById('theme-start')?.loading?.(active)

export function button(action, label, glyph, css = '', id = '') {
  return (
    <button type="button" data-do={action ?? ''} data-id={id ?? ''} className={'btn ' + textPart(css)}>
      {glyph && icon(glyph)}
      {label}
    </button>
  )
}
export function tool(action, label, glyph, id = '', css = '') {
  return (
    <button
      type="button"
      data-do={action ?? ''}
      data-id={id ?? ''}
      title={label ?? ''}
      aria-label={label ?? ''}
      className={'tool ' + textPart(css)}
    >
      {icon(glyph)}
    </button>
  )
}
export function status(text, tone) {
  return (
    <span className={'status ' + textPart(tone)}>
      <i></i>
      {text}
    </span>
  )
}
export function tabs(action, labels, selected, ariaLabel) {
  return (
    <div className="tabs" role="group" aria-label={ariaLabel ?? ''}>
      {Object.entries(labels).map(([id, label]) => (
        <button
          key={id}
          type="button"
          data-do={action ?? ''}
          data-id={id ?? ''}
          aria-pressed={String(id === selected) ?? ''}
        >
          {label}
        </button>
      ))}
    </div>
  )
}
export function notice(text, tone = '') {
  return (
    <div className={'notice ' + textPart(tone)}>
      {icon(tone ? 'alert' : 'info')}
      <div>{text}</div>
    </div>
  )
}
export function title(name, subtitle, action) {
  return (
    <div className="title">
      <div>
        <h1>{name}</h1>
        {subtitle && <p>{subtitle}</p>}
      </div>
      {action}
    </div>
  )
}
export function empty(glyph, name, hint, action) {
  return (
    <div className="empty">
      {symbol(glyph)}
      <h2>{name}</h2>
      <p>{hint}</p>
      {action}
    </div>
  )
}
export function details(rows) {
  return (
    <dl className="details">
      {rows.map(([k, v], index) => (
        <div key={index}>
          <dt>{k}</dt>
          <dd>{v ?? '—'}</dd>
        </div>
      ))}
    </dl>
  )
}
export function size(value, digits = 2) {
  if (value == null || !Number.isFinite(value) || value < 0) return '—'
  const i = Math.max(0, Math.min(5, Math.floor(Math.log2(value) / 10)))
  return Number((value / 1024 ** i).toFixed(digits)) + ' ' + ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'][i]
}
export function stamp(value) {
  const date = new Date(value)
  if (!value || !Number.isFinite(+date) || date.getFullYear() < 1970) return '—'
  const zone = typeof document !== 'undefined' && document.documentElement?.dataset?.panelZone
  if (zone) {
    try {
      return date.toLocaleString('zh-CN', {hour12: false, timeZone: zone})
    } catch {
      /* The browser may not include this time zone. */
    }
  }
  return date.toLocaleString('zh-CN', {hour12: false})
}
export function endpoint(address, port) {
  const host = address.includes(':') && !address.startsWith('[') ? '[' + address + ']' : address
  return host + ':' + port
}
export function makeID(prefix) {
  const bytes = crypto.getRandomValues(new Uint8Array(9))
  return prefix + Array.from(bytes, x => x.toString(16).padStart(2, '0')).join('')
}
export function list(text) {
  return text
    .trim()
    .split(/[\s,，]+/u)
    .filter(Boolean)
}
export function options(entries, selected) {
  return entries.map(([value, label], index) => (
    <option key={index} value={value ?? ''} selected={!!(value === selected)}>
      {label}
    </option>
  ))
}
export function input(label, name, value = '', attrs = '', help = '') {
  return (
    <label className="field">
      <span>{label}</span>
      <input name={name} defaultValue={value ?? ''} {...attributeProps(attrs)} />
      {help && <small>{help}</small>}
    </label>
  )
}
export function select(label, name, entries, value, attrs = '') {
  return (
    <label className="field">
      <span>{label}</span>
      <select name={name} defaultValue={value} {...attributeProps(attrs)}>
        {entries.map(([key, text]) => (
          <option key={key} value={key ?? ''}>
            {text}
          </option>
        ))}
      </select>
    </label>
  )
}
export function check(label, name, checked, help = '') {
  return (
    <label className="check">
      <input type="checkbox" name={name} defaultChecked={!!checked} />
      <span>
        {label}
        {help && <small>{help}</small>}
      </span>
    </label>
  )
}
