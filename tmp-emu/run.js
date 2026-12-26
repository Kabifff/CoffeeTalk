const { execFileSync, spawn } = require('child_process'); const fs = require('fs');
fs.mkdirSync('/tmp/shots', { recursive: true });
const adb = (...a) => execFileSync('adb', a, { encoding: 'utf8', maxBuffer: 1e8 });
const sh = (c) => adb('shell', c);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const shot = (n) => fs.writeFileSync(`/tmp/shots/${n}.png`, execFileSync('adb', ['exec-out', 'screencap', '-p'], { maxBuffer: 1e8 }));
let bad = 0; const check = (n, ok, info) => { console.log((ok ? 'PASS ' : 'FAIL ') + n, info === undefined ? '' : JSON.stringify(info)); if (!ok) bad++; };
async function js(expr) { // runs in the app's page
  const pid = sh('pidof org.kaffeprat.app || true').trim(); if (!pid) throw new Error('not running');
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
const BOX = `(() => { const c = document.querySelector('.composer-wrap'); if (!c) return null; return { hash: location.hash, box: c.querySelector('textarea').value, docs: [...c.querySelectorAll('.doc-chip')].map((e) => e.title), pics: [...c.querySelectorAll('.thumb img')].map((i) => i.naturalWidth + 'x' + i.naturalHeight), toasts: [...document.querySelectorAll('.toast')].map((t) => t.textContent) }; })()`;
const CLEAR = `(() => { let b; while ((b = document.querySelector('.attach-row button'))) b.click(); document.querySelector('.composer textarea').value = ''; return true; })()`;
const C = 'org.kaffeprat.app/.MainActivity';
const q = (s) => "'" + s + "'";
const text = (t, x = '') => sh(`am start ${x} -a android.intent.action.SEND -t text/plain --es android.intent.extra.TEXT ${q(t)} -n ${C}`);
const file = (u, t) => sh(`am start --grant-read-uri-permission -a android.intent.action.SEND -d ${u} -t ${t} --eu android.intent.extra.STREAM ${u} -n ${C}`);
async function server(bin, port) {
  const p = spawn(bin, ['-data', '/tmp/d' + port, '-listen', '0.0.0.0:' + port, 'serve'], { stdio: 'ignore' }); await sleep(4000);
  const H = { 'X-Kaffeprat': '1', 'Content-Type': 'application/json' }, B = 'http://127.0.0.1:' + port;
  let r = await fetch(B + '/api/setup', { method: 'POST', headers: H, body: JSON.stringify({ displayName: 'Test', username: 'tester', password: 'long password 1' }) });
  r = await (await fetch(B + '/api/login', { method: 'POST', headers: H, body: JSON.stringify({ username: 'tester', password: 'long password 1' }) })).json();
  const code = (await (await fetch(B + '/api/me/link', { method: 'POST', headers: { ...H, Authorization: 'Bearer ' + r.token } })).json()).code;
  return { p, link: () => sh(`am start -a android.intent.action.VIEW -d 'kaffeprat://connect?name=PC${port}&url=http://10.0.2.2:${port}/&code=${code}' org.kaffeprat.app`) };
}
const idOf = (kind, name) => /_id=(\d+)/.exec(sh(`content query --uri content://media/external/${kind} --projection _id:_display_name | grep ${name}`))[1];
(async () => {
  spawn('python3', ['-m', 'http.server', '8099', '-d', 'tmp-emu/www'], { stdio: 'ignore' });
  const now = await server('/tmp/ct-new', 11500), old = await server('/tmp/ct-old', 11501);
  adb('install', '-r', '-g', 'android/app/build/outputs/apk/debug/app-debug.apk');
  adb('push', 'tmp-emu/photo.jpg', 'tmp-emu/manual.pdf', '/sdcard/Download/');
  sh('content call --method scan_volume --uri content://media --arg external_primary'); await sleep(2000);
  for (const t of ['text/plain', 'image/jpeg', 'application/pdf', 'image/heic']) check('in the Share menu for ' + t, sh(`cmd package query-activities --brief -a android.intent.action.SEND -t ${t}`).includes('org.kaffeprat.app'));
  check('not for video', !sh('cmd package query-activities --brief -a android.intent.action.SEND -t video/mp4').includes('org.kaffeprat.app'));

  text('Before linking'); await until('start screen notice', `document.querySelector('#shared')?.innerText.includes('Before linking') && document.querySelector('#shared').innerText`).then((r) => r && check('start screen notice', true, r)); shot('1-start');
  now.link(); let r = await until('linked, and what was waiting is added', `(${BOX})?.box === 'Before linking' && ${BOX}`, 60); if (r) check('linked, and what was waiting is added', true, r);
  await js(CLEAR); await js(`location.hash = '#/settings'; 1`); await sleep(1500);
  text('http://10.0.2.2:8099/article.html'); r = await until('page', `(${BOX})?.docs.length && ${BOX}`); if (r) check('page', r.docs[0] === 'Best pour-over ratios (web page)' && r.hash === '#/' && !r.box, r); await sleep(1500); shot('2-page');
  file('content://media/external/images/media/' + idOf('images/media', 'photo.jpg'), 'image/jpeg'); r = await until('photo', `(${BOX})?.pics.length && ${BOX}`); if (r) check('photo joins the page', r.pics[0] === '1536x1152' && r.docs.length === 1, r);
  console.log(await js('navigator.userAgent')); await js(`window.addEventListener('unhandledrejection', (e) => { window.oops = String(e.reason); }); import('/vendor/pdfjs/pdf.min.mjs').then(() => { window.pdfok = 1; }, (e) => { window.oops = e.message; }); const f0 = KPShare.file; KPShare.file = async (i) => { const f = await f0(i); window.got = [f.name, f.type, f.size, (await f.text()).slice(0, 5)]; return f; }; 1`);
  file('content://media/external/file/' + idOf('file', 'manual.pdf'), 'application/pdf'); r = await until('pdf', `(${BOX})?.docs.length > 1 && ${BOX}`, 5); console.log(await js('[window.got, window.pdfok, typeof Map.prototype.getOrInsertComputed, window.oops, [...document.querySelectorAll(".toast")].map((t) => t.textContent)]')); if (r) check('pdf', r.docs[1] === 'manual.pdf', r); shot('3-all');
  await js(CLEAR); text('http://10.0.2.2:8099/missing'); r = await until('unreadable page', `(${BOX})?.box && ${BOX}`); if (r) check('unreadable page', r.box.endsWith('/missing') && r.toasts.length === 1, r); shot('4-missing');
  check('copies are deleted', sh('run-as org.kaffeprat.app ls cache/shared').trim() === '');
  sh('am force-stop org.kaffeprat.app'); text('Try this: http://10.0.2.2:8099/article.html'); r = await until('app was closed', `(${BOX})?.docs.length && ${BOX}`, 60); if (r) check('app was closed', r.box.startsWith('Try this: http') && r.docs.length === 1, r); shot('5-cold');
  await js(CLEAR); text('Old one', '-f 0x10100000'); await sleep(4000); r = await js(BOX); check('recents does not share again', !r.box, r);
  sh('input keyevent KEYCODE_BACK'); await until('start page', `!!window.KaffepratApp && location.host === 'appassets.androidplatform.net'`); await js('KaffepratApp.setAutoConnect(false); 1'); await sleep(2000);
  sh('am force-stop org.kaffeprat.app'); text('Pick a computer first'); await until('waits on the start screen', `!!document.querySelector('#shared .btn')`); await sleep(3000); shot('6-pick');
  await js(`document.querySelector('#servers .btn.primary').click(); 1`); r = await until('added after picking', `(${BOX})?.box && ${BOX}`); if (r) check('added after picking', r.box === 'Pick a computer first', r);
  old.link(); await until('older computer open', `location.port === '11501' && !!document.querySelector('#shell')`, 60); await sleep(7000); text('Older, already open'); for (let i = 0; i < 3; i++) { await sleep(1200); shot('7-open-' + i); } sh('input keyevent KEYCODE_BACK'); await sleep(1500); if (await js(`location.port === '11501'`)) sh('input keyevent KEYCODE_BACK'); await until('start page 2', `location.host === 'appassets.androidplatform.net'`);
  text('For the older one'); await until('waiting 2', `!!document.querySelector('#shared .btn')`); await js(`[...document.querySelectorAll('#servers .btn.primary')][1].click(); 1`); await until('older computer open 2', `location.port === '11501' && !!document.querySelector('#shell')`); for (let i = 0; i < 4; i++) { shot('7-older-' + i); await sleep(1200); } check('older computer: nothing added', !(await js(BOX)).box);
  check('no crash', !/FATAL EXCEPTION/.test(adb('logcat', '-d', '-b', 'crash')) , adb('logcat', '-d', '-b', 'crash').slice(0, 1500));
  console.log(bad ? bad + ' failed' : 'all passed'); process.exit(bad ? 1 : 0);
})().catch((e) => { console.error(e); try { shot('error'); } catch (_) {} process.exit(1); });
