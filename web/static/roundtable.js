// CoffeeTalk AI Roundtable, Structured Debates, and Cloud Providers & Privacy settings.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
window.KPRoundtable = (ctx) => {
  const { h, $, api, tr, icon, field, page, sectionTitle, toast, safe, state, renderMD, copyText, startChat, clientId, onCloudChanged } = ctx;

  // Keeps the latest Roundtable & Debate results in memory while switching pages.
  const mem = {
    tab: 'roundtable',
    question: '',
    selected: null, // Set of participant IDs
    answers: [],    // [{id, label, paid, text, error, pending}]
    comparison: null, // {judge, label, text}
    judge: '',
    debateTopic: '',
    debateSeats: null, // ordered array of participant IDs (2..4)
    debateRounds: 2,
    debateCap: 20000,
    debateTurns: [], // [{round, id, label, side, text, error}]
    debateSummary: null,
    debateStopped: '',
    debateUsedTokens: 0,
    busy: false,
    ctrl: null,
  };

  function fmtDollars(n) {
    const v = Number(n) || 0;
    return v < 0.1 ? '$' + v.toFixed(4) : '$' + v.toFixed(2);
  }

  // Streams JSON Server-Sent Events from POST path and calls onEvent(obj) for each frame.
  async function postSSE(path, body, onEvent, signal) {
    const res = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      signal,
      headers: { 'Content-Type': 'application/json', 'X-Kaffeprat': '1', 'X-Kaffeprat-Client': clientId },
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      const d = await res.json().catch(() => ({}));
      throw new Error((d && d.error) || res.statusText);
    }
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let i;
      while ((i = buf.indexOf('\n\n')) >= 0) {
        const chunk = buf.slice(0, i);
        buf = buf.slice(i + 2);
        for (const line of chunk.split('\n')) {
          if (!line.startsWith('data:')) continue;
          try { onEvent(JSON.parse(line.slice(5).trim())); } catch (_) { /* ignore malformed frame */ }
        }
      }
    }
  }

  function stopRun() {
    if (mem.ctrl) { mem.ctrl.abort(); mem.ctrl = null; }
    mem.busy = false;
  }

  // ---------- Roundtable & Debate page (#/roundtable) ----------
  async function show(hash) {
    if ((hash || '').includes('/debate')) mem.tab = 'debate';
    else if ((hash || '').endsWith('/roundtable')) mem.tab = 'roundtable';

    const wrap = h('div', { class: 'rt-page' });
    page('Roundtable', wrap);
    wrap.replaceChildren(h('p', { class: 'hint' }, 'Loading…'));

    let info;
    try {
      info = await api('GET', '/api/roundtable/participants');
    } catch (e) {
      wrap.replaceChildren(h('div', { class: 'callout' }, e.message));
      return;
    }

    const all = info.participants || [];
    const usable = all.filter((p) => !p.blockedByPrivate);
    if (!mem.selected) {
      const defaults = usable.filter((p) => p.kind !== 'assistant');
      mem.selected = new Set((defaults.length ? defaults : usable).map((p) => p.id));
    }
    if (!mem.debateSeats) {
      mem.debateSeats = usable.slice(0, Math.min(2, usable.length)).map((p) => p.id);
    }

    const draw = () => {
      const kids = [];

      if (info.privateMode) {
        kids.push(h('div', { class: 'callout' },
          h('b', {}, 'Private mode is on. '),
          'Cloud providers are blocked, so only your local models and assistants can join. ',
          h('a', { href: '#/settings/cloud-providers' }, 'Privacy settings')));
      }
      if (info.refusal) {
        kids.push(h('div', { class: 'callout danger-callout', role: 'alert' }, info.refusal, ' ',
          h('a', { href: '#/settings/cloud-providers' }, 'Check limits')));
      } else if (info.nearLimit) {
        kids.push(h('div', { class: 'callout', role: 'status' },
          h('b', {}, 'Close to your monthly cloud limit. '),
          h('a', { href: '#/settings/cloud-providers' }, 'Review usage & limits')));
      }

      // Accessible tab bar (Roundtable | Debate)
      const tabIds = [['roundtable', 'AI Roundtable'], ['debate', 'Structured Debate']];
      const tabButtons = tabIds.map(([id, label]) => {
        const active = mem.tab === id;
        const btn = h('button', {
          type: 'button',
          role: 'tab',
          id: 'rt-tab-' + id,
          class: 'rt-tab' + (active ? ' active' : ''),
          'aria-selected': String(active),
          'aria-controls': 'rt-panel-' + id,
          tabindex: active ? '0' : '-1',
          onclick: () => { mem.tab = id; draw(); },
        }, label);
        btn.addEventListener('keydown', (e) => {
          if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
            e.preventDefault();
            mem.tab = mem.tab === 'roundtable' ? 'debate' : 'roundtable';
            draw();
            $('#rt-tab-' + mem.tab)?.focus();
          }
        });
        return btn;
      });
      kids.push(h('div', { class: 'rt-tabs', role: 'tablist', 'aria-label': 'Multi-assistant mode' }, ...tabButtons));

      if (mem.tab === 'roundtable') {
        kids.push(renderRoundtablePanel(all, info, draw));
      } else {
        kids.push(renderDebatePanel(all, info, draw));
      }

      wrap.replaceChildren(...kids);
    };

    draw();
  }

  function renderRoundtablePanel(all, info, redraw) {
    const selectedList = all.filter((p) => mem.selected.has(p.id) && !p.blockedByPrivate);
    const paidCount = selectedList.filter((p) => p.paid).length;
    const costNote = paidCount > 0
      ? tr('This will send {0} cloud request(s) plus {1} free local request(s).', paidCount, selectedList.length - paidCount)
      : selectedList.length
        ? tr('All {0} selected run locally for free.', selectedList.length)
        : tr('Pick at least one model or cloud provider below.');

    const qIn = h('textarea', {
      class: 'input',
      id: 'rt-question',
      rows: 3,
      placeholder: tr('Ask everyone a question — for example: What are the pros and cons of heat pumps in cold climates?'),
    });
    qIn.value = mem.question;
    qIn.addEventListener('input', () => { mem.question = qIn.value; });

    const run = safe(async () => {
      const q = mem.question.trim();
      if (!q) { toast('Write a question first.', 'err'); qIn.focus(); return; }
      const ids = selectedList.map((p) => p.id);
      if (!ids.length) { toast('Pick at least one participant.', 'err'); return; }
      stopRun();
      mem.busy = true;
      mem.ctrl = new AbortController();
      mem.comparison = null;
      mem.answers = selectedList.map((p) => ({ id: p.id, label: p.label, paid: p.paid, text: '', error: '', pending: true }));
      redraw();
      try {
        await postSSE('/api/roundtable', { question: q, participants: ids }, (ev) => {
          if (ev.type === 'answer') {
            const slot = mem.answers.find((a) => a.id === ev.id);
            if (slot) { slot.text = ev.text || ''; slot.pending = false; }
            redraw();
          } else if (ev.type === 'error') {
            const slot = mem.answers.find((a) => a.id === ev.id);
            if (slot) { slot.error = ev.text || 'Failed'; slot.pending = false; }
            redraw();
          }
        }, mem.ctrl.signal);
      } catch (e) {
        if (e.name !== 'AbortError') toast(e.message, 'err');
      } finally {
        mem.answers.forEach((a) => { if (a.pending) { a.pending = false; if (!a.text && !a.error) a.error = 'Stopped'; } });
        mem.busy = false;
        mem.ctrl = null;
        onCloudChanged && onCloudChanged();
        redraw();
      }
    });

    const chips = all.map((p) => {
      const on = mem.selected.has(p.id) && !p.blockedByPrivate;
      return h('button', {
        type: 'button',
        class: 'rt-chip' + (on ? ' on' : '') + (p.blockedByPrivate ? ' blocked' : ''),
        disabled: mem.busy || p.blockedByPrivate,
        'aria-pressed': String(on),
        title: p.blockedByPrivate ? tr('Blocked while Private mode is on') : (p.sublabel || ''),
        onclick: () => {
          if (mem.selected.has(p.id)) mem.selected.delete(p.id);
          else mem.selected.add(p.id);
          redraw();
        },
      }, h('span', { class: 'dot ' + (on ? 'on' : '') }), h('span', { translate: 'no' }, p.label),
        p.paid ? h('span', { class: 'pill small' }, 'Cloud') : null);
    });

    // Finished answers grid
    const finished = mem.answers.filter((a) => !a.pending && a.text);
    let compareBox = null;
    if (finished.length >= 2 && !mem.busy) {
      const usableJudges = all.filter((p) => !p.blockedByPrivate);
      if (!usableJudges.some((p) => p.id === mem.judge)) mem.judge = (usableJudges[0] || {}).id || '';
      const judgeSel = h('select', { class: 'input', id: 'rt-judge', style: { width: 'auto' } },
        usableJudges.map((p) => h('option', { value: p.id, translate: 'no' }, p.label)));
      judgeSel.value = mem.judge;
      judgeSel.addEventListener('change', () => { mem.judge = judgeSel.value; });

      const compareBtn = h('button', {
        type: 'button',
        class: 'btn primary',
        onclick: safe(async () => {
          compareBtn.disabled = true;
          compareBtn.textContent = tr('Comparing…');
          try {
            const res = await api('POST', '/api/roundtable/compare', {
              question: mem.question,
              judge: mem.judge,
              answers: finished.map((a) => ({ name: a.label, text: a.text })),
            });
            mem.comparison = res;
            onCloudChanged && onCloudChanged();
            redraw();
          } finally {
            compareBtn.disabled = false;
          }
        }),
      }, 'Compare the answers');

      compareBox = h('div', { class: 'card rt-compare-card' },
        h('div', { class: 'row' },
          h('label', { for: 'rt-judge' }, h('b', {}, 'Compare with')),
          judgeSel,
          compareBtn),
        mem.comparison ? [
          h('div', { class: 'rt-compare-body md' }, (() => { const d = h('div'); renderMD(d, mem.comparison.text); return d; })()),
          h('p', { class: 'hint', style: { marginBottom: 0 } },
            tr('Compared by {0}. Assistants can agree and still be wrong.', mem.comparison.label)),
        ] : h('p', { class: 'hint', style: { marginBottom: 0 } },
          'Finds agreements, differences, and contradictions without mixing this into your chat memory.'));
    }

    const cards = mem.answers.map((a) => {
      const bodyEl = h('div', { class: 'md' });
      if (a.text) renderMD(bodyEl, a.text);
      return h('article', { class: 'card rt-answer' },
        h('div', { class: 'row' },
          h('b', { class: 'grow', translate: 'no' }, a.label),
          a.paid ? h('span', { class: 'pill' }, 'Cloud') : h('span', { class: 'pill' }, 'Local'),
          a.text ? h('button', { class: 'btn ghost icon small', title: tr('Copy'), 'aria-label': tr('Copy {0}', a.label), onclick: () => copyText(a.text) }, icon('copy')) : null),
        a.pending ? h('div', { class: 'status-line' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, 'Answering…')) : null,
        a.error ? h('p', { class: 'error-text' }, a.error) : null,
        a.text ? bodyEl : null);
    });

    const saveToChatBtn = finished.length && !mem.busy ? h('button', {
      type: 'button',
      class: 'btn small',
      onclick: safe(async () => {
        const summary = `Roundtable question: ${mem.question}\n\n` +
          finished.map((a) => `### ${a.label}\n${a.text}`).join('\n\n') +
          (mem.comparison ? `\n\n### Comparison (${mem.comparison.label})\n${mem.comparison.text}` : '');
        const c = await startChat(summary, [], { noSend: true });
        if (c) toast('Opened in a new chat.', 'good');
      }),
    }, icon('chat'), 'Continue in chat') : null;

    return h('section', { id: 'rt-panel-roundtable', role: 'tabpanel', 'aria-labelledby': 'rt-tab-roundtable' },
      h('div', { class: 'card' },
        h('h3', { style: { marginTop: 0 } }, 'Who should answer'),
        all.length ? h('div', { class: 'rt-chips' }, ...chips)
          : h('p', { class: 'hint' }, 'Download a local model or add a cloud API key in ', h('a', { href: '#/settings/cloud-providers' }, 'Settings → Cloud providers'), '.'),
        h('p', { class: 'hint' }, costNote),
        field('Question for everyone', qIn),
        h('div', { class: 'row end' },
          saveToChatBtn,
          mem.busy
            ? h('button', { type: 'button', class: 'btn danger', onclick: () => { stopRun(); redraw(); } }, icon('stop'), 'Stop')
            : h('button', { type: 'button', class: 'btn primary', disabled: !selectedList.length, onclick: run }, icon('send'), 'Ask everyone'))),
      compareBox,
      cards.length ? h('div', { class: 'rt-grid' }, ...cards) : null);
  }

  function renderDebatePanel(all, info, redraw) {
    const usable = all.filter((p) => !p.blockedByPrivate);
    const sides = info.debateSides || ['in favor', 'against', 'a third view', 'a skeptical view'];
    mem.debateSeats = (mem.debateSeats || []).filter((id) => usable.some((p) => p.id === id)).slice(0, 4);

    const seats = mem.debateSeats.map((id) => usable.find((p) => p.id === id)).filter(Boolean);
    const totalReqs = seats.length >= 2 ? seats.length * mem.debateRounds + 1 : 0;
    const paidReqs = seats.length >= 2
      ? seats.filter((p) => p.paid).length * mem.debateRounds + (seats[0]?.paid ? 1 : 0)
      : 0;

    const topicIn = h('input', {
      class: 'input',
      id: 'db-topic',
      value: mem.debateTopic,
      placeholder: tr('For example: Should cities ban gas leaf blowers?'),
    });
    topicIn.addEventListener('input', () => { mem.debateTopic = topicIn.value; });

    const roundsSel = h('select', { class: 'input', id: 'db-rounds' },
      [1, 2, 3].map((n) => h('option', { value: String(n) }, tr(n === 1 ? '1 round' : '{0} rounds', n))));
    roundsSel.value = String(mem.debateRounds);
    roundsSel.addEventListener('change', () => { mem.debateRounds = Number(roundsSel.value) || 2; redraw(); });

    const capSel = h('select', { class: 'input', id: 'db-cap' },
      [10000, 20000, 50000].map((n) => h('option', { value: String(n) }, tr('{0} tokens max', n.toLocaleString()))));
    capSel.value = String(mem.debateCap);
    capSel.addEventListener('change', () => { mem.debateCap = Number(capSel.value) || 20000; redraw(); });

    const seatChips = usable.map((p) => {
      const idx = mem.debateSeats.indexOf(p.id);
      const on = idx >= 0;
      return h('button', {
        type: 'button',
        class: 'rt-chip' + (on ? ' on' : ''),
        disabled: mem.busy || (!on && mem.debateSeats.length >= 4),
        'aria-pressed': String(on),
        onclick: () => {
          if (on) mem.debateSeats = mem.debateSeats.filter((x) => x !== p.id);
          else if (mem.debateSeats.length < 4) mem.debateSeats = [...mem.debateSeats, p.id];
          redraw();
        },
      },
      h('span', { class: 'dot ' + (on ? 'on' : '') }),
      h('span', { translate: 'no' }, p.label),
      on ? h('span', { class: 'pill small' }, sides[idx] || '') : null);
    });

    const runDebate = safe(async () => {
      const topic = mem.debateTopic.trim();
      if (!topic) { toast('Enter a debate topic first.', 'err'); topicIn.focus(); return; }
      if (seats.length < 2) { toast('Pick 2 to 4 participants for a debate.', 'err'); return; }
      stopRun();
      mem.busy = true;
      mem.ctrl = new AbortController();
      mem.debateTurns = [];
      mem.debateSummary = null;
      mem.debateStopped = '';
      mem.debateUsedTokens = 0;
      redraw();
      try {
        await postSSE('/api/debate', {
          topic,
          participants: seats.map((s) => s.id),
          rounds: mem.debateRounds,
          tokenCap: mem.debateCap,
        }, (ev) => {
          if (ev.type === 'turn') {
            mem.debateTurns.push(ev);
            mem.debateUsedTokens = ev.usedTokens || mem.debateUsedTokens;
            redraw();
          } else if (ev.type === 'summary') {
            mem.debateSummary = ev;
            mem.debateUsedTokens = ev.usedTokens || mem.debateUsedTokens;
            redraw();
          } else if (ev.type === 'stopped') {
            mem.debateStopped = ev.text || 'Stopped.';
            redraw();
          } else if (ev.type === 'error') {
            mem.debateTurns.push({ ...ev, error: ev.text });
            redraw();
          }
        }, mem.ctrl.signal);
      } catch (e) {
        if (e.name !== 'AbortError') toast(e.message, 'err');
      } finally {
        mem.busy = false;
        mem.ctrl = null;
        onCloudChanged && onCloudChanged();
        redraw();
      }
    });

    const budgetLine = seats.length >= 2
      ? tr('Upfront budget: {0} total requests ({1} cloud), including the final neutral summary.', totalReqs, paidReqs)
      : tr('Pick 2 to 4 participants. Each is assigned a side in the order you tap them.');

    const turnsList = mem.debateTurns.map((t) => h('article', { class: 'card rt-turn' },
      h('div', { class: 'row' },
        h('b', { translate: 'no' }, t.label),
        h('span', { class: 'pill' }, t.side || ''),
        t.round ? h('span', { class: 'hint' }, tr('Round {0}', t.round)) : null),
      t.error ? h('p', { class: 'error-text' }, t.error)
        : h('p', { style: { marginBottom: 0 } }, t.text)));

    const summaryCard = mem.debateSummary ? h('article', { class: 'card rt-compare-card' },
      h('div', { class: 'row' },
        h('b', {}, 'Neutral summary'),
        h('span', { class: 'hint', translate: 'no' }, mem.debateSummary.label)),
      h('p', {}, mem.debateSummary.text),
      h('p', { class: 'hint', style: { marginBottom: 0 } },
        tr('Tokens used in this debate: ~{0}. A debate explores arguments — verify key facts yourself.', (mem.debateUsedTokens || 0).toLocaleString()))) : null;

    return h('section', { id: 'rt-panel-debate', role: 'tabpanel', 'aria-labelledby': 'rt-tab-debate' },
      h('div', { class: 'card' },
        h('h3', { style: { marginTop: 0 } }, 'Debate seats (2 to 4)'),
        usable.length >= 2 ? h('div', { class: 'rt-chips' }, ...seatChips)
          : h('p', { class: 'hint' }, 'You need at least two ready models, assistants, or cloud providers to hold a debate.'),
        h('p', { class: 'hint' }, budgetLine),
        field('Debate topic', topicIn),
        h('div', { class: 'row', style: { gap: '1rem', alignItems: 'flex-end' } },
          h('div', { class: 'grow' }, field('Rounds', roundsSel)),
          h('div', { class: 'grow' }, field('Token cap', capSel))),
        h('div', { class: 'row end' },
          mem.busy
            ? h('button', { type: 'button', class: 'btn danger', onclick: () => { stopRun(); redraw(); } }, icon('stop'), 'Stop debate')
            : h('button', { type: 'button', class: 'btn primary', disabled: seats.length < 2, onclick: runDebate }, icon('play'), 'Start debate'))),
      mem.busy ? h('div', { class: 'status-line', style: { margin: '.7rem 0' } }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, 'Debate in progress…')) : null,
      mem.debateStopped ? h('div', { class: 'callout' }, mem.debateStopped) : null,
      ...turnsList,
      summaryCard);
  }

  // ---------- Settings → Cloud providers & privacy ----------
  async function drawCloudSettings(box) {
    const data = await api('GET', '/api/cloud');
    state.cloud = data;
    onCloudChanged && onCloudChanged();

    const savePatch = async (patch, msg) => {
      const updated = await api('PUT', '/api/cloud', patch);
      state.cloud = updated;
      onCloudChanged && onCloudChanged();
      if (msg) toast(msg, 'good');
      await drawCloudSettings(box);
    };

    // 1. Privacy & Auto-routing card
    const privOn = h('input', { type: 'checkbox', checked: !!data.privateMode });
    privOn.addEventListener('change', safe(() => savePatch({ privateMode: privOn.checked }, privOn.checked ? 'Private mode is on — cloud providers blocked.' : 'Private mode turned off.')));

    const routeSel = h('select', { class: 'input' },
      h('option', { value: '' }, 'Choose for me (prefers free local models)'),
      h('option', { value: 'local' }, 'Always local CoffeeTalk'),
      ...(data.providers || []).map((p) => h('option', { value: p.id, translate: 'no' }, p.name + (p.ready ? '' : ' (not set up)'))));
    routeSel.value = data.preferredRoute || '';
    routeSel.addEventListener('change', safe(() => savePatch({ preferredRoute: routeSel.value }, 'Saved')));

    const lenSel = h('select', { class: 'input' },
      h('option', { value: '512' }, 'Short (512 tokens)'),
      h('option', { value: '1024' }, 'Normal (1,024 tokens)'),
      h('option', { value: '4096' }, 'Long (4,096 tokens · best for thinking models)'));
    lenSel.value = String(data.replyTokens || 1024);
    lenSel.addEventListener('change', safe(() => savePatch({ replyTokens: Number(lenSel.value) }, 'Saved')));

    const privacyCard = h('div', { class: 'card' },
      h('h3', {}, 'Privacy & routing'),
      h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, privOn, 'Private mode (block all cloud providers)'),
      h('p', { class: 'hint' }, 'When Private mode is on, nothing leaves your hardware. Claude, ChatGPT, and Gemini are blocked in chats, voice mode, Roundtable, and Debates.'),
      field('Default assistant for voice routing', routeSel, 'Saying “privately”, “locally”, or “offline” at the start or end of a question always stays local.'),
      field('Cloud reply length limit', lenSel));

    // 2. Monthly usage & limits card
    const u = data.usage || { uses: {}, month: '' };
    const limReq = h('input', { class: 'input', type: 'number', min: '0', step: '1', value: String(data.limitRequests || 0) });
    const limDol = h('input', { class: 'input', type: 'number', min: '0', step: '0.5', value: String(data.limitDollars || 0) });
    const usageRows = (data.providers || []).map((p) => {
      const pu = (u.uses && u.uses[p.id]) || { requests: 0, failed: 0, input: 0, output: 0 };
      return h('div', { class: 'list-row' },
        h('b', { class: 'grow', translate: 'no' }, p.name),
        h('span', { class: 'hint' }, tr('{0} req ({1} failed) · {2} in / {3} out tokens',
          pu.requests || 0, pu.failed || 0, (pu.input || 0).toLocaleString(), (pu.output || 0).toLocaleString())));
    });
    const estLine = u.estimatedCost != null
      ? tr('Estimated cloud spend for {0}: {1}', u.month, fmtDollars(u.estimatedCost))
      : tr('Known spend for {0}: {1} (enter prices per 1M tokens below for every provider you use)', u.month, fmtDollars(u.knownCost || 0));

    const usageCard = h('div', { class: 'card' },
      h('h3', {}, 'Monthly cloud usage & limits'),
      u.refusal ? h('p', { class: 'error-text', role: 'alert' }, u.refusal)
        : u.nearLimit ? h('p', { class: 'callout' }, 'You have used at least 80% of a monthly cloud limit.') : null,
      h('p', { class: 'hint' }, estLine + ' · ' + tr('{0} cloud questions this month. Local CoffeeTalk models are always free and never counted.', u.paidRequests || 0)),
      h('div', { class: 'list', style: { marginBottom: '.8rem' } }, ...usageRows),
      h('div', { class: 'row', style: { gap: '1rem', alignItems: 'flex-end' } },
        h('div', { class: 'grow' }, field('Monthly question limit (0 = off)', limReq)),
        h('div', { class: 'grow' }, field('Monthly dollar limit in USD (0 = off)', limDol))),
      h('div', { class: 'row end' },
        h('button', { type: 'button', class: 'btn small', onclick: safe(async () => { await api('POST', '/api/cloud/usage/reset'); toast('Monthly counts reset.', 'good'); await drawCloudSettings(box); }) }, 'Reset counts'),
        h('button', { type: 'button', class: 'btn primary small', onclick: safe(() => savePatch({ limitRequests: Math.max(0, parseInt(limReq.value, 10) || 0), limitDollars: Math.max(0, parseFloat(limDol.value) || 0) }, 'Limits saved')) }, 'Save limits')));

    // 3. Per-provider cards (Claude, ChatGPT, Gemini)
    const personas = data.personas || [];
    const provCards = (data.providers || []).map((p) => {
      const keyIn = h('input', { class: 'input', type: 'password', autocomplete: 'off', placeholder: p.hasKey ? tr('Saved (encrypted) — paste a new key to replace') : tr('Paste API key') });
      const modelIn = h('input', { class: 'input', value: p.model || '', placeholder: tr('Click Test & find models, or type a model ID') });
      const foundList = h('select', { class: 'input', style: { display: 'none', marginTop: '.4rem' } });
      foundList.addEventListener('change', () => { if (foundList.value) modelIn.value = foundList.value; });

      const personaSel = h('select', { class: 'input' }, personas.map((x) => h('option', { value: x.id }, x.label)));
      personaSel.value = p.persona || 'standard';
      const customArea = h('textarea', { class: 'input', rows: 2, maxlength: 1500, placeholder: tr('Custom style instructions…'), style: { display: personaSel.value === 'custom' ? '' : 'none', marginTop: '.4rem' } });
      customArea.value = p.customPersona || '';
      personaSel.addEventListener('change', () => { customArea.style.display = personaSel.value === 'custom' ? '' : 'none'; });

      const priceIn = h('input', { class: 'input', type: 'number', min: '0', step: '0.01', value: String(p.priceIn || 0) });
      const priceOut = h('input', { class: 'input', type: 'number', min: '0', step: '0.01', value: String(p.priceOut || 0) });
      const testStatus = h('p', { class: 'hint', style: { margin: '.3rem 0' } });

      const testBtn = h('button', {
        type: 'button',
        class: 'btn small',
        onclick: safe(async () => {
          testBtn.disabled = true;
          testStatus.textContent = tr('Testing key and finding models…');
          try {
            const res = await api('POST', '/api/cloud/' + p.id + '/test', { apiKey: keyIn.value.trim() });
            const list = res.models || [];
            foundList.replaceChildren(h('option', { value: '' }, tr('Pick from {0} models…', list.length)),
              ...list.map((m) => h('option', { value: m.id, translate: 'no' }, m.name !== m.id ? m.name + ' (' + m.id + ')' : m.id)));
            foundList.style.display = list.length ? '' : 'none';
            if (!modelIn.value && list.length) modelIn.value = list[0].id;
            testStatus.textContent = tr('Key works! Found {0} chat models.', list.length);
          } catch (e) {
            testStatus.textContent = e.message;
          } finally {
            testBtn.disabled = false;
          }
        }),
      }, 'Test & find models');

      const saveBtn = h('button', {
        type: 'button',
        class: 'btn primary small',
        onclick: safe(async () => {
          const patch = {
            model: modelIn.value.trim(),
            persona: personaSel.value,
            customPersona: customArea.value,
            priceIn: Math.max(0, parseFloat(priceIn.value) || 0),
            priceOut: Math.max(0, parseFloat(priceOut.value) || 0),
          };
          if (keyIn.value.trim()) patch.apiKey = keyIn.value.trim();
          await savePatch({ providers: { [p.id]: patch } }, tr('{0} saved.', p.name));
        }),
      }, 'Save');

      const clearBtn = p.hasKey ? h('button', {
        type: 'button',
        class: 'btn ghost small',
        onclick: safe(() => savePatch({ providers: { [p.id]: { clearKey: true } } }, tr('Removed {0} key.', p.name))),
      }, 'Remove key') : null;

      return h('div', { class: 'card' },
        h('div', { class: 'row' },
          h('span', { class: 'dot ' + (p.ready ? 'on' : p.hasKey ? 'warn' : '') }),
          h('h3', { class: 'grow', style: { margin: 0 }, translate: 'no' }, p.name),
          h('span', { class: 'pill' }, p.ready ? 'Ready' : p.hasKey ? 'Pick a model' : 'Not set up')),
        h('p', { class: 'hint' }, 'Your API key is encrypted with your CoffeeTalk account key. Cloud API usage is billed directly by ' + p.name + '.'),
        field('API key', keyIn),
        field('Model', h('div', {}, modelIn, foundList)),
        testStatus,
        field('Conversational style', h('div', {}, personaSel, customArea)),
        h('div', { class: 'row', style: { gap: '1rem' } },
          h('div', { class: 'grow' }, field('Your price: USD / 1M input tokens', priceIn)),
          h('div', { class: 'grow' }, field('Your price: USD / 1M output tokens', priceOut))),
        h('div', { class: 'row end' }, clearBtn, testBtn, saveBtn));
    });

    box.replaceChildren(privacyCard, usageCard, ...provCards);
  }

  return { show, drawCloudSettings, postSSE, stopRun };
};
