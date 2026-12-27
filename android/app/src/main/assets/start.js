// CoffeeTalk phone start screen. SPDX-License-Identifier: AGPL-3.0-or-later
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
  if (params.get('added')) notice('Saved ' + params.get('added') + '. Tap Open, then sign in with your CoffeeTalk username and password.', 'good');
  if (params.get('linking')) notice('Linking this phone to ' + params.get('linking') + '…');
  if (params.get('connecting')) notice('Connecting to ' + params.get('connecting') + '…');

  function servers() { try { return JSON.parse(app.getServers()); } catch (_) { return []; } }
  // The F-Droid edition has no watch link and gets its updates from F-Droid.
  const fdroid = (() => { try { return JSON.parse(app.deviceInfo()).edition === 'fdroid'; } catch (_) { return false; } })();
  if (fdroid) $('#link-watch').textContent = ' A Galaxy Watch signs in by itself: on CoffeeTalk on the watch, choose On this watch.';

  // Help: the ? at the top. The phone's back button closes it (MainActivity asks kaffepratBack).
  const help = $('#help');
  help.querySelectorAll('[data-edition]').forEach((e) => { e.hidden = (e.dataset.edition === 'fdroid') !== fdroid; });
  $('#help-open').addEventListener('click', () => { help.showModal(); help.querySelector('.help-list').scrollTop = 0; });
  $('#help-close').addEventListener('click', () => help.close());
  window.kaffepratBack = () => { if (!help.open) return false; help.close(); return true; };

  const KIND = (url) => (/\.ts\.net/.test(url) ? 'Tailscale' : /^https:/.test(url) ? 'Cloudflare' : /^http:\/\/(10|192\.168|172\.(1[6-9]|2\d|3[01]))\./.test(url) ? 'home Wi-Fi' : 'its address');
  let checked = {};
  window.kaffepratChecked = (i, r) => { checked[i] = r; drawServers(); };

  function drawServers() {
    const list = servers();
    const box = $('#servers');
    box.replaceChildren();
    // Linking steps stay in view until a computer is linked.
    $('#link-help').hidden = list.some((s) => s.linked);
    list.forEach((s, i) => {
      const row = el('div', 'server');
      const info = el('div', 'grow');
      const st = checked[i];
      const who = el('div', 'who');
      const dot = el('span', 'state' + (st ? (st.ok ? ' ok' : ' bad') : ''));
      who.append(dot, document.createTextNode(
        (s.linked && (st ? st.user : s.user) ? 'Signed in as ' + (st ? st.user : s.user) : s.linked ? 'Linked' : 'Signs in with a password') +
        (st ? (st.ok ? ' · reachable over ' + KIND(st.url) : ' · not reachable right now') : '')));
      info.append(el('b', '', s.name || 'My computer'), who);
      if ((s.urls || []).length > 1) info.append(el('div', 'url', s.urls.length + ' addresses: ' + s.urls.map(KIND).filter((v, j, a) => a.indexOf(v) === j).join(', ')));
      else info.append(el('div', 'url', s.url));
      const go = el('button', 'btn primary small', 'Open');
      go.addEventListener('click', () => { clearInterval(polling); notice('Connecting to ' + (s.name || 'your computer') + '…'); app.openComputer ? app.openComputer(i) : app.connect(s.url); });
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
        if (!confirm('Remove ' + (s.name || s.url) + ' from this phone? Your chats stay on the computer. To sign this phone out there too, use Account → Signed-in devices on the computer.')) return;
        app.removeServer(i);
        checked = {};
        drawServers();
      });
      row.append(info, go);
      if (!fdroid) row.append(watch);
      row.append(del);
      box.append(row);
    });
  }
  function checkAll() {
    if (!app.checkComputer) return;
    servers().forEach((_, i) => app.checkComputer(i));
  }

  // Linking with a code typed from the computer's screen.
  const codeForm = $('#code-form');
  $('#code-open').addEventListener('click', () => { codeForm.hidden = false; codeForm.url.focus(); });
  $('#code-cancel').addEventListener('click', () => { codeForm.hidden = true; });
  codeForm.addEventListener('submit', (e) => {
    e.preventDefault();
    const url = codeForm.url.value.trim(), code = codeForm.code.value.trim();
    if (!url || !code) return;
    notice('Linking this phone…');
    window.scrollTo({ top: 0, behavior: 'smooth' });
    clearInterval(polling);
    app.linkWithCode(url, code);
  });

  $('#add-form').addEventListener('submit', (e) => {
    e.preventDefault();
    const f = new FormData(e.target);
    let url = String(f.get('url') || '').trim();
    if (!/^https?:\/\//i.test(url)) url = (/\.ts\.net|^\d+\.\d+\.\d+\.\d+/.test(url) ? 'http://' : 'https://') + url;
    let host = '';
    try { host = new URL(url).host; } catch (_) { notice('That address doesn’t look right.', 'err'); return; }
    const bare = host.replace(/:\d+$/, '');
    // Whole addresses only: "10.example.com" isn't at home.
    const isPrivate = /\.ts\.net$/.test(bare) || (/^\d+(\.\d+){3}$/.test(bare) && /^(10|192\.168|172\.(1[6-9]|2\d|3[01])|100)\./.test(bare));
    if (url.startsWith('http://') && !isPrivate && !confirm('This address isn’t encrypted (http). Only use it on networks you trust. Continue?')) return;
    clearInterval(polling);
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
    $('#local-start').textContent = st.running ? 'Open on this phone' : 'Run on this phone';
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
  $('#local-stop').addEventListener('click', () => { clearInterval(polling); app.stopLocal(); setTimeout(drawLocal, 600); });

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
  $('#about').textContent = 'CoffeeTalk ' + (info.version || '') + ' · free and open source (AGPL-3.0) · made in Saint Paul.';

  // Updates: the app checks GitHub Releases and installs new versions (Android asks the first time).
  function drawUpdate() {
    let u = {};
    try { u = JSON.parse(app.updateStatus()); } catch (_) { return; }
    if (u.store) {
      $('#update-line').textContent = 'You have CoffeeTalk ' + u.current + '. ' + u.store + ' keeps it up to date.';
      for (const id of ['#update-mode', '#update-check', '#update-install']) $(id).hidden = true;
      return;
    }
    $('#update-mode').value = u.mode || 'off';
    const pct = Math.round((u.progress || 0) * 100);
    let line = 'You have CoffeeTalk ' + u.current + '.';
    if (u.state === 'checking') line = 'Checking for updates…';
    else if (u.state === 'downloading') line = 'Downloading CoffeeTalk ' + u.latest + '… ' + pct + '%';
    else if (u.state === 'installing') line = 'Installing CoffeeTalk ' + u.latest + '…';
    else if (u.available && u.state === 'ready') line = 'CoffeeTalk ' + u.latest + ' is ready to install (you have ' + u.current + ').';
    else if (u.available) line = 'CoffeeTalk ' + u.latest + ' is available (you have ' + u.current + ').';
    else if (u.latest) line = 'CoffeeTalk ' + u.current + ' is the newest version.';
    if (u.state === 'error' && u.error) line = u.error;
    $('#update-line').textContent = line;
    $('#update-install').hidden = !u.available || u.state === 'downloading' || u.state === 'installing';
    if (u.state === 'checking' || u.state === 'downloading' || u.state === 'installing') setTimeout(drawUpdate, 700);
  }
  $('#update-mode').addEventListener('change', (e) => { app.setUpdateMode(e.target.value); drawUpdate(); });
  $('#update-check').addEventListener('click', () => { app.checkUpdate(); setTimeout(drawUpdate, 300); });
  $('#update-install').addEventListener('click', () => { app.installUpdate(); setTimeout(drawUpdate, 300); });
  drawUpdate();

  // Crash and bug reports. Crash reports wait for a yes; bug reports are read before sending.
  let reportInfo = {};
  function drawReports() {
    try { reportInfo = JSON.parse(app.reportStatus()); } catch (_) { return; }
    $('#report-mode').value = reportInfo.mode || 'ask';
    const box = $('#report-pending');
    box.replaceChildren();
    (reportInfo.pending || []).forEach((r) => {
      const row = el('div', 'server');
      const info = el('div', 'grow');
      info.append(el('b', '', r.kind === 'bug' ? 'Bug report' : 'Crash report'), el('div', 'url', r.summary));
      const view = el('button', 'btn small', 'See');
      view.addEventListener('click', () => {
        const pre = row.querySelector('pre') || row.parentNode.insertBefore(el('pre'), row.nextSibling);
        pre.textContent = app.reportText(r.id);
      });
      const send = el('button', 'btn primary small', 'Send');
      send.addEventListener('click', () => { send.disabled = true; send.textContent = 'Sending…'; app.sendReport(r.id); });
      const del = el('button', 'btn small danger', '✕');
      del.setAttribute('aria-label', 'Don’t send this report');
      del.addEventListener('click', () => { app.discardReport(r.id); drawReports(); });
      row.append(info, view, send, del);
      box.append(row);
    });
    box.hidden = !(reportInfo.pending || []).length;
  }
  function emailInstead(retry, email) {
    notice('');
    const n = el('div', 'notice err');
    n.append(document.createTextNode('CoffeeTalk’s report service couldn’t be reached. '));
    const b = el('button', 'btn small', 'Send it by email instead');
    b.addEventListener('click', email);
    const again = el('button', 'btn small', 'Try again');
    again.addEventListener('click', retry);
    n.append(el('div', 'row'));
    n.lastChild.append(b, again);
    $('#notice').append(n);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }
  window.kaffepratReportSent = (id, ok) => {
    if (ok) notice('Thanks! The report was sent.', 'good');
    else emailInstead(() => app.sendReport(id), () => { app.emailReport(id); notice(''); drawReports(); });
    drawReports();
  };
  $('#report-mode').addEventListener('change', (e) => { app.setReportMode(e.target.value); drawReports(); });
  const bugForm = $('#bug-form');
  let bugId = '';
  $('#bug-open').addEventListener('click', () => { bugForm.hidden = false; $('#bug-review').hidden = true; bugForm.summary.focus(); });
  $('#bug-cancel').addEventListener('click', () => { bugForm.hidden = true; });
  bugForm.addEventListener('submit', (e) => {
    e.preventDefault();
    let r = {};
    try { r = JSON.parse(app.bugReport(bugForm.summary.value, bugForm.details.value, bugForm.contact.value, bugForm.log.checked)); } catch (_) { return; }
    bugId = r.id;
    $('#bug-text').textContent = r.text;
    bugForm.hidden = true;
    $('#bug-review').hidden = false;
  });
  $('#bug-back').addEventListener('click', () => { $('#bug-review').hidden = true; bugForm.hidden = false; });
  $('#bug-send').addEventListener('click', () => {
    const b = $('#bug-send');
    b.disabled = true; b.textContent = 'Sending…';
    app.sendBug(bugId);
  });
  window.kaffepratBugSent = (id, ok) => {
    const b = $('#bug-send');
    b.disabled = false; b.textContent = 'Send';
    if (ok) {
      $('#bug-review').hidden = true;
      bugForm.reset();
      notice('Thanks! Your bug report was sent.', 'good');
      window.scrollTo({ top: 0, behavior: 'smooth' });
    } else {
      emailInstead(() => app.sendBug(id), () => { app.emailBug(id); notice(''); });
    }
  };
  if (app.reportStatus) drawReports(); else $('#reports').hidden = true;

  // Something shared from another app waits here until a computer is opened: its page takes it from
  // there (kaffepratShared in the computer's own app.js).
  const shared = new Map();
  window.kaffepratShared = (share) => { shared.set(share.id, share.items.map((x) => x.name || x.text).filter(Boolean)[0]); drawShared(); };
  function drawShared() {
    let box = $('#shared');
    if (!box) { box = el('div'); box.id = 'shared'; $('#notice').after(box); }
    box.replaceChildren();
    if (!shared.size) return;
    const names = [...shared.values()].map((n) => (n.length > 60 ? n.slice(0, 60) + '…' : n)).join(', ');
    const n = el('div', 'notice', 'Ready to add to a chat: ' + names + '. ' + (servers().length ? 'Open a computer to add it.' : 'Link this phone to a computer to add it.'));
    const drop = el('button', 'btn small', 'Don’t add it');
    drop.addEventListener('click', () => { for (const id of shared.keys()) app.shareDone(id); shared.clear(); drawShared(); });
    n.append(el('div', 'row'));
    n.lastChild.append(drop);
    box.append(n);
  }
  app.shareReady?.();

  drawServers();
  if (!params.get('linking') && !params.get('connecting')) checkAll();
  const st = drawLocal();
  if (info.hasEngine && params.get('local') === '1') {
    $('#local-card').open = true;
    if (!st.running) app.startLocal();
    waitThenOpen();
  }
})();
