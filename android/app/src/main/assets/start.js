// Kaffeprat phone start screen. SPDX-License-Identifier: AGPL-3.0-or-later
'use strict';
(() => {
  const app = window.KaffepratApp;
  const $ = (s) => document.querySelector(s);
  const params = new URLSearchParams(location.search);
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; };

  function notice(text, kind) {
    const n = $('#notice');
    n.replaceChildren();
    if (text) n.append(el('div', 'notice ' + (kind || ''), text));
  }
  if (params.get('error')) notice(params.get('error'), 'err');
  if (params.get('added')) notice('Saved ' + params.get('added') + '. Tap Connect to open it.', 'good');

  function servers() { try { return JSON.parse(app.getServers()); } catch (_) { return []; } }

  function drawServers() {
    const list = servers();
    const box = $('#servers');
    box.replaceChildren();
    if (!list.length) box.append(el('p', 'hint', 'No computers yet.'));
    list.forEach((s, i) => {
      const row = el('div', 'server');
      const info = el('div', 'grow');
      info.append(el('b', '', s.name || 'My computer'), el('div', 'url', s.url));
      const go = el('button', 'btn primary small', 'Connect');
      go.addEventListener('click', () => app.connect(s.url));
      const watch = el('button', 'btn small', '⌚');
      watch.setAttribute('aria-label', 'Set up my watch for ' + (s.name || s.url));
      watch.title = 'Set up my Galaxy Watch for this computer';
      watch.addEventListener('click', () => {
        watch.disabled = true;
        notice('Setting up your watch…');
        setTimeout(() => {
          let r = {};
          try { r = JSON.parse(app.sendToWatch(s.name || 'My computer', s.url)); } catch (_) { /* ignore */ }
          notice(r.ok ? '⌚ ' + (r.note || 'Your watch is set up.') : (r.error || 'Couldn’t set up the watch.'), r.ok ? 'good' : 'err');
          watch.disabled = false;
        }, 30);
      });
      const del = el('button', 'btn small danger', '✕');
      del.setAttribute('aria-label', 'Remove ' + (s.name || s.url));
      del.addEventListener('click', () => {
        if (!confirm('Remove ' + (s.name || s.url) + ' from this phone?')) return;
        list.splice(i, 1);
        app.saveServers(JSON.stringify(list));
        drawServers();
      });
      row.append(info, go, watch, del);
      box.append(row);
    });
  }

  $('#add-form').addEventListener('submit', (e) => {
    e.preventDefault();
    const f = new FormData(e.target);
    let url = String(f.get('url') || '').trim();
    if (!/^https?:\/\//i.test(url)) url = (/\.ts\.net|^\d+\.\d+\.\d+\.\d+/.test(url) ? 'http://' : 'https://') + url;
    let host = '';
    try { host = new URL(url).host; } catch (_) { notice('That address doesn’t look right.', 'err'); return; }
    const isPrivate = /\.ts\.net$|^(10|192\.168|172\.(1[6-9]|2\d|3[01])|100)\./.test(host.replace(/:\d+$/, ''));
    if (url.startsWith('http://') && !isPrivate && !confirm('This address isn’t encrypted (http). Only use it on networks you trust. Continue?')) return;
    app.addServer(String(f.get('name') || host), url);
    app.connect(url.replace(/\/?$/, '/'));
  });

  // --- on-phone server ---
  let polling = null;
  function drawLocal() {
    let st = {};
    try { st = JSON.parse(app.localStatus()); } catch (_) { /* ignore */ }
    const box = $('#local-status');
    box.replaceChildren();
    $('#local-stop').hidden = !st.running;
    $('#local-start').textContent = st.running ? 'Open' : 'Run on this phone';
    $('#local-log').textContent = app.localLog();
    if (st.error) box.append(el('div', 'notice err', st.error));
    if (st.running && !st.ready) {
      const s = el('div', 'status');
      const d = el('span', 'dots');
      d.append(el('i'), el('i'), el('i'));
      s.append(d, document.createTextNode('Starting up…'));
      box.append(s);
    }
    return st;
  }
  function waitThenOpen() {
    clearInterval(polling);
    polling = setInterval(() => {
      const st = drawLocal();
      if (st.ready) { clearInterval(polling); app.connect(st.url); }
      if (!st.running && st.error) clearInterval(polling);
    }, 700);
  }
  $('#local-start').addEventListener('click', () => { app.startLocal(); waitThenOpen(); });
  $('#local-stop').addEventListener('click', () => { app.stopLocal(); setTimeout(drawLocal, 600); });

  let info = {};
  try { info = JSON.parse(app.deviceInfo()); } catch (_) { /* ignore */ }
  if (info.ramGB) {
    const tip = info.ramGB >= 11 ? 'This phone has ' + info.ramGB + ' GB of memory: models up to about 8B (like Qwen 3.5 4B or Gemma 4 E4B) should run well.'
      : 'This phone has ' + info.ramGB + ' GB of memory: start with a small model like Gemma 4 E2B or SmolLM3 3B.';
    $('#local-about').textContent += ' ' + tip;
  }
  if (!info.hasEngine) {
    $('#local-start').disabled = true;
    $('#local-about').textContent = 'This test build doesn’t include the on-phone engine. Connect to your computer instead.';
  }
  $('#auto').checked = info.autoConnect !== false;
  $('#auto').addEventListener('change', (e) => app.setAutoConnect(e.target.checked));
  $('#about').textContent = 'Kaffeprat ' + (info.version || '') + ' · free and open source (AGPL-3.0) · made in Saint Paul.';

  drawServers();
  const st = drawLocal();
  if (st.running || params.get('local') === '1') {
    if (!st.running) app.startLocal();
    waitThenOpen();
  }
})();
