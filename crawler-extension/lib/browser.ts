import { ref, shallowRef, onUnmounted } from 'vue'
import { installMarkers, type Mark, type MarkEvent } from './marks.ts'
import { NetworkLog, publicURL, responseText } from './network.ts'
import { act, readOnly, stringArg, tools, type Args } from './tools.ts'

type Target = { tabId: number }
type Frame = { id: string; url: string; parentId?: string }
type Evaluation = { result: { value?: any; objectId?: string; subtype?: string }; exceptionDetails?: { exception?: { description: string } } }
type AXNode = { ignored: boolean; role?: { value: string }; name?: { value: string }; backendDOMNodeId?: number; childIds?: string[]; nodeId: string }
export type ToolResult = { text: string; image?: string }
const limited = (s: string) => s.length > 24000 ? s.slice(0, 24000) + '\n…内容已截断' : s
const result = (value: unknown): ToolResult => ({ text: limited(typeof value === 'string' ? value : JSON.stringify(value) ?? '无返回值') })
function valueOf(reply: Evaluation) {
  if (reply.exceptionDetails) throw Error(reply.exceptionDetails.exception?.description?.split('\n')[0] || '页面脚本执行失败')
  if (reply.result.subtype === 'promise') throw Error('仅支持同步表达式')
  return reply.result.value
}
function tree(nodes: AXNode[], offset: number) {
  const depth = new Map<string, number>()
  const lines: string[] = []
  for (const n of nodes) {
    const level = depth.get(n.nodeId) ?? 0
    const role = n.role?.value, name = n.name?.value
    const visible = !n.ignored && role && (name || !['generic','none','InlineTextBox'].includes(role))
    if (visible) lines.push(`${'  '.repeat(Math.min(8, level))}[${n.backendDOMNodeId ?? '-'}] ${role} ${name?.slice(0, 400) ?? ''}`)
    for (const id of n.childIds ?? []) depth.set(id, level + (visible ? 1 : 0))
  }
  return `共 ${lines.length} 行，起始 offset=${offset}\n${lines.slice(offset, offset + 200).join('\n')}`
}

export function useBrowser(notify: (message: string) => void, interrupt: () => void) {
  const target = shallowRef<Target>()
  const url = ref(''), busy = ref(false), controlled = ref(false), marking = ref(false)
  const marks = ref<Mark[]>([]), request = ref('')
  let decide: ((grant: boolean) => void) | undefined
  let frameId = '', markerContext = 0, nextId = 1, generation = 0
  let port: chrome.runtime.Port | undefined
  let heartbeat: number | undefined
  const network = new NetworkLog()
  function send<T = any>(at: Target, name: string, params: object = {}): Promise<T> {
    if (target.value !== at) throw Error('连接已失效')
    return chrome.debugger.sendCommand(at, name, params) as Promise<T>
  }
  function reset() {
    generation++; target.value = undefined; controlled.value = marking.value = false
    decide?.(false); network.clear(); frameId = url.value = ''; markerContext = 0
    clearInterval(heartbeat)
    if (port) {
      // Normal detach already released this tab; disarm the worker's close handler.
      try { port.postMessage(null) } catch { /* worker already gone */ }
      port.disconnect(); port = undefined
    }
  }
  async function disconnect() {
    const at = target.value
    if (!at) return
    interrupt(); controlled.value = false; generation++
    if (markerContext) void marker('stop()').catch(() => {})
    try { await chrome.debugger.detach(at) } catch { /* already detached */ }
    if (target.value === at) reset()
  }
  function lost(source: chrome.debugger.Debuggee) {
    if (!target.value || source.tabId !== target.value.tabId) return
    interrupt(); reset(); notify('调试连接已断开，请重新连接。')
  }
  function setFrame(frame: Frame) {
    if (frame.parentId) return
    if (!/^https?:\/\//i.test(frame.url)) {
      notify('仅支持普通 HTTP(S) 网页，已断开。'); void disconnect(); return
    }
    frameId = frame.id; url.value = publicURL(frame.url)
    marking.value = false; markerContext = 0
  }
  function event(source: chrome.debugger.Debuggee, method: string, data?: any) {
    if (!target.value || source.tabId !== target.value.tabId) return
    if (method === 'Page.frameNavigated') setFrame(data.frame)
    if (method === 'Page.navigatedWithinDocument' && data.frameId === frameId) url.value = publicURL(data.url)
    if (method === 'Network.responseReceived') network.add(data.requestId, data.response)
    if (method !== 'Runtime.bindingCalled' || !marking.value || !markerContext || data.name !== 'scoutEvent' || data.executionContextId !== markerContext) return
    const e: MarkEvent = JSON.parse(data.payload)
    if (e.type === 'end') marking.value = false
    if (e.type === 'empty') notify('这个元素没有可用文字或图片，请尝试选择父元素。')
    if (e.type === 'add') {
      e.mark.url = publicURL(e.mark.url)
      if (e.mark.image) e.mark.image = publicURL(e.mark.image)
      marks.value.push(e.mark); nextId = e.mark.id + 1
    }
    if (e.type === 'remove') marks.value = marks.value.filter(m => m.id !== e.id)
  }
  async function connect() {
    if (busy.value || target.value) return
    busy.value = true
    try {
      const id = (await chrome.tabs.query({ currentWindow: true, active: true }))[0]?.id
      if (id == null) throw Error('请先打开目标网页。')
      const at = { tabId: id }
      await chrome.debugger.attach(at, '1.3')
      target.value = at; generation++
      const channel = chrome.runtime.connect({ name: 'scout-panel' })
      port = channel
      const channelLost = () => {
        if (target.value !== at || port !== channel) return
        clearInterval(heartbeat)
        port = undefined
        notify('扩展后台连接中断，已停止网页控制，请重新连接。')
        void disconnect()
      }
      channel.onDisconnect.addListener(channelLost)
      channel.postMessage(id)
      // MV3 closes idle workers after ~30 s. An open port alone does not renew the lease.
      heartbeat = window.setInterval(() => {
        try { channel.postMessage(id) } catch { channelLost() }
      }, 15000)
      await send(at, 'Page.enable')
      const { frameTree } = await send(at, 'Page.getFrameTree')
      setFrame(frameTree.frame)
      await send(at, 'Runtime.enable')
      await send(at, 'Network.enable', { maxTotalBufferSize: 5000000, maxResourceBufferSize: 1000000 })
    } catch {
      await disconnect(); notify('无法连接，请打开普通网页并关闭该页的其他调试器。')
    } finally { busy.value = false }
  }
  function ask(name: string, signal: AbortSignal) {
    return new Promise<boolean>(resolve => {
      request.value = name
      const abort = () => decide?.(false)
      decide = grant => {
        signal.removeEventListener('abort', abort)
        request.value = ''; decide = undefined; resolve(grant)
      }
      signal.addEventListener('abort', abort, { once: true })
    })
  }
  async function control(agent: boolean) {
    const at = target.value
    if (!at || busy.value) return
    busy.value = true
    if (!agent) { controlled.value = false; generation++ }
    try {
      if (marking.value) { await marker('stop()'); marking.value = false }
      // Browser-level lock also covers frames. Detaching the debugger releases the lock.
      await send(at, 'Input.setIgnoreInputEvents', { ignore: agent })
      if (at === target.value) { controlled.value = agent; decide?.(agent) }
    } catch {
      await disconnect(); notify('切换控制权失败，已断开连接。')
    } finally { busy.value = false }
  }
  async function world(at: Target) {
    const { executionContextId } = await send(at, 'Page.createIsolatedWorld', { frameId, worldName: 'WebLoom Scout' })
    return executionContextId as number
  }
  async function marker(command: string) {
    if (!target.value || !markerContext) return false
    return valueOf(await send(target.value, 'Runtime.evaluate', { contextId: markerContext, expression: `globalThis.scoutMarks.${command}`, returnByValue: true }))
  }
  async function toggleMarks() {
    const at = target.value
    if (!at || controlled.value || busy.value) return
    busy.value = true
    try {
      if (marking.value) { await marker('stop()'); marking.value = false; return }
      if (!markerContext) {
        const contextId = await world(at)
        await send(at, 'Runtime.addBinding', { name: 'scoutEvent', executionContextId: contextId })
        valueOf(await send(at, 'Runtime.evaluate', { contextId, expression: `globalThis.scoutMarks = (${installMarkers.toString()})(); true` }))
        markerContext = contextId
      }
      await marker(`start(${nextId})`); marking.value = true
    } catch { marking.value = false; markerContext = 0; notify('当前页面无法标注，请等页面加载完成后重试。') }
    finally { busy.value = false }
  }
  function clearMarks(id?: number) {
    marks.value = id ? marks.value.filter(m => m.id !== id) : []
    void marker(id ? `remove(${id})` : 'clear()').catch(() => {})
  }
  async function locate(id: number) {
    if (controlled.value) return
    if (!await marker(`locate(${id})`).catch(() => false)) notify('原元素已不在当前页面，仍可发送已标注的内容。')
  }
  const timer = setInterval(() => {
    if (marking.value) void marker('renew()').then(active => { if (!active) marking.value = false }).catch(() => { marking.value = false })
  }, 1200)
  window.addEventListener('pagehide', disconnect)
  chrome.debugger.onDetach.addListener(lost)
  chrome.debugger.onEvent.addListener(event)
  onUnmounted(() => {
    window.removeEventListener('pagehide', disconnect)
    clearInterval(timer); void disconnect()
    chrome.debugger.onDetach.removeListener(lost); chrome.debugger.onEvent.removeListener(event)
  })

  // Each user turn has its own lease. A takeover invalidates older writes, even after re-grant.
  function runner(signal: AbortSignal) {
    const at = target.value, lease = generation
    let refused = false
    return async (name: string, args: Args): Promise<ToolResult> => {
      signal.throwIfAborted()
      if (!at || target.value !== at) throw Error('未连接目标网页，请用户连接后重试。')
      const attached = at
      const spec = tools.find(t => t.function.name === name)?.function.parameters
      if (!spec || !args || typeof args !== 'object' || Array.isArray(args)) throw Error('工具或参数错误')
      for (const key of spec.required) if (!Object.hasOwn(args, key)) throw Error(`缺少参数 ${key}`)
      for (const [key, val] of Object.entries(args)) {
        const type = Object.hasOwn(spec.properties, key) && (spec.properties[key] as { type: string }).type
        if (type === 'integer' ? !Number.isSafeInteger(val) : typeof val !== type) throw Error(`参数 ${key} 错误`)
      }
      const write = !readOnly.has(name)
      if (write && lease === generation && !controlled.value && !refused) refused = !await ask(name, signal)
      function call(method: string, params: object = {}) {
        signal.throwIfAborted()
        if (write && (lease !== generation || refused || !controlled.value)) throw Error('当前只读，请停止操作，根据已有信息继续。')
        return send(attached, method, params)
      }
      switch (name) {
        case 'browser_snapshot': {
          const { nodes } = await call('Accessibility.getFullAXTree')
          return result(`${url.value}\n${tree(nodes, Math.max(0, Number(args.offset) || 0))}`)
        }
        case 'browser_screenshot': {
          const { data } = await call('Page.captureScreenshot', { format: 'jpeg', quality: 65 })
          return { text: '当前页面截图', image: `data:image/jpeg;base64,${data}` }
        }
        case 'browser_network_requests': return result(network.list())
        case 'browser_network_response': {
          const requestId = stringArg(args, 'id')
          if (!network.canRead(requestId)) throw Error('未观察到该文本响应')
          return result(responseText(await call('Network.getResponseBody', { requestId })))
        }
        case 'browser_wait_for': {
          const text = stringArg(args, 'text')
          const until = Date.now() + 10000
          while (Date.now() < until) {
            const contextId = await world(at)
            if (valueOf(await call('Runtime.evaluate', { contextId, expression: `document.body?.innerText.includes(${JSON.stringify(text)})` }))) return result('已出现')
            await new Promise(resolve => setTimeout(resolve, 250))
          }
          throw Error('等待超时')
        }
        case 'browser_navigate': {
          const dest = new URL(stringArg(args, 'url'))
          if (!/^https?:$/.test(dest.protocol) || dest.username || dest.password) throw Error('仅支持普通 HTTP(S) 地址')
          const response = await call('Page.navigate', { url: dest.href })
          if (response.errorText) throw Error('页面加载失败')
          return result('已发起导航，等待目标内容出现后重新观察')
        }
        case 'browser_navigate_back': case 'browser_navigate_forward': {
          const { entries, currentIndex } = await call('Page.getNavigationHistory')
          const entry = entries[currentIndex + (name.endsWith('back') ? -1 : 1)]
          if (!entry || !/^https?:\/\//i.test(entry.url)) throw Error('没有可用历史页面')
          await call('Page.navigateToHistoryEntry', { entryId: entry.id }); return result('已发起导航')
        }
      }
      const { executionContextId: contextId } = await call('Page.createIsolatedWorld', { frameId, worldName: 'WebLoom Actions' })
      if (name === 'browser_evaluate') {
        const expression = stringArg(args, 'expression')
        return result(valueOf(await call('Runtime.evaluate', { expression, contextId, timeout: 3000, returnByValue: true })))
      }
      let objectId: string | undefined
      if (args.ref) {
        const resolved = await call('DOM.resolveNode', { backendNodeId: args.ref, executionContextId: contextId })
        objectId = resolved.object.objectId
      } else {
        const expression = args.selector ? `document.querySelector(${JSON.stringify(args.selector)})`
          : name === 'browser_scroll' ? 'document.scrollingElement' : name === 'browser_press_key' ? 'document.activeElement' : ''
        if (!expression) throw Error('需要 ref 或 selector')
        objectId = (await call('Runtime.evaluate', { contextId, expression })).result.objectId
      }
      if (!objectId) throw Error('找不到目标元素')
      try {
        return result(valueOf(await call('Runtime.callFunctionOn', { objectId, functionDeclaration: act.toString(),
          arguments: [{ value: name.slice(8) }, { value: args }], returnByValue: true })))
      } finally {
        if (at === target.value) void send(at, 'Runtime.releaseObject', { objectId }).catch(() => {})
      }
    }
  }
  return { target, url, busy, controlled, marking, marks, request, connect, disconnect, control, refuse: () => decide?.(false),
    toggleMarks, clearMarks, locate, runner }
}
