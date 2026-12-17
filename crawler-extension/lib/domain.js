export const clip = (s, n = 16000) => String(s ?? '').slice(0, n);
export function completionURL(base) {
  const url = new URL(base);
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('请填写不含用户名、密码的 HTTP(S) 模型地址。');
  if (url.protocol === 'http:' && !['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)) throw new Error('远程模型接口请使用 HTTPS。');
  url.search = ''; url.hash = '';
  url.pathname = url.pathname.replace(/\/+$/, '').replace(/\/chat\/completions$/, '') + '/chat/completions';
  return url.href;
}
export const sessionKey = (incognito, windowId) => `studio:${incognito ? 'private' : 'regular'}:${windowId}`;
export function safeURL(value) {
  try { const u = new URL(value); u.username = ''; u.password = ''; u.hash = ''; for (const k of [...u.searchParams.keys()]) if (/token|secret|password|auth|session|key|signature/i.test(k)) u.searchParams.set(k, '[redacted]'); return u.href; }
  catch { return ''; }
}
export function redact(value, depth = 0) {
  if (depth > 8) return '[深度限制]';
  if (typeof value === 'string') return clip(value, 3000);
  if (Array.isArray(value)) return value.slice(0, 30).map(v => redact(v, depth + 1));
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).slice(0, 80).map(([k, v]) => [k, /password|passwd|secret|token|authorization|cookie|api.?key|session.?id/i.test(k) ? '[redacted]' : redact(v, depth + 1)]));
  return value;
}
const types = new Set(['string', 'number', 'integer', 'boolean', 'array', 'object']);
export function validateTemplate(input, previousRevision = 0) {
  if (!input || typeof input !== 'object') throw new Error('模板必须是对象。');
  const text = (v, label, n = 12000) => { if (typeof v !== 'string' || !v.trim() || v.length > n) throw new Error(`${label}不能为空，且长度须小于 ${n}。`); return v.trim(); };
  const fields = input.fields;
  if (!Array.isArray(fields) || !fields.length || fields.length > 50) throw new Error('模板须包含 1–50 个输出字段。');
  const seen = new Set();
  const normalized = fields.map(f => {
    if (!/^[a-zA-Z][a-zA-Z0-9_]{0,63}$/.test(f.name) || seen.has(f.name)) throw new Error('字段名须为唯一的英文字母、数字或下划线，以字母开头。');
    if (!types.has(f.type) || typeof f.required !== 'boolean') throw new Error(`字段 ${f.name} 的类型或 required 不正确。`);
    seen.add(f.name);
    return {name: f.name, type: f.type, required: f.required, description: text(f.description, '字段含义', 2000), acquisition: text(f.acquisition, '字段获取说明', 5000)};
  });
  if (!Array.isArray(input.entryURLs) || !input.entryURLs.length || input.entryURLs.length > 10) throw new Error('请提供实际观察过的入口网址。');
  const entryURLs = input.entryURLs.map(s => { const u = new URL(s); if (!['http:', 'https:'].includes(u.protocol) || u.username || u.password) throw new Error('入口必须为 HTTP(S) 网址。'); return safeURL(u.href); });
  const jsonSchema = {type: 'object', properties: Object.fromEntries(normalized.map(f => [f.name, {type: f.type, description: f.description, ...(f.type === 'array' ? {items: {type: 'string'}} : {})}])), required: normalized.filter(f => f.required).map(f => f.name), additionalProperties: false};
  return {format: 'crawler-studio/template', formatVersion: 1, revision: previousRevision + 1, createdAt: new Date().toISOString(),
    name: text(input.name, '模板名称', 200), goal: text(input.goal, '采集目标', 4000), entryURLs,
    scope: text(input.scope, '采集范围', 4000), strategy: text(input.strategy, '采集步骤'), fields: normalized, jsonSchema,
    completionCriteria: text(input.completionCriteria, '完成条件', 4000),
    tools: Array.isArray(input.tools) ? input.tools.slice(0, 20).map(v => clip(v, 500)) : [],
    skills: Array.isArray(input.skills) ? input.skills.slice(0, 20).map(v => clip(v, 500)) : [],
    assets: clip(input.assets || '本模板未要求下载文件。', 4000),
    uncertainties: Array.isArray(input.uncertainties) ? input.uncertainties.slice(0, 30).map(v => clip(v, 2000)) : []};
}
export function recordErrors(record, template) {
  const errors = [];
  for (const f of template.fields) {
    const value = record[f.name];
    if (value === undefined || value === null || value === '') { if (f.required) errors.push(`${f.name}: 缺失`); continue; }
    const ok = f.type === 'array' ? Array.isArray(value) && value.every(v => typeof v === 'string') : f.type === 'object' ? typeof value === 'object' && !Array.isArray(value) : f.type === 'integer' ? Number.isInteger(value) : f.type === 'number' ? typeof value === 'number' && Number.isFinite(value) : typeof value === f.type;
    if (!ok) errors.push(`${f.name}: 需要 ${f.type}`);
  }
  return errors;
}
export function trialReport(template, extractions, ids, notes = '') {
  if (!Array.isArray(ids) || !ids.length || ids.length > 3) throw new Error('请引用 1–3 次 collect_records 的真实提取结果。');
  const selected = [...new Set(ids)].map(id => { const e = extractions.find(x => x.id === id && x.revision === template.revision); if (!e) throw new Error(`不存在当前模板版本的提取结果 ${id}`); return e; });
  const samples = selected.flatMap(e => e.rows.map(row => ({data: row.data, source: row.source, errors: recordErrors(row.data, template)}))).slice(0, 3);
  if (!samples.length) throw new Error('尚未从页面读取到记录，不能结束为成功。');
  return {revision: template.revision, at: new Date().toISOString(), status: samples.every(s => !s.errors.length) ? 'sample_passed' : 'needs_work', samples, notes: clip(notes, 6000), limits: '仅验证本次实际读取的样本与字段类型；未验证全站覆盖、翻页完整性、长期稳定性或生产调度。'};
}
export function templateMarkdown(t, report) {
  return `# ${t.name}\n\n版本：${t.revision}\n\n${t.goal}\n\n## 范围与入口\n\n${t.scope}\n\n${t.entryURLs.join('\n')}\n\n## 采集思路\n\n${t.strategy}\n\n## 输出字段\n\n${t.fields.map(f => `### ${f.name} (${f.type}${f.required ? '，必填' : '，可选'})\n\n${f.description}\n\n${f.acquisition}`).join('\n\n')}\n\n## 完成条件\n\n${t.completionCriteria}\n\n## 工具与技能\n\n工具：${t.tools.join('、') || '未指定'}\n\n技能：${t.skills.join('、') || '未指定'}\n\n## 文件与附件\n\n${t.assets}\n\n## 待确认\n\n${t.uncertainties.map(s => '- ' + s).join('\n') || '无已列出的待确认项；不代表已经完整验证。'}\n\n## 样本验证\n\n${report && report.revision === t.revision ? `${report.status === 'sample_passed' ? '样本字段检查通过' : '样本需要完善'}，${report.samples.length} 条。\n\n${report.notes}\n\n${report.limits}` : '此版本尚未完成样本试运行。'}\n`;
}
