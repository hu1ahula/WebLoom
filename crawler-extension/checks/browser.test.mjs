import test from 'node:test'
import assert from 'node:assert/strict'
import { resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { chromium } from 'playwright-core'

// A separate, temporary Chromium profile loads only the built MV3 extension.
const executablePath = process.env.SCOUT_CHROMIUM
const skip = executablePath ? false : '设置 SCOUT_CHROMIUM 指向支持加载扩展的 Chromium 后执行'
const schema = { type: 'object', additionalProperties: false, properties: { price: { type: 'number' } } }
const call = (name, args = {}) => ({ name: `browser_${name}`, arguments: JSON.stringify(args) })
const complete = content => ({ content })
const calls = (...actions) => ({ tool_calls: actions.map((fn, index) => ({ index, id: `tool-${index}`, type: 'function', function: fn })) })
async function until(fn, label) {
  for (let i = 0; i < 100; i++) { if (await fn()) return; await sleep(50) }
  assert.fail(label)
}

async function setup(t, simulateIdle = false) {
  const extension = resolve('.output/chrome-mv3')
  const context = await chromium.launchPersistentContext('', { headless: true, executablePath,
    viewport: { width: 360, height: 740 }, args: [`--disable-extensions-except=${extension}`, `--load-extension=${extension}`] })
  t.after(() => context.close())
  context.setDefaultTimeout(4000)
  const worker = context.serviceWorkers()[0] ?? await context.waitForEvent('serviceworker')
  const panel = await context.newPage(), errors = [], requests = [], replies = []
  panel.on('pageerror', e => errors.push(e.message))
  if (simulateIdle) {
    await panel.clock.install()
    await panel.addInitScript(() => {
      window.pulses = []
      const connect = chrome.runtime.connect.bind(chrome.runtime)
      chrome.runtime.connect = (...args) => {
        const port = connect(...args)
        const send = port.postMessage.bind(port)
        port.postMessage = id => {
          if (Number.isInteger(id)) window.pulses.push(id)
          send(id)
        }
        return port
      }
    })
  }
  await panel.addInitScript(() => {
    // Simulate the Chrome host permission prompt and clipboard only. Debugger APIs are real.
    chrome.permissions.request = async () => true
    chrome.permissions.contains = async () => true
    navigator.clipboard.writeText = async text => { window.copied = text }
  })
  await panel.route('https://mock.test/**', async route => {
    const body = route.request().postDataJSON()
    requests.push(body)
    const delta = replies.shift() ?? complete('没有配置模拟回复')
    await route.fulfill({ contentType: 'text/event-stream', headers: { 'Access-Control-Allow-Origin': '*' },
      body: `data: ${JSON.stringify({ choices: [{ delta }], usage: { total_tokens: 100 } })}\n\ndata: [DONE]\n\n` })
  })
  await panel.goto(worker.url().replace('background.js', 'sidepanel.html'))
  const button = name => panel.getByRole('button', { name, exact: true })
  const click = name => button(name).evaluate(el => { if (el.disabled) throw Error('操作不可用：' + el.textContent); el.click() })
  const visible = name => button(name).waitFor({ state: 'visible' })
  const ready = () => visible('发送')
  await click('模型设置')
  await panel.locator('input[type=url]').fill('https://mock.test/v1')
  await panel.getByPlaceholder('Model ID').fill('fixture')
  await panel.locator('input[type=password]').fill('fixture-only')
  await click('保存设置')
  await panel.locator('dialog').waitFor({ state: 'detached' })
  const page = await context.newPage()
  await page.route('**/*', route => route.fulfill({ contentType: 'text/html; charset=utf-8', body: `<!doctype html><meta charset=utf-8>
    <div><button id="item" onclick="document.title+='!'">商品</button><span>售价 999</span></div>
    <input aria-label="关键词"><select><option value="a">A</option><option value="b">B</option></select>
    <a href="/next">详情</a><img alt="实物图" src="data:,mock">` }))
  await page.goto('http://shop.test/')
  await click('连接当前页'); await visible('授权 Agent')
  await until(() => button('开始标注').isEnabled(), '连接调试器')
  const send = async text => {
    await panel.getByLabel('采集需求').evaluate((el, text) => { el.value = text; el.dispatchEvent(new Event('input')) }, text)
    await click('发送')
  }
  return { context, panel, page, click, send, visible, ready, requests, replies, errors }
}

test('真实扩展：空闲期间仅为当前连接发送心跳，断开后停止', { skip }, async t => {
  const { panel, click, visible, errors } = await setup(t, true)
  const pulses = () => panel.evaluate(() => window.pulses)
  const [id] = await pulses()
  assert.ok(Number.isInteger(id))
  await panel.clock.runFor(46000)
  assert.deepEqual(await pulses(), [id, id, id, id])
  await visible('授权 Agent')
  await click('断开连接'); await visible('连接当前页')
  await panel.clock.runFor(46000)
  assert.equal((await pulses()).length, 4)
  assert.deepEqual(errors, [])
})

test('真实扩展：标注层级、取消、跨站追加、模型工具及复制', { skip }, async t => {
  const { panel, page, click, send, visible, ready, requests, replies, errors } = await setup(t)
  await click('开始标注'); await visible('结束标注')
  await page.mouse.move(18, 14); await page.keyboard.press('ArrowUp'); await page.mouse.click(18, 14)
  const marks = panel.locator('.attachments')
  await until(async () => (await marks.allInnerTexts()).join().includes('售价'), '选择父元素')
  await page.mouse.click(18, 14); await marks.waitFor({ state: 'detached' })
  await page.keyboard.press('ArrowDown'); await page.mouse.click(18, 14)
  await marks.waitFor(); assert.doesNotMatch(await marks.innerText(), /售价/)
  await page.keyboard.press('Escape'); await visible('开始标注')
  assert.equal(await page.title(), '')
  await page.goto('http://details.test/'); await click('开始标注'); await visible('结束标注')
  await page.locator('span').click(); await until(async () => (await marks.innerText()).includes('售价'), '跨页追加')
  replies.push(calls(call('snapshot')), complete('结构如下：\n```json\n' + JSON.stringify(schema) + '\n```'))
  await send('生成 Schema'); await ready()
  assert.equal(requests.length, 2, await panel.locator('main').innerText())
  const message = requests[0].messages.at(-1).content
  assert.match(message, /shop.test/); assert.match(message, /details.test/)
  assert.doesNotMatch(JSON.stringify(requests), /fixture-only/)
  assert.match(requests[1].messages.at(-1).content, /商品/)
  await click('复制'); assert.deepEqual(JSON.parse(await panel.evaluate(() => window.copied)), schema)
  assert.equal(await panel.evaluate(() => document.documentElement.scrollWidth), 360)
  assert.deepEqual(errors, [])
})

test('真实扩展：授权、持续控制、跨站输入互斥、接管与侧栏关闭清理', { skip }, async t => {
  const { panel, page, send, visible, ready, click, replies, requests, errors } = await setup(t)
  replies.push(calls(call('evaluate', { expression: 'document.title="bad"' })), complete('保持只读'))
  await send('试读'); await visible('允许操作'); await click('拒绝'); await ready()
  assert.equal(await page.title(), '')
  replies.push(calls(call('click', { selector: '#item' }), call('type', { selector: 'input', text: '样本' }),
    call('select_option', { selector: 'select', value: 'b' })), complete('操作完成'))
  await send('试操作'); await visible('允许操作'); await click('允许操作'); await ready()
  assert.equal(await page.title(), '!', JSON.stringify(requests.at(-1).messages.slice(-3)))
  assert.equal(await page.locator('input').inputValue(), '样本')
  assert.equal(await page.locator('select').inputValue(), 'b')
  await page.mouse.click(18, 14); assert.equal(await page.title(), '!')
  replies.push(calls(call('navigate', { url: 'http://details.test/' })), complete('已跳转'))
  await send('跨站'); await ready(); await page.waitForURL('http://details.test/')
  await page.mouse.click(18, 14); assert.equal(await page.title(), '')
  await click('用户接管'); await visible('授权 Agent'); await page.mouse.click(18, 14)
  assert.equal(await page.title(), '!')
  await click('授权 Agent'); await visible('用户接管')
  await panel.close(); await sleep(500); await page.mouse.click(18, 14)
  assert.equal(await page.title(), '!!')
  assert.deepEqual(errors, [])
})

test('真实扩展：快照定位、响应读取、执行中接管使旧操作失效', { skip }, async t => {
  const { panel, page, send, ready, click, replies, requests, visible, errors } = await setup(t)
  await page.route('**/products', r => r.fulfill({ json: { price: 123, token: 'mock-private' } }))
  await page.evaluate(() => fetch('/products').then(r => r.json()))
  replies.push(calls(call('snapshot'), call('network_requests')), complete('列表'))
  await send('读取列表'); await ready()
  const [snapshot, network] = requests.at(-1).messages.slice(-2)
  const ref = Number(snapshot.content.match(/\[(\d+)\] button 商品/)?.[1]); assert.ok(ref)
  const id = JSON.parse(network.content).find(row => row.url.endsWith('/products')).id
  await click('授权 Agent'); await visible('用户接管')
  replies.push(calls(call('click', { ref }), call('network_response', { id }), call('evaluate', { expression: 'document.querySelector("span").innerText' })), complete('样本'))
  await send('查看价格'); await ready()
  assert.equal(await page.title(), '!')
  const results = requests.at(-1).messages.slice(-3)
  assert.match(results[1].content, /123/); assert.doesNotMatch(results[1].content, /mock-private/)
  assert.match(results[2].content, /999/)
  replies.push(calls(call('wait_for', { text: '已接管' }), call('click', { ref })), complete('结束'))
  await send('等待'); await panel.getByText('browser_wait_for').waitFor()
  await click('用户接管'); await visible('授权 Agent'); await click('授权 Agent'); await visible('用户接管')
  await page.evaluate(() => document.body.append('已接管')); await ready()
  assert.equal(await page.title(), '!')
  assert.match(requests.at(-1).messages.at(-1).content, /只读/)
  await click('断开连接'); await visible('连接当前页')
  await page.mouse.click(18, 14); assert.equal(await page.title(), '!!')
  assert.deepEqual(errors, [])
})

test('真实扩展：记住密钥切换、停止授权申请、重载清空消息', { skip }, async t => {
  const { panel, send, click, replies, visible, ready, errors } = await setup(t)
  const stored = () => panel.evaluate(async () => [!!(await chrome.storage.local.get('config')).config?.key, !!(await chrome.storage.session.get('credential')).credential?.key])
  assert.deepEqual(await stored(), [false, true])
  for (const remember of [true, false]) {
    await click('模型设置')
    await panel.locator('input[type=checkbox]').evaluate(e => e.click()); await click('保存设置')
    await panel.locator('dialog').waitFor({ state: 'detached' })
    assert.deepEqual(await stored(), [remember, !remember])
  }
  replies.push(calls(call('click', { selector: '#item' })))
  await send('待停止的对话'); await visible('允许操作'); await click('停止'); await ready()
  assert.equal(await panel.locator('.authorization').count(), 0)
  await panel.reload(); await visible('连接当前页')
  assert.equal(await panel.locator('.user-message').count(), 0)
  assert.deepEqual(errors, [])
})
