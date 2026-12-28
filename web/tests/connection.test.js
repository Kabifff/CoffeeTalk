// SPDX-License-Identifier: AGPL-3.0-or-later
'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const src = require('fs').readFileSync(require('path').join(__dirname,'../static/app.js'),'utf8');
const helpers = src.slice(src.indexOf('  let offlineNote'), src.indexOf('  const safe ='));
function setup() {
  const ui = {notes: 0, reloads: 0, calls: [], timers: new Map()};
  const context = {
    state: {status: {boot: 1}}, location: {reload(){ui.reloads++;}},
    h: () => ({remove(){ui.notes--;}}), tr: s => s, $: () => ({append(){ui.notes++;}}),
    setTimeout(fn, ms){ui.timers.set(ms, fn); return ms;},
    clearTimeout(ms){ui.timers.delete(ms);},
    fetch: async (url, opts) => {
      ui.calls.push(url);
      if (url !== '/api/status') throw new TypeError('network');
      return ui.status(opts);
    }
  };
  ui.api = Function(...Object.keys(context), helpers + 'return api;')(...Object.values(context));
  ui.healthy = (boot = 1) => {ui.status = () => ({ok:true,json:async()=>({boot})});};
  return ui;
}
test('a failed write is reported once without claiming an outage or replaying it', async () => {
  const u = setup();
  u.healthy();
  await assert.rejects(u.api('POST','/save'), {offline:false});
  assert.deepEqual(u.calls, ['/save','/api/status']);
  assert.equal(u.notes,0);
  assert.equal(u.timers.size,0);
});
test('concurrent failures share a probe and a single warning until recovery', async () => {
  const u = setup();
  u.status = () => ({ok:false});
  const fail = () => assert.rejects(u.api('GET','/models'), {offline:true});
  await Promise.all([fail(),fail()]);
  await fail();
  assert.equal(u.calls.filter(x=>x==='/api/status').length,1);
  assert.equal(u.notes,1);
  u.healthy();
  await u.timers.get(2000)();
  assert.equal(u.notes,0);
  assert.equal(u.reloads,0);
});
test('a hanging probe times out before retrying and detects a restart', async () => {
  const u = setup();
  u.status = ({signal}) => new Promise((_,reject)=>signal.addEventListener('abort',()=>reject(signal.reason)));
  const done = assert.rejects(u.api('GET','/models'), {offline:true});
  await new Promise(setImmediate);
  assert.equal(u.timers.has(2000),false);
  u.timers.get(5000)();
  await done;
  u.healthy(2);
  await u.timers.get(2000)();
  assert.equal(u.reloads,1);
});

test('scheduled refreshes never overlap and resume after completion', async () => {
  const code = src.slice(src.indexOf('  const every ='), src.indexOf('// ---------- start ----------'));
  let tick, finish, calls = 0;
  const every = Function('setInterval','state','offlineNote','checking',code+'; return every;')(
    fn => { tick = fn; }, { timers: [] }, null, null);
  every(10, () => { calls++; return new Promise(resolve => { finish = resolve; }); });
  await tick();
  assert.equal(calls, 1);
  finish();
  await new Promise(setImmediate);
  const last = tick();
  assert.equal(calls, 2);
  finish();
  await last;
});

test('a stalled background model poll releases its slot after abort', async () => {
  const code = src.slice(src.indexOf('  let modelPolling'), src.indexOf('  function modelsShown'));
  let expire, calls = 0, renders = 0;
  const poll = Function('state','document','refreshModels','modelsShown','setTimeout','clearTimeout',
    'offlineNote','checking',code+'; return pollModels;')(
    {models:[{loading:true}]}, {getElementById:()=>true,querySelector:()=>true},
    signal => {
      if (++calls === 1) return new Promise(resolve => signal.addEventListener('abort',resolve));
    }, () => renders++, fn => { expire = fn; }, () => {}, null, null);
  const first = poll(false);
  await poll(false);
  assert.equal(calls,1);
  expire();
  await first;
  await poll(false);
  assert.equal(calls,2);
  assert.equal(renders,1);
});
