// CoffeeTalk: listening to documents. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// The computer reads a PDF, a web page or a reply aloud in parts of about a minute (internal/server/
// api_audio.go). This plays the parts one after another in a bar that stays while you use the rest of
// CoffeeTalk, starts while later parts are still being made, and remembers where you got to.
// The Android app keeps it playing with the screen off (ListenService.kt).
'use strict';
window.KPListen = (() => {
  // ---------- times and places, apart from the page so they can be tested ----------
  const clock = (s) => {
    s = Math.max(0, Math.floor(s || 0));
    const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, two = (n) => String(n).padStart(2, '0');
    return (h ? h + ':' + two(m) : m) + ':' + two(s % 60);
  };
  // Where each part starts, in seconds from the beginning, with the whole length last.
  const offsets = (parts) => parts.reduce((out, p) => { out.push(out[out.length - 1] + p.seconds); return out; }, [0]);
  // The part playing at a time, and how far into it.
  function placeAt(parts, t) {
    const from = offsets(parts);
    let n = 0;
    while (n < parts.length - 1 && t >= from[n + 1]) n++;
    return { n, at: Math.max(0, t - from[n]) };
  }
  // The paragraph being read at a time, or -1.
  function pieceAt(parts, t) {
    if (!parts.length) return -1;
    const { n, at } = placeAt(parts, t);
    let i = 0;
    while (i < parts[n].starts.length - 1 && at >= parts[n].starts[i + 1]) i++;
    return parts[n].first + i;
  }
  // When a paragraph starts, or -1 while its part isn't made.
  function startOf(parts, piece) {
    const from = offsets(parts);
    for (let n = 0; n < parts.length; n++) {
      const i = piece - parts[n].first;
      if (i >= 0 && i < parts[n].starts.length) return from[n] + parts[n].starts[i];
    }
    return -1;
  }
  // The whole length: known once it's all made, and until then guessed from what is.
  function lengthOf(item) {
    if (item.state !== 'waiting' && item.parts) return { seconds: item.seconds, sure: true };
    const pace = item.seconds > 5 && item.done ? item.seconds / item.done : 1 / 15; // about 15 characters a second
    return { seconds: item.chars * pace, sure: false };
  }
  const nearEnd = (item) => item.state !== 'waiting' && item.seconds > 0 && item.at >= item.seconds - 1.5;
  const oneAddress = (text) => /^(https?:\/\/\S+|(?:[\w-]+\.)+[a-z]{2,}(?:\/\S*)?)$/i.test(text.trim());
  const pure = { clock, offsets, placeAt, pieceAt, startOf, lengthOf, nearEnd, oneAddress };
  if (typeof document === 'undefined') return pure;

  const AHEAD = 12;           // parts fetched before they're needed, so a phone can go through a tunnel
  const MAX_TEXT = 1000000;   // characters, as on the computer
  const SPEEDS = [0.75, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5];
  const SLEEP = [15, 30, 45, 60];

  // kit is what app.js shares: h, icon, tr, api, safe, toast and so on.
  return Object.assign(pure, { start(kit) {
    const { h, icon, tr, api, safe, toast, dialog, confirmDialog, promptDialog, page, sectionTitle, field, state } = kit;
    const $ = (q, el = document) => el.querySelector(q);
    const store = { get: (k) => { try { return localStorage.getItem(k); } catch (_) { return null; } }, set: (k, v) => { try { localStorage.setItem(k, v); } catch (_) { /* full or off */ } } };

    // ---------- the player ----------
    const sound = new Audio();
    sound.preload = 'auto';
    sound.preservesPitch = true;
    let now = null;    // { item, parts, pieces, n (the part in the player), blobs, want (playing), stuck, saved }
    let sleepAt = 0, sleepTimer = 0;
    const speed = () => { const v = Number(store.get('kp_listenSpeed')); return SPEEDS.includes(v) ? v : 1; };
    const base = () => offsets(now.parts)[now.n] || 0;
    const time = () => (!now ? 0 : now.pending !== null ? now.pending : now.n < 0 ? now.item.at : base() + Math.min(sound.currentTime || 0, now.parts[now.n]?.seconds || 0));
    const playing = () => !!now && now.want;

    function drop(blobs, keep) {
      for (const [n, b] of [...blobs]) if (!keep || !keep(n)) { blobs.delete(n); b.then((u) => URL.revokeObjectURL(u), () => {}); }
    }
    function part(p, n) {
      if (!p.blobs.has(n)) {
        const got = fetch('/api/audio/' + p.item.id + '/parts/' + n, { credentials: 'same-origin' }).then(async (r) => {
          if (r.ok) return URL.createObjectURL(await r.blob());
          const e = new Error((await r.json().catch(() => ({}))).error || r.statusText);
          e.status = r.status;
          throw e;
        });
        got.catch(() => { if (p.blobs.get(n) === got) p.blobs.delete(n); });
        p.blobs.set(n, got);
      }
      return p.blobs.get(n);
    }
    // Fetches the next parts one at a time, so listening goes on when the connection drops for a while.
    async function fetchAhead(p) {
      if (p.fetching) return;
      p.fetching = true;
      try {
        for (let n = p.n + 1; p === now && n <= p.n + AHEAD && n < p.parts.length; n++) await part(p, n);
      } catch (_) { /* asked for again when it's needed */ } finally { p.fetching = false; }
    }
    // Plays from a time, or only goes there.
    async function goTo(t) {
      const p = now;
      if (!p) return;
      if (!p.parts.length) { p.pending = t; p.stuck = true; changed(); return; }
      const end = offsets(p.parts).pop();
      t = Math.max(0, Math.min(t, end));
      const place = placeAt(p.parts, t);
      const turn = p.turn = (p.turn || 0) + 1;
      p.pending = t;
      if (p.n !== place.n || !sound.src) {
        sound.pause();
        changed();
        let url;
        for (let wait = 1; ; wait = Math.min(wait * 2, 15)) {
          try { url = await part(p, place.n); break; } catch (e) {
            if (p !== now || turn !== p.turn) return;
            if (e.status && e.status !== 502 && e.status !== 503) { stopWith(e.message); return; }
            p.offline = true; changed();
            await new Promise((done) => { setTimeout(done, wait * 1000); });
            if (p !== now || turn !== p.turn) return;
          }
        }
        if (p !== now || turn !== p.turn) return;
        p.offline = false;
        p.n = place.n;
        sound.src = url;
        sound.defaultPlaybackRate = sound.playbackRate = speed();
        drop(p.blobs, (n) => n >= p.n - 1 && n <= p.n + AHEAD);
      }
      sound.currentTime = place.at;
      p.pending = null;
      p.stuck = false;
      if (p.want) begin(p);
      changed();
      fetchAhead(p);
    }
    function begin(p) {
      sound.play().catch((e) => {
        if (p !== now || e.name === 'AbortError') return; // another part took its place
        if (e.name === 'NotAllowedError') { p.want = false; changed(); return; } // the browser wants a press first
        stopWith(tr('This sound couldn’t be played.'));
      });
    }
    function stopWith(message) { if (now) { now.want = false; now.pending = null; sound.pause(); changed(); toast(message, 'err'); } }
    sound.addEventListener('ended', () => {
      const p = now;
      if (!p || p.n < 0) return;
      if (p.n + 1 < p.parts.length) { goTo(offsets(p.parts)[p.n + 1]); return; }
      if (p.item.state === 'waiting') { p.stuck = true; changed(); refresh(); return; } // the next part is still being made
      p.want = false;
      p.item.at = offsets(p.parts).pop();
      changed(); save(true);
    });
    sound.addEventListener('timeupdate', () => { if (now && now.pending === null) { tick(); if (Date.now() - now.saved > 15000) save(); } });
    // A phone call or another app can stop the sound, and headphones can start it again.
    sound.addEventListener('pause', () => { if (now && now.want && now.pending === null && sound.paused && !sound.ended) { now.want = false; changed(); save(true); } });
    sound.addEventListener('play', () => { if (now && !now.want && !sound.paused) { now.want = true; changed(); } });

    function play() {
      if (!now) return;
      if (nearEnd({ ...now.item, at: time() })) { now.want = true; goTo(0); return; }
      now.want = true;
      if (now.n < 0 || now.pending !== null) goTo(time());
      else if (sound.ended) goTo(time());
      else { begin(now); changed(); }
    }
    function pause() {
      if (!now) return;
      now.want = false;
      sound.pause();
      changed();
      save(true);
    }
    const toggle = () => { if (playing()) pause(); else play(); };
    const skip = (by) => { if (now) goTo(time() + by).then(() => save()); };
    function save(last) {
      if (!now || (now.n < 0 && now.pending === null)) return;
      now.saved = Date.now();
      const at = Math.round(time() * 10) / 10;
      if (Math.abs(at - now.item.at) < 0.5 && !last) return;
      now.item.at = at;
      const it = items.find((x) => x.id === now.item.id);
      if (it) it.at = at;
      fetch('/api/audio/' + now.item.id, { method: 'PATCH', credentials: 'same-origin', keepalive: true,
        headers: { 'Content-Type': 'application/json', 'X-Kaffeprat': '1' }, body: JSON.stringify({ at }) }).catch(() => {});
    }
    window.addEventListener('pagehide', () => save(true));

    // Opens one in the player. at is where to start; without it, where they got to.
    async function open(id, { start = true, at } = {}) {
      if (now && now.item.id === id) {
        if (start) now.want = true;
        if (at !== undefined) await goTo(at); else if (start) play();
        return;
      }
      close();
      const mine = ++opening;
      const d = await api('GET', '/api/audio/' + id);
      if (mine !== opening) return;
      now = { item: d.item, parts: d.parts, pieces: d.pieces, n: -1, blobs: new Map(), want: start, pending: null, stuck: false, saved: Date.now() };
      showBar();
      await goTo(at !== undefined ? at : nearEnd(d.item) ? 0 : d.item.at);
    }
    let opening = 0;
    function close() {
      opening++;
      setSleep(0);
      if (!now) return;
      save(true);
      drop(now.blobs);
      now = null;
      sound.pause();
      sound.removeAttribute('src');
      sound.load();
      changed();
    }
    // More parts may be ready, or it may have been renamed, stopped or deleted on another device.
    let asking = false, again = false;
    async function refresh() {
      if (asking) { again = true; return; }
      asking = true;
      try {
        const p = now;
        if (!p) return;
        const d = await api('GET', '/api/audio/' + p.item.id + '?words=0');
        if (p !== now) return;
        const more = d.parts.length > p.parts.length;
        p.parts = d.parts;
        p.item = { ...d.item, at: p.item.at };
        if (p.stuck && (more || d.item.state !== 'waiting')) {
          p.stuck = false;
          if (more) await goTo(p.n < 0 ? p.pending || 0 : offsets(p.parts)[p.n + 1]);
          else { p.want = false; p.pending = null; }
        } else if (more) fetchAhead(p);
        changed();
      } catch (e) {
        if (e.status === 404) { if (now) { now.item.at = time(); close(); } }
      } finally {
        asking = false;
        if (again) { again = false; refresh(); }
      }
    }
    setInterval(() => { if (now && now.stuck) refresh(); }, 6000); // in case the news of a new part got lost

    function setSleep(minutes) {
      clearInterval(sleepTimer);
      sleepAt = minutes ? Date.now() + minutes * 60000 : 0;
      if (minutes) sleepTimer = setInterval(() => { if (Date.now() >= sleepAt) { setSleep(0); pause(); } else tick(); }, 1000);
      const pick = $('.listen-sleep');
      if (pick && !minutes) pick.value = '0';
      tick();
    }

    // ---------- the bar ----------
    let bar = null, tellPhone = '';
    const total = () => lengthOf(now.item);
    const lengthText = (item) => { const l = lengthOf(item); return l.sure ? clock(l.seconds) : '~' + clock(Math.round(l.seconds / 60) * 60 || 60); };
    function statusText() {
      if (now.offline) return tr('Can’t reach CoffeeTalk. Trying again…');
      if (now.item.state === 'failed' && !now.parts.length) return tr('Couldn’t be read aloud');
      if (now.stuck) return tr(now.parts.length ? 'Making the next part…' : 'Getting the voice ready…');
      return '';
    }
    function makeBar() {
      const btn = (name, label, fn, cls = '') => h('button', { class: 'btn ghost icon ' + cls, type: 'button', title: tr(label), 'aria-label': tr(label), onclick: fn }, icon(name));
      const jump = (label, text, by) => h('button', { class: 'btn ghost icon listen-jump', type: 'button', title: tr(label), 'aria-label': tr(label), onclick: () => skip(by) }, text);
      const slide = h('input', { type: 'range', class: 'listen-slide', min: 0, max: 100, step: 'any', value: 0, 'aria-label': tr('Place in the document') });
      slide.addEventListener('input', () => { bar.held = true; bar.at.textContent = clock(Number(slide.value)); });
      slide.addEventListener('change', () => { bar.held = false; goTo(Number(slide.value)).then(() => save()); });
      const rate = h('select', { class: 'listen-rate', 'aria-label': tr('Speed'), title: tr('Speed') }, SPEEDS.map((v) => h('option', { value: v }, String(v) + '×')));
      rate.value = String(speed());
      rate.addEventListener('change', () => { store.set('kp_listenSpeed', rate.value); sound.defaultPlaybackRate = sound.playbackRate = speed(); changed(); });
      const sleep = h('select', { class: 'listen-sleep', 'aria-label': tr('Sleep timer') }, h('option', { value: '0' }, tr('Off')), SLEEP.map((m) => h('option', { value: m }, tr('{0} min', m))));
      sleep.addEventListener('change', () => setSleep(Number(sleep.value)));
      const b = {
        play: btn('play', 'Play', toggle, 'listen-play'), title: h('a', { class: 'listen-title', translate: 'no' }), note: h('span', { class: 'listen-note', role: 'status' }),
        at: h('span', { class: 'listen-time' }), len: h('span', { class: 'listen-time' }), slide, rate, left: h('span', { class: 'listen-left' }),
      };
      b.el = h('section', { class: 'listen-bar', 'aria-label': tr('Listening') },
        h('div', { class: 'listen-top' }, b.title, b.note, btn('x', 'Close the player', close, 'listen-close')),
        h('div', { class: 'listen-line' }, b.at, slide, b.len),
        h('div', { class: 'listen-buttons' }, jump('Back 15 seconds', '−15', -15), b.play, jump('Forward 30 seconds', '+30', 30), rate,
          h('label', { class: 'listen-nap', title: tr('Sleep timer: stops the sound after a while') }, icon('moon'), b.left, sleep)));
      return b;
    }
    function showBar() {
      const shell = $('#shell');
      if (!shell || !now) return;
      if (!bar) bar = makeBar();
      shell.append(bar.el);
      shell.classList.add('listening');
      changed();
    }
    // Everything that shows whether it's playing: the bar, the open document, the list and the phone.
    function changed() {
      if (!now) {
        bar?.el.remove();
        bar = null;
        $('#shell')?.classList.remove('listening');
      } else if (bar) {
        const on = playing();
        bar.play.replaceChildren(icon(on ? 'pause' : 'play'));
        const label = tr(on ? 'Pause' : 'Play');
        bar.play.title = label;
        bar.play.setAttribute('aria-label', label);
        bar.title.textContent = now.item.title;
        bar.title.href = '#/listen/' + now.item.id;
        bar.note.textContent = statusText();
      }
      drawButtons();
      tick();
      tellSystem();
    }
    function tick() {
      if (now && bar) {
        const t = time(), len = total();
        bar.slide.max = Math.max(1, len.sure ? len.seconds : Math.max(len.seconds, now.item.seconds));
        if (!bar.held) {
          bar.slide.value = t;
          bar.at.textContent = clock(t);
          bar.slide.setAttribute('aria-valuetext', clock(t));
        }
        bar.len.textContent = lengthText(now.item);
        bar.left.textContent = sleepAt ? clock((sleepAt - Date.now()) / 1000) : '';
        // How much is made, as a paler stretch of the line.
        bar.slide.style.setProperty('--made', Math.min(100, 100 * now.item.seconds / bar.slide.max) + '%');
        bar.slide.style.setProperty('--heard', Math.min(100, 100 * Number(bar.slide.value) / bar.slide.max) + '%');
      }
      follow();
    }
    // The lock screen, headphone buttons and media keys: through the browser, or on a phone through
    // the app, whose service also keeps the sound going with the screen off.
    function tellSystem() {
      const app = window.KaffepratApp;
      if (app && app.listening) {
        const say = now ? { title: now.item.title, playing: playing(), at: Math.round(time() * 1000), length: total().sure ? Math.round(total().seconds * 1000) : -1, speed: now.stuck || now.pending !== null ? 0 : speed(),
          words: [tr('Listening to documents'), tr('Play'), tr('Pause'), tr('Back 15 seconds'), tr('Forward 30 seconds')] } : null;
        const text = JSON.stringify(say);
        if (text !== tellPhone) { tellPhone = text; try { app.listening(text); } catch (_) { /* an older app */ } }
        return;
      }
      const ms = navigator.mediaSession;
      if (!ms || typeof MediaMetadata === 'undefined') return;
      if (!now) { ms.metadata = null; ms.playbackState = 'none'; return; }
      if (ms.metadata?.title !== now.item.title) {
        ms.metadata = new MediaMetadata({ title: now.item.title, artist: 'CoffeeTalk', artwork: [{ src: new URL('icon-512.png', document.baseURI).href, sizes: '512x512', type: 'image/png' }] });
      }
      ms.playbackState = playing() ? 'playing' : 'paused';
      const l = total();
      try { ms.setPositionState(l.sure ? { duration: l.seconds, playbackRate: speed(), position: Math.min(time(), l.seconds) } : undefined); } catch (_) { /* not everywhere */ }
      for (const [name, fn] of [['play', play], ['pause', pause], ['stop', close], ['seekbackward', (e) => skip(-(e.seekOffset || 15))], ['seekforward', (e) => skip(e.seekOffset || 30)],
        ['previoustrack', () => skip(-15)], ['nexttrack', () => skip(30)], ['seekto', (e) => goTo(e.seekTime)]]) {
        try { ms.setActionHandler(name, fn); } catch (_) { /* not in this browser */ }
      }
    }
    window.coffeetalkListen = (what, arg) => {
      if (!now) return;
      if (what === 'play') play(); else if (what === 'pause') pause(); else if (what === 'back') skip(-15); else if (what === 'forward') skip(30);
      else if (what === 'seek') goTo(arg / 1000).then(() => save()); else if (what === 'close') close();
    };

    // ---------- the page ----------
    let items = [], locked = false;
    const here = () => !!(state.speech && state.speech.supported) && !state.status.mobile;
    const ready = () => !!(state.speech && state.speech.ready);
    const chosen = () => (location.hash.startsWith('#/listen/') ? decodeURIComponent(location.hash.slice(9)) : '');

    function needsVoice() {
      return h('div', { class: 'callout' }, h('p', { style: { marginTop: 0 } }, h('b', {}, 'It needs a voice first.'), ' ', 'CoffeeTalk reads in a natural voice made right on your own computer, so nothing you listen to leaves your devices.'),
        state.user.isAdmin ? h('a', { class: 'btn primary', href: '#/settings/voice', onclick: () => $('dialog[open]')?.close() }, icon('down'), 'Download a voice') : h('p', { class: 'hint', style: { marginBottom: 0 } }, 'Ask the admin to download a voice in Settings → Voice.'));
    }
    async function show() {
      await kit.loadSpeech(); // a voice may have been downloaded since
      if (!location.hash.startsWith('#/listen')) return;
      if (!here()) { location.hash = '#/'; return; }
      if (chosen()) { await showOne(chosen()); return; }
      page('Listen',
        sectionTitle('Listen to your documents', h('button', { class: 'btn primary', onclick: () => add() }, icon('plus'), 'Add something')),
        h('p', { class: 'hint' }, 'CoffeeTalk reads a PDF, an article or any text aloud. Listen here or on your phone, or save it as a sound file.'),
        h('div', { id: 'listen-box' }));
      await safe(draw)();
    }
    async function load() {
      const d = await api('GET', '/api/audio');
      items = d.items; locked = d.locked;
      if (now) { const it = items.find((x) => x.id === now.item.id); if (it) it.at = time(); }
    }
    async function draw() {
      if (!$('#listen-box')) return;
      await load();
      const box = $('#listen-box');
      if (!box) return;
      box.replaceChildren(...[ready() ? null : needsVoice(),
        locked ? h('p', { class: 'hint' }, '🔒 Locked until you sign in with your password.') : null,
        ...items.map(card),
        !items.length && !locked && ready() ? h('div', { class: 'empty' }, h('p', {}, 'Nothing here yet.'), h('button', { class: 'btn warm', onclick: () => add() }, icon('headphones'), 'Add something to listen to')) : null].filter(Boolean));
      drawButtons();
    }
    const act = (id, body) => safe(async () => { await api('PATCH', '/api/audio/' + id, body); await changedOnServer(); });
    function made(item) { // how far making it has come
      const pct = item.chars ? Math.floor(100 * item.done / item.chars) : 0;
      if (item.state === 'waiting') {
        return h('div', { class: 'listen-making' }, h('div', { class: 'hint' }, item.parts ? tr('Making the sound: {0}%. You can already listen.', pct) : tr('Getting the voice ready…')),
          h('div', { class: 'progress' }, h('i', { style: { width: Math.max(2, pct) + '%' } })));
      }
      if (item.state === 'failed') return h('p', { class: 'error-text' }, tr('This couldn’t be read aloud: {0}', tr(item.problem || 'something went wrong')));
      if (item.state === 'stopped') return h('p', { class: 'hint' }, tr('Stopped at {0}%.', pct));
      return null;
    }
    function facts(item) {
      const v = (state.speech.voices || []).find((x) => x.id === item.voice);
      const left = item.seconds - item.at;
      return [lengthText(item), nearEnd(item) ? tr('Finished') : item.at > 5 && item.state !== 'waiting' ? tr('{0} left', clock(left)) : null,
        v ? v.name : null, item.source && /^https?:/.test(item.source) ? site(item.source) : null].filter(Boolean).join(' · ');
    }
    const site = (u) => { try { return new URL(u).hostname.replace(/^www\./, ''); } catch (_) { return ''; } };
    function playButton(item, cls) {
      return h('button', { class: 'btn icon ' + cls, type: 'button', 'data-listen': item.id, 'data-title': item.title, disabled: item.state === 'failed' && !item.parts,
        onclick: safe(async () => { if (now && now.item.id === item.id) toggle(); else await open(item.id); }) }, icon('play'));
    }
    function drawButtons() {
      document.querySelectorAll('[data-listen]').forEach((b) => {
        const on = playing() && now.item.id === b.dataset.listen;
        if (b._on !== on) { b._on = on; b.replaceChildren(icon(on ? 'pause' : 'play')); }
        b.setAttribute('aria-label', tr(on ? 'Pause {0}' : 'Play {0}', b.dataset.title));
      });
    }
    function saveButton(item) {
      if (!item.parts || item.state === 'waiting') return null;
      return h('button', { class: 'btn small', onclick: () => kit.saveLink('/api/audio/' + item.id + '/file') }, icon('down'), 'Save as a sound file', h('small', {}, kit.fmtBytes(item.bytes)));
    }
    function tools(item, after) {
      return [saveButton(item),
        item.state === 'waiting' ? h('button', { class: 'btn small', onclick: act(item.id, { state: 'stopped' }) }, icon('stop'), 'Stop making it') : null,
        item.state === 'stopped' ? h('button', { class: 'btn small', onclick: act(item.id, { state: 'waiting' }) }, icon('redo'), 'Make the rest') : null,
        item.state === 'failed' ? h('button', { class: 'btn small', onclick: act(item.id, { state: 'waiting' }) }, icon('redo'), 'Try again') : null,
        h('button', { class: 'btn ghost icon small', title: tr('Rename'), 'aria-label': tr('Rename {0}', item.title), onclick: safe(async () => {
          const title = await promptDialog('Rename', item.title);
          if (title === null || !title.trim()) return;
          await api('PATCH', '/api/audio/' + item.id, { title });
          await changedOnServer();
        }) }, icon('edit')),
        h('button', { class: 'btn ghost icon small', title: tr('Delete'), 'aria-label': tr('Delete {0}', item.title), onclick: safe(async () => {
          if (!(await confirmDialog('Delete this?', 'The sound is deleted from the CoffeeTalk computer. Files you saved stay.', 'Delete', true))) return;
          if (now && now.item.id === item.id) close();
          await api('DELETE', '/api/audio/' + item.id);
          if (after) after(); else await changedOnServer();
        }) }, icon('trash'))];
    }
    function card(item) {
      return h('div', { class: 'card listen-card' }, playButton(item, 'primary listen-big'),
        h('div', { class: 'grow' }, h('h3', {}, h('a', { href: '#/listen/' + item.id, translate: 'no' }, item.title)), h('div', { class: 'hint', translate: 'no' }, facts(item)),
          item.at > 5 && item.state !== 'waiting' && !nearEnd(item) ? h('div', { class: 'progress listen-heard', role: 'img', 'aria-label': tr('{0} left', clock(item.seconds - item.at)) }, h('i', { style: { width: 100 * item.at / item.seconds + '%' } })) : null,
          made(item), h('div', { class: 'row' }, tools(item))));
    }

    // One document: its words, with the paragraph being read marked. Pressing one plays from there.
    let view = null; // { id, item, parts, els, on, moved }
    async function showOne(id) {
      page('Listen', h('p', { class: 'hint' }, tr('Opening…')));
      let d;
      try { d = now && now.item.id === id ? { item: { ...now.item, at: time() }, parts: now.parts, pieces: now.pieces } : await api('GET', '/api/audio/' + id); } catch (e) {
        if (chosen() === id) page('Listen', h('p', {}, e.message), h('a', { class: 'btn', href: '#/listen' }, icon('back'), 'All documents'));
        return;
      }
      if (chosen() !== id) return;
      const els = [], blocks = [];
      let p = null, sheet = 0;
      d.pieces.forEach((x, i) => {
        if (x.page && x.page !== sheet) { sheet = x.page; blocks.push(h('div', { class: 'listen-sheet', translate: 'yes' }, tr('page {0}', sheet))); p = null; }
        const span = h('span', { class: 'listen-piece', 'data-n': i }, x.text);
        els.push(span);
        if (p && d.pieces[i - 1].more) p.append(' ', span); else { p = h(x.heading ? 'h3' : 'p', {}, span); blocks.push(p); }
      });
      const text = h('div', { class: 'card listen-text', translate: 'no' }, blocks);
      text.addEventListener('click', safe(async (e) => {
        const span = e.target.closest('.listen-piece');
        if (!span || String(getSelection())) return; // they're selecting words
        const parts = now && now.item.id === id ? now.parts : view.parts;
        const t = startOf(parts, Number(span.dataset.n));
        if (t < 0) { toast(tr('That part isn’t made yet.')); return; }
        view.moved = 0;
        await open(id, { at: t });
      }));
      view = { id, item: d.item, parts: d.parts, els, on: -1, moved: 0 };
      page('Listen', h('div', { class: 'listen-head' }, h('a', { class: 'btn small', href: '#/listen' }, icon('back'), 'All documents')), h('div', { id: 'listen-one' }), text);
      const scroller = $('.page');
      for (const ev of ['wheel', 'touchmove']) scroller.addEventListener(ev, () => { if (view) view.moved = Date.now(); }, { passive: true });
      drawOne();
      follow(true);
    }
    function drawOne() {
      const box = $('#listen-one');
      if (!box || !view) return;
      const item = view.item;
      box.replaceChildren(h('div', { class: 'card listen-card' }, playButton(item, 'primary listen-big'),
        h('div', { class: 'grow' }, h('h2', { translate: 'no' }, item.title), h('div', { class: 'hint', translate: 'no' }, facts(item)), made(item),
          h('div', { class: 'row' }, /^https?:\/\//.test(item.source || '') ? h('a', { class: 'btn small', href: item.source, target: '_blank', rel: 'noopener noreferrer' }, icon('globe'), 'Open the page') : null,
            tools(item, () => { location.hash = '#/listen'; })))));
      const last = view.parts[view.parts.length - 1], made_ = last ? last.first + last.starts.length : 0;
      view.els.forEach((el, i) => el.classList.toggle('unmade', i >= made_));
      drawButtons();
    }
    function follow(jump) {
      if (!view) return;
      if (chosen() !== view.id) { view = null; return; }
      const mine = now && now.item.id === view.id;
      const n = mine ? pieceAt(now.parts, time()) : view.item.at > 5 && !nearEnd(view.item) ? pieceAt(view.parts, view.item.at) : -1;
      if (n === view.on && !jump) return;
      view.els[view.on]?.classList.remove('on');
      view.on = n;
      const el = view.els[n];
      if (!el) return;
      el.classList.add('on');
      if (Date.now() - view.moved < 8000) return; // they're looking around
      const box = $('.page').getBoundingClientRect(), r = el.getBoundingClientRect();
      if (r.top < box.top + 40 || r.bottom > box.bottom - 60) el.scrollIntoView({ block: 'center', behavior: jump || matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
    }

    // Something changed here or on another device.
    async function changedOnServer() {
      const jobs = [now ? refresh() : null];
      if ($('#listen-box')) jobs.push(draw());
      if (view && chosen() === view.id) {
        jobs.push(api('GET', '/api/audio/' + view.id + '?words=0').then((d) => {
          if (!view || view.id !== d.item.id) return;
          view.item = d.item; view.parts = d.parts;
          drawOne(); follow();
        }, (e) => { if (e.status === 404 && view && chosen() === view.id) location.hash = '#/listen'; }));
      }
      await Promise.all(jobs);
    }
    let due = 0;
    const onSync = () => { if (!due) due = setTimeout(() => { due = 0; changedOnServer().catch(() => {}); }, 300); };

    // ---------- adding ----------
    async function fromFile(file) {
      const ext = (file.name.split('.').pop() || '').toLowerCase();
      let title = file.name.replace(/\.\w{1,8}$/, ''), text;
      if (ext === 'pdf') {
        const r = await kit.readPDF(file);
        if (!r.text) throw new Error(tr('{0} is scanned pages, with no text to read aloud.', file.name));
        text = r.text;
        if (r.empty.length) toast(tr('Pages with no text in them are skipped: {0}', r.empty.slice(0, 12).join(', ') + (r.empty.length > 12 ? '…' : '')));
      } else if (['html', 'htm', 'xhtml'].includes(ext)) {
        const p = KPShare.readPage(KPShare.decode(await file.arrayBuffer(), file.type));
        title = p.title || title; text = p.text;
      } else {
        try { text = await kit.readDocument(file, ext); } catch (_) { throw new Error(tr('Couldn’t read {0}. Try saving it as a .txt file.', file.name)); }
      }
      if (!text.trim()) throw new Error(tr('No text found in {0}', file.name));
      return { title, text, source: file.name };
    }
    // Sends it to the computer and starts playing as soon as there's something to hear.
    async function make(what) {
      if (what.text && [...what.text].length > MAX_TEXT) {
        what = { ...what, text: [...what.text].slice(0, MAX_TEXT).join('') };
        toast(tr('That’s very long, so only the first part is read aloud.'));
      }
      const item = await api('POST', '/api/audio', what);
      await open(item.id);
      return item;
    }
    function add(message) {
      if (!ready()) { dialog(h('h2', {}, '🎧 ', tr('Listen to your documents')), needsVoice()); return; }
      const words = h('textarea', { class: 'input', rows: 5, placeholder: tr('A web address, or any text'), 'aria-label': tr('A web address, or any text') });
      const files = h('input', { type: 'file', accept: kit.DOC_TYPES, class: 'sr', 'aria-hidden': 'true', tabindex: '-1' });
      const mine = (state.speech.voices || []).filter((v) => v.installed);
      const voice = h('select', { class: 'input' }, h('option', { value: '' }, tr('One that speaks its language')), mine.map((v) => h('option', { value: v.id }, v.name + ' · ' + tr(v.accent))));
      const error = h('p', { class: 'error-text', role: 'alert' });
      if (message) error.textContent = message;
      const pick = h('button', { class: 'btn', type: 'button', onclick: () => files.click() }, icon('file'), 'Choose a file');
      const go = h('button', { class: 'btn primary', type: 'submit' }, icon('headphones'), 'Read it aloud');
      let closed = false;
      const run = async (btn, get) => {
        error.textContent = '';
        const was = [...btn.childNodes];
        pick.disabled = go.disabled = true;
        btn.replaceChildren(h('span', { class: 'spinner' }), tr('Reading…'));
        try {
          const what = await get();
          if (closed) return;
          const item = await make({ ...what, voice: voice.value });
          if (closed) return;
          d.close();
          location.hash = '#/listen/' + item.id;
        } catch (e) { error.textContent = e.message; } finally { pick.disabled = go.disabled = false; btn.replaceChildren(...was); }
      };
      const file = (f) => { if (f) run(pick, () => fromFile(f)); };
      files.addEventListener('change', () => { file(files.files[0]); files.value = ''; });
      const form = h('form', { class: 'listen-add', onsubmit: (e) => {
        e.preventDefault();
        const t = words.value.trim();
        if (!t) { error.textContent = tr('Choose a file, or paste a web address or some text.'); return; }
        run(go, async () => (oneAddress(t) ? { url: t } : { text: t }));
      } }, h('h2', {}, '🎧 ', tr('Add something to listen to')),
        h('p', {}, pick, files, ' ', h('span', { class: 'hint' }, 'PDF, Word, OpenDocument, PowerPoint, text or a saved web page')),
        field('Or paste a web address or text', words), mine.length > 1 ? field('Voice', voice) : null, error,
        h('div', { class: 'row end' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Cancel'), go));
      const d = dialog(form);
      d.addEventListener('close', () => { closed = true; });
      d.addEventListener('dragover', (e) => { if ([...(e.dataTransfer?.types || [])].includes('Files')) e.preventDefault(); });
      d.addEventListener('drop', (e) => { if (e.dataTransfer?.files.length) { e.preventDefault(); file(e.dataTransfer.files[0]); } });
    }
    // The headphones button on a document or a reply. Pressed again, it's the same sound, not a new one.
    const known = new Map();
    function button(cls, label, what) {
      if (!here()) return null;
      const b = h('button', { class: cls, type: 'button', title: tr(label), 'aria-label': tr(label), onclick: safe(async (e) => {
        e.preventDefault();
        if (!ready()) { add(); return; }
        b.disabled = true;
        try {
          const w = what(), key = w.title + '\n' + w.text;
          const page = /^(https?:\/\/\S+)\n\n/.exec(w.text); // a shared web page starts with its address
          if (page) { w.source = page[1]; w.text = w.text.slice(page[0].length); }
          const id = known.get(key);
          if (id) {
            try { await open(id); return; } catch (err) { if (err.status !== 404) throw err; }
          }
          known.set(key, (await make(w)).id);
        } finally { b.disabled = false; }
      }) }, icon('headphones'));
      return b;
    }
    return { show, button, onSync, pause, close, attach: showBar, here, playing };
  } });
})();
if (typeof module !== 'undefined') module.exports = window.KPListen;
