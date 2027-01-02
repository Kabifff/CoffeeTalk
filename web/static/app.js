// CoffeeTalk web interface. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
(() => {
  // ---------- tiny helpers ----------
  const $ = (sel, el = document) => el.querySelector(sel);
  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
      else if (k === 'class') el.className = v;
      else if (k === 'style' && typeof v === 'object') for (const [sk, sv] of Object.entries(v)) { if (sk.startsWith('--')) el.style.setProperty(sk, sv); else el.style[sk] = sv; }
      else if (k === 'html') el.innerHTML = v;
      else if (k === 'value') el.value = v;
      else if (v === true) el.setAttribute(k, '');
      else el.setAttribute(k, v);
    }
    for (const kid of kids.flat(Infinity)) {
      if (kid === null || kid === undefined || kid === false) continue;
      el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }
  const ICONS = {
    plus: 'M12 5v14M5 12h14',
    send: 'M5 12h13M13 6l6 6-6 6',
    stop: 'M7 7h10v10H7z',
    menu: 'M4 7h16M4 12h16M4 17h16',
    search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20 20l-4-4',
    chat: 'M5 5h14v10H9l-4 4z',
    models: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 12l8-4.5M12 12v9M12 12L4 7.5',
    bot: 'M8 8h8a3 3 0 0 1 3 3v5a3 3 0 0 1-3 3H8a3 3 0 0 1-3-3v-5a3 3 0 0 1 3-3zM12 4v4M9.5 13h.01M14.5 13h.01',
    gear: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM19.4 13a7.5 7.5 0 0 0 0-2l2-1.5-2-3.5-2.4 1a7.6 7.6 0 0 0-1.7-1L15 3.5h-4L10.6 6a7.6 7.6 0 0 0-1.7 1l-2.4-1-2 3.5 2 1.5a7.5 7.5 0 0 0 0 2l-2 1.5 2 3.5 2.4-1a7.6 7.6 0 0 0 1.7 1l.4 2.5h4l.4-2.5a7.6 7.6 0 0 0 1.7-1l2.4 1 2-3.5z',
    user: 'M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4 20a8 8 0 0 1 16 0',
    help: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6v.6M12 17h.01',
    share: 'M16 6a2.5 2.5 0 1 0 0-.01M6 12a2.5 2.5 0 1 0 0-.01M16 18a2.5 2.5 0 1 0 0-.01M8.2 11l5.6-3.4M8.2 13l5.6 3.4',
    dots: 'M5 12h.01M12 12h.01M19 12h.01',
    copy: 'M8 8h11v11H8zM5 16V5h11',
    redo: 'M4 12a8 8 0 0 1 14-5.3L20 9M20 4v5h-5M20 12a8 8 0 0 1-14 5.3L4 15M4 20v-5h5',
    edit: 'M4 20h4L19 9l-4-4L4 16zM14 6l4 4',
    trash: 'M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13',
    image: 'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4M15 9h.01',
    down: 'M12 4v12M6 10l6 6 6-6M5 20h14',
    globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18',
    pin: 'M9 4h6l-1 6 4 3H6l4-3zM12 13v7',
    x: 'M6 6l12 12M18 6L6 18',
    headphones: 'M4 15v-2a8 8 0 0 1 16 0v2M4 14h3v6H5a1 1 0 0 1-1-1zM20 14h-3v6h2a1 1 0 0 0 1-1z',
    pause: 'M8 5v14M16 5v14',
    back: 'M15 5l-7 7 7 7',
    sun: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5L19 19M5 19l1.5-1.5M17.5 6.5L19 5',
    moon: 'M20 15A8 8 0 0 1 9 4a8 8 0 1 0 11 11z',
    folder: 'M3 6h6l2 2h10v11H3z',
    brush: 'M20 4c-5 2-9 6-11 10l2 2c4-2 8-6 10-11zM9 14c-3 0-3 3-5 5 3 1 7 0 7-3',
    ghost: 'M3 3l18 18M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.1A10 10 0 0 1 12 5c5 0 9 4.5 10 7a13 13 0 0 1-3 4M6.6 6.6C4.4 8 2.8 10 2 12c1 2.5 5 7 10 7 1.7 0 3.2-.4 4.5-1.1',
    clock: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2',
    cards: 'M8 4h12v12H8zM16 16v4H4V8h4M12 8h4M12 12h4',
    lock: 'M6 11h12v10H6zM8 11V7a4 4 0 0 1 8 0v4M12 15v2',
    key: 'M15 4a5 5 0 1 0 0 10 5 5 0 0 0 0-10zM11 12l-7 7 2 2M7 16l2 2',
    phone: 'M8 3h8a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM11 18h2',
    bolt: 'M13 3L5 14h6l-1 7 8-11h-6z',
    play: 'M8 5l11 7-11 7z',
    check: 'M5 12l5 5 9-10',
    mic: 'M12 3a3 3 0 0 0-3 3v6a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3zM5 11a7 7 0 0 0 14 0M12 18v3',
    wave: 'M3 12h2M7 8v8M11 5v14M15 8v8M19 10v4M21 12h0',
    ear: 'M8 18a2 2 0 0 0 4 0c0-2 4-3 4-8a6 6 0 0 0-12 0M10 10a2 2 0 0 1 4 0c0 1.5-2 2-2 3.5',
    tool: 'M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18v3h3l6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-2.4z',
    plug: 'M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4',
    refresh: 'M20 11a8 8 0 0 0-14.3-4.9L4 8M4 4v4h4M4 13a8 8 0 0 0 14.3 4.9L20 16M20 20v-4h-4',
    branch: 'M6 3v12M6 15a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM18 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM18 9c0 6-12 3-12 6',
    file: 'M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6',
    bookmark: 'M6 3h12v18l-6-4-6 4z',
    research: 'M10 17a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM15 15l6 6M7 8.5h6M7 11.5h4',
    book: 'M4 19V5a2 2 0 0 1 2-2h14v14H6a2 2 0 0 0-2 2 2 2 0 0 0 2 2h14v-4M8 7h8M8 11h5',
    roundtable: 'M12 4a2.5 2.5 0 1 0 0 .01M5 17a2.5 2.5 0 1 0 0 .01M19 17a2.5 2.5 0 1 0 0 .01M9.5 11.5a3.5 3.5 0 1 0 5 0 3.5 3.5 0 0 0-5 0',
  };
  function icon(name, cls) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('class', cls || 'icon-svg');
    const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', ICONS[name] || '');
    svg.append(p);
    return svg;
  }
  function wave() {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 300 18');
    svg.setAttribute('preserveAspectRatio', 'none');
    svg.setAttribute('class', 'wave');
    svg.setAttribute('aria-hidden', 'true');
    const cols = ['#F4E8C8', '#DDA63F', '#D9694A'];
    cols.forEach((c, i) => {
      const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
      p.setAttribute('d', `M0 ${2.5 + i * 4} H${204 - i * 2} L${210 - i * 2} ${7.5 + i * 4} H300`);
      p.setAttribute('fill', 'none');
      p.setAttribute('stroke', c);
      p.setAttribute('stroke-width', '3');
      svg.append(p);
    });
    return svg;
  }
  const fmtBytes = (n) => {
    if (!n) return '0 B';
    const u = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(i >= 3 ? 1 : 0) + ' ' + u[i];
  };
  // Translated text with values filled in ({0}, {1}...). Plain text is translated by i18n.js as it's shown.
  const tr = (text, ...v) => (window.KPI18N ? KPI18N.t(text, ...v) : text.replace(/\{(\d)\}/g, (_, i) => v[i]));
  const initials = (name) => (name || '?').trim().split(/\s+/).map((w) => w[0]).slice(0, 2).join('').toUpperCase();
  const ago = (t) => {
    const s = Date.now() / 1000 - t;
    if (s < 60) return 'just now';
    if (s < 3600) return tr('{0} min ago', Math.floor(s / 60));
    if (s < 86400) return tr('{0} h ago', Math.floor(s / 3600));
    return new Date(t * 1000).toLocaleDateString(window.KPI18N ? KPI18N.locale : undefined);
  };

  function toast(msg, kind) {
    // The same message already on screen (a page that checks every few seconds) isn't shown twice.
    const same = [...$('#toasts').children].find((t) => t.dataset.msg === String(msg) && !t.dataset.gone);
    if (same) return same;
    const el = h('div', { class: 'toast ' + (kind || '') }, msg);
    el.dataset.msg = String(msg);
    $('#toasts').append(el);
    setTimeout(() => { el.dataset.gone = '1'; el.remove(); }, kind === 'err' ? 6000 : 3200);
    return el;
  }

  // When CoffeeTalk can't be reached (it's restarting, updating, or was stopped), one notice says
  // so instead of a "Failed to fetch" from every part of the page, and it goes away by itself when
  // CoffeeTalk answers again. A CoffeeTalk that started again meanwhile reloads the page.
  let offlineNote = null, checking = null;
  function connectionLost() {
    if (checking) return checking;
    if (offlineNote) return Promise.resolve(true);
    const bootId = state.status && state.status.boot;
    async function probe() {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 5000);
      try {
        const res = await fetch('/api/status', {
          credentials: 'same-origin', cache: 'no-store', signal: controller.signal
        });
        if (res.ok) {
          const st = await res.json();
          if (bootId && st.boot && st.boot !== bootId) location.reload();
          offlineNote?.remove();
          offlineNote = null;
          return false;
        }
      } catch (_) { /* status unavailable */ }
      finally { clearTimeout(timeout); }
      if (!offlineNote) {
        offlineNote = h('div', { class: 'toast err' }, tr('Can’t reach CoffeeTalk. Trying again…'));
        $('#toasts').append(offlineNote);
      }
      // Schedule only after completion, even if the server is slow.
      setTimeout(probe, 2000);
      return true;
    }
    checking = probe().finally(() => { checking = null; });
    return checking;
  }

  class ApiError extends Error { constructor(msg, status) { super(msg); this.status = status; this.fromServer = true; } }
  // Each open page names itself, so live updates about what it did itself can be skipped.
  const clientId = Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
  async function api(method, path, body, signal) {
    const opt = { method, headers: { 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId }, credentials: 'same-origin' };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    let res;
    if (signal) opt.signal = signal;
    try {
      res = await fetch(path, opt);
    } catch (e) {
      if (e && e.name === 'AbortError') throw e;
      // Never replay a write whose outcome is unknown.
      e.offline = await connectionLost();
      throw e;
    }
    let data = null;
    try { data = await res.json(); } catch (_) { /* empty */ }
    if (!res.ok) {
      if (res.status === 401 && state.user && !path.startsWith('/api/me/password')) { state.user = null; boot(); }
      throw new ApiError((data && data.error) || res.statusText, res.status);
    }
    return data;
  }
  const safe = (fn) => async (...a) => { try { await fn(...a); } catch (e) { if (!e.offline) toast(e.message, 'err'); } };

  // ---------- markdown ----------
  if (window.marked) marked.setOptions({ gfm: true, breaks: true });
  if (window.DOMPurify) {
    DOMPurify.addHook('afterSanitizeAttributes', (node) => {
      if (node.tagName === 'A') { node.setAttribute('target', '_blank'); node.setAttribute('rel', 'noopener noreferrer'); }
    });
  }
  // Math ($…$, $$…$$, \(…\), \[…\]) is taken out before Markdown sees it (Markdown would eat its
  // backslashes and underscores) and drawn with KaTeX afterwards. Code is left alone. "$5 and $10"
  // stays money: an inline $…$ can't start or end with a space, or end right before a digit.
  const MATH_OPEN = '', MATH_CLOSE = '', CODE_OPEN = '', CODE_CLOSE = '';
  function takeMath(text) {
    const maths = [];
    const keep = (tex, display) => { maths.push({ tex: tex.trim(), display }); return MATH_OPEN + (maths.length - 1) + MATH_CLOSE; };
    const out = [];
    // Fenced code blocks stay as they are.
    const parts = text.split(/(^[ \t]{0,3}(?:```|~~~)[^\n]*\n[\s\S]*?(?:\n[ \t]{0,3}(?:```|~~~)[ \t]*(?=\n|$)|$))/m);
    for (let i = 0; i < parts.length; i++) {
      if (i % 2 === 1) { out.push(parts[i]); continue; }
      const codes = [];
      let prose = parts[i].replace(/(`+)([\s\S]*?[^`])\1(?!`)/g, (m) => { codes.push(m); return CODE_OPEN + (codes.length - 1) + CODE_CLOSE; });
      prose = prose
        .replace(/\$\$([\s\S]+?)\$\$/g, (_, t) => keep(t, true))
        .replace(/\\\[([\s\S]+?)\\\]/g, (_, t) => keep(t, true))
        .replace(/\\\(([\s\S]+?)\\\)/g, (_, t) => keep(t, false))
        .replace(/(^|[^\\$\w])\$(?=[^\s$])((?:\\\$|[^$\n])+?)(?<=[^\s\\])\$(?![\d\w])/g, (_, pre, t) => pre + keep(t, false));
      out.push(prose.replace(new RegExp(CODE_OPEN + '(\\d+)' + CODE_CLOSE, 'g'), (_, n) => codes[+n]));
    }
    return { text: out.join(''), maths };
  }
  function putMath(el, maths) {
    if (!maths.length) return;
    const re = new RegExp(MATH_OPEN + '(\\d+)' + MATH_CLOSE);
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    const nodes = [];
    while (walker.nextNode()) if (walker.currentNode.nodeValue.includes(MATH_OPEN)) nodes.push(walker.currentNode);
    for (const node of nodes) {
      const frag = document.createDocumentFragment();
      let rest = node.nodeValue, m;
      while ((m = re.exec(rest))) {
        if (m.index) frag.append(rest.slice(0, m.index));
        const { tex, display } = maths[+m[1]] || { tex: '', display: false };
        const span = h('span', { class: display ? 'math display' : 'math' });
        try { window.katex.render(tex, span, { displayMode: display, throwOnError: false, output: 'htmlAndMathml' }); } catch (_) { span.textContent = tex; }
        frag.append(span);
        rest = rest.slice(m.index + m[0].length);
      }
      if (rest) frag.append(rest);
      node.replaceWith(frag);
    }
  }
  if (window.hljs) hljs.configure({ ignoreUnescapedHTML: true });
  const codeLang = (code) => (/\blanguage-([\w+#.-]+)/.exec(code.className) || [])[1]?.toLowerCase() || '';
  // renderMD draws a reply. live: it's still being written, so the heavier parts (diagrams,
  // pictures, previews) wait until it's done.
  function renderMD(el, text, live) {
    const { text: md, maths } = window.katex ? takeMath(text || '') : { text: text || '', maths: [] };
    const html = window.marked ? marked.parse(md) : md;
    el.innerHTML = window.DOMPurify ? DOMPurify.sanitize(html, { FORBID_TAGS: ['style', 'form', 'input'], FORBID_ATTR: ['style'] }) : '';
    putMath(el, maths);
    el.querySelectorAll('pre').forEach((pre) => {
      const code = pre.querySelector('code');
      const src = code ? code.textContent : pre.textContent;
      let lang = code ? codeLang(code) : '';
      if ((lang === 'xml' || lang === 'html' || !lang) && /^\s*<svg[\s>]/i.test(src)) lang = 'svg';
      if (code && window.hljs && src.length < (live ? 20000 : 200000)) {
        if (lang && lang !== 'mermaid' && hljs.getLanguage(lang)) hljs.highlightElement(code);
        else if (!lang && !live && src.length < 3000) { const r = hljs.highlightAuto(src); if (r.relevance > 5) { code.innerHTML = r.value; code.classList.add('hljs'); } }
      }
      const tools = h('div', { class: 'code-tools' });
      if (lang && lang !== 'plaintext' && lang !== 'text') tools.append(h('span', { class: 'code-lang' }, lang));
      if (!live && lang === 'html') tools.append(h('button', { class: 'copy', type: 'button', onclick: () => previewPage(src) }, 'Preview'));
      const b = h('button', { class: 'copy', type: 'button' }, 'Copy');
      b.addEventListener('click', () => { clip(src).then(() => { b.textContent = tr('Copied'); setTimeout(() => (b.textContent = tr('Copy')), 1500); }); });
      tools.append(b);
      pre.append(tools);
      if (!live && lang === 'svg') showPicture(pre, src);
      if (!live && lang === 'mermaid') showDiagram(pre, src);
    });
  }
  // A picture or diagram shown in place of its code, with a button to see the code.
  function swapForCode(pre, view) {
    const toggle = h('button', { class: 'btn small ghost code-toggle', type: 'button' }, 'Show code');
    toggle.addEventListener('click', () => { const hide = pre.hidden; pre.hidden = !hide; toggle.textContent = tr(hide ? 'Hide code' : 'Show code'); });
    pre.hidden = true;
    pre.before(h('div', { class: 'rendered' }, view, toggle));
  }
  // An SVG drawn as a picture: pictures can't run scripts, so this is safe whatever it holds.
  function showPicture(pre, src) {
    const img = h('img', { class: 'svg-pic', alt: tr('Picture drawn by the model'), src: 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(src) });
    img.addEventListener('error', () => { img.closest('.rendered')?.remove(); pre.hidden = false; });
    swapForCode(pre, img);
  }
  let mermaidLoad = null, mermaidN = 0;
  function loadMermaid() {
    if (window.mermaid) return Promise.resolve(window.mermaid);
    mermaidLoad ||= new Promise((resolve, reject) => {
      const sc = h('script', { src: 'vendor/mermaid.min.js' });
      sc.onload = () => resolve(window.mermaid);
      sc.onerror = () => { mermaidLoad = null; reject(new Error('Mermaid didn’t load')); };
      document.head.append(sc);
    });
    return mermaidLoad;
  }
  async function showDiagram(pre, src) {
    const box = h('div', { class: 'diagram' });
    swapForCode(pre, box);
    try {
      const m = await loadMermaid();
      const dark = document.documentElement.dataset.theme === 'dark';
      // Labels as SVG text (not HTML inside the picture), so the drawing can be cleaned like any picture.
      m.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'base', themeVariables: dark
        ? { darkMode: true, background: '#2F352F', primaryColor: '#2C5553', primaryTextColor: '#EFE4C6', primaryBorderColor: '#7FBFB5', secondaryColor: '#5C4524', tertiaryColor: '#3A3F37', lineColor: '#B8AF94', textColor: '#EFE4C6' }
        : { background: '#F5ECD4', primaryColor: '#CFE0D6', primaryTextColor: '#2B2823', primaryBorderColor: '#2F7470', secondaryColor: '#F0D9B8', tertiaryColor: '#FAF4E2', lineColor: '#625A48', textColor: '#2B2823' },
        htmlLabels: false, flowchart: { htmlLabels: false } });
      const { svg } = await m.render('kp-diagram-' + (++mermaidN), src);
      box.innerHTML = DOMPurify.sanitize(svg, { USE_PROFILES: { svg: true, svgFilters: true } });
    } catch (e) {
      box.closest('.rendered')?.remove();
      pre.hidden = false;
      pre.after(h('p', { class: 'hint' }, tr('This diagram has a mistake in it, so here’s its code.')));
      document.getElementById('dkp-diagram-' + mermaidN)?.remove(); // Mermaid leaves a broken copy behind
    }
  }
  // A web page a model wrote, run in a sandbox of its own (preview.html): it can't reach
  // CoffeeTalk, your chats or your sign-in.
  function previewPage(html) {
    const frame = h('iframe', { class: 'preview-frame', src: 'preview.html', sandbox: 'allow-scripts allow-modals allow-popups', title: tr('Preview') });
    const onMsg = (e) => { if (e.source === frame.contentWindow && e.data?.previewReady) frame.contentWindow.postMessage({ html }, '*'); };
    addEventListener('message', onMsg);
    const d = dialog(h('div', { class: 'row' }, h('h2', { style: { margin: 0, flex: 1 } }, 'Preview'),
      h('button', { class: 'btn small', type: 'button', onclick: () => { frame.src = 'preview.html'; } }, icon('refresh'), 'Reload'),
      h('button', { class: 'btn small', type: 'button', onclick: () => d.close() }, icon('x'), 'Close')),
      h('p', { class: 'hint', style: { margin: '.3em 0 .6em' } }, 'Runs on its own, away from your chats. It may load files from the internet.'),
      frame);
    d.classList.add('wide');
    d.addEventListener('close', () => removeEventListener('message', onMsg));
  }

  // ---------- theme ----------
  const ACCENTS = [
    { id: 'como', name: 'Como green', light: '#3F7350', deep: '#2C5439', soft: '#D8E0C4', dark: '#8FBF8A' },
    { id: 'river', name: 'Mississippi blue', light: '#35708A', deep: '#25526A', soft: '#D0DFDD', dark: '#86B9C9' },
    { id: 'carnival', name: 'Winter Carnival red', light: '#B0442F', deep: '#86301F', soft: '#F0D3C2', dark: '#E58A6E' },
    { id: 'mears', name: 'Mears Park magenta', light: '#A4476A', deep: '#7C2F4D', soft: '#EDD0D2', dark: '#DB8FA8' },
    { id: 'lilac', name: 'Lilac Way purple', light: '#6F5B8E', deep: '#524170', soft: '#DFD4DC', dark: '#B6A3D0' },
    { id: 'harriet', name: 'Harriet Island teal', light: '#2F7470', deep: '#1F5654', soft: '#CFE0D6', dark: '#7FBFB5' },
    { id: 'cathedral', name: 'Cathedral copper', light: '#A0561C', deep: '#7A4012', soft: '#F0D9B8', dark: '#E2A05E' },
  ];
  // Colors for people and projects. Ones picked before the colors were faded are saved in their
  // old bright form, so they're shown as their faded match.
  const COLORS = ['#3F7350', '#35708A', '#B0602A', '#A4476A', '#6F5B8E', '#2F7470', '#B0442F', '#8A6A1C'];
  const FADED = {
    '#10A250': '#3F7350', '#0091D5': '#35708A', '#FF7A00': '#B0602A', '#E5337E': '#A4476A', '#7B4DFF': '#6F5B8E', '#00A39A': '#2F7470', '#E8462E': '#B0442F', '#D9A400': '#8A6A1C',
    '#00A86B': '#3F7350', '#FF8A00': '#B0602A', '#1E88E5': '#35708A', '#E91E63': '#A4476A', '#8E24AA': '#7A4F7E', '#00ACC1': '#2F7470', '#F4511E': '#B0442F', '#7CB342': '#66742F', '#FDD835': '#8A6A1C', '#5E35B1': '#6F5B8E',
  };
  const faded = (c) => FADED[(c || '').toUpperCase()] || c;
  const DARK_PALETTES = [
    { id: 'classic', name: 'Classic', bg: '#1C201D', dot: '#8FBF8A' },
    { id: 'cosmic', name: 'Cosmic', bg: '#100D24', dot: '#BBA6FF' },
    { id: 'coffee-shop', name: 'Coffee Shop', bg: '#25180F', dot: '#F1C89B' },
    { id: 'radio-shack', name: 'Radio Shack', bg: '#08150F', dot: '#91F0B0' },
    { id: 'minimal', name: 'Minimal', bg: '#202124', dot: '#8AB4F8' },
    { id: 'oled', name: 'OLED Black', bg: '#000000', dot: '#D7C4FF' },
  ];
  function applyTheme() {
    const t = localStorage.getItem('kp_theme') || 'auto';
    const dark = t === 'dark' || (t === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    const palId = localStorage.getItem('kp_palette') || 'classic';
    const pal = DARK_PALETTES.find((x) => x.id === palId) || DARK_PALETTES[0];
    if (dark && pal.id !== 'classic') document.documentElement.dataset.palette = pal.id;
    else delete document.documentElement.dataset.palette;
    const a = ACCENTS.find((x) => x.id === localStorage.getItem('kp_accent')) || ACCENTS[0];
    const r = document.documentElement.style;
    r.setProperty('--accent', dark ? a.dark : a.light);
    r.setProperty('--accent-deep', dark ? a.dark : a.deep);
    r.setProperty('--accent-soft', dark ? 'color-mix(in srgb, ' + a.dark + ' 18%, transparent)' : a.soft);
    const meta = $('meta[name="theme-color"]');
    if (meta) meta.content = dark ? pal.bg : '#2F6B69';
  }
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', applyTheme);
  applyTheme();

  // ---------- state ----------
  const state = {
    status: null, user: null, chats: [], models: [], defaultModel: '', assistants: [],
    chat: null, messages: [], pendingModel: '', pendingAssistant: '',
    attachments: [], docs: [], timers: [], search: '', engine: null,
    projects: [], pendingProject: '', pendingTemporary: false, research: false, queue: loadQueue(),
    knowledge: [], chatKnowledge: [], pendingKnowledge: [],
    pics: null, picture: null, // making pictures: what the computer can do, and the choices while it's on
    cloud: null, // optional BYOK cloud providers, Private Mode & monthly usage limits
    voiceDiag: { lastHeard: '', lastReply: '', lastRoute: '' },
  };
  const clearTimers = () => { state.timers.forEach(clearInterval); state.timers = []; };
  const every = (ms, fn) => {
    let busy = false;
    const tick = async () => {
      if (busy || offlineNote || checking) return;
      busy = true;
      try { await fn(); } finally { busy = false; }
    };
    state.timers.push(setInterval(tick, ms));
    tick();
  };

  // ---------- start ----------
  async function boot() {
    clearTimers();
    stopSync();
    try {
      state.status = await api('GET', '/api/status');
    } catch (e) {
      $('#app').replaceChildren(h('div', { class: 'boot' }, h('img', { src: 'icon.svg', width: 96, height: 96, alt: '' }), h('p', {}, "Can't reach CoffeeTalk. Is it running?"), h('button', { class: 'btn primary', onclick: boot }, 'Try again')));
      return;
    }
    state.user = state.status.user;
    if (state.status.setupNeeded) return renderSetup();
    if (!state.user) return renderLogin();
    await loadBasics();
    renderShell();
    changeCards(true);
    route();
    window.KaffepratApp?.shareReady?.();
    startSync();
    startWakeWord();
    setTimeout(() => updateNotice().catch(() => {}), 1500);
    setTimeout(() => crashNotice().catch(() => {}), 2500);
  }

  async function loadBasics() {
    const [chats, models, assistants, engine, projects, knowledge, cards] = await Promise.all([
      api('GET', '/api/chats'), api('GET', '/api/models'), api('GET', '/api/assistants'), api('GET', '/api/engine'), api('GET', '/api/projects').catch(() => []),
      api('GET', '/api/knowledge').catch(() => []), api('GET', '/api/me/cards').catch(() => null), loadSpeech(), loadCloud(),
    ]);
    state.cards = cards;
    state.chats = chats;
    state.projects = projects;
    state.knowledge = knowledge;
    state.models = models.models;
    state.defaultModel = models.default;
    state.assistants = assistants;
    state.engine = engine;
    loadTools();
    loadPics();
    study.refresh().catch(() => {});
  }
  async function loadCloud() {
    try { state.cloud = await api('GET', '/api/cloud'); } catch (_) { state.cloud = null; }
  }
  // Whether this computer can make pictures (for the message box's picture button).
  async function loadPics() {
    try { state.pics = await api('GET', '/api/pictures'); } catch (_) { state.pics = null; }
    drawPictureButton();
  }
  // Natural voices: replies are read on the CoffeeTalk computer when it has a voice, unless this
  // device was set to use its own.
  async function loadSpeech() {
    try { state.speech = await api('GET', '/api/voice/speech'); } catch (_) { state.speech = null; }
    const sp = state.speech;
    KPVoice.setNatural(!!(sp && sp.ready) && localStorage.getItem('kp_natural') !== '0', localStorage.getItem('kp_naturalVoice') || '');
  }
  // The MCP tools this person may use (for the chat box's tools button).
  async function loadTools() {
    try { state.tools = await api('GET', '/api/tools'); } catch (_) { state.tools = { tools: [], starting: 0 }; }
    drawToolsButton();
    if (state.tools.starting) setTimeout(loadTools, 4000);
  }
  const toolsOn = () => localStorage.getItem('kp_tools') !== '0';
  async function refreshChats() {
    const [chats, projects] = await Promise.all([api('GET', '/api/chats'), api('GET', '/api/projects').catch(() => state.projects)]);
    state.chats = chats; state.projects = projects; renderChatList();
  }
  let modelsAsked = 0, modelsGot = 0;
  async function refreshModels(signal) {
    const n = ++modelsAsked;
    const m = await api('GET', '/api/models', undefined, signal);
    if (signal?.aborted) return;
    if (n < modelsGot) return; // a later answer came first
    modelsGot = n;
    state.models = m.models; state.defaultModel = m.default;
    showAsked();
  }

  // ---------- setup & sign in ----------
  function welcome(...kids) {
    return h('div', { class: 'welcome' }, h('div', { class: 'panel' },
      h('img', { class: 'logo-big', src: 'atomic-pot.svg', alt: '' }),
      h('h1', {}, 'CoffeeTalk'),
      h('p', { class: 'tag' }, 'Free, private AI chat. Your computer, your models, your conversations.'),
      h('div', { class: 'card' }, ...kids),
      h('div', { class: 'welcome-lang' }, languagePicker(),
        h('button', { class: 'btn small', type: 'button', onclick: () => openHelp() }, icon('help'), 'Help'))));
  }
  // English, Español, Français, Norsk or Deutsch. Changing it reloads the page in that language.
  function languagePicker() {
    const L = window.KPI18N;
    if (!L) return null;
    const sel = h('select', { class: 'input', 'aria-label': 'Language', translate: 'no' }, L.languages.map(([code, name]) => h('option', { value: code }, name)));
    sel.value = L.lang;
    sel.addEventListener('change', () => L.setLang(sel.value));
    return sel;
  }
  function renderSetup() {
    if (state.status.chooseFolders) { renderFolderChoice().catch((e) => toast(e.message, 'err')); return; }
    if (!state.status.setupAllowed) {
      $('#app').replaceChildren(welcome(h('h2', {}, 'Almost ready'), h('p', {}, 'Finish setting up CoffeeTalk on the computer where it runs. Then come back here and sign in.')));
      return;
    }
    const err = h('div', { class: 'error-text' });
    const f = h('form', {},
      h('h2', {}, 'Make your account'),
      h('p', { class: 'hint' }, "You'll be the admin. You can add accounts for family and friends later; each person only sees their own chats unless they share."),
      field('Your name', h('input', { class: 'input', name: 'displayName', autocomplete: 'name', required: true })),
      field('Username', h('input', { class: 'input', name: 'username', autocomplete: 'username', required: true, autocapitalize: 'none' })),
      field('Password', h('input', { class: 'input', type: 'password', name: 'password', autocomplete: 'new-password', required: true }), 'At least 10 characters. A short phrase is easy to remember.'),
      field('Password again', h('input', { class: 'input', type: 'password', name: 'password2', autocomplete: 'new-password', required: true })),
      err, h('button', { class: 'btn primary', style: { width: '100%' } }, 'Start brewing'));
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      const d = Object.fromEntries(new FormData(f));
      if (d.password !== d.password2) { err.textContent = "The passwords don't match."; return; }
      try { await api('POST', '/api/setup', { ...d, device: deviceName() }); boot(); } catch (x) { err.textContent = x.message; }
    });
    $('#app').replaceChildren(welcome(f));
  }
  function deviceName() { return /KaffepratAndroid/.test(navigator.userAgent) ? 'Android app' : /KaffepratDesktop/.test(navigator.userAgent) ? 'Desktop app' : ''; }
  function renderLogin(signup) {
    const err = h('div', { class: 'error-text' });
    const f = h('form', {},
      h('h2', {}, signup ? 'Make an account' : 'Welcome back'),
      signup ? field('Your name', h('input', { class: 'input', name: 'displayName', autocomplete: 'name' })) : null,
      field('Username', h('input', { class: 'input', name: 'username', autocomplete: 'username', required: true, autocapitalize: 'none', autofocus: true })),
      field('Password', h('input', { class: 'input', type: 'password', name: 'password', autocomplete: signup ? 'new-password' : 'current-password', required: true })),
      err, h('button', { class: 'btn primary', style: { width: '100%' } }, signup ? 'Make account' : 'Sign in'),
      state.status.signupAllowed ? h('p', { class: 'hint', style: { textAlign: 'center' } },
        h('a', { href: '#', onclick: (e) => { e.preventDefault(); renderLogin(!signup); } }, signup ? 'I already have an account' : 'New here? Make an account')) : null);
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      try {
        const r = await api('POST', signup ? '/api/signup' : '/api/login', { ...Object.fromEntries(new FormData(f)), device: deviceName() });
        if (r && r.twoStep) { renderTwoStep(r); return; }
        boot();
      } catch (x) { err.textContent = x.message; }
    });
    $('#app').replaceChildren(welcome(f));
  }

  // ---------- two-step sign-in ----------
  // The second step of signing in: the code from an authenticator app, or a recovery code. When
  // the admin requires two-step sign-in and this account hasn't set it up, it's set up here.
  function renderTwoStep(r) {
    const err = h('div', { class: 'error-text' });
    let recovery = false;
    const input = h('input', { class: 'input', name: 'code', required: true, autocomplete: 'one-time-code', inputmode: 'numeric', autocapitalize: 'none', spellcheck: 'false', autofocus: true, style: { fontSize: '1.4rem', letterSpacing: '.2em', textAlign: 'center' } });
    const label = h('span', {}, r.setup ? 'The 6-digit code the app shows' : 'Code from your authenticator app');
    const switchLink = r.setup ? null : h('a', { href: '#', onclick: (e) => {
      e.preventDefault(); recovery = !recovery; input.value = '';
      input.setAttribute('inputmode', recovery ? 'text' : 'numeric');
      input.placeholder = recovery ? 'xxxx-xxxx' : '';
      label.textContent = tr(recovery ? 'Recovery code' : 'Code from your authenticator app');
      switchLink.textContent = tr(recovery ? 'Use the code from my app' : 'Use a recovery code instead');
      input.focus();
    } }, 'Use a recovery code instead');
    const f = h('form', {},
      h('h2', {}, r.setup ? 'Set up two-step sign-in' : 'Two-step sign-in'),
      r.setup ? [
        h('p', { class: 'hint' }, 'This CoffeeTalk asks for a code from an authenticator app as well as your password, so a stolen password isn’t enough to get in. Any authenticator app works, like Google Authenticator, Microsoft Authenticator, 2FAS or 1Password.'),
        h('p', {}, h('b', {}, '1. '), 'In the app, add an account and scan this code.'),
        twoStepSecret(r.uri, r.secret),
        h('p', {}, h('b', {}, '2. '), 'Type the code the app shows for CoffeeTalk.'),
      ] : h('p', { class: 'hint' }, 'Open your authenticator app and type the code it shows for CoffeeTalk.'),
      h('label', { class: 'field' }, label, input),
      err, h('button', { class: 'btn primary', style: { width: '100%' } }, r.setup ? 'Turn on and sign in' : 'Sign in'),
      h('p', { class: 'hint', style: { textAlign: 'center' } }, switchLink, switchLink ? ' · ' : null,
        h('a', { href: '#', onclick: (e) => { e.preventDefault(); renderLogin(); } }, 'Start again')));
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      try {
        const done = await api('POST', '/api/login/code', { ticket: r.ticket, code: input.value });
        if (done.recoveryCodes) { $('#app').replaceChildren(welcome(recoveryView(done.recoveryCodes, boot))); return; }
        boot();
      } catch (x) { err.textContent = x.message; input.select(); if (/start again/i.test(x.message)) setTimeout(() => renderLogin(), 2500); }
    });
    $('#app').replaceChildren(welcome(f));
    input.focus();
  }
  // The QR code to scan, and the key to type for an app that can't scan.
  function twoStepSecret(uri, secret) {
    const grouped = secret.replace(/(.{4})/g, '$1 ').trim();
    return h('div', { class: 'row', style: { alignItems: 'flex-start', marginBottom: '1rem' } }, qrImg(uri),
      h('div', { style: { flex: 1, minWidth: '12em' } },
        h('p', { class: 'hint', style: { marginTop: 0 } }, 'Can’t scan it? Choose to type a key in the app, and type this:'),
        h('div', { class: 'code-box mono' }, grouped),
        h('button', { class: 'btn small', type: 'button', onclick: () => copyText(secret) }, icon('copy'), 'Copy key')));
  }
  // Recovery codes are shown once: each one signs in once if the phone is lost.
  function recoveryView(codes, done) {
    const text = codes.join('\n');
    const saveFile = () => {
      const a = h('a', { href: URL.createObjectURL(new Blob([tr('CoffeeTalk recovery codes') + '\n\n' + text + '\n'], { type: 'text/plain' })), download: 'CoffeeTalk recovery codes.txt' });
      document.body.append(a); a.click(); a.remove();
    };
    return h('div', {},
      h('h2', {}, 'Save your recovery codes'),
      h('p', {}, 'If you lose your phone, each of these codes signs you in once instead of a code from the app. Keep them somewhere safe, like a password manager or on paper. They won’t be shown again.'),
      h('div', { class: 'code-box mono', style: { columns: 2, whiteSpace: 'pre' } }, text),
      h('div', { class: 'row', style: { marginTop: '.8rem' } },
        h('button', { class: 'btn small', type: 'button', onclick: () => copyText(text) }, icon('copy'), 'Copy'),
        h('button', { class: 'btn small', type: 'button', onclick: saveFile }, icon('down'), 'Save as a file'),
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn primary', type: 'button', onclick: done }, 'I’ve saved them')));
  }
  function passwordDialog(title, text, yes) {
    return new Promise((resolve) => {
      const pw = h('input', { class: 'input', type: 'password', autocomplete: 'current-password' });
      let result = null;
      const f = h('form', {}, h('h2', {}, title), text ? h('p', {}, text) : null, field('Your password', pw),
        h('div', { class: 'row end' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'), h('button', { class: 'btn primary' }, yes)));
      f.addEventListener('submit', (e) => { e.preventDefault(); result = pw.value; d.close(); });
      const d = dialog(f);
      d.addEventListener('close', () => resolve(result));
      pw.focus();
    });
  }
  async function turnOnTwoStep(after) {
    const pw = await passwordDialog('Turn on two-step sign-in', 'You’ll scan a code with an authenticator app on your phone, then type the code it shows each time you sign in on a new device.', 'Next');
    if (pw === null) return;
    const s = await api('POST', '/api/me/two-step/start', { password: pw });
    const code = h('input', { class: 'input', autocomplete: 'one-time-code', inputmode: 'numeric', required: true, style: { fontSize: '1.3rem', letterSpacing: '.2em', textAlign: 'center' } });
    const err = h('div', { class: 'error-text' });
    const f = h('form', {}, h('h2', {}, 'Scan with your authenticator app'),
      h('p', { class: 'hint' }, 'Any authenticator app works, like Google Authenticator, Microsoft Authenticator, 2FAS or 1Password.'),
      twoStepSecret(s.uri, s.secret), field('The 6-digit code it shows', code), err,
      h('div', { class: 'row end' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'), h('button', { class: 'btn primary' }, 'Turn on')));
    const d = dialog(f);
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      try {
        const r = await api('POST', '/api/me/two-step/confirm', { code: code.value });
        f.replaceWith(recoveryView(r.recoveryCodes, () => d.close()));
        d.addEventListener('close', after);
      } catch (x) { err.textContent = x.message; code.select(); }
    });
    code.focus();
  }
  async function twoStepCard() {
    const [t, events] = await Promise.all([api('GET', '/api/me/two-step'), api('GET', '/api/me/sign-ins')]);
    state.user.twoStep = t.on;
    let box = null;
    const redraw = async () => box.replaceWith(await twoStepCard());
    const WHAT = { password: 'password', code: 'app code', recovery: 'recovery code', blocked: 'too many tries' };
    box = h('div', { class: 'card' },
      h('div', { class: 'row' }, h('span', { class: 'dot ' + (t.on ? 'on' : 'warn') }), h('b', { style: { flex: 1 } }, t.on ? 'Two-step sign-in is on' : 'Two-step sign-in is off')),
      h('p', { class: 'hint' }, t.on
        ? tr('Signing in on a new device asks for the code from your authenticator app. Recovery codes left: {0}.', t.recoveryLeft)
        : 'Ask for a code from an authenticator app on your phone as well as your password, so a stolen password isn’t enough. Worth turning on if CoffeeTalk can be reached from the internet.'),
      t.required ? h('p', { class: 'hint' }, 'Your admin requires it for your account.') : null,
      h('div', { class: 'row' }, t.on ? [
        h('button', { class: 'btn small', onclick: safe(async () => {
          const pw = await passwordDialog('New recovery codes', 'Your old recovery codes stop working.', 'Make new codes');
          if (pw === null) return;
          const r = await api('POST', '/api/me/two-step/recovery', { password: pw });
          const d = dialog(recoveryView(r.recoveryCodes, () => d.close()));
          d.addEventListener('close', redraw);
        }) }, icon('key'), 'New recovery codes'),
        t.required ? null : h('button', { class: 'btn small danger', onclick: safe(async () => {
          const pw = await passwordDialog('Turn off two-step sign-in?', 'Signing in will only need your password again.', 'Turn off');
          if (pw === null) return;
          await api('POST', '/api/me/two-step/off', { password: pw }); toast('Two-step sign-in is off', 'good'); redraw();
        }) }, 'Turn off')]
        : h('button', { class: 'btn primary', onclick: safe(() => turnOnTwoStep(redraw)) }, icon('lock'), 'Turn on')),
      events.length ? h('details', { style: { marginTop: '1rem' } }, h('summary', {}, 'Recent sign-in attempts'),
        h('div', { class: 'list' }, events.map((e) => h('div', { class: 'list-row' }, h('span', { class: 'dot ' + (e.ok ? 'on' : 'bad') }),
          h('div', { class: 'grow' }, h('b', {}, tr(e.ok ? 'Signed in' : 'Didn’t get in')), ' · ', tr(WHAT[e.what] || e.what), h('div', { class: 'sub' }, ago(e.at) + ' · ' + e.ip)))))) : null);
    return box;
  }
  function field(label, input, hint) {
    return h('label', { class: 'field' }, h('span', {}, label), input, hint ? h('small', {}, hint) : null);
  }

  // ---------- shell ----------
  function renderShell() {
    const u = state.user;
    const navLink = (hash, ic, label) => h('a', { href: hash, 'data-nav': hash }, icon(ic), label);
    const searchInput = h('input', { class: 'input', type: 'search', placeholder: 'Search chats', 'aria-label': 'Search chats', value: state.search });
    let st;
    searchInput.addEventListener('input', () => { clearTimeout(st); st = setTimeout(() => { state.search = searchInput.value; renderChatList(); }, 250); });
    const shell = h('div', { class: 'shell', id: 'shell' },
      h('aside', { class: 'sidebar', 'aria-label': 'Chats and menu' },
        h('div', { class: 'brand-row' },
          h('a', { class: 'brand', href: '#/' }, h('img', { src: 'icon.svg', alt: '' }), h('b', {}, 'CoffeeTalk')),
          h('button', { class: 'help-link', type: 'button', title: tr('Help (F1)'), 'aria-label': tr('Help (F1)'), onclick: () => { closeNav(); openHelp(); } }, icon('help'))),
        wave(),
        h('div', { class: 'side-actions' },
          h('div', { class: 'side-actions-row' },
            h('button', { class: 'btn warm', onclick: () => { state.pendingAssistant = ''; state.pendingProject = ''; state.pendingTemporary = !!state.cloud?.incognitoDefault; location.hash = '#/'; if (location.hash === '#/') route(); closeNav(); } }, icon('plus'), 'New chat'),
            h('a', { class: 'btn rt-launch', href: '#/roundtable', 'data-nav': '#/roundtable', title: tr('AI Roundtable & Debates'), onclick: closeNav }, icon('roundtable'), 'Roundtable')),
          h('div', { class: 'search' }, icon('search'), searchInput)),
        h('nav', { class: 'chat-list', id: 'chat-list' }),
        h('div', { class: 'me-chip' }, h('span', { class: 'avatar', style: { background: faded(u.color) || 'var(--accent)' } }, initials(u.displayName)),
          h('span', { style: { flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' } }, u.displayName),
          h('span', { class: 'live-dot ' + liveState, id: 'live-dot', title: LIVE_TITLES[liveState], role: 'status', 'aria-label': LIVE_TITLES[liveState] }),
          u.isAdmin ? h('span', { class: 'pill gold' }, 'admin') : null),
        h('nav', { class: 'side-nav' }, navLink('#/models', 'models', 'Models'), navLink('#/assistants', 'bot', 'Assistants'), navLink('#/tools', 'tool', 'Tools'), navLink('#/settings', 'gear', 'Settings'), navLink('#/account', 'user', 'Account'))),
      h('div', { class: 'scrim', onclick: closeNav }),
      h('main', { class: 'main', id: 'main' }));
    $('#app').replaceChildren(shell);
    renderChatList();
    listen.attach();
  }
  const openNav = () => $('#shell')?.classList.add('nav-open');
  const closeNav = () => $('#shell')?.classList.remove('nav-open');

  async function renderChatList() {
    const box = $('#chat-list');
    if (!box) return;
    let chats = state.chats;
    const activeId = state.chat && state.chat.id;
    let hits = null;
    if (state.search.trim()) {
      try { hits = await api('GET', '/api/search?q=' + encodeURIComponent(state.search)); } catch (_) { hits = []; }
    }
    const fresh = (c) => c.unread && c.access === 3 && c.id !== activeId; // a scheduled task's answer nobody has read
    const item = (c, snippet) => h('a', { class: 'chat-item' + (c.id === activeId ? ' active' : '') + (fresh(c) ? ' unread' : ''), href: '#/c/' + c.id, onclick: closeNav },
      c.pinned ? icon('pin') : c.taskId && c.access === 3 ? icon('clock') : null,
      h('span', { class: 't' }, c.title, snippet ? h('div', { class: 'hint', style: { whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' } }, snippet) : null),
      replies.has(c.id) || adopted.has(c.id) ? h('span', { class: 'dots', role: 'img', title: tr('A reply is being written'), 'aria-label': tr('A reply is being written') }, h('i'), h('i'), h('i')) : null,
      c.access < 3 ? h('span', { class: 'who', style: { background: 'var(--lilac)' }, title: tr('Shared by {0}', c.ownerName) }, initials(c.ownerName)) : null);
    const kids = [];
    if (hits) {
      kids.push(h('h4', { class: 'h4-row' },
        h('span', {}, hits.length ? 'Search results' : 'Nothing found'),
        hits.length ? h('button', {
          class: 'btn ghost icon tiny',
          type: 'button',
          title: tr('Export matching chats as Markdown (plain text)'),
          'aria-label': tr('Export matching chats as Markdown'),
          onclick: () => saveLink('/api/chats/export?q=' + encodeURIComponent(state.search.trim())),
        }, icon('down')) : null));
      hits.forEach((x) => kids.push(item({ id: x.chatId, title: x.title, access: 3 }, x.snippet)));
    } else {
      const projectIds = new Set(state.projects.map((p) => p.id));
      const activeProject = (location.hash || '').startsWith('#/p/') ? location.hash.slice(4) : state.chat?.projectId || '';
      if (state.projects.length) {
        kids.push(h('h4', { class: 'h4-row' }, h('span', {}, 'Projects'), h('button', { class: 'btn ghost icon tiny', 'aria-label': 'New project', title: 'New project', onclick: (e) => { e.preventDefault(); projectDialog(); } }, icon('plus'))));
        state.projects.forEach((p) => kids.push(h('a', { class: 'chat-item project-item' + (p.id === activeProject ? ' active' : ''), href: '#/p/' + p.id, onclick: closeNav },
          h('span', { class: 'folder', style: { color: faded(p.color) || 'var(--accent)' } }, icon('folder')), h('span', { class: 't' }, p.name), p.chats ? h('small', { class: 'count' }, p.chats) : null)));
      } else {
        kids.push(h('a', { class: 'chat-item project-item new-project', href: '#', onclick: (e) => { e.preventDefault(); closeNav(); projectDialog(); } }, h('span', { class: 'folder' }, icon('folder')), h('span', {}, 'New project')));
      }
      if (!state.status.mobile) {
        const n = chats.filter(fresh).length;
        kids.push(h('a', { class: 'chat-item project-item tasks-item' + ((location.hash || '').startsWith('#/tasks') ? ' active' : ''), href: '#/tasks', onclick: closeNav },
          h('span', { class: 'folder' }, icon('clock')), h('span', { class: 'grow' }, 'Scheduled tasks'), n ? h('small', { class: 'count new', title: tr('{0} new', n) }, n) : null));
      }
      const cardsDue = study.due();
      kids.push(h('a', { class: 'chat-item project-item tasks-item' + ((location.hash || '').startsWith('#/study') ? ' active' : ''), href: '#/study', onclick: closeNav },
        h('span', { class: 'folder' }, icon('cards')), h('span', { class: 'grow' }, 'Flashcards'), cardsDue ? h('small', { class: 'count new', title: tr('{0} to go over', cardsDue) }, cardsDue) : null));
      if (listen.here()) {
        kids.push(h('a', { class: 'chat-item project-item tasks-item' + ((location.hash || '').startsWith('#/listen') ? ' active' : ''), href: '#/listen', onclick: closeNav },
          h('span', { class: 'folder' }, icon('headphones')), h('span', { class: 'grow' }, 'Listen')));
      }
      kids.push(h('a', { class: 'chat-item project-item tasks-item' + ((location.hash || '').startsWith('#/roundtable') ? ' active' : ''), href: '#/roundtable', onclick: closeNav },
        h('span', { class: 'folder' }, icon('roundtable')), h('span', { class: 'grow' }, 'Roundtable'),
        state.cloud?.privateMode ? h('small', { class: 'count', title: tr('Private mode is on') }, '🔒') : null));
      const mine = chats.filter((c) => c.access === 3 && !(c.projectId && projectIds.has(c.projectId)));
      const shared = chats.filter((c) => c.access < 3);
      const now = Date.now() / 1000;
      const groups = [['Pinned', (c) => c.pinned], ['Today', (c) => now - c.updatedAt < 86400], ['This week', (c) => now - c.updatedAt < 7 * 86400], ['Earlier', () => true]];
      const used = new Set();
      for (const [label, test] of groups) {
        const list = mine.filter((c) => !used.has(c.id) && test(c));
        list.forEach((c) => used.add(c.id));
        if (list.length) kids.push(h('h4', {}, label), ...list.map((c) => item(c)));
      }
      if (shared.length) kids.push(h('h4', {}, 'Shared with me'), ...shared.map((c) => item(c)));
      if (!chats.length) kids.push(h('p', { class: 'hint', style: { padding: '1rem .6rem' } }, 'Your chats will show up here. Only you can see them unless you share.'));
    }
    box.replaceChildren(...kids);
  }

  function topbar(title, ...right) {
    return h('header', { class: 'topbar' },
      h('button', { class: 'btn ghost icon menu-btn', 'aria-label': 'Open menu', onclick: openNav }, icon('menu')),
      h('div', { class: 'title' }, title), ...right,
      // On a phone the menu, with its own ?, is out of sight.
      h('button', { class: 'btn ghost icon help-top', type: 'button', 'aria-label': 'Help', title: 'Help', onclick: () => openHelp() }, icon('help')));
  }

  // ---------- router ----------
  function route() {
    clearTimers();
    const hash = location.hash || '#/';
    study.stop();
    state.picture = null;
    if (state.chat?.temporary && hash !== '#/c/' + state.chat.id) leaveTemporary(state.chat);
    document.querySelectorAll('[data-nav]').forEach((a) => a.classList.toggle('active', hash.startsWith(a.dataset.nav)));
    if (hash.startsWith('#/c/')) return showChat(hash.slice(4));
    if (hash.startsWith('#/p/')) return showProject(hash.slice(4));
    state.chat = null;
    renderChatList();
    if (hash.startsWith('#/models')) return showModels();
    if (hash.startsWith('#/assistants/knowledge')) return showKnowledge(decodeURIComponent(hash.split('/')[3] || ''));
    if (hash.startsWith('#/assistants/memory')) return showMemory();
    if (hash.startsWith('#/assistants')) return showAssistants();
    if (hash.startsWith('#/tools')) return showTools();
    if (hash.startsWith('#/tasks')) return showTasks();
    if (hash.startsWith('#/study')) return safe(study.show)(hash);
    if (hash.startsWith('#/listen')) return listen.show();
    if (hash.startsWith('#/roundtable')) return safe(roundtable.show)(hash);
    if (hash.startsWith('#/settings')) return showSettings();
    if (hash === '#/account/api') return showAPIDocs();
    if (hash.startsWith('#/account')) return showAccount();
    if (hash.startsWith('#/help')) { history.replaceState(null, '', '#/'); showHome(); openHelp(hash.slice(7)); return; }
    changeCards();
    return showHome();
  }
  window.addEventListener('hashchange', () => { if (state.user) route(); });
  // Keyboard shortcuts, like LM Studio and ChatGPT: Ctrl+Shift+O new chat, Ctrl+K search chats,
  // Esc stops a reply that's being written, Ctrl+Shift+C copies the last answer.
  document.addEventListener('keydown', (e) => {
    // F1 opens Help, the Windows way, over whatever is on screen and before signing in too; F1 again
    // closes it. Always taken from the browser, so it never opens a web page instead.
    if (e.key === 'F1') {
      e.preventDefault();
      if (e.repeat) return;
      const open = $('dialog.help[open]');
      if (open) open.close(); else openHelp();
      return;
    }
    if (!state.user || document.querySelector('dialog[open]')) return;
    const mod = e.ctrlKey || e.metaKey;
    const k = e.key.toLowerCase();
    if (mod && e.shiftKey && k === 'o') { e.preventDefault(); state.pendingAssistant = ''; location.hash = '#/'; if (location.hash === '#/') route(); }
    else if (mod && !e.shiftKey && k === 'k') { e.preventDefault(); openNav(); const q = $('.sidebar .search input'); if (q) { q.focus(); q.select(); } }
    else if (e.key === 'Escape' && replyBusy()) { e.preventDefault(); stopReply(); }
    else if (mod && e.shiftKey && k === 'c' && state.chat) {
      const last = state.messages.filter((m) => m.role === 'assistant').pop();
      if (last) { e.preventDefault(); copyText(last.content); }
    }
  });

  // ---------- chat ----------
  // The model menu at the top of a chat: a button with the chosen model's name that opens a list of
  // the downloaded models, what each is good at, what it needs, and a button that loads it.
  // It shows currentModelId(), the same as the line above the message box, so the two always agree.
  function cloudModels() {
    if (!state.cloud || state.cloud.privateMode) return [];
    return (state.cloud.providers || []).filter((p) => p.ready).map((p) => ({
      id: 'cloud:' + p.id + ':' + p.model,
      name: p.name + ' · ' + (p.modelName || p.model),
      cloud: true,
      provider: p.id,
      loaded: true,
      about: tr('Cloud API ({0}) · billed by {0}', p.name),
    }));
  }
  function findModel(id) {
    return state.models.find((x) => x.id === id) || cloudModels().find((x) => x.id === id) || null;
  }

  function modelPicker(onChange) {
    const b = h('button', { class: 'model-picker', type: 'button', 'aria-haspopup': 'dialog', translate: 'no',
      onclick: () => { if (state.models.length || cloudModels().length) openModelMenu(b, onChange); else location.hash = '#/models/free'; } });
    b._draw = () => {
      const m = findModel(currentModelId());
      const name = m ? m.name : tr('No models yet');
      b.replaceChildren(m ? h('span', { class: 'dot ' + dotOf(m) }) : '', h('span', { class: 'name' }, name));
      b.setAttribute('aria-label', tr('Model: {0}', name));
    };
    b._draw();
    return b;
  }
  // A box for choosing a model in a form. any is what choosing none is called.
  function modelSelect(value, any) {
    const sel = h('select', { class: 'input' }, h('option', { value: '' }, any), chatModels().map((m) => h('option', { value: m.id, translate: 'no' }, m.name)));
    if (value && !chatModels().some((m) => m.id === value)) sel.append(h('option', { value }, tr('A model that isn’t installed anymore')));
    sel.value = value || '';
    return sel;
  }
  const dotOf = (m) => (m.loaded ? 'on' : m.loading ? 'warn' : '');
  // Everything that shows the chosen model or how loading is going.
  function drawModelState() {
    document.querySelectorAll('.model-bar').forEach(drawModelBar);
    document.querySelectorAll('.model-picker').forEach((b) => b._draw());
    document.querySelectorAll('.model-menu').forEach((d) => d._draw());
  }

  // What a model is good at, as short labels.
  function modelTraits(m) {
    const has = new Set(m.tags || []), out = [];
    if (m.vision) out.push('vision');
    if (m.tools || has.has('tools')) out.push('tools');
    if (m.thinking) out.push('thinks');
    ['reasoning', 'coding', 'writing', 'math', 'fast', 'open-data', 'uncensored'].forEach((t) => { if (has.has(t)) out.push(t); });
    return out;
  }
  // A sentence for models that aren't from the free models list, going by their size.
  function aboutBySize(m) {
    if (m.experts > 1) return 'Only part of it works on each word, so it’s quick for its size.';
    if (!m.params) return '';
    if (m.params < 5e9) return 'Small and quick. Best for short, simple questions.';
    if (m.params < 16e9) return 'Medium-sized: a good balance of speed and quality.';
    return 'Large: more capable, but slower than smaller models.';
  }
  function openModelMenu(button, onChange) {
    const TRAIT = { ...TAG_LABEL, tools: 'uses tools', thinks: 'thinks' };
    const list = h('div', { class: 'model-options' });
    const choose = (m) => { d.close(); onChange(m.id); };
    let rows = [];
    const row = (m) => {
      const dot = h('span'), act = h('div', { class: 'act' });
      const facts = m.cloud ? [] : [m.needBytes ? tr('Needs about {0} GB of memory', Math.max(1, Math.round(m.needBytes / 1073741824))) : '', tr('{0} on disk', fmtBytes(m.size)),
        m.sizeLabel || (m.params ? fmtParams(m.params) : ''), m.context ? tr('conversations up to {0} tokens', m.context.toLocaleString(KPI18N.locale)) : ''];
      const pick = h('button', { class: 'pick', type: 'button', onclick: () => choose(m) },
        h('span', { class: 'head' }, dot, h('b', { translate: 'no' }, m.name), m.cloud ? h('span', { class: 'pill small' }, 'Cloud') : null),
        h('span', { class: 'about' }, m.about || aboutBySize(m)),
        m.cloud ? null : h('span', { class: 'tags' }, modelTraits(m).map((t) => h('span', { class: 'pill ' + (t === 'thinks' ? 'brick' : TAG_STYLE[t] || '') }, TRAIT[t] || t))),
        facts.length ? h('span', { class: 'needs' }, facts.filter(Boolean).join(' · ')) : null,
        m.cloud ? null : h('span', { class: 'tags' }, fitPill(m.size)));
      const el = h('div', { class: 'model-option' }, pick, act);
      let sig = '';
      const draw = () => {
        const now = findModel(m.id) || m;
        const chosen = m.id === currentModelId();
        el.classList.toggle('on', chosen);
        pick.setAttribute('aria-pressed', String(chosen));
        dot.className = 'dot ' + dotOf(now);
        if (m.cloud) { act.replaceChildren(h('span', { class: 'pill' }, 'Cloud API')); return; }
        // Drawn again only when it changes, so a button isn't swapped while it's being pressed.
        const s = JSON.stringify([now.loaded, now.loading, replyBusy()]);
        if (s === sig) return;
        sig = s;
        act.replaceChildren(state.user.isAdmin ? h('button', { class: 'btn small', 'aria-label': tr('Settings for {0}', m.name), onclick: () => { d.close(); modelSettings(m); } }, icon('gear'), tr('Settings')) : '', ...(now.loading ? [h('span', { class: 'pill river' }, loadingText(now.loading)),
          state.user.isAdmin ? h('button', { class: 'btn small', onclick: safe(async (e) => { e.target.disabled = true; await api('POST', '/api/models/' + m.id + '/unload'); await pollModels(true); }) }, tr('Stop')) : '']
          : now.loaded ? [h('span', { class: 'pill' }, icon('check'), tr('Loaded'))]
            : [h('button', { class: 'btn small primary', disabled: replyBusy(), title: replyBusy() ? tr('Wait for the reply to finish first') : '', onclick: safe(async () => { d.close(); if (await okToLoad(m)) { onChange(m.id); loadModel(m, true); } }) }, icon('play'), tr('Load this LLM'))]));
      };
      return { el, draw };
    };
    const d = dialog(h('div', { class: 'row' }, h('h2', { style: { flex: 1, margin: 0 } }, 'Choose a model'),
      h('button', { class: 'btn ghost icon', 'aria-label': 'Close', onclick: () => d.close() }, icon('x'))),
    list,
    h('div', { class: 'row', style: { gap: '1rem', flexWrap: 'wrap' } },
      state.user.isAdmin ? h('a', { href: '#/models', onclick: () => d.close() }, 'All installed models and their settings') : null,
      h('a', { href: '#/settings/cloud-providers', onclick: () => d.close() }, 'Cloud providers & privacy')),
    h('p', { class: 'hint' }, 'Memory is an estimate for the model and a conversation of about 8,000 tokens; longer ones need more. A model is fastest when all of it fits on the graphics card.'));
    d.classList.add('model-menu');
    let ids = '';
    const build = () => {
      const localRows = chatModels().map(row);
      const cloudRows = cloudModels().map(row);
      rows = [...localRows, ...cloudRows];
      const nodes = [];
      if (localRows.length) nodes.push(...localRows.map((r) => r.el));
      if (cloudRows.length) {
        nodes.push(h('div', { class: 'model-group-label' }, 'Cloud providers (your API keys)'));
        nodes.push(...cloudRows.map((r) => r.el));
      } else if (state.cloud?.privateMode && (state.cloud.providers || []).some((p) => p.ready)) {
        nodes.push(h('p', { class: 'hint', style: { margin: '.5rem .25rem 0' } }, '🔒 Private mode is on — cloud providers are hidden.'));
      }
      list.replaceChildren(...nodes);
    };
    d._draw = () => {
      const now = [...chatModels(), ...cloudModels()].map((m) => m.id + m.name).join('\n') + '|' + (state.cloud?.privateMode ? '1' : '0');
      if (now !== ids) { ids = now; build(); }
      rows.forEach((r) => r.draw());
    };
    d._draw();
    whenCardsKnown(() => { if (d.isConnected) { build(); d._draw(); } });
    // Under the button on a computer; the styles make it a sheet at the bottom on a phone.
    const at = button.getBoundingClientRect();
    d.style.setProperty('--top', Math.round(at.bottom + 6) + 'px');
    d.style.setProperty('--right', Math.max(8, Math.round(document.documentElement.clientWidth - at.right)) + 'px');
    const on = list.querySelector('.model-option.on');
    if (on) { on.querySelector('.pick').focus({ preventScroll: true }); list.scrollTop = on.offsetTop - list.offsetTop - 8; }
  }

  // Embedding models (for knowledge bases) can't chat, so they're left out of model pickers.
  const settingsOf = (m) => { try { return JSON.parse((m && m.settings) || '{}'); } catch (_) { return {}; } };
  const isEmbedding = (m) => !!settingsOf(m).embedding;
  const chatModels = () => { const l = state.models.filter((m) => !isEmbedding(m)); return l.length ? l : state.models; };
  // Which model the message box would use right now.
  const currentModelId = () => {
    const have = (id) => id && !!findModel(id);
    if (state.chat) { if (have(state.chat.model)) return state.chat.model; } else if (have(newChatModelId())) return newChatModelId();
    return have(state.defaultModel) ? state.defaultModel : (chatModels()[0] || cloudModels()[0] || {}).id || '';
  };
  // What a new chat starts with: the model picked for it, or else its project's.
  const newChatModelId = () => state.pendingModel || (state.projects.find((p) => p.id === state.pendingProject) || {}).model || '';
  // Changes the open chat's model. It shows straight away and is saved after; saves go one at a
  // time, and a message waits for them, so the last model picked is the one that answers.
  let modelSaved = Promise.resolve();
  function setChatModel(id, model) {
    const c = state.chat;
    if (!c || c.id !== id || c.model === model) return modelSaved;
    const before = c.model;
    const still = () => state.chat && state.chat.id === id && state.chat.model === model;
    c.model = model;
    drawModelState();
    const save = modelSaved.then(async () => {
      try {
        const saved = await api('PATCH', '/api/chats/' + id, { model });
        if (still()) state.chat = saved;
      } catch (e) {
        if (still()) { state.chat.model = before; drawModelState(); }
        toast(e.message, 'err');
      }
    });
    modelSaved = save;
    return save;
  }

  // The line above the message box: a reminder when no model is loaded (nothing can answer until
  // one is), how a load is going, and a way to unload the model so none is loaded.
  function modelBar() {
    const el = h('div', { class: 'model-bar', 'aria-live': 'polite' });
    drawModelBar(el);
    return el;
  }
  function drawModelBar(el) {
    if (!state.models.length || !(state.engine && state.engine.installed) || replyBusy()) { el.replaceChildren(); return; }
    // Embedding models load beside the chat model when a knowledge base needs one: not shown here.
    const want = state.models.find((m) => m.id === currentModelId()) || chatModels()[0];
    const loading = want.loading ? want : chatModels().find((m) => m.loading);
    const loaded = chatModels().filter((m) => m.loaded);
    const load = () => h('button', { class: 'btn small primary', onclick: safe(async () => { if (await okToLoad(want)) loadModel(want, false); }) }, icon('play'), tr('Load {0}', want.name));
    const unload = (m) => h('button', { class: 'btn small', onclick: safe(async (e) => {
      e.target.disabled = true;
      await api('POST', '/api/models/' + m.id + '/unload');
      await pollModels(true);
    }) }, m.loading ? tr('Stop') : tr('Unload'));
    if (loading) {
      el.replaceChildren(h('div', { class: 'callout blue model-note' }, h('span', { class: 'spinner', 'aria-hidden': 'true' }),
        h('span', { class: 'grow' }, loadingText(loading.loading)), state.user.isAdmin ? unload(loading) : null));
    } else if (!loaded.length) {
      el.replaceChildren(h('div', { class: 'callout model-note' },
        h('span', { class: 'grow' }, h('b', {}, tr('No model is loaded.') + ' '), tr('A model must be loaded before CoffeeTalk can answer, talk or use tools. Sending a message loads the chosen one, or load it now.')),
        load()));
    } else if (!want.loaded) {
      // Another model is loaded than the one picked in the menu.
      el.replaceChildren(h('div', { class: 'callout model-note' },
        h('span', { class: 'grow' }, tr('{0} is loaded, but this chat uses {1}. Sending a message switches to it, or load it now.', loaded.map((m) => m.name).join(', '), want.name)),
        load(), state.user.isAdmin ? loaded.map(unload) : null));
    } else {
      el.replaceChildren(h('div', { class: 'model-loaded' }, h('span', { class: 'dot on' }),
        h('span', { class: 'grow' }, tr('{0} is loaded', loaded.map((m) => m.name).join(', '))), fullness(want),
        state.user.isAdmin ? loaded.map(unload) : null));
    }
  }
  // How full the open chat is: what its newest reply used of the model's memory for the
  // conversation. Other models count words differently, so it waits for a reply by this one.
  function chatFullness(model) {
    const last = state.chat && state.messages.filter((m) => m.role === 'assistant' && m.ctxUsed).pop();
    const size = last && last.model === model.id ? model.ctxSize || last.ctxSize : 0;
    return size ? { used: last.ctxUsed, size, percent: Math.min(100, Math.round(last.ctxUsed / size * 100)) } : null;
  }
  function fullness(model) {
    const f = chatFullness(model);
    if (!f) return null;
    return h('button', { class: 'chat-full' + (f.percent >= 90 ? ' high' : f.percent >= 75 ? ' some' : ''), title: tr('How full this chat is'), onclick: () => fullnessDialog(model) },
      h('span', { class: 'progress', 'aria-hidden': 'true' }, h('i', { style: { width: f.percent + '%' } })), tr('Chat {0}% full', f.percent));
  }
  function fullnessDialog(model) {
    const f = chatFullness(model);
    const n = (v) => v.toLocaleString(KPI18N.locale);
    const go = (fn) => () => { d.close(); fn(); };
    const d = dialog(h('h2', {}, 'How full this chat is'),
      f ? h('div', { class: 'progress' }, h('i', { style: { width: f.percent + '%' } })) : null,
      f ? h('p', {}, h('b', {}, tr('{0}% full', f.percent)), ' · ', tr('{0} of {1} tokens', n(f.used), n(f.size))) : null,
      h('p', {}, 'The model reads the whole chat again for every reply: your messages, its answers, attached documents and what its tools found. A token is a short word or a piece of a longer one.'),
      h('p', {}, 'When it’s full, replies stop part-way or can’t start. To make room, start a new chat, or give the model more memory for conversations in its settings.'),
      h('div', { class: 'row end' },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Close'),
        state.user.isAdmin ? h('button', { class: 'btn', onclick: go(() => modelSettings(model)) }, 'Model settings') : null,
        h('button', { class: 'btn primary', onclick: go(() => { location.hash = '#/'; }) }, 'New chat')));
  }
  // Under a reply that ends part-way: why, and a button to go on with it (only on the newest one).
  function cutNote(m) {
    if (!m.cut) return null;
    const model = state.models.find((x) => x.id === m.model);
    return h('div', { class: 'cut-note' },
      h('span', { class: 'grow' }, m.cut === 'full' ? 'Cut off: this chat has filled the model’s memory.' : 'Cut off: it reached the longest reply that’s set for this chat or model.'),
      state.chat && state.chat.access >= 2 ? [
        m.cut === 'full' && model ? h('button', { class: 'btn small', onclick: () => fullnessDialog(model) }, 'Make room') : null,
        h('button', { class: 'btn small primary', onclick: () => continueReply(m) }, icon('play'), 'Continue')] : null);
  }
  async function continueReply(m) {
    const id = state.chat?.id;
    if (replyBusy() || !(await okToSend()) || replyBusy() || state.chat?.id !== id) return;
    sendMessage('', [], true, { continueOf: m });
  }
  // A reply that's being continued is written again from its first word: take the old one away.
  function dropMessage(id) {
    if (!state.messages.some((m) => m.id === id)) return;
    state.messages = state.messages.filter((m) => m.id !== id);
    $('#msgs')?.querySelector('.msg[data-id="' + id + '"]')?.remove();
  }
  // Before a model loads: asks what to do when there isn't enough free memory for it, because then
  // loading can take many minutes and slows the whole computer down. True when it may load. Never
  // in the way: if the computer can't say in a few seconds, it loads as usual.
  let checkingFit = false;
  const fitQuiet = () => { try { return JSON.parse(localStorage.getItem('kp_fitQuiet')) || []; } catch (_) { return []; } };
  async function okToLoad(m) {
    if (checkingFit) return false; // pressed twice: the first one is still asking
    m = state.models.find((x) => x.id === m.id) || m;
    if (m.loaded || m.loading || fitQuiet().includes(m.id)) return true;
    checkingFit = true;
    try {
      for (;;) {
        const fit = await Promise.race([api('GET', '/api/models/' + m.id + '/fit').catch(() => null), new Promise((r) => setTimeout(r, 3000))]);
        if (!fit || fit.fits) return true;
        const answer = await fitDialog(m, fit);
        if (answer !== 'again') return answer === 'load';
      }
    } finally { checkingFit = false; }
  }
  // The same for sending a message, which loads the chosen model.
  const okToSend = async () => { const m = state.models.find((x) => x.id === currentModelId()); return !m || okToLoad(m); };
  function fitDialog(m, fit) {
    return new Promise((resolve) => {
      let answer = '';
      const quiet = h('input', { type: 'checkbox' });
      const end = (a) => () => { answer = a; d.close(); };
      const need = fmtBytes(fit.need), longTalk = !fit.tooBig && settingsOf(m).ctx > 8192;
      const d = dialog(h('h2', {}, tr(fit.tooBig ? '{0} is too big for this computer' : 'Not enough free memory for {0}', m.name)),
        h('p', {}, fit.card ? tr('It needs about {0} of the computer’s memory, besides {1} on the graphics card.', need, fmtBytes(fit.card)) : tr('It needs about {0} of the computer’s memory.', need), ' ',
          fit.tooBig ? tr('The computer has {0} in all.', fmtBytes(fit.total)) : tr('Only {0} is free right now.', fmtBytes(fit.free))),
        h('p', {}, fit.tooBig ? 'It may not load at all, or be very slow. A smaller model will work much better.'
          : 'Loading it anyway can take many minutes and slow everything else down. Close programs you aren’t using on the computer running CoffeeTalk, then check again, or choose a smaller model.'),
        longTalk ? h('p', {}, 'A smaller “Memory for conversation” in its settings helps too.') : null,
        h('label', { class: 'row', style: { gap: '.5rem', margin: '0 0 1rem' } }, quiet, h('span', {}, 'Don’t warn me about this model again')),
        h('div', { class: 'row end', style: { flexWrap: 'wrap' } },
          h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
          fit.tooBig ? null : h('button', { class: 'btn', onclick: end('again') }, 'Check again'),
          h('button', { class: 'btn primary', onclick: end('load') }, 'Load anyway')));
      d.addEventListener('close', () => {
        if (answer === 'load' && quiet.checked) localStorage.setItem('kp_fitQuiet', JSON.stringify([...new Set([...fitQuiet(), m.id])]));
        resolve(answer);
      });
    });
  }
  // Loads a model. The computer goes on loading it when this page goes away meanwhile (the phone
  // app in the background, a dropped connection, a proxy giving up on a long wait), so when the
  // answer doesn't come back, follow the load in the model list and say when it's ready.
  async function loadModel(m, sayReady) {
    // Shown as loading from the moment it's asked for; the computer says so itself a moment later.
    justAsked = { id: m.id, name: m.name, until: Date.now() + 5000 };
    showAsked();
    modelsShown();
    setTimeout(() => pollModels(true).catch(() => {}), 300);
    try {
      try { await api('POST', '/api/models/' + m.id + '/load'); } finally { if (justAsked && justAsked.id === m.id) justAsked = null; }
      if (sayReady) toast(tr('{0} is ready', m.name), 'good');
    } catch (err) {
      await refreshModels().catch(() => {});
      const now = state.models.find((x) => x.id === m.id);
      if (now && now.loaded) { if (sayReady) toast(tr('{0} is ready', m.name), 'good'); }
      else if (now && now.loading) { followLoad(m, sayReady); return; }
      else if (!/stopped/i.test(err.message)) toast(err.message, 'err');
    }
    pollModels(true).catch(() => {});
  }
  let justAsked = null;
  function showAsked() {
    const m = justAsked && Date.now() < justAsked.until && state.models.find((x) => x.id === justAsked.id);
    if (m && !m.loaded && !m.loading) m.loading = { modelId: m.id, name: justAsked.name, freeing: false, percent: -1, seconds: 0 };
  }
  async function followLoad(m, sayReady) {
    for (;;) {
      await new Promise((r) => setTimeout(r, 2000));
      if (!state.user) return;
      await pollModels(true).catch(() => {});
      const now = state.models.find((x) => x.id === m.id);
      if (now && now.loading) continue;
      if (now && now.loaded && sayReady) toast(tr('{0} is ready', m.name), 'good');
      return;
    }
  }
  function loadingText(l) {
    if (!l) return '';
    if (l.picture) return tr('Waiting for a picture to be finished…');
    if (l.waiting) return tr('Waiting for another reply to be finished…');
    if (l.freeing) return tr('Closing the last model to make room for {0}…', l.name);
    return tr('Loading {0}…', l.name) + (l.percent >= 0 ? ' ' + l.percent + '%' : l.seconds >= 5 ? ' ' + l.seconds + ' s' : '');
  }
  // Keeps the loaded/loading state fresh while something shows it. The computer says when a model
  // starts loading, is ready or is unloaded (see onSync); this asks how far a load has got every 2
  // seconds, and otherwise every 10 in case the live connection is down. While the page is hidden
  // (minimized, say) a load is still followed, so its progress doesn't look stuck; anything else
  // waits until it's back.
  let modelPolling = false, modelPollTick = 0, modelsSig = '';
  async function pollModels(force) {
    const mine = document.getElementById('my-models');
    const loading = state.models.some((m) => m.loading);
    if (!force && ((!document.querySelector('.model-bar') && !mine) || (document.hidden && !loading))) return;
    if (!force && !loading && (modelPollTick++ % 5)) return;
    if (!force && (modelPolling || offlineNote || checking)) return;
    const controller = force ? null : new AbortController();
    if (controller) modelPolling = true;
    const timeout = controller && setTimeout(() => controller.abort(), 15000);
    try {
      await refreshModels(controller?.signal);
      if (!controller?.signal.aborted) modelsShown();
    } finally {
      if (controller) {
        clearTimeout(timeout);
        modelPolling = false;
      }
    }
  }
  function modelsShown() {
    drawModelState();
    const sig = JSON.stringify(state.models.map((m) => [m.id, m.loaded, m.loading && m.loading.percent, m.loading && m.loading.freeing, m.loading && m.loading.waiting]));
    if (sig === modelsSig) return;
    modelsSig = sig;
    const mine = document.getElementById('my-models');
    if (mine && mine._draw) mine._draw();
  }
  setInterval(() => { if (state.user) pollModels(false).catch(() => {}); }, 2000);

  // ---------- opening cards ----------
  // Ideas on the New chat page. cards.js has the ones that come with CoffeeTalk and picks which to
  // show; what a person changed is kept with their account, and which ones are on screen in the browser.
  const cardSettings = () => KPCards.settings(state.cards);
  const cardsKey = () => 'kp_cards_' + state.user.id;
  function cardsShown() {
    try { return JSON.parse(localStorage.getItem(cardsKey())) || {}; } catch (_) { return {}; }
  }
  // The cards for the page: the ones already picked, or others when fresh.
  function pickCards(fresh) {
    const was = cardsShown();
    const cards = KPCards.deal(cardSettings(), fresh ? { avoid: was.ids || [] } : { keep: was.ids || [] });
    localStorage.setItem(cardsKey(), JSON.stringify({ day: fresh ? new Date().toDateString() : was.day, ids: cards.map((c) => c.id) }));
    return cards;
  }
  // Picks others if it's time to. opened says CoffeeTalk was just opened, rather than a new chat.
  function changeCards(opened) {
    const was = cardsShown(), { change } = cardSettings();
    if (!was.ids?.length || change === 'chat' || (change === 'open' && opened) || (change === 'day' && was.day !== new Date().toDateString())) pickCards(true);
    drawCards();
  }
  // The Windows app says when its window is opened again from the tray, where the page stays loaded.
  window.kaffepratOpened = () => { if (state.user) changeCards(true); };
  async function refreshCards() { state.cards = await api('GET', '/api/me/cards'); drawCards(); }

  function drawCards(fresh) {
    const box = $('#opening-cards');
    if (!box) return;
    const cards = pickCards(fresh);
    if (!cardSettings().count) { box.replaceChildren(); return; }
    box.replaceChildren(h('div', { class: 'chips' }, cards.map((c) => h('button', { class: 'chip', style: { '--c': 'var(--' + cardColor(c) + ')' }, translate: c.mine ? 'no' : null, onclick: safe(() => useCard(c)) },
      c.title ? h('b', {}, c.title) : null, h('span', {}, c.text)))),
    h('div', { class: 'chips-tools' },
      h('button', { class: 'btn ghost small', onclick: () => drawCards(true) }, icon('refresh'), 'Other cards'),
      h('button', { class: 'btn ghost small', onclick: () => cardsDialog() }, icon('edit'), 'Customize')));
  }
  const cardColor = (c) => (KPCards.COLORS.some(([id]) => id === c.color) ? c.color : 'accent');
  async function useCard(c) {
    const text = c.mine ? c.text : tr(c.text);
    if (cardSettings().tap === 'send') { if (await okToSend()) startChat(text, []); return; }
    const ta = $('.composer textarea');
    ta.value = (ta.value.trim() ? ta.value.replace(/\s*$/, '\n') : '') + text;
    ta.dispatchEvent(new Event('input'));
    ta.focus();
  }

  // Every change is saved as it's made, one after the other.
  let savingCards = Promise.resolve();
  function saveCards(s) {
    state.cards = s;
    drawCards();
    savingCards = savingCards.then(() => api('PUT', '/api/me/cards', s)).catch(async (e) => {
      toast(e.message, 'err');
      await refreshCards().catch(() => {});
      $('.cards-dlg')?._draw();
    });
  }
  function cardsDialog() {
    if (state.cards?.locked) { toast('Your cards are locked: sign in with your password once so CoffeeTalk can open them.', 'err'); return; }
    const body = h('div', { class: 'cards-dlg' });
    const open = new Set();
    const change = (more) => { saveCards({ ...cardSettings(), ...more }); draw(); };
    const choice = (key, options) => {
      const sel = h('select', { class: 'input', 'data-k': key }, options.map(([v, name]) => h('option', { value: v }, name)));
      sel.value = String(cardSettings()[key]);
      sel.addEventListener('change', () => change({ [key]: key === 'count' ? Number(sel.value) : sel.value }));
      return sel;
    };
    // Turns cards on or off. One that's off can't be always shown.
    const turn = (cards, on) => {
      const s = cardSettings();
      const ids = new Set(cards.map((c) => c.id));
      const ideas = cards.filter((c) => c.topic !== 'own').map((c) => c.id);
      change({ own: s.own.map((c) => (ids.has(c.id) ? { ...c, off: !on } : c)), off: [...s.off.filter((id) => !ids.has(id)), ...(on ? [] : ideas)],
        pins: on ? s.pins : s.pins.filter((id) => !ids.has(id)) });
    };
    const pin = (c) => {
      const s = cardSettings();
      if (s.pins.includes(c.id)) { change({ pins: s.pins.filter((id) => id !== c.id) }); return; }
      if (s.pins.length >= 12) { toast('Up to 12 cards can always be shown.', 'err'); return; }
      change({ pins: [...s.pins, c.id], off: s.off.filter((id) => id !== c.id), own: s.own.map((x) => (x.id === c.id ? { ...x, off: false } : x)) });
    };
    const move = (i, by) => {
      const pins = cardSettings().pins.slice();
      [pins[i], pins[i + by]] = [pins[i + by], pins[i]];
      change({ pins });
    };
    const nameOf = (c) => { const t = c.title || c.text.slice(0, 40); return c.mine ? t : tr(t); };
    const row = (c, ...actions) => h('div', { class: 'card-row' + (c.off ? ' off' : ''), style: { '--c': 'var(--' + cardColor(c) + ')' } },
      h('div', { class: 'grow', translate: c.mine ? 'no' : null }, c.title ? h('b', {}, c.title) : null, h('div', { class: 'sub' }, c.text)), h('div', { class: 'card-actions' }, actions));
    const editBtn = (c) => h('button', { class: 'btn ghost icon', 'data-k': 'edit-' + c.id, 'aria-label': tr('Edit {0}', nameOf(c)), title: tr('Edit'), onclick: () => cardEditor(c, change) }, icon('edit'));
    const cardRow = (c, pins) => {
      const on = h('input', { type: 'checkbox', checked: !c.off, 'data-k': 'on-' + c.id, 'aria-label': tr('Show “{0}”', nameOf(c)) });
      on.addEventListener('change', () => turn([c], on.checked));
      const pinned = pins.includes(c.id);
      return row(c, h('button', { class: 'btn ghost icon pin-btn' + (pinned ? ' on' : ''), 'data-k': 'pin-' + c.id, 'aria-pressed': String(pinned), 'aria-label': tr('Always show “{0}”', nameOf(c)), title: tr('Always show this card'), onclick: () => pin(c) }, icon('pin')),
        editBtn(c), h('label', { class: 'switch' }, on));
    };
    const draw = () => {
      const focused = body.contains(document.activeElement) ? document.activeElement.dataset.k : null;
      const s = cardSettings();
      const all = KPCards.all(s), byId = new Map(all.map((c) => [c.id, c]));
      const pins = s.pins.filter((id) => byId.has(id) && !byId.get(id).off);
      const own = all.filter((c) => c.topic === 'own'), ideas = all.filter((c) => c.topic !== 'own');
      body.replaceChildren(...[
        field('Show different cards', choice('change', [['open', 'Every time CoffeeTalk opens'], ['chat', 'For every new chat'], ['day', 'Once a day'], ['never', 'Only when I press Other cards']])),
        field('How many', choice('count', [['0', 'None, hide the cards'], ...Array.from({ length: 12 }, (_, i) => [String(i + 1), String(i + 1)])])),
        field('Pressing a card', choice('tap', [['send', 'Sends it straight away'], ['box', 'Puts it in the message box, so I can change it first']])),
        pins.length ? [h('h3', {}, 'Always shown'), h('p', { class: 'hint' }, 'These come first, in this order. The rest change.'),
          pins.map((id, i) => {
            const c = byId.get(id);
            return row(c, h('button', { class: 'btn ghost icon', disabled: i === 0, 'data-k': 'up-' + id, 'aria-label': tr('Move “{0}” up', nameOf(c)), onclick: () => move(s.pins.indexOf(id), s.pins.indexOf(pins[i - 1]) - s.pins.indexOf(id)) }, '↑'),
              h('button', { class: 'btn ghost icon', disabled: i === pins.length - 1, 'data-k': 'down-' + id, 'aria-label': tr('Move “{0}” down', nameOf(c)), onclick: () => move(s.pins.indexOf(id), s.pins.indexOf(pins[i + 1]) - s.pins.indexOf(id)) }, '↓'),
              h('button', { class: 'btn ghost icon pin-btn on', 'data-k': 'unpin-' + id, 'aria-pressed': 'true', 'aria-label': tr('Always show “{0}”', nameOf(c)), title: tr('Always show this card'), onclick: () => pin(c) }, icon('pin')));
          })] : null,
        h('div', { class: 'row card-head' }, h('h3', {}, 'Your cards'), h('span', { class: 'spacer' }), h('button', { class: 'btn small primary', 'data-k': 'new', onclick: () => cardEditor(null, change) }, icon('plus'), 'New card')),
        own.length ? own.map((c) => cardRow(c, pins)) : h('p', { class: 'hint' }, 'Write a card for something you ask often.'),
        h('div', { class: 'row card-head' }, h('h3', {}, 'Included ideas'), h('span', { class: 'spacer' }),
          h('button', { class: 'btn small', 'data-k': 'all-on', onclick: () => turn(ideas, true) }, 'All on'), h('button', { class: 'btn small', 'data-k': 'all-off', onclick: () => turn(ideas, false) }, 'All off')),
        KPCards.TOPICS.map((t) => {
          const cards = ideas.filter((c) => c.topic === t.id), on = cards.filter((c) => !c.off).length;
          const all = h('input', { type: 'checkbox', checked: on > 0, 'data-k': 'topic-' + t.id, 'aria-label': tr('Show “{0}”', tr(t.title)) });
          all.addEventListener('change', () => turn(cards, all.checked));
          const d = h('details', { class: 'card-topic', open: open.has(t.id) }, h('summary', { 'data-k': 'open-' + t.id }, h('b', {}, t.title), h('small', {}, on + '/' + cards.length), h('span', { class: 'spacer' }), h('label', { class: 'switch' }, all)),
            cards.map((c) => cardRow(c, pins)));
          d.addEventListener('toggle', () => { if (d.open) open.add(t.id); else open.delete(t.id); });
          return d;
        }),
      ].flat(Infinity).filter(Boolean));
      if (focused) body.querySelector('[data-k="' + CSS.escape(focused) + '"]')?.focus();
    };
    body._draw = draw;
    draw();
    const d = dialog(h('h2', {}, 'Opening cards'), body, h('div', { class: 'row', style: { marginTop: '1rem' } },
      h('button', { class: 'btn', onclick: safe(async () => {
        if (!(await confirmDialog('Start over with the usual cards?', 'This deletes the cards you wrote and undoes your changes.', 'Start over', true))) return;
        await savingCards;
        await api('DELETE', '/api/me/cards');
        state.cards = null; drawCards(); draw();
      }) }, 'Start over'),
      h('span', { class: 'spacer' }),
      h('button', { class: 'btn primary', onclick: () => d.close() }, 'Done')));
  }
  // Writes a card, or rewords one. An included idea that ends up as it came goes back to being one.
  function cardEditor(c, change) {
    const own = !c || c.topic === 'own';
    const idea = own ? null : KPCards.TOPICS.flatMap((t) => t.cards).find((x) => x.id === c.id);
    const words = (x) => (c && c.mine ? x : tr(x));
    const title = h('input', { class: 'input', maxlength: 80 });
    title.value = c ? words(c.title) : '';
    const text = h('textarea', { class: 'input', rows: 5, maxlength: 4000, placeholder: 'For example: Summarize this week’s notes as a short list.' });
    text.value = c ? words(c.text) : '';
    let color = c ? cardColor(c) : 'accent';
    const colors = h('div', { class: 'accent-dots' });
    const drawColors = () => colors.replaceChildren(...KPCards.COLORS.map(([id, name]) => h('button', { type: 'button', class: id === color ? 'on' : '', style: { background: 'var(--' + id + ')' }, title: name, 'aria-label': name, 'aria-pressed': String(id === color), onclick: () => { color = id; drawColors(); } })));
    drawColors();
    const without = (list) => list.filter((x) => x.id !== c.id);
    const save = () => {
      const s = cardSettings();
      const next = { id: c ? c.id : 'own-' + Math.random().toString(36).slice(2, 12), title: title.value.trim(), text: text.value.trim(), color };
      if (!next.text) { toast('Write what the card asks.', 'err'); text.focus(); return; }
      if (!c) change({ own: [...s.own, next] });
      else if (own) change({ own: s.own.map((x) => (x.id === c.id ? { ...next, off: c.off } : x)) });
      else {
        const same = next.title === tr(idea.title) && next.text === tr(idea.text) && color === idea.color;
        change({ edited: same ? without(s.edited) : [...without(s.edited), next] });
      }
      d.close();
    };
    const d = dialog(h('h2', {}, c ? 'Edit card' : 'New card'), field('Title (optional)', title), field('What it asks', text), field('Color', colors),
      h('div', { class: 'row' },
        c && own ? h('button', { class: 'btn danger', onclick: () => { const s = cardSettings(); change({ own: without(s.own), pins: s.pins.filter((id) => id !== c.id) }); d.close(); } }, icon('trash'), 'Delete') : null,
        idea && c.mine ? h('button', { class: 'btn', onclick: () => { change({ edited: without(cardSettings().edited) }); d.close(); } }, 'Put back the original') : null,
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: save }, 'Save')));
    (c ? text : title).focus();
  }

  function showHome() {
    state.chat = null;
    state.messages = [];
    if (state.cloud?.incognitoDefault && !state.pendingTemporary) state.pendingTemporary = true;
    const main = $('#main');
    const proj = state.projects.find((p) => p.id === state.pendingProject);
    const pick = modelPicker((v) => { state.pendingModel = v; drawModelState(); });
    const rtBtn = h('a', { class: 'btn small home-rt-btn', href: '#/roundtable', title: tr('Ask several assistants at once or hold a debate') }, icon('roundtable'), 'Roundtable');
    const tempBtn = h('button', { class: 'btn ghost icon temp-btn' + (state.pendingTemporary ? ' on' : ''), 'aria-pressed': String(state.pendingTemporary), 'aria-label': 'Temporary chat', title: 'Temporary chat: not saved, deleted when you leave it',
      onclick: () => { state.pendingTemporary = !state.pendingTemporary; showHome(); } }, icon('ghost'));
    const body = h('div', { class: 'messages' });
    const inner = h('div', { class: 'msgs-inner' });
    body.append(inner);
    const hasCloudReady = !state.cloud?.privateMode && (state.cloud?.providers || []).some((p) => p.ready);
    const firstRun = !state.models.length && !hasCloudReady;
    const asst = state.assistants.find((a) => a.id === state.pendingAssistant);
    const kbNames = state.knowledge.filter((k) => chatKBs().includes(k.id)).map((k) => k.name).join(', ');
    const cloudUsage = state.cloud?.usage;
    let limitBanner = null;
    if (cloudUsage?.refusal) {
      limitBanner = h('div', { class: 'callout danger-callout home-banner', role: 'alert' },
        cloudUsage.refusal, ' ', h('a', { href: '#/settings/cloud-providers' }, 'Check limits'));
    } else if (cloudUsage?.nearLimit) {
      limitBanner = h('div', { class: 'callout home-banner', role: 'status' },
        h('b', {}, 'Close to your monthly cloud limit. '),
        h('a', { href: '#/settings/cloud-providers' }, 'Review usage & limits'));
    }
    inner.append(limitBanner, h('div', { class: 'hero' },
      h('img', { src: 'atomic-pot.svg', alt: '' }),
      h('h1', {}, state.pendingTemporary ? tr(state.cloud?.incognitoDefault ? 'Incognito chat' : 'Temporary chat') : proj ? h('span', { translate: 'no' }, proj.name) : asst ? (asst.emoji || '🤖') + ' ' + asst.name : greeting() + ', ' + state.user.displayName.split(' ')[0]),
      h('p', {}, firstRun ? "Let's get your first AI model. It downloads once and then runs right here, free, with no limits."
        : state.pendingTemporary ? 'It won’t be saved or show up in your chats, and it’s deleted when you leave it.'
        : proj ? 'A new chat in this project. It uses the project’s instructions and files.'
        : asst ? tr('This chat starts with your “{0}” instructions.', asst.name) : kbNames ? tr('This chat looks things up in {0}.', kbNames) : 'What are we brewing up today?'),
      firstRun ? setupSteps() : h('div', { id: 'opening-cards' }),
      !firstRun && state.assistants.length && !asst ? h('div', { class: 'row', style: { justifyContent: 'center', marginTop: '1.2rem' } },
        h('span', { class: 'hint' }, 'Or start with:'), state.assistants.slice(0, 6).map((a) => h('button', { class: 'btn small', onclick: () => { state.pendingAssistant = a.id; showHome(); } }, (a.emoji || '🤖') + ' ' + a.name))) : null));
    main.replaceChildren(topbar(tr('New chat'), pick, rtBtn, tempBtn), body, composer(false));
    drawCards();
  }
  function greeting() { const hr = new Date().getHours(); return hr < 5 ? 'God natt' : hr < 12 ? 'God morgen' : hr < 18 ? 'God ettermiddag' : 'God kveld'; }
  function setupSteps() {
    const engineOK = state.engine && state.engine.installed;
    return h('div', { class: 'card', style: { maxWidth: '520px', margin: '0 auto', textAlign: 'left' } },
      h('div', { class: 'list' },
        h('div', { class: 'row' }, h('span', { class: 'dot ' + (engineOK ? 'on' : 'warn') }), h('b', { style: { flex: 1 } }, '1. Install the engine'), engineOK ? h('span', { class: 'pill' }, 'Done') : state.user.isAdmin ? h('a', { class: 'btn small primary', href: '#/settings' }, 'Install') : h('span', { class: 'pill grey' }, 'Ask the admin')),
        h('div', { class: 'row' }, h('span', { class: 'dot warn' }), h('b', { style: { flex: 1 } }, '2. Download a free model'), state.user.isAdmin ? h('a', { class: 'btn small primary', href: '#/models' }, 'Pick one') : h('span', { class: 'pill grey' }, 'Ask the admin'))),
      h('p', { class: 'hint', style: { marginBottom: 0 } }, 'Tip: Qwen 3.5 9B or Gemma 4 12B are great on a desktop graphics card. On phones, try Gemma 4 E2B or Qwen 3.5 4B. You can also connect optional Claude, ChatGPT or Gemini keys in ', h('a', { href: '#/settings/cloud-providers' }, 'Settings → Cloud providers'), '.'));
  }

  function composer(readOnly) {
    if (readOnly) return h('div', { class: 'composer-wrap' }, h('div', { class: 'composer-note' }, 'You can read this shared chat. The owner hasn’t let you add messages.'));
    const ta = h('textarea', { rows: 1, placeholder: 'Message CoffeeTalk…', 'aria-label': 'Message', enterkeyhint: 'send' });
    const fileIn = h('input', { type: 'file', accept: 'image/*,' + DOC_TYPES + ',' + KPRecording.types, multiple: true, class: 'sr', 'aria-hidden': 'true', tabindex: '-1' });
    const attachRow = h('div', { class: 'attach-row' });
    const sendBtn = h('button', { class: 'send' + (replyBusy() ? ' stop' : ''), 'aria-label': replyBusy() ? 'Stop' : 'Send', id: 'send-btn' }, icon(replyBusy() ? 'stop' : 'send'));
    const grow = () => { ta.style.height = 'auto'; ta.style.height = Math.min(ta.scrollHeight, innerHeight * 0.4) + 'px'; };
    const drawAttach = () => { attachRow.replaceChildren(
      ...state.attachments.map((src, i) => h('div', { class: 'thumb' }, h('img', { src, alt: 'Attached picture' }), h('button', { 'aria-label': 'Remove picture', onclick: () => { state.attachments.splice(i, 1); drawAttach(); } }, '×'))),
      ...state.docs.map((d, i) => h('div', { class: 'doc-chip', title: d.name }, icon('file'), h('span', { class: 'doc-name' }, d.name), h('small', {}, fmtBytes(d.text.length)),
        d.file ? h('button', { class: 'doc-translate', type: 'button', onclick: safe(() => translateDialog(d.file, () => { state.docs = state.docs.filter((x) => x !== d); drawAttach(); })) }, icon('globe'), 'Translate') : null,
        listen.button('listen-btn', 'Listen to it', () => ({ title: d.name.replace(/\.\w{1,8}$/, ''), text: d.text, source: d.name })),
        h('button', { 'aria-label': 'Remove document', onclick: () => { state.docs.splice(i, 1); drawAttach(); } }, '×')))); drawPictureButton(); };
    const submit = async () => {
      const nothing = () => !ta.value.trim() && !state.attachments.length && !state.docs.length;
      if (replyBusy() && nothing()) { stopReply(); return; }
      if (nothing()) return;
      const picture = state.picture && { ...state.picture };
      if (picture && !ta.value.trim()) { toast(state.attachments.length ? 'Say what should change in the picture.' : 'Describe the picture first.', 'err'); return; }
      if (picture && state.docs.length) { toast('A picture can’t be made from a document. Take it out first.', 'err'); return; }
      if (picture && state.attachments.length > 4) { toast('Attach up to 4 pictures at a time.', 'err'); return; }
      // Asked before the box is emptied, so the message is still there when the answer is no.
      const chat = state.chat;
      if (!picture && !replyBusy() && (!(await okToSend()) || state.chat?.id !== chat?.id || nothing())) return;
      let text = ta.value.trim();
      if (state.docs.length) text = state.docs.map(docBlock).join('\n\n') + (text ? '\n\n' + text : '');
      const imgs = state.attachments.slice();
      ta.value = ''; grow(); state.attachments = []; state.docs = []; drawAttach();
      // While a reply is being written, the message waits its turn.
      const research = state.research && !!text;
      if (research) setResearch(false); // for one question at a time: the next is usually an ordinary one
      if (state.chat && replyBusy()) { enqueue(state.chat.id, text, imgs, { research, picture }); setSendButton(); return; }
      if (state.chat) sendMessage(text, imgs, false, { research, picture }); else startChat(text, imgs, { research, picture });
    };
    ta.addEventListener('input', () => { grow(); setSendButton(); });
    ta.addEventListener('keydown', (e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && !matchMedia('(pointer: coarse)').matches) { e.preventDefault(); submit(); } });
    // Pasted files and pictures are attached. Text copied from Word, Excel or PowerPoint comes with a
    // picture of itself too; then the text is what's wanted, so it pastes as usual.
    ta.addEventListener('paste', (e) => {
      const items = [...(e.clipboardData?.items || [])];
      if (items.some((it) => it.kind === 'string' && it.type === 'text/plain')) return;
      const files = items.filter((it) => it.kind === 'file').map((it) => it.getAsFile()).filter(Boolean);
      if (!files.length) return;
      e.preventDefault();
      files.forEach((f) => addFile(f, drawAttach));
    });
    fileIn.addEventListener('change', () => { [...fileIn.files].forEach((f) => addFile(f, drawAttach)); fileIn.value = ''; });
    // Drop pictures and documents anywhere on the message box.
    const dropZone = (el) => {
      el.addEventListener('dragover', (e) => { if ([...(e.dataTransfer?.types || [])].includes('Files')) { e.preventDefault(); el.classList.add('drop'); } });
      el.addEventListener('dragleave', () => el.classList.remove('drop'));
      el.addEventListener('drop', (e) => { if (!e.dataTransfer?.files.length) return; e.preventDefault(); el.classList.remove('drop'); [...e.dataTransfer.files].forEach((f) => addFile(f, drawAttach)); });
    };
    sendBtn.addEventListener('click', submit);
    // Dictation: speak, and the words appear in the box.
    const micBtn = h('button', { class: 'btn ghost icon mic-btn', 'aria-label': 'Speak a message', title: 'Speak a message' }, icon('mic'));
    micBtn.addEventListener('click', safe(async () => {
      if (micBtn.classList.contains('rec')) { micBtn._abort && micBtn._abort.abort(); return; }
      if (!(await voiceReady())) return;
      const ctrl = new AbortController();
      micBtn._abort = ctrl;
      listen.pause();
      micBtn.classList.add('rec');
      try {
        const wav = await KPVoice.record({ signal: ctrl.signal, waitSeconds: 6, pause: 1.4 });
        if (!wav) return;
        micBtn.classList.remove('rec');
        micBtn.classList.add('busy');
        const text = await KPVoice.transcribe(wav);
        if (text) { ta.value = (ta.value ? ta.value.replace(/\s*$/, ' ') : '') + text; grow(); ta.focus(); }
        else toast("I didn't catch that.", 'err');
      } finally { micBtn.classList.remove('rec', 'busy'); }
    }));
    const talkBtn = h('button', { class: 'btn ghost icon', 'aria-label': 'Talk with CoffeeTalk', title: 'Voice conversation (or say “Hey CoffeeTalk”)', onclick: () => voiceMode() }, icon('wave'));
    const toolsBtn = h('button', { class: 'btn ghost icon tools-btn', id: 'tools-btn', hidden: true, onclick: () => {
      localStorage.setItem('kp_tools', toolsOn() ? '0' : '1');
      drawToolsButton();
      toast(toolsOn() ? 'Tools on: the model can search, look things up and more' : 'Tools off for your messages', 'good');
    } }, icon('tool'), h('span', { class: 'count' }));
    const kbBtn = h('button', { class: 'btn ghost icon tools-btn kb-btn', hidden: true, 'aria-label': 'Knowledge bases', onclick: knowledgeDialog }, icon('book'), h('span', { class: 'count' }));
    const picBtn = h('button', { class: 'btn ghost icon tools-btn', id: 'picture-btn', hidden: true, 'aria-label': 'Make or change a picture', title: tr('Make or change a picture'), onclick: pictureButton }, icon('brush'));
    const researchBtn = h('button', { class: 'btn ghost icon tools-btn research-btn', 'aria-label': 'Research', title: 'Research: search the web, read many pages and write a report', onclick: () => { setResearch(!state.research); ta.focus(); } }, icon('research'));
    setTimeout(drawToolsButton, 0);
    setTimeout(drawPictureButton, 0);
    setTimeout(drawKnowledgeButton, 0);
    setTimeout(drawResearch, 0);
    drawAttach();
    setTimeout(() => { if (!matchMedia('(pointer: coarse)').matches) ta.focus(); }, 50);
    const wrap = h('div', { class: 'composer-wrap' }, modelBar(), h('div', { class: 'queue-row', id: 'queue-row' }), h('div', { class: 'research-row', id: 'research-row' }), h('div', { class: 'picture-row', id: 'picture-row', hidden: true }), attachRow,
      h('div', { class: 'composer' },
        h('button', { class: 'btn ghost icon', 'aria-label': 'Attach a picture, document or recording', title: 'Attach pictures (for models that can see), documents (PDF, text, code, Word, OpenDocument and PowerPoint files) or a recording to write down', onclick: () => fileIn.click() }, icon('image')),
        fileIn, ta, picBtn, researchBtn, kbBtn, toolsBtn, micBtn, talkBtn, sendBtn),
      h('div', { class: 'composer-note' }, 'Runs on your own hardware. AI can be wrong, so double-check anything important.'));
    dropZone(wrap);
    wrap._drawAttach = drawAttach;
    setTimeout(() => { drawQueue(); setSendButton(); }, 0); // also sends what's queued, if the chat is free
    return wrap;
  }
  // ---------- documents ----------
  // Like LM Studio's "chat with documents": the text of a file goes into the message, so every
  // model and every device sees it. Text and code files are read as they are; Word, OpenDocument
  // and PowerPoint files are zip archives whose text is pulled out here, in the browser.
  const TEXT_EXT = 'txt md markdown csv tsv json jsonl xml html htm css scss js mjs ts tsx jsx py go java kt swift c h cpp hpp cs rb rs php sh bash zsh ps1 bat cmd yaml yml toml ini cfg conf env log sql r m tex srt vtt rst org lua pl dart scala vue svelte gradle properties'.split(' ');
  const ZIP_EXT = ['docx', 'odt', 'ods', 'odp', 'pptx'];
  const DOC_TYPES = TEXT_EXT.concat(ZIP_EXT, ['pdf']).map((x) => '.' + x).join(',') + ',text/*,application/pdf';
  const MAX_DOC = 400000; // characters per document
  const docBlock = (d) => '<document name="' + d.name.replace(/"/g, "'") + '">\n' + d.text + '\n</document>';
  const DOC_RE = /<document name="([^"]*)"( type="recording")?>\n([\s\S]*?)\n<\/document>\n*/g;
  function addFile(file, done) {
    if (!file) return;
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    if (file.type.startsWith('image/')) return addImage(file, done);
    // (Windows takes TypeScript's .ts for a kind of video.)
    if (!TEXT_EXT.includes(ext) && KPRecording.isRecording(file)) return addRecording(file);
    if (ext === 'pdf') return addPDF(file, done);
    readDocument(file, ext).then((text) => {
      text = (text || '').replace(/\r\n?/g, '\n').trim();
      if (!text) { toast(tr('No text found in {0}', file.name), 'err'); return; }
      if (text.length > MAX_DOC) { text = text.slice(0, MAX_DOC); toast(tr('{0} is long, so only the first part was added.', file.name), 'err'); }
      else if (text.length > 60000) toast(tr('{0} is long. Give the model a big “Memory for conversation” in its settings, or it may not see all of it.', file.name), 'good');
      state.docs.push({ name: file.name, text, file: ext === 'docx' ? file : null });
      done();
    }).catch(() => toast(tr('Couldn’t read {0}. Try saving it as a .txt file.', file.name), 'err'));
  }
  async function readDocument(file, ext) {
    if (ext === 'pdf') return (await readPDF(file)).text;
    if (ZIP_EXT.includes(ext)) {
      const files = await unzip(await file.arrayBuffer(), (n) => n === 'word/document.xml' || n === 'content.xml' || /^ppt\/slides\/slide\d+\.xml$/.test(n));
      if (ext === 'docx') return xmlText(files['word/document.xml'] || '', 'w:p');
      if (ext === 'pptx') {
        return Object.keys(files).sort((a, b) => Number(a.match(/\d+/)[0]) - Number(b.match(/\d+/)[0]))
          .map((n, i) => '--- Slide ' + (i + 1) + ' ---\n' + xmlText(files[n], 'a:p')).join('\n\n');
      }
      return xmlText(files['content.xml'] || '', 'text:p');
    }
    if (TEXT_EXT.includes(ext) || file.type.startsWith('text/') || !ext) return file.text();
    const t = await file.text(); // maybe text with an unusual ending; refuse binaries
    if (/\u0000/.test(t.slice(0, 4000))) throw new Error('binary');
    return t;
  }
  function xmlText(xml, para) {
    const s = xml.replace(new RegExp('</' + para + '>', 'g'), '\n').replace(/<(w|text):tab\/>/g, '\t').replace(/<(w:br|text:line-break|a:br)\/>/g, '\n').replace(/<[^>]+>/g, '');
    return decodeEntities(s).replace(/\n{3,}/g, '\n\n').trim();
  }
  // XML entities to characters, as plain text (never parsed as HTML).
  const ENTITIES = { lt: '<', gt: '>', quot: '"', apos: "'", amp: '&', nbsp: ' ' };
  function decodeEntities(s) {
    return s.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (m, e) => {
      if (e[0] !== '#') return ENTITIES[e.toLowerCase()] ?? m;
      const code = e[1] === 'x' || e[1] === 'X' ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10);
      return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : m;
    });
  }
  // A small zip reader (stored and deflated entries), enough for office documents.
  async function unzip(buf, want) {
    const dv = new DataView(buf);
    let end = -1;
    for (let i = buf.byteLength - 22; i >= Math.max(0, buf.byteLength - 65557); i--) if (dv.getUint32(i, true) === 0x06054b50) { end = i; break; }
    if (end < 0) throw new Error('not a zip file');
    const n = dv.getUint16(end + 10, true);
    let p = dv.getUint32(end + 16, true);
    const out = {}, dec = new TextDecoder();
    for (let k = 0; k < n; k++) {
      if (dv.getUint32(p, true) !== 0x02014b50) break;
      const method = dv.getUint16(p + 10, true), size = dv.getUint32(p + 20, true);
      const nameLen = dv.getUint16(p + 28, true), extraLen = dv.getUint16(p + 30, true), noteLen = dv.getUint16(p + 32, true), at = dv.getUint32(p + 42, true);
      const name = dec.decode(new Uint8Array(buf, p + 46, nameLen));
      p += 46 + nameLen + extraLen + noteLen;
      if (!want(name)) continue;
      const data = new Uint8Array(buf, at + 30 + dv.getUint16(at + 26, true) + dv.getUint16(at + 28, true), size);
      if (method === 0) out[name] = dec.decode(data);
      else if (method === 8) out[name] = dec.decode(await new Response(new Blob([data]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer());
    }
    return out;
  }
  // ---------- PDFs ----------
  // PDF.js (Mozilla's PDF reader, in vendor/pdfjs) reads the text of each page here, in the
  // browser, marking pages ("--- Page 3 ---") so answers and knowledge bases can say where things
  // are. Scanned pages have no text: for a model that can see, they're added as pictures instead.
  let pdfLib = null;
  const vendorURL = (f) => new URL('vendor/pdfjs/' + f, document.baseURI).href;
  function pdfjs() {
    if (!pdfLib) {
      pdfLib = import(vendorURL('pdf.min.mjs')).then((lib) => { lib.GlobalWorkerOptions.workerSrc = vendorURL('pdf.worker.min.mjs'); return lib; });
      pdfLib.catch(() => { pdfLib = null; });
    }
    return pdfLib;
  }
  const plural = (n, one, many, ...rest) => (n === 1 ? tr(one, ...rest) : tr(many, n, ...rest));
  const SCANNED = 20; // a page with less text than this is taken to be a picture of a page
  // readPDF returns the text of a PDF's pages and which pages had none. With keep, the open
  // document comes back too (for drawing pages); call close() when done.
  async function readPDF(file, keep) {
    const lib = await pdfjs();
    const task = lib.getDocument({ data: new Uint8Array(await file.arrayBuffer()), cMapUrl: vendorURL('cmaps/'), cMapPacked: true,
      standardFontDataUrl: vendorURL('standard_fonts/'), wasmUrl: vendorURL('wasm/'), isEvalSupported: false, enableXfa: false, useSystemFonts: false });
    const close = () => { task.destroy().catch(() => {}); };
    let doc;
    try {
      doc = await task.promise;
    } catch (e) {
      close();
      if (e && e.name === 'PasswordException') throw new Error(tr('{0} is locked with a password. Open it, save a copy without the password, and use that.', file.name));
      throw e;
    }
    const pages = [], empty = [];
    try {
      for (let i = 1; i <= doc.numPages; i++) {
        const page = await doc.getPage(i);
        const tc = await page.getTextContent();
        const text = tc.items.map((it) => (it.str || '') + (it.hasEOL ? '\n' : '')).join('').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
        if (text.length < SCANNED) empty.push(i);
        else pages.push('--- Page ' + i + ' ---\n' + text);
        page.cleanup();
      }
    } catch (e) { close(); throw e; }
    if (!keep) close();
    return { text: pages.join('\n\n'), empty, numPages: doc.numPages, doc: keep ? doc : null, close };
  }
  // Draws pages of an open PDF as JPEG pictures, at most 1536 pixels on a side.
  async function pdfPictures(doc, nums) {
    const out = [];
    for (const n of nums) {
      const page = await doc.getPage(n);
      const vp1 = page.getViewport({ scale: 1 });
      const vp = page.getViewport({ scale: Math.min(3, 1536 / Math.max(vp1.width, vp1.height)) });
      const c = document.createElement('canvas');
      c.width = Math.round(vp.width); c.height = Math.round(vp.height);
      const ctx = c.getContext('2d');
      ctx.fillStyle = '#fff'; ctx.fillRect(0, 0, c.width, c.height);
      await page.render({ canvasContext: ctx, viewport: vp }).promise;
      out.push(c.toDataURL('image/jpeg', 0.85));
      page.cleanup();
    }
    return out;
  }
  const MAX_PDF_PICTURES = 6;
  const modelSees = () => !!(state.models.find((m) => m.id === currentModelId()) || {}).vision;
  async function addPDF(file, done) {
    let r;
    try { r = await readPDF(file, true); } catch (e) { toast(e.message && /password/i.test(e.message) ? e.message : tr('Couldn’t read {0}. Try saving it as a .txt file.', file.name), 'err'); return; }
    try {
      let text = r.text;
      if (text) {
        if (text.length > MAX_DOC) { text = text.slice(0, MAX_DOC); toast(tr('{0} is long, so only the first part was added.', file.name), 'err'); }
        else if (text.length > 60000) toast(tr('{0} is long. Give the model a big “Memory for conversation” in its settings, or it may not see all of it.', file.name), 'good');
        state.docs.push({ name: file.name, text });
      }
      if (r.empty.length && modelSees()) {
        const nums = r.empty.slice(0, MAX_PDF_PICTURES);
        state.attachments.push(...(await pdfPictures(r.doc, nums)));
        toast(r.empty.length > nums.length ? tr('{0}: the first {1} scanned pages were added as pictures.', file.name, nums.length)
          : nums.length === 1 ? tr('{0}: the scanned page was added as a picture, for the model to look at.', file.name)
            : tr('{0}: scanned pages were added as pictures, for the model to look at.', file.name), 'good');
      } else if (r.empty.length && !text) {
        toast(tr('{0} is scanned pages, with no text to read. Pick a model that can see pictures (🖼) and attach it again.', file.name), 'err');
      } else if (r.empty.length) {
        toast(r.empty.length === 1 ? tr('{0}: a scanned page has no text and was left out. A model that can see pictures (🖼) can look at it.', file.name)
          : tr('{0}: {1} scanned pages have no text and were left out. A model that can see pictures (🖼) can look at them.', file.name, r.empty.length), 'good');
      }
      if (text || (r.empty.length && modelSees())) done();
    } finally { r.close(); }
  }

  // ---------- knowledge bases: citations ----------
  // A reply that used a knowledge base cites passages as [1], [2]. The numbers become buttons that
  // show the passage, and the passages are listed under the reply.
  const whereText = (w) => { const m = /^(page|slide) (\d+)$/.exec(w || ''); return m ? tr(m[1] === 'page' ? 'page {0}' : 'slide {0}', m[2]) : (w || ''); };
  const sourceLabel = (src) => src.doc + (src.where ? ' · ' + whereText(src.where) : '');
  const webAddress = (u) => /^https?:\/\//i.test(u || '');
  const siteOf = (u) => { try { return new URL(u).hostname.replace(/^www\./, ''); } catch (_) { return ''; } };
  function showSource(src) {
    const d = dialog(h('h2', { translate: 'no' }, '[' + src.n + '] ' + src.doc),
      h('p', { class: 'hint' }, [src.where ? whereText(src.where) : null, src.url ? siteOf(src.url) : null, src.kb ? tr('from {0}', src.kb) : null].filter(Boolean).join(' · ')),
      src.url ? h('p', { class: 'hint' }, 'What the model noted from this page:') : null,
      h('blockquote', { class: 'source-text', translate: 'no' }, src.text),
      h('div', { class: 'row end' }, webAddress(src.url) ? h('a', { class: 'btn', href: src.url, target: '_blank', rel: 'noopener noreferrer' }, 'Open the page') : null, h('button', { class: 'btn primary', onclick: () => d.close() }, 'Close')));
  }
  // Turns [1], [2, 3] and [1][2] in a rendered reply into buttons, outside code. Returns the
  // numbers cited.
  function citeSources(el, sources) {
    const cited = new Set();
    if (!sources || !sources.length) return cited;
    const byN = new Map(sources.map((x) => [x.n, x]));
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.parentElement.closest('pre, code, a, .cite, .katex, .mermaid') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT) });
    const nodes = [];
    while (walker.nextNode()) if (/\[\d/.test(walker.currentNode.nodeValue)) nodes.push(walker.currentNode);
    for (const node of nodes) {
      const text = node.nodeValue;
      const re = /\[(\d{1,2}(?:\s*[,;]\s*\d{1,2})*)\]/g;
      const frag = document.createDocumentFragment();
      let last = 0, m, changed = false;
      while ((m = re.exec(text))) {
        const nums = m[1].split(/[,;]/).map((x) => Number(x.trim()));
        if (!nums.every((n) => byN.has(n))) continue;
        changed = true;
        frag.append(text.slice(last, m.index));
        nums.forEach((n) => {
          cited.add(n);
          const src = byN.get(n);
          frag.append(h('button', { class: 'cite', type: 'button', title: sourceLabel(src), 'aria-label': tr('Source {0}: {1}', n, sourceLabel(src)), onclick: () => showSource(src) }, String(n)));
        });
        last = m.index + m[0].length;
      }
      if (!changed) continue;
      frag.append(text.slice(last));
      node.replaceWith(frag);
    }
    return cited;
  }
  // The list of passages under a reply: the ones it cited first, then the others it was given.
  function sourcesList(sources, cited) {
    if (!sources || !sources.length) return null;
    const item = (src) => h('li', {}, h('button', { class: 'source-item', type: 'button', onclick: () => showSource(src) },
      h('span', { class: 'n' }, src.n), h('span', { class: 'grow', translate: 'no' }, sourceLabel(src)), src.kb || src.url ? h('small', { translate: 'no' }, src.kb || siteOf(src.url)) : null));
    const used = sources.filter((x) => cited.has(x.n)), other = sources.filter((x) => !cited.has(x.n));
    return h('details', { class: 'sources' },
      h('summary', {}, icon(sources[0].url ? 'research' : 'book'), sources[0].url ? plural(sources.length, 'Read 1 web page', 'Read {0} web pages') : used.length ? tr('Sources ({0})', used.length) : tr('Looked in your knowledge ({0} passages)', sources.length)),
      used.length ? h('ol', {}, used.map(item)) : null,
      used.length && other.length ? h('div', { class: 'tool-label' }, sources[0].url ? 'Also read, not cited' : 'Also given to the model, not cited') : null,
      other.length ? h('ol', {}, other.map(item)) : null);
  }

  // ---------- knowledge bases: choosing them for a chat ----------
  const chatKBs = () => (state.chat ? state.chatKnowledge : state.pendingKnowledge).filter((id) => state.knowledge.some((k) => k.id === id));
  function drawKnowledgeButton() {
    document.querySelectorAll('.kb-btn').forEach((b) => {
      const on = chatKBs();
      b.hidden = !state.knowledge.length || (state.chat && state.chat.access < 3);
      b.classList.toggle('on', on.length > 0);
      b.lastChild.textContent = on.length || '';
      const names = state.knowledge.filter((k) => on.includes(k.id)).map((k) => k.name).join(', ');
      b.title = on.length ? tr('Looks things up in: {0}', names) : tr('Knowledge bases: look things up in your documents');
    });
  }
  function knowledgeDialog() {
    const chat = state.chat; // the one it was opened for, even if another chat opens meanwhile
    const picked = new Set(chatKBs());
    const boxes = state.knowledge.map((k) => {
      const cb = h('input', { type: 'checkbox', checked: picked.has(k.id), disabled: !!k.locked });
      cb.addEventListener('change', () => { if (cb.checked) picked.add(k.id); else picked.delete(k.id); });
      return h('label', { class: 'kb-choice' }, cb, h('span', { class: 'grow' }, h('b', { translate: 'no' }, k.name), h('div', { class: 'hint' }, plural(k.docs, '1 document', '{0} documents') + (k.embedModel ? ' · ' + tr('searches by meaning') : ''))));
    });
    const d = dialog(h('h2', {}, 'Knowledge for this chat'),
      h('p', { class: 'hint' }, 'With each question, CoffeeTalk looks up the best passages in these and gives them to the model, which says where its answer came from.'),
      h('div', { class: 'list' }, boxes),
      h('div', { class: 'row', style: { marginTop: '1rem' } },
        h('a', { class: 'btn ghost small', href: '#/assistants/knowledge', onclick: () => d.close() }, icon('book'), 'Manage knowledge bases'),
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const ids = [...picked];
          if (chat) {
            await api('PATCH', '/api/chats/' + chat.id, { knowledge: ids });
            if (state.chat?.id === chat.id) state.chatKnowledge = ids;
          } else state.pendingKnowledge = ids;
          d.close(); drawKnowledgeButton();
        }) }, 'Save')));
  }

  // A message's text, with attached documents shown as cards that open to show their text.
  function messageBody(text) {
    const kids = [];
    let last = 0;
    for (const m of (text || '').matchAll(DOC_RE)) {
      if (m.index > last) kids.push(text.slice(last, m.index));
      kids.push(m[2] ? transcriptCard(m[1], m[3])
        : h('details', { class: 'doc-card' }, h('summary', {}, icon('file'), m[1], h('small', {}, fmtBytes(m[3].length)), listen.button('btn ghost icon tiny', 'Listen to it', () => ({ title: m[1].replace(/\.\w{1,8}$/, ''), text: m[3], source: m[1] }))), h('pre', {}, m[3])));
      last = m.index + m[0].length;
    }
    kids.push(text.slice(last).replace(/^\n+/, ''));
    return kids;
  }
  // ---------- translating a Word document ----------
  // The computer translates it a paragraph at a time and gives the document back with its layout, in a
  // chat of its own. The list is the same as the server's (api_translate.go).
  const LANGS = 'ar bg ca zh-Hans zh-Hant hr cs da nl en et fi fr de el he hi hu id it ja ko lv lt nb fa pl pt-BR pt-PT ro ru sr sk sl es sv th tr uk vi';
  function languageList() {
    let names = null;
    try { names = new Intl.DisplayNames([window.KPI18N?.locale || 'en'], { type: 'language' }); } catch (_) { /* codes, then */ }
    const nice = (c) => { const n = names?.of(c) || c; return n.charAt(0).toLocaleUpperCase() + n.slice(1); };
    return LANGS.split(' ').map((c) => [c, nice(c)]).sort((a, b) => a[1].localeCompare(b[1]));
  }
  async function translateDialog(file, taken) {
    if (!chatModels().length) { toast('Download a model first, on the Models page.', 'err'); return; }
    const mine = { no: 'nb' }[window.KPI18N?.lang] || window.KPI18N?.lang;
    const last = localStorage.getItem('kp_translate_to') || (mine && mine !== 'en' ? mine : 'es');
    const to = h('select', { class: 'input', translate: 'no' }, languageList().map(([c, name]) => h('option', { value: c, selected: c === last }, name)));
    const wishes = h('textarea', { class: 'input', rows: 2, maxlength: 1000, placeholder: 'For example: write informally, and keep product names in English' });
    const go = h('button', { class: 'btn primary' }, icon('globe'), 'Translate');
    const d = dialog(h('h2', {}, 'Translate a document'),
      h('p', { class: 'doc-title', translate: 'no' }, icon('file'), h('b', {}, file.name)),
      field('Translate into', to),
      field('Anything to keep in mind? (optional)', wishes),
      h('p', { class: 'hint' }, 'You get a Word file that looks the same. Words inside pictures and charts aren’t translated. A long document can take a while, and you can close this page meanwhile.'),
      h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'), go));
    go.addEventListener('click', safe(async () => {
      go.disabled = true;
      try {
        if (!(await okToSend())) return;
        localStorage.setItem('kp_translate_to', to.value);
        taken();
        d.close();
        const chat = await ownChat();
        if (chat) await sendDocument(chat, file, to.value, wishes.value);
      } finally { go.disabled = false; }
    }));
    to.focus();
  }
  async function sendDocument(chat, file, to, wishes) {
    const form = new FormData();
    form.append('to', to); form.append('wishes', wishes); form.append('file', file, file.name);
    phoneReply(true);
    try {
      const res = await fetch('/api/chats/' + chat.id + '/translate', { method: 'POST', body: form, credentials: 'same-origin', headers: { 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId } })
        .catch(() => { throw new Error(tr('Couldn’t send the document to CoffeeTalk.')); });
      if (!res.ok) throw new Error(((await res.json().catch(() => null)) || {}).error || tr('Couldn’t send the document to CoffeeTalk.'));
    } catch (e) {
      phoneRest();
      if (viewing(chat.id) && !state.messages.length) { state.docs.push({ name: file.name, text: await readDocument(file, 'docx').catch(() => ''), file }); $('.composer-wrap')?._drawAttach?.(); } // to try again
      throw e;
    }
    adopted.add(chat.id); // it's this page's own, not another device's
    if (viewing(chat.id)) await showChat(chat.id);
  }
  // Files that belong to a message: the document, or its translation.
  function fileCards(m, main) {
    return (m.files || []).map((f) => h('div', { class: 'file-card' }, icon('file'),
      h('span', { class: 'grow' }, h('b', { translate: 'no' }, f.name), h('small', {}, fmtBytes(f.size))),
      h('button', { class: 'btn small' + (main ? ' primary' : ''), onclick: () => saveLink('/api/chats/' + state.chat.id + '/files/' + f.id) }, icon('down'), tr('Save'))));
  }
  // ---------- recordings ----------
  // A meeting, a lecture or a voice note: this page opens the file and sends its sound (see
  // recording.js), and the computer writes it down, then a summary and a to-do list, in a chat.
  function transcriptCard(name, text) {
    const save = () => {
      const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
      const link = h('a', { href: url, download: name.replace(/\.\w+$/, '') + '.txt' });
      document.body.append(link); link.click(); link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    };
    return h('details', { class: 'doc-card' }, h('summary', {}, icon('mic'), name, h('small', {}, tr('Transcript'))), h('pre', {}, text),
      /^\[\d/.test(text) ? h('div', { class: 'row doc-tools' },
        h('button', { class: 'btn small', onclick: () => copyText(text) }, icon('copy'), tr('Copy the transcript')),
        window.KaffepratApp ? null : h('button', { class: 'btn small', onclick: save }, icon('down'), tr('Save as text'))) : null);
  }
  const lasts = (s) => (s < 90 ? tr('{0} s', Math.max(1, Math.round(s))) : s < 5400 ? tr('{0} min', Math.round(s / 60)) : tr('{0} h {1} min', Math.floor(s / 3600), Math.floor(s / 60) % 60));
  let recordingTurn = Promise.resolve(); // several files are asked about one after another
  function addRecording(file) {
    recordingTurn = recordingTurn.then(() => askRecording(file)).catch((e) => { if (!e.offline) toast(e.message, 'err'); });
  }
  async function askRecording(file) {
    const vs = await speechReady('🎙️ Recordings need one more step');
    if (!vs) return;
    const opening = dialog(h('h2', { translate: 'no' }, '🎙️ ' + file.name), h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, 'Opening the recording…')));
    let rec, closed = false; // closed: they changed their mind
    opening.addEventListener('close', () => { closed = true; });
    try { rec = await KPRecording.open(file); } catch (e) { opening.close(); if (closed) return; throw e; }
    if (closed) return;
    opening.close();
    const model = (vs.models || []).find((m) => m.id === vs.model) || {};
    const choice = await new Promise((resolve) => {
      let pick = '';
      const b = (label, cls, value) => h('button', { class: 'btn ' + cls, onclick: () => { pick = value; d.close(); } }, label);
      const d = dialog(h('h2', { translate: 'no' }, '🎙️ ' + file.name),
        h('p', {}, h('b', {}, lasts(rec.seconds)), ' · ', 'CoffeeTalk writes down what was said, then a summary and a to-do list, in a chat where you can ask more about it. It all happens on your own computer.'),
        model.multilingual === false ? h('p', { class: 'hint' }, 'Your speech model understands English only.', ' ', state.user.isAdmin ? h('a', { href: '#/settings/voice', onclick: () => d.close() }, 'Change it') : null) : null,
        h('div', { class: 'row end' }, b('Cancel', '', ''), b('Only the transcript', '', 'text'), b('Write notes', 'primary', 'notes')));
      d.addEventListener('close', () => resolve(pick));
      d.querySelector('.btn.primary').focus();
    });
    if (!choice || (choice === 'notes' && !(await okToSend()))) return;
    const chat = await ownChat();
    if (chat) sendRecording(chat, file.name, rec, choice === 'notes').catch((e) => { if (!e.offline) toast(e.message, 'err'); });
  }
  // A chat for a recording or a document: a new one, in the same project and with the same model as the open
  // one. An empty chat, or a temporary one (leaving it would delete it), takes it itself.
  async function ownChat() {
    const c = state.chat;
    if (c && c.access >= 2 && !replyBusy() && (c.temporary || !state.messages.length)) return c;
    if (c) {
      const model = currentModelId(), project = c.access === 3 ? c.projectId : '';
      history.pushState(null, '', '#/');
      state.pendingAssistant = ''; state.pendingTemporary = false; state.pendingKnowledge = [];
      state.pendingProject = project; state.pendingModel = model;
      route();
    }
    return startChat('', [], { noSend: true });
  }
  let sendingRecordings = 0;
  addEventListener('beforeunload', (e) => { if (sendingRecordings) e.preventDefault(); });
  async function sendRecording(chat, name, rec, notes) {
    const bar = h('i', { style: { width: '0%' } });
    const note = h('div', { class: 'toast sending' }, h('div', {}, 'Sending the recording. Keep CoffeeTalk open until it’s done.'), h('div', { class: 'progress' }, bar));
    phoneReply(true);
    let job;
    try {
      job = await api('POST', '/api/chats/' + chat.id + '/recording', { name, seconds: rec.seconds, notes });
    } catch (e) { phoneRest(); throw e; }
    adopted.add(chat.id); // it's this page's own, not another device's
    if (viewing(chat.id)) await showChat(chat.id);
    $('#toasts').append(note);
    sendingRecordings++;
    let n = 0, problem = '', over = false;
    // A dropped connection is tried again for a few minutes; anything the computer says counts.
    const send = async (method, path, type, body) => {
      for (let tries = 0; ; tries++) {
        const res = await fetch(path, { method, body, credentials: 'same-origin', headers: { 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId, 'Content-Type': type } }).catch(() => null);
        if (res?.ok) return true;
        if (res?.status === 410) { over = true; return false; } // stopped, or the chat was deleted
        if (tries >= 60 || (res && res.status < 500)) throw new Error(((await res?.json().catch(() => null)) || {}).error || tr('Couldn’t send the recording to CoffeeTalk.'));
        await sleep(3000);
      }
    };
    const pieces = rec.pieces();
    try {
      while (!over) {
        let p;
        try { p = await pieces.next(); } catch (_) { problem = 'the rest of the file couldn’t be read'; break; }
        if (p.done) break;
        const { start, sound } = p.value;
        // Silence is left out: speech recognition tends to hear words in it.
        if (KPRecording.loudest(sound) > 0.002 && await send('PUT', '/api/recordings/' + job.id + '/' + n + '?start=' + start.toFixed(2), 'audio/wav', KPVoice.toWav([sound]))) n++;
        bar.style.width = Math.min(100, 100 * (start + sound.length / 16000) / rec.seconds) + '%';
      }
      if (!over) await send('POST', '/api/recordings/' + job.id + '/end', 'application/json', JSON.stringify({ pieces: n, problem }));
      if (!over && !problem) toast('The whole recording is sent. You can close this page now, and the work goes on.', 'good');
    } catch (e) {
      // Let the computer finish with what it has, instead of waiting for the rest.
      api('POST', '/api/recordings/' + job.id + '/end', { pieces: n, problem: 'the rest of the recording didn’t arrive' }).catch(() => {});
      throw e;
    } finally {
      sendingRecordings--;
      note.remove();
      phoneRest();
    }
  }
  function addImage(file, done) {
    if (!file) return;
    const img = new Image();
    const url = URL.createObjectURL(file);
    img.onload = () => {
      const max = 1536;
      const s = Math.min(1, max / Math.max(img.width, img.height));
      const c = document.createElement('canvas');
      c.width = Math.round(img.width * s); c.height = Math.round(img.height * s);
      c.getContext('2d').drawImage(img, 0, 0, c.width, c.height);
      state.attachments.push(c.toDataURL('image/jpeg', 0.86));
      URL.revokeObjectURL(url);
      done();
    };
    img.onerror = () => { URL.revokeObjectURL(url); toast(tr('Couldn’t open the picture {0}.', file.name), 'err'); };
    img.src = url;
  }
  // ---------- shared from other apps (the Android app's Share menu; see share.js) ----------
  // It goes in a new chat, unless something is already waiting in the message box: then it joins it.
  // Nothing is sent until the person sends it.
  const sharesTaken = new Set();
  window.kaffepratShared = (share) => {
    if (!state.user || !$('#shell') || sharesTaken.has(share.id)) return;
    sharesTaken.add(share.id);
    addShared(share).catch((e) => toast(e.message, 'err')).finally(() => window.KaffepratApp.shareDone(share.id));
  };
  async function addShared(share) {
    const box = () => $('.composer textarea');
    const home = !location.hash || location.hash === '#/';
    const busy = box() && (state.chat?.temporary || box().value.trim() || state.attachments.length || state.docs.length);
    if (!busy && !(home && box())) {
      state.pendingAssistant = ''; state.pendingProject = ''; state.pendingTemporary = false;
      history.pushState(null, '', '#/');
      route();
    }
    closeNav();
    $('dialog.help[open]')?.close(); // or it would cover what was shared
    const type = (text) => {
      const ta = box();
      if (!ta) return;
      ta.value = (ta.value.trim() ? ta.value.replace(/\s*$/, '\n') : '') + text;
      ta.dispatchEvent(new Event('input'));
    };
    const attached = () => { $('.composer-wrap')?._drawAttach?.(); setSendButton(); };
    let pictures = false;
    for (const it of share.items) {
      if (it.kind === 'text') { type(it.text); continue; }
      if (it.kind === 'page') {
        const page = await KPShare.page(it).catch(() => null);
        if (page) {
          const name = tr('{0} (web page)', (page.title || new URL(it.text).host).replace(/\s+/g, ' ').slice(0, 80));
          addFile(new File([it.text + '\n\n' + page.text], name, { type: 'text/plain' }), attached);
        } else {
          // Its link is in the words shared with it, if there are any.
          if (!share.items.some((x) => x.kind === 'text')) type(it.text);
          toast('Couldn’t read that page, so only its link was added.', 'err');
        }
        continue;
      }
      if (it.error) { toast(tr(it.error === 'big' ? '{0} is too big to add.' : 'Couldn’t read {0}.', it.name), 'err'); continue; }
      const file = await KPShare.file(it).catch(() => null);
      if (!file) { toast(tr('Couldn’t read {0}.', it.name), 'err'); continue; }
      pictures ||= file.type.startsWith('image/');
      addFile(file, attached);
    }
    if (pictures && state.models.length && !modelSees()) toast('This model can’t see pictures. Pick one that can at the top.', 'err');
  }
  function drawToolsButton() {
    const b = $('#tools-btn');
    if (!b) return;
    const n = (state.tools && state.tools.tools.length) || 0;
    b.hidden = !n;
    b.classList.toggle('on', toolsOn());
    b.lastChild.textContent = n;
    const names = [...new Set(((state.tools && state.tools.tools) || []).map((t) => t.server))].join(', ');
    const label = toolsOn() ? tr('Tools on ({0} from {1}). Click to turn them off.', n, names) : tr('Tools off ({0} from {1}). Click to turn them on.', n, names);
    b.title = label;
    b.setAttribute('aria-label', label);
    b.setAttribute('aria-pressed', toolsOn() ? 'true' : 'false');
  }
  // ---------- making pictures ----------
  // With the brush on, a message describes a picture to make, or what to change in the attached
  // ones. It's on until it's turned off or another chat is opened.
  const SHAPES = [['', 'Same shape'], ['square', 'Square'], ['wide', 'Wide'], ['tall', 'Tall']];
  function drawPictureButton() {
    const b = $('#picture-btn');
    if (!b) return;
    const p = state.pics;
    b.hidden = !(p && p.supported && (p.ready || state.user.isAdmin));
    b.classList.toggle('on', !!state.picture);
    b.setAttribute('aria-pressed', String(!!state.picture));
    drawPlaceholder();
    const row = $('#picture-row');
    if (!row) return;
    row.hidden = !state.picture;
    if (!state.picture) { row.replaceChildren(); return; }
    const based = state.attachments.length > 0;
    if (!based && !state.picture.shape) state.picture.shape = 'square';
    const pick = h('select', { class: 'input', 'aria-label': 'Shape' }, SHAPES.filter(([id]) => id || based).map(([id, label]) => h('option', { value: id }, label)));
    pick.value = state.picture.shape;
    pick.addEventListener('change', () => { state.picture.shape = pick.value; });
    row.replaceChildren(h('b', {}, icon('brush'), based ? 'Changing a picture' : 'Making a picture'), pick,
      h('button', { class: 'btn ghost icon tiny', 'aria-label': 'Back to writing', title: tr('Back to writing'), onclick: () => setPicture(null) }, icon('x')),
      p && p.slow ? h('span', { class: 'hint' }, 'No graphics card was found, so this can take many minutes.') : null);
  }
  // The brush and Research are never on together: each says what the next message is for.
  function setPicture(v) {
    state.picture = v;
    if (v && state.research) setResearch(false);
    drawPictureButton();
  }
  function drawPlaceholder() {
    const ta = $('.composer textarea');
    if (ta) ta.placeholder = tr(state.research ? 'What should CoffeeTalk research?' : !state.picture ? 'Message CoffeeTalk…' : state.attachments.length ? 'What should change?' : 'Describe a picture to make…');
  }
  function pictureButton() {
    if (state.picture) { setPicture(null); return; }
    if (state.pics && state.pics.ready) { setPicture({ shape: '' }); $('.composer textarea')?.focus(); return; }
    const d = dialog(h('h2', {}, 'Make and change pictures'),
      h('p', {}, tr('CoffeeTalk can make pictures from a description, and change ones you attach, right on this computer. It needs a picture model first: a {0} download, one time only.', fmtBytes(state.pics.size))),
      h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: () => d.close() }, 'Not now'),
        h('button', { class: 'btn primary', onclick: () => { d.close(); location.hash = '#/settings/pictures'; } }, 'Set it up')));
  }
  // The shape a made picture has, for making it again.
  function shapeLike(m) {
    const at = state.messages.findIndex((x) => x.id === m.id);
    if (at > 0 && (state.messages[at - 1].images || []).length) return '';
    const img = $('#msgs')?.querySelector('.msg[data-id="' + m.id + '"] .made img');
    const ratio = img && img.naturalHeight ? img.naturalWidth / img.naturalHeight : 1;
    return ratio > 1.2 ? 'wide' : ratio < 0.83 ? 'tall' : 'square';
  }
  const isPicture = (m) => m && m.role === 'assistant' && (m.images || []).length > 0;
  function changePicture(src) {
    if (state.attachments.length >= 4) { toast('Attach up to 4 pictures at a time.', 'err'); return; }
    state.attachments.push(src);
    setPicture({ shape: '' });
    $('.composer-wrap')?._drawAttach?.();
    $('.composer textarea')?.focus();
  }
  function madePicture(m, src, i) {
    const canChange = state.chat && state.chat.access >= 2 && state.pics && state.pics.ready;
    return h('figure', { class: 'made' },
      h('button', { class: 'made-open', type: 'button', 'aria-label': 'See the picture bigger', onclick: () => {
        const d = dialog(h('img', { src, alt: 'Picture made by CoffeeTalk', class: 'made-big' }), h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: () => d.close() }, 'Close')));
        d.classList.add('wide');
      } }, h('img', { src, alt: 'Picture made by CoffeeTalk' })),
      h('div', { class: 'row' },
        h('button', { class: 'btn small', onclick: () => saveLink('/api/chats/' + state.chat.id + '/pictures/' + m.id + '/' + i) }, icon('down'), 'Save'),
        canChange ? h('button', { class: 'btn small', onclick: () => changePicture(src) }, icon('brush'), 'Change it') : null));
  }

  // Research: the next message is answered with a report from many web pages instead of a quick reply.
  function setResearch(on) {
    state.research = on;
    if (on && state.picture) setPicture(null);
    drawResearch();
  }
  function drawResearch() {
    const b = $('.research-btn'), row = $('#research-row');
    if (!b || !row) return;
    b.classList.toggle('on', state.research);
    b.setAttribute('aria-pressed', String(state.research));
    drawPlaceholder();
    row.replaceChildren(...(state.research ? [icon('research'),
      h('span', { class: 'grow' }, h('b', {}, 'Research'), ' · ', h('span', {}, 'Searches the web, reads up to 16 pages and writes a report with sources. It takes several minutes.')),
      h('button', { class: 'btn ghost icon tiny', 'aria-label': 'Turn research off', title: tr('Turn research off'), onclick: () => setResearch(false) }, icon('x'))] : []));
  }
  const isReport = (m) => (m.sources || []).some((x) => x.url);
  // A reply is being written in the open chat: by this page, or one it's following live.
  const replyBusy = () => writingHere() || !!(watching && state.chat && watching.chatId === state.chat.id);
  function setSendButton() {
    const b = $('#send-btn');
    const busy = replyBusy();
    if (b) {
      const ta = $('.composer textarea');
      const typed = !!(ta && ta.value.trim()) || state.attachments.length > 0 || state.docs.length > 0;
      const mode = busy ? (typed ? 'queue' : 'stop') : 'send';
      b.className = 'send' + (mode === 'stop' ? ' stop' : mode === 'queue' ? ' queue' : '');
      b.setAttribute('aria-label', tr(mode === 'stop' ? 'Stop' : mode === 'queue' ? 'Send when this answer is done' : 'Send'));
      b.title = mode === 'queue' ? tr('Send when this answer is done') : '';
      b.replaceChildren(icon(mode === 'stop' ? 'stop' : mode === 'queue' ? 'clock' : 'send'));
    }
    if (!busy) sendQueued();
  }
  // ---------- message queue ----------
  // Messages typed while a reply is being written wait here, and go one at a time as each reply
  // finishes. Their words are kept in this browser in case the page reloads; pictures aren't.
  function loadQueue() {
    try { return JSON.parse(localStorage.getItem('kp_queue') || '{}') || {}; } catch (_) { return {}; }
  }
  function saveQueue() {
    const words = {};
    for (const [id, list] of Object.entries(state.queue)) if (list.length) words[id] = list.map((x) => ({ text: x.text, images: [], research: x.research, picture: x.images.length ? null : x.picture }));
    try { localStorage.setItem('kp_queue', JSON.stringify(words)); } catch (_) { /* full or private: memory only */ }
  }
  function enqueue(chatId, text, images, { research, picture } = {}) {
    (state.queue[chatId] ||= []).push({ text, images: images || [], research: !!research, picture });
    saveQueue(); drawQueue();
  }
  function drawQueue() {
    const row = $('#queue-row');
    if (!row) return;
    const list = (state.chat && state.queue[state.chat.id]) || [];
    row.replaceChildren(...list.map((q, i) => h('div', { class: 'queue-item' }, icon(q.research ? 'research' : 'clock'),
      h('span', { class: 'q-text', translate: 'no' }, q.text.replace(DOC_RE, '📄 $1 ').slice(0, 160) || '🖼'), q.images.length ? h('small', {}, '🖼 ' + q.images.length) : null,
      h('button', { class: 'btn ghost icon tiny', 'aria-label': 'Edit', title: tr('Edit'), onclick: () => {
        const ta = $('.composer textarea');
        list.splice(i, 1); saveQueue(); drawQueue();
        if (ta) { ta.value = q.text; ta.dispatchEvent(new Event('input')); ta.focus(); }
        if (q.images.length) { state.attachments.push(...q.images); $('.composer-wrap')?._drawAttach?.(); }
        if (q.picture) setPicture({ ...q.picture });
        if (q.research) setResearch(true);
      } }, icon('edit')),
      h('button', { class: 'btn ghost icon tiny', 'aria-label': 'Remove', title: tr('Remove'), onclick: () => { list.splice(i, 1); saveQueue(); drawQueue(); } }, icon('x')))),
      list.length ? h('div', { class: 'hint q-hint' }, tr(list.length === 1 ? 'Sends when this answer is done.' : 'Each sends when the answer before it is done.')) : '');
  }
  let queueTimer = null;
  function sendQueued() {
    const id = state.chat?.id;
    if (!id || queueTimer || !(state.queue[id] || []).length) return;
    // A moment's pause, so the finished reply is drawn before the next question goes. (The chat
    // is reloaded when a reply ends, so it's matched by its ID.)
    queueTimer = setTimeout(() => {
      queueTimer = null;
      const list = state.queue[id] || [];
      if (state.chat?.id !== id || replyBusy() || !list.length) { if (list.length) sendQueued(); return; }
      const next = list.shift();
      saveQueue(); drawQueue();
      sendMessage(next.text, next.images, false, { research: next.research, picture: next.picture });
    }, 600);
  }
  // The same for a chat that isn't open: its messages go on being sent while the person is elsewhere.
  function sendQueuedAway(chatId) {
    const list = state.queue[chatId] || [], chat = state.chats.find((c) => c.id === chatId);
    if (!list.length || !chat || state.chat?.id === chatId || replies.has(chatId)) return;
    const next = list.shift();
    saveQueue();
    sendMessage(next.text, next.images, false, { research: next.research, picture: next.picture, chat });
  }

  // ---------- temporary chats ----------
  // A temporary chat is deleted as soon as its page leaves it (the computer also clears away any
  // left behind after a few hours).
  function leaveTemporary(c) {
    state.chats = state.chats.filter((x) => x.id !== c.id);
    delete state.queue[c.id]; saveQueue();
    if (replies.has(c.id)) replies.get(c.id).left = true;
    adopted.delete(c.id);
    (async () => {
      await api('POST', '/api/chats/' + c.id + '/stop').catch(() => {});
      await api('DELETE', '/api/chats/' + c.id).catch(() => {});
    })();
  }
  addEventListener('pagehide', () => {
    const c = state.chat;
    if (c?.temporary) fetch('/api/chats/' + c.id, { method: 'DELETE', keepalive: true, credentials: 'same-origin', headers: { 'X-Kaffeprat': '1' } }).catch(() => {});
  });

  // ---------- projects ----------
  function projectPill(c) {
    const p = c.projectId && state.projects.find((x) => x.id === c.projectId);
    if (!p) return null;
    return h('div', { class: 'project-pill-row' }, h('a', { class: 'pill project-pill', href: '#/p/' + p.id, style: { '--c': faded(p.color) || 'var(--accent)' } }, icon('folder'), h('span', { translate: 'no' }, p.name)));
  }
  async function showProject(id) {
    state.chat = null;
    let p;
    try { p = await api('GET', '/api/projects/' + id); } catch (e) { toast(e.message, 'err'); location.hash = '#/'; return; }
    renderChatList();
    const chats = state.chats.filter((c) => c.projectId === id);
    const model = state.models.find((m) => m.id === p.model);
    const newChat = () => { state.pendingProject = p.id; state.pendingAssistant = ''; state.pendingTemporary = false; state.pendingModel = ''; location.hash = '#/'; if (location.hash === '#/') route(); };
    $('#main').replaceChildren(
      topbar(p.name,
        h('button', { class: 'btn ghost icon', 'aria-label': 'Edit project', title: tr('Edit project'), onclick: () => projectDialog(p) }, icon('edit')),
        h('button', { class: 'btn primary small', onclick: newChat }, icon('plus'), 'New chat')),
      h('div', { class: 'page' }, h('div', { class: 'page-inner' },
        p.locked ? h('div', { class: 'callout' }, 'This project is locked: sign in with your password once so CoffeeTalk can open it.') : [
          h('div', { class: 'card' },
            h('div', { class: 'row' }, h('span', { class: 'folder big', style: { color: faded(p.color) || 'var(--accent)' } }, icon('folder')), h('b', { style: { flex: 1 }, translate: 'no' }, p.name),
              model ? h('span', { class: 'pill', translate: 'no' }, model.name) : null),
            h('h3', {}, 'Instructions'),
            p.instructions ? h('p', { class: 'pre-wrap', translate: 'no' }, p.instructions) : h('p', { class: 'hint' }, 'No instructions yet. Add some so every chat here starts with them.'),
            h('h3', {}, 'Files'),
            p.files.length ? h('div', { class: 'list' }, p.files.map((f) => h('div', { class: 'list-row' }, icon('file'), h('div', { class: 'grow', translate: 'no' }, f.name), h('small', { class: 'hint' }, fmtBytes(f.size)))))
              : h('p', { class: 'hint' }, 'No files yet. Files added here are read by the model in every chat of the project.'),
            h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn', onclick: () => projectDialog(p) }, icon('edit'), 'Edit project'))),
          sectionTitle('Chats in this project'),
          chats.length ? h('div', { class: 'list' }, chats.map((c) => h('a', { class: 'list-row', href: '#/c/' + c.id }, icon('chat'), h('div', { class: 'grow' }, h('b', { translate: 'no' }, c.title), h('div', { class: 'sub' }, ago(c.updatedAt))))))
            : h('p', { class: 'hint' }, 'No chats here yet.'),
          h('div', { class: 'row', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: newChat }, icon('plus'), 'New chat in this project'))])));
  }
  async function projectDialog(p) {
    const editing = !!p;
    p = p ? { ...p, files: (p.files || []).map((f) => ({ ...f })) } : { name: '', color: COLORS[state.projects.length % COLORS.length], instructions: '', model: '', files: [] };
    const name = h('input', { class: 'input', value: p.name, required: true, maxlength: 80, placeholder: tr('For example: Mesh radio') });
    let color = faded(p.color);
    const colorRow = h('div', { class: 'accent-dots' });
    const drawColors = () => colorRow.replaceChildren(...COLORS.map((c) => h('button', { type: 'button', class: c === color ? 'on' : '', style: { background: c }, 'aria-label': 'Color ' + c, onclick: () => { color = c; drawColors(); } })));
    drawColors();
    const model = h('select', { class: 'input' }, h('option', { value: '' }, 'The usual model'), chatModels().map((m) => h('option', { value: m.id, translate: 'no' }, m.name)));
    model.value = p.model || '';
    const instr = h('textarea', { class: 'input', rows: 5, placeholder: tr('For example: I run Meshtastic nodes around Saint Paul. Answer like an experienced ham radio operator.') });
    instr.value = p.instructions || '';
    const fileList = h('div', { class: 'list' });
    const total = h('small', { class: 'hint' });
    const drawFiles = () => {
      fileList.replaceChildren(...p.files.map((f, i) => h('div', { class: 'list-row' }, icon('file'), h('div', { class: 'grow', translate: 'no' }, f.name), h('small', { class: 'hint' }, fmtBytes(f.text ? f.text.length : f.size)),
        h('button', { class: 'btn ghost icon tiny', type: 'button', 'aria-label': 'Remove file', onclick: () => { p.files.splice(i, 1); drawFiles(); } }, icon('x')))));
      const n = p.files.reduce((a, f) => a + (f.text ? f.text.length : f.size), 0);
      total.textContent = n ? tr('{0} of text in all. Every message in the project sends it to the model, so keep it to what helps; a big “Memory for conversation” in the model’s settings lets it see more.', fmtBytes(n)) : '';
    };
    drawFiles();
    const fileIn = h('input', { type: 'file', accept: DOC_TYPES, multiple: true, class: 'sr', 'aria-hidden': 'true', tabindex: '-1' });
    fileIn.addEventListener('change', async () => {
      for (const file of [...fileIn.files]) {
        const ext = (file.name.split('.').pop() || '').toLowerCase();
        try {
          const text = ((await readDocument(file, ext)) || '').replace(/\r\n?/g, '\n').trim();
          if (!text) { toast(tr('No text found in {0}', file.name), 'err'); continue; }
          p.files.push({ name: file.name, text: text.slice(0, MAX_DOC), size: Math.min(text.length, MAX_DOC) });
        } catch (_) { toast(tr('Couldn’t read {0}. Try saving it as a .txt file.', file.name), 'err'); }
      }
      fileIn.value = ''; drawFiles();
    });
    const f = h('form', {}, h('h2', {}, editing ? 'Edit project' : 'New project'),
      field('Name', name), field('Color', colorRow),
      field('Model for new chats', model),
      field('Instructions', instr, 'Every chat in the project starts with these, along with its files.'),
      h('div', { class: 'field' }, h('span', {}, tr('Files')), fileList, total,
        h('div', {}, h('button', { class: 'btn small', type: 'button', onclick: () => fileIn.click() }, icon('plus'), 'Add files'), fileIn)),
      h('div', { class: 'row' },
        editing ? h('button', { class: 'btn danger', type: 'button', onclick: safe(async () => {
          const ok = await confirmDialog(tr('Delete “{0}”?', p.name), 'Its chats stay, outside any project. Its instructions and files are deleted.', 'Delete project', true);
          if (!ok) return;
          await api('DELETE', '/api/projects/' + p.id); d.close(); await refreshChats(); location.hash = '#/';
        }) }, icon('trash'), 'Delete') : null,
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary' }, editing ? 'Save' : 'Make project')));
    const d = dialog(f);
    f.addEventListener('submit', safe(async (e) => {
      e.preventDefault();
      const body = { name: name.value, color, model: model.value, instructions: instr.value, files: p.files.filter((x) => x.text).map((x) => ({ name: x.name, text: x.text })) };
      // Files already saved come back with their text when the project is opened for editing.
      const saved = await api(editing ? 'PUT' : 'POST', '/api/projects' + (editing ? '/' + p.id : ''), body);
      d.close(); await refreshChats();
      if (location.hash === '#/p/' + saved.id) showProject(saved.id); else location.hash = '#/p/' + saved.id;
      toast(editing ? 'Saved' : 'Project made', 'good');
    }));
    name.focus();
  }
  // Stop: the computer ends the reply (whichever device started it) and keeps what was written.
  function stopReply(id = state.chat?.id) {
    if (!id) return;
    api('POST', '/api/chats/' + id + '/stop').catch((e) => toast(e.message, 'err'));
  }

  // Tell the phone before the first request, including new-chat creation.
  // A normal browser or an older app can still use the same server.
  function phoneReply(active) {
    try { window.KaffepratApp?.replyActive?.(active); } catch (_) { /* the server still saves the reply */ }
  }
  // Nothing this page asked for is being written any more (in any chat).
  function phoneRest() {
    if (!replies.size && !adopted.size && !sendingRecordings) phoneReply(false);
  }
  let startingChat = false; // a second tap mustn't make a second chat
  async function startChat(text, images, opts = {}) {
    if (startingChat) return;
    const hasCloudReady = !state.cloud?.privateMode && (state.cloud?.providers || []).some((p) => p.ready);
    if (!state.models.length && !hasCloudReady && !opts.picture) { toast('Download a model first (Models page) or add a cloud key in Settings.', 'err'); return; }
    startingChat = true;
    phoneReply(true);
    const from = location.hash;
    try {
      const proj = state.projects.find((p) => p.id === state.pendingProject);
      const knowledge = chatKBs();
      const temporary = opts.temporary !== undefined ? !!opts.temporary : (state.pendingTemporary || !!state.cloud?.incognitoDefault);
      const c = await api('POST', '/api/chats', { model: currentModelId(), assistantId: state.pendingAssistant || '',
        projectId: proj?.id || '', temporary, knowledge });
      state.pendingAssistant = ''; state.pendingProject = ''; state.pendingTemporary = !!state.cloud?.incognitoDefault;
      state.pendingKnowledge = [];
      state.chatKnowledge = knowledge;
      if (!c.temporary) state.chats.unshift(c);
      if (location.hash !== from && !opts.noSend && !c.temporary) { // another screen was opened meanwhile: stay there
        sendMessage(text, images, false, { ...opts, chat: c });
        return;
      }
      state.chat = c;
      state.messages = [];
      history.replaceState(null, '', '#/c/' + c.id);
      drawChat();
      renderChatList();
      if (opts.noSend) return c;
      sendMessage(text, images, false, opts);
    } catch (e) { phoneRest(); toast(e.message, 'err'); } finally { startingChat = false; }
  }

  async function showChat(id) {
    if (state.chat && state.chat.id === id && writingHere()) return drawChat();
    const still = () => (location.hash || '').slice(4) === id; // or another screen was opened meanwhile
    let d;
    try {
      d = await fetchChat(id);
    } catch (e) { if (still()) { toast(e.message, 'err'); location.hash = '#/'; } return; }
    if (!still()) return;
    showChatData(d);
    renderChatList();
  }
  // Loads a chat; again if a message or a finished reply came in while it was on its way.
  const chatNews = new Map();
  const newsIn = (id) => chatNews.set(id, (chatNews.get(id) || 0) + 1);
  async function fetchChat(id) {
    for (;;) {
      const before = chatNews.get(id);
      const d = await api('GET', '/api/chats/' + id);
      if (chatNews.get(id) === before) return d;
    }
  }
  // Draws a chat as the server sent it, including a reply another device is waiting on.
  function showChatData(d) {
    state.chat = d.chat;
    state.chatKnowledge = d.knowledge || [];
    // The reply being written comes after them: drawn by drawChat() if this page asked for it.
    const mine = replies.get(d.chat.id);
    const unfinished = [mine?.messageId, d.live?.messageId];
    state.messages = d.messages.filter((m) => !unfinished.includes(m.id));
    watching = null;
    if (!d.live && adopted.delete(d.chat.id)) phoneRest(); // finished while this page was away: it's all in the messages
    drawChat();
    if (d.live && !mine) {
      const w = watchReply(d.chat.id, d.live.model);
      Object.assign(w, { messageId: d.live.messageId, content: d.live.content || '', reasoning: d.live.reasoning || '', tools: d.live.tools || [], status: d.live.status || '' });
      drawWatched();
    }
  }

  function drawChat() {
    const c = state.chat;
    const main = $('#main');
    const canWrite = c.access >= 2;
    const pick = modelPicker((v) => { if (canWrite) setChatModel(c.id, v); });
    if (!canWrite) pick.disabled = true;
    const list = h('div', { class: 'msgs-inner', id: 'msgs' });
    const scroller = h('div', { class: 'messages', id: 'scroller' }, list);
    main.replaceChildren(...[
      topbar(c.title,
        c.access < 3 ? h('span', { class: 'pill lilac' }, tr('Shared by {0}', c.ownerName)) : null,
        pick,
        c.access === 3 && !c.temporary ? h('button', { class: 'btn ghost icon', 'aria-label': 'Share', title: 'Share', onclick: () => shareDialog(c) }, icon('share')) : null,
        h('button', { class: 'btn ghost icon', 'aria-label': 'Chat options', title: 'Chat options', onclick: () => chatMenu(c) }, icon('dots'))),
      projectPill(c),
      scroller,
      c.temporary ? h('div', { class: 'temp-banner' }, icon('ghost'), h('span', { class: 'grow' }, 'Temporary chat: it’s deleted when you leave it.'),
        h('button', { class: 'btn small', onclick: safe(async () => { state.chat = await api('PATCH', '/api/chats/' + c.id, { temporary: false }); drawChat(); refreshChats(); toast('Kept: it’s in your chats now', 'good'); }) }, 'Keep it')) : null,
      composer(!canWrite)].filter(Boolean));
    state.messages.forEach((m) => list.append(msgEl(m)));
    if (!state.messages.length) list.append(h('div', { class: 'empty' }, h('img', { src: 'icon.svg', alt: '' }), h('p', {}, 'Say hello!')));
    const mine = replies.get(c.id); // still being written: it carries on where it is now
    if (mine) { list.querySelector('.empty')?.remove(); mine.show(); }
    scrollDown(true);
  }
  function scrollDown(force) {
    const s = $('#scroller');
    if (!s) return;
    if (force || s.scrollHeight - s.scrollTop - s.clientHeight < 160) s.scrollTop = s.scrollHeight;
  }

  // Keep the answer selectable and independent of tool metadata. Rebuild
  // tool controls only when their state changes, never for every token.
  function renderTools(el, tools, chatId, live) {
    const pending = tools.filter((t) => t.status === 'asking' || t.status === 'running');
    const finished = tools.filter((t) => !pending.includes(t));
    const open = !!el.querySelector('.tool-history[open]');
    el.replaceChildren(...pending.map((t) => toolCard(t, chatId, live)));
    if (finished.length) {
      el.append(h('details', { class: 'tool-history', open },
        h('summary', {}, tr('Tool details ({0})', finished.length)),
        finished.map((t) => toolCard(t, chatId, false))));
    }
  }
  // Older versions sometimes saved tool calls without any final text.
  // Show a short plain-text result as such, never as model-authored Markdown.
  function writtenReply(m, body, tools) {
    const words = m.content?.trim() ? m.content : (m.parts || []).filter((p) => p.type === 'text').map((p) => p.text).join('').trim();
    if (words) { renderMD(body, words); return words; }
    const result = tools.filter((t) => t.status === 'done').map((t) => t.result?.trim())
      .find((s) => s && s.length <= 600 && !/^[{[<]/.test(s));
    body.textContent = result ? 'Saved tool result — ' + result : 'No written answer was saved.' + (tools.length ? ' You can review the tool details below.' : '');
    return body.textContent;
  }
  const TOOL_STATUS = { asking: 'Waiting for your OK', running: 'Working…', done: 'Done', error: 'Didn’t work', denied: 'Not allowed' };
  function toolCard(t, chatId, live) {
    const pretty = (s) => { try { const o = JSON.parse(s || '{}'); return Object.keys(o).length ? JSON.stringify(o, null, 2) : '(nothing)'; } catch (_) { return s; } };
    const name = (t.tool || t.name || '').replace(/[_-]+/g, ' ');
    const kids = [
      h('summary', {}, icon('tool'), h('span', { class: 'tool-name' }, t.server ? h('b', {}, t.server + ' · ') : null, name),
        h('span', { class: 'tool-status' }, t.status === 'running' ? h('span', { class: 'dots' }, h('i'), h('i'), h('i')) : null, TOOL_STATUS[t.status] || t.status)),
      h('div', { class: 'tool-label' }, 'Asked for'), h('pre', {}, pretty(t.args)),
    ];
    if (t.result && t.status !== 'asking') {
      const r = t.result.length > 6000 ? t.result.slice(0, 6000) + '\n…' : t.result;
      kids.push(h('div', { class: 'tool-label' }, t.status === 'done' ? 'Got back' : 'What happened'), h('pre', {}, r));
    }
    if (t.status === 'asking' && live && chatId) {
      const decide = (decision) => safe(async (e) => {
        const buttons = [...e.target.closest('.tool-ask').querySelectorAll('button')];
        buttons.forEach((b) => (b.disabled = true));
        try {
          await api('POST', '/api/chats/' + chatId + '/tools/' + encodeURIComponent(t.id), { decision });
        } catch (err) { buttons.forEach((b) => (b.disabled = false)); throw err; } // the answer didn't arrive: let them try again
        if (decision === 'always') loadTools();
      });
      kids.push(h('div', { class: 'tool-ask' },
        h('p', {}, 'Let the model use ', h('b', {}, name), t.server ? tr(' from {0}', t.server) : '', ' with these settings?'),
        h('div', { class: 'row' },
          h('button', { class: 'btn primary small', onclick: decide('once') }, icon('check'), 'Allow once'),
          h('button', { class: 'btn small', onclick: decide('always') }, 'Always allow'),
          h('button', { class: 'btn ghost small', onclick: decide('deny') }, 'Don’t allow'))));
    }
    return h('details', { class: 'tool-card ' + t.status, open: t.status === 'asking' }, ...kids);
  }

  // Per-page measurements include the connection, model load, and tool time.
  const replyTimes = new Map();
  function replyStats(m) {
    const stats = [];
    if (replyTimes.has(m.id)) stats.push(tr('{0} s to first text', replyTimes.get(m.id)));
    if (m.tokens) stats.push(tr('{0} tokens', m.tokens));
    if (m.tps) stats.push(tr('{0} tokens/s', m.tps.toFixed(1)));
    return stats.length ? h('span', { class: 'stats' }, stats.join(' · ')) : null;
  }

  function msgEl(m) {
    const mine = m.role === 'user' && m.userId === state.user.id;
    if (m.role === 'user') {
      return h('div', { class: 'msg user' + (mine ? '' : ' other'), 'data-id': m.id },
        h('div', { class: 'meta' }, mine ? null : h('b', {}, m.author || tr('Someone else'))),
        h('div', { class: 'bubble' }, (m.images || []).map((src) => h('img', { src, alt: 'Attached picture' })), fileCards(m), messageBody(m.content)),
        state.chat && !writingHere() ? h('div', { class: 'tools' },
          state.chat.access >= 2 && !m.files?.length ? h('button', { class: 'btn ghost small', title: 'Edit and resend', 'aria-label': 'Edit and resend', onclick: () => editMessage(m) }, icon('edit')) : null,
          h('button', { class: 'btn ghost small', title: 'Copy', 'aria-label': 'Copy', onclick: () => copyText(m.content) }, icon('copy')),
          h('button', { class: 'btn ghost small', title: 'Branch: a new chat with everything up to here', 'aria-label': 'Branch from here', onclick: () => branchFrom(m) }, icon('branch'))) : null);
    }
    const body = h('div', { class: 'md' });
    const tools = (m.parts || []).filter((p) => p.type === 'tool' && p.tool).map((p) => p.tool);
    const onlyPicture = isPicture(m) && !m.content?.trim();
    const words = onlyPicture ? '' : writtenReply(m, body, tools);
    const cited = citeSources(body, m.sources);
    const model = state.models.find((x) => x.id === m.model);
    const bubble = h('div', { class: 'bubble' });
    if (m.reasoning) bubble.append(h('details', { class: 'thinking' }, h('summary', {}, isReport(m) ? tr('🔎 How it was researched') : '💭 Thought it through'), h('div', {}, m.reasoning)));
    if (!onlyPicture) bubble.append(body);
    (m.images || []).forEach((src, i) => { if (src.startsWith('data:image/')) bubble.append(madePicture(m, src, i)); });
    bubble.append(...fileCards(m, true));
    const srcList = sourcesList(m.sources, cited);
    if (srcList) bubble.append(srcList);
    if (tools.length) {
      const details = h('div');
      renderTools(details, tools, null, false);
      bubble.append(details);
    }
    const cut = cutNote(m);
    if (cut) bubble.append(cut);
    return h('div', { class: 'msg assistant', 'data-id': m.id },
      h('div', { class: 'meta' }, h('b', {}, model ? model.name : (m.model || 'Assistant'))),
      bubble,
      h('div', { class: 'row' },
        h('div', { class: 'tools' },
          onlyPicture ? null : h('button', { class: 'btn ghost small', title: 'Copy', onclick: () => copyText(words) }, icon('copy')),
          onlyPicture || !words.trim() ? null : listen.button('btn ghost small', 'Listen to it', () => ({ title: listenTitle(words), text: words, source: state.chat?.title || '' })),
          state.chat && state.chat.access >= 2 ? h('button', { class: 'btn ghost small', title: 'Try again', 'aria-label': 'Try again', onclick: () => regenerate(m) }, icon('redo')) : null,
          state.chat && m.id ? h('button', { class: 'btn ghost small', title: 'Branch: a new chat with everything up to here', 'aria-label': 'Branch from here', onclick: () => branchFrom(m) }, icon('branch')) : null),
        replyStats(m)));
  }
  // A reply's own heading, or the chat it's in, is what it's called on the Listen page.
  const listenTitle = (words) => (/^#{1,2} +(.+)$/m.exec(words.slice(0, 400)) || [])[1]?.replace(/[*_`]/g, '') || state.chat?.title || '';
  // Copies text. The clipboard API only exists on secure pages (https or this computer), so the
  // phone app reaching CoffeeTalk over plain http (home Wi-Fi, Tailscale) falls back to the old way.
  function clip(text) {
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text).catch(() => oldCopy(text));
    return oldCopy(text);
  }
  function oldCopy(text) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.cssText = 'position:fixed;top:0;left:0;opacity:0;pointer-events:none';
    const keep = document.activeElement;
    document.body.append(ta);
    ta.select();
    ta.setSelectionRange(0, text.length);
    let ok;
    try { ok = document.execCommand('copy'); } catch { ok = false; }
    ta.remove();
    if (keep && keep.focus) keep.focus({ preventScroll: true });
    return ok ? Promise.resolve() : Promise.reject(new Error('copy failed'));
  }
  const copyText = (t) => clip(t).then(() => toast('Copied', 'good'), () => toast('Couldn’t copy that', 'err'));

  async function editMessage(m) {
    const text = await promptDialog('Edit message', m.content, true);
    if (text === null) return;
    // A message that got a picture asks for one again.
    const next = state.messages[state.messages.findIndex((x) => x.id === m.id) + 1];
    const picture = isPicture(next) ? { shape: shapeLike(next) } : null;
    if (picture && !text.trim()) { toast('Describe the picture first.', 'err'); return; }
    if (!picture && !(await okToSend())) return;
    const research = !!next && isReport(next);
    const id = state.chat.id;
    await api('POST', '/api/chats/' + id + '/truncate', { fromId: m.id });
    if (state.chat?.id !== id) return; // another chat was opened meanwhile
    state.messages = state.messages.filter((x) => x.id < m.id);
    drawChat();
    sendMessage(text, m.images || [], false, { research, picture });
  }
  // A copy of the chat up to this message, to try another direction without losing this one.
  async function branchFrom(m) {
    try {
      const c = await api('POST', '/api/chats/' + state.chat.id + '/branch', { upToId: m.id });
      state.chats.unshift(c);
      location.hash = '#/c/' + c.id;
      toast('Branched into a new chat', 'good');
    } catch (e) { toast(e.message, 'err'); }
  }
  async function regenerate(m) {
    const picture = isPicture(m) ? { shape: shapeLike(m) } : null;
    if (!picture && !(await okToSend())) return;
    const id = state.chat.id;
    await api('POST', '/api/chats/' + id + '/truncate', { fromId: m.id });
    if (state.chat?.id !== id) return; // another chat was opened meanwhile
    state.messages = state.messages.filter((x) => x.id < m.id);
    drawChat();
    sendMessage('', [], true, { research: isReport(m), picture });
  }

  // The replies this page asked for that are still being written, by chat. Each goes on whatever is on
  // screen (another chat, Models, Settings), and is shown again when its chat is opened.
  const replies = new Map();
  const writingHere = () => !!state.chat && replies.has(state.chat.id);
  // Sends a message in the open chat, or in opts.chat.
  async function sendMessage(text, images, regenerate, opts = {}) {
    const chat = opts.chat || state.chat;
    const here = () => state.chat?.id === chat.id;
    let final = null, dropped = false, answered = false, cutShort = false;
    const startedAt = performance.now();
    let firstText = null;
    const ctrl = new AbortController();
    const reply = { ctrl, messageId: 0, resume: null, show: null, left: false };
    replies.set(chat.id, reply);
    setSendButton();
    renderChatList();
    document.querySelectorAll('.model-bar').forEach(drawModelBar);
    if (here()) $('#msgs')?.querySelector('.empty')?.remove();
    // A placeholder reply that fills in as words arrive.
    const metaModel = opts.model || chat.model;
    const meta = h('div', { class: 'meta' }, h('b', {}, opts.picture ? state.pics?.model || 'Assistant' : (findModel(metaModel) || {}).name || 'Assistant'));
    const statusLine = h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, opts.picture ? 'Getting ready to draw…' : 'Thinking…'));
    const thinkBox = h('div');
    const think = h('details', { class: 'thinking', open: !!opts.research, style: { display: 'none' } }, h('summary', {}, opts.research ? tr('🔎 Researching…') : '💭 Thinking…'), thinkBox);
    const body = h('div', { class: 'md' });
    const details = h('div');
    const pending = h('div', { class: 'msg assistant' }, meta, h('div', { class: 'bubble' }, think, statusLine, body, details));
    let content = '', reasoning = '', drawQueued = false, liveSources = [];
    const tools = new Map();
    const addPending = () => { if (here() && !pending.isConnected) $('#msgs')?.append(pending); };
    const paint = () => {
      renderMD(body, content, true);
      citeSources(body, liveSources);
      thinkBox.textContent = reasoning;
    };
    const draw = () => {
      if (drawQueued || !here()) return; // drawn when its chat is opened again
      drawQueued = true;
      requestAnimationFrame(() => {
        drawQueued = false;
        if (!here()) return;
        paint(); scrollDown();
      });
    };
    reply.show = () => { addPending(); paint(); };
    if (regenerate) addPending();
    phoneReply(true);
    try {
      await modelSaved;
      const sendModel = opts.model || (findModel(chat.model) ? undefined : currentModelId());
      const res = await fetch('/api/chats/' + chat.id + '/messages', {
        method: 'POST', credentials: 'same-origin', signal: ctrl.signal,
        headers: { 'Content-Type': 'application/json', 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId },
        // A chat whose model was deleted goes on with the one shown instead.
        body: JSON.stringify({ content: text, images, regenerate, continue: !!opts.continueOf, research: !!opts.research, model: sendModel, voice: !!opts.voice, whisper: !!opts.whisper, tools: toolsOn(), picture: opts.picture || undefined }),
      });
      if (!res.ok) { const d = await res.json().catch(() => ({})); throw new ApiError(d.error || res.statusText, res.status); }
      answered = true; // the computer has the message now
      const reader = res.body.getReader();
      // A suspended WebView can leave read() pending forever. On return,
      // detach only this reader and follow the saved/live reply. Never resend.
      if (!opts.voice) reply.resume = () => { if (!final) reader.cancel().catch(() => {}); };
      const dec = new TextDecoder();
      let buf = '';
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        buf += dec.decode(value, { stream: true });
        let i;
        while ((i = buf.indexOf('\n\n')) >= 0) {
          const chunk = buf.slice(0, i); buf = buf.slice(i + 2);
          const line = chunk.split('\n').find((l) => l.startsWith('data:'));
          if (!line) continue;
          const ev = JSON.parse(line.slice(5));
          if (ev.type === 'delta' && firstText === null && !opts.continueOf && ev.text.trim()) firstText = ((performance.now() - startedAt) / 1000).toFixed(1);
          if (ev.type === 'delta' && opts.onDelta) opts.onDelta(ev.text);
          if (ev.type === 'done') {
            final = ev.message;
            if (firstText !== null) {
              replyTimes.set(final.id, firstText);
              if (replyTimes.size > 100) replyTimes.delete(replyTimes.keys().next().value);
            }
          }
          if (ev.type === 'error' && opts.onError) opts.onError(ev.text);
          switch (ev.type) {
            case 'user':
              newsIn(chat.id);
              if (!here()) break;
              if (!state.messages.some((m) => m.id === ev.message.id)) {
                state.messages.push(ev.message);
                if (pending.isConnected) pending.before(msgEl(ev.message)); else $('#msgs')?.append(msgEl(ev.message));
              }
              addPending(); scrollDown(true); break;
            case 'status': statusLine.style.display = ''; statusLine.lastChild.textContent = ev.text; break;
            case 'start': if (ev.message) { reply.messageId = ev.message.id; if (here()) dropMessage(ev.message.id); } statusLine.lastChild.textContent = 'Thinking…'; liveSources = (ev.message && ev.message.sources) || []; break;
            case 'reasoning': reasoning += ev.text; think.style.display = ''; statusLine.style.display = 'none'; draw(); break;
            // Words written just before a tool call were the model thinking out loud: they move
            // to the thinking (a reasoning event follows), so the reply is only the written answer.
            case 'aside': if (content.endsWith(ev.text)) content = content.slice(0, -ev.text.length); draw(); break;
            case 'delta': {
              if (opts.research && !content) think.open = false; // the report itself, from here on
              content += ev.text; statusLine.style.display = 'none'; think.firstChild.textContent = opts.research ? tr('🔎 How it was researched') : '💭 Thought it through';
              draw(); break;
            }
            case 'tool': {
              tools.set(ev.tool.id, ev.tool);
              renderTools(details, [...tools.values()], chat.id, true);
              statusLine.style.display = ['asking', 'running'].includes(ev.tool.status) ? 'none' : '';
              statusLine.lastChild.textContent = 'Writing the answer…';
              if (ev.tool.status === 'asking') toast(here() ? 'CoffeeTalk wants to use a tool. Check the chat to allow it.' : tr('A reply is waiting: CoffeeTalk wants to use a tool. Open the chat “{0}” to allow it.', chat.title), 'good');
              draw(); break;
            }
            case 'done':
              newsIn(chat.id);
              if (ev.text) chat.title = ev.text;
              if (!here()) break;
              if (!state.messages.some((m) => m.id === ev.message.id)) state.messages.push(ev.message);
              pending.replaceWith(msgEl(ev.message));
              if (ev.text && ($('.topbar .title')?.textContent !== ev.text)) { state.chat.title = ev.text; $('.topbar .title') && ($('.topbar .title').textContent = ev.text); }
              break;
            case 'error': throw new ApiError(ev.text, 500);
          }
        }
      }
      // The connection ended without the finished reply: the app was in the background, or the
      // network dropped. The computer is still writing it.
      if (!final) dropped = true;
    } catch (e) {
      if (e.fromServer) {
        statusLine.style.display = 'none';
        body.append(h('div', { class: 'callout', style: { marginTop: '.5em' } }, h('b', {}, 'Something went wrong: '), e.message));
        if (!reply.left) toast(here() ? e.message : tr('“{0}”: {1}', chat.title, e.message), 'err');
      } else if (e.name !== 'AbortError' || document.hidden) {
        dropped = true; // not a problem: see below
      } else cutShort = true;
      if (dropped && !answered && !document.hidden && !reply.left) {
        // It may never have reached the computer: check below, and give the words back if not.
        toast('Couldn’t reach CoffeeTalk. Check the connection and try again.', 'err');
      }
    } finally {
      if (replies.get(chat.id) === reply) replies.delete(chat.id);
      newsIn(chat.id);
      // Carry on following the reply live, as written on the computer, instead of an error.
      if ((dropped || cutShort) && !reply.left) adopted.add(chat.id);
      phoneRest();
      setSendButton();
      pollModels(true).catch(() => {});
      if ((here() || dropped || cutShort) && !reply.left) {
        const d = await fetchChat(chat.id).catch((e) => { if (e.fromServer) adopted.delete(chat.id); return null; });
        if (d && !d.live) adopted.delete(chat.id);
        // The message never arrived: put the words and pictures back so nothing's lost.
        const last = d && d.messages.filter((m) => m.role === 'user').pop();
        const giveBack = d && dropped && !answered && !regenerate && (text || images.length) && (!last || last.content !== text);
        if (d && here() && !writingHere()) {
          if (giveBack && images.length && !state.attachments.length) state.attachments = images.slice();
          if (giveBack && opts.picture) state.picture = { ...opts.picture };
          showChatData(d);
          const ta = $('.composer textarea');
          if (giveBack && text && ta && !ta.value) { ta.value = text; ta.dispatchEvent(new Event('input')); }
        } else if (giveBack) {
          // Its chat isn't open: the message waits there, and goes when the chat is opened.
          (state.queue[chat.id] ||= []).unshift({ text, images, research: !!opts.research, picture: opts.picture });
          saveQueue();
        } else if (!d && dropped && answered && here()) {
          // Not reachable right now; live sync catches up when the connection is back.
          phoneReply(false);
          statusLine.style.display = '';
          statusLine.lastChild.textContent = 'Still writing on the computer. Reconnecting…';
        }
        phoneRest();
      }
      if (final) sendQueuedAway(chat.id);
      refreshChats();
      refreshModels().catch(() => {});
    }
    return final;
  }

  // ---------- live sync ----------
  // Every page signed in to this account keeps one connection to CoffeeTalk open. Chats, messages
  // and replies being written on the computer, the phone or a browser show up everywhere at once.
  const LIVE_TITLES = { on: 'Live: changes on your other devices show up here straight away', wait: 'Reconnecting…', off: 'Not connected' };
  let events = null, liveState = 'off', syncTimer = null, hiddenAt = 0, helloCount = 0;
  let watching = null; // a reply another device is waiting on, in the open chat
  // Chats with a reply this page asked for whose connection dropped (the app went to the background),
  // or that has none (a recording): it's followed live like one from another device, until it's done.
  const adopted = new Set();
  function setLiveState(v) {
    liveState = v;
    const d = $('#live-dot');
    if (d) { d.className = 'live-dot ' + v; d.title = LIVE_TITLES[v]; d.setAttribute('aria-label', LIVE_TITLES[v]); }
  }
  function stopSync() {
    if (events) events.close();
    events = null;
    clearTimeout(syncTimer);
    setLiveState('off');
  }
  function startSync() {
    stopSync();
    if (!window.EventSource || !state.user) return;
    helloCount = 0;
    const es = new EventSource('/api/events');
    events = es;
    es.onmessage = (m) => { let ev; try { ev = JSON.parse(m.data); } catch (_) { return; } onSync(ev); };
    es.onerror = () => {
      if (events !== es) return;
      setLiveState('wait'); // the browser tries again by itself every few seconds
      if (es.readyState === EventSource.CLOSED) {
        // Refused outright: signed out, or CoffeeTalk restarted. Check, then start again.
        clearTimeout(syncTimer);
        syncTimer = setTimeout(() => { api('GET', '/api/me').then(() => { if (events === es) startSync(); }).catch(() => {}); }, 4000);
      }
    };
  }
  let chatsQueued = false;
  function chatsChanged() {
    if (chatsQueued) return;
    chatsQueued = true;
    setTimeout(() => { chatsQueued = false; refreshChats().catch(() => {}); }, 300);
  }
  // Loads the open chat again (after missing something, or a change made elsewhere).
  async function reloadChat() {
    const c = state.chat;
    if (!c || writingHere()) return;
    const d = await fetchChat(c.id).catch(() => null);
    if (!d || state.chat !== c || writingHere()) return;
    const s = $('#scroller');
    const atBottom = !s || s.scrollHeight - s.scrollTop - s.clientHeight < 160;
    const top = s ? s.scrollTop : 0;
    showChatData(d);
    if (!atBottom && $('#scroller')) $('#scroller').scrollTop = top;
  }
  const viewing = (chatId) => state.chat && state.chat.id === chatId && (location.hash || '').startsWith('#/c/');
  function onSync(ev) {
    switch (ev.type) {
      case 'hello':
        setLiveState('on');
        for (const id of adopted) if (!(ev.live || []).includes(id)) adopted.delete(id); // finished meanwhile
        phoneRest();
        // Back after a gap: catch up on anything missed.
        if (helloCount++ > 0) { chatsChanged(); reloadChat(); pollModels(true).catch(() => {}); refreshCards().catch(() => {}); study.changed({}); listen.onSync(); }
        return;
      case 'chats': chatsChanged(); return;
      case 'tasks': drawTasks().catch(() => {}); return;
      case 'task': taskFinished(ev); return;
      case 'study': study.changed(ev, ev.origin === clientId); return;
      case 'audio': listen.onSync(); return;
      case 'models': pollModels(true).catch(() => {}); return;
      case 'cards': if (ev.origin !== clientId) refreshCards().then(() => $('.cards-dlg')?._draw()).catch(() => {}); return;
      case 'assistants': api('GET', '/api/assistants').then((a) => { state.assistants = a; }).catch(() => {}); return;
      case 'memory': memoryChanged(ev); return;
      case 'linked':
        toast('📱 ' + (ev.text || 'A phone') + ' is now linked to your account', 'good');
        if (window.kpLinked) window.kpLinked(ev.text);
        return;
    }
    const over = ev.type === 'reply' && ['done', 'error', 'end'].includes(ev.kind);
    if (over || ev.type === 'message') newsIn(ev.chatId);
    const followed = adopted.has(ev.chatId);
    if (over && followed && !replies.has(ev.chatId)) {
      adopted.delete(ev.chatId);
      phoneRest();
      if (ev.kind === 'done') sendQueuedAway(ev.chatId);
    }
    if ((ev.origin === clientId && !followed) || !viewing(ev.chatId) || writingHere()) return;
    if (ev.type === 'chat') {
      if (ev.deleted) { watching = null; toast('This chat was deleted on another device.', 'err'); location.hash = '#/'; return; }
      reloadChat();
    } else if (ev.type === 'message') {
      if (state.messages.some((m) => m.id === ev.message.id)) return;
      state.messages.push(ev.message);
      $('#msgs')?.querySelector('.empty')?.remove();
      $('#msgs')?.append(msgEl(ev.message));
      scrollDown(true);
    } else if (ev.type === 'reply') {
      watchedEvent(ev);
    }
  }
  // A reply being written on another device: shown word by word, like one written here.
  function watchReply(chatId, model) {
    if (watching && watching.chatId === chatId) return watching;
    const meta = h('div', { class: 'meta' }, h('b', {}, (state.models.find((x) => x.id === model || x.id === state.chat?.model) || {}).name || 'Assistant'),
      adopted.has(chatId) ? null : h('span', { class: 'pill', style: { marginLeft: '.4em' } }, state.chat?.taskId && state.messages.length < 2 ? 'scheduled task' : 'from another device'));
    const statusLine = h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, 'Thinking…'));
    const thinkBox = h('div');
    const think = h('details', { class: 'thinking', style: { display: 'none' } }, h('summary', {}, '💭 Thinking…'), thinkBox);
    const body = h('div', { class: 'md' });
    const details = h('div');
    const el = h('div', { class: 'msg assistant live' }, meta, h('div', { class: 'bubble' }, think, statusLine, body, details));
    $('#msgs')?.querySelector('.empty')?.remove();
    $('#msgs')?.append(el);
    watching = { chatId, messageId: 0, content: '', reasoning: '', tools: [], status: '', el, body, details, toolsDirty: true, think, thinkBox, statusLine, queued: false };
    setSendButton();
    return watching;
  }
  function drawWatched() {
    const w = watching;
    if (!w || w.queued) return;
    w.queued = true;
    requestAnimationFrame(() => {
      w.queued = false;
      if (watching !== w) return;
      if (w.toolsDirty) {
        renderTools(w.details, w.tools.map((t) => t.tool), w.chatId, true);
        w.toolsDirty = false;
      }
      renderMD(w.body, w.content, true);
      const last = w.tools.at(-1)?.tool;
      w.statusLine.style.display = w.status || (!w.content && !w.reasoning && !last) ? '' : 'none';
      w.statusLine.lastChild.textContent = w.status || 'Thinking…';
      if (w.reasoning) {
        const research = w.reasoning.startsWith('🔎 '); // a report being made: its first step is a search
        w.think.style.display = ''; w.thinkBox.textContent = w.reasoning;
        if (w.content) w.think.firstChild.textContent = research ? tr('🔎 How it was researched') : '💭 Thought it through';
        else if (research) w.think.firstChild.textContent = tr('🔎 Researching…');
      }
      scrollDown();
    });
  }
  function endWatching() {
    watching = null;
    setSendButton();
  }
  function watchedEvent(ev) {
    if (ev.kind === 'done') {
      const w = watching, s = $('#scroller');
      const atBottom = s && s.scrollHeight - s.scrollTop - s.clientHeight < 160;
      endWatching();
      if (ev.message && !state.messages.some((m) => m.id === ev.message.id)) state.messages.push(ev.message);
      const el = ev.message ? msgEl(ev.message) : null;
      if (w && w.el.isConnected && el) w.el.replaceWith(el); else if (el) $('#msgs')?.append(el);
      if (ev.title && state.chat && ev.title !== state.chat.title) { state.chat.title = ev.title; const t = $('.topbar .title'); if (t) t.textContent = ev.title; }
      document.querySelectorAll('.model-bar').forEach(drawModelBar); // how full the chat is now
      scrollDown(atBottom);
      return;
    }
    if (ev.kind === 'error' || ev.kind === 'end') { endWatching(); reloadChat(); return; }
    const w = watchReply(ev.chatId, ev.message && ev.message.model);
    const off = ev.offset || 0;
    switch (ev.kind) {
      case 'start': w.status = ''; if (ev.message) { w.messageId = ev.message.id; dropMessage(ev.message.id); } break;
      case 'status': w.status = ev.text || ''; break;
      case 'delta':
        if (off > w.content.length) { reloadChat(); return; } // missed a piece: load it as it stands
        w.content = w.content.slice(0, off) + ev.text; w.status = ''; break;
      case 'aside':
        if (off > w.content.length) { reloadChat(); return; }
        w.content = w.content.slice(0, off); break;
      case 'reasoning':
        if (off > w.reasoning.length) { reloadChat(); return; }
        w.reasoning = w.reasoning.slice(0, off) + ev.text; w.status = ''; break;
      case 'tool': {
        w.toolsDirty = true;
        w.status = ['asking', 'running'].includes(ev.tool.tool.status) ? '' : 'Writing the answer…';
        const at = w.tools.findIndex((t) => t.tool.id === ev.tool.tool.id);
        if (at >= 0) w.tools[at] = ev.tool; else w.tools.push(ev.tool);
        if (ev.tool.tool.status === 'asking') toast('CoffeeTalk wants to use a tool. Check the chat to allow it.', 'good');
        break;
      }
    }
    drawWatched();
  }
  // Coming back to the page (the phone app back from another app, a window restored): the connection
  // may have been cut while it was away, so reconnect and catch up on what happened meanwhile, like
  // a reply that went on being written on the computer.
  function catchUp() {
    if (!state.user) return;
    // Coming back after a while is opening CoffeeTalk again; a quick look at another app isn't.
    if (hiddenAt && Date.now() - hiddenAt > 5 * 60000) changeCards(true);
    if (!events || events.readyState !== EventSource.OPEN || Date.now() - hiddenAt > 5000) startSync();
    pollModels(true).catch(() => {});
    chatsChanged();
    reloadChat();
  }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) { hiddenAt = Date.now(); return; }
    if (hiddenAt) { catchUp(); hiddenAt = 0; }
  });
  // The phone app says so itself when it goes to the background and comes back.
  let phonePaused = false;
  window.kaffepratPaused = () => { phonePaused = true; hiddenAt = Date.now(); };
  window.kaffepratResumed = () => {
    if (phonePaused) replies.forEach((r) => r.resume?.());
    phonePaused = false;
    if (hiddenAt) { catchUp(); hiddenAt = 0; }
  };
  window.addEventListener('online', () => { if (state.user) catchUp(); });

  // ---------- right-click menu (the Windows app) ----------
  // The Windows app's window has no browser around it, so CoffeeTalk brings the usual right-click
  // menu: Cut, Copy, Paste and Select all. Shift + right-click shows the built-in one instead
  // (with spelling suggestions). In a browser, the browser's own menu is used.
  const inWindowsApp = () => typeof window.kaffepratShow === 'function';
  let ctxMenu = null;
  function closeMenu() { if (ctxMenu) { ctxMenu.remove(); ctxMenu = null; } }
  function textField(el) {
    const f = el && el.closest ? el.closest('textarea, input, [contenteditable="true"], [contenteditable=""]') : null;
    if (!f || (f.tagName === 'INPUT' && !/^(text|search|email|url|tel|password|number)$/i.test(f.type || 'text'))) return null;
    return f;
  }
  function selectAllIn(field, target) {
    if (field) { field.focus(); if (field.select) field.select(); else document.execCommand('selectAll'); return; }
    // The words of the message that was right-clicked, or else the whole page's main part.
    const area = target.closest('.msg .md, .msg details.thinking > div, .msg .bubble') || $('#msgs') || $('#main') || document.body;
    const r = document.createRange();
    r.selectNodeContents(area);
    const sel = window.getSelection();
    sel.removeAllRanges(); sel.addRange(r);
  }
  function showMenu(x, y, items) {
    closeMenu();
    const buttons = [];
    ctxMenu = h('div', { class: 'ctx-menu', role: 'menu' }, items.map((it) => {
      if (!it) return h('div', { class: 'ctx-sep', role: 'separator' });
      const [label, keys, enabled, run] = it;
      const b = h('button', { type: 'button', role: 'menuitem', disabled: !enabled }, h('span', {}, label), keys ? h('span', { class: 'keys' }, keys) : null);
      // mousedown would move the focus (and the selection) away from what was right-clicked.
      b.addEventListener('mousedown', (e) => e.preventDefault());
      b.addEventListener('click', () => { closeMenu(); Promise.resolve().then(run).catch((e) => toast(e.message || 'That didn’t work', 'err')); });
      if (enabled) buttons.push(b);
      return b;
    }));
    ctxMenu.addEventListener('keydown', (e) => {
      const i = buttons.indexOf(document.activeElement);
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        const n = buttons.length;
        buttons[(i + (e.key === 'ArrowDown' ? 1 : n - 1) + n) % n]?.focus();
      } else if (e.key === 'Escape') { e.preventDefault(); closeMenu(); }
    });
    document.body.append(ctxMenu);
    const w = ctxMenu.offsetWidth, hgt = ctxMenu.offsetHeight;
    ctxMenu.style.left = Math.max(4, Math.min(x, innerWidth - w - 4)) + 'px';
    ctxMenu.style.top = Math.max(4, Math.min(y, innerHeight - hgt - 4)) + 'px';
  }
  document.addEventListener('contextmenu', (e) => {
    if (!inWindowsApp() || e.shiftKey) return;
    e.preventDefault();
    const field = textField(e.target);
    const sel = window.getSelection();
    let chosen = '', start = 0, end = 0;
    if (field && 'selectionStart' in field && field.selectionStart !== null) {
      start = field.selectionStart; end = field.selectionEnd;
      chosen = field.value.slice(start, end);
    } else if (sel && !sel.isCollapsed) chosen = sel.toString();
    const secret = field && field.type === 'password';
    const canEdit = !!field && !field.readOnly && !field.disabled;
    const restore = () => { field.focus(); if (field.setSelectionRange) field.setSelectionRange(start, end); };
    const link = e.target.closest && e.target.closest('a[href]');
    const items = [
      ['Cut', 'Ctrl+X', canEdit && !secret && chosen !== '', async () => {
        await clip(chosen);
        restore(); document.execCommand('delete');
      }],
      ['Copy', 'Ctrl+C', !secret && chosen !== '', () => clip(chosen)],
      ['Paste', 'Ctrl+V', canEdit, async () => {
        const text = await navigator.clipboard.readText();
        restore(); document.execCommand('insertText', false, text);
      }],
      null,
      ['Select all', 'Ctrl+A', true, () => selectAllIn(field, e.target)],
    ];
    if (link) items.unshift(['Copy link address', '', true, () => clip(link.href)], null);
    showMenu(e.clientX, e.clientY, items);
  });
  ['mousedown', 'wheel', 'resize', 'blur'].forEach((ev) => window.addEventListener(ev, (e) => {
    if (ctxMenu && !(e.target instanceof Node && ctxMenu.contains(e.target))) closeMenu();
  }, true));
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeMenu(); });

  // ---------- voice ----------
  const voicePref = (k, d) => { const v = localStorage.getItem('kp_' + k); return v === null ? d : v; };
  const setVoicePref = (k, v) => localStorage.setItem('kp_' + k, String(v));
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

  // Checks the microphone and the speech engine, and explains what's missing.
  async function voiceReady() {
    if (!window.KPVoice || !KPVoice.canTalk()) {
      dialog(h('h2', {}, '🎙️ Microphone not available here'),
        h('p', {}, 'Browsers only let pages use the microphone on https addresses or on the computer running CoffeeTalk. Use the CoffeeTalk app on Windows or Android, or connect through an https address (your Tailscale or Cloudflare one).'));
      return false;
    }
    return !!(await speechReady('🎙️ Voice needs one more step'));
  }
  // The speech engine's status if it's ready to use; otherwise says what's missing.
  async function speechReady(title) {
    const vs = await api('GET', '/api/voice').catch(() => ({ ready: false }));
    if (!vs.ready) {
      dialog(h('h2', {}, title),
        h('p', {}, 'CoffeeTalk turns speech into text right on your own computer, so nothing you say leaves your devices. It needs a speech model first.'),
        state.user.isAdmin ? h('a', { class: 'btn primary', href: '#/settings/voice', onclick: () => document.querySelector('dialog[open]')?.close() }, 'Set up voice') : h('p', { class: 'hint' }, 'Ask the admin to set it up in Settings → Voice.'));
      return null;
    }
    return vs;
  }

  let voiceOpen = false;
  // A spoken conversation with Pip (or the classic orb): voice commands, smart routing,
  // reply modes (out loud, whisper, headphones-only, silent), Roundtable/Debate aloud, and headphone barge-in.
  async function voiceMode() {
    if (voiceOpen) return;
    if (!state.models.length && !cloudModels().length) { toast('Download a model or set up a cloud provider first.', 'err'); return; }
    listen.pause();
    voiceOpen = true; // before waiting, so a double tap doesn't open two
    let ready = false;
    try { ready = await voiceReady(); } finally { voiceOpen = ready; }
    if (!ready) return;
    KPVoice.pauseWake();
    const keep = KPVoice.listen(() => {}); // keep the microphone open between turns
    const prevFocus = document.activeElement;
    const shell = $('#shell');
    if (shell) shell.inert = true;

    const ctrl = { active: true, rec: null, speaker: null, interrupt: false, skipSpeaker: false, streamCtrl: null, chatId: '' };
    const stopTalking = () => {
      const r = replies.get(ctrl.chatId);
      if (r) { r.ctrl.abort(); stopReply(ctrl.chatId); }
      if (ctrl.streamCtrl) { ctrl.streamCtrl.abort(); ctrl.streamCtrl = null; }
    };

    const usePip = !!window.KPPip && voicePref('visual', 'pip') !== 'orb';
    const pip = usePip ? KPPip.create({ mood: 'wake', size: 184 }) : null;
    const orb = usePip
      ? h('button', { class: 'pip-btn', type: 'button', 'aria-label': 'Tap Pip to interrupt or talk' }, pip.svg)
      : h('button', { class: 'orb', type: 'button', 'aria-label': 'Tap to interrupt or talk' }, h('span', { class: 'orb-core' }));
    const setLevel = (l) => { if (pip) pip.setLevel(l); else orb.style.setProperty('--lvl', l.toFixed(2)); };

    const modelEl = h('div', { class: 'voice-model' }, (findModel(currentModelId()) || state.models[0] || cloudModels()[0] || { name: 'CoffeeTalk' }).name);
    const routeEl = h('div', { class: 'voice-route' });
    const statusEl = h('div', { class: 'voice-status', 'aria-live': 'polite' }, 'Listening…');
    const youEl = h('div', { class: 'voice-you' });
    const replyEl = h('div', { class: 'voice-reply' });
    const skipBtn = h('button', { class: 'voice-pill', type: 'button', style: { display: 'none' }, onclick: () => { ctrl.skipSpeaker = true; KPVoice.stopSpeaking(); } }, 'Skip speaker');

    const REPLY_MODES = [['normal', 'Out loud'], ['whisper', 'Whisper'], ['headphones', 'Headphones'], ['silent', 'Silent']];
    const modeBar = h('div', { class: 'voice-bar', role: 'group', 'aria-label': 'Reply mode' });
    const drawModes = () => {
      const cur = KPVoice.replyMode();
      const still = localStorage.getItem('kp_stillPip') === '1';
      modeBar.replaceChildren(
        ...REPLY_MODES.map(([id, label]) => h('button', {
          type: 'button',
          class: 'voice-pill' + (cur === id ? ' on' : ''),
          'aria-pressed': String(cur === id),
          onclick: () => { KPVoice.setReplyMode(id); drawModes(); },
        }, label)),
        pip ? h('button', {
          type: 'button',
          class: 'voice-pill',
          onclick: () => {
            const next = localStorage.getItem('kp_stillPip') !== '1';
            localStorage.setItem('kp_stillPip', next ? '1' : '0');
            pip.setStill(next);
            drawModes();
          },
        }, still ? 'Animate Pip' : 'Pause Pip') : null,
        skipBtn,
      );
    };
    drawModes();

    const notifyAndroidState = (mode) => {
      try { window.KaffepratApp?.voiceState?.(mode); } catch (_) { /* older app */ }
    };

    let stopInterruptWatch = () => {};
    const onExternalControl = (e) => {
      const act = e?.detail?.action;
      if (act === 'stop') close();
      else if (act === 'skip') { ctrl.skipSpeaker = true; KPVoice.stopSpeaking(); }
      else if (act === 'cancel') { ctrl.interrupt = true; ctrl.speaker?.stop(); stopTalking(); }
    };
    const onMicStatus = (e) => {
      const d = e?.detail || {};
      if (d.silenced) { setMode('paused', 'Another app is using the microphone'); }
    };
    window.addEventListener('kp-voice-control', onExternalControl);
    window.addEventListener('kp-mic-status', onMicStatus);

    const close = () => {
      if (!ctrl.active) return;
      ctrl.active = false;
      stopInterruptWatch();
      window.removeEventListener('kp-voice-control', onExternalControl);
      window.removeEventListener('kp-mic-status', onMicStatus);
      ctrl.rec && ctrl.rec.abort();
      ctrl.speaker && ctrl.speaker.stop();
      stopTalking();
      pip && pip.destroy();
      overlay.remove();
      if (shell) shell.inert = false;
      if (prevFocus && typeof prevFocus.focus === 'function') prevFocus.focus();
      keep();
      voiceOpen = false;
      notifyAndroidState('idle');
      KPVoice.resumeWake();
    };
    const overlay = h('div', { class: 'voice-overlay', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Voice conversation' },
      h('button', { class: 'btn ghost icon voice-close', type: 'button', 'aria-label': 'End voice conversation', onclick: close }, icon('x')),
      modelEl, routeEl, orb, statusEl, modeBar, youEl, replyEl,
      h('div', { class: 'voice-hint' }, 'Tap to interrupt. Try “whisper mode”, “ask everyone about…”, “debate…”, “what time is it”, or “goodbye”.'));
    document.body.append(overlay);
    orb.focus();

    const setMode = (mode, text) => {
      overlay.dataset.mode = mode;
      statusEl.textContent = text;
      if (pip) pip.setMood(mode === 'idle' ? 'sleeping' : mode);
      notifyAndroidState(mode);
    };
    const interruptNow = () => {
      if (overlay.dataset.mode === 'speaking' || overlay.dataset.mode === 'thinking') {
        ctrl.interrupt = true;
        ctrl.speaker && ctrl.speaker.stop();
        stopTalking();
      } else if (overlay.dataset.mode === 'listening') {
        ctrl.rec && ctrl.rec.abort();
      }
    };
    orb.addEventListener('click', interruptNow);

    const speakOpts = () => ({ rate: Number(voicePref('rate', 1)), voice: voicePref('voice', ''), replyMode: KPVoice.replyMode() });
    const speakText = async (msg, who = '') => {
      replyEl.textContent = msg;
      if (!KPVoice.shouldSpeak()) {
        setMode('happy', 'Done');
        await sleep(1200);
        return;
      }
      setMode('speaking', 'Speaking…');
      if (who) KPVoice.cue('ok', who);
      stopInterruptWatch = KPVoice.watchInterrupt(interruptNow);
      try { await KPVoice.speak(msg, speakOpts()); } finally { stopInterruptWatch(); stopInterruptWatch = () => {}; }
    };

    const langCode = () => (window.KPI18N && KPI18N.lang === 'es' ? 'es' : 'en');
    const modelForTarget = (target) => {
      if (target === 'local') return (chatModels()[0] || {}).id || '';
      if (target.startsWith('assistant:')) {
        const a = state.assistants.find((x) => 'assistant:' + x.id === target);
        return (a && a.model) || (chatModels()[0] || {}).id || '';
      }
      const p = (state.cloud?.providers || []).find((x) => x.id === target && x.ready);
      if (p) return 'cloud:' + p.id + ':' + p.model;
      return '';
    };

    let quietTurns = 0, lastQuestion = '', lastReply = '', pendingTarget = '', lastRoundtable = null;
    KPVoice.cue('wake');
    try {
      while (ctrl.active) {
        ctrl.interrupt = false;
        ctrl.skipSpeaker = false;
        skipBtn.style.display = 'none';
        setMode('listening', pendingTarget ? tr('Listening for {0}…', pendingTarget) : 'Listening…');
        ctrl.rec = new AbortController();
        const wav = await KPVoice.record({ signal: ctrl.rec.signal, waitSeconds: 8, onLevel: setLevel });
        setLevel(0);
        if (!ctrl.active) break;
        if (!wav) {
          if (++quietTurns >= 1) { setMode('sleeping', 'I didn’t hear anything, so I stopped listening.'); await sleep(1300); break; }
          continue;
        }
        quietTurns = 0;
        setMode('thinking', 'Got it…');
        const text = await KPVoice.transcribe(wav);
        if (!ctrl.active) break;
        if (!text) {
          setMode('trouble', 'Sorry, I didn’t catch that.');
          KPVoice.cue('err');
          await speakText('Sorry, I didn’t catch that.');
          continue;
        }
        youEl.textContent = text;
        replyEl.textContent = '';
        state.voiceDiag.lastHeard = text;

        let cmd = window.KPCommands
          ? KPCommands.route(text, { lastQuestion, lang: langCode(), assistants: state.assistants, aliases: state.cloud?.aliases })
          : { kind: 'question', text };

        // Two-step activation ("Ask Claude" -> next utterance is the question for Claude).
        if (pendingTarget && cmd.kind === 'question') {
          cmd = { kind: 'ask', target: pendingTarget, question: text };
          pendingTarget = '';
        } else if (cmd.kind !== 'ask') {
          pendingTarget = '';
        }

        if (cmd.kind === 'stopListening') {
          await speakText(cmd.lang === 'es' ? '¡Hasta pronto!' : 'Talk soon!');
          break;
        }
        if (cmd.kind === 'time' || cmd.kind === 'date') {
          const ans = KPCommands.localTimeDate(cmd.kind, cmd.lang || langCode());
          routeEl.textContent = tr('Answered locally on this device');
          lastReply = ans;
          await speakText(ans, 'local');
          continue;
        }
        if (cmd.kind === 'speakMode') {
          KPVoice.setReplyMode(cmd.mode);
          drawModes();
          const labels = { normal: 'Normal voice mode.', whisper: 'Whisper mode.', silent: 'Text-only mode.' };
          await speakText(labels[cmd.mode] || 'Updated.', 'local');
          continue;
        }
        if (cmd.kind === 'newConversation') {
          state.chat = null;
          lastQuestion = '';
          routeEl.textContent = tr('Started a fresh conversation');
          await speakText(cmd.lang === 'es' ? 'Empezamos una conversación nueva.' : 'Starting a new conversation.', 'local');
          continue;
        }
        if (cmd.kind === 'repeat') {
          if (lastReply) await speakText(lastReply);
          else await speakText('There is nothing to repeat yet.');
          continue;
        }
        if (cmd.kind === 'compare') {
          if (!lastRoundtable || lastRoundtable.answers.length < 2) {
            await speakText('Ask everyone a question first so there are answers to compare.');
            continue;
          }
          setMode('thinking', 'Comparing answers…');
          routeEl.textContent = tr('Comparing {0} answers', lastRoundtable.answers.length);
          try {
            const cmp = await api('POST', '/api/roundtable/compare', {
              question: lastRoundtable.question,
              judge: lastRoundtable.answers[0].id,
              answers: lastRoundtable.answers.map((a) => ({ name: a.label, text: a.text })),
            });
            lastReply = cmp.text;
            await speakText(cmp.text, 'local');
          } catch (e) {
            setMode('trouble', e.message);
            KPVoice.cue('err');
            await speakText(e.message);
          }
          continue;
        }

        const runVoiceRoundtable = async (question) => {
          lastQuestion = question;
          setMode('thinking', 'Asking everyone…');
          routeEl.textContent = tr('AI Roundtable · answering in arrival order');
          skipBtn.style.display = '';
          const queue = [];
          let doneAll = false, wakeQueue = null;
          const pushQ = (item) => { queue.push(item); if (wakeQueue) { const w = wakeQueue; wakeQueue = null; w(); } };
          const finished = [];
          ctrl.streamCtrl = new AbortController();
          const fetchDone = roundtable.postSSE('/api/roundtable', {
            question, voice: true, whisper: KPVoice.replyMode() === 'whisper',
          }, (ev) => {
            if (ev.type === 'answer') { finished.push(ev); pushQ(ev); }
            else if (ev.type === 'error') { pushQ(ev); }
          }, ctrl.streamCtrl.signal).catch((e) => {
            if (e.name !== 'AbortError') pushQ({ type: 'error', label: 'Roundtable', text: e.message });
          }).finally(() => { doneAll = true; pushQ(null); });

          let combined = '';
          while (ctrl.active && !ctrl.interrupt) {
            if (!queue.length) {
              if (doneAll) break;
              await new Promise((r) => { wakeQueue = r; });
              continue;
            }
            const ev = queue.shift();
            if (!ev) break;
            ctrl.skipSpeaker = false;
            const line = ev.type === 'answer' ? `${ev.label} says: ${ev.text}` : `${ev.label}: ${ev.text}`;
            combined += (combined ? '\n\n' : '') + line;
            replyEl.textContent = combined;
            if (KPVoice.shouldSpeak()) {
              setMode('speaking', ev.label);
              stopInterruptWatch = KPVoice.watchInterrupt(interruptNow);
              try { await KPVoice.speak(line, speakOpts()); } finally { stopInterruptWatch(); stopInterruptWatch = () => {}; }
            }
          }
          await fetchDone;
          skipBtn.style.display = 'none';
          ctrl.streamCtrl = null;
          lastRoundtable = { question, answers: finished };
          lastReply = combined;
          loadCloud();
        };

        if (cmd.kind === 'askEveryone') {
          await runVoiceRoundtable(cmd.question);
          continue;
        }
        if (cmd.kind === 'debate') {
          setMode('thinking', 'Starting debate…');
          routeEl.textContent = tr('Debate: {0}', cmd.topic);
          skipBtn.style.display = '';
          const queue = [];
          let doneAll = false, wakeQueue = null;
          const pushQ = (item) => { queue.push(item); if (wakeQueue) { const w = wakeQueue; wakeQueue = null; w(); } };
          ctrl.streamCtrl = new AbortController();
          const fetchDone = roundtable.postSSE('/api/debate', {
            topic: cmd.topic, rounds: 1, tokenCap: 15000,
          }, (ev) => {
            if (ev.type === 'turn' || ev.type === 'summary' || ev.type === 'error' || ev.type === 'stopped') pushQ(ev);
          }, ctrl.streamCtrl.signal).catch((e) => {
            if (e.name !== 'AbortError') pushQ({ type: 'error', label: 'Debate', text: e.message });
          }).finally(() => { doneAll = true; pushQ(null); });

          let transcript = '';
          while (ctrl.active && !ctrl.interrupt) {
            if (!queue.length) {
              if (doneAll) break;
              await new Promise((r) => { wakeQueue = r; });
              continue;
            }
            const ev = queue.shift();
            if (!ev) break;
            const prefix = ev.type === 'summary' ? 'Summary: ' : ev.type === 'turn' ? `${ev.label} (${ev.side}): ` : '';
            const line = prefix + (ev.text || '');
            transcript += (transcript ? '\n\n' : '') + line;
            replyEl.textContent = transcript;
            if (KPVoice.shouldSpeak()) {
              setMode('speaking', ev.type === 'summary' ? 'Summary' : ev.label || 'Debate');
              stopInterruptWatch = KPVoice.watchInterrupt(interruptNow);
              try { await KPVoice.speak(line, speakOpts()); } finally { stopInterruptWatch(); stopInterruptWatch = () => {}; }
            }
          }
          await fetchDone;
          skipBtn.style.display = 'none';
          ctrl.streamCtrl = null;
          lastReply = transcript;
          loadCloud();
          continue;
        }

        // Determine target model (direct "ask X" vs smart routing via /api/cloud/route).
        let askText = text;
        let chosenModel = currentModelId();
        let cueWho = 'local';
        if (cmd.kind === 'ask') {
          if (!cmd.question) {
            pendingTarget = cmd.target;
            setMode('wake', tr('Listening for {0}…', cmd.target));
            KPVoice.cue('wake', cmd.target);
            continue;
          }
          askText = cmd.question;
          if (state.cloud?.privateMode && ['claude', 'chatgpt', 'gemini'].includes(cmd.target)) {
            setMode('trouble', 'Private mode is on.');
            KPVoice.cue('err');
            await speakText('Private mode is on, so cloud providers are blocked.');
            continue;
          }
          const m = modelForTarget(cmd.target);
          if (!m) {
            setMode('trouble', 'Not set up');
            KPVoice.cue('err');
            await speakText(tr('{0} is not set up yet. Configure it in Settings.', cmd.target));
            continue;
          }
          chosenModel = m;
          cueWho = cmd.target;
          routeEl.textContent = tr('Asked directly: {0}', (findModel(chosenModel) || { name: cmd.target }).name);
          state.voiceDiag.lastRoute = routeEl.textContent;
        } else {
          // Smart explainable route (handles "privately", "compare answers", preferred route, budget fallback).
          const rt = await api('POST', '/api/cloud/route', { question: askText }).catch(() => null);
          if (rt) {
            if (rt.kind === 'nobody') {
              setMode('trouble', rt.reason);
              KPVoice.cue('err');
              await speakText(rt.reason);
              continue;
            }
            if (rt.kind === 'everyone') {
              await runVoiceRoundtable(askText);
              continue;
            }
            if (rt.kind === 'cloud' && rt.target) {
              const cm = modelForTarget(rt.target);
              if (cm) { chosenModel = cm; cueWho = rt.target; }
            } else if (rt.kind === 'local') {
              chosenModel = (chatModels()[0] || {}).id || chosenModel;
              cueWho = 'local';
            }
            routeEl.textContent = rt.label + ' · ' + rt.reason;
            state.voiceDiag.lastRoute = routeEl.textContent;
            if (rt.fallback && KPVoice.shouldSpeak()) {
              await KPVoice.speak(tr('Falling back to local CoffeeTalk: {0}.', rt.reason), speakOpts());
            }
          }
        }

        lastQuestion = askText;
        modelEl.textContent = (findModel(chosenModel) || { name: chosenModel }).name;
        if (!state.chat) {
          const c = await startChat('', [], { noSend: true });
          if (!c) break;
        }
        setMode('thinking', 'Thinking…');
        const sp = (ctrl.speaker = KPVoice.speaker(speakOpts()));
        ctrl.chatId = state.chat.id;
        let fullReply = '';
        let startedSpeaking = false;
        await sendMessage(askText, [], false, {
          voice: true,
          whisper: KPVoice.replyMode() === 'whisper',
          model: chosenModel,
          onDelta: (t) => {
            fullReply += t;
            replyEl.textContent = fullReply;
            if (!ctrl.interrupt) {
              if (!startedSpeaking) {
                startedSpeaking = true;
                KPVoice.cue('ok', cueWho);
                if (KPVoice.shouldSpeak()) {
                  setMode('speaking', 'Speaking…');
                  stopInterruptWatch = KPVoice.watchInterrupt(interruptNow);
                }
              }
              sp.push(t);
            }
          },
          onError: (msg) => { replyEl.textContent = msg; setMode('trouble', 'Problem'); KPVoice.cue('err'); },
        });
        try {
          if (!ctrl.interrupt) await sp.finish();
        } finally {
          stopInterruptWatch();
          stopInterruptWatch = () => {};
        }
        ctrl.speaker = null;
        if (fullReply) {
          lastReply = fullReply;
          state.voiceDiag.lastReply = fullReply;
          if (!ctrl.interrupt) { setMode('happy', 'Ready'); await sleep(400); }
        }
        loadCloud();
      }
    } catch (e) {
      toast(e.message, 'err');
    } finally {
      close();
    }
  }

  // "Hey CoffeeTalk": listens on this device while CoffeeTalk is open (and, on Windows, in the tray, or on Android with background listening).
  async function startWakeWord() {
    if (!window.KPVoice) return;
    KPVoice.stopWake();
    drawWakeChip();
    if (voicePref('wake', '0') !== '1' || !KPVoice.canTalk()) {
      try { window.KaffepratApp?.setBackgroundListening?.(false); } catch (_) { /* ignore */ }
      return;
    }
    try {
      await KPVoice.startWake(async () => {
        if (window.kaffepratShow) { try { window.kaffepratShow(); } catch (_) { /* ignore */ } }
        if (!voiceOpen) voiceMode();
      }, Number(voicePref('sensitivity', 0.5)));
      if (localStorage.getItem('kp_bgListen') === '1') {
        try { window.KaffepratApp?.setBackgroundListening?.(true); } catch (_) { /* ignore */ }
      }
    } catch (e) {
      KPVoice.wakeState.error = e.message;
      toast('“Hey CoffeeTalk” couldn’t start: ' + e.message, 'err');
    }
    drawWakeChip();
  }
  function drawWakeChip() {
    const me = $('.me-chip');
    if (!me) return;
    me.querySelector('.wake-chip')?.remove();
    if (KPVoice && KPVoice.wakeState.listening) {
      me.insertBefore(h('button', { class: 'wake-chip', title: 'Listening for “Hey CoffeeTalk”. Tap to talk now.', onclick: () => voiceMode() }, icon('ear'), 'Hey CoffeeTalk'), me.lastChild);
    }
  }

  async function voiceSettings() {
    const box = h('div');
    const draw = async () => {
      const vs = await api('GET', '/api/voice').catch(() => null);
      const kids = [];
      // This device
      const wakeOn = h('input', { type: 'checkbox', checked: voicePref('wake', '0') === '1', disabled: !KPVoice.canTalk() });
      wakeOn.addEventListener('change', async () => { setVoicePref('wake', wakeOn.checked ? '1' : '0'); await startWakeWord(); draw(); });
      const sensVal = Number(voicePref('sensitivity', 0.5));
      const sens = h('input', { type: 'range', min: '0', max: '1', step: '0.05', value: String(sensVal), style: { width: '100%' } });
      sens.addEventListener('change', () => { setVoicePref('sensitivity', sens.value); startWakeWord(); draw(); });
      const sensPresets = h('div', { class: 'row', style: { gap: '.4rem', marginBottom: '.35rem' } },
        [['Strict', 0.25], ['Balanced', 0.5], ['Relaxed', 0.75]].map(([label, v]) => h('button', {
          type: 'button',
          class: 'btn small' + (Math.abs(sensVal - v) < 0.06 ? ' primary' : ''),
          onclick: () => { setVoicePref('sensitivity', v); sens.value = String(v); startWakeWord(); draw(); },
        }, label)));
      const meter = h('progress', { class: 'voice-meter', max: '1', value: '0', 'aria-label': tr('Wake-word match level') });
      const rate = h('input', { type: 'range', min: '0.6', max: '1.6', step: '0.1', value: voicePref('rate', 1), style: { width: '100%' } });
      rate.addEventListener('change', () => setVoicePref('rate', rate.value));
      const replyModeSel = h('select', { class: 'input' },
        h('option', { value: 'normal' }, 'Out loud'),
        h('option', { value: 'whisper' }, 'Whisper (quiet + one short sentence)'),
        h('option', { value: 'headphones' }, 'Headphones only'),
        h('option', { value: 'silent' }, 'On screen only (silent)'));
      replyModeSel.value = KPVoice.replyMode();
      replyModeSel.addEventListener('change', () => KPVoice.setReplyMode(replyModeSel.value));

      const visualSel = h('select', { class: 'input' },
        h('option', { value: 'pip' }, 'Pip companion (expressive moods)'),
        h('option', { value: 'orb' }, 'Classic atomic orb'));
      visualSel.value = voicePref('visual', 'pip');
      visualSel.addEventListener('change', () => setVoicePref('visual', visualSel.value));

      const stillPip = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_stillPip') === '1' });
      stillPip.addEventListener('change', () => localStorage.setItem('kp_stillPip', stillPip.checked ? '1' : '0'));

      const interruptOn = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_voiceInterrupt') === '1' });
      interruptOn.addEventListener('change', () => localStorage.setItem('kp_voiceInterrupt', interruptOn.checked ? '1' : '0'));

      // Android-only background listening, Bluetooth headset mic, battery silence gate, & battery optimization controls.
      let androidControls = null;
      const appBridge = window.KaffepratApp;
      if (appBridge && typeof appBridge.setBackgroundListening === 'function') {
        const bgListen = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_bgListen') === '1' });
        bgListen.addEventListener('change', () => {
          localStorage.setItem('kp_bgListen', bgListen.checked ? '1' : '0');
          appBridge.setBackgroundListening(bgListen.checked);
        });
        const btMic = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_headsetMic') === '1' });
        btMic.addEventListener('change', () => {
          localStorage.setItem('kp_headsetMic', btMic.checked ? '1' : '0');
          appBridge.setHeadsetMic?.(btMic.checked);
        });
        const batGate = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_batteryGate') === '1' });
        batGate.addEventListener('change', () => {
          localStorage.setItem('kp_batteryGate', batGate.checked ? '1' : '0');
          appBridge.setBatteryGate?.(batGate.checked);
        });
        const ignoringOpt = typeof appBridge.isIgnoringBatteryOptimizations === 'function' ? !!appBridge.isIgnoringBatteryOptimizations() : true;
        androidControls = h('div', { style: { marginTop: '.7rem', paddingTop: '.7rem', borderTop: '1px solid var(--line)' } },
          h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, bgListen, 'Keep listening in the background (notification, tile & widget)'),
          h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, btMic, 'Use Bluetooth headset microphone when connected'),
          h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, batGate, 'Save battery by skipping silence'),
          !ignoringOpt ? h('p', { class: 'hint' }, 'Android battery optimization may pause background listening. ',
            h('button', { type: 'button', class: 'btn small', onclick: () => appBridge.openBatterySettings?.() }, 'Open battery settings')) : null);
      }

      const voiceSel = h('select', { class: 'input' }, h('option', { value: '' }, 'Device default'));
      const fill = () => { voiceSel.replaceChildren(h('option', { value: '' }, 'Device default'), ...KPVoice.voices().map((v) => h('option', { value: v.name }, v.name + ' (' + v.lang + ')'))); voiceSel.value = voicePref('voice', ''); };
      fill();
      if (window.speechSynthesis) speechSynthesis.onvoiceschanged = fill;
      voiceSel.addEventListener('change', () => setVoicePref('voice', voiceSel.value));
      // Natural voices, read on the CoffeeTalk computer.
      await loadSpeech();
      const sp = state.speech || {};
      const mine = (sp.voices || []).filter((v) => v.installed);
      let naturalPicker = null;
      if (sp.ready && mine.length) {
        const useNatural = h('input', { type: 'checkbox', checked: localStorage.getItem('kp_natural') !== '0' });
        useNatural.addEventListener('change', () => { setVoicePref('natural', useNatural.checked ? '1' : '0'); loadSpeech().then(draw); });
        const pick = h('select', { class: 'input' }, h('option', { value: '' }, tr('The computer’s usual voice')),
          mine.map((v) => h('option', { value: v.id }, v.name + ' · ' + tr(v.accent))));
        pick.value = localStorage.getItem('kp_naturalVoice') || '';
        pick.addEventListener('change', () => { setVoicePref('naturalVoice', pick.value); loadSpeech(); });
        naturalPicker = h('div', {},
          h('label', { class: 'switch', style: { marginBottom: '.3rem' } }, useNatural, 'Natural voice for replies'),
          useNatural.checked ? field('Natural voice', pick, 'Read on the CoffeeTalk computer. A reply in another language gets a voice for that language when one is downloaded.') : null);
      }
      const where = /KaffepratDesktop|Windows/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent) ? 'Keeps listening while CoffeeTalk runs, even with the window closed to the tray.' : 'Listens while CoffeeTalk is open (or in the background when enabled below on Android).';
      kids.push(h('div', { class: 'card' },
        h('h3', {}, 'On this device'),
        !KPVoice.canTalk() ? h('p', { class: 'callout' }, 'This page can’t use the microphone (browsers allow it only on https or on the CoffeeTalk computer). The Windows and Android apps can.') : null,
        h('label', { class: 'switch', style: { marginBottom: '.3rem' } }, wakeOn, 'Listen for “Hey CoffeeTalk”'),
        h('p', { class: 'hint' }, tr(where) + ' ' + tr('The wake word is detected on this device; nothing is sent anywhere until it hears you.')),
        field('Wake word sensitivity', h('div', {}, sensPresets, sens), 'Slide right if it misses you, left if it wakes up by mistake.'),
        KPVoice.wakeState.listening ? field('Live wake-word meter (say “Hey CoffeeTalk”)', meter) : null,
        field('Reply mode', replyModeSel, 'Whisper mode lowers volume and asks for a single short sentence. You can also say “whisper mode” or “text only” while talking.'),
        field('Voice companion', visualSel),
        h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, stillPip, 'Keep Pip still (reduce motion)'),
        h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, interruptOn, 'Interrupt replies by voice (headphones only)'),
        h('p', { class: 'hint', style: { marginTop: 0 } }, 'Works only with headphones connected — speaker playback drowns out voice interruption.'),
        field('Speaking speed', rate),
        naturalPicker,
        !KPVoice.naturalOn() ? (window.speechSynthesis && !window.KaffepratApp ? field('Device voice for replies', voiceSel) : h('p', { class: 'hint' }, 'Replies use your phone’s text-to-speech voice (change it in Android settings).')) : null,
        androidControls,
        h('div', { class: 'row', style: { marginTop: '.6rem' } },
          h('button', { class: 'btn', onclick: () => KPVoice.speak(tr('Hi! This is how CoffeeTalk sounds. Good morning, Saint Paul.'), { rate: Number(rate.value), voice: voiceSel.value, force: true }) }, '🔊 Test voice'),
          h('button', { class: 'btn primary', onclick: () => voiceMode() }, icon('wave'), 'Start a voice chat'))));

      // Live voice diagnostics & quick pause/resume card
      const diag = typeof KPVoice.diagnostics === 'function' ? KPVoice.diagnostics() : { device: 'Microphone', level: 0, listening: false, paused: false, silenced: false, headphones: false };
      const loudMeter = h('progress', { class: 'voice-meter', max: '1', value: String(diag.level || 0), 'aria-label': tr('Microphone loudness level') });
      const diagStatus = h('p', { class: 'hint', role: 'status', style: { marginTop: 0 } },
        tr('Microphone: {0} · {1}', diag.device,
          diag.paused ? tr('Paused') : diag.silenced ? tr('Muted by another app') : diag.listening ? tr('Listening for “Hey CoffeeTalk”') : tr('Idle')) +
        (diag.headphones ? ' · ' + tr('Headphones connected') : ''));
      const pauseResumeBtn = KPVoice.wakeState.listening ? h('button', {
        type: 'button',
        class: 'btn small',
        onclick: () => {
          if (KPVoice.micStatus?.paused) KPVoice.resumeWake();
          else KPVoice.pauseWake();
          draw();
        },
      }, KPVoice.micStatus?.paused ? icon('play') : icon('pause'), KPVoice.micStatus?.paused ? 'Resume listening' : 'Pause listening') : null;
      kids.push(h('div', { class: 'card' },
        h('div', { class: 'row' },
          h('h3', { class: 'grow', style: { margin: 0 } }, 'Voice diagnostics'),
          pauseResumeBtn),
        diagStatus,
        field('Live microphone level', loudMeter),
        state.voiceDiag.lastHeard ? h('p', { class: 'hint', style: { margin: '.3rem 0' } }, h('b', {}, 'Last heard: '), state.voiceDiag.lastHeard) : null,
        state.voiceDiag.lastRoute ? h('p', { class: 'hint', style: { margin: '.3rem 0' } }, h('b', {}, 'Routing: '), state.voiceDiag.lastRoute) : null,
        state.voiceDiag.lastReply ? h('p', { class: 'hint', style: { margin: '.3rem 0 0' } }, h('b', {}, 'Last reply: '), state.voiceDiag.lastReply.slice(0, 220)) : null));

      // Custom spoken names (aliases) for voice routing with bidirectional clash detection
      const aliasMap = { ...(state.cloud?.aliases || {}) };
      const aliasFields = [
        ['local', 'CoffeeTalk', 'coffee'],
        ['claude', 'Claude', 'claude'],
        ['chatgpt', 'ChatGPT', 'chatgpt'],
        ['gemini', 'Gemini', 'gemini'],
      ];
      const aliasInputs = {};
      const aliasErr = h('p', { class: 'error-text', role: 'alert', style: { display: 'none', margin: '.3rem 0' } });
      const lang = window.KPI18N && KPI18N.lang === 'es' ? 'es' : 'en';
      const aliasRows = aliasFields.map(([id, label, def]) => {
        const inp = h('input', { class: 'input', maxlength: '40', value: aliasMap[id] || '', placeholder: tr('Default: {0}', def) });
        aliasInputs[id] = inp;
        return field(tr('Spoken name for {0}', label), inp);
      });
      const saveAliasesBtn = h('button', {
        type: 'button',
        class: 'btn primary small',
        onclick: safe(async () => {
          const next = {};
          for (const [id] of aliasFields) next[id] = aliasInputs[id].value.trim();
          if (window.KPCommands && typeof KPCommands.validateAlias === 'function') {
            for (const [id] of aliasFields) {
              const check = KPCommands.validateAlias(id, next[id], next, lang);
              if (!check.ok) {
                aliasErr.textContent = check.error;
                aliasErr.style.display = '';
                aliasInputs[id].focus();
                return;
              }
            }
          }
          aliasErr.style.display = 'none';
          const updated = await api('PUT', '/api/cloud', { aliases: next });
          state.cloud = updated;
          toast('Spoken names saved.', 'good');
        }),
      }, 'Save spoken names');
      kids.push(h('div', { class: 'card' },
        h('h3', {}, 'Custom spoken names'),
        h('p', { class: 'hint', style: { marginTop: 0 } }, 'Optional nicknames you can say in voice mode — for example, “Ask Claire…” instead of “Ask Claude…”. Leave blank to use the default name.'),
        ...aliasRows,
        aliasErr,
        h('div', { class: 'row end' }, saveAliasesBtn)));

      clearInterval(box._meter);
      if (KPVoice.wakeState.listening) {
        box._meter = setInterval(() => {
          if (!document.body.contains(meter)) return clearInterval(box._meter);
          meter.value = Math.max(0, Math.min(1, KPVoice.wakeState.lastScore || 0));
          loudMeter.value = Math.max(0, Math.min(1, KPVoice.micStatus?.level || 0));
        }, 150);
      }
      // The server
      if (vs && state.user.isAdmin && vs.models) {
        const model = h('select', { class: 'input' }, vs.models.map((m) => h('option', { value: m.id }, m.name + ' · ' + m.sizeMB + ' MB' + (m.installed ? ' ✓' : ''))));
        model.value = vs.model;
        const lang = h('select', { class: 'input' }, h('option', { value: 'en' }, 'English'), h('option', { value: 'no' }, 'Norwegian'), h('option', { value: 'es' }, 'Spanish'), h('option', { value: 'auto' }, 'Detect automatically'));
        lang.value = vs.language;
        const chosen = () => vs.models.find((m) => m.id === model.value) || {};
        const note = h('p', { class: 'hint' });
        const setNote = () => { const m = chosen(); note.textContent = (m.about || '') + (m.multilingual ? '' : ' English only.'); };
        model.addEventListener('change', setNote);
        setNote();
        const p = vs.progress || {};
        kids.push(h('div', { class: 'card' },
          h('h3', {}, 'Speech recognition on this computer'),
          h('p', { class: 'hint' }, 'CoffeeTalk uses Whisper, running right here, to turn speech into text. Your voice never leaves your devices. The phone and watch apps send recordings here too.'),
          h('div', { class: 'row' }, h('span', { class: 'dot ' + (vs.ready ? 'on' : 'warn') }), h('b', {}, vs.ready ? 'Ready' : !vs.engine ? 'Speech engine missing' : 'Needs a speech model')),
          !vs.engine && vs.canInstall ? h('p', {}, h('button', { class: 'btn warm', disabled: p.active, onclick: safe(async () => { await api('POST', '/api/voice/engine'); draw(); }) }, 'Install the speech engine')) : null,
          !vs.engine && !vs.canInstall && !vs.bundled ? h('p', { class: 'hint' }, 'Install whisper.cpp and make sure whisper-server is on your PATH, then restart CoffeeTalk.') : null,
          field('Speech model', model), note,
          field('Language you speak', lang),
          p.active ? h('div', {}, h('div', { class: 'hint' }, 'Downloading ' + p.what + (p.total ? ' · ' + fmtBytes(p.done) + ' of ' + fmtBytes(p.total) : '')), h('div', { class: 'progress' }, h('i', { style: { width: (p.total ? 100 * p.done / p.total : 3) + '%' } }))) : null,
          p.error ? h('p', { class: 'error-text' }, p.error) : null,
          h('div', { class: 'row end' },
            h('button', { class: 'btn', disabled: p.active, onclick: safe(async () => { await api('PUT', '/api/voice', { model: model.value, language: lang.value }); toast('Saved', 'good'); draw(); }) }, 'Save'),
            !chosen().installed ? h('button', { class: 'btn primary', disabled: p.active, onclick: safe(async () => { await api('PUT', '/api/voice', { model: model.value, download: true }); await api('PUT', '/api/voice', { language: lang.value }); toast('Downloading the speech model…', 'good'); draw(); }) }, icon('down'), 'Download') : null)));
        if (p.active) setTimeout(() => { if ($('#voice-box')) draw(); }, 1500);
      }
      if (state.user.isAdmin && sp.supported) kids.push(naturalVoicesCard(sp, draw));
      box.replaceChildren(...kids);
    };
    box.id = 'voice-box';
    draw();
    return box;
  }

  // Settings → Voice: the natural voices an admin can download for this computer.
  const SAMPLES = { en: 'Hi! This is how CoffeeTalk sounds. Good morning, Saint Paul.', es: '¡Hola! Así suena CoffeeTalk. Buenos días, Saint Paul.',
    fr: 'Bonjour ! Voici la voix de CoffeeTalk. Bonne journée à Saint Paul.', no: 'Hei! Slik høres CoffeeTalk ut. God morgen, Saint Paul.', de: 'Hallo! So klingt CoffeeTalk. Guten Morgen, Saint Paul.' };
  function naturalVoicesCard(sp, redraw) {
    const p = sp.progress || {};
    const put = (body, msg) => safe(async () => { await api('PUT', '/api/voice/speech', body); if (msg) toast(msg, 'good'); await loadSpeech(); redraw(); });
    const listen = (v) => async () => {
      const prev = localStorage.getItem('kp_naturalVoice') || '';
      KPVoice.setNatural(true, v.id);
      try { await KPVoice.speak(SAMPLES[v.lang] || SAMPLES.en); } finally { KPVoice.setNatural(true, prev); loadSpeech(); }
    };
    const langs = [['en', 'English'], ['es', 'Spanish'], ['fr', 'French'], ['no', 'Norwegian'], ['de', 'German']];
    const row = (v) => h('div', { class: 'voice-row' },
      h('div', { class: 'grow' }, h('b', { translate: 'no' }, v.name), ' ', h('span', { class: 'hint' }, tr(v.accent) + ' · ' + v.sizeMB + ' MB · ' + v.license),
        v.id === sp.default && v.installed ? h('span', { class: 'pill' }, 'Usual voice') : null),
      v.installed ? [
        h('button', { class: 'btn small', onclick: listen(v) }, '🔊 ', 'Listen'),
        v.id !== sp.default ? h('button', { class: 'btn ghost small', onclick: put({ default: v.id }) }, 'Make usual') : null,
        h('button', { class: 'btn ghost icon small', 'aria-label': tr('Remove {0}', v.name), title: tr('Remove {0}', v.name), onclick: put({ remove: v.id }) }, icon('trash'))]
        : h('button', { class: 'btn small', disabled: p.active, onclick: put({ download: v.id }, 'Downloading the voice…') }, icon('down'), 'Download'));
    if (p.active) setTimeout(() => { if ($('#voice-box')) redraw(); }, 1500);
    return h('div', { class: 'card' },
      h('h3', {}, 'Natural voices on this computer'),
      h('p', { class: 'hint' }, 'Piper reads replies aloud here, in voices recorded from real people, and sends the sound to your phone and watch too. It all stays on your devices. The first download also sets up Piper itself (about 100 MB, one time only).'),
      h('div', { class: 'row' }, h('span', { class: 'dot ' + (sp.ready ? 'on' : 'warn') }), h('b', {}, sp.ready ? (sp.running ? 'Ready and running' : 'Ready') : 'Download a voice to start')),
      p.active ? h('div', {}, h('div', { class: 'hint' }, tr('Downloading {0}', p.what) + (p.total ? ' · ' + fmtBytes(p.done) + ' / ' + fmtBytes(p.total) : '…')),
        h('div', { class: 'progress' }, h('i', { style: { width: (p.total ? 100 * p.done / p.total : 3) + '%' } }))) : null,
      p.error ? h('p', { class: 'error-text' }, p.error) : null,
      langs.map(([code, label]) => {
        const vs = sp.voices.filter((v) => v.lang === code);
        return vs.length ? h('div', { class: 'voice-lang' }, h('div', { class: 'tool-label' }, label), vs.map(row)) : null;
      }));
  }

  // ---------- dialogs ----------
  function dialog(...kids) {
    const d = h('dialog', {}, h('div', { class: 'dlg' }, ...kids));
    d.addEventListener('close', () => d.remove());
    d.addEventListener('click', (e) => { if (e.target === d) d.close(); });
    document.body.append(d);
    d.showModal();
    return d;
  }
  function promptDialog(title, value, multiline) {
    return new Promise((resolve) => {
      const input = multiline ? h('textarea', { class: 'input', rows: 6 }) : h('input', { class: 'input' });
      input.value = value || '';
      let result = null;
      const d = dialog(h('h2', {}, title), input, h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: () => { result = input.value; d.close(); } }, 'Save')));
      d.addEventListener('close', () => resolve(result));
      input.focus();
    });
  }
  function confirmDialog(title, text, yes, danger) {
    return new Promise((resolve) => {
      let ok = false;
      const d = dialog(h('h2', {}, title), h('p', {}, text), h('div', { class: 'row end' },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn ' + (danger ? 'danger solid' : 'primary'), onclick: () => { ok = true; d.close(); } }, yes)));
      d.addEventListener('close', () => resolve(ok));
    });
  }

  // How the model picks its words, like LM Studio's sampling settings. Empty means the model's own
  // default, or the one from its settings (defaults), which the empty box then shows.
  function samplingFields(params, disabled, defaults = {}) {
    const num = (key, attrs) => h('input', { class: 'input', type: 'number', value: params[key] ?? '', disabled, ...attrs, placeholder: defaults[key] ?? (attrs.placeholder || 'model default') });
    const f = {
      temperature: num('temperature', { step: '0.1', min: '0', max: '2' }),
      max_tokens: num('max_tokens', { min: '1', placeholder: 'no limit' }),
      top_p: num('top_p', { step: '0.05', min: '0', max: '1' }),
      top_k: num('top_k', { step: '1', min: '0' }),
      min_p: num('min_p', { step: '0.01', min: '0', max: '1' }),
      repeat_penalty: num('repeat_penalty', { step: '0.05', min: '0', max: '2' }),
      dry_multiplier: num('dry_multiplier', { step: '0.1', min: '0', max: '5', placeholder: 'off' }),
      seed: num('seed', { step: '1', placeholder: 'random' }),
      presence_penalty: num('presence_penalty', { step: '0.1', min: '-2', max: '2', placeholder: 'off' }),
      frequency_penalty: num('frequency_penalty', { step: '0.1', min: '-2', max: '2', placeholder: 'off' }),
    };
    const stop = h('textarea', { class: 'input', rows: 2, placeholder: (defaults.stop || []).join('\n') || 'One per line', disabled });
    stop.value = (Array.isArray(params.stop) ? params.stop : params.stop ? [params.stop] : []).join('\n');
    const pair = (a, b) => h('div', { class: 'row', style: { alignItems: 'flex-start' } }, h('div', { style: { flex: 1 } }, a), h('div', { style: { flex: 1 } }, b));
    const el = h('div', {},
      pair(field('Creativity (temperature)', f.temperature, '0 = focused, 1 = creative'), field('Longest reply (tokens)', f.max_tokens)),
      h('details', { class: 'more' }, h('summary', {}, 'More sampling settings'),
        pair(field('Top P', f.top_p, 'Only the likeliest words adding up to this share'), field('Top K', f.top_k, 'Only the K likeliest words')),
        pair(field('Min P', f.min_p, 'Skip words much less likely than the best'), field('Repeat penalty', f.repeat_penalty, 'Above 1 repeats less')),
        pair(field('Repeated passages', f.dry_multiplier, 'About 0.8 stops it repeating whole sentences. Can make copying code harder.'), field('Seed', f.seed, 'The same seed gives the same reply')),
        pair(field('New topics (presence penalty)', f.presence_penalty, 'Above 0 nudges it toward words it hasn’t used yet'), field('Fewer repeats (frequency penalty)', f.frequency_penalty, 'Above 0 uses often-repeated words less')),
        field('Stop at', stop, 'The reply ends where one of these appears')));
    const read = (p) => {
      for (const [k, input] of Object.entries(f)) { if (input.value === '') delete p[k]; else p[k] = Number(input.value); }
      const words = stop.value.split('\n').map((x) => x.trim()).filter(Boolean);
      if (words.length) p.stop = words; else delete p.stop;
      return p;
    };
    return { el, read };
  }

  function chatMenu(c) {
    const owner = c.access === 3, canWrite = c.access >= 2;
    let params = {};
    try { params = JSON.parse(c.params || '{}'); } catch (_) { /* ignore */ }
    // What the model's own settings say goes for whatever this chat leaves alone.
    const own = settingsOf(state.models.find((m) => m.id === currentModelId())), reply = own.reply || {};
    const title = h('input', { class: 'input', value: c.title, disabled: !canWrite });
    const prompt = h('textarea', { class: 'input', rows: 4, placeholder: own.prompt || 'For example: You are a patient tutor. Keep answers short.', disabled: !canWrite });
    prompt.value = c.systemPrompt || '';
    const sampling = samplingFields(params, !canWrite, reply);
    const usualThinking = reply.thinking === true;
    const thinking = h('input', { type: 'checkbox', checked: params.thinking ?? usualThinking, disabled: !canWrite });
    const effort = h('select', { class: 'input', disabled: !canWrite }, [['', 'The model’s usual amount'], ['low', 'A little'], ['medium', 'Medium'], ['high', 'A lot']].map(([v, l]) => h('option', { value: v }, l)));
    effort.value = params.effort || '';
    const fmt0 = params.format ? (params.format === 'json' ? 'json' : 'schema') : '';
    const fmtSel = h('select', { class: 'input', disabled: !canWrite }, [['', 'Ordinary writing'], ['json', 'JSON (any shape)'], ['schema', 'JSON following a schema']].map(([v, l]) => h('option', { value: v }, l)));
    fmtSel.value = fmt0;
    const schema = h('textarea', { class: 'input mono', rows: 6, disabled: !canWrite, placeholder: '{\n  "type": "object",\n  "properties": { "answer": { "type": "string" } },\n  "required": ["answer"]\n}' });
    schema.value = fmt0 === 'schema' ? (typeof params.format === 'string' ? params.format : JSON.stringify(params.format, null, 2)) : '';
    const schemaBox = h('div', {}, field('Schema', schema, 'A JSON Schema the reply must match. Tools are off while replies are held to JSON.'));
    const syncFmt = () => { schemaBox.hidden = fmtSel.value !== 'schema'; };
    fmtSel.addEventListener('change', syncFmt); syncFmt();
    const effortBox = h('div', {}, field('How much to think', effort, 'For models that take a thinking level, like gpt-oss.'));
    const syncThink = () => { effortBox.hidden = !thinking.checked; };
    thinking.addEventListener('change', syncThink); syncThink();
    const projSel = owner && !c.temporary ? h('select', { class: 'input' }, h('option', { value: '' }, 'No project'), state.projects.filter((p) => !p.locked).map((p) => h('option', { value: p.id, translate: 'no' }, p.name))) : null;
    if (projSel) projSel.value = c.projectId || '';
    const d = dialog(h('h2', {}, 'Chat options'),
      field('Title', title),
      projSel && state.projects.length ? field('Project', projSel, 'Chats in a project use its instructions and files.') : null,
      h('label', { class: 'row' }, thinking, 'Use the model’s usual thinking mode'),
      h('p', { class: 'hint' }, 'Leave this off for quicker answers on supported models. Turn it on for harder questions.'),
      effortBox,
      field('Instructions for the AI', prompt, 'Also called a system prompt. {{date}} becomes today’s date.'),
      sampling.el,
      h('details', { class: 'more' }, h('summary', {}, 'Reply format (structured output)'),
        field('Replies are', fmtSel, 'JSON replies suit other programs that read them, like LM Studio’s and Ollama’s structured output.'), schemaBox),
      h('div', { class: 'row', style: { marginBottom: '1rem', flexWrap: 'wrap' } },
        h('a', { class: 'btn small', href: '/api/chats/' + c.id + '/export', download: '' }, icon('down'), 'Save as Markdown'),
        h('a', { class: 'btn small', href: '/api/chats/' + c.id + '/export?format=json', download: '' }, icon('down'), 'Save as JSON'),
        owner && !c.temporary ? h('button', { class: 'btn small', onclick: safe(async () => { state.chat = await api('PATCH', '/api/chats/' + c.id, { pinned: !c.pinned }); d.close(); refreshChats(); }) }, icon('pin'), c.pinned ? 'Unpin' : 'Pin') : null),
      h('div', { class: 'row' },
        owner ? h('button', { class: 'btn danger', onclick: safe(async () => {
          if (!(await confirmDialog('Delete this chat?', 'It will be gone for everyone it’s shared with. This can’t be undone.', 'Delete', true))) return;
          await api('DELETE', '/api/chats/' + c.id); d.close(); state.chat = null; location.hash = '#/'; refreshChats();
        }) }, icon('trash'), 'Delete') : null,
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Close'),
        canWrite ? h('button', { class: 'btn primary', onclick: safe(async () => {
          const p = sampling.read({ ...params });
          if (thinking.checked === usualThinking) delete p.thinking; else p.thinking = thinking.checked;
          if (thinking.checked && effort.value) p.effort = effort.value; else delete p.effort;
          if (fmtSel.value === 'json') p.format = 'json';
          else if (fmtSel.value === 'schema') { try { p.format = JSON.parse(schema.value); } catch (e) { throw new Error(tr('The schema isn’t valid JSON: {0}', e.message)); } }
          else delete p.format;
          state.chat = await api('PATCH', '/api/chats/' + c.id, { title: title.value, systemPrompt: prompt.value, params: p, ...(projSel ? { projectId: projSel.value } : {}) });
          d.close(); drawChat(); refreshChats(); toast('Saved', 'good');
        }) }, 'Save') : null));
  }

  async function shareDialog(c) {
    const [people, shares] = await Promise.all([api('GET', '/api/people'), api('GET', '/api/chats/' + c.id + '/shares')]);
    const current = new Map(shares.map((s) => [s.userId, s]));
    const rows = people.map((p) => {
      const sel = h('select', { class: 'input', style: { width: 'auto' } }, h('option', { value: 'none' }, 'Not shared'), h('option', { value: 'read' }, 'Can read'), h('option', { value: 'write' }, 'Can read and add messages'));
      const s = current.get(p.id);
      sel.value = s ? (s.canWrite ? 'write' : 'read') : 'none';
      return { p, sel, el: h('div', { class: 'list-row' }, h('span', { class: 'avatar', style: { background: faded(p.color) || 'var(--lilac)' } }, initials(p.displayName)), h('div', { class: 'grow' }, h('b', {}, p.displayName), h('div', { class: 'sub' }, '@' + p.username)), sel) };
    });
    const d = dialog(h('h2', {}, tr('Share “{0}”', c.title)),
      h('p', { class: 'hint' }, 'Chats are private. Only the people you pick here can see this one.'),
      rows.length ? h('div', { class: 'list' }, rows.map((r) => r.el)) : h('p', {}, 'There are no other accounts yet. An admin can add them in Settings → Accounts.'),
      h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const list = rows.filter((r) => r.sel.value !== 'none').map((r) => ({ userId: r.p.id, canWrite: r.sel.value === 'write' }));
          await api('PUT', '/api/chats/' + c.id + '/shares', list);
          d.close(); toast(list.length ? 'Sharing updated' : 'This chat is private again', 'good');
        }) }, 'Save')));
  }

  // ---------- models ----------
  function page(title, ...kids) {
    $('#main').replaceChildren(topbar(tr(title)), h('div', { class: 'page' }, h('div', { class: 'page-inner' }, ...kids)));
  }
  function sectionTitle(text, ...extra) { return h('div', { class: 'section-title', 'data-section': typeof text === 'string' ? text.toLowerCase().replace(/[^a-z]+/g, '-') : null }, h('span', { class: 'bar' }), h('h2', { style: { margin: 0, flex: 1 } }, text), ...extra); }

  // Goes to the part of Settings or Account an address names, like #/settings/updates (the start of
  // its title is enough). The parts above fill in a moment later, so it holds its place for a while,
  // until the person scrolls or clicks.
  function goToSection() {
    const want = location.hash.split('/')[2];
    const target = want && $('.section-title[data-section^="' + CSS.escape(want) + '"]');
    if (!target) return;
    const part = target.closest('details');
    if (part) part.open = true;
    const go = () => target.scrollIntoView({ block: 'start' });
    const watch = new ResizeObserver(go);
    watch.observe(target.closest('.page-inner'));
    const stop = () => { watch.disconnect(); events.forEach((ev) => removeEventListener(ev, stop, true)); };
    const events = ['wheel', 'touchstart', 'pointerdown', 'keydown'];
    events.forEach((ev) => addEventListener(ev, stop, true));
    setTimeout(stop, 3000);
    go();
  }

  async function showModels() {
    const tab = (location.hash.split('/')[2]) || 'mine';
    const tabs = h('div', { class: 'tabs', role: 'tablist' },
      [['mine', 'My models'], ['free', 'Free models'], ['hub', 'Search Hugging Face'], ['import', 'Bring your own']].map(([id, label]) =>
        h('button', { class: tab === id ? 'on' : '', role: 'tab', 'aria-selected': String(tab === id), onclick: () => { location.hash = '#/models/' + id; } }, label)));
    const content = h('div');
    const downloads = h('div', { class: 'list', style: { marginBottom: '1rem' } });
    page('Models', tabs, downloads, content);
    let seenDone = null;
    every(1500, safe(async () => {
      const jobs = await api('GET', '/api/downloads');
      const active = jobs.filter((j) => j.status === 'downloading' || (j.status === 'failed' && Date.now() / 1000 - j.started < 3600));
      downloads.replaceChildren(...active.map((j) => h('div', { class: 'card' },
        h('div', { class: 'row' }, h('b', { style: { flex: 1 } }, j.status === 'failed' ? '⚠️ ' + j.name : '⬇️ ' + j.name),
          j.status === 'downloading' && state.user.isAdmin ? h('button', { class: 'btn small', onclick: safe(() => api('DELETE', '/api/downloads/' + encodeURIComponent(j.id))) }, 'Pause') : null,
          j.status === 'failed' && state.user.isAdmin ? h('button', { class: 'btn small', onclick: safe(async () => { await api('POST', '/api/models/download', j.request); }) }, 'Try again') : null),
        j.status === 'failed' ? h('p', { class: 'error-text' }, j.error) : [
          h('div', { class: 'progress', style: { margin: '.6em 0 .3em' } }, h('i', { style: { width: (j.total ? (100 * j.done / j.total) : 2) + '%' } })),
          h('div', { class: 'hint' }, fmtBytes(j.done) + (j.total ? ' ' + tr('of') + ' ' + fmtBytes(j.total) : '') + ' · ' + j.file)])));
      const done = jobs.filter((j) => j.status === 'done').map((j) => j.id);
      if (seenDone && done.some((x) => !seenDone.has(x))) {
        await refreshModels();
        toast('Download finished', 'good');
        if (tab !== 'hub') drawTab();
      }
      seenDone = new Set(done);
    }));
    const drawTab = safe(async () => {
      if (tab === 'mine') return content.replaceChildren(await myModels());
      if (tab === 'free') return content.replaceChildren(await freeModels());
      if (tab === 'hub') return content.replaceChildren(hubSearch());
      if (tab === 'import') return content.replaceChildren(importModels());
    });
    drawTab();
  }

  async function myModels() {
    await refreshModels();
    const eng = state.engine = await api('GET', '/api/engine');
    const wrap = h('div', { id: 'my-models' });
    wrap._draw = () => wrap.replaceChildren(...myModelsList(eng).childNodes);
    wrap._draw();
    return wrap;
  }
  function myModelsList(eng) {
    const wrap = h('div');
    if (!eng.installed) wrap.append(h('div', { class: 'callout', style: { marginBottom: '1rem' } }, h('b', {}, 'No engine yet. '), state.user.isAdmin ? h('span', {}, 'Install it in ', h('a', { href: '#/settings' }, 'Settings → Engine'), ' so models can run.') : 'Ask the admin to install it.'));
    if (!state.models.length) {
      wrap.append(h('div', { class: 'empty' }, h('img', { src: 'icon.svg', alt: '' }), h('p', {}, 'No models yet.'), h('a', { class: 'btn primary', href: '#/models/free' }, 'Browse free models')));
      return wrap;
    }
    const busy = state.models.filter((m) => m.loaded);
    if (state.user.isAdmin && busy.length) wrap.append(h('div', { class: 'row', style: { justifyContent: 'flex-end', marginBottom: '.6rem' } },
      h('button', { class: 'btn small', onclick: safe(async (e) => {
        e.target.disabled = true;
        for (const m of busy) await api('POST', '/api/models/' + m.id + '/unload');
        await pollModels(true);
        toast(tr('No model is loaded now. One loads again when you send a message.'), 'good');
      }) }, busy.length > 1 ? tr('Unload all') : tr('Unload'))));
    wrap.append(h('div', { class: 'list' }, state.models.map((m) => h('div', { class: 'list-row' },
      h('span', { class: 'dot ' + (m.loaded ? 'on' : m.loading ? 'warn' : ''), title: m.loaded ? tr('Loaded') : m.loading ? tr('Loading') : tr('Not loaded') }),
      h('div', { class: 'grow' }, h('b', {}, m.name), ' ', m.id === state.defaultModel ? h('span', { class: 'pill gold' }, 'default') : null, ' ', m.vision ? h('span', { class: 'pill river' }, 'sees pictures') : null,
        ' ', m.tools ? h('span', { class: 'pill grey', title: tr('Its chat template knows how to call tools') }, 'uses tools') : null, ' ', m.thinking ? h('span', { class: 'pill brick' }, 'thinks') : null,
        h('div', { class: 'sub' }, [fmtBytes(m.size), m.sizeLabel || (m.params ? fmtParams(m.params) : ''), m.quant, m.context ? tr('{0} tokens', m.context.toLocaleString(KPI18N.locale)) : '',
          tr({ catalog: 'Free catalog', huggingface: 'Hugging Face', ollama: 'From Ollama', file: 'Your file' }[m.source] || m.source), m.repo].filter(Boolean).join(' · '))),
      h('button', { class: 'btn small ghost', 'aria-label': tr('About {0}', m.name), title: tr('About {0}', m.name), onclick: () => modelInfo(m) }, 'ⓘ'),
      m.loading ? [h('span', { class: 'pill river' }, loadingText(m.loading)),
        state.user.isAdmin ? h('button', { class: 'btn small', onclick: safe(async (e) => { e.target.disabled = true; await api('POST', '/api/models/' + m.id + '/unload'); await pollModels(true); }) }, tr('Stop')) : null]
      : m.loaded ? (state.user.isAdmin ? h('button', { class: 'btn small', onclick: safe(async (e) => { e.target.disabled = true; await api('POST', '/api/models/' + m.id + '/unload'); await pollModels(true); }) }, tr('Unload')) : null)
        : h('button', { class: 'btn small', onclick: safe(async (e) => {
          const b = e.currentTarget;
          b.disabled = true;
          // The load goes on in the background; the list shows how it's going.
          if (await okToLoad(m)) loadModel(m, true); else b.disabled = false;
        }) }, icon('play'), 'Load'),
      state.user.isAdmin ? h('button', { class: 'btn small', onclick: () => modelSettings(m) }, icon('gear'), 'Settings') : null,
      state.user.isAdmin ? h('button', { class: 'btn small danger', 'aria-label': tr('Delete {0}', m.name), onclick: safe(async () => {
        if (!(await confirmDialog(tr('Remove {0}?', m.name), m.source === 'ollama' || m.source === 'file' ? 'CoffeeTalk will forget it. The file itself stays where it is.' : tr('This deletes the downloaded file ({0}).', fmtBytes(m.size)), 'Remove', true))) return;
        await api('DELETE', '/api/models/' + m.id); showModels();
      }) }, icon('trash')) : null))));
    return wrap;
  }

  // What the model's file says about it, like LM Studio's model inspector and `ollama show`.
  async function modelInfo(m) {
    const r = await api('GET', '/api/models/' + m.id + '/info').catch((e) => ({ error: e.message }));
    if (r.error) { toast(r.error, 'err'); return; }
    const i = r.info, row = (k, v) => (v || v === 0) && v !== '' ? h('div', { class: 'list-row' }, h('div', { class: 'grow' }, k), h('b', { translate: 'no' }, String(v))) : null;
    const yes = (b) => tr(b ? 'Yes' : 'No');
    dialog(h('h2', { translate: 'no' }, m.name),
      h('div', { class: 'list' },
        row(tr('Family'), i.arch), row(tr('Name in the file'), i.name), row(tr('Size'), i.sizeLabel || fmtParams(i.params)),
        row(tr('Weights'), i.params ? i.params.toLocaleString(KPI18N.locale) : ''), row(tr('Quantization'), i.fileType),
        row(tr('File size'), fmtBytes(r.size)), row(tr('Longest conversation it was trained for'), i.context ? tr('{0} tokens', i.context.toLocaleString(KPI18N.locale)) : ''),
        row(tr('Layers'), i.layers), row(tr('Attention heads'), i.heads ? i.heads + (i.kvHeads && i.kvHeads !== i.heads ? ' (' + i.kvHeads + ' ' + tr('for memory') + ')' : '') : ''),
        i.experts ? row(tr('Experts (mixture of experts)'), tr('{0}, {1} used for each word', i.experts, i.expertsUsed)) : null,
        row(tr('Uses tools'), yes(i.tools)), row(tr('Thinks before answering'), yes(i.thinking)), row(tr('Sees pictures'), yes(r.vision)),
        row(tr('License'), i.license), row(tr('Parts'), i.parts > 1 ? i.parts : ''), row(tr('Tokenizer'), i.tokenizer)),
      r.path ? h('p', { class: 'hint', style: { overflowWrap: 'anywhere' } }, tr('File: {0}', r.path)) : null,
      i.chatTemplate ? h('details', {}, h('summary', {}, 'Chat template'), h('div', { class: 'code-box', style: { maxHeight: '40vh', overflow: 'auto', whiteSpace: 'pre-wrap' } }, i.chatTemplate)) : null);
  }
  // Every setting of an installed model. It opens from the model menu in a chat and from My models.
  async function modelSettings(m) {
    await refreshModels().catch(() => {}); // another device may have changed them
    m = state.models.find((x) => x.id === m.id) || m;
    const s = settingsOf(m), reply = s.reply || {};
    // After saving: My models is drawn again if it's open, and a chat stays where it is.
    const changed = async () => { if (location.hash.startsWith('#/models')) showModels(); else { await refreshModels(); drawModelState(); } };
    const prompt = h('textarea', { class: 'input', rows: 4, placeholder: 'For example: You are a patient tutor. Keep answers short.' });
    prompt.value = s.prompt || '';
    const sampling = samplingFields(reply, false);
    const thinking = h('input', { type: 'checkbox', checked: reply.thinking === true });
    const effort = h('select', { class: 'input' }, [['', 'The model’s usual amount'], ['low', 'A little'], ['medium', 'Medium'], ['high', 'A lot']].map(([v, l]) => h('option', { value: v }, l)));
    effort.value = reply.effort || '';
    const effortBox = h('div', {}, field('How much to think', effort, 'For models that take a thinking level, like gpt-oss.'));
    const syncThink = () => { effortBox.hidden = !thinking.checked; };
    thinking.addEventListener('change', syncThink); syncThink();
    const name = h('input', { class: 'input', value: m.name });
    const ctx = h('input', { class: 'input', type: 'number', min: '0', step: '1024', placeholder: 'Automatic', value: s.ctx || '' });
    const ngl = h('input', { class: 'input', placeholder: 'Automatic', value: s.gpuLayers || '' });
    const par = h('input', { class: 'input', type: 'number', min: '0', placeholder: 'Automatic', value: s.parallel || '' });
    const extra = h('input', { class: 'input', placeholder: 'e.g. --flash-attn on', value: s.extraArgs || '' });
    const def = h('input', { type: 'checkbox', checked: m.id === state.defaultModel });
    const opt = (pairs, v) => { const sel = h('select', { class: 'input' }, pairs.map(([val, label]) => h('option', { value: val }, label))); sel.value = v || ''; return sel; };
    const fa = opt([['', 'Automatic'], ['on', 'On'], ['off', 'Off']], s.flashAttn);
    const cache = opt([['', 'Full quality (usual)'], ['q8_0', 'Half size (q8_0), almost no difference'], ['q4_0', 'Quarter size (q4_0), a little less accurate']], s.cacheType);
    const draft = opt([['', 'None']].concat(state.models.filter((x) => x.id !== m.id).map((x) => [x.id, x.name + ' · ' + fmtBytes(x.size)])), s.draft);
    const keep = h('input', { type: 'checkbox', checked: !!s.keepInRam });
    const embed = h('input', { type: 'checkbox', checked: !!s.embedding });
    // More of LM Studio's load options.
    const numIn = (v, attrs) => h('input', { class: 'input', type: 'number', placeholder: 'Automatic', value: v || '', ...attrs });
    const threads = numIn(s.threads, { min: '0', step: '1' });
    const batch = numIn(s.batch, { min: '0', step: '64' });
    const ropeBase = numIn(s.ropeBase, { min: '0', step: 'any', placeholder: 'From the model' });
    const ropeScale = numIn(s.ropeScale, { min: '0', step: 'any', placeholder: 'From the model' });
    const cpuMoe = opt([['', 'None (all on the graphics card)'], ['-1', 'All of them']].concat([4, 8, 12, 16, 24, 32, 48].map((n) => [String(n), tr('{0} layers', n)])), s.cpuMoe ? String(s.cpuMoe) : '');
    const nkvo = h('input', { type: 'checkbox', checked: !!s.noKvOffload });
    const nommap = h('input', { type: 'checkbox', checked: !!s.noMmap });
    const shift = h('input', { type: 'checkbox', checked: !!s.contextShift });
    const idle = opt([['', 'As in Settings → Engine'], ['-1', 'Never'], ['5', 'After 5 minutes unused'], ['15', 'After 15 minutes unused'], ['30', 'After 30 minutes unused'], ['60', 'After 1 hour unused'], ['240', 'After 4 hours unused']], s.idleMinutes ? String(s.idleMinutes) : '');
    const tmpl = h('textarea', { class: 'input mono', rows: 6, placeholder: 'Leave empty to use the model’s own chat template.' });
    tmpl.value = s.chatTemplate || '';
    const d = dialog(h('h2', {}, m.name),
      field('Name', name),
      field('Memory for conversation (context, tokens)', ctx, 'Leave empty to let the engine fit it to your graphics card. Bigger remembers more but uses more memory.'),
      m.context ? h('p', { class: 'hint' }, tr('This model was made for up to {0} tokens.', m.context.toLocaleString(KPI18N.locale))) : null,
      field('Layers on the graphics card', ngl, '“all”, “auto” or a number. Leave empty for automatic.'),
      field('People at once (parallel slots)', par),
      h('details', { class: 'more' }, h('summary', {}, 'Replies'),
        h('p', { class: 'hint' }, 'Used in every chat with this model, unless the chat’s own options or its assistant say otherwise. Other apps that use the API send their own.'),
        field('Instructions for the AI', prompt, 'Also called a system prompt. {{date}} becomes today’s date.'),
        h('label', { class: 'switch' }, thinking, 'Use the model’s usual thinking mode'),
        h('p', { class: 'hint' }, 'Leave this off for quicker answers on supported models. Turn it on for harder questions.'),
        effortBox, sampling.el),
      h('details', { class: 'more' }, h('summary', {}, 'Speed and memory'),
        field('Flash attention', fa, 'Usually faster and uses less memory. Automatic turns it on where the graphics card supports it.'),
        field('Conversation memory size (KV cache)', cache, 'Smaller sizes fit longer conversations, or a bigger model, on the same graphics card.'),
        field('Draft model (speculative decoding)', draft, 'A small model from the same family (like Qwen 0.6B for a bigger Qwen) guesses the next words and this model checks them. Answers come faster and are exactly the same.'),
        h('label', { class: 'switch' }, keep, 'Keep in memory (never moved out to disk)'),
        h('p', { class: 'hint' }, 'Stops Windows from moving parts of the model out of memory when other programs need it, so it never slows down. Needs enough free memory.'),
        h('label', { class: 'switch' }, embed, 'Embedding model'),
        h('p', { class: 'hint' }, 'For models made to turn text into numbers (like nomic-embed-text), used by search and document apps through the API. These can’t chat.'),
        field('Unload this model', idle, 'Overrides Settings → Engine for this model only.')),
      h('details', { class: 'more' }, h('summary', {}, 'Advanced (like LM Studio)'),
        h('div', { class: 'row', style: { alignItems: 'flex-start' } }, h('div', { style: { flex: 1 } }, field('Processor threads', threads, 'Empty lets the engine pick.')), h('div', { style: { flex: 1 } }, field('Batch size', batch, 'Words read at once from a question. Bigger reads long questions faster but uses more memory.'))),
        field('Mixture-of-experts layers on the processor', cpuMoe, 'For models like Qwen 30B-A3B or gpt-oss: keeping some expert layers in computer memory lets a model bigger than your graphics card run at a good speed.'),
        h('div', { class: 'row', style: { alignItems: 'flex-start' } }, h('div', { style: { flex: 1 } }, field('RoPE frequency base', ropeBase)), h('div', { style: { flex: 1 } }, field('RoPE frequency scale', ropeScale))),
        h('p', { class: 'hint' }, 'RoPE settings stretch how much conversation a model can follow. Only change them if the model’s page says to.'),
        h('label', { class: 'switch' }, shift, 'When the conversation is full, forget the oldest words (rolling window)'),
        h('p', { class: 'hint' }, 'Otherwise a reply stops when the conversation memory is full.'),
        h('label', { class: 'switch' }, nkvo, 'Keep conversation memory in computer memory, not on the graphics card'),
        h('p', { class: 'hint' }, 'Leaves more room on the graphics card for the model itself, but answers more slowly.'),
        h('label', { class: 'switch' }, nommap, 'Read the whole model in when loading (don’t memory-map it)'),
        field('Chat template (Jinja)', tmpl, 'Replaces the template in the model file, for models whose own template is broken or missing. Tool use needs a template that supports tools.')),
      field('Extra llama.cpp options', extra, 'For advanced users.'),
      h('label', { class: 'switch', style: { marginBottom: '1rem' } }, def, 'Use this model for new chats'),
      m.path ? h('p', { class: 'hint', style: { overflowWrap: 'anywhere' } }, 'File: ' + m.path) : null,
      h('div', { class: 'row end' },
        h('button', { class: 'btn', onclick: async () => { const r = await api('GET', '/api/models/' + m.id + '/logs').catch(() => ({ log: '' })); dialog(h('h2', {}, 'Engine output'), h('div', { class: 'code-box', style: { maxHeight: '60vh', overflow: 'auto' } }, r.log || 'Not loaded right now.')); } }, 'Engine output'),
        h('button', { class: 'btn', onclick: () => modelInfo(m) }, 'About the model'),
        h('button', { class: 'btn', title: tr('Another entry for the same file, with its own settings (like ollama cp)'), onclick: safe(async () => {
          const n = await promptDialog(tr('Name for the copy'), m.name + ' ' + tr('(long memory)'));
          if (!n) return;
          await api('POST', '/api/models/' + m.id + '/copy', { name: n }); d.close(); toast(tr('Made {0}. It uses the same file, so it takes no extra space.', n), 'good'); await changed();
        }) }, 'Duplicate'),
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const r = sampling.read({ ...reply });
          if (thinking.checked) r.thinking = true; else delete r.thinking;
          if (thinking.checked && effort.value) r.effort = effort.value; else delete r.effort;
          const saved = await api('PATCH', '/api/models/' + m.id, { name: name.value, default: def.checked, settings: { prompt: prompt.value.trim(), reply: r, ctx: Number(ctx.value) || 0, gpuLayers: ngl.value.trim(), parallel: Number(par.value) || 0, extraArgs: extra.value.trim(),
            flashAttn: fa.value, cacheType: cache.value, draft: draft.value, keepInRam: keep.checked, embedding: embed.checked,
            threads: Number(threads.value) || 0, batch: Number(batch.value) || 0, ropeBase: Number(ropeBase.value) || 0, ropeScale: Number(ropeScale.value) || 0,
            cpuMoe: Number(cpuMoe.value) || 0, noKvOffload: nkvo.checked, noMmap: nommap.checked, contextShift: shift.checked, chatTemplate: tmpl.value.trim() ? tmpl.value : '',
            idleMinutes: Number(idle.value) || 0 } });
          d.close(); toast(saved.reload && m.loaded ? 'Saved. The model reloads with the new settings next time.' : 'Saved', 'good'); await changed();
        }) }, 'Save')));
  }

  const TAG_STYLE = { phone: 'river', desktop: '', vision: 'lilac', fast: 'gold', recommended: 'gold', reasoning: 'brick', coding: 'river', writing: 'lilac', big: 'brick', tools: 'grey', math: 'grey', 'open-data': '', embedding: 'grey', uncensored: 'grey' };
  const TAG_LABEL = { phone: 'phone-friendly', vision: 'sees pictures', 'open-data': 'fully open', embedding: 'for knowledge bases' };
  async function freeModels() {
    const cat = await api('GET', '/api/catalog');
    const jobs = await api('GET', '/api/downloads');
    const busy = new Set(jobs.filter((j) => j.status === 'downloading').map((j) => j.id));
    const filter = h('div', { class: 'tabs' });
    const grid = h('div', { class: 'grid' });
    let current = 'all';
    const draw = () => {
      filter.replaceChildren(...[['all', 'All'], ['phone', 'Phones & laptops'], ['desktop', 'Desktop graphics cards'], ['vision', 'Sees pictures'], ['coding', 'Coding']].map(([id, l]) =>
        h('button', { class: current === id ? 'on' : '', onclick: () => { current = id; draw(); } }, l)));
      grid.replaceChildren(...cat.filter((e) => current === 'all' || e.tags.includes(current)).map((e) => h('div', { class: 'card model-card' },
        h('div', { class: 'maker' }, e.maker),
        h('h3', { style: { margin: 0 } }, e.name),
        h('div', { class: 'tags' }, e.tags.map((t) => h('span', { class: 'pill ' + (TAG_STYLE[t] || '') }, TAG_LABEL[t] || t)), fitPill(e.sizeGB * 1073741824)),
        h('p', {}, e.about),
        h('div', { class: 'facts' }, h('span', {}, 'Download ', h('b', {}, e.sizeGB.toFixed(1) + ' GB')), h('span', {}, 'Needs ', h('b', {}, '~' + e.minRamGB + ' GB'), ' memory')),
        h('div', { class: 'facts' }, h('span', {}, 'License: ', h('a', { href: e.pageUrl, target: '_blank', rel: 'noopener' }, e.license))),
        e.installed ? h('span', { class: 'pill', style: { alignSelf: 'flex-start' } }, icon('check'), 'Installed')
          : busy.has(e.id) ? h('span', { class: 'pill gold', style: { alignSelf: 'flex-start' } }, 'Downloading…')
            : state.user.isAdmin ? h('button', { class: 'btn primary', onclick: safe(async (ev) => { ev.target.disabled = true; await api('POST', '/api/models/download', { catalogId: e.id }); toast(tr('Downloading {0}', e.name), 'good'); busy.add(e.id); draw(); }) }, icon('down'), 'Download free')
              : h('span', { class: 'hint' }, 'Ask the admin to download it'))));
    };
    draw();
    whenCardsKnown(draw);
    return h('div', {}, h('p', { class: 'hint' }, 'Hand-picked open models that are free to download and use. Sizes are for the recommended version; you can pick others under “Search Hugging Face”.'), filter, grid);
  }

  // Hugging Face search, shown as the same cards as the free models list (maker, name, what it can
  // do, about how big it is, whether it fits the graphics card, license) with LM Studio's sorting.
  const HUB_SORTS = [['downloads', 'Most downloaded'], ['trending', 'Trending'], ['likes', 'Most liked'], ['updated', 'Recently updated']];
  // About how big the usual 4-bit download is: GGUF files at Q4_K_M use roughly 4.8 bits a weight.
  const hubSizeBytes = (m) => (m.params ? m.params * 0.6 : 0);
  const prettyRepo = (repo) => { const n = repo.split('/').pop().replace(/[-_.]?gguf$/i, '').replace(/[-_]+/g, ' ').trim(); return n.charAt(0).toUpperCase() + n.slice(1); };
  const fmtParams = (n) => (n >= 1e9 ? (n / 1e9).toFixed(n >= 1e10 ? 0 : 1) + 'B' : Math.round(n / 1e6) + 'M');
  function hubSearch() {
    const q = h('input', { class: 'input', type: 'search', placeholder: 'Search, e.g. qwen, gemma, llama, mistral, coder…' });
    const sortSel = h('select', { class: 'input', 'aria-label': tr('Sort by') }, HUB_SORTS.map(([v, l]) => h('option', { value: v }, l)));
    const filter = h('div', { class: 'tabs' });
    const grid = h('div', { class: 'grid' });
    const status = h('div');
    let list = [], current = 'all';
    const sizeTag = (m) => { const b = hubSizeBytes(m); return !b ? null : b < 5e9 ? 'phone' : b > 26e9 ? 'big' : 'desktop'; };
    const tagsOf = (m) => [sizeTag(m), ...(m.tags || [])].filter(Boolean);
    const card = (m) => {
      const bytes = hubSizeBytes(m), gb = bytes / 1073741824;
      const about = [m.baseModel ? tr('Made from {0}.', m.baseModel) : null,
        m.context ? tr('Remembers up to {0} tokens of conversation.', m.context.toLocaleString(KPI18N.locale)) : null].filter(Boolean).join(' ');
      return h('div', { class: 'card model-card' },
        h('div', { class: 'maker' }, m.author || m.repo.split('/')[0]),
        h('h3', { style: { margin: 0 }, title: m.repo }, prettyRepo(m.repo)),
        h('div', { class: 'tags' }, tagsOf(m).map((t) => h('span', { class: 'pill ' + (TAG_STYLE[t] || '') }, TAG_LABEL[t] || t)),
          m.gated ? h('span', { class: 'pill brick' }, 'needs license approval') : null, fitPill(bytes)),
        h('p', {}, about || tr('GGUF files from {0}.', m.repo)),
        h('div', { class: 'facts' }, bytes ? h('span', {}, 'Download ', h('b', {}, '~' + gb.toFixed(1) + ' GB')) : null,
          bytes ? h('span', {}, 'Needs ', h('b', {}, '~' + Math.ceil(gb * 1.15 + 2) + ' GB'), ' memory') : null),
        h('div', { class: 'facts' }, m.params ? h('span', {}, 'Size ', h('b', {}, fmtParams(m.params))) : null,
          h('span', {}, '⬇️ ', h('b', {}, (m.downloads || 0).toLocaleString(KPI18N.locale))), h('span', {}, '♥ ', h('b', {}, (m.likes || 0).toLocaleString(KPI18N.locale))),
          m.updated ? h('span', {}, tr('Updated {0}', new Date(m.updated).toLocaleDateString(KPI18N.locale))) : null),
        h('div', { class: 'facts' }, h('span', {}, 'License: ', h('a', { href: 'https://huggingface.co/' + m.repo, target: '_blank', rel: 'noopener' }, m.license || tr('see its page'))),
          h('a', { href: '#', onclick: (ev) => { ev.preventDefault(); modelCard(m.repo); } }, 'About this model')),
        m.installed ? h('span', { class: 'pill', style: { alignSelf: 'flex-start' } }, icon('check'), 'Installed') : null,
        h('button', { class: 'btn primary', onclick: () => pickFiles(m.repo) }, icon('down'), m.installed ? 'Get another size' : 'Choose a size'));
    };
    const draw = () => {
      const kinds = [['all', 'All'], ['phone', 'Phones & laptops'], ['desktop', 'Desktop graphics cards'], ['fits', 'Fits my graphics card'], ['vision', 'Sees pictures'], ['coding', 'Coding'], ['reasoning', 'Reasoning']];
      filter.replaceChildren(...kinds.filter(([id]) => id !== 'fits' || gpuBytes()).map(([id, l]) =>
        h('button', { class: current === id ? 'on' : '', onclick: () => { current = id; draw(); } }, l)));
      const shown = list.filter((m) => current === 'all' || (current === 'fits' ? hubSizeBytes(m) && hubSizeBytes(m) < gpuBytes() * 0.85 : tagsOf(m).includes(current)));
      grid.replaceChildren(...shown.map(card));
      status.replaceChildren(list.length && !shown.length ? h('p', { class: 'hint' }, 'None of these match that filter. Try another, or search for something else.') : '');
    };
    const run = safe(async () => {
      grid.replaceChildren();
      status.replaceChildren(h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), 'Searching Hugging Face…'));
      if (!state.engine) state.engine = await api('GET', '/api/engine').catch(() => null);
      list = await api('GET', '/api/hub/search?q=' + encodeURIComponent(q.value) + '&sort=' + sortSel.value);
      draw();
      whenCardsKnown(draw);
      if (!list.length) status.replaceChildren(h('p', { class: 'hint' }, 'No GGUF models found. Try another word.'));
    });
    q.addEventListener('keydown', (e) => { if (e.key === 'Enter') run(); });
    sortSel.addEventListener('change', run);
    run();
    return h('div', {},
      h('div', { class: 'row', style: { flexWrap: 'wrap' } }, h('div', { style: { flex: 3, minWidth: '14em' } }, q), h('div', { style: { flex: 1, minWidth: '10em' } }, sortSel), h('button', { class: 'btn primary', onclick: run }, icon('search'), 'Search')),
      h('p', { class: 'hint' }, 'Hugging Face hosts thousands of free models. CoffeeTalk runs any model in GGUF format. Sizes are for the usual 4-bit version; “Choose a size” shows them all. Check each model’s license on its page.'),
      filter, status, grid);
  }
  // A repository's model card (README), like LM Studio shows before downloading.
  async function modelCard(repo) {
    const body = h('div', { class: 'md', style: { maxHeight: '60vh', overflow: 'auto' } }, h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), 'Loading…'));
    const d = dialog(h('h2', { translate: 'no' }, repo), body,
      h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('a', { class: 'btn ghost', href: 'https://huggingface.co/' + repo, target: '_blank', rel: 'noopener' }, icon('globe'), 'Open on Hugging Face'),
        h('button', { class: 'btn primary', onclick: () => { d.close(); pickFiles(repo); } }, icon('down'), 'Choose a size'),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Close')));
    try {
      const r = await api('GET', '/api/hub/readme?repo=' + encodeURIComponent(repo));
      if (r.readme) renderMD(body, r.readme); else body.replaceChildren(h('p', { class: 'hint' }, 'This model has no description on Hugging Face.'));
    } catch (e) { body.replaceChildren(h('p', { class: 'error-text' }, e.message)); }
  }
  async function pickFiles(repo) {
    const files = await api('GET', '/api/hub/files?repo=' + encodeURIComponent(repo));
    const weights = files.filter((f) => !f.isMmproj);
    const projs = files.filter((f) => f.isMmproj);
    const mm = h('select', { class: 'input' }, h('option', { value: '' }, 'None (text only)'), projs.map((p) => h('option', { value: p.parts[0] }, p.name + ' · ' + fmtBytes(p.size))));
    if (projs.length) mm.value = (projs.find((p) => /F16/i.test(p.name)) || projs[0]).parts[0];
    const d = dialog(h('h2', {}, repo),
      h('p', { class: 'hint' }, 'Pick a size. “Q4_K_M” is a good balance; smaller numbers are smaller and a bit less smart. The file should be smaller than your graphics card’s memory for best speed.'),
      projs.length ? field('Picture reader (lets the model see images)', mm) : null,
      h('div', { class: 'list', style: { maxHeight: '50vh', overflow: 'auto' } }, weights.map((f) => h('div', { class: 'list-row' },
        h('div', { class: 'grow' }, h('b', {}, f.quant || f.name), ' ', fitPill(f.size), h('div', { class: 'sub' }, f.name + (f.parts.length > 1 ? ' (' + f.parts.length + ' parts)' : ''))),
        h('b', {}, fmtBytes(f.size)),
        state.user.isAdmin ? h('button', { class: 'btn small primary', onclick: safe(async () => {
          await api('POST', '/api/models/download', { repo, files: f.parts, mmproj: mm.value, name: repo.split('/')[1].replace(/-GGUF$/i, '') + ' ' + (f.quant || '') });
          d.close(); toast(tr('Downloading {0}', f.name), 'good');
        }) }, icon('down'), 'Get') : null))),
      h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn', onclick: () => d.close() }, 'Close')));
  }

  function importModels() {
    const path = h('input', { class: 'input', placeholder: state.status.local ? 'C:\\Users\\you\\Downloads\\model.gguf' : 'Only available on the computer running CoffeeTalk', disabled: !state.status.local });
    return h('div', {},
      h('div', { class: 'card' }, h('h3', {}, '🦙 Use models you already got with Ollama'),
        h('p', {}, 'CoffeeTalk can use the models Ollama already downloaded, without copying them. Most work; a few made only for Ollama’s own engine may not load.'),
        state.user.isAdmin ? h('button', { class: 'btn primary', onclick: safe(async () => { const list = await api('POST', '/api/models/import-ollama', {}); toast(list.length ? tr('Added {0} models from Ollama', list.length) : 'No Ollama models found', list.length ? 'good' : 'err'); refreshModels(); }) }, 'Find Ollama models') : h('p', { class: 'hint' }, 'Admins only.')),
      h('div', { class: 'card' }, h('h3', {}, '📁 Add a GGUF file'),
        h('p', { class: 'hint' }, 'Paste the full path to a .gguf file on this computer.'),
        h('div', { class: 'row' }, h('div', { style: { flex: 1 } }, path), h('button', { class: 'btn primary', disabled: !state.status.local || !state.user.isAdmin, onclick: safe(async () => { await api('POST', '/api/models/import-file', { path: path.value }); toast('Added', 'good'); path.value = ''; refreshModels(); }) }, 'Add'))));
  }

  // ---------- assistants ----------
  async function showAssistants() {
    state.assistants = await api('GET', '/api/assistants');
    const edit = (a) => {
      a = a || { name: '', emoji: '☕', instructions: '', model: '', params: '{}' };
      let p = {};
      try { p = JSON.parse(a.params || '{}'); } catch (_) { /* ignore */ }
      const name = h('input', { class: 'input', value: a.name, placeholder: 'Radio Elmer' });
      const emoji = h('input', { class: 'input', value: a.emoji, maxlength: '4', style: { width: '5em' } });
      const ins = h('textarea', { class: 'input', rows: 7, placeholder: 'You are a friendly ham radio mentor. Explain things simply and suggest safe, legal practices.' });
      ins.value = a.instructions || '';
      if (a.locked) { ins.disabled = true; ins.placeholder = 'Locked until you sign in with your password. Other changes are saved; the instructions are kept as they are.'; }
      const model = modelSelect(a.model, 'Whatever is picked');
      const sampling = samplingFields(p, false);
      const d = dialog(h('h2', {}, a.id ? 'Edit assistant' : 'New assistant'),
        h('div', { class: 'row', style: { alignItems: 'flex-start' } }, field('Emoji', emoji), h('div', { style: { flex: 1 } }, field('Name', name))),
        field('Instructions', ins, 'Tell it who to be and how to answer. These go at the start of every chat with this assistant.'),
        field('Model', model), sampling.el,
        h('div', { class: 'row' },
          a.id ? h('button', { class: 'btn danger', onclick: safe(async () => { await api('DELETE', '/api/assistants/' + a.id); d.close(); showAssistants(); }) }, icon('trash'), 'Delete') : null,
          h('span', { class: 'spacer' }),
          h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
          h('button', { class: 'btn primary', onclick: safe(async () => {
            const params = sampling.read({ ...p });
            const body = { name: name.value, emoji: emoji.value, instructions: ins.value, model: model.value, params: JSON.stringify(params) };
            await api(a.id ? 'PUT' : 'POST', '/api/assistants' + (a.id ? '/' + a.id : ''), body);
            d.close(); showAssistants();
          }) }, 'Save')));
    };
    page('Assistants', assistantTabs('assistants'),
      sectionTitle('Your assistants', h('button', { class: 'btn', onclick: () => importAssistants() }, 'Import'), h('button', { class: 'btn primary', onclick: () => edit() }, icon('plus'), 'New assistant')),
      h('p', { class: 'hint' }, 'Assistants are saved instructions, like a coffee-roasting coach or a Norwegian tutor. They’re private to your account.'),
      state.assistants.length ? h('div', { class: 'grid' }, state.assistants.map((a) => h('div', { class: 'card model-card' },
        h('div', { style: { fontSize: '2rem' } }, a.emoji || '🤖'), h('h3', { style: { margin: 0 } }, a.name),
        a.locked ? h('p', { class: 'hint' }, '🔒 Locked until you sign in with your password.') : h('p', {}, (a.instructions || '').slice(0, 160) + ((a.instructions || '').length > 160 ? '…' : '')),
        h('div', { class: 'row' }, h('button', { class: 'btn primary small', onclick: () => { state.pendingAssistant = a.id; location.hash = '#/'; } }, icon('chat'), 'Chat'), h('button', { class: 'btn small', onclick: () => edit(a) }, icon('edit'), 'Edit'),
          a.locked ? null : h('button', { class: 'btn small ghost', title: tr('Save as a preset file (opens in LM Studio too)'), onclick: () => exportAssistant(a) }, icon('down'), 'Export')))))
        : h('div', { class: 'empty' }, h('p', {}, 'No assistants yet.'), h('button', { class: 'btn warm', onclick: () => edit({ name: 'Roast Coach', emoji: '☕', instructions: 'You are an experienced home coffee roaster. Give practical, step-by-step advice on roasting, brewing and tasting. Ask about my equipment when it matters.', params: '{}' }) }, 'Try a Roast Coach')));
  }

  // ---------- scheduled tasks ----------
  // Prompts that run by themselves on the CoffeeTalk computer (internal/server/api_tasks.go). Each
  // run's answer is a new chat. Times are that computer's.
  const TOWN = '[your town]';
  const TASK_IDEAS = [
    { emoji: '🌤️', name: 'Morning weather and news', about: 'Every day at 7:00 AM', schedule: { kind: 'weekly', days: [0, 1, 2, 3, 4, 5, 6], time: '07:00' },
      prompt: 'Look up today’s weather for ' + TOWN + ' and today’s top news. Write a short morning summary: the weather in two sentences, then the five most important news stories, each in one or two sentences with a link.' },
    { emoji: '📖', name: 'Word of the day', about: 'Every day at 8:00 AM', schedule: { kind: 'weekly', days: [0, 1, 2, 3, 4, 5, 6], time: '08:00' },
      prompt: 'Teach me one useful but less common English word. Give its meaning, how to say it, where it comes from, and two example sentences.' },
    { emoji: '🍲', name: 'Dinner ideas for the week', about: 'Sundays at 10:00 AM', schedule: { kind: 'weekly', days: [0], time: '10:00' },
      prompt: 'Plan five easy weeknight dinners for this week. Use foods that are in season now, keep each under 45 minutes, and finish with one shopping list sorted by store section.' },
  ];
  const locale = () => (window.KPI18N ? KPI18N.locale : undefined);
  const clockText = (hhmm) => { const [a, b] = hhmm.split(':'); return new Date(2026, 0, 1, a, b).toLocaleTimeString(locale(), { hour: 'numeric', minute: '2-digit' }); };
  const dayName = (d, style) => new Date(2026, 1, 1 + d).toLocaleDateString(locale(), { weekday: style }); // February 1, 2026 is a Sunday
  function scheduleText(s) {
    const at = clockText(s.time);
    if (s.kind === 'once') return tr('Once, on {0} at {1}', new Date(s.date + 'T12:00').toLocaleDateString(locale(), { weekday: 'long', month: 'long', day: 'numeric' }), at);
    if (s.kind === 'monthly') return tr('Every month on day {0} at {1}', s.day, at);
    if (s.kind === 'hourly') return s.every === 1 ? tr('Every hour, counted from {0}', at) : tr('Every {0} hours, counted from {1}', s.every, at);
    const days = [...s.days].sort();
    if (days.length === 7) return tr('Every day at {0}', at);
    if (days.join() === '1,2,3,4,5') return tr('Weekdays at {0}', at);
    return tr('{0} at {1}', days.map((d) => dayName(d, days.length > 2 ? 'short' : 'long')).join(', '), at);
  }
  function whenText(t) {
    const d = new Date(t * 1000), at = d.toLocaleTimeString(locale(), { hour: 'numeric', minute: '2-digit' });
    const days = Math.round((new Date(d).setHours(12, 0, 0, 0) - new Date().setHours(12, 0, 0, 0)) / 86400000);
    if (days === 0) return tr('today at {0}', at);
    if (days === 1) return tr('tomorrow at {0}', at);
    if (days === -1) return tr('yesterday at {0}', at);
    return tr('{0} at {1}', d.toLocaleDateString(locale(), { weekday: 'short', month: 'short', day: 'numeric' }), at);
  }

  function showTasks() {
    if (state.status.mobile) { location.hash = '#/'; return; }
    page('Scheduled tasks',
      sectionTitle('Your scheduled tasks', h('button', { class: 'btn primary', onclick: () => editTask() }, icon('plus'), 'New task')),
      h('p', { class: 'hint' }, 'CoffeeTalk does these by itself, and each answer is a new chat. The computer has to be on and awake, with CoffeeTalk open or in the tray.'),
      h('div', { id: 'tasks-box' }));
    return safe(drawTasks)();
  }
  async function drawTasks() {
    if (!$('#tasks-box')) return;
    const list = await api('GET', '/api/tasks');
    const box = $('#tasks-box');
    if (!box) return;
    const ideas = h('div', { class: 'grid task-ideas' }, TASK_IDEAS.map((x) => h('button', { class: 'card', type: 'button', onclick: () => editTask({ name: tr(x.name), prompt: tr(x.prompt), schedule: x.schedule }) },
      h('span', { class: 'emoji' }, x.emoji), h('b', {}, x.name), h('span', { class: 'hint' }, x.about))));
    box.replaceChildren(...(list.length ? list.map(taskCard) : [h('p', {}, 'No scheduled tasks yet. Start with one of these, or make your own.'), ideas]));
  }
  function taskCard(t) {
    const act = (fn) => safe(async (e) => { e.target.disabled = true; try { await fn(); } finally { e.target.disabled = false; } await drawTasks(); });
    const on = h('input', { type: 'checkbox', checked: t.enabled, disabled: t.locked, 'aria-label': tr('Run “{0}” by itself', t.name),
      onchange: safe(async () => { try { await api('PATCH', '/api/tasks/' + t.id, { enabled: on.checked }); } finally { await drawTasks(); } }) });
    const results = state.chats.filter((c) => c.taskId === t.id && c.access === 3);
    let last = null;
    if (t.running) last = h('p', { class: 'task-line' }, h('span', { class: 'spinner' }), h('span', {}, 'Working on it now…'));
    else if (t.lastState === 'failed') last = h('p', { class: 'task-line error-text' }, h('span', {}, tr('Didn’t work {0}: {1}', whenText(t.lastAt), t.lastError)));
    else if (t.lastState === 'missed') last = h('p', { class: 'task-line hint' }, 'Skipped last time, because CoffeeTalk wasn’t running.');
    else if (t.lastState) last = h('p', { class: 'task-line hint' }, h('span', {}, tr('Last ran {0}', whenText(t.lastAt))));
    return h('div', { class: 'card task-card' + (t.enabled ? '' : ' off') },
      h('div', { class: 'row head' }, h('div', { class: 'grow' }, h('h3', { translate: 'no' }, t.name), h('div', {}, scheduleText(t.schedule))),
        h('label', { class: 'switch' }, on)),
      t.locked ? h('p', { class: 'hint' }, '🔒 Locked until you sign in with your password.') : null,
      t.enabled && t.nextAt ? h('p', { class: 'task-line' }, icon('clock'), h('span', {}, tr(t.nextAt * 1000 > Date.now() ? 'Next: {0}' : 'Due {0}, starting soon', whenText(t.nextAt)))) : t.running ? null : h('p', { class: 'task-line hint' }, t.schedule.kind === 'once' && t.lastState ? 'Finished' : 'Turned off'),
      last,
      h('div', { class: 'row' },
        t.lastChat && results.some((c) => c.id === t.lastChat) ? h('a', { class: 'btn small primary', href: '#/c/' + t.lastChat }, icon('chat'), 'Newest answer') : null,
        results.length > 1 ? h('button', { class: 'btn small', onclick: () => taskResults(t, results) }, tr('All answers ({0})', results.length)) : null,
        h('button', { class: 'btn small', disabled: t.running || t.locked, onclick: act(() => api('POST', '/api/tasks/' + t.id + '/run')) }, icon('play'), 'Run now'),
        h('button', { class: 'btn small', disabled: t.locked, onclick: () => editTask(t) }, icon('edit'), 'Edit')));
  }
  function taskResults(t, chats) {
    const d = dialog(h('h2', { translate: 'no' }, t.name),
      h('div', { class: 'list task-results' }, [...chats].sort((a, b) => b.createdAt - a.createdAt).map((c) => h('a', { class: 'list-row', href: '#/c/' + c.id, onclick: () => d.close() },
        c.unread ? h('span', { class: 'dot on', title: tr('New') }) : icon('chat'), h('span', { class: 'grow', translate: 'no' }, c.title), h('small', { class: 'hint' }, whenText(c.createdAt))))),
      h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn', onclick: () => d.close() }, 'Close')));
  }

  // What a task can look things up with: nobody is there to press Allow.
  function taskToolsNote() {
    const tools = (state.tools && state.tools.tools) || [];
    const names = (list) => [...new Set(list.map((t) => t.server))].join(', ');
    const free = names(tools.filter((t) => !t.asks)), asks = names(tools.filter((t) => t.asks));
    return h('div', { class: 'hint task-tools' },
      h('p', {}, free ? tr('It can use: {0}.', free) : tr('There are no tools it can use by itself, so it can’t look up anything new, like the weather or the news.'),
        free ? null : state.user.isAdmin ? [' ', h('a', { href: '#/tools', onclick: (e) => e.target.closest('dialog').close() }, 'Add some under Tools')] : null),
      asks ? h('p', {}, tr('It can’t use tools that ask you first, because you may not be there: {0}.', asks)) : null);
  }
  function editTask(t) {
    t = { name: '', prompt: '', model: '', projectId: '', tools: true, catchUp: true, keep: 30, ...t };
    const s = t.schedule || { kind: 'weekly', days: [0, 1, 2, 3, 4, 5, 6], time: '07:00' };
    const select = (options, value) => { const el = h('select', { class: 'input' }, options.map(([v, l]) => h('option', { value: v }, l))); el.value = String(value); return el; };
    const name = h('input', { class: 'input', value: t.name, maxlength: '80', placeholder: tr('Morning weather and news') });
    const prompt = h('textarea', { class: 'input', rows: 6, placeholder: tr('For example: Look up today’s weather for Saint Paul and the top five news stories, and write a short summary.') });
    prompt.value = t.prompt;
    const allDays = s.kind === 'weekly' && s.days.length === 7;
    const how = select([['daily', 'Every day'], ['weekly', 'On certain days of the week'], ['monthly', 'Every month'], ['hourly', 'Every few hours'], ['once', 'Once']], s.kind === 'weekly' && allDays ? 'daily' : s.kind);
    const time = h('input', { class: 'input', type: 'time', value: s.time, required: true });
    const picked = new Set(s.kind === 'weekly' && !allDays ? s.days : [1, 2, 3, 4, 5]);
    const days = h('div', { class: 'day-picks', role: 'group', 'aria-label': tr('Days') }, [1, 2, 3, 4, 5, 6, 0].map((d) => {
      const b = h('button', { class: 'btn small', type: 'button', 'aria-label': dayName(d, 'long'), translate: 'no', onclick: () => { if (picked.has(d)) picked.delete(d); else picked.add(d); draw(); } }, dayName(d, 'short'));
      const draw = () => { b.classList.toggle('primary', picked.has(d)); b.setAttribute('aria-pressed', String(picked.has(d))); };
      draw();
      return b;
    }));
    const pad = (n) => String(n).padStart(2, '0');
    const soon = new Date(Date.now() + 86400000);
    const date = h('input', { class: 'input', type: 'date', value: s.date || soon.getFullYear() + '-' + pad(soon.getMonth() + 1) + '-' + pad(soon.getDate()) });
    const day = h('input', { class: 'input', type: 'number', min: '1', max: '31', value: s.day || 1 });
    const every = select([1, 2, 3, 4, 6, 8, 12].map((n) => [n, n === 1 ? tr('Every hour') : tr('Every {0} hours', n)]), s.every || 6);
    const only = { weekly: h('div', { class: 'field' }, h('span', {}, 'Days'), days), monthly: field('Day of the month', day, 'In shorter months, 31 means the last day.'), hourly: field('How often', every), once: field('Date', date) };
    const timeLabel = h('span');
    const draw = () => {
      for (const [k, el] of Object.entries(only)) el.hidden = how.value !== k;
      timeLabel.textContent = tr(how.value === 'hourly' ? 'Counted from' : 'Time');
    };
    how.addEventListener('change', draw); draw();
    const model = modelSelect(t.model, 'The model new chats use');
    const project = h('select', { class: 'input' }, h('option', { value: '' }, 'No project'), state.projects.filter((p) => !p.locked).map((p) => h('option', { value: p.id, translate: 'no' }, p.name)));
    project.value = t.projectId;
    if (project.selectedIndex < 0) project.value = '';
    const tools = h('input', { type: 'checkbox', checked: t.tools }), note = taskToolsNote();
    const syncTools = () => { note.hidden = !tools.checked; };
    tools.addEventListener('change', syncTools); syncTools();
    const catchUp = h('input', { type: 'checkbox', checked: t.catchUp });
    const keep = select([...new Set([7, 30, 100, 0, t.keep])].sort((a, b) => (a || Infinity) - (b || Infinity)).map((n) => [n, n ? tr('The newest {0}', n) : tr('All of them')]), t.keep);
    const read = () => {
      const kind = how.value === 'daily' ? 'weekly' : how.value;
      return { kind, time: time.value, ...(kind === 'weekly' ? { days: how.value === 'daily' ? [0, 1, 2, 3, 4, 5, 6] : [...picked].sort() } : {}),
        ...(kind === 'monthly' ? { day: Number(day.value) } : {}), ...(kind === 'hourly' ? { every: Number(every.value) } : {}), ...(kind === 'once' ? { date: date.value } : {}) };
    };
    const showTown = () => { const at = prompt.value.indexOf(TOWN); if (at >= 0) { prompt.focus(); prompt.setSelectionRange(at, at + TOWN.length); } return at >= 0; };
    const save = h('button', { class: 'btn primary', onclick: safe(async () => {
      if (showTown()) throw new Error(tr('Put your town where it says {0}.', TOWN));
      save.disabled = true;
      try {
        const when = read();
        // Saving an old one-time task with a new time turns it on again.
        const again = t.id && !t.enabled && when.kind === 'once' && JSON.stringify(when) !== JSON.stringify({ kind: s.kind, time: s.time, date: s.date });
        await api(t.id ? 'PATCH' : 'POST', '/api/tasks' + (t.id ? '/' + t.id : ''), { name: name.value, prompt: prompt.value, schedule: when, model: model.value,
          projectId: project.value, tools: tools.checked, catchUp: catchUp.checked, keep: Number(keep.value), ...(again ? { enabled: true } : {}) });
      } finally { save.disabled = false; }
      d.close();
      toast(t.id ? 'Saved' : 'Scheduled', 'good');
      drawTasks().catch(() => {});
      if ('Notification' in window && Notification.permission === 'default') Notification.requestPermission().catch(() => {});
    }) }, 'Save');
    const d = dialog(h('h2', {}, t.id ? 'Edit scheduled task' : 'New scheduled task'),
      field('What should it do?', prompt, 'Write it like a chat message. It can’t ask you anything back, so say everything it needs to know.'),
      field('Name', name),
      h('div', { class: 'row task-when' }, field('Runs', how), h('label', { class: 'field' }, timeLabel, time)),
      Object.values(only),
      h('p', { class: 'hint' }, 'Times are by the clock of the computer CoffeeTalk runs on.'),
      h('label', { class: 'row' }, tools, 'Let it use tools, like web search'), note,
      h('details', { class: 'more' }, h('summary', {}, 'More options'),
        field('Model', model),
        state.projects.length ? field('Project', project, 'The answers go in this project and use its instructions and files.') : null,
        field('Answers to keep', keep, 'Older ones are deleted by themselves. Ones you pinned, shared or wrote more in are always kept.'),
        h('label', { class: 'row' }, catchUp, 'If CoffeeTalk wasn’t running at the time, do it as soon as it is')),
      h('div', { class: 'row', style: { marginTop: '1rem' } },
        t.id ? h('button', { class: 'btn danger', onclick: safe(async () => {
          if (!(await confirmDialog('Delete this scheduled task?', 'Its answers stay in your chats.', 'Delete', true))) return;
          await api('DELETE', '/api/tasks/' + t.id); d.close(); await drawTasks();
        }) }, icon('trash'), 'Delete') : null,
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'), save));
    if (!showTown()) prompt.focus();
  }
  // A task has run: say so, outside CoffeeTalk's window when that isn't in front.
  function taskFinished(ev) {
    const good = ev.kind === 'done';
    if (ev.chatId && viewing(ev.chatId) && !document.hidden) { reloadChat(); if (good) return; } // opening it marks it as read
    const title = tr(good ? '{0}: ready' : '{0}: didn’t work', ev.title);
    const go = () => { location.hash = ev.chatId ? '#/c/' + ev.chatId : '#/tasks'; };
    if ((document.hidden || !document.hasFocus()) && 'Notification' in window && Notification.permission === 'granted') {
      try {
        const n = new Notification(title, { body: (ev.text || '').replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/[#*_`>|]+/g, '').trim(), icon: 'icon.svg', tag: 'task-' + (ev.chatId || ev.title) });
        n.onclick = () => { if (inWindowsApp()) window.kaffepratShow(); window.focus(); go(); n.close(); };
        return;
      } catch (_) { /* phones' browsers only allow them another way: show it here */ }
    }
    const el = toast(title, good ? 'good' : 'err');
    el.style.cursor = 'pointer';
    el.addEventListener('click', go);
  }

  // Assistants as preset files, in LM Studio's preset format (so LM Studio can open them) with
  // CoffeeTalk's own details alongside. Import reads both, and a list of them.
  const LMS_KEYS = { temperature: 'llm.prediction.temperature', top_k: 'llm.prediction.topKSampling', top_p: 'llm.prediction.topPSampling',
    min_p: 'llm.prediction.minPSampling', repeat_penalty: 'llm.prediction.repeatPenalty', max_tokens: 'llm.prediction.maxPredictedTokens',
    stop: 'llm.prediction.stopStrings', seed: 'llm.prediction.seed' };
  const CHECKED = new Set(['top_p', 'min_p', 'repeat_penalty', 'max_tokens']);
  function exportAssistant(a) {
    let params = {};
    try { params = JSON.parse(a.params || '{}'); } catch (_) { /* ignore */ }
    const fields = [{ key: 'llm.prediction.systemPrompt', value: a.instructions || '' }];
    for (const [k, key] of Object.entries(LMS_KEYS)) if (params[k] !== undefined) fields.push({ key, value: CHECKED.has(k) ? { checked: true, value: params[k] } : params[k] });
    const slug = (a.name || 'assistant').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'assistant';
    const preset = { identifier: '@local:' + slug, name: a.name, changed: false, operation: { fields }, load: { fields: [] },
      coffeetalk: { version: 1, name: a.name, emoji: a.emoji, instructions: a.instructions, model: a.model, params } };
    const url = URL.createObjectURL(new Blob([JSON.stringify(preset, null, 2)], { type: 'application/json' }));
    const link = h('a', { href: url, download: slug + '.preset.json' });
    document.body.append(link); link.click(); link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  }
  function presetToAssistant(j) {
    if (j.coffeetalk) { const c = j.coffeetalk; return { name: c.name || j.name, emoji: c.emoji || '🤖', instructions: c.instructions || '', model: c.model || '', params: JSON.stringify(c.params || {}) }; }
    const fields = (j.operation && j.operation.fields) || [];
    const byKey = Object.fromEntries(fields.map((f) => [f.key, f.value]));
    const params = {};
    for (const [k, key] of Object.entries(LMS_KEYS)) {
      let v = byKey[key];
      if (v && typeof v === 'object' && !Array.isArray(v)) { if (v.checked === false) continue; v = v.value; }
      if (v !== undefined && v !== null && !(Array.isArray(v) && !v.length)) params[k] = v;
    }
    const ins = byKey['llm.prediction.systemPrompt'] || j.instructions || j.system || '';
    if (!ins && !Object.keys(params).length && !j.name) return null;
    return { name: j.name || 'Imported assistant', emoji: j.emoji || '🤖', instructions: ins, model: j.model || '', params: JSON.stringify(params) };
  }
  function importAssistants() {
    const file = h('input', { type: 'file', accept: '.json,application/json', multiple: true });
    const ta = h('textarea', { class: 'input mono', rows: 8, placeholder: '{ "name": "…", "operation": { "fields": [ … ] } }' });
    const d = dialog(h('h2', {}, 'Import assistants'),
      h('p', { class: 'hint' }, 'Pick preset files saved from CoffeeTalk or LM Studio (LM Studio keeps them in its “config-presets” folder), or paste one.'),
      file, h('div', { style: { margin: '.6rem 0' } }, ta),
      h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const texts = [];
          for (const f of file.files) texts.push(await f.text());
          if (ta.value.trim()) texts.push(ta.value);
          let n = 0;
          for (const t of texts) {
            let j;
            try { j = JSON.parse(t); } catch (e) { throw new Error(tr('That isn’t valid JSON: {0}', e.message)); }
            for (const one of Array.isArray(j) ? j : [j]) {
              const a = presetToAssistant(one);
              if (a) { await api('POST', '/api/assistants', a); n++; }
            }
          }
          if (!n) throw new Error('No assistants found in that.');
          d.close(); toast(tr('Imported {0}', n), 'good'); showAssistants();
        }) }, 'Import')));
  }
  function assistantTabs(on) {
    return h('div', { class: 'tabs', role: 'tablist' }, [['assistants', 'Assistants', '#/assistants'], ['knowledge', 'Knowledge bases', '#/assistants/knowledge'], ['memory', 'Memory', '#/assistants/memory']].map(([id, label, href]) =>
      h('button', { class: on === id ? 'on' : '', role: 'tab', 'aria-selected': String(on === id), onclick: () => { location.hash = href; } }, label)));
  }

  // ---------- memory ----------
  // Facts about the person that CoffeeTalk picked up from their chats, or that they typed in. New
  // chats start out knowing them.
  let forgetting = false; // while the page itself is changing something, or asking about it
  async function showMemory() {
    const d = await api('GET', '/api/memory');
    if (!location.hash.startsWith('#/assistants/memory')) return;
    const change = (fn) => safe(async () => { forgetting = true; try { if (await fn() === false) return; } finally { forgetting = false; } await showMemory(); });
    const input = h('input', { class: 'input', maxlength: '300', placeholder: 'For example: I prefer metric units', 'aria-label': 'Something to remember' });
    const add = h('form', { class: 'row memory-add', onsubmit: (e) => { e.preventDefault(); if (input.value.trim()) change(async () => { await api('POST', '/api/memory', { text: input.value }); })(); } },
      input, h('button', { class: 'btn primary', type: 'submit' }, icon('plus'), 'Add'));
    const from = (m) => { const c = m.chatId && state.chats.find((x) => x.id === m.chatId); return c ? [' · ', h('a', { href: '#/c/' + c.id, translate: 'no' }, c.title)] : null; };
    const row = (m) => h('div', { class: 'list-row' },
      h('div', { class: 'grow' }, h('div', { translate: 'no' }, m.text), h('div', { class: 'sub' }, new Date(m.updatedAt * 1000).toLocaleDateString(), from(m))),
      h('button', { class: 'btn small ghost', 'aria-label': tr('Edit {0}', m.text), title: 'Edit', onclick: change(async () => {
        const text = await promptDialog(tr('Edit memory'), m.text);
        if (text === null || !text.trim() || text.trim() === m.text) return false;
        await api('PUT', '/api/memory/' + m.id, { text });
      }) }, icon('edit')),
      h('button', { class: 'btn small danger', 'aria-label': tr('Delete {0}', m.text), title: 'Delete', onclick: change(async () => { await api('DELETE', '/api/memory/' + m.id); }) }, icon('trash')));
    page('Assistants', assistantTabs('memory'),
      sectionTitle('What CoffeeTalk remembers'),
      memorySwitch(d.on, showMemory),
      h('p', { class: 'hint' }, 'CoffeeTalk picks up lasting facts from what you write, such as where you live or how you like your answers, and uses them in your other chats. Temporary chats and chats you share with someone are left out. Only you can see this list. It’s encrypted and stays on the CoffeeTalk computer.'),
      d.on ? null : h('p', { class: 'hint' }, h('b', {}, 'Memory is off: nothing new is remembered, and this list isn’t used.')),
      d.locked ? h('div', { class: 'empty' }, '🔒 Locked until you sign in with your password.') : [
        add,
        d.memories.length >= d.max ? h('p', { class: 'hint' }, h('b', {}, 'Memory is full. Delete something to make room.')) : null,
        d.memories.length ? h('div', { class: 'list', id: 'memory-list' }, d.memories.slice().reverse().map(row))
          : h('div', { class: 'empty' }, h('p', {}, 'Nothing yet. Tell the AI about yourself in a chat, or add something here.')),
        d.memories.length > 1 ? h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn danger', onclick: change(async () => {
          if (!(await confirmDialog(tr('Delete everything it remembers?'), 'Your chats stay. This can’t be undone.', 'Delete everything', true))) return false;
          await api('DELETE', '/api/memory');
        }) }, icon('trash'), 'Delete everything')) : null]);
  }
  function memorySwitch(on, after) {
    const box = h('input', { type: 'checkbox', role: 'switch', checked: on });
    box.addEventListener('change', safe(async () => {
      try { await api('PUT', '/api/memory', { on: box.checked }); } catch (e) { box.checked = !box.checked; throw e; }
      if (after) await after();
    }));
    return h('label', { class: 'switch' }, box, 'Remember things about me');
  }
  // Something was remembered or changed, here or on another device: the open chat it came from says
  // so under its last reply, and the Memory page shows the list as it is now.
  function memoryChanged(ev) {
    if (location.hash.startsWith('#/assistants/memory')) {
      const typing = $('.memory-add input')?.value || document.querySelector('dialog[open]');
      if (ev.origin !== clientId && !forgetting && !typing) showMemory().catch(() => {});
      return;
    }
    if (!ev.text || !viewing(ev.chatId) || writingHere()) return;
    const last = [...document.querySelectorAll('#msgs .msg.assistant')].pop();
    if (!last) return;
    last.querySelector('.memory-note')?.remove();
    last.append(h('a', { class: 'memory-note', href: '#/assistants/memory' }, icon('bookmark'), h('span', {}, tr('Remembered: {0}', ev.text))));
    scrollDown();
  }

  // ---------- knowledge bases ----------
  // Collections of a person's documents. Chats that use one get the passages that best match each
  // question, and the model says which ones its answer came from.
  async function refreshKnowledge() { state.knowledge = await api('GET', '/api/knowledge'); drawKnowledgeButton(); }
  async function showKnowledge(id) {
    if (id) return showKnowledgeBase(id);
    await refreshKnowledge();
    const make = safe(async () => {
      const name = await promptDialog(tr('New knowledge base'), '');
      if (name === null || !name.trim()) return;
      const kb = await api('POST', '/api/knowledge', { name: name.trim() });
      location.hash = '#/assistants/knowledge/' + kb.id;
    });
    page('Assistants', assistantTabs('knowledge'),
      sectionTitle('Your knowledge bases', h('button', { class: 'btn primary', onclick: make }, icon('plus'), 'New knowledge base')),
      h('p', { class: 'hint' }, 'Put manuals, notes, papers and other documents in a knowledge base, then choose it for a chat with the book button by the message box. With each question, CoffeeTalk finds the passages that match best and the model cites them, like [1], so you can check where the answer came from. Only you can see your knowledge bases.'),
      state.knowledge.length ? h('div', { class: 'grid' }, state.knowledge.map((k) => h('div', { class: 'card model-card' },
        h('div', { style: { fontSize: '2rem' } }, '📚'), h('h3', { style: { margin: 0 }, translate: 'no' }, k.name),
        k.locked ? h('p', { class: 'hint' }, '🔒 Locked until you sign in with your password.')
          : h('p', { class: 'hint' }, plural(k.docs, '1 document', '{0} documents') + ' · ' + fmtBytes(k.size) + ' · ' + (k.embedModel ? tr('searches by meaning') : tr('searches by words'))),
        h('div', { class: 'row' },
          h('button', { class: 'btn primary small', disabled: !!k.locked, onclick: () => { state.pendingKnowledge = [k.id]; state.pendingAssistant = ''; location.hash = '#/'; } }, icon('chat'), 'Chat'),
          h('a', { class: 'btn small', href: '#/assistants/knowledge/' + k.id }, icon('edit'), 'Open')))))
        : h('div', { class: 'empty' }, h('p', {}, 'No knowledge bases yet.'), h('button', { class: 'btn warm', onclick: make }, 'Make one')));
  }

  // The text of a file for a knowledge base, or '' after saying why there's none.
  async function readForKnowledge(file) {
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    let text;
    try {
      if (ext === 'pdf') {
        const r = await readPDF(file);
        text = r.text;
        if (!text && r.empty.length) { toast(tr('{0} is scanned pages, with no text in it, so it can’t be searched. CoffeeTalk can’t read text in pictures yet.', file.name), 'err'); return ''; }
        if (r.empty.length) toast(r.empty.length === 1 ? tr('{0}: a scanned page has no text and was left out.', file.name) : tr('{0}: {1} scanned pages have no text and were left out.', file.name, r.empty.length), 'good');
      } else text = await readDocument(file, ext);
    } catch (e) { toast(e.message && /password/i.test(e.message) ? e.message : tr('Couldn’t read {0}. Try saving it as a .txt file.', file.name), 'err'); return ''; }
    text = (text || '').replace(/\r\n?/g, '\n').trim();
    if (!text) toast(tr('No text found in {0}', file.name), 'err');
    return text;
  }

  async function showKnowledgeBase(id) {
    let d;
    try { d = await api('GET', '/api/knowledge/' + encodeURIComponent(id)); } catch (e) { toast(e.message, 'err'); location.hash = '#/assistants/knowledge'; return; }
    const kb = d.knowledge;
    const embedders = state.models.filter(isEmbedding);
    const progress = h('div', { class: 'kb-progress', 'aria-live': 'polite' });
    const docsBox = h('div', { class: 'list' });
    const total = d.docs.reduce((a, x) => a + x.chunks, 0), vectors = d.docs.reduce((a, x) => a + x.vectors, 0);
    const reload = () => showKnowledgeBase(id);
    let busy = false;
    // Gives passages their search vectors, a batch at a time, showing how far along it is.
    const prepare = async () => {
      for (;;) {
        progress.replaceChildren(h('span', { class: 'dots' }, h('i'), h('i'), h('i')), ' ', tr('Getting it ready to search by meaning…'));
        const r = await api('POST', '/api/knowledge/' + kb.id + '/embed');
        progress.replaceChildren(h('div', { class: 'progress' }, h('i', { style: { width: (r.total ? 100 * r.done / r.total : 100) + '%' } })), h('div', { class: 'hint' }, tr('{0} of {1} passages ready', r.done, r.total)));
        if (r.done >= r.total || !r.now) break;
      }
    };
    const fileIn = h('input', { type: 'file', accept: DOC_TYPES, multiple: true, class: 'sr', 'aria-hidden': 'true', tabindex: '-1' });
    const addFiles = safe(async (files) => {
      if (busy) return;
      busy = true;
      try {
        for (const file of files) {
          progress.replaceChildren(h('span', { class: 'dots' }, h('i'), h('i'), h('i')), ' ', tr('Reading {0}…', file.name));
          const text = await readForKnowledge(file);
          if (!text) continue;
          await api('POST', '/api/knowledge/' + kb.id + '/docs', { name: file.name, text });
        }
        if (kb.embedModel) await prepare();
      } finally { busy = false; progress.replaceChildren(); }
      await refreshKnowledge();
      reload();
    });
    fileIn.addEventListener('change', () => { const f = [...fileIn.files]; fileIn.value = ''; addFiles(f); });

    const modelSel = h('select', { class: 'input', 'aria-label': 'Search by meaning with' },
      h('option', { value: '' }, 'Words only'),
      embedders.map((m) => h('option', { value: m.id }, m.name)));
    modelSel.value = embedders.some((m) => m.id === kb.embedModel) ? kb.embedModel : '';
    modelSel.addEventListener('change', safe(async () => {
      await api('PUT', '/api/knowledge/' + kb.id, { embedModel: modelSel.value });
      if (modelSel.value && total) await prepare().catch((e) => toast(e.message, 'err'));
      await refreshKnowledge();
      reload();
    }));

    d.docs.forEach((doc) => docsBox.append(h('div', { class: 'card kb-doc' },
      h('div', { class: 'row' }, icon('file'), h('b', { class: 'grow', translate: 'no' }, doc.name),
        h('span', { class: 'hint' }, fmtBytes(doc.size) + ' · ' + plural(doc.chunks, '1 passage', '{0} passages')),
        h('button', { class: 'btn ghost icon small', 'aria-label': tr('Remove {0}', doc.name), title: tr('Remove {0}', doc.name), onclick: safe(async () => {
          if (!(await confirmDialog(tr('Remove {0}?', doc.name), 'It’s taken out of this knowledge base. Replies that already cited it keep their quotes.', 'Remove', true))) return;
          await api('DELETE', '/api/knowledge/' + kb.id + '/docs/' + doc.id);
          await refreshKnowledge(); reload();
        }) }, icon('trash'))))));

    const q = h('input', { class: 'input', type: 'search', placeholder: tr('For example: how long does the battery last?') });
    const results = h('div', { class: 'list' });
    const search = safe(async () => {
      if (!q.value.trim()) { results.replaceChildren(); return; }
      const r = await api('GET', '/api/knowledge/' + kb.id + '/search?q=' + encodeURIComponent(q.value));
      results.replaceChildren(...(r.results.length ? r.results.map((x, i) => h('div', { class: 'card kb-hit' },
        h('div', { class: 'row' }, h('span', { class: 'pill' }, String(i + 1)), h('b', { class: 'grow', translate: 'no' }, sourceLabel(x)),
          h('span', { class: 'hint' }, (x.words > 0 ? tr('words {0}', x.words.toFixed(1)) : '') + (x.meaning >= 0 ? (x.words > 0 ? ' · ' : '') + tr('meaning {0}', x.meaning.toFixed(2)) : ''))),
        h('p', { class: 'kb-hit-text', translate: 'no' }, x.text.length > 500 ? x.text.slice(0, 500) + '…' : x.text)))
        : [h('p', { class: 'hint' }, 'Nothing matched. Try other words, or turn on searching by meaning.')]),
        r.meaningError ? h('p', { class: 'error-text' }, r.meaningError) : '');
    });
    q.addEventListener('keydown', (e) => { if (e.key === 'Enter') search(); });

    const rename = safe(async () => {
      const name = await promptDialog(tr('Rename'), kb.name);
      if (name === null || !name.trim()) return;
      await api('PUT', '/api/knowledge/' + kb.id, { name: name.trim() });
      await refreshKnowledge(); reload();
    });
    const del = safe(async () => {
      if (!(await confirmDialog(tr('Delete “{0}”?', kb.name), 'Its documents are deleted. Chats that used it keep their answers and quotes.', 'Delete', true))) return;
      await api('DELETE', '/api/knowledge/' + kb.id);
      await refreshKnowledge();
      location.hash = '#/assistants/knowledge';
    });
    const dropTarget = h('div', { class: 'card kb-drop' },
      h('p', { style: { margin: 0 } }, 'Add PDF, Word, PowerPoint, OpenDocument, text, Markdown, CSV and code files. Scanned pages need their text first: CoffeeTalk can’t read text in pictures yet.'),
      h('div', { class: 'row', style: { marginTop: '.8rem' } }, h('button', { class: 'btn primary', onclick: () => fileIn.click() }, icon('plus'), 'Add files'), fileIn),
      progress);
    dropTarget.addEventListener('dragover', (e) => { e.preventDefault(); dropTarget.classList.add('over'); });
    dropTarget.addEventListener('dragleave', () => dropTarget.classList.remove('over'));
    dropTarget.addEventListener('drop', (e) => { e.preventDefault(); dropTarget.classList.remove('over'); addFiles([...e.dataTransfer.files]); });

    page('Assistants', assistantTabs('knowledge'),
      h('div', { class: 'row', style: { marginBottom: '.6rem' } },
        h('a', { class: 'btn ghost small', href: '#/assistants/knowledge' }, '← ', 'Knowledge bases'), h('span', { class: 'spacer' }),
        h('button', { class: 'btn primary small', onclick: () => { state.pendingKnowledge = [kb.id]; state.pendingAssistant = ''; location.hash = '#/'; } }, icon('chat'), 'Chat with it'),
        d.docs.length ? h('button', { class: 'btn small', onclick: safe(() => study.make(null, kb.id)) }, icon('cards'), 'Make flashcards') : null),
      sectionTitle(h('span', { translate: 'no' }, '📚 ' + kb.name),
        h('button', { class: 'btn ghost icon', 'aria-label': 'Rename', title: tr('Rename'), onclick: rename }, icon('edit')),
        h('button', { class: 'btn ghost icon', 'aria-label': 'Delete', title: tr('Delete'), onclick: del }, icon('trash'))),
      h('div', { class: 'card' },
        h('h3', { style: { marginTop: 0 } }, 'How it searches'),
        h('p', { class: 'hint' }, 'By words, it finds passages that use the words of the question. With an embedding model it also finds passages that mean the same thing in other words, in any language.'),
        field('Search by meaning with', modelSel, embedders.length ? null
          : h('span', {}, 'No embedding model yet. ', h('a', { href: '#/models/free' }, 'Download EmbeddingGemma'), ' (300 MB) from Free models, or turn on “Embedding model” in a model’s settings.')),
        kb.embedModel && total && vectors < total ? h('div', { class: 'row' }, h('span', { class: 'hint grow' }, tr('{0} of {1} passages ready', vectors, total)),
          h('button', { class: 'btn small', onclick: safe(async () => { await prepare(); reload(); }) }, 'Get them ready')) : null),
      sectionTitle(tr('Documents ({0})', d.docs.length)), dropTarget, docsBox,
      d.docs.length ? [sectionTitle('Try a search'), h('div', { class: 'row' }, h('div', { class: 'grow' }, q), h('button', { class: 'btn', onclick: search }, icon('search'), 'Search')), results] : null);
  }

  // ---------- flashcards and quizzes (study.js) ----------
  const study = KPStudy({ h, $, api, tr, icon, dialog, confirmDialog, promptDialog, field, page, sectionTitle, toast, safe, plural, state, whereText, locale, modelSelect, okToLoad, readForKnowledge, refreshKnowledge,
    docTypes: DOC_TYPES, chatModels, modelFor: (id) => state.models.find((m) => m.id === (id || state.defaultModel)) || chatModels()[0], drawSidebar: () => renderChatList() });

  // ---------- tools (MCP servers) ----------
  async function showTools() {
    const mineBox = h('div');
    const drawMine = async () => {
      await loadTools();
      const t = state.tools.tools;
      mineBox.replaceChildren(h('div', { class: 'card' },
        h('h3', {}, t.length ? tr('🔧 {0} tools you can use', t.length) : '🔧 No tools yet'),
        t.length ? h('p', { class: 'hint' }, 'In a chat, the wrench button next to the message box turns tools on or off. CoffeeTalk asks before using a tool unless it’s marked as safe to run without asking.')
          : h('p', { class: 'hint' }, state.user.isAdmin ? 'Add some below. They work with models that can call tools, like Qwen, gpt-oss, Mistral Small and Gemma.' : 'Ask an admin to add tools and share them with everyone.'),
        t.length ? h('ul', { class: 'tool-list' }, t.map((x) => h('li', {}, h('b', {}, x.server + ' · ' + (x.title || x.name)), x.asks ? null : h('span', { class: 'pill gold' }, 'runs without asking'), h('div', { class: 'hint' }, x.description)))) : null,
        t.length ? h('button', { class: 'btn small', onclick: safe(async () => { await api('DELETE', '/api/tools/approvals'); toast('CoffeeTalk will ask again before using tools', 'good'); drawMine(); }) }, 'Forget my “Always allow” choices') : null));
    };
    const kids = [
      h('p', { class: 'hint' }, 'Tools let models do more than talk: search the web, read pages, check the time, work with files and more. They use MCP (Model Context Protocol), the same standard Jan, Claude and many other apps use, so thousands of free tool servers work here.'),
      sectionTitle('Your tools'), mineBox,
    ];
    if (state.user.isAdmin) kids.push(sectionTitle('Tool servers', h('button', { class: 'btn', onclick: () => troubleshootTools() }, '🩺 ', 'Troubleshoot'), h('button', { class: 'btn primary', onclick: () => addToolServer() }, icon('plus'), 'Add')), h('div', { id: 'mcp-box' }));
    page('Tools', ...kids);
    drawMine();
    if (state.user.isAdmin) every(3000, safe(drawMCP));
  }

  let mcpState = null;
  async function drawMCP() {
    const box = $('#mcp-box');
    if (!box) return;
    if (box.querySelector('details[open], input:focus')) return; // don't redraw under someone's fingers
    mcpState = await api('GET', '/api/mcp');
    const status = Object.fromEntries(mcpState.status.map((x) => [x.id, x]));
    const save = async (list) => { mcpState = await api('PUT', '/api/mcp', { servers: list }); drawMCP(); loadTools(); };
    const cards = mcpState.servers.map((c, i) => {
      const st = status[c.id] || { state: 'off', tools: [] };
      const on = h('input', { type: 'checkbox', checked: c.enabled });
      on.addEventListener('change', safe(async () => { const list = mcpState.servers.slice(); list[i] = { ...c, enabled: on.checked }; await save(list); }));
      const dot = { ready: 'on', starting: 'warn', error: 'bad', off: '' }[st.state] || '';
      const label = { ready: tr('{0} tools ready', st.tools.length), starting: 'Starting…', error: 'Problem', off: 'Off' }[st.state] || st.state;
      return h('div', { class: 'card mcp-card' },
        h('div', { class: 'row' },
          h('h3', { style: { margin: 0, flex: 1 } }, c.name),
          h('span', { class: 'row', style: { gap: '.4em', fontWeight: 700, fontSize: '.88rem' } }, h('span', { class: 'dot ' + dot }), label),
          h('label', { class: 'switch' }, on, '')),
        c.transport === 'builtin' ? h('div', { class: 'hint' }, 'Built into CoffeeTalk') : h('div', { class: 'hint mono' }, c.transport === 'http' ? c.url : [c.command, ...(c.args || [])].join(' ')),
        st.error ? h('div', { class: 'callout', style: { marginTop: '.5em' } }, st.error,
          st.retryIn ? h('div', { class: 'hint' }, st.retryIn < 90 ? tr('CoffeeTalk will try again by itself in {0} seconds. Replies don’t wait for it.', st.retryIn) : tr('CoffeeTalk will try again by itself in {0} minutes. Replies don’t wait for it.', Math.round(st.retryIn / 60))) : null) : null,
        st.tools.length ? h('details', {}, h('summary', {}, 'Tools: ' + st.tools.map((t) => t.name).join(', ')), h('ul', { class: 'tool-list' }, st.tools.map((t) => h('li', {}, h('b', {}, t.name), h('div', { class: 'hint' }, t.description))))) : null,
        h('div', { class: 'row', style: { marginTop: '.6em', flexWrap: 'wrap' } },
          h('span', { class: 'pill' + (c.everyone ? ' river' : ' grey') }, c.everyone ? 'Everyone can use it' : 'Admins only'),
          h('span', { class: 'pill' + (c.autoApprove ? ' gold' : ' grey') }, c.autoApprove ? 'Runs without asking' : 'Asks first'),
          h('span', { class: 'spacer' }),
          c.enabled ? h('button', { class: 'btn small', onclick: safe(async () => { await api('POST', '/api/mcp/' + c.id + '/restart'); toast(tr('Restarting {0}', c.name), 'good'); setTimeout(drawMCP, 800); }) }, icon('refresh'), 'Restart') : null,
          h('button', { class: 'btn small' + (st.state === 'error' ? ' warm' : ''), onclick: () => troubleshootTools(c) }, '🩺 ', 'Troubleshoot'),
          h('button', { class: 'btn small', onclick: () => editToolServer(c, (n) => { const list = mcpState.servers.slice(); list[i] = n; return save(list); }) }, icon('edit'), 'Edit'),
          h('button', { class: 'btn ghost small', onclick: safe(async () => { if (!(await confirmDialog(tr('Remove {0}?', c.name), 'Its tools stop being available.', 'Remove', true))) return; await save(mcpState.servers.filter((x) => x.id !== c.id)); }) }, icon('trash'))));
    });
    box.replaceChildren(...(cards.length ? cards : [h('div', { class: 'empty' }, h('p', {}, 'No tool servers yet.'), h('button', { class: 'btn warm', onclick: () => addToolServer() }, icon('plus'), 'Add tools'))]),
      ...(mcpState.mobile ? [h('p', { class: 'hint' }, 'On a phone, only tool servers with a web address work. Programs need the CoffeeTalk computer.')] : []));
  }

  // The Add tools window: CoffeeTalk's own one-click tools by category, a search box over them,
  // and below that search results from the official MCP Registry (thousands of tool servers).
  function addToolServer() {
    if (!mcpState) return;
    const have = new Set(mcpState.servers.map((c) => c.preset).filter(Boolean));
    const addPreset = (p) => safe(async () => {
      const values = (p.inputs || []).length ? await presetInputs(p) : {};
      if (!values) return;
      const fill = (x) => (x || '').replace(/\{(\w+)\}/g, (m, k) => (k in values ? values[k] : m));
      const usesEmpty = (x) => (p.inputs || []).some((inp) => inp.optional && !values[inp.key] && x.includes('{' + inp.key + '}'));
      const headers = Object.fromEntries(Object.entries(p.headers || {}).filter(([, v]) => !usesEmpty(v)).map(([k, v]) => [k, fill(v)]));
      const env = Object.fromEntries(Object.entries(p.env || {}).filter(([, v]) => !usesEmpty(v)).map(([k, v]) => [k, fill(v)]));
      const c = { name: p.name, transport: p.transport, command: p.command, args: (p.args || []).filter((x) => !usesEmpty(x)).map(fill), env, url: fill(p.url), headers, enabled: true, everyone: p.transport === 'builtin', autoApprove: p.autoApprove, preset: p.id };
      mcpState = await api('PUT', '/api/mcp', { servers: [...mcpState.servers, c] });
      have.add(p.id);
      d.close();
      toast(p.transport === 'stdio' ? tr('Added {0}. The first start downloads it, which can take a minute.', p.name) : tr('Added {0}.', p.name), 'good');
      drawMCP(); setTimeout(loadTools, p.transport === 'stdio' ? 3000 : 800);
    });
    const needsComputer = (p) => mcpState.mobile && p.transport === 'stdio';
    const otherOS = (p) => p.os && p.os !== mcpState.os;
    const kindPill = (p) => p.transport === 'builtin' ? h('span', { class: 'pill' }, 'Built in')
      : p.transport === 'http' ? h('span', { class: 'pill river' }, 'Web address')
        : h('span', { class: 'pill grey' }, { npx: 'Node.js', uvx: 'Python', docker: 'Docker', dnx: '.NET' }[p.command] || 'Program');
    const addButton = (p) => have.has(p.id) ? h('span', { class: 'pill' }, icon('check'), 'Added')
      : otherOS(p) ? h('span', { class: 'pill grey' }, tr('Only on {0}', p.os === 'windows' ? 'Windows' : p.os))
        : needsComputer(p) ? h('span', { class: 'pill grey' }, 'Needs the computer')
          : h('button', { class: 'btn primary small', onclick: addPreset(p) }, icon('plus'), 'Add');
    const presetCard = (p) => h('div', { class: 'card preset' },
      h('div', { class: 'row' }, h('span', { style: { fontSize: '1.6rem' } }, p.emoji), h('h3', { style: { margin: 0, flex: 1 } }, p.name)),
      h('p', { class: 'hint' }, p.about),
      h('div', { class: 'row', style: { flexWrap: 'wrap' } }, kindPill(p), p.autoApprove ? h('span', { class: 'pill gold' }, 'read-only') : null,
        (p.inputs || []).some((i) => i.secret && !i.optional) ? h('span', { class: 'pill grey' }, 'needs a key') : null),
      h('div', { class: 'row' },
        h('a', { href: p.homepage, target: '_blank', rel: 'noopener', class: 'hint' }, p.license),
        h('span', { class: 'spacer' }), addButton(p)));
    const search = h('input', { class: 'input', type: 'search', placeholder: tr('Search {0} ready-made tools and the MCP Registry…', mcpState.presets.length) });
    const mine = h('div');
    const reg = h('div');
    const words = () => search.value.toLowerCase().split(/\s+/).filter(Boolean);
    const matches = (p) => { const text = [p.name, p.about, p.category, p.keywords || ''].join(' ').toLowerCase(); return words().every((w) => text.includes(w)); };
    const drawMine = () => {
      const found = mcpState.presets.filter(matches);
      const cats = (mcpState.categories || []).filter((c) => found.some((p) => p.category === c));
      mine.replaceChildren(...(found.length ? cats.flatMap((c) => [h('h3', { style: { margin: '1rem 0 .5rem' } }, c), h('div', { class: 'preset-grid' }, found.filter((p) => p.category === c).map(presetCard))])
        : [h('p', { class: 'hint' }, 'None of CoffeeTalk’s ready-made tools match. See the MCP Registry results below.')]));
    };
    let cursor = '', regQuery = null;
    const regCard = (e) => {
      const opts = e.options || [];
      const pick = opts.length > 1 ? h('select', { class: 'input', style: { width: 'auto' } }, opts.map((o, i) => h('option', { value: i }, o.transport === 'http' ? tr('Web address') : ({ npx: 'npm (Node.js)', uvx: 'PyPI (Python)', docker: 'Docker', dnx: 'NuGet (.NET)' }[o.command] || o.command)))) : null;
      const chosen = () => opts[pick ? Number(pick.value) : 0];
      const added = opts.length && have.has(opts[0].id);
      return h('div', { class: 'card preset' },
        h('div', { class: 'row' }, h('span', { style: { fontSize: '1.6rem' } }, '🧩'), h('h3', { style: { margin: 0, flex: 1 }, translate: 'no' }, e.name)),
        h('p', { class: 'hint', translate: 'no' }, e.about || e.id),
        e.note ? h('p', { class: 'hint' }, e.note) : null,
        h('div', { class: 'row', style: { flexWrap: 'wrap' } }, h('span', { class: 'hint mono', title: e.id }, e.id.length > 40 ? e.id.slice(0, 40) + '…' : e.id), e.version ? h('span', { class: 'pill grey' }, 'v' + e.version) : null),
        h('div', { class: 'row' },
          e.homepage ? h('a', { href: e.homepage, target: '_blank', rel: 'noopener', class: 'hint' }, 'Its page') : null,
          h('span', { class: 'spacer' }), pick,
          added ? h('span', { class: 'pill' }, icon('check'), 'Added')
            : opts.length ? h('button', { class: 'btn small', onclick: (ev) => { const o = chosen(); if (needsComputer(o)) { toast('That one needs the computer: add it there.', 'err'); return; } addPreset(o)(ev); } }, icon('plus'), 'Add') : null));
    };
    const runRegistry = safe(async (more) => {
      const q = search.value.trim();
      if (!more) { cursor = ''; regQuery = q; }
      const status = h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), 'Searching the MCP Registry…');
      if (!more) reg.replaceChildren(h('h3', { style: { margin: '1.4rem 0 .5rem' } }, 'From the MCP Registry'), status); else reg.append(status);
      const page = await api('GET', '/api/mcp/registry?q=' + encodeURIComponent(q) + (more ? '&cursor=' + encodeURIComponent(cursor) : ''));
      if (q !== regQuery) return; // a newer search started
      status.remove();
      reg.querySelector('.reg-more')?.remove();
      let grid = reg.querySelector('.preset-grid');
      if (!grid) { grid = h('div', { class: 'preset-grid' }); reg.append(grid, h('p', { class: 'hint' }, 'These come from registry.modelcontextprotocol.io, the official list of MCP servers. Anyone can publish there, so check a server’s page before adding it, and only give it keys it needs.')); }
      grid.append(...page.servers.map(regCard));
      if (!page.servers.length && !more) grid.replaceWith(h('p', { class: 'hint' }, 'Nothing in the registry matches. Try another word.'));
      cursor = page.next || '';
      if (cursor && page.servers.length) reg.append(h('button', { class: 'btn reg-more', onclick: () => runRegistry(true) }, 'More from the registry'));
    });
    let timer;
    search.addEventListener('input', () => { drawMine(); clearTimeout(timer); timer = setTimeout(() => runRegistry(false), 450); });
    search.addEventListener('keydown', (e) => { if (e.key === 'Enter') { clearTimeout(timer); runRegistry(false); } });
    drawMine();
    const d = dialog(h('h2', {}, 'Add tools'),
      h('p', { class: 'hint' }, 'One click adds them. Built-in tools work right away; tools for your accounts ask for a key; programs download the first time they start (CoffeeTalk fetches Node or Python helpers itself if needed).'),
      search, mine, reg,
      h('div', { class: 'row', style: { marginTop: '1rem', flexWrap: 'wrap' } },
        h('button', { class: 'btn', onclick: () => { d.close(); editToolServer(null, (n) => api('PUT', '/api/mcp', { servers: [...mcpState.servers, n] }).then((st) => { mcpState = st; drawMCP(); setTimeout(loadTools, 3000); })); } }, icon('plug'), 'Your own server'),
        h('button', { class: 'btn', onclick: () => { d.close(); importToolServers(); } }, 'Paste a config (Claude, Jan, Cursor)'),
        h('button', { class: 'btn', onclick: () => runRegistry(false) }, icon('search'), 'Browse the MCP Registry'),
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn ghost', onclick: () => d.close() }, 'Close')));
    d.classList.add('wide');
    setTimeout(() => search.focus(), 50);
  }

  // The tool troubleshooter: checks one server (or everything) and says what to do in plain words.
  const CHECK_ICON = { ok: '✅', info: 'ℹ️', warn: '⚠️', fail: '❌' };
  function checksList(checks) {
    return h('ul', { class: 'check-list' }, checks.map((c) => h('li', { class: 'check ' + c.status },
      h('span', { class: 'check-icon', 'aria-hidden': 'true' }, CHECK_ICON[c.status] || '•'),
      h('div', {}, h('b', {}, c.name), ' ', h('span', {}, c.detail), c.fix ? h('div', { class: 'hint' }, '→ ', c.fix) : null))));
  }
  function diagnosisText(list, general) {
    const lines = ['CoffeeTalk tool troubleshooter'];
    const out = (checks) => checks.forEach((c) => lines.push('  [' + c.status + '] ' + c.name + ': ' + c.detail + (c.fix ? ' → ' + c.fix : '')));
    if (general) { lines.push('General'); out(general); }
    list.forEach((dg) => { lines.push(dg.name + ': ' + dg.summary); out(dg.checks); if (dg.log) lines.push('  Messages:\n' + dg.log.split('\n').slice(-25).map((l) => '    ' + l).join('\n')); });
    return lines.join('\n');
  }
  async function troubleshootTools(server) {
    const body = h('div', {}, h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')),
      server ? tr('Checking {0}… a test start can take a minute.', server.name) : 'Checking your model and every tool server… a test start can take a minute.'));
    let text = '';
    const copyBtn = h('button', { class: 'btn', disabled: true, onclick: () => clip(text).then(() => toast('Copied', 'good')) }, 'Copy the results');
    const d = dialog(h('h2', {}, server ? tr('Troubleshoot {0}', server.name) : 'Troubleshoot tools'), body,
      h('div', { class: 'row end', style: { marginTop: '1rem' } }, copyBtn,
        server && server.enabled ? h('button', { class: 'btn', onclick: safe(async () => { await api('POST', '/api/mcp/' + server.id + '/restart'); toast(tr('Restarting {0}', server.name), 'good'); }) }, icon('refresh'), 'Restart it') : null,
        h('button', { class: 'btn primary', onclick: () => d.close() }, 'Close')));
    d.classList.add('wide');
    try {
      const sections = [];
      if (server) {
        const dg = await api('POST', '/api/mcp/' + server.id + '/diagnose');
        text = diagnosisText([dg]);
        sections.push(h('p', {}, h('b', {}, dg.summary)), checksList(dg.checks));
        if (dg.log) sections.push(h('details', {}, h('summary', {}, 'Messages from the tool itself'), h('div', { class: 'code-box', style: { maxHeight: '40vh', overflow: 'auto' } }, dg.log)));
      } else {
        const r = await api('POST', '/api/mcp/diagnose');
        text = diagnosisText(r.servers, r.general);
        sections.push(h('h3', {}, 'Your model and settings'), checksList(r.general));
        r.servers.forEach((dg) => sections.push(h('details', { open: dg.status === 'fail' || dg.status === 'warn' }, h('summary', {}, CHECK_ICON[dg.status] + ' ', h('b', {}, dg.name), ' · ', dg.summary),
          checksList(dg.checks), dg.log ? h('div', { class: 'code-box', style: { maxHeight: '30vh', overflow: 'auto' } }, dg.log) : null)));
      }
      body.replaceChildren(...sections);
      copyBtn.disabled = false;
    } catch (e) { body.replaceChildren(h('p', { class: 'error-text' }, e.message)); }
  }

  // Asks for everything a preset needs (an address, a token, a file) in one form. Resolves to the
  // answers, or null if cancelled.
  function presetInputs(p) {
    return new Promise((resolve) => {
      let done = false;
      const finish = (v) => { if (!done) { done = true; resolve(v); } };
      const boxes = p.inputs.map((inp) => {
        const el = h('input', { class: 'input' + (inp.secret ? '' : ' mono'), type: inp.secret ? 'password' : 'text', value: inp.default || '', placeholder: inp.placeholder || '', autocomplete: 'off', spellcheck: 'false' });
        const help = [inp.help ? tr(inp.help) : null, inp.helpUrl ? h('a', { href: inp.helpUrl, target: '_blank', rel: 'noopener' }, tr('Open the page where it’s made')) : null].filter(Boolean);
        return { inp, el, f: field(inp.label, el, help.length ? h('span', {}, ...help.flatMap((x, i) => (i ? [' ', x] : [x]))) : undefined) };
      });
      const err = h('div', { class: 'callout', hidden: true });
      const ok = () => {
        const values = {};
        for (const { inp, el } of boxes) {
          let v = el.value.trim();
          if (inp.kind === 'url') {
            v = v.replace(/\/+$/, '');
            if (v && !/^https?:\/\//i.test(v)) v = 'http://' + v;
          }
          if (!v && !inp.optional) { err.textContent = tr('{0} is needed.', tr(inp.label)); err.hidden = false; el.focus(); return; }
          values[inp.key] = v;
        }
        finish(values); d.close();
      };
      const d = dialog(h('h2', {}, p.emoji + ' ' + tr(p.name)),
        h('p', { class: 'hint' }, tr(p.about)),
        ...boxes.map((b) => b.f), err,
        p.inputs.some((i) => i.secret) ? h('p', { class: 'hint' }, 'Tokens are kept on the CoffeeTalk computer and only sent to that service.') : null,
        h('div', { class: 'row end' },
          h('button', { class: 'btn', onclick: () => { finish(null); d.close(); } }, 'Cancel'),
          h('button', { class: 'btn primary', onclick: ok }, icon('plus'), 'Add')));
      boxes.forEach(({ el }) => el.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); ok(); } }));
      d.addEventListener('close', () => finish(null));
      setTimeout(() => boxes[0] && boxes[0].el.focus(), 50);
    });
  }

  // Splits a command line into words, keeping "quoted parts" together.
  function splitArgs(s) {
    const out = [];
    s.replace(/"([^"]*)"|'([^']*)'|(\S+)/g, (m, a, b, c) => { out.push(a ?? b ?? c); return ''; });
    return out;
  }
  const kvText = (o, sep) => Object.entries(o || {}).map(([k, v]) => k + sep + v).join('\n');
  function kvParse(text, sep) {
    const out = {};
    text.split('\n').forEach((line) => { const i = line.indexOf(sep); if (i > 0) out[line.slice(0, i).trim()] = line.slice(i + sep.length).trim(); });
    return out;
  }

  function editToolServer(c, onSave) {
    c = c || { name: '', transport: 'stdio', command: '', args: [], env: {}, url: '', headers: {}, enabled: true, everyone: false, autoApprove: false };
    const name = h('input', { class: 'input', value: c.name, placeholder: 'Weather' });
    const kind = h('select', { class: 'input' }, h('option', { value: 'stdio' }, 'A program on this computer (npx, uvx, …)'), h('option', { value: 'http' }, 'A web address (Streamable HTTP or SSE)'));
    if (c.transport === 'builtin') kind.append(h('option', { value: 'builtin' }, 'Built into CoffeeTalk'));
    kind.value = c.transport || 'stdio';
    kind.disabled = c.transport === 'builtin';
    const cmd = h('input', { class: 'input mono', value: [c.command, ...(c.args || [])].filter(Boolean).map((a) => (/\s/.test(a) ? '"' + a + '"' : a)).join(' '), placeholder: 'npx -y @modelcontextprotocol/server-everything' });
    const env = h('textarea', { class: 'input mono', rows: 3, placeholder: 'API_KEY=…' });
    env.value = kvText(c.env, '=');
    const url = h('input', { class: 'input mono', value: c.url || '', placeholder: 'https://example.com/mcp' });
    const headers = h('textarea', { class: 'input mono', rows: 2, placeholder: 'Authorization: Bearer …' });
    headers.value = kvText(c.headers, ': ');
    const everyone = h('input', { type: 'checkbox', checked: !!c.everyone });
    const auto = h('input', { type: 'checkbox', checked: !!c.autoApprove });
    const progBox = h('div', {}, field('Command', cmd, 'The program and its options, as in its instructions.'), field('Environment variables (one per line)', env, 'For API keys and settings. {data} means CoffeeTalk’s data folder.'));
    const webBox = h('div', {}, field('Address', url), field('Headers (one per line)', headers, 'For example an API key the service gave you.'));
    const sync = () => { progBox.hidden = kind.value !== 'stdio'; webBox.hidden = kind.value !== 'http'; };
    kind.addEventListener('change', sync); sync();
    const d = dialog(h('h2', {}, c.id ? 'Edit ' + c.name : 'Add a tool server'),
      field('Name', name), field('Connection', kind), progBox, webBox,
      h('label', { class: 'switch', style: { margin: '.4rem 0' } }, everyone, 'Everyone with an account can use it'),
      h('small', { class: 'hint', style: { display: 'block', marginBottom: '.6rem' } }, 'Otherwise only admins can. Think about what it can reach (files, accounts) before sharing.'),
      h('label', { class: 'switch', style: { margin: '.4rem 0' } }, auto, 'Run its tools without asking first'),
      h('small', { class: 'hint', style: { display: 'block', marginBottom: '.6rem' } }, 'Fine for read-only tools like search. Leave it off for tools that change things.'),
      h('div', { class: 'row end' },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const words = splitArgs(cmd.value.trim());
          const n = { ...c, name: name.value.trim() || 'Tools', transport: kind.value, command: words[0] || '', args: words.slice(1), env: kvParse(env.value, '='), url: url.value.trim(), headers: kvParse(headers.value, ':'), everyone: everyone.checked, autoApprove: auto.checked };
          await onSave(n);
          d.close();
        }) }, 'Save')));
  }

  function importToolServers() {
    const ta = h('textarea', { class: 'input mono', rows: 12, placeholder: '{\n  "mcpServers": {\n    "fetch": { "command": "uvx", "args": ["mcp-server-fetch"] }\n  }\n}' });
    const d = dialog(h('h2', {}, 'Paste a config'),
      h('p', { class: 'hint' }, 'Paste the "mcpServers" JSON from a tool’s instructions, or from Claude Desktop, Jan, Cursor or VS Code. Everything in it is added, turned on, for admins only.'),
      ta,
      h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          let j;
          try { j = JSON.parse(ta.value); } catch (e) { throw new Error('That isn’t valid JSON: ' + e.message); }
          const servers = j.mcpServers || j.servers || j;
          const added = Object.entries(servers).map(([name, v]) => v.url || v.serverUrl
            ? { name, transport: 'http', url: v.url || v.serverUrl, headers: v.headers || {}, enabled: true }
            : { name, transport: 'stdio', command: v.command, args: v.args || [], env: v.env || {}, enabled: true });
          if (!added.length) throw new Error('No servers found in that JSON.');
          mcpState = await api('PUT', '/api/mcp', { servers: [...mcpState.servers, ...added] });
          d.close(); toast('Added ' + added.length + ' tool server' + (added.length > 1 ? 's' : ''), 'good'); drawMCP(); setTimeout(loadTools, 3000);
        }) }, 'Add')));
  }

  // ---------- help ----------
  // Help opens as a window over whatever is on screen, so nobody loses their place: with F1 or the ?
  // in the menu, and on a phone with the ? at the top of every page. The words are in help.js.
  // On a phone the list of topics and the topic take turns; on a computer they're side by side.
  // Help's own light markup: **bold**, `code` and [text](address).
  function helpText(text, follow) {
    const out = [];
    let at = 0;
    for (const m of text.matchAll(/\*\*(.+?)\*\*|`([^`]+)`|\[([^\]]+)\]\(([^)]+)\)/g)) {
      out.push(text.slice(at, m.index));
      at = m.index + m[0].length;
      if (m[1]) out.push(h('b', {}, helpText(m[1], follow)));
      else if (m[2]) out.push(h('code', {}, m[2]));
      else if (/^https:/.test(m[4])) out.push(h('a', { href: m[4], target: '_blank', rel: 'noopener' }, m[3]));
      // Before signing in there are no pages to go to, only other topics.
      else if (!state.user && !m[4].startsWith('help:')) out.push(h('b', {}, m[3]));
      else out.push(h('a', { href: m[4].startsWith('help:') ? '#' : m[4], onclick: (e) => { e.preventDefault(); follow(m[4]); } }, m[3]));
    }
    out.push(text.slice(at));
    return out;
  }
  function helpBody(body, follow) {
    const items = (list) => list.map((x) => h('li', {}, helpText(tr(x), follow)));
    return body.map((b) => (typeof b === 'string' ? h('p', {}, helpText(tr(b), follow))
      : b.ul ? h('ul', {}, items(b.ul)) : b.ol ? h('ol', {}, items(b.ol))
      : h('table', { class: 'help-keys' }, h('tbody', {}, b.keys.map(([k, what]) => h('tr', {}, h('td', {}, h('kbd', { translate: 'no' }, k)), h('td', {}, what)))))));
  }
  // Marks the words searched for.
  function markWords(root, words) {
    const nodes = [];
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) nodes.push(walk.currentNode);
    const re = new RegExp('(' + words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|') + ')', 'gi');
    nodes.forEach((n) => {
      const parts = n.data.split(re);
      if (parts.length > 1) n.replaceWith(...parts.map((p, i) => (i % 2 ? h('mark', {}, p) : p)));
    });
  }
  function openHelp(topic) {
    const st = state.status || {};
    const topics = KPHelp.topics({ admin: !!state.user?.isAdmin, mobile: !!st.mobile, portable: !!st.portable });
    const small = matchMedia('(max-width: 820px)');
    const list = h('nav', { class: 'help-nav', tabindex: '-1', 'aria-label': 'Help topics' });
    const article = h('div', { class: 'help-article', tabindex: '-1' });
    const search = h('input', { class: 'input', type: 'search', placeholder: 'Search help', 'aria-label': 'Search help' });
    const back = h('button', { class: 'btn ghost icon help-back', type: 'button', 'aria-label': 'All topics', title: 'All topics', onclick: () => showList() }, icon('back'));
    let current = '';
    const follow = (to) => {
      if (to.startsWith('help:')) { search.value = ''; showTopic(to.slice(5)); article.focus(); return; }
      // Any other window that was open goes too: the page being gone to is under it.
      [...document.querySelectorAll('dialog[open]')].reverse().forEach((x) => x.close());
      closeNav();
      if (location.hash === to) route(); else location.hash = to;
    };
    const section = (sec) => h('section', {}, h('h3', {}, sec.title), helpBody(sec.body, follow));
    const mark = (id) => list.querySelectorAll('button').forEach((b) => { b.classList.toggle('on', b.dataset.topic === id); b.setAttribute('aria-current', b.dataset.topic === id ? 'page' : 'false'); });
    function show(reading, ...kids) {
      d.classList.toggle('reading', reading);
      article.replaceChildren(...kids);
      article.scrollTop = 0;
    }
    function showTopic(id) {
      const t = topics.find((x) => x.id === id) || topics[0];
      current = t.id;
      mark(t.id);
      show(true, h('h2', {}, t.title),
        window.KPI18N?.lang && KPI18N.lang !== 'en' ? h('p', { class: 'hint' }, 'Most of this help is only in English for now.') : '',
        ...t.sections.map(section),
        t.id === 'about' && st.version ? h('p', { class: 'hint' }, tr('Version {0}', st.version) + (st.portable ? ' · ' + tr('portable') : '')) : '');
    }
    function showList() {
      search.value = '';
      showTopic(current);
      d.classList.remove('reading');
      list.focus();
    }
    function showFound() {
      const q = search.value.trim();
      if (!q) { showTopic(current); if (small.matches) d.classList.remove('reading'); return; }
      const hits = KPHelp.search(topics, q, tr);
      mark('');
      const found = hits.map(({ topic: t, section: sec }) => h('div', { class: 'help-hit' },
        h('button', { class: 'help-from', type: 'button', onclick: () => follow('help:' + t.id) }, icon(t.icon), h('span', {}, t.title)), section(sec)));
      found.forEach((x) => markWords(x.querySelector('section'), q.split(/\s+/)));
      show(true, h('p', { class: 'hint', role: 'status' }, !hits.length ? 'Nothing matches. Try another word, or fewer words.' : hits.length === 1 ? '1 answer' : tr('{0} answers', hits.length)), ...found);
    }
    list.append(...topics.map((t) => h('button', { type: 'button', 'data-topic': t.id, onclick: () => follow('help:' + t.id) }, icon(t.icon), h('span', {}, t.title))));
    search.addEventListener('input', showFound);
    const d = dialog(h('div', { class: 'help-head' }, back, h('h2', {}, 'Help'), h('div', { class: 'search' }, icon('search'), search),
      h('button', { class: 'btn ghost icon', type: 'button', 'aria-label': 'Close', title: 'Close', onclick: () => d.close() }, icon('x'))), h('div', { class: 'help-main' }, list, article));
    d.classList.add('help');
    d.setAttribute('aria-label', tr('Help'));
    // The phone's back button: from a topic to the list, and from the list out.
    d._back = () => { if (small.matches && d.classList.contains('reading')) showList(); else d.close(); };
    showTopic(topic || (document.querySelector('.voice-close') ? 'voice' : KPHelp.topicFor(location.hash, !!state.user)));
    if (small.matches && !topic) d.classList.remove('reading');
    // No keyboard sliding up over the topics on a touch screen.
    if (matchMedia('(pointer: coarse)').matches) list.focus(); else search.focus();
  }

  // ---------- settings ----------
  async function showSettings() {
    const u = state.user;
    const themeRow = h('div', { class: 'row' }, ['auto', 'light', 'dark'].map((t) => h('button', { class: 'btn small' + ((localStorage.getItem('kp_theme') || 'auto') === t ? ' primary' : ''), onclick: () => { localStorage.setItem('kp_theme', t); applyTheme(); showSettings(); } }, icon(t === 'dark' ? 'moon' : 'sun'), t === 'auto' ? 'Match device' : t[0].toUpperCase() + t.slice(1))));
    const accentRow = h('div', { class: 'accent-dots' }, ACCENTS.map((a) => h('button', { class: (localStorage.getItem('kp_accent') || 'como') === a.id ? 'on' : '', title: a.name, 'aria-label': a.name, style: { background: a.light }, onclick: () => { localStorage.setItem('kp_accent', a.id); applyTheme(); showSettings(); } })));
    const curPalette = localStorage.getItem('kp_palette') || 'classic';
    const paletteRow = h('div', { class: 'palette-row' }, DARK_PALETTES.map((p) => h('button', {
      type: 'button',
      class: 'btn small' + (curPalette === p.id ? ' primary' : ''),
      onclick: () => { localStorage.setItem('kp_palette', p.id); applyTheme(); showSettings(); },
    }, h('span', { class: 'palette-swatch', style: { background: p.bg, borderColor: p.dot }, 'aria-hidden': 'true' }), p.name)));
    const kids = [
      settingsPart('Look and feel', h('div', { class: 'card' }, field('Language', languagePicker()), field('Theme', themeRow), field('Dark theme palette', paletteRow, 'Used whenever dark theme is active.'), field('Accent color (named for Saint Paul spots)', accentRow),
        state.status.mobile ? null : h('p', { class: 'hint', style: { marginBottom: 0 } }, 'Shortcuts: Ctrl+Shift+O new chat · Ctrl+K search chats · Esc stop the reply · Ctrl+Shift+C copy the last answer · Shift+Enter new line'), h('p', { class: 'hint', style: { marginBottom: 0 } }, matchMedia('(max-width: 820px)').matches ? 'Tap the ? at the top of any page for Help.' : 'Press F1 any time for Help.'))),
    ];
    // A part that asks CoffeeTalk what to show. It says so until draw() has filled it, and tries again
    // when that didn't work, so no part stays empty. With live, it's also drawn again every so often.
    const draws = [];
    const part = (title, id, draw, live) => {
      kids.push(settingsPart(title, h('div', { id }, h('p', { class: 'hint not-loaded' }, 'Loading…'))));
      const waiting = () => $('#' + id + ' > .not-loaded');
      draws.push(() => every(live || 2500, async () => {
        if (!live && !waiting()) return;
        const slow = setTimeout(() => { const note = waiting(); if (note) note.textContent = tr('CoffeeTalk hasn’t answered for this part yet. Still waiting…'); }, 10000);
        try { await draw(); } catch (e) {
          const note = waiting();
          if (note) note.textContent = tr('Couldn’t load this part. Trying again…') + (e.fromServer ? ' (' + e.message + ')' : '');
          else if (!e.offline) toast(e.message, 'err');
        } finally { clearTimeout(slow); }
      }));
    };
    kids.push(settingsPart('Opening cards', h('div', { class: 'card' },
      h('p', { class: 'hint', style: { marginTop: 0 } }, 'Ideas on the New chat page. Pick what they say, how many there are, and when they change. Your choices follow you to your other devices.'),
      h('button', { class: 'btn', onclick: () => cardsDialog() }, icon('edit'), 'Customize the cards'))));
    part('Memory', 'memory-box', drawMemory);
    part('Cloud providers & privacy', 'cloud-box', async () => { const b = $('#cloud-box'); if (b) await roundtable.drawCloudSettings(b); });
    part('Backup and import', 'backup-box', drawBackup);
    if (window.KPVoice) part('Voice', 'voice-slot', async () => { const b = await voiceSettings(); $('#voice-slot')?.replaceChildren(b); });
    else kids.push(settingsPart('Voice', h('p', {}, 'Voice isn’t available in this browser.')));
    if (u.isAdmin) {
      const pc = !state.status.mobile;
      part('Engine', 'engine-box', drawEngine);
      if (state.status.otherApps) part('Dictate and rewrite in other apps', 'anywhere-box', drawAnywhere);
      if (pc) part('Pictures', 'pictures-box', drawPictures, 2000);
      if (pc) part('Reach this computer from anywhere', 'remote-box', drawRemote, 2500);
      part('Accounts', 'users-box', drawUsers);
      part('General', 'general-box', drawGeneral);
      part('Updates', 'update-box', drawUpdates, 2000);
      if (pc) part('Folders', 'storage-box', drawStorage, 2000);
    } else {
      kids.push(h('p', { class: 'hint' }, 'Engine, remote access and accounts are managed by an admin.'));
    }
    part('Crash and bug reports', 'reports-box', drawReports);
    kids.push(settingsPart('About', aboutCard()));
    const all = (open) => () => document.querySelectorAll('.settings-part').forEach((d) => { d.open = open; rememberPart(d.dataset.part, open); });
    page('Settings', h('div', { class: 'row end' }, h('button', { class: 'btn small ghost', onclick: all(true) }, 'Open all'), h('button', { class: 'btn small ghost', onclick: all(false) }, 'Close all')), ...kids);
    goToSection();
    draws.forEach((start) => start());
    if (u.isAdmin) every(2000, safe(drawEngineProgress));
  }
  // A part of Settings: its title opens and closes it, and this device remembers which are closed.
  const closedParts = () => { try { return JSON.parse(localStorage.getItem('kp_closedSettings')) || []; } catch (_) { return []; } };
  function rememberPart(name, open) {
    localStorage.setItem('kp_closedSettings', JSON.stringify(closedParts().filter((x) => x !== name).concat(open ? [] : name)));
  }
  function settingsPart(title, ...content) {
    const head = sectionTitle(title);
    const name = head.dataset.section;
    const d = h('details', { class: 'settings-part', 'data-part': name, open: !closedParts().includes(name) },
      h('summary', { class: head.className, 'data-section': name, onclick: () => rememberPart(name, !d.open) }, ...head.childNodes), ...content);
    return d;
  }
  async function drawMemory() {
    const d = await api('GET', '/api/memory');
    $('#memory-box')?.replaceChildren(h('div', { class: 'card' }, memorySwitch(d.on),
      h('p', { class: 'hint' }, 'CoffeeTalk picks up lasting facts from what you write and uses them in your other chats.'),
      h('a', { class: 'btn', href: '#/assistants/memory' }, icon('bookmark'), 'See what it remembers')));
  }
  // Settings → Dictate and rewrite in other apps (the Windows app; see internal/anywhere).
  async function drawAnywhere() {
    const box = $('#anywhere-box');
    if (!box) return;
    const show = (r) => {
      const v = r.settings;
      const save = (change) => safe(async () => {
        try { show(await api('PUT', '/api/anywhere', change)); toast('Saved', 'good'); } catch (e) { show(r); throw e; }
      })();
      const flip = (key, label) => {
        const c = h('input', { type: 'checkbox', checked: v[key] });
        c.addEventListener('change', () => save({ [key]: c.checked }));
        return h('label', { class: 'switch', style: { marginBottom: '.3rem' } }, c, label);
      };
      const row = (key, label, hint) => [field(label, shortcutButton(v[key], label, (keys) => save({ [key]: keys })), hint),
        r.problems[key] ? h('p', { class: 'error-text' }, r.problems[key]) : null];
      box.replaceChildren(h('div', { class: 'card' },
        flip('on', 'Use CoffeeTalk in other apps on this computer'),
        h('p', { class: 'hint' }, 'Talk instead of typing, or have text corrected, in any Windows program. It all happens on this computer, and nothing is saved. The microphone is only on while you dictate.'),
        v.on ? [
          !r.voice ? h('p', { class: 'callout' }, 'Dictating needs a speech model. Download one under Voice, on this page.') : null,
          !r.model ? h('p', { class: 'callout' }, 'Rewriting needs a model. Download one on the Models page.') : null,
          row('dictate', 'Dictate', 'Hold it while you talk. Or press it quickly, talk, and press it again.'),
          row('rewrite', 'Change selected text', 'Select text first. Then pick: fix it, or make it friendlier, more formal or shorter.'),
          flip('tidy', 'Leave out “um” and false starts'),
          h('p', { class: 'hint' }, 'A chat model does this, when one is loaded. Otherwise your words are written as you said them.'),
        ] : null));
    };
    show(await api('GET', '/api/anywhere'));
  }
  // A button that shows a shortcut, and takes a new one from the keyboard. The names of the keys are
  // the ones in internal/anywhere/keys.go.
  const SHORTCUT_KEYS = { 32: 'Space', 33: 'PageUp', 34: 'PageDown', 35: 'End', 36: 'Home', 45: 'Insert', 19: 'Pause', 145: 'ScrollLock' };
  function shortcutButton(now, label, done) {
    const b = h('button', { class: 'btn', type: 'button' });
    const off = h('button', { class: 'btn ghost', type: 'button', onclick: () => done('') }, 'Turn off');
    let waiting = false;
    const draw = () => {
      b.textContent = waiting ? tr('Press the new shortcut…') : now || tr('No shortcut');
      b.setAttribute('aria-label', tr(label) + ': ' + b.textContent);
      off.hidden = waiting || !now;
    };
    const stop = () => { waiting = false; draw(); };
    b.addEventListener('click', () => { waiting = true; draw(); });
    b.addEventListener('blur', stop);
    b.addEventListener('keydown', (e) => {
      if (!waiting || e.key === 'Tab') return;
      e.preventDefault();
      e.stopPropagation();
      if (e.key === 'Escape') return stop();
      const c = e.keyCode;
      const key = c >= 48 && c <= 57 || c >= 65 && c <= 90 ? String.fromCharCode(c) : c >= 112 && c <= 135 ? 'F' + (c - 111) : SHORTCUT_KEYS[c];
      if (!key) return; // Ctrl and such by themselves: the rest is coming
      const keys = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win', key].filter(Boolean).join('+');
      stop();
      if (keys !== now) done(keys);
    });
    // Space and Enter press a button when they're let go.
    b.addEventListener('keyup', (e) => { if (e.key === ' ') e.preventDefault(); });
    draw();
    return h('div', { class: 'row' }, b, off);
  }
  // Settings → Pictures: getting the picture model, and removing it.
  async function drawPictures() {
    const box = $('#pictures-box');
    if (!box) return;
    const p = await api('GET', '/api/pictures');
    const p0 = state.pics;
    state.pics = p;
    if (p0 && !p0.ready && p.ready) toast('CoffeeTalk can make pictures now. Press the brush by the message box.', 'good');
    const sig = JSON.stringify(p);
    if (box._sig === sig) return;
    box._sig = sig;
    const g = p.progress || {}, part = p.left < p.size && !p.ready;
    const go = (method, path) => safe(async () => { await api(method, path); box._sig = ''; await drawPictures(); });
    box.replaceChildren(h('div', { class: 'card' },
      h('p', {}, 'Make pictures from a description, or change ones you attach, right on this computer. Nothing you ask for or attach leaves it.'),
      !p.supported ? h('p', { class: 'callout' }, 'This needs CoffeeTalk on a Windows or Linux computer with a 64-bit Intel or AMD processor.') : [
        h('div', { class: 'row' }, h('span', { class: 'dot ' + (p.ready ? 'on' : 'warn') }), h('b', {}, p.ready ? 'Ready' : g.active ? 'Downloading' : 'Not set up yet'),
          p.ready ? h('span', { class: 'pill', translate: 'no' }, p.model) : null),
        p.ready ? h('p', { class: 'hint' }, 'Press the brush by the message box, then describe a picture. The chat model is unloaded while a picture is being made, and loads again with your next question.')
          : h('p', { class: 'hint' }, tr('It’s a {0} download, one time only: the picture model FLUX.2 klein and the program that runs it, stable-diffusion.cpp. Both are free. They go in {1}.', fmtBytes(p.size), p.dir)),
        p.slow ? h('p', { class: 'callout' }, 'No graphics card was found. Pictures will be smaller, and each can take many minutes.') : null,
        g.active ? h('div', { style: { margin: '.5rem 0 1rem' } }, h('div', { class: 'hint' }, tr('{0} of {1}', fmtBytes(g.done), fmtBytes(g.total))),
          h('div', { class: 'progress' }, h('i', { style: { width: Math.max(1, 100 * g.done / g.total) + '%' } }))) : null,
        g.error ? h('p', { class: 'error-text' }, g.error) : null,
        h('div', { class: 'row end' },
          g.active ? h('button', { class: 'btn', onclick: go('DELETE', '/api/pictures/download') }, 'Stop the download')
            : p.ready || part ? h('button', { class: 'btn ghost', onclick: safe(async () => {
              if (!(await confirmDialog('Remove the picture model?', tr('This frees up to {0}. Pictures already in your chats stay.', fmtBytes(p.size - p.left)), 'Remove', true))) return;
              await go('DELETE', '/api/pictures')();
            }) }, icon('trash'), 'Remove') : null,
          !p.ready && !g.active ? h('button', { class: 'btn primary', onclick: go('POST', '/api/pictures/download') }, icon('down'), tr('Download ({0})', fmtBytes(p.left))) : null)]));
  }
  async function drawUpdates(now) {
    const box = $('#update-box');
    if (!box || now !== true && box.querySelector('input:focus')) return;
    const u = await api('GET', '/api/update');
    if (u.kind === 'none' || u.kind === 'android') { box.replaceChildren(h('div', { class: 'card' }, h('p', { style: { margin: 0 } }, 'The CoffeeTalk app updates itself on this phone.'))); return; }
    const latest = u.latest;
    const when = u.lastCheck ? new Date(u.lastCheck * 1000).toLocaleString(KPI18N.locale) : tr('not yet');
    let line;
    if (u.state === 'checking') line = 'Checking GitHub…';
    else if (u.state === 'downloading') line = tr('Downloading {0}…', latest.version) + ' ' + (u.total ? Math.round((u.done / u.total) * 100) + '%' : '');
    else if (u.state === 'installing') line = tr('Installing {0}. CoffeeTalk will restart in a moment.', latest.version);
    else if (u.available) line = tr(u.state === 'ready' ? 'CoffeeTalk {0} is downloaded and ready to install.' : 'CoffeeTalk {0} is available.', latest.version);
    else if (latest) line = 'You have the newest version.';
    else line = tr('Last checked: {0}', when);
    // Each automatic step is opt-in, and needs the one before it.
    const auto = async (body) => { await api('PUT', '/api/update', body); toast('Saved', 'good'); await drawUpdates(true); };
    const step = (key, label, hint, enabled) => {
      const cb = h('input', { type: 'checkbox', checked: !!u[key], disabled: !enabled });
      cb.addEventListener('change', safe(() => auto({ [key]: cb.checked })));
      return [h('label', { class: 'switch', style: { margin: '.35rem 0 0', opacity: enabled ? 1 : 0.55 } }, cb, label), h('small', { class: 'hint', style: { display: 'block', marginLeft: '2.6em' } }, hint)];
    };
    const busy = u.state === 'downloading' || u.state === 'installing' || u.state === 'checking';
    const installNow = safe(async () => {
      if (!(await confirmDialog(tr('Update to {0}?', latest.version), 'CoffeeTalk restarts to install it, which takes about a minute. Your chats, accounts and models stay as they are.', 'Install now'))) return;
      await api('POST', '/api/update/install'); toast('Updating… CoffeeTalk will be back in a minute.', 'good'); waitForRestart(u.current);
    });
    box.replaceChildren(h('div', { class: 'card' },
      h('div', { class: 'row' }, h('span', { class: 'dot ' + (u.available ? 'warn' : u.state === 'error' ? 'bad' : 'on') }), h('b', { style: { flex: 1, minWidth: 0 } }, line),
        latest && latest.url ? h('a', { href: latest.url, target: '_blank', rel: 'noopener' }, 'What’s new') : null),
      u.state === 'downloading' ? h('div', { class: 'progress', style: { marginTop: '.6em' } }, h('i', { style: { width: (u.total ? (u.done / u.total) * 100 : 5) + '%' } })) : null,
      u.error ? h('div', { class: 'callout', style: { marginTop: '.6em' } }, u.error[0].toUpperCase() + u.error.slice(1) + '.') : null,
      h('p', { class: 'hint' }, tr('This is CoffeeTalk {0}. Updates come from the Releases page of CoffeeTalk on GitHub, are checked against their published checksum, and keep your chats, accounts and models. Last checked: {1}.', u.current, when)),
      h('div', { class: 'row', style: { flexWrap: 'wrap' } },
        h('button', { class: 'btn', disabled: busy, onclick: safe(async () => { const r = await api('POST', '/api/update/check'); toast(r.available ? tr('CoffeeTalk {0} is available', r.latest.version) : tr('You have the newest version'), 'good'); drawUpdates(); }) }, icon('refresh'), 'Check for updates'),
        u.available && u.canInstall && !busy && u.state !== 'ready' ? h('button', { class: 'btn', onclick: safe(async () => { await api('POST', '/api/update/download'); toast(tr('Downloading {0}…', latest.version), 'good'); setTimeout(drawUpdates, 500); }) }, icon('down'), 'Download') : null,
        u.available && u.canInstall && !busy && u.state !== 'ready' ? h('button', { class: 'btn primary', onclick: installNow }, icon('down'), 'Download and install') : null,
        u.available && u.canInstall && u.state === 'ready' ? h('button', { class: 'btn primary', onclick: installNow }, icon('check'), 'Install now') : null,
        u.available && !u.canInstall && latest ? h('a', { class: 'btn primary', href: latest.url, target: '_blank', rel: 'noopener' }, icon('down'), 'Download from GitHub') : null),
      h('h3', { style: { margin: '1.2rem 0 .2rem' } }, 'Automatic updates'),
      !u.autoChosen ? h('div', { class: 'callout', style: { margin: '.4rem 0' } }, 'Nothing happens by itself until you turn it on here. Choose the steps you’d like CoffeeTalk to do for you.') : null,
      ...step('autoCheck', 'Check for updates by itself', 'Looks at GitHub every few hours and tells you when there’s a new version.', true),
      ...(u.canInstall ? [
        ...step('autoDownload', 'Download updates by itself', 'Gets the new version and checks it, ready to install. Needs checking turned on.', u.autoCheck),
        ...step('autoInstall', 'Install updates by itself', 'Installs when nobody has chatted for 10 minutes, restarts, and comes back the way it was. Needs downloading turned on.', u.autoDownload)] : [])));
  }
  // ---------- folders: program, data, temporary files ----------
  // Windows' own folder box, when this page is in the CoffeeTalk window on the PC.
  const canPickFolder = () => typeof window.kaffepratPickFolder === 'function';
  function pickFolder(start, title) {
    return new Promise((done) => {
      window.kaffepratFolderPicked = (path) => { window.kaffepratFolderPicked = null; done(path || ''); };
      window.kaffepratPickFolder(start || '', title || '');
    });
  }
  // A path box with a Choose… button (in the CoffeeTalk window) and, optionally, a button that uses it.
  function folderInput(value, placeholder, pickTitle) {
    const input = h('input', { class: 'input', placeholder, spellcheck: 'false', value: value || '' });
    const choose = canPickFolder() ? h('button', { class: 'btn', type: 'button', onclick: safe(async () => {
      const p = await pickFolder(input.value, pickTitle);
      if (p) { input.value = p; input.dispatchEvent(new Event('input')); }
    }) }, 'Choose…') : null;
    return { input, row: (...buttons) => h('div', { class: 'row' }, h('div', { style: { flex: 1, minWidth: '12em' } }, input), choose, ...buttons) };
  }
  const pathSep = (p) => (p.includes('\\') ? '\\' : '/');
  const joinPath = (a, b) => a.replace(/[\\/]+$/, '') + pathSep(a) + b;
  const samePath = (a, b) => a.replace(/[\\/]+$/, '').toLowerCase() === b.replace(/[\\/]+$/, '').toLowerCase();
  function insidePath(p, dir) {
    const d = dir.replace(/[\\/]+$/, '').toLowerCase() + pathSep(dir);
    return p.toLowerCase().startsWith(d) ? p.slice(d.length) : null;
  }
  function moveProgress(mv) {
    const pct = mv.total ? Math.round((mv.done / mv.total) * 100) : 0;
    return h('div', {},
      h('b', {}, (mv.step || 'Copying') + (mv.to ? ' to ' + mv.to : '') + '… ' + (mv.total ? pct + '%' : '')),
      h('div', { class: 'progress', style: { marginTop: '.6em' } }, h('i', { style: { width: (mv.total ? pct : 3) + '%' } })),
      h('p', { class: 'hint' }, 'CoffeeTalk restarts from the new folders when this is done. Chatting is paused until then.'));
  }
  // Ask for new folders, then wait for CoffeeTalk to come back and reload the page.
  async function changeFolders(body) {
    const boot = state.status.boot;
    const r = await api('POST', '/api/storage/paths', body);
    if (r.restart) waitForBoot(boot);
    return r;
  }
  function waitForBoot(boot) {
    const t = setInterval(async () => {
      try {
        const st = await fetch('api/status', { credentials: 'same-origin' }).then((r) => r.json());
        if (st.boot && st.boot !== boot) { clearInterval(t); location.reload(); return; }
        const s = await fetch('api/storage', { credentials: 'same-origin', headers: { 'X-Kaffeprat': '1' } }).then((r) => r.json());
        if (s.move && s.move.state === 'error') clearInterval(t);
      } catch (_) { /* restarting */ }
    }, 2500);
  }

  async function drawStorage() {
    const box = $('#storage-box');
    if (!box || box.contains(document.activeElement) && document.activeElement.tagName === 'INPUT') return;
    const s = await api('GET', '/api/storage');
    const mv = s.move || {};
    const key = JSON.stringify([s.dir, s.temp.dir, s.program.dir, mv.state, mv.step, mv.state === 'copying' ? Math.round((mv.done / (mv.total || 1)) * 50) : 0, s.oldDir, s.temp.size > 0]);
    if (key === box._drawn) return;
    box._drawn = key;
    const redraw = () => { box._drawn = ''; drawStorage(); };
    const moving = mv.state === 'copying' || mv.state === 'done';
    const kids = [];
    if (mv.state === 'copying') kids.push(h('div', { class: 'callout blue', style: { marginBottom: '1rem' } }, moveProgress(mv)));
    else if (mv.state === 'done') kids.push(h('div', { class: 'callout green', style: { marginBottom: '1rem' } }, h('b', {}, 'Done. CoffeeTalk is restarting from its new folders…')));
    else if (mv.state === 'error') kids.push(h('div', { class: 'callout', style: { marginBottom: '1rem' } }, 'The last change didn’t work: ' + mv.error + '. Nothing was changed; everything is still where it was.'));

    // The program.
    const prog = s.program;
    const progKids = [h('h3', {}, 'Program'), h('div', { class: 'row' }, h('span', { class: 'dot on' }), h('b', { style: { flex: 1, wordBreak: 'break-all' } }, prog.dir)),
      h('p', { class: 'hint' }, 'CoffeeTalk itself and its engines. ' + prog.note)];
    if (prog.canMove && !moving) {
      const f = folderInput('', prog.kind === 'portable' ? 'For example E:\\CoffeeTalk' : 'For example D:\\Programs\\CoffeeTalk', 'Choose a folder for the CoffeeTalk program');
      const dataGoes = insidePath(s.dir, prog.dir) !== null;
      progKids.push(field('Move it to another folder', f.row(h('button', { class: 'btn primary', onclick: safe(async () => {
        const to = f.input.value.trim();
        if (!to) { f.input.focus(); return; }
        const text = prog.kind === 'installer'
          ? 'CoffeeTalk downloads its installer for this version from GitHub, closes, installs itself in ' + to + ' (moving the Start menu and desktop shortcuts too) and starts again.' + (dataGoes ? ' Your data is in the program folder, so it’s copied along first; the old copy stays until you delete it.' : ' Your chats, accounts and models stay where they are.')
          : 'CoffeeTalk copies itself to ' + to + ', restarts from there and removes the old program files.' + (dataGoes ? ' Your data is in the CoffeeTalk folder, so it’s copied along; the old copy stays until you delete it.' : ' Your data stays where it is.');
        if (!(await confirmDialog('Move CoffeeTalk?', text, 'Move'))) return;
        await changeFolders({ program: to }); redraw();
      }) }, 'Move')), canPickFolder() ? null : 'Type a folder on the computer running CoffeeTalk.'));
    }

    // The data.
    const dataKids = [h('h3', {}, 'Your data'), h('div', { class: 'row' }, h('span', { class: 'dot on' }), h('b', { style: { flex: 1, wordBreak: 'break-all' } }, s.dir)),
      h('p', { class: 'hint' }, 'Chats, accounts, settings and downloaded models. They use ' + fmtBytes(s.size) + (s.free ? '; the drive has ' + fmtBytes(s.free) + ' free.' : '.'))];
    if (s.fixed) {
      dataKids.push(h('p', { class: 'hint', style: { margin: 0 } }, 'This folder was chosen when CoffeeTalk was started (with --data or COFFEETALK_HOME), so it can’t be changed here.'));
    } else if (!moving) {
      const f = folderInput('', 'For example D:\\CoffeeTalk', 'Choose where CoffeeTalk keeps its data');
      dataKids.push(field('Move it to another folder or drive', f.row(h('button', { class: 'btn primary', onclick: safe(async () => {
        const to = f.input.value.trim();
        if (!to) { f.input.focus(); return; }
        if (!(await confirmDialog('Move CoffeeTalk’s data?', 'Everything is copied to ' + to + ', then CoffeeTalk restarts from there. Chatting pauses while it copies; big models can take a few minutes. The old copy stays until you delete it.', 'Move'))) return;
        await changeFolders({ data: to }); redraw();
      }) }, 'Move')), canPickFolder() ? null : 'Type a folder on the computer running CoffeeTalk.'));
      if (!samePath(s.dir, s.standard)) {
        dataKids.push(h('div', { class: 'row' }, h('span', { class: 'hint', style: { flex: 1 } }, 'The default is ' + s.standard + (insidePath(s.standard, prog.dir) !== null ? ', inside the program folder.' : '.')),
          h('button', { class: 'btn small', onclick: safe(async () => {
            if (!(await confirmDialog('Move your data to the default folder?', 'Everything is copied to ' + s.standard + ', then CoffeeTalk restarts from there. The old copy stays until you delete it.', 'Move'))) return;
            await changeFolders({ data: s.standard }); redraw();
          }) }, 'Move it there')));
      }
    }
    if (s.oldDir && mv.state !== 'copying') {
      dataKids.push(h('div', { class: 'callout', style: { marginTop: '.6em' } },
        h('div', {}, 'The old copy is still in ', h('b', { style: { wordBreak: 'break-all' } }, s.oldDir), ' (' + fmtBytes(s.oldSize) + '). Once you’ve checked your chats are all here, you can delete it.'),
        h('div', { class: 'row', style: { marginTop: '.5em' } }, h('button', { class: 'btn small danger', onclick: safe(async () => {
          if (!(await confirmDialog('Delete the old copy?', 'This deletes CoffeeTalk’s files in ' + s.oldDir + '. Anything else you keep there is left alone.', 'Delete', true))) return;
          await api('DELETE', '/api/storage/old'); toast('Old copy deleted', 'good'); redraw();
        }) }, 'Delete old copy'))));
    }

    // Temporary files.
    const t = s.temp;
    const tempKids = [h('h3', {}, 'Temporary files'), h('div', { class: 'row' }, h('span', { class: 'dot on' }), h('b', { style: { flex: 1, wordBreak: 'break-all' } }, t.dir)),
      h('p', { class: 'hint' }, 'Downloads in progress, files being unpacked, updates waiting to install, and scratch space for the engines and tools. ' +
        (t.followsData ? 'They’re in the data folder, the usual place. ' : '') + 'Now ' + fmtBytes(t.size) + (t.free ? '; the drive has ' + fmtBytes(t.free) + ' free.' : '.'))];
    if (t.fixed) {
      tempKids.push(h('p', { class: 'hint', style: { margin: 0 } }, 'This folder was chosen when CoffeeTalk was started (with --data, --temp, COFFEETALK_HOME or COFFEETALK_TEMP), so it can’t be changed here.'));
    } else if (!moving) {
      const f = folderInput('', 'For example D:\\CoffeeTalk temp', 'Choose where CoffeeTalk keeps temporary files');
      tempKids.push(field('Use another folder', f.row(h('button', { class: 'btn primary', onclick: safe(async () => {
        const to = f.input.value.trim();
        if (!to) { f.input.focus(); return; }
        if (!(await confirmDialog('Use this folder for temporary files?', 'CoffeeTalk restarts to start using ' + to + ' (or a “CoffeeTalk” folder inside it, if it already holds other things). Downloads that are part-way done move along when it’s on the same drive; otherwise they start again.', 'Use it'))) return;
        await changeFolders({ temp: to }); redraw();
      }) }, 'Use')), 'Big model downloads finish fastest on the same drive as your data.'));
    }
    tempKids.push(h('div', { class: 'row' },
      !t.followsData && !t.fixed && !moving ? h('button', { class: 'btn small', onclick: safe(async () => {
        if (!(await confirmDialog('Put temporary files back in the data folder?', 'CoffeeTalk restarts and uses ' + t.standard + ' again.', 'Put them back'))) return;
        await changeFolders({ tempDefault: true }); redraw();
      }) }, 'Back to the data folder') : null,
      t.size > 0 && !moving ? h('button', { class: 'btn small', onclick: safe(async () => {
        const r = await api('DELETE', '/api/storage/temp');
        toast(r.freed ? 'Freed ' + fmtBytes(r.freed) : 'Nothing to clear right now', 'good'); redraw();
      }) }, icon('trash'), 'Empty temporary files') : null));

    box.replaceChildren(h('div', { class: 'card folders' }, ...kids, h('div', { class: 'folder-part' }, ...progKids), h('div', { class: 'folder-part' }, ...dataKids), h('div', { class: 'folder-part' }, ...tempKids)));
  }

  // ---------- backups, and importing chats ----------
  async function drawBackup() {
    const b = await api('GET', '/api/backup');
    const box = $('#backup-box');
    if (!box) return;
    const pw = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
    const again = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
    const againField = field('Type it again', again);
    againField.hidden = true;
    pw.addEventListener('input', () => { againField.hidden = !pw.value; });
    const f = b.canFolder ? folderInput(b.folder, 'For example D:\\CoffeeTalk backups', 'Choose where to keep backups') : null;
    const make = (btn, folder) => working(btn, 'Backing up…', async () => {
      if (pw.value && pw.value !== again.value) { again.focus(); throw new Error(tr('The two passwords aren’t the same.')); }
      const r = await api('POST', '/api/backup', { password: pw.value, folder });
      if (r.url) { saveLink(r.url); return; }
      toast(tr('Saved a backup with {0}', plural(r.counts.chats, '1 chat', '{0} chats')) + (r.counts.locked ? '. ' + tr('Left out because they’re locked: {0}', r.counts.locked) : ''), r.counts.locked ? 'err' : 'good');
      await drawBackup();
    });
    const toFolder = f && h('button', { class: 'btn primary', onclick: () => { const to = f.input.value.trim(); if (to) make(toFolder, to); else f.input.focus(); } }, 'Back up now');
    const download = h('button', { class: 'btn' + (f ? '' : ' primary'), onclick: () => make(download, '') }, icon('down'), 'Download to this device');
    const files = b.files || [];
    const list = files.length ? h('div', { class: 'list', style: { marginTop: '1rem' } }, files.map((x) => {
      const back = h('button', { class: 'btn small', onclick: () => bringBack(back, x.locked, (password) => api('POST', '/api/backup/files/' + encodeURIComponent(x.name) + '/restore', { password })) }, 'Bring back');
      return h('div', { class: 'list-row' }, icon(x.locked ? 'key' : 'file'),
        h('div', { class: 'grow' }, h('b', {}, new Date(x.at * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })),
          h('div', { class: 'sub' }, fmtBytes(x.size) + (x.locked ? ' · ' + tr('has a password') : ''))),
        back,
        h('button', { class: 'btn small danger', 'aria-label': tr('Delete this backup'), title: tr('Delete this backup'), onclick: safe(async () => {
          if (!(await confirmDialog('Delete this backup?', 'Your chats in CoffeeTalk stay. This can’t be undone.', 'Delete', true))) return;
          await api('DELETE', '/api/backup/files/' + encodeURIComponent(x.name)); await drawBackup();
        }) }, icon('trash')));
    })) : null;
    const pick = h('input', { type: 'file', accept: '.zip,.ctbackup,.json,.md', hidden: true });
    const choose = h('button', { class: 'btn', onclick: () => pick.click() }, icon('file'), 'Choose a file…');
    pick.addEventListener('change', async () => {
      const file = pick.files[0];
      pick.value = '';
      if (!file) return;
      const locked = (await file.slice(0, 8).text()) === 'CTBACKUP';
      bringBack(choose, locked, (password) => sendFile(file, password));
    });
    box.replaceChildren(h('div', { class: 'card folders' },
      h('div', { class: 'folder-part' }, h('h3', {}, 'Back up'),
        h('p', { class: 'hint' }, 'Saves your chats, projects, assistants, knowledge bases, flashcards, opening cards and memories in one file. Scheduled tasks, sound made from documents, downloaded models, other people’s chats and the computer’s settings aren’t in it.'),
        f ? field('Folder on the CoffeeTalk computer', f.row(), b.free ? tr('That drive has {0} free.', fmtBytes(b.free)) : null) : null,
        field('Password (optional)', pw, 'Without one, anyone who gets the file can read your chats. With one, nobody can open it without the password, not even you, so keep it safe.'), againField,
        h('div', { class: 'row', style: { flexWrap: 'wrap' } }, toFolder, download), list),
      h('div', { class: 'folder-part' }, h('h3', {}, 'Export as Markdown'),
        h('p', { class: 'hint' }, 'Saves all of your chats into one readable Markdown file. Markdown files are plain text and aren’t encrypted.'),
        h('button', { type: 'button', class: 'btn', onclick: () => saveLink('/api/chats/export') }, icon('down'), 'Export all chats (.md)')),
      h('div', { class: 'folder-part' }, h('h3', {}, 'Bring back or import'),
        h('p', { class: 'hint' }, 'Pick a backup, or one chat saved as JSON or Markdown. This only adds what’s missing: the chats you have now aren’t changed or removed.'),
        choose, pick)));
  }
  // Runs fn while its button says what's happening.
  async function working(btn, text, fn) {
    const was = [...btn.childNodes];
    btn.disabled = true;
    btn.replaceChildren(tr(text));
    try { await safe(fn)(); } finally { btn.disabled = false; btn.replaceChildren(...was); }
  }
  function saveLink(url) {
    const link = h('a', { href: url, download: '' });
    document.body.append(link); link.click(); link.remove();
  }
  async function sendFile(file, password) {
    let res;
    try {
      res = await fetch('/api/import', { method: 'POST', credentials: 'same-origin', body: file,
        headers: { 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId, 'Content-Type': 'application/octet-stream', 'X-Backup-Password': encodeURIComponent(password) } });
    } catch (_) { throw new Error(tr('Couldn’t send that file to CoffeeTalk.')); }
    const data = await res.json().catch(() => null);
    if (!res.ok || !data) throw new ApiError((data && data.error) || res.statusText, res.status);
    return data;
  }
  function askPassword(wrong) {
    return new Promise((resolve) => {
      const input = h('input', { class: 'input', type: 'password', autocomplete: 'off' });
      let result = null;
      const d = dialog(h('form', { onsubmit: (e) => { e.preventDefault(); result = input.value; d.close(); } }, h('h2', {}, 'This backup has a password'),
        field('Password', input, wrong ? 'That password doesn’t open it. Try again.' : null),
        h('div', { class: 'row end' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'), h('button', { class: 'btn primary' }, 'Open'))));
      d.addEventListener('close', () => resolve(result));
      input.focus();
    });
  }
  // Brings back a backup or a chat. send(password) does it and answers what was added.
  function bringBack(btn, locked, send) {
    return working(btn, 'Bringing back…', async () => {
      let r;
      for (let wrong = false; !r; wrong = true) {
        const password = locked ? await askPassword(wrong) : '';
        if (password === null) return;
        try { r = await send(password); } catch (e) { if (!locked || e.status !== 423) throw e; }
      }
      await Promise.all([refreshChats(), refreshKnowledge().catch(() => {}), refreshCards().catch(() => {}), study.refresh().catch(() => {}), api('GET', '/api/assistants').then((a) => { state.assistants = a; }).catch(() => {})]);
      if (r.chatId) {
        toast(r.chats.added ? 'Chat imported' : 'You already have that chat', 'good');
        location.hash = '#/c/' + r.chatId;
        return;
      }
      const all = [r.chats, r.projects, r.assistants, r.knowledge, r.decks, r.cards, r.memories];
      const failed = all.reduce((n, x) => n + x.failed, 0);
      const line = (x, name) => (x.added + x.kept + x.failed ? h('li', {}, h('b', {}, tr(name)), ': ' + tr('{0} added, {1} already here', x.added, x.kept) + (x.failed ? ', ' + tr('{0} couldn’t be read', x.failed) : '')) : null);
      const lines = [line(r.chats, 'Chats'), line(r.projects, 'Projects'), line(r.assistants, 'Assistants'), line(r.knowledge, 'Knowledge bases'), line(r.decks, 'Flashcards'), line(r.cards, 'Opening cards'), line(r.memories, 'Memories')].filter(Boolean);
      const d = dialog(h('h2', {}, failed ? 'Some of it came back' : 'Your backup is back'),
        lines.length ? h('ul', {}, lines) : h('p', {}, 'The backup was empty.'),
        h('div', { class: 'row end' }, h('button', { class: 'btn primary', onclick: () => d.close() }, 'OK')));
    });
  }

  // The portable version's first run: where should the program, data and temporary files go?
  async function renderFolderChoice() {
    const s = await api('GET', '/api/storage');
    const err = h('div', { class: 'error-text' });
    const prog = folderInput(s.program.dir, 'E:\\CoffeeTalk', 'Choose a folder for the CoffeeTalk program');
    const data = folderInput(s.dir, 'E:\\CoffeeTalk\\data', 'Choose where CoffeeTalk keeps its data');
    const temp = folderInput(s.temp.dir, 'E:\\CoffeeTalk\\data\\temp', 'Choose where CoffeeTalk keeps temporary files');
    // Data in the program folder moves with it, and temporary files in the data folder move with
    // that, until someone types their own.
    const dataRel = insidePath(s.dir, s.program.dir);
    let dataTouched = false, tempTouched = !s.temp.followsData;
    prog.input.addEventListener('input', () => {
      if (!dataTouched && dataRel !== null && prog.input.value.trim()) { data.input.value = joinPath(prog.input.value.trim(), dataRel); data.input.dispatchEvent(new Event('sync')); }
    });
    const syncTemp = () => { if (!tempTouched && data.input.value.trim()) temp.input.value = joinPath(data.input.value.trim(), 'temp'); };
    data.input.addEventListener('input', () => { dataTouched = true; syncTemp(); });
    data.input.addEventListener('sync', syncTemp);
    temp.input.addEventListener('input', () => { tempTouched = true; });
    const box = h('div', {});
    const progress = async () => {
      const st = await fetch('api/storage', { credentials: 'same-origin', headers: { 'X-Kaffeprat': '1' } }).then((r) => r.json()).catch(() => null);
      if (!st || !box.isConnected) return;
      const mv = st.move || {};
      if (mv.state === 'error') { clearInterval(timer); err.textContent = mv.error; box.replaceChildren(form); return; }
      box.replaceChildren(h('h2', {}, 'Moving CoffeeTalk'), mv.state === 'done' ? h('p', {}, 'Done. CoffeeTalk is starting from its new folders…') : moveProgress(mv));
    };
    let timer;
    const go = (body) => safe(async () => {
      err.textContent = '';
      try {
        const r = await changeFolders(body);
        if (!r.restart) { boot(); return; }
        progress(); timer = setInterval(progress, 1000);
      } catch (x) { err.textContent = x.message; }
    });
    const form = h('div', {},
      h('h2', {}, 'Where should CoffeeTalk live?'),
      h('p', { class: 'hint' }, 'This is the portable CoffeeTalk, so it keeps everything next to itself unless you choose otherwise. You can change these later in Settings → Folders.'),
      field('Program', prog.row(), 'CoffeeTalk itself and its engines, about 200 MB. A USB stick works.'),
      field('Your data', data.row(), 'Chats, accounts and AI models. Models are 2–30 GB each, so pick a roomy drive.'),
      field('Temporary files', temp.row(), 'Downloads in progress and unpacking. The same drive as your data is fastest.'),
      canPickFolder() ? null : h('p', { class: 'hint' }, 'Type folders on the computer running CoffeeTalk.'),
      err,
      h('div', { class: 'row', style: { marginTop: '.6rem' } },
        h('button', { class: 'btn', onclick: go({}) }, 'Keep these'),
        h('span', { class: 'spacer' }),
        h('button', { class: 'btn primary', onclick: () => {
          const body = {};
          const p = prog.input.value.trim(), d = data.input.value.trim(), tt = temp.input.value.trim();
          if (p && !samePath(p, s.program.dir)) body.program = p;
          if (d && !samePath(d, s.dir) && (dataTouched || !body.program)) body.data = d;
          if (tt && !samePath(tt, s.temp.dir)) {
            if (d && samePath(tt, joinPath(d, 'temp'))) { if (!s.temp.followsData) body.tempDefault = true; } else body.temp = tt;
          }
          go(body)();
        } }, 'Use these folders')));
    box.append(form);
    $('#app').replaceChildren(welcome(box));
  }
  // After starting an update, wait for the new version and reload.
  function waitForRestart(from) {
    const t = setInterval(async () => {
      try {
        const st = await fetch('api/status', { credentials: 'same-origin' }).then((r) => r.json());
        if (st.version && st.version !== from) { clearInterval(t); location.reload(); }
      } catch (_) { /* restarting */ }
    }, 3000);
  }
  // Tells admins about updates once: just installed, or waiting for an OK.
  async function updateNotice() {
    if (!state.user.isAdmin) return;
    const u = await api('GET', '/api/update').catch(() => null);
    if (!u) return;
    if (u.updatedFrom && localStorage.getItem('kp_seen_update') !== u.current) {
      localStorage.setItem('kp_seen_update', u.current);
      toast(tr('CoffeeTalk updated to {0}', u.current) + ' 🎉', 'good');
    } else if (u.available && !u.autoInstall && sessionStorage.getItem('kp_update_nag') !== u.latest.version) {
      sessionStorage.setItem('kp_update_nag', u.latest.version);
      toast(tr(u.state === 'ready' ? 'CoffeeTalk {0} is ready to install: Settings → Updates' : 'CoffeeTalk {0} is available: Settings → Updates', u.latest.version), 'good');
    } else if (!u.autoChosen && u.kind !== 'none' && u.kind !== 'android' && !localStorage.getItem('kp_update_optin')) {
      // Automatic updates are opt-in: ask once, and remember the answer on the computer.
      localStorage.setItem('kp_update_optin', '1');
      const pick = (body) => safe(async () => { await api('PUT', '/api/update', body); d.close(); toast('Saved. You can change this any time in Settings → Updates.', 'good'); });
      const d = dialog(h('h2', {}, 'Keep CoffeeTalk up to date?'),
        h('p', {}, 'New versions bring fixes and new features. CoffeeTalk can look for them, download them and install them by itself, or only when you ask.'),
        h('div', { style: { display: 'flex', flexDirection: 'column', gap: '.5rem' } },
          h('button', { class: 'btn primary', onclick: pick(u.canInstall ? { autoCheck: true, autoDownload: true, autoInstall: true } : { autoCheck: true }) }, u.canInstall ? 'Check, download and install by itself' : 'Check by itself and tell me'),
          u.canInstall ? h('button', { class: 'btn', onclick: pick({ autoCheck: true, autoDownload: true, autoInstall: false }) }, 'Download by itself, but ask before installing') : null,
          u.canInstall ? h('button', { class: 'btn', onclick: pick({ autoCheck: true, autoDownload: false, autoInstall: false }) }, 'Just tell me when there’s a new version') : null,
          h('button', { class: 'btn ghost', onclick: pick({ autoCheck: false, autoDownload: false, autoInstall: false }) }, 'Only when I check (Settings → Updates)')));
    }
  }
  // ---------- crash and bug reports ----------
  // Nothing is sent without a yes: crash reports wait for an admin's choice, bug reports go when
  // someone presses Send. (This is what F-Droid asks of apps, and what people deserve.)
  const REPORT_MODES = { ask: 'Ask me each time', auto: 'Send crash reports by themselves', off: 'Never send crash reports' };
  async function drawReports() {
    const box = $('#reports-box');
    if (!box) return;
    const kids = [h('p', { class: 'hint' }, 'Reports help fix problems. They go to CoffeeTalk’s developer by email and include the version, the kind of computer, what went wrong and recent log lines, with keys, passwords, addresses and names taken out. Never your chats.'),
      h('div', { class: 'row' }, h('button', { class: 'btn primary', onclick: () => bugReportDialog() }, icon('send'), 'Report a bug'))];
    if (state.user.isAdmin) {
      const r = await api('GET', '/api/reports');
      const mode = h('select', { class: 'input' }, Object.entries(REPORT_MODES).map(([v, t]) => h('option', { value: v }, t)));
      mode.value = r.mode;
      mode.addEventListener('change', safe(async () => { await api('PUT', '/api/reports/mode', { mode: mode.value }); toast('Saved', 'good'); drawReports(); }));
      kids.push(field('When CoffeeTalk crashes', mode, 'Crash reports are kept on this computer until you choose.'));
      if (r.pending.length) kids.push(h('div', { class: 'tool-list' }, r.pending.map((p) => h('div', { class: 'row', style: { flexWrap: 'wrap' } },
        h('span', { style: { flex: 1, minWidth: '12em' } }, h('b', {}, p.summary), h('div', { class: 'hint' }, new Date(p.time).toLocaleString())),
        h('button', { class: 'btn small', onclick: () => showReport(p.id) }, 'View'),
        h('button', { class: 'btn primary small', onclick: safe(() => sendReport(p.id)) }, 'Send'),
        h('button', { class: 'btn ghost small', onclick: safe(async () => { await api('DELETE', '/api/reports/' + p.id); drawReports(); }) }, 'Don’t send')))));
    }
    box.replaceChildren(h('div', { class: 'card' }, ...kids));
  }
  async function sendReport(id) {
    const r = await api('POST', '/api/reports/' + id + '/send');
    if (r.sent) toast('Report sent. Thank you!', 'good');
    else offerEmail(r);
    drawReports();
  }
  // When the report service can't be reached, offer the same report as an email draft.
  function offerEmail(r) {
    const d = dialog(h('h2', {}, 'Couldn’t send it right now'),
      h('p', {}, (r.error || 'The report service didn’t answer') + '. You can send the same report from your email app instead.'),
      h('div', { class: 'row end' },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Not now'),
        h('a', { class: 'btn primary', href: r.mailto, onclick: () => setTimeout(() => d.close(), 300) }, icon('send'), 'Open an email')));
  }
  async function showReport(id) {
    const r = await api('GET', '/api/reports/' + id);
    const d = dialog(h('h2', {}, 'Crash report'), h('p', { class: 'hint' }, 'This is exactly what would be sent.'),
      h('pre', { class: 'report-text' }, r.text),
      h('div', { class: 'row end' },
        h('button', { class: 'btn ghost', onclick: safe(async () => { await api('DELETE', '/api/reports/' + id); d.close(); drawReports(); }) }, 'Don’t send'),
        h('button', { class: 'btn primary', onclick: safe(async () => { d.close(); await sendReport(id); }) }, icon('send'), 'Send')));
  }
  // Asks admins once per visit about crash reports waiting for a decision.
  async function crashNotice() {
    if (!state.user.isAdmin || sessionStorage.getItem('kp_crash_asked')) return;
    const r = await api('GET', '/api/reports').catch(() => null);
    if (!r || r.mode !== 'ask' || !r.pending.length) return;
    sessionStorage.setItem('kp_crash_asked', '1');
    const n = r.pending.length;
    const d = dialog(h('h2', {}, 'CoffeeTalk ran into a problem'),
      h('p', {}, n === 1 ? 'There’s a crash report about: ' : 'There are ' + n + ' crash reports, the latest about: ', h('b', {}, r.pending[0].summary)),
      h('p', { class: 'hint' }, 'Sending it helps fix the problem. It goes to CoffeeTalk’s developer and includes the version, the kind of computer, the error and recent log lines, with keys, passwords, addresses and names taken out. Never your chats.'),
      h('div', { class: 'row', style: { flexWrap: 'wrap', justifyContent: 'flex-end' } },
        h('button', { class: 'btn ghost', onclick: safe(async () => { for (const p of r.pending) await api('DELETE', '/api/reports/' + p.id); d.close(); }) }, 'Don’t send'),
        h('button', { class: 'btn', onclick: () => { d.close(); showReport(r.pending[0].id); } }, 'See what’s in it'),
        h('button', { class: 'btn', onclick: safe(async () => { await api('PUT', '/api/reports/mode', { mode: 'auto' }); d.close(); toast('Sent. Future crash reports will go by themselves (change this in Settings).', 'good'); }) }, 'Always send'),
        h('button', { class: 'btn primary', onclick: safe(async () => { d.close(); for (const p of r.pending) await sendReport(p.id); }) }, icon('send'), 'Send')));
  }
  function bugReportDialog() {
    const what = h('textarea', { class: 'input', rows: 4, placeholder: 'For example: the microphone button turns red but nothing happens.' });
    const steps = h('textarea', { class: 'input', rows: 3, placeholder: 'What you expected, and the steps that make it happen.' });
    const contact = h('input', { class: 'input', type: 'email', placeholder: 'you@example.com', autocomplete: 'email' });
    const withLog = h('input', { type: 'checkbox', checked: true });
    const preview = h('pre', { class: 'report-text' }, '');
    const body = () => ({ what: what.value, steps: steps.value, contact: contact.value, includeLog: state.user.isAdmin && withLog.checked });
    const details = h('details', {}, h('summary', {}, 'See exactly what will be sent'), preview);
    details.addEventListener('toggle', safe(async () => { if (details.open) preview.textContent = what.value.trim() ? (await api('POST', '/api/reports/bug', { ...body(), preview: true })).text : 'Say what went wrong first.'; }));
    const d = dialog(h('h2', {}, 'Report a bug'),
      h('p', { class: 'hint' }, 'This goes to CoffeeTalk’s developer by email. Thank you for helping!'),
      field('What went wrong?', what), field('Anything else? (optional)', steps),
      field('Your email (optional, if you’d like an answer)', contact),
      state.user.isAdmin ? h('label', { class: 'switch', style: { margin: '.3rem 0 .6rem' } }, withLog, 'Include CoffeeTalk’s recent log (keys, addresses and names are taken out)') : null,
      details,
      h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async (e) => {
          if (!what.value.trim()) { what.focus(); throw new Error('Say what went wrong first'); }
          e.target.disabled = true;
          try {
            const r = await api('POST', '/api/reports/bug', body());
            d.close();
            if (r.sent) toast('Bug report sent. Thank you!', 'good'); else offerEmail(r);
          } finally { e.target.disabled = false; }
        }) }, icon('send'), 'Send')));
    what.focus();
  }
  // Errors in this page itself become crash reports (a few per visit at most).
  (function catchPageErrors() {
    let sent = 0;
    const seen = new Set();
    const note = (summary, details) => {
      summary = String(summary || 'Unknown error').slice(0, 200);
      if (sent >= 3 || seen.has(summary) || !state.user) return;
      seen.add(summary); sent++;
      fetch('api/reports/page-error', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-Kaffeprat': '1' },
        body: JSON.stringify({ summary, details: String(details || '').slice(0, 15000) + '\nPage: ' + location.hash.replace(/[0-9a-f]{12,}/g, '{id}') }) }).catch(() => {});
    };
    window.addEventListener('error', (e) => { if (e.error || e.message) note(e.message, (e.error && e.error.stack) || (e.filename + ':' + e.lineno)); });
    window.addEventListener('unhandledrejection', (e) => {
      const r = e.reason;
      if (r && r.fromServer) return; // the server's own answers are shown to the person already
      if (r && /Failed to fetch|NetworkError|Load failed|aborted/i.test(String(r.message || r))) return; // the connection, not a bug
      note(r && r.message ? r.message : String(r), r && r.stack);
    });
  })();

  function aboutCard() {
    return h('div', { class: 'card' },
      h('p', {}, h('b', {}, 'CoffeeTalk ' + state.status.version), ' — a chat over coffee, on your own hardware.'),
      h('p', {}, 'Free forever. No ads, no subscriptions, no telemetry and no usage limits: local AI models, voice recognition, natural voices, knowledge bases, meeting notes and encrypted household accounts all run on your own devices. Open source under the ', h('a', { href: 'https://www.gnu.org/licenses/agpl-3.0.html', target: '_blank', rel: 'noopener' }, 'GNU AGPL-3.0'), '.'),
      h('p', {}, 'Includes ', h('a', { href: '#/roundtable' }, 'AI Roundtable and Structured Debates'), ', hands-free voice with the Pip companion (English & Spanish commands, Whisper/Headphones-only/Silent reply modes, and live diagnostics), dark theme palettes, and optional bring-your-own-key Claude, ChatGPT and Gemini providers with Private mode, context limits and monthly spending caps.'),
      h('p', {}, 'Powered by ', h('a', { href: 'https://github.com/ggml-org/llama.cpp', target: '_blank', rel: 'noopener' }, 'llama.cpp'), ', ', h('a', { href: 'https://github.com/ggml-org/whisper.cpp', target: '_blank', rel: 'noopener' }, 'whisper.cpp'), ' and Piper. Models come from their makers via Hugging Face, each under its own license.'),
      h('p', { style: { margin: 0 } }, h('a', { href: 'https://github.com/Kabifff/CoffeeTalk', target: '_blank', rel: 'noopener' }, 'Source code on GitHub'), ' · Made in Saint Paul, Minnesota'));
  }

  let engineSig = '';
  // Changes when the engine card in Settings needs drawing again.
  const engineState = (e) => JSON.stringify([e.installed, e.version, e.variant, e.install.active, e.usesDevices, (e.devices || []).map((d) => [d.id, d.name, d.memoryMB])]);
  async function drawEngine() {
    const box = $('#engine-box');
    if (!box) return;
    const e = state.engine = await api('GET', '/api/engine');
    engineSig = engineState(e);
    if (e.bundled) {
      box.replaceChildren(h('div', { class: 'card' }, h('p', {}, h('span', { class: 'dot on' }), ' The engine is built into this app.'), limitsRow(e)));
      return;
    }
    const variant = h('select', { class: 'input' }, e.variants.map((v) => h('option', { value: v.id }, v.label)));
    variant.value = e.variant || (e.variants[0] && e.variants[0].id) || '';
    const note = h('p', { class: 'hint' });
    const setNote = () => { const v = e.variants.find((x) => x.id === variant.value); note.textContent = v ? v.note || '' : ''; };
    variant.addEventListener('change', setNote);
    setNote();
    box.replaceChildren(h('div', { class: 'card' },
      h('div', { class: 'row' }, h('span', { class: 'dot ' + (e.installed ? 'on' : 'warn') }), h('b', {}, e.installed ? tr('llama.cpp {0} is installed', e.version) : 'Not installed yet'), e.installed ? h('span', { class: 'pill' }, (e.variants.find((v) => v.id === e.variant) || {}).label || e.variant) : null),
      h('p', { class: 'hint' }, 'The engine is llama.cpp, the open-source program that actually runs the models (Jan uses it too). CoffeeTalk downloads the official build from GitHub.'),
      devicesList(e),
      field('Type', variant), note,
      h('div', { id: 'engine-progress' }),
      h('button', { class: 'btn primary', disabled: e.install.active, onclick: safe(async () => { await api('POST', '/api/engine/install', { variant: variant.value }); toast('Installing engine…', 'good'); drawEngineProgress(); }) }, icon('down'), e.installed ? 'Update / switch' : 'Install engine'),
      limitsRow(e)));
    drawEngineProgress();
  }
  // The graphics cards the engine found, and which ones models run on.
  function devicesList(e) {
    if (!e.devices || !e.devices.length) return null;
    const used = (e.usesDevices || '').split(',').filter(Boolean);
    const isUsed = (d) => !used.length || used.includes(d.id);
    return h('div', { style: { margin: '.4rem 0 1rem' } },
      h('div', { class: 'list' }, e.devices.map((d) => h('div', { class: 'list-row' },
        h('span', { class: 'dot ' + (isUsed(d) ? 'on' : '') }),
        h('div', { class: 'grow' }, h('b', {}, d.name), h('div', { class: 'sub' }, fmtBytes(d.memoryMB * 1048576) + ' · ' + tr(d.integrated ? 'Built into the processor' : 'Graphics card'))),
        h('span', { class: 'pill' + (isUsed(d) ? '' : ' grey') }, isUsed(d) ? 'Runs models' : 'Not used')))),
      used.length ? h('p', { class: 'hint' }, 'Graphics built into the processor are left out: they share the computer’s slower memory, so models load and answer much more slowly there. To choose yourself, add -dev to a model’s extra options.') : null);
  }
  // CoffeeTalk opens without waiting for the engine to list the graphics cards. When that's still
  // going on, this calls redraw once it's done, if the answer is different from the last one.
  function whenCardsKnown(redraw) {
    if (!state.engine || !state.engine.checkingDevices) return;
    const before = gpuBytes();
    api('GET', '/api/engine?wait=1').then((e) => { state.engine = e; if (gpuBytes() !== before) redraw(); }).catch(() => { /* the labels stay as they are */ });
  }
  // Graphics card memory models can use, in bytes (0 if unknown).
  function gpuBytes() {
    const e = state.engine;
    if (!e || !e.devices || !e.devices.length) return 0;
    const used = (e.usesDevices || '').split(',').filter(Boolean);
    return e.devices.filter((d) => used.length ? used.includes(d.id) : !d.integrated).reduce((n, d) => n + d.memoryMB * 1048576, 0);
  }
  // Like LM Studio's "full GPU offload possible": will a model this size fit on the graphics card?
  function fitPill(bytes) {
    const gpu = gpuBytes();
    if (!gpu || !bytes) return null;
    if (bytes < gpu * 0.85) return h('span', { class: 'pill', title: 'The whole model fits on the graphics card, with room for the conversation' }, 'Fits your graphics card');
    if (bytes < gpu * 1.6) return h('span', { class: 'pill gold', title: 'Part of the model runs on the processor, which is slower' }, 'Partly on the graphics card');
    return h('span', { class: 'pill brick', title: 'Most of it would run on the processor: slow' }, 'Too big for your graphics card');
  }
  function limitsRow(e) {
    const max = h('input', { class: 'input', type: 'number', min: '1', max: '8', value: e.maxLoaded });
    // 0 keeps a model loaded until CoffeeTalk closes, so replies start straight away.
    const choices = [[0, 'Never (keep it ready until CoffeeTalk closes)'], [5, 'After 5 minutes unused'], [15, 'After 15 minutes unused'], [30, 'After 30 minutes unused'], [60, 'After 1 hour unused']];
    if (!choices.some(([m]) => m === e.idleMinutes)) choices.push([e.idleMinutes, 'After ' + e.idleMinutes + ' minutes unused']);
    const idle = h('select', { class: 'input' }, choices.map(([m, label]) => h('option', { value: m, selected: m === e.idleMinutes }, label)));
    return h('div', { style: { marginTop: '1rem' } }, h('div', { class: 'row', style: { alignItems: 'flex-end', flexWrap: 'wrap' } },
      h('div', { style: { flex: 1, minWidth: '10em' } }, field('Models loaded at once', max)), h('div', { style: { flex: 2, minWidth: '14em' } }, field('Unload a model', idle)),
      h('button', { class: 'btn', style: { marginBottom: '1em' }, onclick: safe(async () => { await api('PUT', '/api/engine/limits', { maxLoaded: Number(max.value), idleMinutes: Number(idle.value) }); toast('Saved', 'good'); }) }, 'Save')),
      h('p', { class: 'hint', style: { marginTop: 0 } }, 'Keeping the model loaded means no waiting for it to load before an answer. Unloading frees your graphics card for games when nobody is chatting.'));
  }
  async function drawEngineProgress() {
    const box = $('#engine-progress');
    if (!box) return;
    const e = await api('GET', '/api/engine');
    const sig = engineState(e);
    if (sig !== engineSig) { engineSig = sig; return drawEngine(); }
    const i = e.install;
    box.replaceChildren(i.active ? h('div', { style: { margin: '.5rem 0 1rem' } }, h('div', { class: 'hint' }, i.stage + (i.total ? ' · ' + fmtBytes(i.done) + ' of ' + fmtBytes(i.total) : '')), h('div', { class: 'progress' }, h('i', { style: { width: (i.total ? 100 * i.done / i.total : 5) + '%' } })))
      : i.error ? h('p', { class: 'error-text' }, i.error) : '');
  }

  function qrImg(text) {
    if (!window.qrcode) return null;
    const q = qrcode(0, 'M');
    q.addData(text);
    q.make();
    return h('div', { class: 'qr' }, h('img', { src: q.createDataURL(6, 2), alt: 'QR code for ' + text }));
  }
  let twoStepRule = null; // the admin's two-step sign-in rule, once the Accounts card has read it
  // Drawn again when something changed (or with now, after the person changed something), but not
  // under someone typing. What was drawn is kept with the box: it's a new, empty one each time
  // Settings opens.
  async function drawRemote(now) {
    const box = $('#remote-box');
    if (!box) return;
    const r = await api('GET', '/api/remote');
    const sig = JSON.stringify(r) + twoStepRule;
    if (!now && (sig === box._drawn || box.querySelector('input:not([type=checkbox]):focus, select:focus'))) return;
    box._drawn = sig;
    const optionsOpen = !!box.querySelector('details[open]');
    const ts = r.tailscale, cf = r.cloudflare;
    const pairLink = (url) => 'kaffeprat://connect?url=' + encodeURIComponent(url);
    const urlBlock = (url) => h('div', { class: 'row', style: { alignItems: 'flex-start', marginTop: '.8rem' } }, qrImg(pairLink(url)),
      h('div', { style: { flex: 1, minWidth: '200px' } }, h('p', { style: { marginTop: 0 } }, h('b', {}, 'Your address: '), h('a', { href: url, target: '_blank', rel: 'noopener' }, url)),
        h('p', { class: 'hint' }, 'On your phone, open the CoffeeTalk app and scan this code with the phone’s camera, or type the address in the app.'),
        h('button', { class: 'btn small', onclick: () => copyText(url) }, icon('copy'), 'Copy address')));

    const lanOn = h('input', { type: 'checkbox', checked: r.lan.enabled });
    lanOn.addEventListener('change', safe(async () => { await api('PUT', '/api/remote', { lan: { enabled: lanOn.checked } }); await drawRemote(true); }));
    const lanCard = h('div', { class: 'card' },
      h('div', { class: 'row' }, h('h3', { style: { margin: 0, flex: 1 } }, '🏠 Home Wi-Fi'), h('label', { class: 'switch' }, lanOn, r.lan.enabled ? 'On' : 'Off')),
      h('p', { class: 'hint' }, 'Lets phones and laptops on your own network connect with no extra apps. If Windows asks about the firewall, allow CoffeeTalk on private networks.'),
      r.lan.error ? h('p', { class: 'error-text' }, r.lan.error) : null,
      r.lan.enabled && r.lan.urls.length ? urlBlock(r.lan.urls[0]) : null,
      r.lan.enabled && r.lan.urls.length > 1 ? h('p', { class: 'hint' }, 'Also reachable at: ' + r.lan.urls.slice(1).join(', ')) : null);
    const tsOn = h('input', { type: 'checkbox', checked: ts.enabled, disabled: !r.tailscaleAvailable });
    const tsHost = h('input', { class: 'input', value: ts.hostname, placeholder: 'coffeetalk' });
    const tsKey = h('input', { class: 'input', type: 'password', placeholder: 'Optional: tskey-auth-…' });
    const tsCard = h('div', { class: 'card' },
      h('div', { class: 'row' }, h('h3', { style: { margin: 0, flex: 1 } }, '🛡️ Tailscale (private)'), h('label', { class: 'switch' }, tsOn, ts.enabled ? 'On' : 'Off')),
      h('p', { class: 'hint' }, 'A private network between your devices. Nothing is opened to the internet. Install the free Tailscale app on your phone and sign in with the same account.'),
      ts.enabled ? h('div', { class: 'row' }, h('span', { class: 'dot ' + (ts.state === 'Running' ? 'on' : ts.error ? 'bad' : 'warn') }), h('b', {}, { Running: 'Connected', NeedsLogin: 'Needs you to sign in', Starting: 'Starting…', Stopped: 'Stopped' }[ts.state] || ts.state || 'Starting…')) : null,
      ts.error ? h('p', { class: 'error-text' }, ts.error) : null,
      ts.loginUrl && ts.state !== 'Running' ? h('p', {}, h('a', { class: 'btn warm', href: ts.loginUrl, target: '_blank', rel: 'noopener' }, 'Sign in to Tailscale'), h('span', { class: 'hint' }, ' This adds “' + ts.hostname + '” to your Tailscale devices.')) : null,
      ts.state === 'Running' && ts.url ? urlBlock(ts.url) : null,
      ts.state === 'Running' && ts.https ? h('p', { class: 'hint' }, '🔒 Secure (https), with a certificate from Tailscale. Devices set up with ' + ts.plainUrl + ' keep working.') : null,
      ts.state === 'Running' && ts.httpsHint ? h('p', { class: 'hint' }, 'For a secure https address, turn on HTTPS certificates for your tailnet: ',
        h('a', { href: 'https://login.tailscale.com/admin/dns', target: '_blank', rel: 'noopener' }, 'Tailscale admin console → DNS'), ' → HTTPS Certificates → Enable. CoffeeTalk picks it up within a minute.') : null,
      h('details', { style: { marginTop: '.8rem' }, open: optionsOpen }, h('summary', { class: 'hint' }, 'Options'), h('div', { style: { marginTop: '.6rem' } },
        field('Device name', tsHost, 'Your address becomes https://' + (ts.hostname || 'coffeetalk') + '.<your-tailnet>.ts.net'),
        field('Auth key (optional)', tsKey, 'Only needed if you can’t open the sign-in link on this computer.'),
        h('button', { class: 'btn small danger', onclick: safe(async () => { if (await confirmDialog('Sign this computer out of Tailscale?', 'You can sign in again later.', 'Sign out', true)) { await api('POST', '/api/remote/tailscale/logout'); await drawRemote(true); } }) }, 'Sign out of Tailscale'))));
    tsOn.addEventListener('change', safe(async () => { await api('PUT', '/api/remote', { tailscale: { enabled: tsOn.checked, hostname: tsHost.value, authKey: tsKey.value } }); toast(tsOn.checked ? 'Starting Tailscale…' : 'Tailscale off', 'good'); setTimeout(safe(drawRemote), 800, true); }));

    const cfOn = h('input', { type: 'checkbox', checked: cf.enabled });
    const mode = h('select', { class: 'input' }, h('option', { value: 'quick' }, 'Quick link (no account needed, address changes each restart)'), h('option', { value: 'token' }, 'My own domain (Cloudflare account, address stays the same)'));
    mode.value = cf.mode || 'quick';
    const token = h('input', { class: 'input', type: 'password', placeholder: cf.hasToken ? 'Saved — paste a new one to replace it' : 'Paste the tunnel token (or the whole install command)' });
    const pub = h('input', { class: 'input', placeholder: 'https://ai.stpaulmesh.com', value: cf.mode === 'token' ? cf.publicUrl || '' : '' });
    const tokenFields = h('div', { style: { display: mode.value === 'token' ? '' : 'none' } },
      h('ol', { class: 'hint' },
        h('li', {}, 'In the Cloudflare dashboard, open Zero Trust → Networks → Tunnels → Create a tunnel (Cloudflared).'),
        h('li', {}, 'Copy the token it shows and paste it below.'),
        h('li', {}, 'Add a public hostname such as ai.stpaulmesh.com pointing to the service ', h('code', {}, 'http://localhost:' + r.localPort), '.')),
      field('Tunnel token', token), field('Your public address', pub));
    mode.addEventListener('change', () => { tokenFields.style.display = mode.value === 'token' ? '' : 'none'; });
    const save = safe(async () => { await api('PUT', '/api/remote', { cloudflare: { enabled: cfOn.checked, mode: mode.value, token: token.value, url: pub.value } }); toast(cfOn.checked ? 'Starting Cloudflare tunnel…' : 'Tunnel off', 'good'); setTimeout(safe(drawRemote), 1200, true); });
    cfOn.addEventListener('change', save);
    const cfCard = h('div', { class: 'card' },
      h('div', { class: 'row' }, h('h3', { style: { margin: 0, flex: 1 } }, '🌐 Cloudflare Tunnel (web address)'), h('label', { class: 'switch' }, cfOn, cf.enabled ? 'On' : 'Off')),
      h('p', { class: 'hint' }, 'Gives CoffeeTalk an https address that works from any phone or browser with no VPN. Anyone can reach the sign-in page, so use strong passwords.'),
      cf.enabled && twoStepRule !== null && twoStepRule !== 'all' ? h('div', { class: 'callout', style: { margin: '.6rem 0' } }, state.user.twoStep
        ? 'Anyone on the internet can reach the sign-in page. Consider requiring two-step sign-in for everyone, under Accounts below.'
        : 'Anyone on the internet can reach the sign-in page. Turn on two-step sign-in under Account, or require it for everyone under Accounts below.') : null,
      cf.enabled ? h('div', { class: 'row' }, h('span', { class: 'dot ' + (cf.state === 'Running' ? 'on' : cf.error ? 'bad' : 'warn') }), h('b', {}, cf.state || 'Starting…')) : null,
      cf.error ? h('p', { class: 'error-text' }, cf.error) : null,
      cf.enabled && cf.publicUrl ? urlBlock(cf.publicUrl) : null,
      field('Kind', mode), tokenFields,
      h('div', { class: 'row' }, h('button', { class: 'btn primary', onclick: save }, 'Save'), cf.log ? h('button', { class: 'btn small', onclick: () => dialog(h('h2', {}, 'Tunnel log'), h('div', { class: 'code-box', style: { maxHeight: '60vh', overflow: 'auto' } }, cf.log)) }, 'Show log') : null));
    box.replaceChildren(h('div', { class: 'callout blue', style: { marginBottom: '1rem' } }, '📱 Turn on any of these, then connect the Android app with the QR code that appears. Leave this computer on and awake, with CoffeeTalk running.'), lanCard, tsCard, cfCard);
  }

  async function drawUsers() {
    const box = $('#users-box');
    if (!box) return;
    const [users, settings, signIns] = await Promise.all([api('GET', '/api/admin/users'), api('GET', '/api/admin/settings'), api('GET', '/api/admin/sign-ins')]);
    const signup = h('input', { type: 'checkbox', checked: settings['accounts.signup'] === '1' });
    const require2 = h('select', { class: 'input' }, h('option', { value: '' }, 'Each person chooses'), h('option', { value: 'admins' }, 'Required for admins'), h('option', { value: 'all' }, 'Required for everyone'));
    require2.value = settings['accounts.twoStep'] || '';
    twoStepRule = require2.value;
    require2.addEventListener('change', safe(async () => { await api('PUT', '/api/admin/settings', { 'accounts.twoStep': require2.value }); toast('Saved', 'good'); drawUsers(); }));
    const WHAT = { password: 'password', code: 'app code', recovery: 'recovery code', blocked: 'too many tries' };
    const activity = h('details', { style: { marginTop: '1rem' }, open: signIns.failedToday >= 5 }, h('summary', {}, tr('Recent sign-in attempts') + (signIns.failedToday ? ' · ' + tr('{0} failed in the last day', signIns.failedToday) : '')),
      h('p', { class: 'hint' }, 'After 8 wrong tries in 15 minutes from one address, or against one account, CoffeeTalk stops accepting tries from it for 15 minutes.'),
      h('div', { class: 'list' }, signIns.events.slice(0, 30).map((e) => h('div', { class: 'list-row' }, h('span', { class: 'dot ' + (e.ok ? 'on' : 'bad') }),
        h('div', { class: 'grow' }, h('b', {}, '@' + e.username), ' · ', tr(e.ok ? 'Signed in' : 'Didn’t get in'), ' · ', tr(WHAT[e.what] || e.what), h('div', { class: 'sub' }, ago(e.at) + ' · ' + e.ip))))));
    signup.addEventListener('change', safe(async () => { await api('PUT', '/api/admin/settings', { 'accounts.signup': signup.checked ? '1' : '0' }); toast('Saved', 'good'); }));
    const add = () => {
      const f = h('form', {}, h('h2', {}, 'Add an account'),
        field('Name', h('input', { class: 'input', name: 'displayName' })),
        field('Username', h('input', { class: 'input', name: 'username', required: true, autocapitalize: 'none' })),
        field('Starting password', h('input', { class: 'input', name: 'password', type: 'text', required: true }), 'At least 10 characters. They can change it under Account.'),
        h('label', { class: 'switch', style: { marginBottom: '1rem' } }, h('input', { type: 'checkbox', name: 'isAdmin' }), 'Admin (can manage models, engine and accounts)'),
        h('div', { class: 'row end' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'), h('button', { class: 'btn primary' }, 'Add')));
      const d = dialog(f);
      f.addEventListener('submit', safe(async (e) => { e.preventDefault(); const v = Object.fromEntries(new FormData(f)); await api('POST', '/api/admin/users', { ...v, isAdmin: !!v.isAdmin }); d.close(); drawUsers(); toast('Account added', 'good'); }));
    };
    box.replaceChildren(h('div', { class: 'card' },
      h('p', { class: 'hint', style: { marginTop: 0 } }, 'Each account has its own private chats and assistants. Admins can’t read anyone’s chats either; people choose what to share.'),
      h('div', { class: 'list' }, users.map((x) => h('div', { class: 'list-row' },
        h('span', { class: 'avatar', style: { background: faded(x.color) || 'var(--accent)' } }, initials(x.displayName)),
        h('div', { class: 'grow' }, h('b', {}, x.displayName), ' ', x.isAdmin ? h('span', { class: 'pill gold' }, 'admin') : null, ' ', x.disabled ? h('span', { class: 'pill brick' }, 'turned off') : null, ' ', x.twoStep ? h('span', { class: 'pill' }, 'two-step') : null, h('div', { class: 'sub' }, '@' + x.username)),
        x.id !== state.user.id ? [
          x.twoStep ? h('button', { class: 'btn small', title: tr('Turn off two-step sign-in (for a lost phone)'), onclick: safe(async () => { if (!await confirmDialog(tr('Turn off two-step sign-in for {0}?', x.displayName), 'For a lost phone. They can sign in with just their password and turn it on again under Account (or set it up as they sign in, if it’s required).', 'Turn off', true)) return; await api('PATCH', '/api/admin/users/' + x.id, { twoStep: false }); toast(tr('Two-step sign-in is off for {0}', x.displayName), 'good'); drawUsers(); }) }, icon('lock'), 'Reset two-step') : null,
          h('button', { class: 'btn small', onclick: safe(async () => { if (!await confirmDialog('New password for ' + x.displayName + '?', 'Chats are encrypted with each person’s own password. If ' + x.displayName + ' hasn’t used CoffeeTalk since it was last started, their chats that nobody else can open will be lost for good. If they still remember their password, they can change it themselves under Account instead.', 'Set a new password', true)) return; const pw = await promptDialog('New password for ' + x.displayName, ''); if (pw) { await api('PATCH', '/api/admin/users/' + x.id, { password: pw }); toast('Password changed', 'good'); } }) }, icon('key')),
          h('button', { class: 'btn small', onclick: safe(async () => { await api('PATCH', '/api/admin/users/' + x.id, { isAdmin: !x.isAdmin }); drawUsers(); }) }, x.isAdmin ? 'Make regular' : 'Make admin'),
          h('button', { class: 'btn small', onclick: safe(async () => { await api('PATCH', '/api/admin/users/' + x.id, { disabled: !x.disabled }); drawUsers(); }) }, x.disabled ? 'Turn on' : 'Turn off'),
          h('button', { class: 'btn small danger', 'aria-label': 'Delete account', onclick: safe(async () => { if (await confirmDialog('Delete ' + x.displayName + '’s account?', 'Their chats and assistants are deleted too. This can’t be undone.', 'Delete', true)) { await api('DELETE', '/api/admin/users/' + x.id); drawUsers(); } }) }, icon('trash'))] : h('span', { class: 'pill grey' }, 'you')))),
      h('div', { class: 'row', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: add }, icon('plus'), 'Add account'), h('span', { class: 'spacer' }), h('label', { class: 'switch' }, signup, 'Let people make their own accounts')),
      h('div', { style: { marginTop: '1rem' } }, field('Two-step sign-in', require2, 'When it’s required, people without it set it up the next time they sign in. Someone who loses their phone and recovery codes can be reset here, or with coffeetalk reset-two-step NAME on this computer.')),
      activity));
  }

  async function drawGeneral() {
    const box = $('#general-box');
    if (!box) return;
    const s = await api('GET', '/api/admin/settings');
    const prompt = h('textarea', { class: 'input', rows: 4, placeholder: 'For example: You are a helpful assistant. Today is {{date}}.' });
    prompt.value = s['chat.systemPrompt'] || '';
    const hf = h('input', { class: 'input', type: 'password', placeholder: s['hf.token.set'] ? 'Saved — paste a new one to replace it' : 'hf_…' });
    const ollama = h('input', { type: 'checkbox', checked: s['api.ollamaLocal'] === '1' });
    const corsMode = s['api.cors'] === '*' ? '*' : s['api.cors'] ? 'list' : '';
    const cors = h('select', { class: 'input' }, [['', 'Off: only apps, not web pages on other sites'], ['list', 'Only the sites I list'], ['*', 'Any website (careful)']].map(([v, l]) => h('option', { value: v }, l)));
    cors.value = corsMode;
    const corsList = h('textarea', { class: 'input mono', rows: 2, placeholder: 'https://my-web-app.example.com' });
    corsList.value = corsMode === 'list' ? s['api.cors'] : '';
    const corsBox = h('div', {}, field('Sites (one per line)', corsList));
    const syncCors = () => { corsBox.hidden = cors.value !== 'list'; };
    cors.addEventListener('change', syncCors); syncCors();
    const login = h('input', { type: 'checkbox', checked: !!s.startAtLogin });
    login.addEventListener('change', safe(async () => { const r = await api('PUT', '/api/admin/start-at-login', { on: login.checked }); login.checked = r.startAtLogin; toast('Saved', 'good'); }));
    box.replaceChildren(h('div', { class: 'card' },
      s.canStartAtLogin ? [h('label', { class: 'switch', style: { marginBottom: '.4rem' } }, login, 'Start CoffeeTalk when I sign in to Windows'),
        h('p', { class: 'hint' }, 'It starts in the tray, so your phone, watch and other apps can reach it without opening it first.')] : null,
      field('Default instructions for every new chat', prompt),
      field('Hugging Face token (optional)', hf, 'Only needed for models that ask you to accept a license on huggingface.co first.'),
      h('label', { class: 'switch', style: { marginBottom: '.4rem' } }, ollama, 'Let apps on this computer use the Ollama-style API without a key'),
      h('p', { class: 'hint' }, tr('Apps made for Ollama can connect to'), ' ', h('code', {}, location.origin), tr('. From other devices they need an API key.')),
      field('Web pages on other sites using the model APIs (CORS)', cors, 'Like LM Studio’s “Enable CORS”: lets a web app in your browser use your models through the OpenAI-, LM Studio- and Ollama-style APIs. Your chats and settings stay closed to other sites either way.'),
      corsBox,
      h('dl', { class: 'kv' }, h('dt', {}, 'Data folder'), h('dd', {}, s.dataDir), h('dt', {}, 'Temporary files'), h('dd', {}, s.tempDir || ''), h('dt', {}, 'Listening on'), h('dd', {}, s.listen)),
      h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: safe(async () => {
        const body = { 'chat.systemPrompt': prompt.value, 'api.ollamaLocal': ollama.checked ? '1' : '0',
          'api.cors': cors.value === '*' ? '*' : cors.value === 'list' ? corsList.value.split(/[\s,]+/).filter(Boolean).join('\n') : '' };
        if (hf.value) body['hf.token'] = hf.value;
        await api('PUT', '/api/admin/settings', body); toast('Saved', 'good'); hf.value = '';
      }) }, 'Save'))));
  }

  // ---------- linking the phone app and watch ----------
  const ADDRESS_KIND = { wifi: '🏠 Home Wi-Fi', tailscale: '🛡️ Tailscale', cloudflare: '🌐 Cloudflare' };
  const inPhoneApp = () => !!(window.KaffepratApp && typeof window.KaffepratApp.setUpWatch === 'function');
  function linkCard() {
    const kids = [h('p', { class: 'hint', style: { marginTop: 0 } },
      'Use this account in the CoffeeTalk phone app, and on your Galaxy Watch through the phone. Everything runs on the computer with CoffeeTalk: its models, tools and internet connection. Your chats are kept there, and they show up on every device as they happen.')];
    if (inPhoneApp()) {
      kids.push(h('div', { class: 'row' }, h('button', { class: 'btn primary', onclick: () => {
        window.kaffepratWatchResult = (r) => { toast(r.ok ? '⌚ ' + (r.note || 'Your watch is set up.') : (r.error || 'Couldn’t set up the watch.'), r.ok ? 'good' : 'err'); };
        window.KaffepratApp.setUpWatch();
        toast('Setting up your watch…', 'good');
      } }, '⌚ Set up my watch'), h('span', { class: 'hint' }, 'Signs your Galaxy Watch in to this account, through this phone.')));
    } else {
      kids.push(h('div', { class: 'row' }, h('button', { class: 'btn primary', onclick: safe(linkDialog) }, icon('phone'), 'Link a phone or watch'),
        h('span', { class: 'hint' }, 'Shows a code to scan with the phone, or to type on the watch. A watch can also sign in through a linked phone.')));
    }
    return h('div', { class: 'card' }, ...kids);
  }
  // The address to type on the watch: home Wi-Fi without the http:// and default port, which the watch adds.
  function watchAddress(addresses) {
    const a = addresses.find((x) => x.kind === 'wifi') || addresses.find((x) => x.kind === 'cloudflare') || addresses[0];
    const url = a ? a.url : location.origin;
    return url.replace(/\/+$/, '').replace(/^http:\/\//, '').replace(/:11500$/, '');
  }
  async function linkDialog() {
    const r = await api('POST', '/api/me/link');
    const code = r.code;
    const link = 'kaffeprat://connect?name=' + encodeURIComponent(r.computer) + r.addresses.map((a) => '&url=' + encodeURIComponent(a.url)).join('') + '&code=' + encodeURIComponent(code.replace('-', ''));
    const left = h('span', {});
    const tick = () => {
      const s = Math.max(0, r.expires - Math.floor(Date.now() / 1000));
      left.textContent = s ? 'Works once, for ' + Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0') + ' more.' : 'This code has run out. Close this and make a new one.';
    };
    tick();
    const timer = setInterval(tick, 1000);
    r.addresses = r.addresses.filter((a) => a.kind !== 'tailscale-http'); // the https one is enough to show
    const addrs = r.addresses.length
      ? h('div', {}, h('p', { class: 'hint', style: { marginBottom: '.3em' } }, 'The phone will reach this computer at:'),
        h('ul', { class: 'hint', style: { marginTop: 0 } }, r.addresses.map((a) => h('li', {}, (ADDRESS_KIND[a.kind] || a.kind) + ': ' + a.url))),
        h('p', { class: 'hint' }, 'It picks whichever works where you are: home Wi-Fi when you’re home, the others when you’re out.'))
      : h('div', { class: 'callout', style: { margin: '.6em 0' } }, 'Your phone can’t reach this computer yet. ',
        state.user.isAdmin ? h('span', {}, 'Turn on Home Wi-Fi, Tailscale or Cloudflare under ', h('a', { href: '#/settings', onclick: () => d.close() }, 'Settings → Reach this computer from anywhere'), ', then make a new code.')
          : 'Ask an admin to turn on access from other devices (Settings → Reach this computer from anywhere), then make a new code.');
    const body = h('div', {},
      h('div', { class: 'row', style: { alignItems: 'flex-start', gap: '1.2rem' } },
        r.addresses.length ? qrImg(link) : null,
        h('div', { style: { flex: 1, minWidth: '220px' } },
          h('ol', { style: { paddingLeft: '1.2em', marginTop: 0 } },
            h('li', {}, 'Install the CoffeeTalk app on your phone (the …-android.apk from the Releases page).'),
            r.addresses.length ? h('li', {}, 'Scan this square with the phone’s camera. Or open the app, tap ', h('b', {}, 'Link with a code'), ', and type:')
              : h('li', {}, 'Open the app, tap ', h('b', {}, 'Link with a code'), ', and type this computer’s address and:')),
          h('div', { class: 'link-code', 'aria-label': 'Link code ' + code.split('').join(' ') }, code),
          h('p', { class: 'hint' }, left),
          h('p', { class: 'hint' }, h('b', {}, 'On a watch: '), 'open CoffeeTalk, tap ', h('b', {}, 'On this watch'), ', and type ',
            h('b', {}, watchAddress(r.addresses)), ' and then the code.'))),
      addrs);
    const d = dialog(h('h2', {}, 'Link a phone or watch to ' + state.user.displayName + '’s account'), body,
      h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn', onclick: () => d.close() }, 'Close')));
    window.kpLinked = (device) => {
      body.replaceChildren(h('div', { class: 'callout green' }, h('b', {}, '✓ ' + (device || 'Your phone') + ' is linked.'),
        h('p', { style: { marginBottom: 0 } }, 'It uses this account now. To set up your watch, open Account in the phone app and tap ⌚ Set up my watch.')));
      if ((location.hash || '').startsWith('#/account')) setTimeout(() => showAccount().catch(() => {}), 300);
    };
    d.addEventListener('close', () => { clearInterval(timer); window.kpLinked = null; });
  }

  // ---------- account ----------
  const KEY_SCOPES = { models: 'Models only', read: 'Read only', full: 'Everything' };
  // Making or changing an API key: its name, what it may do, and when it stops working.
  function keyDialog(k) {
    const base = location.origin;
    const name = h('input', { class: 'input', value: k ? k.name : '', placeholder: tr('For example: Home Assistant') });
    const scope = h('select', { class: 'input' },
      h('option', { value: 'models' }, tr('Models only') + ' · ' + tr('chat with your models, nothing else')),
      h('option', { value: 'read' }, tr('Read only') + ' · ' + tr('also read chats, knowledge bases and settings')),
      h('option', { value: 'full' }, tr('Everything') + ' · ' + tr('anything your account can do')));
    scope.value = k ? k.scope : 'models';
    const expiry = h('select', { class: 'input' },
      h('option', { value: '0' }, 'Never'), h('option', { value: '7' }, tr('In {0} days', 7)), h('option', { value: '30' }, tr('In {0} days', 30)),
      h('option', { value: '90' }, tr('In {0} days', 90)), h('option', { value: '365' }, 'In a year'));
    if (k && k.expiresAt) expiry.prepend(h('option', { value: 'keep' }, tr('Keep: {0}', new Date(k.expiresAt * 1000).toLocaleDateString())));
    expiry.value = k && k.expiresAt ? 'keep' : '0';
    const d = dialog(h('h2', {}, k ? 'Change API key' : 'New API key'),
      field('Name', name, 'So you know which program uses it.'),
      field('Permission', scope, 'No key can manage keys, passwords, two-step sign-in or accounts.'),
      field('Stops working', expiry),
      h('div', { class: 'row end', style: { marginTop: '1rem' } },
        h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
        h('button', { class: 'btn primary', onclick: safe(async () => {
          const body = { name: name.value.trim() || tr('My key'), scope: scope.value };
          if (expiry.value !== 'keep') body.expiresAt = expiry.value === '0' ? 0 : Math.floor(Date.now() / 1000) + Number(expiry.value) * 86400;
          if (k) { await api('PATCH', '/api/me/keys/' + k.id, body); d.close(); showAccount(); return; }
          const r = await api('POST', '/api/me/keys', body);
          d.close();
          dialog(h('h2', {}, tr('Your new key: {0}', r.key.name)), h('p', {}, 'Copy it now. For your safety it won’t be shown again.'), h('div', { class: 'code-box' }, r.secret),
            h('p', { class: 'hint' }, 'Try it:'),
            h('div', { class: 'code-box' }, r.key.scope === 'models'
              ? 'curl ' + base + '/v1/models -H "Authorization: Bearer ' + r.secret + '"'
              : 'curl ' + base + '/api/voice/ask -H "Authorization: Bearer ' + r.secret + '" -H "Content-Type: application/json" -d \'{"text":"Hello!"}\''),
            h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: () => copyText(r.secret) }, icon('copy'), 'Copy the key')));
          showAccount();
        }) }, k ? 'Save' : 'Make key')));
    name.focus();
  }
  // The API reference, from api-docs.md.
  async function showAPIDocs() {
    const body = h('div', { class: 'md api-docs', translate: 'no' }, h('p', { class: 'hint' }, 'Loading…'));
    page('API reference', h('div', { class: 'row', style: { marginBottom: '.6rem' } }, h('a', { class: 'btn ghost small', href: '#/account' }, '← ', 'Account')), h('div', { class: 'card' }, body));
    try {
      const text = await (await fetch('api-docs.md', { credentials: 'same-origin' })).text();
      renderMD(body, text.replace(/http:\/\/192\.168\.1\.20:11500/g, location.origin));
    } catch (e) { body.textContent = e.message; }
  }
  async function showAccount() {
    const u = state.user;
    const [sessions, keys, sharing, people] = await Promise.all([api('GET', '/api/me/sessions'), api('GET', '/api/me/keys'), api('GET', '/api/me/history-sharing'), api('GET', '/api/people')]);
    const name = h('input', { class: 'input', value: u.displayName });
    let color = faded(u.color);
    const colorRow = h('div', { class: 'accent-dots' });
    const drawColors = () => colorRow.replaceChildren(...COLORS.map((c) => h('button', { class: c === color ? 'on' : '', style: { background: c }, 'aria-label': 'Color ' + c, onclick: () => { color = c; drawColors(); } })));
    drawColors();
    const oldPw = h('input', { class: 'input', type: 'password', autocomplete: 'current-password' });
    const newPw = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
    const viewers = new Set(sharing.sharedWith.map((x) => x.userId));
    const base = location.origin;
    page('Account',
      sectionTitle('Profile'),
      h('div', { class: 'card' }, field('Your name', name), field('Your color', colorRow), h('div', { class: 'row end' },
        h('button', { class: 'btn primary', onclick: safe(async () => { state.user = await api('PUT', '/api/me', { displayName: name.value, color }); renderShell(); showAccount(); toast('Saved', 'good'); }) }, 'Save'))),
      sectionTitle('Password'),
      h('div', { class: 'card' }, field('Current password', oldPw), field('New password', newPw, 'At least 10 characters. Other devices get signed out. Your chats are encrypted with your password, so keep it somewhere safe: if it’s lost, an admin can set a new one, but chats only you could open can’t be recovered.'), h('div', { class: 'row end' },
        h('button', { class: 'btn primary', onclick: safe(async () => { await api('POST', '/api/me/password', { old: oldPw.value, new: newPw.value }); oldPw.value = newPw.value = ''; toast('Password changed', 'good'); }) }, 'Change password'))),
      sectionTitle('Two-step sign-in'),
      await twoStepCard(),
      sectionTitle('Share all my chats'),
      h('div', { class: 'card' }, h('p', { class: 'hint', style: { marginTop: 0 } }, 'People you tick here can read every chat you have, now and later (they can’t add to them or delete them). To share just one chat, use the share button inside it.'),
        people.length ? h('div', { class: 'list' }, people.map((p) => { const cb = h('input', { type: 'checkbox', checked: viewers.has(p.id) }); cb.addEventListener('change', () => { cb.checked ? viewers.add(p.id) : viewers.delete(p.id); }); return h('label', { class: 'list-row', style: { cursor: 'pointer' } }, cb, h('span', { class: 'avatar', style: { background: faded(p.color) || 'var(--lilac)' } }, initials(p.displayName)), h('div', { class: 'grow' }, h('b', {}, p.displayName), h('div', { class: 'sub' }, '@' + p.username))); })) : h('p', {}, 'No other accounts yet.'),
        sharing.sharedWithMe.length ? h('p', { class: 'hint' }, 'Sharing all their chats with you: ' + sharing.sharedWithMe.map((x) => x.displayName).join(', ')) : null,
        people.length ? h('div', { class: 'row end', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: safe(async () => { await api('PUT', '/api/me/history-sharing', { viewers: [...viewers] }); toast('Sharing saved', 'good'); }) }, 'Save sharing')) : null),
      sectionTitle('Your phone and watch'),
      linkCard(),
      sectionTitle('Signed-in devices'),
      h('div', { class: 'list' }, sessions.map((s) => h('div', { class: 'list-row' }, icon(/Android|phone/i.test(s.label) ? 'phone' : 'globe'), h('div', { class: 'grow' }, h('b', {}, s.label || 'Device'), s.current ? h('span', { class: 'pill', style: { marginLeft: '.4em' } }, 'this one') : null, h('div', { class: 'sub' }, 'Last used ' + ago(s.lastSeen))),
        s.current ? null : h('button', { class: 'btn small', onclick: safe(async () => { await api('DELETE', '/api/me/sessions/' + s.id); showAccount(); }) }, 'Sign out')))),
      sectionTitle('API keys', h('a', { class: 'btn ghost small', href: '#/account/api' }, icon('file'), 'API reference')),
      h('div', { class: 'card' },
        h('p', { class: 'hint', style: { marginTop: 0 } }, 'Let other programs use CoffeeTalk: OpenAI-style apps, editor plugins, scripts, home automation, and coding tools like Claude Code or OpenCode. Each key has a name and a permission, and can expire.'),
        h('div', { class: 'list' }, keys.map((k) => {
          const expired = k.expiresAt && k.expiresAt * 1000 < Date.now();
          return h('div', { class: 'list-row key-row' }, icon('key'),
            h('div', { class: 'grow' },
              h('b', { translate: 'no' }, k.name), ' ', h('span', { class: 'pill' + (k.scope === 'full' ? ' warn' : '') }, KEY_SCOPES[k.scope] || k.scope),
              expired ? h('span', { class: 'pill bad' }, 'Expired') : null,
              h('div', { class: 'sub' }, k.prefix + ' · ' + (k.lastUsed ? tr('last used {0}', ago(k.lastUsed)) + (k.lastIP ? ' · ' + k.lastIP : '') : tr('never used'))
                + (k.uses ? ' · ' + tr('{0} requests', k.uses.toLocaleString()) : '')
                + (k.expiresAt && !expired ? ' · ' + tr('expires {0}', new Date(k.expiresAt * 1000).toLocaleDateString()) : '')),
              k.lastClient ? h('div', { class: 'sub', translate: 'no', title: k.lastClient }, k.lastClient.length > 70 ? k.lastClient.slice(0, 70) + '…' : k.lastClient) : null),
            h('button', { class: 'btn small ghost', 'aria-label': tr('Edit {0}', k.name), onclick: () => keyDialog(k) }, icon('edit')),
            h('button', { class: 'btn small danger', 'aria-label': tr('Delete {0}', k.name), onclick: safe(async () => {
              if (!(await confirmDialog(tr('Delete “{0}”?', k.name), 'Programs using it stop working straight away.', 'Delete', true))) return;
              await api('DELETE', '/api/me/keys/' + k.id); showAccount();
            }) }, icon('trash')));
        })),
        h('div', { class: 'row', style: { marginTop: '1rem' } }, h('button', { class: 'btn primary', onclick: () => keyDialog(null) }, icon('plus'), 'New key')),
        h('details', { style: { marginTop: '1rem' } }, h('summary', {}, 'How to connect other apps'),
          h('p', {}, h('b', {}, 'OpenAI-style apps: '), 'base URL ', h('code', {}, base + '/v1'), ', API key = your key, model = a model ID from the Models page.'),
          h('p', {}, h('b', {}, 'Ollama-style apps: '), 'server ', h('code', {}, base), '.'),
          h('p', {}, h('b', {}, 'Claude Code (on the CoffeeTalk computer): '), 'run ', h('code', {}, 'coffeetalk launch claude'), ', or set these first:'),
          h('div', { class: 'code-box' }, 'ANTHROPIC_BASE_URL=' + base + '\nANTHROPIC_AUTH_TOKEN=<your key>\nANTHROPIC_MODEL=<model id>'),
          h('p', {}, h('b', {}, 'Scripts and home automation: '), 'everything the app does, with a key: see the ', h('a', { href: '#/account/api' }, 'API reference'), '.'))),
      h('div', { class: 'row', style: { marginTop: '2rem' } }, h('button', { class: 'btn danger', onclick: safe(async () => { listen.close(); await api('POST', '/api/logout'); state.user = null; boot(); }) }, 'Sign out')));
    goToSection();
  }

  // Listening to documents: the Listen page, the player and the headphones buttons (listen.js).
  const listen = KPListen.start({ h, icon, tr, api, safe, toast, dialog, confirmDialog, promptDialog, page, sectionTitle, field, state, readPDF, readDocument, saveLink, fmtBytes, DOC_TYPES, loadSpeech });

  // AI Roundtable, Structured Debates, and Cloud providers & privacy settings (roundtable.js).
  const roundtable = KPRoundtable({
    h, $, api, tr, icon, field, page, sectionTitle, toast, safe, state, renderMD, copyText, startChat, clientId,
    onCloudChanged: () => { drawModelState(); renderChatList(); },
  });

  // Sync saved Android audio preferences once the bridge is available.
  if (window.KaffepratApp) {
    try {
      window.KaffepratApp.setHeadsetMic?.(localStorage.getItem('kp_headsetMic') === '1');
      window.KaffepratApp.setBatteryGate?.(localStorage.getItem('kp_batteryGate') === '1');
    } catch (_) { /* older app */ }
  }

  // Handle Start / Pause / Resume / Stop from the Android Quick Settings tile, home widget, or notification.
  window.addEventListener('kp-voice-control', (e) => {
    const act = e?.detail?.action;
    if (act === 'start') {
      if (voicePref('wake', '0') !== '1') setVoicePref('wake', '1');
      startWakeWord();
      if (!voiceOpen) voiceMode();
    } else if (act === 'pause') {
      KPVoice.pauseWake();
      drawWakeChip();
    } else if (act === 'resume') {
      KPVoice.resumeWake();
      drawWakeChip();
    } else if (act === 'stop' && !voiceOpen) {
      setVoicePref('wake', '0');
      startWakeWord();
    }
  });

  // The Android app calls this after you allow the microphone.
  window.kaffepratMicGranted = () => { startWakeWord(); };

  // The Android app calls this when the phone's back button is pressed.
  window.kaffepratBack = () => {
    const help = $('dialog.help[open]');
    if (help) { help._back(); return true; }
    if (document.querySelector('.voice-close')) { document.querySelector('.voice-close').click(); return true; }
    const top = [...document.querySelectorAll('dialog[open]')].pop(); // the one over the others
    if (top) { top.close(); return true; }
    if ($('#shell')?.classList.contains('nav-open')) { closeNav(); return true; }
    if (location.hash && location.hash !== '#/') { history.back(); return true; }
    return false;
  };

  boot();
})();
