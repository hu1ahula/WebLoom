import {completionURL} from './domain.js';
export async function complete(config, messages, tools, signal) {
  const endpoint = completionURL(config.baseURL);
  if (!config.model?.trim()) throw new Error('请先设置模型名称。');
  const response = await fetch(endpoint, {method: 'POST', redirect: 'error', signal: AbortSignal.any([signal, AbortSignal.timeout(90000)]), headers: {'Content-Type': 'application/json', ...(config.apiKey ? {Authorization: `Bearer ${config.apiKey}`} : {})}, body: JSON.stringify({model: config.model, messages, tools, tool_choice: 'auto', stream: false})});
  if (!response.ok) { await response.body?.cancel(); throw new Error(`模型接口返回 HTTP ${response.status}。请检查地址、模型、密钥与工具调用支持。`); }
  const reader = response.body.getReader(), chunks = []; let size = 0;
  try { while (true) { const {done, value} = await reader.read(); if (done) break; size += value.length; if (size > 2 * 1024 * 1024) throw new Error('模型回复超过 2 MB。'); chunks.push(value); } } finally { await reader.cancel().catch(() => {}); }
  const bytes = new Uint8Array(size); let offset = 0; for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  const data = JSON.parse(new TextDecoder().decode(bytes)), message = data.choices?.[0]?.message;
  if (!message || message.refusal || (!message.content && !message.tool_calls?.length)) throw new Error('模型没有返回可用的文字或工具调用。');
  return {role: 'assistant', content: typeof message.content === 'string' ? message.content : null, ...(message.tool_calls?.length ? {tool_calls: message.tool_calls} : {})};
}
