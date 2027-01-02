import {textPart} from './react-root.js'
import {icon} from './ui.js'

// Keep expansion in the current document only. A refresh of live data
// must not reopen a group the user closed, or leak preferences on logout.
export function menuFold(
  id,
  label,
  glyph,
  items,
  {current = '', expanded = false, badge = '', portal = false} = {},
) {
  const previous = document.getElementById(id)
  const retained = previous?.dataset.previous ?? previous?.getAttribute('aria-expanded')
  const open = previous
    ? retained === 'true' || (!!current && previous.dataset.current !== current)
    : !!current || expanded
  const trigger = (
    <button
      type="button"
      data-do="menu-toggle"
      className={'menu-toggle ' + textPart(portal ? 'portal-caption' : '')}
      id={id}
      data-current={current ?? ''}
      aria-controls={textPart(id) + '-items'}
      aria-expanded={String(open) ?? ''}
    >
      {icon(glyph)}
      <span data-i18n="">{label}</span>
      {badge && <small className="fold-badge">{badge}</small>}
      {icon('next')}
    </button>
  )
  return (
    <>
      {' '}
      {portal ? trigger : <h2>{trigger}</h2>}
      <div
        className={'menu-items ' + textPart(portal ? 'tabs' : '')}
        id={textPart(id) + '-items'}
        hidden={!open}
      >
        {items}
      </div>
    </>
  )
}
export function expandMenu(trigger, open = true) {
  if (!trigger) return
  trigger.setAttribute('aria-expanded', String(open))
  document.getElementById(trigger.getAttribute('aria-controls')).hidden = !open
}
export function toggleMenu(_, trigger) {
  const open = trigger.getAttribute('aria-expanded') !== 'true'
  const rail = trigger.dataset.previous == null && trigger.closest('[data-accordion]')
  if (open && rail) {
    for (const other of rail.querySelectorAll('.menu-toggle[aria-expanded=true]')) expandMenu(other, false)
  }
  expandMenu(trigger, open)
  if (open && rail) trigger.scrollIntoView({block: 'nearest', inline: 'nearest'})
}
export function revealTab(tab) {
  const group = tab?.closest('.portal-group')
  if (group) expandMenu(group.querySelector('.menu-toggle'))
}
