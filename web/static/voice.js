// CoffeeTalk voice: microphone, "Hey CoffeeTalk" wake word, end-of-speech detection, and speaking replies.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
window.KPVoice = (() => {
  const RATE = 16000;
  const CHUNK = 1280; // 80 ms
  const native = window.KaffepratApp && typeof window.KaffepratApp.micStart === 'function';

  // ---------------------------------------------------------------- microphone
  // One shared microphone feeds whoever is listening (the wake word, a recording, the level meter).
  const listeners = new Set();
  let ctx = null, stream = null, node = null, sink = null, micOn = false, micStarting = null;

  function emit(frame) {
    const d = db(level(frame));
    micStatus.level = Math.max(0, Math.min(1, (d + 60) / 45));
    for (const fn of listeners) { try { fn(frame); } catch (e) { console.error(e); } }
  }

  // Android sends audio from the phone's own recorder, because web pages served over plain http
  // (home Wi-Fi, Tailscale) aren't allowed to use the microphone.
  function onNativeFrame(b64) {
    const bin = atob(b64);
    const n = bin.length >> 1;
    const out = new Float32Array(n);
    for (let i = 0; i < n; i++) {
      let v = bin.charCodeAt(2 * i) | (bin.charCodeAt(2 * i + 1) << 8);
      if (v >= 32768) v -= 65536;
      out[i] = v / 32768;
    }
    emit(out);
  }

  async function micStart() {
    if (micOn) return;
    if (micStarting) return micStarting;
    micStarting = (async () => {
      if (native) {
        const ok = window.KaffepratApp.micStart();
        if (ok === false || ok === 'false') throw new Error('CoffeeTalk needs permission to use the microphone.');
        if (!micStatus.device) micStatus.device = 'Phone microphone';
        micOn = true;
        return;
      }
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        throw new Error(window.isSecureContext ? 'This browser has no microphone access.' : 'Browsers only allow the microphone on https or on this computer. Use the CoffeeTalk app, or a https address.');
      }
      stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
      if (!listeners.size) return; // everyone stopped listening while the browser was asking
      const track = stream.getAudioTracks()[0];
      micStatus.device = (track && track.label) || 'Browser microphone';
      ctx = new AudioContext();
      await ctx.audioWorklet.addModule('audio-worklet.js');
      const src = ctx.createMediaStreamSource(stream);
      node = new AudioWorkletNode(ctx, 'kp-capture');
      node.port.onmessage = (e) => emit(e.data);
      sink = ctx.createGain();
      sink.gain.value = 0;
      src.connect(node).connect(sink).connect(ctx.destination);
      if (ctx.state === 'suspended') {
        // Browsers may hold sound until the first click or key press; start then, without waiting here.
        const c = ctx;
        const wake = () => { if (c.state === 'suspended') c.resume().catch(() => {}); };
        c.resume().catch(() => {});
        ['pointerdown', 'keydown', 'touchstart'].forEach((ev) => document.addEventListener(ev, wake, { once: true, capture: true }));
      }
      micOn = true;
    })();
    try {
      await micStarting;
    } catch (e) {
      releaseMic(); // it may have been opened before something else failed
      throw e;
    } finally {
      micStarting = null;
    }
    // Stopped again while it was starting: don't leave the microphone on with nobody listening.
    if (!listeners.size) micStop();
  }

  function micStop() {
    if (!micOn && !stream) return;
    if (micStarting) return; // micStart checks again once it's done
    micOn = false;
    if (native) { window.KaffepratApp.micStop(); return; }
    releaseMic();
  }

  function releaseMic() {
    try { stream && stream.getTracks().forEach((t) => t.stop()); } catch (_) { /* ignore */ }
    try { ctx && ctx.close(); } catch (_) { /* ignore */ }
    stream = ctx = node = sink = null;
  }

  function listen(fn) {
    listeners.add(fn);
    return () => { listeners.delete(fn); if (!listeners.size) micStop(); };
  }

  const level = (f) => { let s = 0; for (let i = 0; i < f.length; i++) s += f[i] * f[i]; return Math.sqrt(s / f.length); };
  const db = (x) => 20 * Math.log10(x + 1e-9);

  // ---------------------------------------------------------------- recording until the person stops talking
  // Waits for speech, then stops after a pause. Uses a self-adjusting noise floor, so a fan or
  // traffic in the background doesn't keep it recording forever.
  // Listens for one thing said: waits for speech to start, then stops after a pause.
  // Speech starts when the level rises well above the room's noise. It has ended when the level
  // has stayed, for `pause` seconds, either close to the room's noise or far below how loud the
  // speaking was. The second rule matters when the room gets louder after you stop (a fan, the
  // TV, someone else talking further away): without it, listening would go on until maxSeconds.
  function record({ maxSeconds = 30, waitSeconds = 8, pause = 1.1, onLevel, signal } = {}) {
    return new Promise((resolve, reject) => {
      const frames = [];
      const pre = [];
      let noise = -55, started = false, silent = 0, waited = 0, total = 0, loud = 0, peak = -100, prev = -100;
      let done = false;
      const stopAll = (result, err) => { if (done) return; done = true; off(); if (err) reject(err); else resolve(result); };
      const off = listen((f) => {
        if (done) return;
        const d = db(level(f));
        onLevel && onLevel(Math.max(0, Math.min(1, (d + 60) / 45)));
        if (!started) {
          noise = d < noise ? d : noise * 0.97 + d * 0.03; // adapt quickly down, slowly up
          pre.push(f);
          if (pre.length > 5) pre.shift();
          waited += 0.08;
          // Two loud frames in a row, so a click or a bump doesn't count as speaking.
          loud = d > Math.max(noise + 10, -50) ? loud + 1 : 0;
          if (loud >= 2) { started = true; frames.push(...pre); peak = Math.min(prev, d); }
          else if (waited > waitSeconds) stopAll(null);
          prev = d;
          return;
        }
        frames.push(f);
        total += 0.08;
        // How loud the speaking is: two frames together, so one click doesn't set it.
        peak = Math.max(peak, Math.min(prev, d));
        prev = d;
        const quiet = d < Math.max(noise + 6, peak - 22, -62);
        silent = quiet ? silent + 0.08 : 0;
        if (silent >= pause || total >= maxSeconds) stopAll(toWav(frames));
      });
      if (signal) signal.addEventListener('abort', () => stopAll(started ? toWav(frames) : null));
      micStart().catch((e) => stopAll(null, e));
    });
  }

  function toWav(frames) {
    const n = frames.reduce((a, f) => a + f.length, 0);
    // Quiet microphones: bring the loudest part up to about -1 dB (at most 10 times louder), so
    // speech recognition gets clear audio to work with.
    let top = 0;
    for (const f of frames) for (let i = 0; i < f.length; i++) { const a = Math.abs(f[i]); if (a > top) top = a; }
    const gain = top > 0 ? Math.min(10, 0.9 / top) : 1;
    const buf = new ArrayBuffer(44 + n * 2);
    const v = new DataView(buf);
    const str = (o, s) => { for (let i = 0; i < s.length; i++) v.setUint8(o + i, s.charCodeAt(i)); };
    str(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); str(8, 'WAVE'); str(12, 'fmt ');
    v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true);
    v.setUint32(24, RATE, true); v.setUint32(28, RATE * 2, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true);
    str(36, 'data'); v.setUint32(40, n * 2, true);
    let o = 44;
    for (const f of frames) for (let i = 0; i < f.length; i++, o += 2) v.setInt16(o, Math.max(-1, Math.min(1, f[i] * gain)) * 32767, true);
    return new Blob([buf], { type: 'audio/wav' });
  }

  async function transcribe(wav) {
    const res = await fetch('api/voice/transcribe', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'audio/wav', 'X-Kaffeprat': '1' }, body: wav });
    const d = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(d.error || res.statusText);
    return d.text || '';
  }

  // ---------------------------------------------------------------- wake word ("Hey CoffeeTalk")
  // The openWakeWord method: a melspectrogram and Google's speech-embedding network turn each
  // 80 ms into 96 numbers; a small classifier trained for CoffeeTalk looks at the last 16 of them.
  const wake = { loaded: null, rt: null, mel: null, emb: null, model: null, raw: new Float32Array(0), melBuf: [], embBuf: [], busy: false, off: null, cool: 0, onWake: null, threshold: 0.5, run: 0 };

  function b64floats(s) {
    const bin = atob(s);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new Float32Array(bytes.buffer);
  }

  async function loadWake() {
    if (wake.loaded) return wake.loaded;
    wake.loaded = (async () => {
      // ONNX Runtime runs the models where its WebAssembly is there. The F-Droid edition's on-phone
      // server is built without that prebuilt file, so there onnx-lite.js, a small runner in plain
      // JavaScript, runs them instead (the same numbers, a little slower).
      const wasm = new URL('vendor/ort/ort-wasm-simd-threaded.wasm', location.href).href;
      const haveWasm = !!window.ort && (await fetch(wasm, { method: 'HEAD' }).then((r) => r.status !== 404, () => true));
      let rt = window.ort, opt = {};
      if (haveWasm) {
        ort.env.wasm.wasmPaths = new URL('vendor/ort/', location.href).href;
        ort.env.wasm.numThreads = 1;
        ort.env.wasm.proxy = false;
        opt = { executionProviders: ['wasm'], graphOptimizationLevel: 'all' };
      } else {
        rt = window.KPOnnxLite || await new Promise((resolve, reject) => {
          const sc = document.createElement('script');
          sc.src = 'onnx-lite.js';
          sc.onload = () => resolve(window.KPOnnxLite);
          sc.onerror = () => reject(new Error('The wake word engine is missing.'));
          document.head.append(sc);
        });
      }
      wake.rt = rt;
      const [mel, emb, js] = await Promise.all([
        rt.InferenceSession.create('wake/melspectrogram.onnx', opt),
        rt.InferenceSession.create('wake/embedding_model.onnx', opt),
        fetch('wake/hey_coffeetalk.json').then((r) => { if (!r.ok) throw new Error('The “Hey CoffeeTalk” model is missing.'); return r.json(); }),
      ]);
      wake.mel = mel; wake.emb = emb;
      wake.model = { ...js, layers: js.layers.map((l) => ({ ...l, w: b64floats(l.w), b: b64floats(l.b) })) };
    })();
    try { await wake.loaded; } catch (e) { wake.loaded = null; throw e; }
  }

  function mlp(x) {
    let h = x;
    const layers = wake.model.layers;
    for (let L = 0; L < layers.length; L++) {
      const { w, b, out } = layers[L];
      const n = h.length;
      const y = new Float32Array(out);
      y.set(b);
      for (let i = 0; i < n; i++) {
        const xi = h[i];
        if (xi === 0) continue;
        const row = i * out;
        for (let j = 0; j < out; j++) y[j] += xi * w[row + j];
      }
      if (L < layers.length - 1) for (let j = 0; j < out; j++) if (y[j] < 0) y[j] = 0;
      h = y;
    }
    return 1 / (1 + Math.exp(-h[0]));
  }

  async function wakeFrame(f) {
    // Keep the last 1760 samples (80 ms plus 30 ms of context), in 16-bit scale like the training data.
    const need = CHUNK + 480;
    const raw = new Float32Array(Math.min(need, wake.raw.length + f.length));
    const keep = raw.length - f.length;
    raw.set(wake.raw.subarray(wake.raw.length - keep), 0);
    for (let i = 0; i < f.length; i++) raw[keep + i] = f[i] * 32767;
    wake.raw = raw;
    if (raw.length < need || wake.busy) return;
    wake.busy = true;
    try {
      const m = await wake.mel.run({ input: new wake.rt.Tensor('float32', raw, [1, need]) });
      const mo = m[wake.mel.outputNames[0]];
      const frames = mo.dims[2];
      for (let t = 0; t < frames; t++) wake.melBuf.push(Array.from(mo.data.subarray(t * 32, t * 32 + 32), (v) => v / 10 + 2));
      if (wake.melBuf.length > 76) wake.melBuf.splice(0, wake.melBuf.length - 76);
      if (wake.melBuf.length < 76) return;
      const win = new Float32Array(76 * 32);
      wake.melBuf.forEach((row, i) => win.set(row, i * 32));
      const e = await wake.emb.run({ input_1: new wake.rt.Tensor('float32', win, [1, 76, 32, 1]) });
      wake.embBuf.push(Float32Array.from(e[wake.emb.outputNames[0]].data));
      if (wake.embBuf.length > 16) wake.embBuf.shift();
      if (wake.embBuf.length < 16) return;
      const x = new Float32Array(16 * 96);
      wake.embBuf.forEach((v, i) => x.set(v, i * 96));
      const score = mlp(x);
      const now = performance.now();
      // Wake only when several scores in a row are high: a real "Hey CoffeeTalk" stays high for a
      // moment, while chance look-alikes in other speech usually flicker for one step.
      wake.run = score >= wake.threshold ? wake.run + 1 : 0;
      if (wake.run >= (wake.model.patience || 1) && now > wake.cool) {
        wake.cool = now + 2500;
        wake.run = 0;
        wake.embBuf = [];
        wake.onWake && wake.onWake(score);
      }
      wakeState.lastScore = score;
    } finally {
      wake.busy = false;
    }
  }

  const wakeState = { listening: false, lastScore: 0, error: '' };

  // sensitivity 0..1: 0.5 uses the trained threshold; higher wakes more easily.
  async function startWake(onWake, sensitivity = 0.5) {
    stopWake();
    await loadWake();
    // Move the threshold in log-odds, so each step of the slider makes a similar difference
    // even though the trained threshold sits close to 1.
    const base = Math.min(0.9999, Math.max(0.0001, wake.model.threshold || 0.5));
    const logit = Math.log(base / (1 - base)) - (sensitivity - 0.5) * 8;
    wake.threshold = Math.min(0.9998, Math.max(0.05, 1 / (1 + Math.exp(-logit))));
    wake.onWake = onWake;
    wake.raw = new Float32Array(0); wake.melBuf = []; wake.embBuf = []; wake.run = 0;
    wake.off = listen((f) => { wakeFrame(f); });
    await micStart();
    wakeState.listening = true;
  }
  function stopWake() {
    if (typeof wake.off === 'function') wake.off();
    wake.off = null;
    wakeState.listening = false;
    micStatus.paused = false;
    micStatus.level = 0;
  }
  function pauseWake() {
    if (typeof wake.off === 'function') {
      wake.off();
      wake.off = 'paused';
      micStatus.paused = true;
      micStatus.level = 0;
      window.dispatchEvent(new CustomEvent('kp-mic-status', { detail: { ...micStatus } }));
    }
  }
  function resumeWake() {
    if (wake.off === 'paused') {
      wake.off = listen((f) => { wakeFrame(f); });
      micStatus.paused = false;
      micStart().catch(() => {});
      window.dispatchEvent(new CustomEvent('kp-mic-status', { detail: { ...micStatus } }));
    }
  }

  // ---------------------------------------------------------------- speaking replies
  const ttsWaiters = new Map();
  let ttsSeq = 0;
  const nativeTTS = window.KaffepratApp && typeof window.KaffepratApp.speak === 'function';

  // Turns markdown into something pleasant to hear.
  function speakable(text) {
    return (text || '')
      .replace(/```[\s\S]*?```/g, ' (code shown on screen) ')
      .replace(/`([^`]+)`/g, '$1')
      .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
      .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
      .replace(/^#+\s*/gm, '')
      .replace(/[*_~>|#]+/g, '')
      .replace(/^\s*[-•]\s+/gm, '')
      .replace(/\s+/g, ' ')
      .trim();
  }

  function voices() { return window.speechSynthesis ? speechSynthesis.getVoices() : []; }

  // Natural voices: the CoffeeTalk computer reads replies with Piper and sends the audio here.
  // Played through Web Audio, which (once a tap has allowed sound) works in the Android app's page
  // too. If the computer can't, the device's own voice takes over.
  const natural = { on: false, voice: '' };
  let audio = null, playing = null, gen = 0; // gen changes when speaking is stopped
  function audioCtx() {
    if (!audio) audio = new (window.AudioContext || window.webkitAudioContext)();
    if (audio.state === 'suspended') audio.resume().catch(() => {});
    return audio;
  }
  // Browsers allow sound only after someone has tapped the page: unlock it on the first tap.
  const unlock = () => { try { audioCtx(); } catch (_) { /* no Web Audio */ } };
  ['pointerdown', 'keydown'].forEach((t) => document.addEventListener(t, unlock, { capture: true, passive: true }));
  async function naturalAudio(say, { rate = 1 } = {}) {
    const res = await fetch('api/voice/speak', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-Kaffeprat': '1' },
      body: JSON.stringify({ text: say, voice: natural.voice, rate: Number(rate) || 1 }) });
    if (!res.ok) {
      let msg = res.statusText;
      try { msg = (await res.json()).error || msg; } catch (_) { /* not JSON */ }
      throw new Error(msg);
    }
    return audioCtx().decodeAudioData(await res.arrayBuffer());
  }
  // A page that hasn't been tapped yet may not be allowed to make sound: then the device voice
  // reads instead of waiting for nothing.
  async function soundAllowed() {
    const c = audioCtx();
    if (c.state === 'running') return true;
    await Promise.race([c.resume().catch(() => {}), new Promise((r) => setTimeout(r, 400))]);
    return c.state === 'running';
  }
  // ---------------------------------------------------------------- reply modes & headphones
  const MODES = ['normal', 'whisper', 'headphones', 'silent'];
  let cachedHeadphones = false;
  function refreshWebHeadphones() {
    if (native || !navigator.mediaDevices || !navigator.mediaDevices.enumerateDevices) return;
    navigator.mediaDevices.enumerateDevices().then((list) => {
      cachedHeadphones = list.some((d) => d.kind === 'audiooutput' && /headphone|headset|airpods|buds|earbud|bluetooth|earphone/i.test(d.label || ''));
    }).catch(() => {});
  }
  if (!native && navigator.mediaDevices) {
    refreshWebHeadphones();
    try { navigator.mediaDevices.addEventListener('devicechange', refreshWebHeadphones); } catch (_) { /* ignore */ }
  }
  function headphonesConnected() {
    if (window.KaffepratApp && typeof window.KaffepratApp.headphonesConnected === 'function') {
      try { return !!window.KaffepratApp.headphonesConnected(); } catch (_) { return false; }
    }
    return cachedHeadphones;
  }
  function replyMode() {
    const m = localStorage.getItem('kp_replyMode') || 'normal';
    return MODES.includes(m) ? m : 'normal';
  }
  function setReplyMode(m) {
    if (MODES.includes(m)) localStorage.setItem('kp_replyMode', m);
  }
  function shouldSpeak(mode = replyMode()) {
    if (mode === 'silent') return false;
    if (mode === 'headphones') return headphonesConnected();
    return true;
  }
  function volumeFor(mode = replyMode()) {
    return mode === 'whisper' ? 0.3 : 1.0;
  }

  function playAudio(buf, volume = 1.0) {
    return new Promise((resolve) => {
      const c = audioCtx();
      const src = c.createBufferSource();
      const gain = c.createGain();
      gain.gain.value = Math.max(0.05, Math.min(1, Number(volume) || 1));
      src.buffer = buf;
      src.connect(gain).connect(c.destination);
      src.onended = () => { if (playing === src) playing = null; resolve(); };
      playing = src;
      src.start();
    });
  }
  let warned = false;
  // prepare starts getting a sentence's audio now and returns a function that plays it, so the
  // next sentence is ready by the time this one ends.
  function prepare(text, opts = {}) {
    const mode = opts.replyMode || replyMode();
    if (!opts.force && !shouldSpeak(mode)) return () => Promise.resolve();
    const vol = opts.volume != null ? opts.volume : volumeFor(mode);
    const say = speakable(text);
    if (!say) return () => Promise.resolve();
    if (!natural.on || opts.natural === false) return () => deviceSpeak(say, { ...opts, volume: vol });
    const got = naturalAudio(say, opts), g = gen;
    got.catch(() => {});
    return () => got.then(async (buf) => {
      if (g !== gen) return null;
      if (!(await soundAllowed())) return deviceSpeak(say, { ...opts, volume: vol });
      return playAudio(buf, vol);
    }, (e) => {
      if (g !== gen) return null;
      if (!warned) { warned = true; console.warn('Natural voice unavailable, using the device voice:', e.message); }
      return deviceSpeak(say, { ...opts, volume: vol });
    });
  }
  function speak(text, opts = {}) { return prepare(text, opts)(); }
  function deviceSpeak(say, { rate = 1, voice = '', volume = 1 } = {}) {
    if (!say) return Promise.resolve();
    const vol = Math.max(0.05, Math.min(1, Number(volume) || 1));
    if (nativeTTS) {
      const id = String(++ttsSeq);
      return new Promise((resolve) => {
        ttsWaiters.set(id, resolve);
        if (typeof window.KaffepratApp.speakWithVolume === 'function') {
          window.KaffepratApp.speakWithVolume(say, id, rate, vol);
        } else {
          window.KaffepratApp.speak(say, id, rate);
        }
      });
    }
    if (!window.speechSynthesis) return Promise.resolve();
    return new Promise((resolve) => {
      const u = new SpeechSynthesisUtterance(say);
      u.rate = rate;
      u.volume = vol;
      const v = voices().find((x) => x.name === voice);
      if (v) u.voice = v;
      u.onend = u.onerror = () => resolve();
      speechSynthesis.speak(u);
    });
  }
  function stopSpeaking() {
    gen++;
    if (playing) { try { playing.stop(); } catch (_) { /* already stopped */ } playing = null; }
    if (nativeTTS) { window.KaffepratApp.stopSpeaking(); for (const r of ttsWaiters.values()) r(); ttsWaiters.clear(); return; }
    if (window.speechSynthesis) speechSynthesis.cancel();
  }
  // Speaks a reply sentence by sentence while it's still being written.
  function speaker(opts) {
    let buf = '', chain = Promise.resolve(), stopped = false;
    const queue = (s) => {
      if (stopped || !s.trim()) return;
      const play = prepare(s, opts);
      chain = chain.then(() => (stopped ? null : play()));
    };
    return {
      push(t) {
        buf += t;
        const re = /^([\s\S]*?[.!?…:](?=\s)|[\s\S]*?\n)/;
        let m;
        while ((m = buf.match(re)) && m[0].length > 12) { queue(m[0]); buf = buf.slice(m[0].length); }
      },
      finish() { queue(buf); buf = ''; return chain; },
      stop() { stopped = true; stopSpeaking(); },
    };
  }

  // Headphone-only voice interruption: listens for the wake phrase while TTS plays on headphones.
  // Never runs on loudspeaker because playback echo drowns out speech.
  function watchInterrupt(onInterrupt) {
    if (localStorage.getItem('kp_voiceInterrupt') !== '1' || !headphonesConnected()) return () => {};
    let active = true;
    const prevOnWake = wake.onWake;
    let off = null;
    loadWake().then(() => {
      if (!active) return;
      wake.raw = new Float32Array(0); wake.melBuf = []; wake.embBuf = []; wake.run = 0;
      wake.onWake = () => {
        if (!active) return;
        active = false;
        if (off) off();
        wake.onWake = prevOnWake;
        onInterrupt && onInterrupt();
      };
      off = listen((f) => { if (active) wakeFrame(f); });
    }).catch(() => {});
    return () => {
      active = false;
      if (off) { off(); off = null; }
      wake.onWake = prevOnWake;
    };
  }

  // Synthesized sound cues (wake chime, per-provider subtle tones, and gentle error cue).
  const CUE_TONES = {
    wake:    [660, 990],
    down:    [880, 587],
    local:   [587, 784],
    claude:  [659, 880],
    chatgpt: [523, 659],
    gemini:  [698, 1046],
    err:     [370, 277],
  };
  function cue(kind = 'wake', who = '') {
    const mode = replyMode();
    if (!shouldSpeak(mode)) return;
    const notes = CUE_TONES[who] || CUE_TONES[kind] || CUE_TONES.wake;
    const peak = mode === 'whisper' ? 0.06 : 0.16;
    try {
      const c = new AudioContext();
      notes.forEach((f, i) => {
        const o = c.createOscillator(), g = c.createGain();
        o.frequency.value = f; o.type = kind === 'err' ? 'triangle' : 'sine';
        g.gain.setValueAtTime(0.0001, c.currentTime + i * 0.11);
        g.gain.exponentialRampToValueAtTime(peak, c.currentTime + i * 0.11 + 0.02);
        g.gain.exponentialRampToValueAtTime(0.0001, c.currentTime + i * 0.11 + 0.17);
        o.connect(g).connect(c.destination);
        o.start(c.currentTime + i * 0.11); o.stop(c.currentTime + i * 0.11 + 0.19);
      });
      setTimeout(() => c.close(), 750);
    } catch (_) { /* ignore */ }
  }
  function chime(up = true) { cue(up ? 'wake' : 'down'); }

  const micStatus = { silenced: false, device: '', paused: false, background: false, level: 0 };
  function onMicStatus(info) {
    if (!info || typeof info !== 'object') return;
    Object.assign(micStatus, info);
    window.dispatchEvent(new CustomEvent('kp-mic-status', { detail: { ...micStatus } }));
  }
  function onVoiceControl(action) {
    window.dispatchEvent(new CustomEvent('kp-voice-control', { detail: { action } }));
  }
  function diagnostics() {
    return {
      device: micStatus.device || (native ? 'Phone microphone' : 'Browser microphone'),
      level: micStatus.level || 0,
      silenced: !!micStatus.silenced,
      paused: !!micStatus.paused,
      listening: !!wakeState.listening,
      background: !!micStatus.background,
      headphones: headphonesConnected(),
    };
  }

  return {
    native, micStart, micStop, listen, record, transcribe, toWav,
    startWake, stopWake, pauseWake, resumeWake, wakeState, loadWake,
    speak, stopSpeaking, speaker, speakable, voices, chime, cue,
    replyMode, setReplyMode, shouldSpeak, headphonesConnected, watchInterrupt, micStatus, diagnostics,
    setNatural: (on, voice) => { natural.on = !!on; natural.voice = voice || ''; warned = false; },
    naturalOn: () => natural.on,
    canTalk: () => native || (!!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia) && window.isSecureContext),
    canSpeak: () => natural.on || nativeTTS || !!window.speechSynthesis,
    // Called by the Android app.
    _onNativeFrame: onNativeFrame,
    _onMicStatus: onMicStatus,
    _onVoiceControl: onVoiceControl,
    _ttsDone: (id) => { const r = ttsWaiters.get(String(id)); if (r) { ttsWaiters.delete(String(id)); r(); } },
  };
})();
