export const RUN_LIMITS = Object.freeze({chat: 80, trial: 120});

// Keep tool-call groups intact. Only older, repeatable page observations can
// lose their bodies; actual extraction results and recent observations remain.
export function compactObservations(messages, maxChars = 160000) {
  let size = JSON.stringify(messages).length;
  if (size <= maxChars) return size;
  const calls = new Map();
  for (const m of messages) for (const call of m.tool_calls || []) calls.set(call.id, call.function?.name);
  const observations = messages.filter(m => m.role === 'tool' && ['observe', 'read_dom', 'list_requests', 'read_response'].includes(calls.get(m.tool_call_id)));
  const recent = new Set(observations.slice(-2));
  const lastSnapshot = observations.findLast(m => calls.get(m.tool_call_id) === 'observe');
  if (lastSnapshot) recent.add(lastSnapshot);
  for (const m of observations) {
    if (recent.has(m) || m.content.length < 1000) continue;
    let data; try { data = JSON.parse(m.content); } catch { continue; }
    if (data.context_compacted || data.error) continue;
    m.content = JSON.stringify({context_compacted: true, tool: calls.get(m.tool_call_id), url: data.url || data.request?.url, title: data.title, note: '较早的页面观察正文已移出本轮模型上下文；最近保留的完整工具结果可在对话中查看，需要时请重新观察或读取。'});
    size = JSON.stringify(messages).length;
    if (size <= maxChars * .75) break;
  }
  return size;
}
