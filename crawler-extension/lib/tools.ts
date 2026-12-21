const str = { type: 'string' }, num = { type: 'number' }, nodeRef = { type: 'integer', description: '当前快照中的元素 ref' }
const element = { ref: nodeRef, selector: { type: 'string', description: '没有 ref 时可用 CSS 选择器' } }
function tool(name: string, description: string, properties: Record<string, object> = {}, required: string[] = []) {
  return { type: 'function', function: { name: `browser_${name}`, description,
    parameters: { type: 'object', properties, required, additionalProperties: false } } }
}
export const tools = [
  tool('snapshot', '读取当前网页的可访问性树和元素 ref。offset 为起始行。', { offset: num }),
  tool('screenshot', '截取当前页面可视区域，仅在需要视觉信息且模型支持图片时调用。'),
  tool('network_requests', '列出最近观察到的网络响应，含 id、URL、状态、类型。'),
  tool('network_response', '读取已观察到的文本或 JSON 响应。', { id: str }, ['id']),
  tool('wait_for', '等待网页出现指定文本，最长 10 秒。', { text: str }, ['text']),
  tool('evaluate', '在隔离环境中执行同步 JavaScript 表达式，仅提取页面数据，返回可序列化值。', { expression: str }, ['expression']),
  tool('click', '点击 ref 或 selector 对应的元素。', element),
  tool('hover', '模拟元素悬停事件。', element),
  tool('type', '替换输入框内容，不支持密码。', { ...element, text: str }, ['text']),
  tool('select_option', '按值选择下拉选项。', { ...element, value: str }, ['value']),
  tool('press_key', '向元素或焦点派发按键事件，例如 Enter。', { ...element, key: str }, ['key']),
  tool('scroll', '滚动指定元素或网页，单位像素，正数向下。', { ...element, delta: num }, ['delta']),
  tool('navigate', '在当前页打开普通 HTTP(S) 地址。', { url: str }, ['url']),
  tool('navigate_back', '在当前页后退。'), tool('navigate_forward', '在当前页前进。'),
]
export const readOnly = new Set(['browser_snapshot','browser_screenshot','browser_network_requests','browser_network_response','browser_wait_for'])
export type Args = Record<string, unknown>
export function stringArg(args: Args, name: string) {
  const value = args[name]
  if (typeof value !== 'string' || !value) throw Error(`缺少字符串参数 ${name}`)
  return value
}

// Native page input is suspended. Dispatch DOM actions without unlocking the page between calls.
export function act(this: HTMLElement, action: string, args: Record<string, any>) {
  const el = this
  if (!el?.isConnected) throw Error('元素已失效，请重新观察')
  if (action === 'scroll') {
    el.scrollBy({ top: args.delta, behavior: 'instant' }); return '已滚动'
  }
  el.scrollIntoView({ block: 'center', inline: 'nearest', behavior: 'instant' })
  if (action === 'click') {
    const link = el.closest('a')
    if (link?.target && link.target !== '_self') throw Error('请用 navigate 在当前页打开链接')
    el.click()
  } else if (action === 'hover') {
    for (const type of ['pointerover','mouseover','mouseenter','mousemove']) {
      el.dispatchEvent(new MouseEvent(type, { bubbles: type !== 'mouseenter', view: window }))
    }
  } else if (action === 'press_key') {
    el.focus()
    for (const type of ['keydown','keyup']) el.dispatchEvent(new KeyboardEvent(type, { key: args.key, bubbles: true, cancelable: true }))
  } else if (action === 'type' || action === 'select_option') {
    if (action === 'select_option' && el instanceof HTMLSelectElement) {
      if (![...el.options].some(opt => opt.value === args.value)) throw Error('选项不存在')
      el.value = args.value
    } else if (action === 'type' && (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement)) {
      if (['password','file','hidden'].includes(el.type)) throw Error('不支持此输入类型')
      el.focus(); el.value = args.text
    } else throw Error('元素类型不匹配')
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
  } else throw Error('未知操作')
  return '事件已派发，请通过快照确认页面变化'
}
