// CoffeeTalk AI Roundtable, Structured Debates, and Cloud Providers & Privacy settings.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
window.KPRoundtable = (ctx) => {
  const { h, $, api, tr, icon, field, page, toast, safe, state, renderMD, copyText, startChat, clientId, onCloudChanged } = ctx;

  function loadJSONSet(key) {
    try {
      const raw = JSON.parse(localStorage.getItem(key) || '[]');
      return new Set(Array.isArray(raw) ? raw.filter((x) => typeof x === 'string') : []);
    } catch (_) {
      return new Set();
    }
  }
  function saveJSONSet(key, set) {
    try { localStorage.setItem(key, JSON.stringify([...set])); } catch (_) { /* ignore */ }
  }
  function loadNum(key, fallback, allowed) {
    const v = Number(localStorage.getItem(key));
    return allowed.includes(v) ? v : fallback;
  }

  // Persisted participant choices: newly added models/providers join Roundtable automatically unless turned off.
  const absentSeats = loadJSONSet('kp_rt_absent');
  const addedAssistants = loadJSONSet('kp_rt_added');

  // Keeps the latest Roundtable & Debate results in memory while switching pages.
  const mem = {
    tab: 'roundtable',
    question: '',
    askedQuestion: '',
    answers: [],       // [{id, label, paid, text, error, pending}]
    comparison: null,  // {judge, label, text, pending, error}
    debateTopic: '',
    activeTopic: '',
    debateSeats: null, // ordered array of participant IDs (2..4)
    debateRounds: loadNum('kp_debate_rounds', 2, [1, 2, 3]),
    debateCap: loadNum('kp_debate_cap', 20000, [10000, 20000, 50000]),
    debateTurns: [],   // [{round, id, label, side, text, error}]
    debateNext: null,  // {round, label, side}
    debateSummary: null,
    debateStopped: '',
    debateUsedTokens: 0,
    busy: false,
    ctrl: null,
  };

  function isSelected(p) {
    if (p.blockedByPrivate) return false;
    if (p.kind === 'assistant') return addedAssistants.has(p.id);
    return !absentSeats.has(p.id);
  }
  function toggleSeat(p) {
    if (p.kind === 'assistant') {
      if (addedAssistants.has(p.id)) addedAssistants.delete(p.id);
      else addedAssistants.add(p.id);
      saveJSONSet('kp_rt_added', addedAssistants);
    } else {
      if (absentSeats.has(p.id)) absentSeats.delete(p.id);
      else absentSeats.add(p.id);
      saveJSONSet('kp_rt_absent', absentSeats);
    }
  }

  function fmtDollars(n) {
    const v = Number(n) || 0;
    return v < 0.1 ? '$' + v.toFixed(4) : '$' + v.toFixed(2);
  }

  // Explicit user-triggered paste helper (only reads clipboard on tap).
  function pasteButton(onPaste) {
    if (!navigator.clipboard || typeof navigator.clipboard.readText !== 'function') return null;
    return h('button', {
      type: 'button',
      class: 'btn small ghost',
      onclick: safe(async () => {
        const clip = (await navigator.clipboard.readText()).trim();
        if (!clip) { toast('Clipboard is empty.', 'err'); return; }
        onPaste(clip);
      }),
    }, 'Paste');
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
    mem.debateNext = null;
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
    const selectedList = all.filter((p) => isSelected(p));
    const paidCount = selectedList.filter((p) => p.paid).length;
    const costNote = paidCount > 0
      ? tr('This sends {0} billed cloud {1} plus {2} free local {3}.',
        paidCount, paidCount === 1 ? 'question' : 'questions',
        selectedList.length - paidCount, selectedList.length - paidCount === 1 ? 'question' : 'questions')
      : selectedList.length
        ? tr('All {0} selected run locally for free.', selectedList.length)
        : tr('Pick at least one model or cloud provider below.');

    const qIn = h('textarea', {
      class: 'input',
      id: 'rt-question',
      rows: 3,
      maxlength: '4000',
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
      mem.askedQuestion = q;
      mem.question = '';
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
      const on = isSelected(p);
      return h('button', {
        type: 'button',
        class: 'rt-chip' + (on ? ' on' : '') + (p.blockedByPrivate ? ' blocked' : ''),
        disabled: mem.busy || p.blockedByPrivate,
        'aria-pressed': String(on),
        title: p.blockedByPrivate ? tr('Blocked while Private mode is on') : (p.sublabel || ''),
        onclick: () => { toggleSeat(p); redraw(); },
      }, h('span', { class: 'dot ' + (on ? 'on' : '') }), h('span', { translate: 'no' }, p.label),
        p.paid ? h('span', { class: 'pill small' }, 'Cloud') : null);
    });

    const finished = mem.answers.filter((a) => !a.pending && a.text);

    // One-click comparison card (matches AstraVoice RoundtableScreen.kt)
    let compareBox = null;
    if (finished.length >= 2 && !mem.busy) {
      const runCompare = (judge) => safe(async () => {
        mem.comparison = { judge: judge.id, label: judge.label, text: '', error: '', pending: true };
        redraw();
        try {
          const res = await api('POST', '/api/roundtable/compare', {
            question: mem.askedQuestion || mem.question,
            judge: judge.id,
            answers: finished.map((a) => ({ name: a.label, text: a.text })),
          });
          mem.comparison = { judge: res.judge, label: res.label, text: res.text, error: '', pending: false };
          onCloudChanged && onCloudChanged();
          redraw();
        } catch (e) {
          mem.comparison = { judge: judge.id, label: judge.label, text: '', error: e.message, pending: false };
          redraw();
        }
      });

      const judgeButtons = finished.map((a) => h('button', {
        type: 'button',
        class: 'btn small' + (mem.comparison?.judge === a.id && mem.comparison?.text ? ' primary' : ''),
        disabled: !!mem.comparison?.pending,
        onclick: runCompare(a),
      }, tr('Ask {0}', a.label)));

      compareBox = h('div', { class: 'card rt-compare-card' },
        h('h3', { style: { marginTop: 0 } }, 'Comparison'),
        h('p', { class: 'hint', style: { marginTop: 0 } },
          'One assistant can read all the answers and point out differences and contradictions. The others’ answers are sent to it.'),
        h('div', { class: 'row', style: { gap: '.45rem' } }, ...judgeButtons),
        mem.comparison?.pending ? h('div', { style: { marginTop: '.7rem' } },
          h('progress', { class: 'rt-progress', 'aria-label': tr('Comparing with {0}', mem.comparison.label) }),
          h('p', { class: 'hint', role: 'status', style: { marginBottom: 0 } }, tr('Asking {0} to compare…', mem.comparison.label))) : null,
        mem.comparison?.error ? h('p', { class: 'error-text', role: 'alert', style: { marginTop: '.7rem', marginBottom: 0 } }, mem.comparison.error) : null,
        mem.comparison?.text ? [
          h('div', { class: 'rt-compare-body md' }, (() => { const d = h('div'); renderMD(d, mem.comparison.text); return d; })()),
          h('p', { class: 'hint', style: { marginBottom: 0 } },
            tr('Compared by {0}. Assistants can agree and still be wrong.', mem.comparison.label)),
        ] : null);
    }

    const askedCard = mem.askedQuestion && mem.answers.length ? h('div', { class: 'card rt-asked' },
      h('b', {}, 'You asked'),
      h('p', { style: { margin: '.35rem 0 0' } }, mem.askedQuestion)) : null;

    const cards = mem.answers.map((a) => {
      const bodyEl = h('div', { class: 'md' });
      if (a.text) renderMD(bodyEl, a.text);
      return h('article', { class: 'card rt-answer' },
        h('div', { class: 'row' },
          h('b', { class: 'grow', translate: 'no' }, a.label),
          a.paid ? h('span', { class: 'pill' }, 'Cloud') : h('span', { class: 'pill' }, 'Local'),
          a.text ? h('button', { class: 'btn ghost icon small', title: tr('Copy'), 'aria-label': tr('Copy {0}', a.label), onclick: () => copyText(a.text) }, icon('copy')) : null),
        a.pending ? h('div', {},
          h('progress', { class: 'rt-progress', 'aria-label': tr('{0} is answering', a.label) }),
          h('div', { class: 'status-line', role: 'status' }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, 'Answering…'))) : null,
        a.error ? h('p', { class: 'error-text', role: 'alert' }, a.error) : null,
        a.text ? bodyEl : null);
    });

    const saveToChatBtn = finished.length && !mem.busy ? h('button', {
      type: 'button',
      class: 'btn small',
      onclick: safe(async () => {
        const summary = `Roundtable question: ${mem.askedQuestion}\n\n` +
          finished.map((a) => `### ${a.label}\n${a.text}`).join('\n\n') +
          (mem.comparison?.text ? `\n\n### Comparison (${mem.comparison.label})\n${mem.comparison.text}` : '');
        const c = await startChat(summary, [], { noSend: true });
        if (c) toast('Opened in a new chat.', 'good');
      }),
    }, icon('chat'), 'Continue in chat') : null;

    const clearBtn = mem.answers.length && !mem.busy ? h('button', {
      type: 'button',
      class: 'btn small ghost',
      onclick: () => { mem.answers = []; mem.askedQuestion = ''; mem.comparison = null; redraw(); },
    }, 'Clear answers') : null;

    const askLabel = selectedList.length === 1
      ? tr('Ask {0}', selectedList[0].label)
      : selectedList.length > 1
        ? tr('Ask all {0}', selectedList.length)
        : tr('Ask everyone');

    return h('section', { id: 'rt-panel-roundtable', role: 'tabpanel', 'aria-labelledby': 'rt-tab-roundtable' },
      h('div', { class: 'card' },
        h('h3', { style: { marginTop: 0 } }, 'Who should answer'),
        h('p', { class: 'hint', style: { marginTop: 0 } },
          'Ask several assistants the same question at once and compare their answers. By voice: “Hey CoffeeTalk, ask everyone…”.'),
        all.length ? h('div', { class: 'rt-chips' }, ...chips)
          : h('p', { class: 'hint' }, 'Download a local model in ', h('a', { href: '#/models' }, 'Models'), ' or add a cloud API key in ', h('a', { href: '#/settings/cloud-providers' }, 'Settings → Cloud providers'), '.'),
        h('p', { class: 'hint' }, costNote),
        field('Question for everyone', qIn),
        h('div', { class: 'row end' },
          pasteButton((clip) => { mem.question = clip.slice(0, 4000); qIn.value = mem.question; qIn.focus(); }),
          clearBtn,
          saveToChatBtn,
          mem.busy
            ? h('button', { type: 'button', class: 'btn danger', onclick: () => { stopRun(); redraw(); } }, icon('stop'), 'Cancel')
            : h('button', { type: 'button', class: 'btn primary', disabled: !selectedList.length, onclick: run }, icon('send'), askLabel))),
      askedCard,
      cards.length ? h('div', { class: 'rt-grid' }, ...cards) : null,
      compareBox);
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
      maxlength: '500',
      value: mem.debateTopic,
      placeholder: tr('For example: Should cities ban gas leaf blowers?'),
    });
    topicIn.addEventListener('input', () => { mem.debateTopic = topicIn.value; });

    const roundsSel = h('select', { class: 'input', id: 'db-rounds' },
      [1, 2, 3].map((n) => h('option', { value: String(n) }, tr(n === 1 ? '1 round' : '{0} rounds', n))));
    roundsSel.value = String(mem.debateRounds);
    roundsSel.addEventListener('change', () => {
      mem.debateRounds = Number(roundsSel.value) || 2;
      try { localStorage.setItem('kp_debate_rounds', String(mem.debateRounds)); } catch (_) { /* ignore */ }
      redraw();
    });

    const capSel = h('select', { class: 'input', id: 'db-cap' },
      [10000, 20000, 50000].map((n) => h('option', { value: String(n) }, tr('{0} tokens max', n.toLocaleString()))));
    capSel.value = String(mem.debateCap);
    capSel.addEventListener('change', () => {
      mem.debateCap = Number(capSel.value) || 20000;
      try { localStorage.setItem('kp_debate_cap', String(mem.debateCap)); } catch (_) { /* ignore */ }
      redraw();
    });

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
      mem.activeTopic = topic;
      mem.debateTurns = [];
      mem.debateNext = { label: seats[0].label, side: sides[0] || '', round: 1 };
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
          if (ev.type === 'next') {
            mem.debateNext = ev;
            redraw();
          } else if (ev.type === 'turn') {
            mem.debateTurns.push(ev);
            mem.debateUsedTokens = ev.usedTokens || mem.debateUsedTokens;
            redraw();
          } else if (ev.type === 'summary') {
            mem.debateSummary = ev;
            mem.debateNext = null;
            mem.debateUsedTokens = ev.usedTokens || mem.debateUsedTokens;
            redraw();
          } else if (ev.type === 'stopped') {
            mem.debateStopped = ev.text || 'Stopped.';
            mem.debateNext = null;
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
        mem.debateNext = null;
        onCloudChanged && onCloudChanged();
        redraw();
      }
    });

    const budgetLine = seats.length >= 2
      ? tr('At most {0} requests ({1} cloud), including the final neutral summary.', totalReqs, paidReqs)
      : tr('Pick 2 to 4 participants. Each is assigned a side in the order you tap them.');

    const turnsList = mem.debateTurns.map((t) => h('article', { class: 'card rt-turn' },
      h('div', { class: 'row' },
        h('b', { translate: 'no' }, t.label),
        h('span', { class: 'pill' }, t.side || ''),
        t.round ? h('span', { class: 'hint' }, tr('Round {0}', t.round)) : null),
      t.error ? h('p', { class: 'error-text', role: 'alert' }, t.error)
        : h('p', { style: { marginBottom: 0 } }, t.text)));

    const summaryCard = mem.debateSummary ? h('article', { class: 'card rt-compare-card' },
      h('div', { class: 'row' },
        h('b', {}, 'Neutral summary'),
        h('span', { class: 'hint', translate: 'no' }, mem.debateSummary.label)),
      h('p', {}, mem.debateSummary.text),
      h('p', { class: 'hint', style: { marginBottom: 0 } },
        tr('About {0} tokens used. A debate shows arguments; it doesn’t settle what’s true.', (mem.debateUsedTokens || 0).toLocaleString()))) : null;

    const clearDebateBtn = (mem.debateTurns.length || mem.debateSummary || mem.debateStopped) && !mem.busy ? h('button', {
      type: 'button',
      class: 'btn small ghost',
      onclick: () => { mem.activeTopic = ''; mem.debateTurns = []; mem.debateSummary = null; mem.debateStopped = ''; mem.debateUsedTokens = 0; redraw(); },
    }, 'Clear debate') : null;

    const saveDebateBtn = mem.debateTurns.length && !mem.busy ? h('button', {
      type: 'button',
      class: 'btn small',
      onclick: safe(async () => {
        const body = `Debate: ${mem.activeTopic || mem.debateTopic}\n\n` +
          mem.debateTurns.filter((t) => !t.error).map((t) => `### ${t.label} (${t.side})\n${t.text}`).join('\n\n') +
          (mem.debateSummary ? `\n\n### Neutral summary (${mem.debateSummary.label})\n${mem.debateSummary.text}` : '');
        const c = await startChat(body, [], { noSend: true });
        if (c) toast('Opened in a new chat.', 'good');
      }),
    }, icon('chat'), 'Continue in chat') : null;

    const nextLine = mem.busy && mem.debateNext
      ? (mem.debateNext.side === 'summary'
        ? tr('{0} is writing the neutral summary…', mem.debateNext.label)
        : tr('{0} ({1}) is next…', mem.debateNext.label, mem.debateNext.side || ''))
      : tr('Debate in progress…');

    return h('section', { id: 'rt-panel-debate', role: 'tabpanel', 'aria-labelledby': 'rt-tab-debate' },
      h('div', { class: 'card' },
        h('h3', { style: { marginTop: 0 } }, 'Debate seats (2 to 4)'),
        h('p', { class: 'hint', style: { marginTop: 0 } },
          'Assistants argue different sides of a topic, then one sums up. Each reads what the others said. Your earlier conversations aren’t shared.'),
        usable.length >= 2 ? h('div', { class: 'rt-chips' }, ...seatChips)
          : h('p', { class: 'hint' }, 'You need at least two ready models, assistants, or cloud providers to hold a debate.'),
        h('p', { class: 'hint' }, budgetLine),
        field('Debate topic', topicIn),
        h('div', { class: 'row', style: { gap: '1rem', alignItems: 'flex-end' } },
          h('div', { class: 'grow' }, field('Rounds', roundsSel)),
          h('div', { class: 'grow' }, field('Stop after', capSel))),
        h('div', { class: 'row end' },
          pasteButton((clip) => { mem.debateTopic = clip.slice(0, 500); topicIn.value = mem.debateTopic; topicIn.focus(); }),
          clearDebateBtn,
          saveDebateBtn,
          mem.busy
            ? h('button', { type: 'button', class: 'btn danger', onclick: () => { stopRun(); redraw(); } }, icon('stop'), 'Stop debate')
            : h('button', { type: 'button', class: 'btn primary', disabled: seats.length < 2, onclick: runDebate }, icon('play'), 'Start debate'))),
      mem.activeTopic && (mem.busy || mem.debateTurns.length || mem.debateStopped) ? h('div', { class: 'card rt-asked' },
        h('b', {}, tr('Debate: {0}', mem.activeTopic))) : null,
      mem.busy ? h('div', { class: 'card', role: 'status', style: { marginTop: '.7rem' } },
        h('progress', { class: 'rt-progress', 'aria-label': nextLine }),
        h('div', { class: 'status-line', style: { marginTop: '.4rem' } }, h('span', { class: 'dots' }, h('i'), h('i'), h('i')), h('span', {}, nextLine))) : null,
      mem.debateStopped ? h('div', { class: 'callout', style: { marginTop: '.7rem' } }, mem.debateStopped) : null,
      ...turnsList,
      summaryCard,
      !mem.debateSummary && mem.debateTurns.length ? h('p', { class: 'hint', style: { marginTop: '.7rem' } },
        tr('About {0} tokens so far. A debate shows arguments; it doesn’t settle what’s true.', (mem.debateUsedTokens || 0).toLocaleString())) : null);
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
      if (updated.prunedChats > 0) {
        toast(tr('Removed {0} old unpinned {1}.', updated.prunedChats, updated.prunedChats === 1 ? 'chat' : 'chats'), 'good');
      } else if (msg) {
        toast(msg, 'good');
      }
      await drawCloudSettings(box);
    };

    // 1. Privacy, Retention & Routing card
    const privOn = h('input', { type: 'checkbox', checked: !!data.privateMode });
    privOn.addEventListener('change', safe(() => savePatch({ privateMode: privOn.checked }, privOn.checked ? 'Private mode is on — cloud providers blocked.' : 'Private mode turned off.')));

    const incogOn = h('input', { type: 'checkbox', checked: !!data.incognitoDefault });
    incogOn.addEventListener('change', safe(() => savePatch({ incognitoDefault: incogOn.checked }, incogOn.checked ? 'Incognito mode on — new chats won’t be saved.' : 'Incognito mode turned off.')));

    const retSel = h('select', { class: 'input' },
      h('option', { value: '0' }, 'Only when I delete them'),
      h('option', { value: '30' }, 'After 30 days'),
      h('option', { value: '90' }, 'After 90 days'),
      h('option', { value: '365' }, 'After a year'));
    retSel.value = String(data.retentionDays || 0);
    retSel.addEventListener('change', safe(() => savePatch({ retentionDays: Number(retSel.value) }, 'Retention setting saved')));

    const routeSel = h('select', { class: 'input' },
      h('option', { value: '' }, 'Choose for me (prefers free local models)'),
      h('option', { value: 'local' }, 'Always local CoffeeTalk'),
      ...(data.providers || []).map((p) => h('option', { value: p.id, translate: 'no' }, p.name + (p.ready ? '' : ' (not set up)'))));
    routeSel.value = data.preferredRoute || '';
    routeSel.addEventListener('change', safe(() => savePatch({ preferredRoute: routeSel.value }, 'Saved')));

    const ctxSel = h('select', { class: 'input' },
      h('option', { value: '0' }, 'Off — send only the new question'),
      h('option', { value: '6' }, 'Last 3 exchanges (6 messages)'),
      h('option', { value: '12' }, 'Last 6 exchanges (12 messages)'),
      h('option', { value: '30' }, 'Last 15 exchanges (30 messages)'));
    ctxSel.value = String(data.contextTurns ?? 12);
    ctxSel.addEventListener('change', safe(() => savePatch({ contextTurns: Number(ctxSel.value) }, 'Cloud history limit saved')));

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
      h('label', { class: 'switch', style: { marginBottom: '.35rem' } }, incogOn, 'Incognito mode (don’t save new chats or voice turns)'),
      h('p', { class: 'hint' }, 'Starts every new chat as a temporary chat that disappears when you leave it. You can still tap “Keep it” on any chat you want to save.'),
      field('Delete saved conversations', retSel, 'Applies to unpinned chats you own. Pinned chats are always kept.'),
      field('Default assistant for voice routing', routeSel, 'Saying “privately”, “locally”, or “offline” at the start or end of a question always stays local.'),
      field('Conversation history sent to cloud providers', ctxSel, 'Limits prior messages sent on each cloud turn (also capped at 24,000 characters) to protect your budget and privacy.'),
      field('Cloud reply length limit', lenSel));

    // 2. Monthly usage & limits card
    const u = data.usage || { uses: {}, local: {}, month: '' };
    const sentParts = (data.providers || [])
      .map((p) => ({ name: p.name, count: (u.uses && u.uses[p.id]?.requests) || 0 }))
      .filter((x) => x.count > 0)
      .map((x) => `${x.name} ${x.count}`);
    const sentSummary = sentParts.length
      ? tr('Questions sent to companies this month: {0}.', sentParts.join(', '))
      : tr('No questions have left for a company’s AI this month.');

    const limReq = h('input', { class: 'input', type: 'number', min: '0', step: '1', value: String(data.limitRequests || 0) });
    const limDol = h('input', { class: 'input', type: 'number', min: '0', step: '0.5', value: String(data.limitDollars || 0) });
    const localUse = u.local || { requests: 0, failed: 0, input: 0, output: 0 };
    const localRow = h('div', { class: 'list-row' },
      h('b', { class: 'grow' }, 'CoffeeTalk (local · free)'),
      h('span', { class: 'hint' }, tr('{0} answered ({1} failed) · not counted toward limits',
        Math.max(0, (localUse.requests || 0) - (localUse.failed || 0)), localUse.failed || 0)));

    const usageRows = [localRow, ...(data.providers || []).map((p) => {
      const pu = (u.uses && u.uses[p.id]) || { requests: 0, failed: 0, input: 0, output: 0, unreported: 0 };
      const unrep = pu.unreported ? tr(' · {0} unreported', pu.unreported) : '';
      return h('div', { class: 'list-row' },
        h('b', { class: 'grow', translate: 'no' }, p.name),
        h('span', { class: 'hint' }, tr('{0} req ({1} failed) · {2} in / {3} out tokens{4}',
          pu.requests || 0, pu.failed || 0, (pu.input || 0).toLocaleString(), (pu.output || 0).toLocaleString(), unrep)));
    })];

    const unreportedNote = u.unreported > 0
      ? tr(' (not counting {0} {1} without a token report)', u.unreported, u.unreported === 1 ? 'answer' : 'answers')
      : '';
    const estLine = u.estimatedCost != null
      ? tr('Estimated cloud spend for {0}: {1}{2}', u.month, fmtDollars(u.estimatedCost), unreportedNote)
      : tr('Known spend for {0}: {1}{2} — enter prices per 1M tokens below for every provider you use.', u.month, fmtDollars(u.knownCost || 0), unreportedNote);

    const usageCard = h('div', { class: 'card' },
      h('h3', {}, 'Monthly usage & limits'),
      u.refusal ? h('p', { class: 'error-text', role: 'alert' }, u.refusal)
        : u.nearLimit ? h('p', { class: 'callout', role: 'status' }, 'You have used at least 80% of a monthly cloud limit.') : null,
      h('p', { style: { marginTop: 0 } }, h('b', {}, sentSummary)),
      h('p', { class: 'hint' }, estLine),
      h('div', { class: 'list', style: { marginBottom: '.8rem' } }, ...usageRows),
      h('div', { class: 'row', style: { gap: '1rem', alignItems: 'flex-end' } },
        h('div', { class: 'grow' }, field('Monthly question limit (0 = off)', limReq)),
        h('div', { class: 'grow' }, field('Monthly dollar limit in USD (0 = off)', limDol))),
      h('p', { class: 'hint', style: { marginTop: '-.35rem' } }, 'The dollar limit only counts assistants that have a price entered below.'),
      h('div', { class: 'row end' },
        h('button', { type: 'button', class: 'btn small', onclick: safe(async () => { await api('POST', '/api/cloud/usage/reset'); toast('Monthly counts reset.', 'good'); await drawCloudSettings(box); }) }, 'Reset counts'),
        h('button', { type: 'button', class: 'btn primary small', onclick: safe(() => savePatch({ limitRequests: Math.max(0, parseInt(limReq.value, 10) || 0), limitDollars: Math.max(0, parseFloat(limDol.value) || 0) }, 'Limits saved')) }, 'Save limits')));

    // 3. Local CoffeeTalk conversational style card
    const personas = data.personas || [];
    const localPersonaSel = h('select', { class: 'input' }, personas.map((x) => h('option', { value: x.id }, x.label)));
    localPersonaSel.value = data.localPersona || 'standard';
    const localCustomArea = h('textarea', {
      class: 'input', rows: 2, maxlength: 1500,
      placeholder: tr('Custom style instructions for local CoffeeTalk models…'),
      style: { display: localPersonaSel.value === 'custom' ? '' : 'none', marginTop: '.4rem' },
    });
    localCustomArea.value = data.localCustomPersona || '';
    localPersonaSel.addEventListener('change', () => { localCustomArea.style.display = localPersonaSel.value === 'custom' ? '' : 'none'; });

    const localCard = h('div', { class: 'card' },
      h('div', { class: 'row' },
        h('span', { class: 'dot on' }),
        h('h3', { class: 'grow', style: { margin: 0 } }, 'CoffeeTalk (local models)'),
        h('span', { class: 'pill' }, 'Free · on device')),
      h('p', { class: 'hint' }, 'Applies to regular chats and Roundtable answers using your local models when a chat or assistant doesn’t have its own custom instructions.'),
      field('Conversational style', h('div', {}, localPersonaSel, localCustomArea)),
      h('div', { class: 'row end' },
        h('button', {
          type: 'button',
          class: 'btn primary small',
          onclick: safe(() => savePatch({ localPersona: localPersonaSel.value, localCustomPersona: localCustomArea.value }, 'CoffeeTalk style saved.')),
        }, 'Save style')));

    // 4. Per-provider cards (Claude, ChatGPT, Gemini)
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
        field('API key', h('div', { class: 'row', style: { flexWrap: 'nowrap' } }, keyIn, pasteButton((clip) => { keyIn.value = clip; }))),
        field('Model', h('div', {}, modelIn, foundList)),
        testStatus,
        field('Conversational style', h('div', {}, personaSel, customArea)),
        h('div', { class: 'row', style: { gap: '1rem' } },
          h('div', { class: 'grow' }, field('Your price: USD / 1M input tokens', priceIn)),
          h('div', { class: 'grow' }, field('Your price: USD / 1M output tokens', priceOut))),
        h('div', { class: 'row end' }, clearBtn, testBtn, saveBtn));
    });

    box.replaceChildren(privacyCard, usageCard, localCard, ...provCards);
  }

  return { show, drawCloudSettings, postSSE, stopRun };
};
