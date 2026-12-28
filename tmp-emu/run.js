const { execFileSync, spawn } = require('child_process'); const fs = require('fs');
fs.mkdirSync('/tmp/shots', { recursive: true });
const adb = (...a) => execFileSync('adb', a, { encoding: 'utf8', maxBuffer: 1e8 });
const sh = (c) => adb('shell', c);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const shot = (n) => fs.writeFileSync(`/tmp/shots/${n}.png`, execFileSync('adb', ['exec-out', 'screencap', '-p'], { maxBuffer: 1e8 }));
let bad = 0, srv; process.on('exit', () => srv && srv.kill('SIGKILL')); const check = (n, ok, info) => { console.log((ok ? 'PASS ' : 'FAIL ') + n, info === undefined ? '' : JSON.stringify(info)); if (!ok) bad++; };
async function js(expr) { // runs in the app's page
  const pid = sh('pidof org.coffeetalk.app || true').trim(); if (!pid) throw new Error('not running');
  adb('forward', 'tcp:9333', 'localabstract:webview_devtools_remote_' + pid);
  const list = await (await fetch('http://127.0.0.1:9333/json')).json();
  const t = list.find((x) => x.type === 'page');
  const ws = new WebSocket(t.webSocketDebuggerUrl.replace(/ws:\/\/[^/]*/, 'ws://127.0.0.1:9333'));
  await new Promise((r, j) => { ws.onopen = r; ws.onerror = () => j(new Error('ws')); });
  const p = new Promise((r) => { ws.onmessage = (m) => r(JSON.parse(m.data)); });
  ws.send(JSON.stringify({ id: 1, method: 'Runtime.evaluate', params: { expression: expr, returnByValue: true, awaitPromise: true } }));
  const r = await p; ws.close(); return r.result.result.value;
}
async function until(n, expr, s = 40) { let last; for (let i = 0; i < s; i++) { try { last = await js(expr); if (last) return last; } catch (e) { last = e.message; } await sleep(1000); } shot('timeout-' + n.replace(/\W+/g, '-')); check(n, false, last); return null; }
const C = 'org.coffeetalk.app/org.kaffeprat.app.MainActivity';
const B = 'http://127.0.0.1:11500';
let H = { 'X-Kaffeprat': '1', 'Content-Type': 'application/json' };
const call = async (method, path, body) => { const r = await fetch(B + path, { method, headers: H, body: body && JSON.stringify(body) }); const t = await r.text(); try { return JSON.parse(t); } catch (_) { return t; } };
const AT = `Number(document.querySelector('.listen-slide')?.value || 0)`;
const session = () => { const t = sh('dumpsys media_session'); const i = t.indexOf('CoffeeTalk org.coffeetalk.app'); return i < 0 ? '' : t.slice(i, i + 1500); };
const state = () => (/state=(?:PlaybackState \{state=)?(\w+)/.exec(session()) || [])[1];
const service = () => sh('dumpsys activity services org.coffeetalk.app/org.kaffeprat.app.ListenService');
const moves = async (n, ms, least) => { const a = await js(AT); await sleep(ms); const b = await js(AT); check(n, b - a >= least, { from: a, to: b, seconds: ms / 1000 }); return b; };
(async () => {
  srv = spawn('/tmp/ct-new', ['-data', '/tmp/d', '-listen', '0.0.0.0:11500', '-no-window', 'serve'], { stdio: 'ignore' }); await sleep(4000);
  await call('POST', '/api/setup', { displayName: 'Test', username: 'tester', password: 'long password 1' });
  H.Authorization = 'Bearer ' + (await call('POST', '/api/login', { username: 'tester', password: 'long password 1' })).token;
  await call('PUT', '/api/update', { autoCheck: false, autoDownload: false, autoInstall: false });
  console.log(await call('PUT', '/api/voice/speech', { download: 'en_US-kristin-medium' }));
  let sp; for (let i = 0; i < 90; i++) { sp = await call('GET', '/api/voice/speech'); if (sp.ready && !(sp.progress || {}).active) break; await sleep(2000); }
  check('the voice downloads', sp.ready, sp.progress);
  const text = 'Minutes of the garden committee\n\n' + Array.from({ length: 40 }, (_, i) => `Item ${i + 1}. The committee met on the island on Tuesday evening, and nine people came in spite of the rain. They looked at the budget, and there is enough for new hoses.`).join('\n\n');
  const doc = await call('POST', '/api/audio', { title: 'Minutes of the garden committee', text }); console.log(doc);
  let d; for (let i = 0; i < 60; i++) { d = await call('GET', '/api/audio/' + doc.id + '?words=0'); if (d.item.state !== 'waiting') break; await sleep(2000); }
  check('the sound is made', d.item.state === 'ready', d.item);
  adb('install', '-r', '-g', 'android/app/build/outputs/apk/debug/app-debug.apk');
  const code = (await call('POST', '/api/me/link')).code;
  sh(`am start -a android.intent.action.VIEW -d 'kaffeprat://connect?name=PC&url=http://10.0.2.2:11500/&code=${code}' org.coffeetalk.app`);
  await until('linked', `!!document.querySelector('#shell')`, 90); await sleep(3000);
  await js(`document.querySelectorAll('dialog').forEach((x) => x.close()); location.hash = '#/listen'; 1`);
  await until('the list', `!!document.querySelector('.listen-card')`); await sleep(1000); shot('1-list');
  await js(`document.querySelector('.listen-big').click(); 1`); await until('playing', AT + ' > 1'); console.log(await js('navigator.userAgent'));
  await sleep(1500); check('lock screen session', state() === 'PLAYING' || state() === '3', state()); console.log(session());
  const s = service(); check('foreground service', /isForeground=true/.test(s), (s.match(/isForeground.*|types=.*/g) || []).slice(0, 3));
  console.log(sh('dumpsys audio | grep -A12 "Audio Focus stack" | head -20'));
  await js(`document.querySelector('.listen-title').click(); 1`); await sleep(1500); shot('2-text');
  sh('cmd statusbar expand-notifications'); await sleep(2500); shot('3-notification'); sh('cmd statusbar collapse'); await sleep(800);
  sh('input keyevent KEYCODE_HOME'); await moves('another app open', 12000, 9);
  sh('input keyevent KEYCODE_SLEEP'); await sleep(1500); check('screen is off', /mWakefulness=(Asleep|Dozing)/.test(sh('dumpsys power | grep mWakefulness=')), sh('dumpsys power | grep mWakefulness=').trim());
  sh('dumpsys battery unplug'); console.log(sh('dumpsys deviceidle force-idle'));
  await moves('screen off, past the next part', 80000, 70);
  sh('dumpsys deviceidle unforce; dumpsys battery reset'); sh('input keyevent KEYCODE_WAKEUP'); await sleep(2500); shot('4-lock-screen');
  sh('cmd media_session dispatch pause'); await sleep(1500); let a = await js(AT); await sleep(2000); check('headphone button: pause', a === await js(AT) && /PAUSED|2/.test(state()), [a, state()]);
  sh('cmd media_session dispatch fast-forward'); await sleep(1500); check('forward 30', Math.abs(await js(AT) - a - 30) < 2, [a, await js(AT)]);
  sh('cmd media_session dispatch rewind'); await sleep(1500); check('back 15', Math.abs(await js(AT) - a - 15) < 2, await js(AT));
  sh('cmd media_session dispatch play'); await sleep(1000); await moves('headphone button: play', 4000, 3);
  try { adb('root'); await sleep(4000); adb('wait-for-device'); sh('am broadcast -a android.media.AUDIO_BECOMING_NOISY'); await sleep(2000); a = await js(AT); await sleep(2000); check('headphones pulled out: pause', a === await js(AT), a); } catch (e) { console.log('SKIP noisy', e.message.slice(0, 200)); }
  sh('wm dismiss-keyguard'); sh('am start -n ' + C); await sleep(2000);
  await js(`location.hash = '#/listen'; 1`); await until('save button', `[...document.querySelectorAll('.listen-card .btn')].some((x) => /Save as/.test(x.textContent))`);
  await js(`[...document.querySelectorAll('.listen-card .btn')].find((x) => /Save as/.test(x.textContent)).click(); 1`); await sleep(6000); const f = sh('ls -l /sdcard/Download'); check('saved in Downloads', /\.mp3/.test(f), f); shot('5-saved');
  const kept = (await call('GET', '/api/audio')).items[0].at; check('its place is on the computer', Math.abs(kept - await js(AT)) < 1.5, kept);
  await js(`document.querySelector('.listen-close').click(); 1`); await sleep(1500); check('closed: the service and buttons are gone', !/ServiceRecord/.test(service()) && !session(), service().slice(0, 300));
  // Going back to the start page while it plays stops it.
  await js(`document.querySelector('.listen-big').click(); 1`); await sleep(3000); check('plays again', /ServiceRecord/.test(service())); 
  await js(`location.href = 'https://appassets.androidplatform.net/assets/start.html'; 1`).catch(() => {}); await sleep(3000); check('leaving the page stops it', !/ServiceRecord/.test(service()));
  const crash = adb('logcat', '-d', '-b', 'crash'); check('no crash', !/FATAL EXCEPTION/.test(crash), crash.slice(0, 1500));
  console.log(bad ? bad + ' failed' : 'all passed'); process.exit(bad ? 1 : 0);
})().catch((e) => { console.error(e); try { shot('error'); } catch (_) {} process.exit(1); });
