export type Mark = { id: number; url: string; text: string; image?: string }
export type MarkEvent = { type: 'add'; mark: Mark } | { type: 'remove'; id: number } | { type: 'end' | 'empty' }

export function withMarks(text: string, marks: Mark[]) {
  if (!marks.length) return text
  const groups = new Map<string, string[]>()
  for (const mark of marks) {
    const list = groups.get(mark.url) ?? []
    list.push(`[${mark.id}] ${mark.text}${mark.image ? ` 图片：${mark.image}` : ''}`)
    groups.set(mark.url, list)
  }
  const pages = Array.from(groups, ([url, lines]) => `页面：${url}\n${lines.join('\n')}`)
  return [...pages, ...(text ? [`用户说明：${text}`] : [])].join('\n\n')
}

// Serialized into a CDP isolated world in the connected main frame. No extension APIs or keys.
export function installMarkers() {
  const host = document.createElement('div')
  host.style.cssText = 'all:initial;position:fixed;inset:0;pointer-events:none;z-index:2147483647'
  const layer = host.attachShadow({ mode: 'closed' })
  const entries = new Map<number, Element>()
  let next = 1, active = false, depth = 0, frame = 0, lease = 0
  let path: Element[] = []
  const send = (event: MarkEvent) => (window as any).scoutEvent(JSON.stringify(event))
  function outline(el: Element, id?: number) {
    const r = el.getBoundingClientRect()
    if (!el.isConnected || !r.width || !r.height || r.bottom < 0 || r.top > innerHeight) return
    const box = document.createElement('div')
    box.style.cssText = `position:absolute;left:${r.left}px;top:${r.top}px;width:${r.width}px;height:${r.height}px;outline:2px ${id ? 'solid' : 'dashed'} #fa6928;background:#ff70241f`
    if (id) {
      const tag = document.createElement('b')
      tag.textContent = String(id)
      tag.style.cssText = 'position:absolute;left:0;top:0;background:#ed581c;color:white;padding:1px 5px;font:600 12px/16px sans-serif;border-radius:4px'
      box.append(tag)
    }
    layer.append(box)
  }
  function paint() {
    frame = 0
    layer.replaceChildren()
    if (!active) return
    for (const [id, el] of entries) outline(el, id)
    const current = path[depth]
    if (current) outline(current)
  }
  function redraw() { if (!frame) frame = requestAnimationFrame(paint) }
  function aim(event: Event) {
    if (event.target === path[0]) return
    path = event.composedPath().filter((n): n is Element => n instanceof Element)
    depth = 0
    redraw()
  }
  function key(e: KeyboardEvent) {
    if (!['Escape', 'ArrowUp', 'ArrowDown'].includes(e.key)) return
    e.preventDefault(); e.stopImmediatePropagation()
    if (e.key === 'Escape') { stop(); send({ type: 'end' }); return }
    depth = Math.max(0, Math.min(path.length - 1, depth + (e.key === 'ArrowUp' ? 1 : -1)))
    redraw()
  }
  function click(e: Event) {
    e.stopImmediatePropagation(); e.preventDefault()
    if (e.type !== 'click') return
    aim(e)
    const el = path[depth]
    if (!el) return
    for (const [id, node] of entries) {
      if (node !== el) continue
      entries.delete(id); send({ type: 'remove', id }); redraw(); return
    }
    const img = el instanceof HTMLImageElement ? el : null
    const text = (img ? img.alt : (el as HTMLElement).innerText ?? '').trim()
    const src = img?.currentSrc || img?.src
    const image = src && /^https?:\/\//i.test(src) ? src : undefined
    if (!text && !image) { send({ type: 'empty' }); return }
    const id = next++
    entries.set(id, el)
    send({ type: 'add', mark: { id, url: location.href, text, image } })
    redraw()
  }
  let events: AbortController | undefined
  function stop() {
    active = false; events?.abort(); clearTimeout(lease)
    host.remove(); path = []; depth = 0
  }
  function renew() {
    clearTimeout(lease)
    if (active) lease = window.setTimeout(stop, 5000)
    return active
  }
  return {
    start(first: number) {
      stop(); next = first; active = true
      document.documentElement.append(host)
      events = new AbortController()
      const options = { capture: true, signal: events.signal }
      for (const name of ['pointerdown','pointerup','mousedown','mouseup','click','auxclick','dblclick']) {
        window.addEventListener(name, click, options)
      }
      window.addEventListener('pointermove', aim, options)
      window.addEventListener('keydown', key, options)
      window.addEventListener('scroll', redraw, options)
      window.addEventListener('resize', redraw, options)
      window.addEventListener('pagehide', stop, options)
      renew(); redraw()
    },
    stop, renew,
    clear() { entries.clear(); redraw() },
    remove(id: number) { entries.delete(id); redraw() },
    locate(id: number) {
      const el = entries.get(id)
      if (!el?.isConnected) return false
      el.scrollIntoView({ block: 'center', inline: 'nearest' })
      el.animate([{outline: '4px solid #ff682a'}, {outline:'2px solid transparent'}], 1300)
      return true
    },
  }
}
