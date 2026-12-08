// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// CoffeeTalk's report relay: a tiny Cloudflare Worker that turns crash and bug reports from the
// apps into emails to the developer. The apps only send a report after the person has said yes
// (once, or "always"). The Worker keeps nothing: it checks the report, emails it, and forgets it.

const MAX_BYTES = 200_000;
const KINDS = new Set(['crash', 'bug']);
const CORS = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Methods': 'POST, GET, OPTIONS',
  'Access-Control-Allow-Headers': 'Content-Type',
  'Access-Control-Max-Age': '86400',
};

const json = (status, body) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...CORS } });

// One line, no control characters, at most n characters.
const line = (s, n) => String(s ?? '').replace(/[\u0000-\u001f\u007f]+/g, ' ').trim().slice(0, n);
const block = (s, n) => String(s ?? '').replace(/\r\n?/g, '\n').replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, '').slice(0, n);
const isEmail = (s) => /^[^\s@<>"']{1,64}@[^\s@<>"']{1,190}\.[a-z]{2,24}$/i.test(s);

export default {
  async fetch(request, env) {
    if (request.method === 'OPTIONS') return new Response(null, { status: 204, headers: CORS });
    if (request.method === 'GET') return json(200, { ok: true, service: 'CoffeeTalk report relay' });
    if (request.method !== 'POST') return json(405, { error: 'POST a report' });

    const ip = request.headers.get('CF-Connecting-IP') || 'unknown';
    if (env.LIMITER) {
      const { success } = await env.LIMITER.limit({ key: ip });
      if (!success) return json(429, { error: 'Too many reports from here; try again in a minute.' });
    }
    if (Number(request.headers.get('Content-Length') || 0) > MAX_BYTES) return json(413, { error: 'Report too large' });
    const raw = await request.text();
    if (raw.length > MAX_BYTES) return json(413, { error: 'Report too large' });

    let r;
    try { r = JSON.parse(raw); } catch { return json(400, { error: 'Not JSON' }); }
    if (!r || r.app !== 'CoffeeTalk' || !KINDS.has(r.kind)) return json(400, { error: 'Not a CoffeeTalk report' });

    const kind = r.kind === 'crash' ? 'Crash' : 'Bug';
    const platform = line(r.platform, 40) || 'unknown';
    const version = line(r.version, 40) || '?';
    const summary = line(r.summary, 120) || '(no summary)';
    const contact = isEmail(line(r.contact, 254)) ? line(r.contact, 254) : '';
    const text = [
      `CoffeeTalk ${kind.toLowerCase()} report ${line(r.id, 40)}`,
      '',
      `Version:  ${version}`,
      `Platform: ${platform}`,
      `System:   ${line(r.os, 200)}`,
      `When:     ${line(r.time, 40)}`,
      contact ? `Reply to: ${contact}` : 'Reply to: (no address given)',
      '',
      `Summary: ${summary}`,
      '',
      '--- Details ---',
      block(r.details, 80_000) || '(none)',
      '',
      '--- Recent log ---',
      block(r.log, 60_000) || '(not included)',
      '',
      '— Sent by the CoffeeTalk report relay. The person chose to send this report.',
    ].join('\n');

    try {
      await env.EMAIL.send({
        from: { email: env.FROM_ADDRESS, name: 'CoffeeTalk reports' },
        to: env.TO_ADDRESS,
        subject: `[CoffeeTalk ${kind}] ${version} ${platform}: ${summary}`.slice(0, 180),
        text,
        ...(contact ? { replyTo: contact } : {}),
      });
    } catch (e) {
      console.error('send failed', e && e.code, e && e.message);
      return json(502, { error: 'Couldn’t send the report right now.', code: (e && e.code) || '' });
    }
    return json(200, { ok: true });
  },
};
