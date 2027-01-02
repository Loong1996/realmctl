// A classic, same-origin script runs before the first stylesheet. Start the
// public request in parallel with the module graph, without caching branding
// or carrying the previous site's appearance across a reinstall.
;(() => {
  const root = document.documentElement
  const start = document.currentScript
  let mode
  try {
    mode = localStorage.getItem('hopaxis-theme')
    if (localStorage.getItem('hopaxis-language') === 'en') root.lang = 'en'
  } catch {}
  root.dataset.dark = String(
    mode === 'dark' || (mode !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches),
  )
  // Display one indicator for both the first view and its theme. A small
  // delay avoids a flash on fast visits. Never hold a ready page for animation.
  const loader = document.createElement('div')
  loader.id = 'page-loader'
  loader.setAttribute('role', 'status')
  loader.setAttribute('translate', 'no')
  const reduce = matchMedia('(prefers-reduced-motion: reduce)')
  let mark, fade
  const still = () => reduce.matches || root.dataset.themeMotion === 'off'
  const motion = () => {
    if (still()) {
      mark.pauseAnimations()
      mark.setCurrentTime(0)
    } else mark.unpauseAnimations()
  }
  const caption = document.createElement('span')
  const retry = document.createElement('button')
  retry.type = 'button'
  retry.className = 'btn small'
  retry.onclick = () => location.reload()
  let delayed, slow
  const update = () => {
    if (!document.body) return
    if (root.hasAttribute('data-theme-pending') || root.hasAttribute('data-page-loading')) {
      // A fresh theme sheet can arrive during the handover. Resume the same
      // flight instead of removing the icon and starting over from the river.
      if (fade) {
        fade.onfinish = null
        fade.cancel()
        fade = null
        loader.inert = false
        motion()
        reduce.addEventListener('change', motion)
        if (!retry.isConnected) slow = setTimeout(() => loader.append(retry), 12000)
        return
      }
      if (delayed || loader.isConnected) return
      delayed = setTimeout(() => {
        delayed = null
        const english = root.lang === 'en'
        caption.textContent = english ? 'Loading…' : '正在加载…'
        retry.textContent = english ? 'Reload' : '重新加载'
        // Only parse the SVG shipped at build time. No site data is markup.
        mark ??= new DOMParser().parseFromString(HOPAXIS_FLIGHT_SVG, 'image/svg+xml').documentElement
        loader.inert = false
        loader.replaceChildren(mark, caption)
        document.body.prepend(loader)
        mark.setCurrentTime(0)
        motion()
        if (!still()) loader.animate([{opacity: 0}, {opacity: 1}], {duration: 140, easing: 'ease-out'})
        reduce.addEventListener('change', motion)
        slow = setTimeout(() => loader.append(retry), 12000)
      }, 150)
    } else {
      clearTimeout(delayed)
      clearTimeout(slow)
      delayed = null
      reduce.removeEventListener('change', motion)
      if (!loader.isConnected || fade) return
      if (still()) return loader.remove()
      // Keep flying through the dissolve. The page is interactive immediately.
      loader.inert = true
      fade = loader.animate([{opacity: getComputedStyle(loader).opacity}, {opacity: 0}], {
        duration: 200,
        easing: 'ease-out',
      })
      fade.onfinish = () => {
        loader.remove()
        fade = null
      }
    }
  }
  start.loading = active => {
    root.toggleAttribute('data-page-loading', active)
    update()
  }
  root.dataset.pageLoading = ''
  document.addEventListener('readystatechange', update, {once: true})

  // The public response, its sheets, and a switch from the lightweight
  // sign-in sheet to the authenticated layout may finish in any order.
  const pending = new Set()
  let timer, resolve
  const reveal = () => {
    clearTimeout(timer)
    pending.clear()
    delete root.dataset.themePending
    update()
    resolve()
  }
  start.hold = () => {
    if (!pending.size) {
      root.dataset.themePending = ''
      update()
      start.ready = new Promise(done => {
        resolve = done
      })
      timer = setTimeout(reveal, 3000)
    }
    const release = () => {
      if (pending.delete(release) && !pending.size) reveal()
    }
    pending.add(release)
    return release
  }
  start.release = start.hold()
  start.response = fetch('/api/v2/public/theme', {
    mode: 'same-origin',
    credentials: 'omit',
    cache: 'no-store',
    redirect: 'error',
  }).catch(() => null)
})()
