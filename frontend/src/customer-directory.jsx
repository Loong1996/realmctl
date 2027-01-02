import {mountRegion, emptyRegion, attributeProps} from './react-root.js'
import {$, notice} from './ui.js'
import {request} from './state.js'

// One directory for customer management, scoped account pickers and existing
// checkbox groups. Never expand a module's original set of eligible IDs.
const lookup = payload => request('/commerce/directory', payload)
const label = a => (
  <>
    {' '}
    <bdi translate="no">
      {a.name ? a.name + ' · ' : ''}
      {a.email}
    </bdi>
    {!a.enabled && '（已停用）'} {a.note && <small translate="no">{a.note}</small>}
  </>
)
const control = (name, text) => (
  <button type="button" className="btn small" data-directory={name ?? ''}>
    {text}
  </button>
)
const member = (a, checked, disabled) => (
  <label className="check">
    <input type="checkbox" data-customer={a.id ?? ''} defaultChecked={!!checked} disabled={!!disabled} />
    <span>
      {label(a)}
      <small>
        <span data-i18n="">账户 ID</span>{' '}
        <bdi dir="ltr" translate="no">
          {a.id}
        </bdi>
      </small>
    </span>
  </label>
)

export function mountDirectory(
  box,
  {render, scope = '', select, choices, multiple = false, size = 20, initial, onPage} = {},
) {
  const selected = new Map()
  const multi = multiple || !!choices
  const has = id => (choices ? choices.get(id)?.checked : selected.has(id))
  const ids = () =>
    choices
      ? [...choices.values()].filter(v => v.checked && !v.disabled).map(v => v.value)
      : [...selected.keys()]
  let page = 0,
    sequence = 0,
    timer,
    current = [],
    reviewPage = 0,
    reviewSequence = 0
  mountRegion(
    box,
    <div className="biz-section">
      <label className="field">
        <span>查找客户</span>
        <input
          type="search"
          data-directory-query=""
          maxLength="254"
          autoComplete="off"
          placeholder="账户 ID、显示名、备注或邮箱"
        />
      </label>
      <div className="between">
        <small data-directory-status="" role="status"></small>
        <div className="actions">
          {multi && (
            <>
              {' '}
              <span data-count=""></span>
              {control('chosen', '查看已选')}
              {control('clear', '清空')}
            </>
          )}
          {control('prev', '上一页')}
          {control('next', '下一页')}
        </div>
      </div>
      <div data-chosen="" hidden></div>
      <div data-results=""></div>
    </div>,
  )
  const field = $('[data-directory-query]', box),
    results = $('[data-results]', box)
  const chosen = $('[data-chosen]', box),
    status = $('[data-directory-status]', box)
  const btn = name => $('[data-directory="' + name + '"]', box)
  async function review(values) {
    const requestID = ++reviewSequence
    const pages = Math.ceil(values.length / 20)
    reviewPage = Math.min(reviewPage, pages - 1)
    const slice = values.slice(reviewPage * 20, reviewPage * 20 + 20)
    mountRegion(
      chosen,
      <>
        {' '}
        <small>已选账户 ID，可复制</small>
        <textarea aria-label="已选账户 ID" readOnly rows="3">
          {values.join('\n')}
        </textarea>
        <div data-review="" role="status">
          核对已选账户…
        </div>
      </>,
    )
    try {
      const result = await lookup({ids: slice})
      if (requestID !== reviewSequence || chosen.hidden) return
      mountRegion(
        $('[data-review]', chosen),
        <>
          {' '}
          {result.items.map((a, index) => (
            <div key={a.id ?? index} className="biz-row">
              <div>
                {label(a)}
                <p translate="no">{a.id}</p>
              </div>
              <button type="button" className="btn small" data-unpick={a.id ?? ''}>
                取消选择
              </button>
            </div>
          ))}
          {pages > 1 && (
            <div className="between">
              <button type="button" className="btn small" data-turn="-1" disabled={!!(reviewPage === 0)}>
                上一页
              </button>
              <span>
                {reviewPage + 1}
                {' / '}
                {pages}
              </span>
              <button
                type="button"
                className="btn small"
                data-turn="1"
                disabled={!!(reviewPage + 1 === pages)}
              >
                下一页
              </button>
            </div>
          )}
        </>,
      )
    } catch (e) {
      if (requestID === reviewSequence) $('[data-review]', chosen).textContent = e.message
    }
  }
  function count() {
    if (!multi) return
    const values = ids()
    $('[data-count]', box).textContent = '已选 ' + values.length
    btn('clear').disabled = btn('chosen').disabled = !values.length
    if (!values.length) chosen.hidden = true
    btn('chosen').textContent = chosen.hidden ? '查看已选' : '收起已选'
    if (!chosen.hidden) review(values)
  }
  function draw() {
    mountRegion(
      results,
      <>
        {' '}
        {current.map((a, index) => {
          const disabled = choices && (!choices.has(a.id) || choices.get(a.id).disabled)
          if (render) return render(a, member(a, has(a.id), disabled))
          if (choices) return member(a, has(a.id), disabled)
          return (
            <div key={index} className="biz-row">
              <div>
                {label(a)}
                <p translate="no">{a.id}</p>
              </div>
              <button
                type="button"
                className="btn small"
                data-customer={a.id ?? ''}
                {...attributeProps(select.allowed(a) ? '' : 'disabled')}
              >
                选择
              </button>
            </div>
          )
        })}
        {!current.length && notice('没有匹配的客户，请更换关键词。')}
      </>,
    )
    count()
  }
  async function load() {
    const token = ++sequence
    btn('prev').disabled = btn('next').disabled = true
    status.textContent = '正在查找…'
    emptyRegion(results)
    try {
      const result = initial || (await lookup({query: field.value.trim(), scope, page, size}))
      initial = null
      if (token !== sequence || !box.isConnected) return
      if (page && !result.items.length) {
        page = 0
        return load()
      }
      current = result.items
      onPage?.(current)
      const pages = Math.max(1, Math.ceil(result.total / size))
      status.textContent =
        result.total + ' 个匹配 · 可登录 ' + result.enabled + ' · 第 ' + (page + 1) + ' / ' + pages + ' 页'
      btn('prev').disabled = !page
      btn('next').disabled = page + 1 >= pages
      draw()
    } catch (e) {
      if (token === sequence && box.isConnected) {
        status.textContent = e.message
        mountRegion(results, control('retry', '重试'))
      }
    }
  }
  field.oninput = () => {
    page = 0
    sequence++
    clearTimeout(timer)
    emptyRegion(results)
    btn('prev').disabled = btn('next').disabled = true
    timer = setTimeout(load, 240)
  }
  field.onkeydown = e => {
    if (e.key === 'Enter') {
      e.preventDefault()
      clearTimeout(timer)
      load()
    }
  }
  btn('prev').onclick = () => {
    page--
    load()
  }
  btn('next').onclick = () => {
    page++
    load()
  }
  if (multi) {
    btn('chosen').onclick = () => {
      chosen.hidden = !chosen.hidden
      count()
    }
    chosen.onclick = e => {
      const {unpick, turn} = e.target.dataset
      if (turn) {
        reviewPage += Number(turn)
        count()
      }
      if (!unpick) return
      if (choices) choices.get(unpick).checked = false
      else selected.delete(unpick)
      draw()
    }
    btn('clear').onclick = () => {
      if (choices)
        for (const item of choices.values()) {
          if (!item.disabled) item.checked = false
        }
      selected.clear()
      draw()
    }
    results.onchange = e => {
      const id = e.target.dataset.customer
      if (!id) return
      if (choices) {
        const source = choices.get(id)
        if (!source || source.disabled) return
        source.checked = e.target.checked
        source.dispatchEvent(new Event('change', {bubbles: true}))
      } else if (e.target.checked) selected.set(id, true)
      else selected.delete(id)
      count()
    }
  }
  results.onclick = e => {
    if (e.target.dataset.directory === 'retry') load()
    if (!select || !e.target.matches('button[data-customer]')) return
    const a = current.find(a => a.id === e.target.dataset.customer)
    if (a && select.allowed(a)) select.pick(a)
  }
  count()
  load()
}

// Keep native controls responsible for submission and validation. For larger
// menus keep only the prompt and selected option in the live select element.
const mounted = new WeakSet()
const singles = [
  '#self-admin select[name=self-account]',
  '#commission-panel select[name=commission_user]',
  '#sheet select[name=account]',
  '#sheet select[name^=station_client_]',
  '#sheet select[name=filter]',
  '#account-limit-overview input[name=account_search]',
  '#host-overview input[name=account]',
].join(',')
const groups = ['#bulletin-targets .checks', '.station-choices', '[data-self-buyers]'].join(',')
function enhance(root) {
  for (const el of root.querySelectorAll(singles)) {
    if (mounted.has(el) || (el.name === 'filter' && !el.form?.querySelector('#commerce-archive'))) continue
    mounted.add(el)
    const options = el.options && new Map([...el.options].map(o => [o.value, o]))
    const compact = options?.size > 25
    function choose(id) {
      if (compact) el.replaceChildren(...[...options.values()].filter(o => !o.value || o.value === id))
      el.value = id
    }
    if (compact) choose(el.value)
    const fold = document.createElement('details')
    fold.className = 'fold'
    mountRegion(
      fold,
      <>
        {' '}
        <summary>{compact ? '查找并更换客户' : '按显示名、备注或 ID 查找'}</summary>
        <div data-picker=""></div>
      </>,
    )
    el.closest('.field').after(fold)
    fold.ontoggle = () => {
      if (!fold.open) return
      const scope =
        el.name === 'account' && el.form?.querySelector('[name=service]')
          ? 'funded'
          : el.name.startsWith('station_client_')
            ? 'enabled'
            : ''
      mountDirectory($('[data-picker]', fold), {
        scope,
        size: 10,
        select: {
          allowed: a => !options || (options.has(a.id) && !options.get(a.id).disabled),
          pick: a => {
            choose(a.id)
            fold.open = false
            el.dispatchEvent(new Event('input', {bubbles: true}))
            el.dispatchEvent(new Event('change', {bubbles: true}))
            if (el.isConnected) el.focus()
          },
        },
      })
    }
  }
  for (const group of root.querySelectorAll(groups)) {
    if (mounted.has(group)) continue
    const inputs = group.querySelectorAll(
      'input[name=accounts], input[name=unit_account], input[name=station_account]',
    )
    if (!inputs.length) continue
    mounted.add(group)
    const entries = new Map([...inputs].map(c => [c.value, c]))
    const multi = document.createElement('div')
    multi.dataset.customerPicker = ''
    const labels = [...entries.values()].map(input => input.closest('label'))
    const compact = entries.size > 25
    function start() {
      mountDirectory(multi, {
        choices: entries,
        scope: inputs[0].name === 'accounts' ? 'enabled' : '',
        size: 10,
      })
    }
    if (compact) {
      group.classList.remove('checks')
      const native = document.createElement('div')
      native.hidden = true
      native.append(...labels)
      group.append(multi, native)
      start()
    } else {
      const fold = document.createElement('details')
      fold.className = 'fold'
      mountRegion(fold, <summary>搜索与跨页选择</summary>)
      fold.append(multi)
      group.append(fold)
      fold.ontoggle = () => {
        for (const label of labels) label.hidden = fold.open
        if (fold.open) start()
      }
    }
  }
}

// Modules open and restore sheets independently. Observe inserted form fields
// only, never rebuild a restored picker or discard its selection.
const match =
  'select[name=account],select[name=filter],select[name=commission_user],select[name=self-account],select[name^=station_client_],input[name=account_search],input[name=account],input[name=station_account],input[name=unit_account],input[name=accounts]'
new MutationObserver(changes => {
  if (
    changes.some(change =>
      [...change.addedNodes].some(n => n.nodeType === 1 && (n.matches(match) || n.querySelector(match))),
    )
  )
    enhance(document)
}).observe(document.body, {subtree: true, childList: true})
