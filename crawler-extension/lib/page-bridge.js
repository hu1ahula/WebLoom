// Serialized into a dedicated isolated world. Keep this function self-contained.
export function installBridge() {
  if (globalThis.__crawlerStudio) return {ready: true};
  const refs = new Map(); let mode = false, actor = 'user', hovered = null, overlay = null, sequence = 0, scrollTimer;
  const clip = (s, n = 1200) => String(s || '').slice(0, n);
  const sensitive = el => el instanceof Element && (el.matches('input[type=password]') || /password|passwd|secret|token|api.?key|credit|card.?number/i.test([el.getAttribute('name'), el.id, el.getAttribute('autocomplete')].join(' ')));
  const cleanURL = s => { try { const u = new URL(s, location.href); u.username = ''; u.password = ''; u.hash = ''; for (const k of [...u.searchParams.keys()]) if (/token|secret|password|auth|session|key|signature/i.test(k)) u.searchParams.set(k, '[redacted]'); return u.href; } catch { return ''; } };
  const emit = data => { try { globalThis.__crawlerStudioReport(JSON.stringify({...data, url: cleanURL(location.href), at: new Date().toISOString()})); } catch {} };
  function selector(el) {
    if (!(el instanceof Element)) return '';
    const parts = [];
    for (let n = el; n && n !== document.documentElement && parts.length < 6; n = n.parentElement) {
      if (n.id) { parts.unshift('#' + CSS.escape(n.id)); break; }
      let part = n.localName;
      const classes = [...n.classList].filter(c => !/^\d/.test(c)).slice(0, 2);
      if (classes.length) part += classes.map(c => '.' + CSS.escape(c)).join('');
      const siblings = n.parentElement ? [...n.parentElement.children].filter(s => s.localName === n.localName) : [];
      if (siblings.length > 1) part += `:nth-of-type(${siblings.indexOf(n) + 1})`;
      parts.unshift(part);
    }
    return parts.join(' > ');
  }
  function identity(el) {
    if (!(el instanceof Element)) return {tag: 'unknown'};
    const rect = el.getBoundingClientRect();
    return {tag: el.localName, text: sensitive(el) ? '[敏感输入]' : clip(el.innerText || el.textContent || el.getAttribute('aria-label'), 1200), selector: selector(el), role: el.getAttribute('role'), href: el.hasAttribute('href') ? cleanURL(el.getAttribute('href')) : undefined,
      attributes: Object.fromEntries([...el.attributes].filter(a => /^(id|class|role|aria-label|data-id|data-name|data-testid|data-item-id)$/.test(a.name)).map(a => [a.name, clip(a.value, 200)])),
      ancestors: [el.parentElement, el.parentElement?.parentElement].filter(Boolean).map(p => ({tag: p.localName, selector: selector(p), text: clip(p.innerText, 600)})), rect: {x: rect.x, y: rect.y, width: rect.width, height: rect.height}};
  }
  function removeOverlay() { overlay?.remove(); overlay = null; }
  function highlight(el) {
    if (!(el instanceof Element)) return;
    if (!overlay) { overlay = document.createElement('div'); overlay.setAttribute('data-crawler-studio-overlay', ''); overlay.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;border:2px solid #14b8a6;background:rgba(20,184,166,.1);border-radius:4px;box-sizing:border-box;'; document.documentElement.append(overlay); }
    const r = el.getBoundingClientRect(); Object.assign(overlay.style, {left: r.x + 'px', top: r.y + 'px', width: r.width + 'px', height: r.height + 'px'});
  }
  document.addEventListener('pointermove', e => { if (mode) { hovered = e.composedPath().find(n => n instanceof Element); highlight(hovered); } }, true);
  document.addEventListener('click', e => {
    if (!e.isTrusted) return;
    const el = e.composedPath().find(n => n instanceof Element);
    if (!el) return;
    if (mode) {
      e.preventDefault(); e.stopImmediatePropagation();
      const id = 'mark-' + (++sequence); refs.set(id, el);
      emit({kind: 'mark', id, element: identity(el)}); mode = false; removeOverlay(); return;
    }
    emit({kind: 'interaction', action: 'click', actor, element: identity(el)});
  }, true);
  document.addEventListener('change', e => { const el = e.target; if (!e.isTrusted || !(el instanceof Element)) return; emit({kind: 'interaction', action: 'change', actor, element: identity(el), value: sensitive(el) ? '[敏感输入已隐藏]' : clip(el.value, 300)}); }, true);
  document.addEventListener('scroll', e => { if (e.target !== document) return; clearTimeout(scrollTimer); const source = actor; scrollTimer = setTimeout(() => emit({kind: 'interaction', action: 'scroll', actor: source, scrollY: Math.round(scrollY)}), 350); }, true);
  document.addEventListener('keydown', e => { if (e.key === 'Escape' && mode) { mode = false; removeOverlay(); emit({kind: 'mark_cancelled'}); } }, true);
  function readDOM(selectorValue = 'body') {
    const root = document.querySelector(selectorValue); if (!root) throw new Error('选择器未匹配页面元素。');
    if (sensitive(root)) throw new Error('敏感输入不可读取。');
    const clone = root.cloneNode(true);
    clone.querySelectorAll('script,style,noscript,[data-crawler-studio-overlay],input[type=password]').forEach(n => n.remove());
    clone.querySelectorAll('input,textarea,[contenteditable]').forEach(n => { if (sensitive(n)) n.remove(); });
    for (const el of [clone, ...clone.querySelectorAll('*')]) for (const attr of [...el.attributes]) {
      if (/^on/i.test(attr.name) || /value|token|secret|nonce|password/i.test(attr.name)) el.removeAttribute(attr.name);
      else if (['href', 'src', 'action'].includes(attr.name)) el.setAttribute(attr.name, cleanURL(attr.value));
    }
    return {url: cleanURL(location.href), selector: selectorValue, html: clip(clone.outerHTML, 16000), truncated: clone.outerHTML.length > 16000};
  }
  function collect(spec) {
    if (!Array.isArray(spec.fields) || spec.fields.length > 50) throw new Error('fields 无效。');
    const roots = spec.rowSelector ? [...document.querySelectorAll(spec.rowSelector)].slice(0, 3) : [document];
    return {url: cleanURL(location.href), rows: roots.map((root, index) => {
      const data = {}, provenance = {};
      for (const field of spec.fields) {
        const el = field.selector ? root.querySelector(field.selector) : root;
        let value = null;
        if (field.source === 'page_url') value = cleanURL(location.href);
        else if (el) {
          if (el instanceof Element && sensitive(el)) throw new Error('不能采集敏感输入。');
          if (field.source === 'href' || field.source === 'src') value = el instanceof Element && el.getAttribute(field.source) ? cleanURL(el.getAttribute(field.source)) : null;
          else if (field.source === 'attribute') { if (!/^(data-[\w-]+|title|alt|datetime|content|aria-label)$/.test(field.attribute || '') || /token|secret|password|key/i.test(field.attribute)) throw new Error('属性不在可读取范围。'); value = el.getAttribute(field.attribute); }
          else value = clip(el.innerText || el.textContent, 8000).trim();
        }
        if (value !== null && field.transform === 'number') { const raw = value.replace(/[,，\s]/g, '').match(/-?\d+(\.\d+)?/); value = raw ? Number(raw[0]) : value; }
        if (value !== null && field.transform === 'boolean' && /^(true|false)$/i.test(value)) value = value.toLowerCase() === 'true';
        if (value !== null && field.transform === 'json') { try { value = JSON.parse(value); } catch {} }
        data[field.name] = value; provenance[field.name] = {selector: field.selector || '(记录容器)', source: field.source || 'text', transform: field.transform || 'none'};
      }
      return {data, source: {url: cleanURL(location.href), rowSelector: spec.rowSelector || '(当前文档)', index, provenance, at: new Date().toISOString()}};
    })};
  }
  globalThis.__crawlerStudio = {setMode(value) { mode = !!value; hovered = null; if (!mode) removeOverlay(); return {marking: mode}; }, setActor(value) { actor = value === 'agent' ? 'agent' : 'user'; return true; }, readDOM, collect,
    getMark(id) { const el = refs.get(id); if (!el?.isConnected) throw new Error('标记已过期，请重新标记。'); el.scrollIntoView({block: 'center'}); highlight(el); setTimeout(removeOverlay, 1800); return identity(el); },
    cleanup() { mode = false; removeOverlay(); }};
  return {ready: true, url: cleanURL(location.href)};
}
