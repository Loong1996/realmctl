import {icon} from './ui.js'
import {ui, request} from './state.js'
import {t} from './i18n.js'
import {open, close, notify} from './sheet.js'

const common = ['routes', 'templates', 'resources', 'traffic', 'activity', 'jobs']
const presets = {
  personal: [...common, 'groups', 'ports', 'dispatch-quota'],
  business: [...common, 'commerce', 'accounting', 'selfservice'],
}
function recommendedFavorites() {
  const purpose =
    ui.state.menu?.use_case || (ui.state.disabled_pages?.includes('commerce') ? 'personal' : 'business')
  return presets[purpose] || presets.personal
}

// Always resolve IDs against the live, authorized menu, even for saved lists.
export function favorites(groups) {
  if (ui.state.staff) return []
  const items = new Map(groups.flatMap(([, rows]) => rows.map(row => [row[1], row])))
  return (ui.state.menu?.favorites ?? recommendedFavorites()).map(id => items.get(id)).filter(Boolean)
}

function FavoriteEditor({groups, initial}) {
  const [chosen, setChosen] = React.useState(initial)
  const [search, setSearch] = React.useState('')
  const [adding, setAdding] = React.useState(false)
  const field = React.useRef(null)
  const list = React.useRef(null)
  const focus = React.useRef(null)
  const offered = new Map(groups.flatMap(([group, rows]) => rows.map(row => [row[1], {group, row}])))
  const all = chosen ?? recommendedFavorites()
  const visible = all.filter(id => offered.has(id))
  const query = search.normalize('NFKC').trim().toLowerCase()
  const available = [...offered].filter(
    ([id, {row, group}]) =>
      !all.includes(id) &&
      [id, row[2], t(row[2]), group, t(group)].some(key => key.toLowerCase().includes(query)),
  )
  React.useLayoutEffect(() => {
    if (adding) field.current.focus({preventScroll: true})
    else if (focus.current) {
      const button = list.current.querySelector('[data-key="' + focus.current + '"] button:not(:disabled)')
      button?.focus()
      focus.current = null
    }
  }, [adding, chosen])
  function move(id, delta) {
    const other = visible[visible.indexOf(id) + delta]
    if (!other) return
    const next = all.slice()
    const i = next.indexOf(id),
      j = next.indexOf(other)
    ;[next[i], next[j]] = [next[j], next[i]]
    setChosen(next)
  }
  function action(label, glyph, onClick, disabled, name) {
    return (
      <button
        type="button"
        className="tool"
        aria-label={t(label) + ' · ' + t(name)}
        title={t(label)}
        onClick={onClick}
        disabled={disabled}
      >
        {icon(glyph)}
      </button>
    )
  }
  return (
    <div className="favorites-editor">
      <input type="hidden" name="favorites" value={JSON.stringify(chosen)} />
      <div className="between">
        <button
          type="button"
          className="btn small"
          aria-expanded={adding}
          onClick={() => {
            setAdding(!adding)
            setSearch('')
          }}
        >
          {icon(adding ? 'back' : 'add')}
          {t(adding ? '返回常用' : '添加常用入口')}
        </button>
        <button
          type="button"
          className="btn small plain"
          onClick={() => {
            setChosen(null)
            setAdding(false)
          }}
        >
          {t('恢复推荐')}
        </button>
      </div>
      {adding ? (
        <>
          <label className="search">
            {icon('search')}
            <input
              ref={field}
              type="search"
              autoComplete="off"
              aria-label={t('搜索功能')}
              placeholder={t('搜索功能')}
              value={search}
              onChange={e => setSearch(e.target.value)}
              onKeyDown={e => {
                if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                  e.preventDefault()
                  list.current.querySelector('button')?.click()
                }
              }}
            />
          </label>
          <div ref={list}>
            {available.map(([id, {group, row}]) => (
              <button
                type="button"
                key={id}
                className="favorite-add"
                data-key={id}
                onClick={() => {
                  focus.current = id
                  setChosen([...all, id])
                  setSearch('')
                  setAdding(false)
                }}
              >
                {icon(row[3])}
                <span>
                  {t(row[2])}
                  <small>{t(group)}</small>
                </span>
                {icon('add')}
              </button>
            ))}
            {!available.length && <p role="status">{t('没有可添加的入口。')}</p>}
          </div>
        </>
      ) : (
        <div ref={list}>
          {visible.map((id, i) => {
            const [, , name, glyph] = offered.get(id).row
            return (
              <div className="favorite-row" key={id} data-key={id}>
                {icon(glyph)}
                <span>{t(name)}</span>
                {action('上移', 'up', () => move(id, -1), i === 0, name)}
                {action('下移', 'down', () => move(id, 1), i === visible.length - 1, name)}
                {action(
                  '从常用移除',
                  'close',
                  () => {
                    focus.current = visible[i + 1] || visible[i - 1]
                    setChosen(all.filter(key => key !== id))
                  },
                  false,
                  name,
                )}
              </div>
            )
          })}
          {!visible.length && <p role="status">{t('还没有常用入口。')}</p>}
        </div>
      )}
      <small>{t('仅调整常用入口和顺序，分类与应用设置不变。')}</small>
    </div>
  )
}

export function FavoriteToggle({id, label, pinned}) {
  const hint = t(pinned ? '从常用移除' : '添加到常用')
  return (
    <button
      className="feature-pin"
      type="button"
      data-do="favorites"
      data-page={id}
      aria-pressed={pinned}
      title={hint}
      aria-label={hint + ' · ' + t(label)}
    >
      {icon('star')}
    </button>
  )
}

export async function editFavorites(groups, saved, trigger) {
  if (ui.state.staff) return
  const catalog = await request('/apps')
  if (!ui.state || ui.state.staff || !trigger.isConnected) return
  const initial = catalog.menu?.favorites ?? null
  async function save(favorites) {
    const result = await request('/apps', {action: 'favorites', revision: catalog.revision, favorites})
    close()
    saved(result.menu)
    notify('菜单已保存')
  }
  const id = trigger.dataset.page
  if (id) {
    if (!groups.some(([, rows]) => rows.some(row => row[1] === id)) || catalog.hidden?.includes(id)) return
    // Merge a quick toggle with the latest order, including entries belonging
    // to apps temporarily unavailable on this controller.
    const list = initial ?? recommendedFavorites()
    const remove = trigger.getAttribute('aria-pressed') === 'true'
    if (list.includes(id) === remove) await save(remove ? list.filter(key => key !== id) : [...list, id])
    else saved(catalog.menu)
    return
  }
  open({
    title: '编辑常用',
    apply: '保存菜单',
    body: <FavoriteEditor groups={groups} initial={initial} />,
    confirm: form => save(JSON.parse(form.get('favorites'))),
  })
}
