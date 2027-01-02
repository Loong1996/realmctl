// Public pages never send the browser's credentials. A superseded request,
// including one made before the document entered the back/forward cache,
// cannot restore a withdrawn status report.
import {flushSync} from './react-dom.js'
import {setPageLoading} from './ui.js'

export function usePublicSnapshot(endpoint, timeout, refreshButton = null) {
  const [view, setView] = React.useState({phase: 'loading', data: null})
  const [attempt, retry] = React.useReducer(n => n + 1, 0)
  React.useEffect(() => {
    let current,
      suspended = false
    function cancel() {
      if (!current) return
      current.abort()
      current = null
    }
    async function read() {
      if (suspended || current) return
      const task = (current = new AbortController())
      const timer = setTimeout(() => task.abort(), timeout)
      setView(last => ({phase: 'loading', data: last.data}))
      try {
        const response = await fetch(endpoint, {
          credentials: 'omit',
          cache: 'no-store',
          redirect: 'error',
          signal: task.signal,
        })
        if (!response.ok) {
          if (current === task) setView({phase: response.status === 404 ? 'closed' : 'failed', data: null})
          return
        }
        const data = await response.json()
        if (current === task) setView({phase: 'ready', data})
      } catch {
        if (current === task) setView({phase: 'failed', data: null})
      } finally {
        clearTimeout(timer)
        if (current === task) current = null
      }
    }
    function foreground() {
      if (!document.hidden) read()
    }
    function hide() {
      suspended = true
      cancel()
      flushSync(() => setView({phase: 'loading', data: null}))
    }
    function show(event) {
      if (!event.persisted) return
      suspended = false
      read()
    }
    window.addEventListener('pagehide', hide)
    window.addEventListener('pageshow', show)
    let poll
    if (refreshButton) {
      refreshButton.addEventListener('click', read)
      document.addEventListener('visibilitychange', foreground)
      poll = setInterval(foreground, 60000)
    }
    read()
    return () => {
      suspended = true
      cancel()
      clearInterval(poll)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('pageshow', show)
      refreshButton?.removeEventListener('click', read)
      document.removeEventListener('visibilitychange', foreground)
    }
  }, [endpoint, timeout, attempt, refreshButton])
  React.useLayoutEffect(() => {
    if (view.phase !== 'loading') setPageLoading(false)
    if (refreshButton) refreshButton.disabled = view.phase === 'loading'
  }, [view.phase, refreshButton])
  return {...view, retry}
}
