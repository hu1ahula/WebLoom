import test from 'node:test'
import assert from 'node:assert/strict'
import { readReply, runAgent } from '../lib/agent.ts'
import { withMarks } from '../lib/marks.ts'
import { NetworkLog, responseText } from '../lib/network.ts'
import { endpoint } from '../lib/settings.ts'
import { readOnly } from '../lib/tools.ts'

const events = (...frames) => frames.map(frame => `data: ${JSON.stringify(frame)}\n\n`).join('')
const finish = 'data: [DONE]\n\n'
const delta = change => ({ choices: [{ delta: change }] })
const tool = (index, id, name, args) => ({ index, id, function: { name, arguments: args } })
const hooks = { start() {}, text() {}, usage() {}, tool() {} }
const config = { base: 'https://model.example.test/v1', model: 'mock', key: 'fixture' }
const signal = () => new AbortController().signal

test('UTF-8 任意字节分片、交错工具调用和 usage', async () => {
  const input = events(delta({ content: '观察', tool_calls: [tool(0, 'a', 'browser_', '{'), tool(1, 'b', 'browser_wait_for', '{"te')] }),
    delta({ tool_calls: [tool(1, '', '', 'xt":"中文"}'), tool(0, '', 'snapshot', '}')] }), { usage: { total_tokens: 123 } }) + finish
  const stream = new ReadableStream({ start(c) { for (const b of Buffer.from(input)) c.enqueue(Uint8Array.of(b)); c.close() } })
  let tokens
  const reply = await readReply(stream, { ...hooks, usage(n) { tokens = n } }, signal())
  assert.equal(tokens, 123)
  assert.equal(reply.content, '观察')
  assert.equal(reply.tool_calls[0].function.name, 'browser_snapshot')
  assert.equal(JSON.parse(reply.tool_calls[1].function.arguments).text, '中文')
})

test('半截流和重复调用 ID 均不执行', async () => {
  const frame = delta({ tool_calls: [tool(0, 'a', 'browser_click', '{}')] })
  await assert.rejects(readReply(new Response(events(frame)).body, hooks, signal()), /不完整/)
  const invalid = events(delta({ tool_calls: [tool(0, 'a', 'a', '{}'), tool(1, 'a', 'b', '{}')] })) + finish
  await assert.rejects(readReply(new Response(invalid).body, hooks, signal()), /重复/)
})

test('取消工具组后不继续操作，消息历史无孤立调用', async t => {
  const controller = new AbortController(), history = [], seen = []
  t.mock.method(globalThis, 'fetch', async () => new Response(events(delta({ tool_calls: [tool(0, '1', 'x', '{}'), tool(1, '2', 'y', '{}')] })) + finish))
  await assert.rejects(runAgent(config, history, controller.signal, hooks, async name => {
    seen.push(name); controller.abort(); return { text: 'done' }
  }, () => ''), { name: 'AbortError' })
  assert.deepEqual(history, []); assert.deepEqual(seen, ['x'])
})

test('工具结果按 ID 配对，24 轮强制结束', async t => {
  let n = 0
  t.mock.method(globalThis, 'fetch', async (_, init) => {
    const req = JSON.parse(init.body)
    if (n) assert.equal(req.messages.at(-1).tool_call_id, `call${n}`)
    return new Response(events(delta({ tool_calls: [tool(0, `call${++n}`, 'browser_snapshot', '{}')] })) + finish)
  })
  await assert.rejects(runAgent(config, [], signal(), hooks, async () => ({ text: 'result' }), () => ''), /24/)
  assert.equal(n, 24)
})

test('标注按 URL 分组，不附带页面结构', () => {
  const text = withMarks('价格', [{ id: 1, url: 'page1', text: '主机', html: '不发送' }, { id: 2, url: 'page2', text: '规格' }, { id: 3, url: 'page1', text: '999' }])
  assert.equal(text, '页面：page1\n[1] 主机\n[3] 999\n\n页面：page2\n[2] 规格\n\n用户说明：价格')
})

test('网络观察只保留有限元数据，过滤敏感键；模型设置拒绝带凭证地址', () => {
  const log = new NetworkLog()
  for (let i = 0; i <= 100; i++) log.add(String(i), { url: 'https://example.test/?token=private&page=2', mimeType: 'application/json', headers: { cookie: 'private' } })
  assert.equal(log.list().length, 100); assert.equal(log.canRead('0'), false)
  assert.doesNotMatch(JSON.stringify(log.list()), /private/)
  assert.doesNotMatch(responseText({ body: '{"data":{"password":"private"}}' }), /private/)
  assert.throws(() => endpoint('https://model.test/v1?key=x'))
  assert.throws(() => endpoint('file:///api'))
  assert.equal(endpoint('https://model.test/v1/').base, 'https://model.test/v1')
  assert.equal(readOnly.has('browser_evaluate'), false)
})
