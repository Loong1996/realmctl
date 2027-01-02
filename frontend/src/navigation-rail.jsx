import {icon, $$} from './ui.js'
import {ui, activeJob} from './state.js'
import {brush, qinglan} from './qinglan.js'
import {favorites} from './menu-favorites.js'
import {t} from './i18n.js'

// A short fade hints that the list continues beyond a clipped row. Never
// leave it over the first or last entry when that edge has been reached.
function markEdges(rail) {
  const horizontal = document.documentElement.dataset.themeLayout === 'top'
  const offset = horizontal ? rail.scrollLeft : rail.scrollTop
  const max = horizontal ? rail.scrollWidth - rail.clientWidth : rail.scrollHeight - rail.clientHeight
  rail.toggleAttribute('data-before', offset > 1)
  rail.toggleAttribute('data-after', max - offset > 1)
}

// Adjust only this scrollport. scrollIntoView would also move the page underneath it.
export function revealInRail(rail, target, group = false) {
  if (!rail || !target?.offsetWidth) return
  const horizontal = document.documentElement.dataset.themeLayout === 'top'
  const [start, end, offset] = horizontal ? ['left', 'right', 'scrollLeft'] : ['top', 'bottom', 'scrollTop']
  const box = rail.getBoundingClientRect()
  const row = target.getBoundingClientRect()
  const scale = (horizontal ? box.width / rail.offsetWidth : box.height / rail.offsetHeight) || 1
  const inset = horizontal ? 22 : 13
  const before = (row[start] - box[start]) / scale - inset
  const after = (row[end] - box[end]) / scale + inset
  if (before < 0 || (group && after > before)) rail[offset] += before
  else if (after > 0) rail[offset] += after
}

function railKey(event) {
  if (event.altKey || event.metaKey || event.ctrlKey || event.shiftKey) return
  const target = event.target.closest('button,a')
  if (!target) return
  const key = event.key
  if (key === 'ArrowLeft' || key === 'ArrowRight') {
    const trigger = target.closest('.nav-group')?.querySelector('.menu-toggle')
    if (!trigger) return
    event.preventDefault()
    if (target !== trigger && key === 'ArrowLeft') trigger.focus()
    else if (
      target === trigger &&
      (key === 'ArrowRight') !== (trigger.getAttribute('aria-expanded') === 'true')
    )
      trigger.click()
    return
  }
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(key)) return
  const rows = $$('button:not(:disabled),a[href]', event.currentTarget).filter(button => button.offsetWidth)
  const index = rows.indexOf(target)
  event.preventDefault()
  const next = key === 'Home' ? 0 : key === 'End' ? rows.length - 1 : index + (key === 'ArrowDown' ? 1 : -1)
  const button = rows[next]
  button?.focus({preventScroll: true})
  revealInRail(event.currentTarget, button)
}

export function Rail({groups, icons, selected, item, errors, children}) {
  const rail = React.useRef(null)
  const reveal = React.useRef(null)
  const positioned = React.useRef(false)
  const pins = favorites(groups)
  const ordered = ui.state.staff ? groups : [['常用', pins], ...groups]
  const belongs = (items, id) => items.some(([, key]) => key === id)
  const owner = ordered.find(([, items]) => belongs(items, selected))?.[0]
  const [position, setPosition] = React.useState({page: selected, open: owner || ordered[0]?.[0]})
  const previous = ordered.find(([name]) => name === position.open)
  let open = position.open
  // Keep the user's chosen category when a route is also a favorite. A
  // background refresh must never undo a manual collapse or a scroll.
  if (position.page !== selected || (open && !previous)) {
    open = previous && belongs(previous[1], selected) ? open : owner || previous?.[0] || ordered[0]?.[0]
    setPosition({page: selected, open})
  }
  // Observe both the viewport and group sizes. Changing language, resizing
  // text and loading plugin links can all change overflow without a scroll.
  React.useLayoutEffect(() => {
    const el = rail.current
    const measure = () => {
      if (!el.offsetWidth) {
        positioned.current = false
        return
      }
      if (!positioned.current) {
        revealInRail(el, el.querySelector('[aria-current=page]'))
        positioned.current = true
      }
      markEdges(el)
    }
    // The login handoff can mount a hidden rail and reveal all its groups
    // in one frame. WebKit must finish that layout before we observe both
    // parent and children. Coalesce subsequent resizes outside the callback.
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(measure)
    })
    let frame = requestAnimationFrame(() => {
      measure()
      observer.observe(el)
      for (const child of el.children) observer.observe(child)
    })
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
    }
  }, [groups])
  React.useLayoutEffect(() => {
    if (reveal.current) {
      revealInRail(rail.current, reveal.current, true)
      reveal.current = null
    }
    markEdges(rail.current)
  }, [open])
  return (
    <div
      className="nav-scroll"
      data-touched={position.touched}
      data-active={selected}
      ref={rail}
      onKeyDown={railKey}
      onScroll={e => markEdges(e.currentTarget)}
    >
      {ordered.map(([heading, items]) => {
        const glyph = icons[heading]
        const key = 'rail-' + glyph
        const expanded = open === heading
        const common = heading === '常用'
        // Keep one DOM button per destination (including when a group is
        // folded), moving pinned rows between the open shortcuts and their group.
        const rows =
          open === '常用' ? (common ? pins : items.filter(row => !pins.includes(row))) : common ? [] : items
        const badge =
          belongs(rows, 'activity') && errors ? (
            errors
          ) : belongs(rows, 'jobs') && activeJob() ? (
            <i className="live-job" aria-label="有作业执行中"></i>
          ) : null
        return (
          <div key={key} className={'nav-group' + (common ? ' nav-favorites' : '')}>
            <h2>
              <button
                className="menu-toggle"
                type="button"
                id={key}
                aria-controls={key + '-items'}
                aria-expanded={expanded}
                data-current={belongs(rows, selected) ? selected : ''}
                onClick={event => {
                  reveal.current = event.currentTarget.closest('.nav-group')
                  setPosition({page: selected, open: expanded ? '' : heading, touched: ''})
                }}
              >
                {qinglan() ? brush(glyph) : icon(glyph)}
                <span data-i18n="">{heading}</span>
                {common && <small className="favorite-count">{pins.length}</small>}
                {badge && <small className="fold-badge">{badge}</small>}
                {icon('next')}
              </button>
              {common && (
                <button
                  className="favorite-edit"
                  data-do="favorites"
                  type="button"
                  title={t('编辑常用')}
                  aria-label={t('编辑常用')}
                >
                  {icon('edit')}
                </button>
              )}
            </h2>
            <div className="menu-items" id={key + '-items'} hidden={!expanded}>
              {rows.map(item)}
              {common && !pins.length && (
                <button type="button" data-do="favorites">
                  {icon('add')}
                  <span>{t('添加常用入口')}</span>
                </button>
              )}
            </div>
          </div>
        )
      })}
      {children}
    </div>
  )
}
