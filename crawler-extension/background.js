import {installBridge} from './lib/page-bridge.js';
import {clip, safeURL, redact, sessionKey} from './lib/domain.js';

chrome.sidePanel.setPanelBehavior({openPanelOnActionClick: true}).catch(() => {});
const connections = new Set(), owners = new Map();
const send = (owner, data) => { try { owner.port.postMessage(data); } catch {} };
async function command(owner, method, params = {}) { return chrome.debugger.sendCommand({tabId: owner.tabId}, method, params); }
async function page(owner, expression, awaitPromise = true) {
  await ensureWorld(owner);
  const result = await command(owner, 'Runtime.evaluate', {expression, contextId: owner.contextId, returnByValue: true, awaitPromise, timeout: 10000});
  if (result.exceptionDetails) throw new Error(clip(result.exceptionDetails.exception?.description || result.exceptionDetails.text, 1200));
  return result.result.value;
}
async function ensureWorld(owner) {
  if (owner.contextId) return;
  if (owner.worldPromise) return owner.worldPromise;
  owner.worldPromise = createWorld(owner).finally(() => { owner.worldPromise = null; });
  return owner.worldPromise;
}
async function createWorld(owner) {
  const {frameTree} = await command(owner, 'Page.getFrameTree');
  owner.frameId = frameTree.frame.id;
  const {executionContextId} = await command(owner, 'Page.createIsolatedWorld', {frameId: owner.frameId, worldName: 'crawler-studio'});
  owner.contextId = executionContextId;
  await command(owner, 'Runtime.addBinding', {name: '__crawlerStudioReport', executionContextId});
  const result = await command(owner, 'Runtime.evaluate', {contextId: executionContextId, expression: `(${installBridge.toString()})()`, returnByValue: true});
  if (result.exceptionDetails) { owner.contextId = null; throw new Error('页面标记工具初始化失败。'); }
}
async function active(owner) {
  if (!owner.tabId || owners.get(owner.tabId) !== owner) throw new Error('请先连接一个网页标签页。');
  const tab = await describeTab(await chrome.tabs.get(owner.tabId));
  if (!tab.active) throw new Error('任务标签页已不在前台。请点击“定位标签页”，再继续。');
  if (tab.incognito !== !!chrome.extension.inIncognitoContext) throw new Error('普通窗口与无痕窗口不能共用任务。');
  return tab;
}
async function describeTab(tab) {
  // activeTab is granted by the toolbar action, not by every click in a side panel.
  // The debugger permission already exposes target metadata; avoid requiring broad
  // website host permissions just to connect another explicitly selected tab.
  if (!tab.url) { const target = (await chrome.debugger.getTargets()).find(t => t.tabId === tab.id); if (target) return {...tab, url: target.url, title: target.title}; }
  return tab;
}
async function disconnect(owner, notify = true) {
  const id = owner.tabId;
  if (id && owners.get(id) === owner) {
    // Remove visual overlays while the isolated execution context is still attached.
    if (owner.contextId) await command(owner, 'Runtime.evaluate', {contextId: owner.contextId, expression: 'globalThis.__crawlerStudio?.cleanup()'}).catch(() => {});
    owners.delete(id); owner.tabId = null; owner.contextId = null; owner.refs.clear();
    await chrome.debugger.detach({tabId: id}).catch(() => {});
  }
  if (notify) send(owner, {event: 'disconnected'});
}
async function connect(owner, tabId) {
  const tab = await describeTab(await chrome.tabs.get(tabId));
  if (!/^https?:\/\//.test(tab.url || '') || !tab.active) throw new Error('请切换到普通 HTTP(S) 网页后连接。Chrome 内部页面和扩展商店不能连接。');
  if (tab.incognito !== !!chrome.extension.inIncognitoContext) throw new Error('请在对应的普通/无痕窗口内打开侧栏。');
  if (owners.has(tabId) && owners.get(tabId) !== owner) throw new Error('此标签页已被另一个采集侧栏连接。');
  if (owner.tabId === tabId) return {tabId, title: tab.title, url: safeURL(tab.url), incognito: tab.incognito};
  await disconnect(owner, false);
  await chrome.debugger.attach({tabId}, '1.3');
  owner.tabId = tabId; owners.set(tabId, owner); owner.requests = new Map();
  try {
    for (const method of ['Page.enable', 'Runtime.enable', 'DOM.enable', 'Accessibility.enable', 'Network.enable']) await command(owner, method, method === 'Network.enable' ? {maxTotalBufferSize: 2000000, maxResourceBufferSize: 200000} : {});
    await ensureWorld(owner);
    return {tabId, title: tab.title, url: safeURL(tab.url), incognito: tab.incognito};
  } catch (e) { await disconnect(owner); throw e; }
}
async function observe(owner) {
  const tab = await active(owner); await ensureWorld(owner);
  const {nodes} = await command(owner, 'Accessibility.getFullAXTree');
  owner.refs.clear(); owner.version++; let i = 0, length = 0; const lines = [];
  for (const node of nodes) {
    if (node.ignored) continue;
    const role = node.role?.value || '', name = clip(node.name?.value, 350);
    if (['InlineTextBox', 'LineBreak', 'none'].includes(role) || (!name && ['generic', 'paragraph'].includes(role))) continue;
    const id = `s${owner.version}-${++i}`;
    if (node.backendDOMNodeId) owner.refs.set(id, {backendNodeId: node.backendDOMNodeId, frameId: node.frameId});
    const props = (node.properties || []).filter(p => ['checked', 'expanded', 'disabled', 'selected', 'required'].includes(p.name)).map(p => `${p.name}=${p.value?.value}`).join(' ');
    const line = `${id} ${role} ${JSON.stringify(name)} ${props}`.trim();
    length += line.length; if (length > 22000) { lines.push('[快照截断：请按区域读取 read_dom 或滚动后重新观察]'); break; } lines.push(line);
  }
  return {url: safeURL(tab.url), title: clip(tab.title, 300), snapshot: lines.join('\n'), note: 'uid 只用于当前快照。主文档优先；跨域 iframe 内元素可能需要人工操作。'};
}
async function resolve(owner, uid) {
  const ref = owner.refs.get(uid); if (!ref) throw new Error('元素引用无效或已过期，请重新 observe。');
  if (ref.frameId && ref.frameId !== owner.frameId) throw new Error('此元素位于 iframe，本原型暂不控制跨框架坐标。');
  const {object} = await command(owner, 'DOM.resolveNode', {backendNodeId: ref.backendNodeId});
  if (!object.objectId) throw new Error('元素已不在页面中，请重新 observe。');
  return object.objectId;
}
async function onNode(owner, uid, functionDeclaration, args = []) {
  const objectId = await resolve(owner, uid);
  try {
    const result = await command(owner, 'Runtime.callFunctionOn', {objectId, functionDeclaration, arguments: args.map(value => ({value})), returnByValue: true});
    if (result.exceptionDetails) throw new Error(clip(result.exceptionDetails.exception?.description || result.exceptionDetails.text, 1200));
    return result.result.value;
  } finally { await command(owner, 'Runtime.releaseObject', {objectId}).catch(() => {}); }
}
async function tool(owner, name, args = {}) {
  await active(owner);
  if (name === 'observe') return observe(owner);
  if (name === 'read_dom') return page(owner, `globalThis.__crawlerStudio.readDOM(${JSON.stringify(args.selector || 'body')})`);
  if (name === 'collect_records') return page(owner, `globalThis.__crawlerStudio.collect(${JSON.stringify(args)})`);
  if (name === 'list_requests') return [...owner.requests.values()].filter(r => /json|xhr|fetch/i.test(r.mimeType + r.type)).slice(-40);
  if (name === 'read_response') {
    const entry = owner.requests.get(args.requestId); if (!entry) throw new Error('此请求未被记录，请在连接后重新触发页面操作。');
    if (!/json/i.test(entry.mimeType)) throw new Error('当前只读取 JSON 响应；不读取登录请求头或二进制文件。');
    const result = await command(owner, 'Network.getResponseBody', {requestId: args.requestId});
    if (result.base64Encoded || result.body.length > 128000) throw new Error('响应为二进制或超过 128 KB，请改读页面中的必要字段。');
    return {request: entry, data: redact(JSON.parse(result.body)), note: '敏感键已遮盖；数组和嵌套内容经过裁剪。'};
  }
  await page(owner, 'globalThis.__crawlerStudio.setActor("agent")');
  try {
    if (name === 'navigate') {
      const url = new URL(args.url); if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('仅能打开普通 HTTP(S) 网址。');
      const result = await command(owner, 'Page.navigate', {url: url.href});
      if (result.errorText) throw new Error(result.errorText);
      owner.contextId = null; owner.refs.clear(); return {navigating: safeURL(url.href), next: '等待后 observe 确认页面状态。'};
    }
    if (name === 'click' || name === 'fill') {
      const info = await onNode(owner, args.uid, `function(){
        if(!(this instanceof Element)||!this.isConnected)throw Error('元素不在页面');
        if(this.ownerDocument.defaultView!==this.ownerDocument.defaultView.top)throw Error('本原型暂不控制 iframe 内元素，请手动操作');
        if(this.matches('input[type=password]')||/password|secret|token|api.?key/i.test((this.getAttribute('name')||'')+' '+this.id))throw Error('敏感输入请用户手动填写');
        this.scrollIntoView({block:'center',inline:'center'}); const r=this.getBoundingClientRect();
        const x=r.x+r.width/2,y=r.y+r.height/2; const hit=document.elementFromPoint(x,y);
        if(!r.width||!r.height||!hit||!(this.contains(hit)||hit.contains(this)))throw Error('元素不可见或被遮挡');
        return {x,y,editable:this.matches('input,textarea,[contenteditable=true]')};
      }`);
      if (name === 'fill' && (!info.editable || typeof args.text !== 'string' || args.text.length > 12000)) throw new Error('fill 需要可编辑元素与不超过 12000 字的 text。');
      await command(owner, 'Input.dispatchMouseEvent', {type: 'mousePressed', x: info.x, y: info.y, button: 'left', clickCount: 1});
      await command(owner, 'Input.dispatchMouseEvent', {type: 'mouseReleased', x: info.x, y: info.y, button: 'left', clickCount: 1});
      if (name === 'fill') {
        await command(owner, 'Input.dispatchKeyEvent', {type: 'rawKeyDown', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: 2});
        await command(owner, 'Input.dispatchKeyEvent', {type: 'keyUp', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: 2});
        await command(owner, 'Input.insertText', {text: args.text});
      }
      owner.refs.clear(); return {performed: name, next: 'observe 查看结果。'};
    }
    if (name === 'press_key') {
      const keys = {Enter: [13, 'Enter'], Escape: [27, 'Escape'], Tab: [9, 'Tab'], ArrowDown: [40, 'ArrowDown'], ArrowUp: [38, 'ArrowUp'], Backspace: [8, 'Backspace']};
      const key = keys[args.key]; if (!key) throw new Error('仅支持 Enter、Escape、Tab、方向上下和 Backspace。');
      await command(owner, 'Input.dispatchKeyEvent', {type: 'keyDown', key: key[1], code: key[1], windowsVirtualKeyCode: key[0], ...(args.key === 'Enter' ? {text: '\r'} : {})});
      await command(owner, 'Input.dispatchKeyEvent', {type: 'keyUp', key: key[1], code: key[1], windowsVirtualKeyCode: key[0]});
      owner.refs.clear(); return {pressed: args.key};
    }
    if (name === 'scroll') {
      const delta = Math.max(-1600, Math.min(1600, Number(args.deltaY) || 600));
      return await page(owner, `(()=>{window.scrollBy(0,${delta});return {scrollY:window.scrollY}})()`);
    }
    if (name === 'wait') { await new Promise(r => setTimeout(r, Math.max(100, Math.min(2500, Number(args.ms) || 700)))); return {waited: true}; }
    throw new Error('未知浏览器工具：' + name);
  } finally {
    // Native input can deliver change/scroll on the next rendering frame.
    await new Promise(r => setTimeout(r, 80));
    if (owner.contextId) await page(owner, 'globalThis.__crawlerStudio.setActor("user")').catch(() => {});
  }
}
chrome.runtime.onConnect.addListener(port => {
  if (port.name !== 'crawler-panel' || !port.sender?.url?.startsWith(chrome.runtime.getURL('sidepanel.html'))) return;
  const owner = {port, tabId: null, contextId: null, refs: new Map(), requests: new Map(), version: 0, chain: Promise.resolve()}; connections.add(owner);
  port.onMessage.addListener(message => {
    owner.chain = owner.chain.catch(() => {}).then(async () => {
      try {
        let result;
        if (message.method === 'connect') result = await connect(owner, message.tabId);
        else if (message.method === 'disconnect') { await disconnect(owner); result = true; }
        else if (message.method === 'tool') result = await tool(owner, message.name, message.args);
        else if (message.method === 'mark') { await active(owner); result = await page(owner, `globalThis.__crawlerStudio.setMode(${!!message.enabled})`); }
        else if (message.method === 'showMark') { await active(owner); result = await page(owner, `globalThis.__crawlerStudio.getMark(${JSON.stringify(message.markId)})`); }
        else if (message.method === 'focus') { if (!owner.tabId) throw new Error('尚未连接。'); const t = await chrome.tabs.update(owner.tabId, {active: true}); await chrome.windows.update(t.windowId, {focused: true}); result = true; }
        else throw new Error('未知请求。');
        send(owner, {id: message.id, result});
      } catch (error) { send(owner, {id: message.id, error: clip(error.message, 1500)}); }
    });
  });
  port.onDisconnect.addListener(() => { connections.delete(owner); owner.chain.finally(() => disconnect(owner, false)).catch(() => {}); });
});
chrome.debugger.onEvent.addListener((source, method, params) => {
  const owner = owners.get(source.tabId); if (!owner) return;
  if (method === 'Runtime.bindingCalled' && params.name === '__crawlerStudioReport' && params.executionContextId === owner.contextId) {
    try { const data = JSON.parse(params.payload); if (data.kind === 'interaction') owner.refs.clear(); send(owner, {event: 'page', data}); } catch {}
  }
  if (method === 'Runtime.executionContextDestroyed' && params.executionContextId === owner.contextId) { owner.contextId = null; owner.refs.clear(); }
  if (method === 'Runtime.executionContextsCleared') { owner.contextId = null; owner.refs.clear(); }
  if (method === 'Page.frameNavigated' && !params.frame.parentId) {
    owner.contextId = null; owner.refs.clear(); send(owner, {event: 'navigated', url: safeURL(params.frame.url)});
  }
  if (method === 'Page.loadEventFired') ensureWorld(owner).catch(() => {});
  if (method === 'Network.responseReceived') {
    const r = params.response;
    if (!['XHR', 'Fetch', 'Document'].includes(params.type)) return;
    owner.requests.set(params.requestId, {requestId: params.requestId, url: safeURL(r.url), status: r.status, mimeType: r.mimeType, type: params.type});
    if (owner.requests.size > 80) owner.requests.delete(owner.requests.keys().next().value);
  }
});
chrome.debugger.onDetach.addListener((source, reason) => {
  const owner = owners.get(source.tabId); if (!owner) return;
  owners.delete(source.tabId); owner.tabId = null; owner.contextId = null; owner.refs.clear(); send(owner, {event: 'disconnected', reason});
});
chrome.windows.onRemoved.addListener(windowId => { chrome.storage.session.remove(sessionKey(!!chrome.extension.inIncognitoContext, windowId)).catch(() => {}); });
