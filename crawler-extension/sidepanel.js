import {Agent} from './lib/agent.js';
import {completionURL, clip, sessionKey, templateMarkdown} from './lib/domain.js';

const $ = id => document.getElementById(id);
const windowInfo = await chrome.windows.getCurrent();
const privateMode = !!chrome.extension.inIncognitoContext;
const key = sessionKey(privateMode, windowInfo.id);
// Session storage is shared by Chrome's regular and private extension processes.
// Keep private task data and credentials only in this side panel's memory.
const stored = privateMode ? {} : (await chrome.storage.session.get(key))[key] || {};
const settings = (await chrome.storage.local.get('modelSettings')).modelSettings || {};
let config = {...settings, apiKey: stored.apiKey || ''};
const state = {messages: (stored.messages || []).map(m => m.status === 'running' ? {...m, status: 'error', output: '侧栏已关闭，此次操作未确认。'} : m), marks: stored.marks || [], events: stored.events || [], template: stored.template || null, report: stored.report || null, connection: null};
let port, nextId = 0, pending = new Map(), marking = false, saveTimer, toastTimer, renderQueued = false, renderedMessages = '', renderedTemplate = '';
function toast(message) { $('toast').textContent = message; $('toast').hidden = false; clearTimeout(toastTimer); toastTimer = setTimeout(() => $('toast').hidden = true, 6500); }
function save() {
  if (privateMode) return;
  clearTimeout(saveTimer); saveTimer = setTimeout(() => chrome.storage.session.set({[key]: {messages: state.messages, marks: state.marks, events: state.events, template: state.template, report: state.report, apiKey: config.apiKey}}).catch(() => toast('会话存储已满，请导出模板并开始新会话。')), 160);
}
function changed() { save(); if (!renderQueued) { renderQueued = true; queueMicrotask(() => { renderQueued = false; render(); }); } }
function connectPort() {
  port = chrome.runtime.connect({name: 'crawler-panel'});
  port.onMessage.addListener(message => {
    if (message.id) { const p = pending.get(message.id); if (p) { clearTimeout(p.timer); pending.delete(message.id); message.error ? p.reject(new Error(message.error)) : p.resolve(message.result); } return; }
    if (message.event === 'disconnected') { state.connection = null; marking = false; agent.stop(); changed(); if (message.reason) toast('浏览器连接已断开。请重新连接；打开开发者工具也可能触发断开。'); }
    if (message.event === 'navigated') { marking = false; if (state.connection) state.connection.url = message.url; changed(); }
    if (message.event === 'page') {
      const e = message.data;
      if (e.kind === 'mark') { state.marks.push(e); state.marks = state.marks.slice(-30); marking = false; agent.add('evidence', `已标记：${clip(e.element.text || e.element.tag, 250)}`, {markId: e.id}); }
      if (e.kind === 'mark_cancelled') marking = false;
      if (e.kind === 'interaction') {
        state.events.push(e); state.events = state.events.slice(-80);
        if (e.actor === 'user' && agent.running) { agent.stop(); toast('检测到你在操作网页，Agent 已暂停。'); }
      }
      changed();
    }
  });
  port.onDisconnect.addListener(() => {
    port = null;
    state.connection = null; marking = false; agent.stop();
    for (const p of pending.values()) { clearTimeout(p.timer); p.reject(new Error('扩展后台连接中断，请重新连接网页。')); } pending.clear();
    changed();
  });
}
function rpc(method, args = {}) {
  if (!port) connectPort();
  return new Promise((resolve, reject) => {
    const id = ++nextId, timer = setTimeout(() => { pending.delete(id); reject(new Error('浏览器操作超时，请检查页面后重新连接。')); }, 20000);
    pending.set(id, {resolve, reject, timer});
    try { port.postMessage({id, method, ...args}); } catch (e) { pending.delete(id); clearTimeout(timer); port = null; reject(e); }
  });
}
const agent = new Agent({state, rpc, getConfig: () => ({...config}), changed});
connectPort();
function node(tag, className, text) { const el = document.createElement(tag); if (className) el.className = className; if (text !== undefined) el.textContent = text; return el; }
function showView(name) { document.querySelectorAll('[data-view]').forEach(b => b.classList.toggle('active', b.dataset.view === name)); $('chat-view').hidden = name !== 'chat'; $('template-view').hidden = name !== 'template'; }
function renderMessages() {
  const signature = JSON.stringify(state.messages);
  if (signature === renderedMessages) return; renderedMessages = signature;
  const container = $('messages'), nearBottom = container.scrollHeight - container.scrollTop - container.clientHeight < 90;
  container.replaceChildren();
  if (!state.messages.length) {
    const intro = node('div', 'welcome');
    intro.append(node('span', 'eyebrow', '一起浏览 · 理解 · 沉淀'), node('h2', '', '从这个网页，\n开始一个采集任务。'), node('p', '', '告诉我你想要的数据。我会操作真实网页；你可以随时接管，或标记一个元素，帮我理解你的意思。'));
    const suggestions = node('div', 'suggestions');
    for (const [title, detail, prompt] of [['先看看这个网站', '了解列表、详情和数据来源', '帮我看看当前网站的结构，讨论一下适合怎样采集数据。'], ['标记想要的内容', '在网页点选，然后一起讨论', '我会标记页面中感兴趣的内容，请结合我的标记和我讨论采集需求。']]) {
      const b = node('button', '', title); b.append(node('small', '', detail)); b.onclick = () => { $('prompt').value = prompt; $('prompt').focus(); }; suggestions.append(b);
    }
    intro.append(suggestions); container.append(intro); return;
  }
  for (const m of state.messages) {
    if (m.role === 'tool') {
      const d = node('details', 'tool'); d.dataset.status = m.status; d.dataset.messageId = m.id;
      const summary = node('summary', '', m.content); summary.append(node('span', 'tool-status', {running: '执行中…', done: '完成', error: '失败'}[m.status])); d.append(summary, node('pre', '', JSON.stringify(m.args, null, 2) + '\n\n' + (m.output || ''))); container.append(d);
    } else {
      const item = node('article', `message ${m.role}${m.error ? ' error' : ''}`); item.append(node('div', 'label', {user: '你', assistant: 'AGENT', evidence: '页面引用'}[m.role] || m.role), node('div', 'body', m.content)); container.append(item);
    }
  }
  if (nearBottom) container.scrollTop = container.scrollHeight;
}
function renderReferences() {
  $('references').hidden = !state.marks.length; $('mark-count').textContent = `${state.marks.length} 标记`;
  const list = $('mark-list'); list.replaceChildren();
  for (const m of state.marks.slice(-6)) {
    const row = node('div', 'reference'), b = node('button', 'reference-text', m.element.text || m.element.tag); b.title = '定位原网页中的标记；导航后可能过期';
    b.onclick = () => rpc('showMark', {markId: m.id}).catch(e => toast(e.message));
    const remove = node('button', 'remove', '×'); remove.setAttribute('aria-label', '移除此标记'); remove.onclick = () => { state.marks = state.marks.filter(x => x !== m); changed(); };
    row.append(b, remove); list.append(row);
  }
}
function renderTemplate() {
  const signature = JSON.stringify([state.template, state.report]); if (signature === renderedTemplate) return; renderedTemplate = signature;
  const t = state.template, content = $('template-content'), report = $('report-content'); content.replaceChildren(); report.replaceChildren();
  $('template-empty').hidden = !!t; $('template-badge').textContent = t ? 'v' + t.revision : '未生成';
  if (!t) return;
  content.append(node('h2', '', t.name));
  function section(label, text) { const s = node('section', 'template-section'); s.append(node('h3', '', label), node('div', 'prose', text)); content.append(s); }
  section('采集目标', t.goal); section('范围与入口', t.scope + '\n\n' + t.entryURLs.join('\n')); section('采集思路', t.strategy);
  const fields = node('section', 'template-section'); fields.append(node('h3', '', '输出字段'));
  for (const f of t.fields) { const el = node('div', 'field'); el.append(node('strong', '', f.name), node('small', '', `${f.type} · ${f.required ? '必填' : '可选'}`), node('p', '', f.description), node('p', '', f.acquisition)); fields.append(el); } content.append(fields);
  section('完成条件', t.completionCriteria); section('工具与技能', `工具：${t.tools.join('、') || '未指定'}\n技能：${t.skills.join('、') || '未指定'}`); section('文件与附件', t.assets); section('待确认', t.uncertainties.join('\n\n') || '暂无已列出的待确认项；仍需试运行检查。');
  const r = state.report;
  if (r && r.revision === t.revision) {
    const el = node('section', 'report' + (r.status === 'needs_work' ? ' failed' : '')); el.append(node('h3', '', `v${r.revision} · ${r.status === 'sample_passed' ? '样本字段检查通过' : '样本需要完善'} · ${r.samples.length} 条`), node('p', '', r.notes), node('p', '', r.limits));
    const d = node('details', ''); d.append(node('summary', '', '查看样本与来源'), node('pre', '', JSON.stringify(r.samples, null, 2))); el.append(d); report.append(el);
  } else report.append(node('p', 'muted', '此版本尚未完成样本试运行。'));
}
function render() {
  $('context').textContent = chrome.extension.inIncognitoContext ? '无痕会话 · CRAWLER STUDIO' : 'CRAWLER STUDIO';
  const c = state.connection; $('connection-title').textContent = c ? c.title || '已连接网页' : '尚未连接网页'; $('connection-url').textContent = c ? c.url : '打开目标网站，然后连接这个标签页。'; $('connection-dot').classList.toggle('connected', !!c); $('connected-actions').hidden = !c;
  $('connect').textContent = c ? '切换到当前页' : '连接当前页'; $('connect').disabled = agent.running;
  $('mark').disabled = !c; $('mark').textContent = marking ? '⌖ 点选中 · Esc 退出' : '⌖ 标记内容'; $('mark').classList.toggle('marking', marking);
  $('send').disabled = agent.running; $('takeover').disabled = agent.stopping; $('takeover').textContent = agent.running ? '停止并接管' : '我来操作'; $('phase').textContent = agent.stopping ? '正在暂停…' : agent.running ? `操作中 ${agent.step}/${agent.maxSteps}` : '就绪';
  for (const id of ['generate-template', 'trial']) $(id).disabled = agent.running || (id === 'trial' && (!state.template || !c));
  for (const id of ['export-json', 'export-md']) $(id).disabled = !state.template;
  renderMessages(); renderReferences(); renderTemplate();
}
async function pause() { agent.stop(); if (agent.promise) await agent.promise; }
async function submit(text, trial = false) {
  showView('chat'); if (marking) { await rpc('mark', {enabled: false}).catch(() => {}); marking = false; }
  try { await agent.start(text, trial); } catch (e) { toast(e.message); } finally { changed(); }
}
$('settings-toggle').onclick = () => { $('settings').hidden = !$('settings').hidden; };
$('base-url').value = config.baseURL || ''; $('model').value = config.model || ''; $('api-key').value = config.apiKey;
if (privateMode) { $('api-key').placeholder = '仅保存在当前无痕侧栏内存'; $('context').title = '无痕任务仅保存在侧栏内存；关闭前请导出模板。'; }
$('settings').hidden = !!config.model;
$('save-settings').onclick = async () => {
  try {
    if (agent.running) throw new Error('请先停止本轮，再更换模型设置。');
    const baseURL = $('base-url').value.trim(), model = $('model').value.trim(), apiKey = $('api-key').value.trim();
    if (!model) throw new Error('请填写模型名称。');
    const endpoint = new URL(completionURL(baseURL));
    // Must remain directly within this user gesture, before any awaited work.
    const granted = await chrome.permissions.request({origins: [endpoint.origin + '/*']});
    if (!granted) throw new Error('未授予模型接口访问权限，设置未保存。');
    await chrome.storage.local.set({modelSettings: {baseURL, model}}); config = {baseURL, model, apiKey};
    if (!privateMode) await chrome.storage.session.set({[key]: {...state, connection: undefined, apiKey}});
    $('settings-status').textContent = '已保存 · 尚未验证连接'; $('settings').hidden = true; toast('设置已保存。发送消息后将调用真实模型。'); changed();
  } catch (e) { toast(e.message); }
};
$('connect').onclick = async () => {
  try {
    await pause();
    const [tab] = await chrome.tabs.query({active: true, windowId: windowInfo.id});
    if (!tab) throw new Error('未找到当前标签页。');
    state.connection = await rpc('connect', {tabId: tab.id}); marking = false; changed();
  } catch (e) { toast(e.message); }
};
$('focus').onclick = () => rpc('focus').catch(e => toast(e.message));
$('disconnect').onclick = async () => { await pause(); await rpc('disconnect').catch(e => toast(e.message)); changed(); };
$('mark').onclick = async () => { try { await pause(); marking = !marking; await rpc('mark', {enabled: marking}); changed(); } catch (e) { marking = false; changed(); toast(e.message); } };
$('takeover').onclick = async () => { await pause(); if (state.connection) await rpc('mark', {enabled: false}).catch(() => {}); marking = false; changed(); toast('现在可以直接操作网页；操作记录会作为下一轮对话的参考。'); };
$('clear-marks').onclick = () => { state.marks = []; state.messages = state.messages.filter(m => m.role !== 'evidence'); changed(); };
$('new-task').onclick = async () => { await pause(); if (state.connection) await rpc('mark', {enabled: false}).catch(() => {}); marking = false; state.messages = []; state.marks = []; state.events = []; state.template = null; state.report = null; changed(); showView('chat'); };
$('chat-form').onsubmit = e => { e.preventDefault(); if (agent.running) return; const text = $('prompt').value.trim(); if (!text) return; $('prompt').value = ''; submit(text); };
$('prompt').onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); $('chat-form').requestSubmit(); } };
document.querySelectorAll('[data-view]').forEach(b => b.onclick = () => showView(b.dataset.view));
$('generate-template').onclick = () => submit('请结合我们的讨论、真实浏览结果和我的标记，整理或更新当前采集模板，调用 propose_template。明确字段类型、采集思路、列表详情关系、字段获取方法、工具技能和待确认项。');
$('trial').onclick = () => submit(`请独立试运行模板 v${state.template.revision}：按模板从入口开始实际操作，采集最多三条真实样本，调用 finish_trial，说明验证范围和遗漏。`, true);
function download(filename, content, type) { const url = URL.createObjectURL(new Blob([content], {type})), a = document.createElement('a'); a.href = url; a.download = filename; a.click(); setTimeout(() => URL.revokeObjectURL(url), 5000); }
function fileName(ext) { return (state.template.name.replace(/[<>:"/\\|?*\x00-\x1f]/g, '_').slice(0, 80) || 'template') + '-v' + state.template.revision + ext; }
$('export-json').onclick = () => download(fileName('.json'), JSON.stringify({...state.template, validation: state.report?.revision === state.template.revision ? state.report : null}, null, 2), 'application/json');
$('export-md').onclick = () => download(fileName('.md'), templateMarkdown(state.template, state.report), 'text/markdown;charset=utf-8');
render();
