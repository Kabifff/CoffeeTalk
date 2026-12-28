// CoffeeTalk: flashcards and quizzes from a person's documents. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// The model writes the cards (internal/server/study.go). A card that's due is shown on its own or
// asked in a quiz; one that's missed comes back until it's known, and then on later days. app.js hands
// over what it shares with the other pages.
'use strict';
(() => {
  const ROUND = 20, QUIZ = 10; // cards gone over in one go, and questions in one quiz

  // ---- what to ask (tested in web/tests/study.test.js) ----
  function shuffle(list, random = Math.random) {
    const out = [...list];
    for (let i = out.length - 1; i > 0; i--) { const j = Math.floor(random() * (i + 1)); [out[i], out[j]] = [out[j], out[i]]; }
    return out;
  }
  const isDue = (c, now) => c.dueAt <= now;
  const canQuiz = (c) => (c.wrong || []).length >= 2;
  // Missed cards first, then ones that are back, then new ones.
  const rank = (c) => (c.dueAt && !c.stage ? 0 : c.dueAt ? 1 : 2);
  function pickRound(cards, now, all) {
    const due = shuffle(cards.filter((c) => isDue(c, now))).sort((a, b) => rank(a) - rank(b));
    return (due.length || !all ? due : shuffle(cards)).slice(0, ROUND);
  }
  // A quiz asks what's due first and fills up with the others.
  function pickQuiz(cards, now) {
    const ask = shuffle(cards.filter(canQuiz));
    return [...ask.filter((c) => isDue(c, now)).sort((a, b) => rank(a) - rank(b)), ...ask.filter((c) => !isDue(c, now))].slice(0, QUIZ);
  }
  const choices = (c) => shuffle([c.answer, ...shuffle(c.wrong).slice(0, 3)]);
  // Where the quote is in its passage, whatever the spaces and line breaks between its words.
  function findQuote(text, quote) {
    if (!quote) return null;
    const m = new RegExp(quote.trim().split(/\s+/).map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+')).exec(text);
    return m && [m.index, m.index + m[0].length];
  }
  const logic = { shuffle, pickRound, pickQuiz, choices, findQuote, canQuiz };
  if (typeof module !== 'undefined') { module.exports = logic; return; }

  // ---- the pages ----
  window.KPStudy = (app) => {
    const { h, $, api, tr, icon, dialog, confirmDialog, promptDialog, field, page, sectionTitle, toast, safe, plural, state, whereText, locale, modelSelect, okToLoad, readForKnowledge, refreshKnowledge, docTypes } = app;
    let decks = [];
    let leave = null; // stops listening for keys when the page changes
    const at = (part) => location.hash === '#/study' + (part ? '/' + part : '');
    const here = (id) => location.hash.split('/')[2] === id;

    // The day a card comes back. The time is early in the morning, so it isn't said.
    function dayText(t) {
      const d = new Date(t * 1000), days = Math.round((new Date(d).setHours(12, 0, 0, 0) - new Date().setHours(12, 0, 0, 0)) / 86400000);
      if (days <= 0) return tr('later today');
      return days === 1 ? tr('tomorrow') : d.toLocaleDateString(locale(), { weekday: 'short', month: 'short', day: 'numeric' });
    }

    const due = () => decks.reduce((n, d) => n + d.due, 0);
    async function refresh() { decks = await api('GET', '/api/study'); app.drawSidebar(); }

    function show(hash) {
      if (leave) { leave(); leave = null; }
      const [, , id, what] = hash.split('/');
      if (!id) return showDecks();
      if (what === 'cards') return goOver(id);
      if (what === 'quiz') return quiz(id);
      return showDeck(id);
    }

    const progress = (d) => {
      const m = d.making;
      if (!m) return null;
      if (!m.running) return m.note ? h('p', { class: 'hint' }, tr(m.note)) : null;
      return h('div', { class: 'study-making' },
        h('p', { class: 'task-line' }, h('span', { class: 'spinner' }), h('span', { class: 'grow' }, tr(m.text)), h('span', {}, tr('{0} of {1}', m.done, m.total))),
        h('div', { class: 'progress' }, h('i', { style: { width: 100 * m.done / Math.max(m.total, 1) + '%' } })),
        h('button', { class: 'btn small', onclick: safe(() => api('POST', '/api/study/' + d.id + '/stop')) }, icon('stop'), 'Stop'));
    };
    const counts = (d) => (!d.cards ? tr('No cards yet')
      : plural(d.cards, '1 card', '{0} cards') + ' · ' + (d.due ? tr('{0} to go over', d.due) : tr('nothing to go over until {0}', dayText(d.nextAt))));

    // ---- all decks ----
    async function showDecks() {
      page('Flashcards', h('div', { id: 'study-box' }));
      await drawDecks();
    }
    async function drawDecks() {
      await refresh();
      const box = at('') && $('#study-box');
      if (!box) return;
      const card = (d) => h('div', { class: 'card study-deck' },
        h('h3', { translate: 'no' }, d.name),
        d.locked ? h('p', { class: 'hint' }, '🔒 Locked until you sign in with your password.') : h('p', { class: 'hint' }, counts(d)),
        progress(d),
        h('div', { class: 'row' },
          h('button', { class: 'btn small' + (d.due ? ' primary' : ''), disabled: d.locked || !d.cards, onclick: () => { location.hash = '#/study/' + d.id + '/cards'; } }, icon('play'), 'Go over cards'),
          h('button', { class: 'btn small', disabled: d.locked || !d.cards, onclick: () => { location.hash = '#/study/' + d.id + '/quiz'; } }, icon('check'), 'Quiz'),
          h('button', { class: 'btn small', disabled: d.locked, onclick: () => { location.hash = '#/study/' + d.id; } }, icon('edit'), 'Open')));
      box.replaceChildren(
        sectionTitle('Your flashcards', h('button', { class: 'btn primary', onclick: () => make() }, icon('plus'), 'New flashcards')),
        h('p', { class: 'hint' }, 'CoffeeTalk writes questions from your documents. Go over them as cards or take a quiz. The ones you miss come back until you know them.'),
        decks.length ? h('div', { class: 'grid' }, decks.map(card))
          : h('div', { class: 'empty' }, h('p', {}, 'No flashcards yet.'), h('button', { class: 'btn warm', onclick: () => make() }, 'Make some')));
    }

    // Asks what to make cards from. With a deck, adds more to it.
    async function make(deck, kbId) {
      await refreshKnowledge();
      const kbs = state.knowledge.filter((k) => !k.locked && k.docs);
      const from = h('select', { class: 'input' }, kbs.map((k) => h('option', { value: k.id, translate: 'no' }, k.name)), h('option', { value: '' }, 'Files on this device…'));
      from.value = kbId || (kbs[0] ? kbs[0].id : '');
      const files = h('input', { type: 'file', class: 'input', accept: docTypes, multiple: true });
      const fileField = field('Files', files, 'They’re kept as a knowledge base, so you can also ask about them in a chat.');
      const doc = h('select', { class: 'input' });
      const docField = field('Document', doc);
      const drawDocs = safe(async () => {
        const id = deck ? deck.kb : from.value;
        fileField.hidden = !!id; docField.hidden = true;
        doc.replaceChildren(h('option', { value: '' }, tr('All of them')));
        if (!id) return;
        const list = (await api('GET', '/api/knowledge/' + id)).docs;
        if (id !== (deck ? deck.kb : from.value)) return;
        doc.append(...list.map((x) => h('option', { value: x.id, translate: 'no' }, x.name)));
        docField.hidden = list.length < 2;
      });
      from.addEventListener('change', drawDocs);
      const count = h('select', { class: 'input' }, [10, 20, 40, 80].map((n) => h('option', { value: n }, n)));
      count.value = 20;
      const topic = h('input', { class: 'input', maxlength: '300', placeholder: tr('For example: dates and names') });
      const name = h('input', { class: 'input', maxlength: '80' });
      const model = modelSelect('', 'The model new chats use');
      const note = h('p', { class: 'hint', 'aria-live': 'polite' });
      let madeKB = ''; // from the files, kept if something after it fails
      files.addEventListener('change', () => { madeKB = ''; });
      const go = h('button', { class: 'btn primary', onclick: safe(async () => {
        if (!deck && !from.value && !files.files.length) { files.focus(); throw new Error(tr('Choose a file first.')); }
        if (!app.chatModels().length) throw new Error(tr('There’s no model to write them. Download one on the Models page first.'));
        go.disabled = true;
        try {
          const m = app.modelFor(model.value);
          if (m && !(await okToLoad(m))) return;
          let kb = deck ? deck.kb : from.value || madeKB;
          if (!kb) {
            const read = [];
            for (const f of files.files) {
              note.textContent = tr('Reading {0}…', f.name);
              const text = await readForKnowledge(f);
              if (text) read.push({ name: f.name, text });
            }
            if (!read.length) return; // said why for each
            kb = madeKB = (await api('POST', '/api/knowledge', { name: (name.value.trim() || read[0].name.replace(/\.[^.]+$/, '')).slice(0, 80) })).id;
            for (const x of read) await api('POST', '/api/knowledge/' + kb + '/docs', x);
            refreshKnowledge().catch(() => {});
          }
          const ask = { knowledge: kb, doc: deck || from.value ? doc.value : '', count: Number(count.value), topic: topic.value, name: name.value, model: model.value };
          const d2 = await api('POST', '/api/study' + (deck ? '/' + deck.id + '/more' : ''), ask);
          d.close();
          if (at(d2.id)) await drawDeck(d2.id); else location.hash = '#/study/' + d2.id;
        } finally { go.disabled = false; note.textContent = ''; }
      }) }, 'Make them');
      const d = dialog(h('h2', {}, deck ? 'More flashcards' : 'New flashcards'),
        deck ? null : field('Make them from', from), deck ? null : fileField, docField,
        field('How many', count),
        field('What about? (optional)', topic, 'Leave it empty for questions about all of it.'),
        h('details', { class: 'more' }, h('summary', {}, 'More options'), deck ? null : field('Name', name), field('Model', model, 'Bigger models write better questions.')),
        note,
        h('div', { class: 'row', style: { marginTop: '1rem' } },
          deck ? null : h('button', { class: 'btn ghost', onclick: safe(async () => {
            const own = await promptDialog(tr('Name'), name.value);
            if (own === null || !own.trim()) return;
            const made = await api('POST', '/api/study', { name: own });
            d.close(); location.hash = '#/study/' + made.id;
          }) }, 'Write my own'),
          h('span', { class: 'spacer' }), h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'), go));
      drawDocs();
    }

    // ---- one deck ----
    async function showDeck(id) {
      page('Flashcards', h('div', { id: 'study-box' }));
      await drawDeck(id);
    }
    async function load(id) {
      try { return await api('GET', '/api/study/' + encodeURIComponent(id)); } catch (e) { if (here(id)) { toast(e.message, 'err'); location.hash = '#/study'; } return null; }
    }
    async function drawDeck(id) {
      const d = await load(id);
      const box = d && at(id) && $('#study-box');
      if (!box) return;
      const deck = d.deck, running = deck.making && deck.making.running;
      const redraw = () => drawDeck(id);
      const row = (c) => h('div', { class: 'list-row study-row' },
        h('div', { class: 'grow' }, h('b', { translate: 'no' }, c.question), h('div', { translate: 'no' }, c.answer),
          h('div', { class: 'sub' }, [c.doc ? h('span', { translate: 'no' }, sourceName(c)) : null, c.doc ? ' · ' : null, howItGoes(c, d.now)])),
        c.text ? h('button', { class: 'btn small ghost', 'aria-label': tr('Where it’s from'), title: tr('Where it’s from'), onclick: () => showText(c) }, icon('book')) : null,
        h('button', { class: 'btn small ghost', 'aria-label': tr('Edit {0}', c.question), title: tr('Edit'), onclick: () => editCard(id, c, redraw) }, icon('edit')),
        h('button', { class: 'btn small danger', 'aria-label': tr('Delete {0}', c.question), title: tr('Delete'), onclick: safe(async () => { await api('DELETE', '/api/study/' + id + '/cards/' + c.id); await redraw(); }) }, icon('trash')));
      box.replaceChildren(...[
        h('div', { class: 'row' }, h('a', { class: 'btn ghost small', href: '#/study' }, '← ', 'Flashcards')),
        sectionTitle(h('span', { translate: 'no' }, deck.name),
          h('button', { class: 'btn ghost icon', 'aria-label': tr('Rename'), title: tr('Rename'), onclick: safe(async () => {
            const name = await promptDialog(tr('Rename'), deck.name);
            if (name === null || !name.trim()) return;
            await api('PATCH', '/api/study/' + id, { name }); await redraw();
          }) }, icon('edit')),
          h('button', { class: 'btn ghost icon', 'aria-label': tr('Delete'), title: tr('Delete'), onclick: safe(async () => {
            if (!(await confirmDialog(tr('Delete “{0}”?', deck.name), 'Its cards and how you did on them are deleted. Your documents stay.', 'Delete', true))) return;
            await api('DELETE', '/api/study/' + id); location.hash = '#/study';
          }) }, icon('trash'))),
        h('p', {}, counts(deck)),
        progress(deck),
        h('div', { class: 'row study-go' },
          h('button', { class: 'btn primary', disabled: !deck.cards, onclick: () => { location.hash = '#/study/' + id + '/cards'; } }, icon('play'), 'Go over cards'),
          h('button', { class: 'btn', disabled: !d.cards.some(canQuiz), onclick: () => { location.hash = '#/study/' + id + '/quiz'; } }, icon('check'), 'Quiz'),
          h('span', { class: 'spacer' }),
          deck.kb && state.knowledge.some((k) => k.id === deck.kb) ? h('button', { class: 'btn', disabled: running, onclick: () => make(deck) }, icon('plus'), 'More cards') : null,
          h('button', { class: 'btn', onclick: () => editCard(id, null, redraw) }, icon('edit'), 'Write a card')),
        d.cards.length ? h('p', { class: 'hint' }, 'A model wrote these, so some may be wrong. Fix or delete any that are.') : null,
        h('div', { class: 'list' }, d.cards.map(row))].filter(Boolean));
      refresh().catch(() => {});
    }
    const sourceName = (c) => c.doc + (c.where ? ' · ' + whereText(c.where) : '');
    const howItGoes = (c, now) => (!c.dueAt ? tr('new') : !c.stage ? tr('missed last time') : isDue(c, now) ? tr('back today') : tr('known, back {0}', dayText(c.dueAt)));

    function showText(c) {
      const found = findQuote(c.text, c.quote);
      const d = dialog(h('h2', { translate: 'no' }, c.doc), c.where ? h('p', { class: 'hint' }, whereText(c.where)) : null,
        h('blockquote', { class: 'source-text', translate: 'no' }, found ? [c.text.slice(0, found[0]), h('mark', {}, c.text.slice(...found)), c.text.slice(found[1])] : c.text),
        h('div', { class: 'row end' }, h('button', { class: 'btn primary', onclick: () => d.close() }, 'Close')));
    }
    function editCard(id, c, after) {
      const area = (value) => { const el = h('textarea', { class: 'input', rows: 2, maxlength: '1000' }); el.value = value || ''; return el; };
      const q = area(c && c.question), a = area(c && c.answer);
      const wrong = [0, 1, 2].map((i) => h('input', { class: 'input', maxlength: '1000', value: (c && c.wrong && c.wrong[i]) || '', 'aria-label': tr('Wrong answer {0}', i + 1) }));
      const d = dialog(h('h2', {}, c ? 'Edit card' : 'New card'), field('Question', q), field('Answer', a),
        h('div', { class: 'field study-wrong' }, h('span', {}, 'Wrong answers, for quizzes (optional)'), wrong),
        h('p', { class: 'hint' }, 'A card with at least two wrong answers can come up in a quiz.'),
        h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: () => d.close() }, 'Cancel'),
          h('button', { class: 'btn primary', onclick: safe(async () => {
            await api(c ? 'PUT' : 'POST', '/api/study/' + id + '/cards' + (c ? '/' + c.id : ''), { question: q.value, answer: a.value, wrong: wrong.map((x) => x.value) });
            d.close(); await after();
          }) }, 'Save')));
      q.focus();
    }

    // ---- going over cards, and quizzes ----
    // Both show one question at a time, take keys, and end on a page that says how it went.
    async function begin(id) {
      page('Flashcards', h('div', { id: 'study-box', class: 'study-round' }));
      return load(id);
    }
    function keys(fn) {
      const on = (e) => { if (!document.querySelector('dialog[open]') && !e.ctrlKey && !e.metaKey && !e.altKey && !e.repeat && !e.target.closest('input, textarea')) fn(e); };
      if (leave) leave();
      document.addEventListener('keydown', on);
      leave = () => document.removeEventListener('keydown', on);
    }
    const head = (id, deck, n, of) => [h('div', { class: 'row' }, h('a', { class: 'btn ghost small', href: '#/study/' + id }, icon('x'), 'Stop here'), h('span', { class: 'spacer' }), h('span', { class: 'hint' }, tr('{0} of {1}', n, of))),
      h('div', { class: 'progress' }, h('i', { style: { width: 100 * (n - 1) / of + '%' } }))];
    const from = (c) => (c.doc ? h('div', { class: 'study-from' }, c.quote ? h('q', { translate: 'no' }, c.quote) : null,
      h('button', { class: 'source-item', type: 'button', onclick: () => showText(c) }, icon('book'), h('span', { class: 'grow', translate: 'no' }, sourceName(c)))) : null);
    // Notes an answer. A lost connection mustn't stop the round, so it's tried again and then said.
    const note = async (id, c, known) => {
      for (let n = 0; ; n++) {
        try { await api('POST', '/api/study/' + id + '/cards/' + c.id + '/answer', { known }); return; } catch (e) {
          if (n === 2 || e.status === 404) { toast(e.message, 'err'); return; }
          await new Promise((r) => setTimeout(r, 1000 * (n + 1)));
        }
      }
    };

    async function goOver(id, chosen) {
      const d = await begin(id);
      if (!d || !at(id + '/cards')) return;
      const box = $('#study-box');
      const start = (cards) => {
        const queue = [...cards], missed = new Set();
        let n = 0, saving = Promise.resolve();
        const next = () => {
          if (!queue.length) return finish();
          const c = queue.shift(), again = missed.has(c.id);
          n++;
          let open = false;
          const answer = h('div', { class: 'study-answer', hidden: true, tabindex: '-1' }, h('p', { class: 'study-a', translate: 'no' }, c.answer), from(c));
          const showIt = h('button', { class: 'btn primary', onclick: () => flip() }, 'Show the answer');
          const rate = (known) => {
            if (!open) return;
            open = false;
            if (!known) { missed.add(c.id); queue.push(c); }
            saving = saving.then(() => note(id, c, known));
            next();
          };
          const buttons = h('div', { class: 'row study-buttons' }, showIt);
          const flip = () => {
            if (open) return;
            open = true; answer.hidden = false;
            buttons.replaceChildren(h('button', { class: 'btn', onclick: () => rate(false) }, icon('redo'), 'I missed it'),
              h('button', { class: 'btn primary', onclick: () => rate(true) }, icon('check'), 'I knew it'));
            answer.focus({ preventScroll: true }); // not a button: holding Space down would press it
          };
          box.replaceChildren(...head(id, d.deck, n, n + queue.length),
            h('div', { class: 'card study-card' }, again ? h('span', { class: 'pill gold' }, 'Once more') : null, h('p', { class: 'study-q', translate: 'no' }, c.question), answer),
            buttons, h('p', { class: 'hint study-keys' }, 'Keys: Space shows the answer, 1 is missed, 2 is known.'));
          keys((e) => {
            if (!open && (e.key === ' ' || e.key === 'Enter')) { e.preventDefault(); flip(); }
            else if (open && (e.key === '1' || e.key === '2')) { e.preventDefault(); rate(e.key === '2'); }
          });
          showIt.focus({ preventScroll: true });
        };
        const finish = async () => {
          if (leave) { leave(); leave = null; }
          await saving;
          const now = await load(id);
          if (!now || !at(id + '/cards')) return;
          const more = now.deck.due;
          box.replaceChildren(h('div', { class: 'card study-end' }, h('h2', {}, missed.size ? 'Done for now' : 'You knew them all'),
            h('p', {}, tr('You knew {0} of {1} the first time.', cards.length - missed.size, cards.length)),
            h('p', { class: 'hint' }, more ? tr('{0} more to go over.', more) : tr('The next ones come back {0}.', dayText(now.deck.nextAt))),
            h('div', { class: 'row study-buttons' }, h('a', { class: 'btn', href: '#/study/' + id }, 'Back to the deck'),
              more ? h('button', { class: 'btn primary', onclick: () => goOver(id) }, 'Go on') : null)));
          refresh().catch(() => {});
        };
        next();
      };
      const round = chosen ? d.cards.filter((c) => chosen.has(c.id)) : pickRound(d.cards, d.now);
      if (round.length) return start(round);
      if (!d.cards.length) { location.hash = '#/study/' + id; return; }
      box.replaceChildren(h('div', { class: 'card study-end' }, h('h2', {}, 'Nothing to go over now'),
        h('p', {}, tr('The next ones come back {0}.', dayText(d.deck.nextAt))),
        h('div', { class: 'row study-buttons' }, h('a', { class: 'btn', href: '#/study/' + id }, 'Back to the deck'),
          h('button', { class: 'btn primary', onclick: () => start(pickRound(d.cards, d.now, true)) }, 'Practice anyway'))));
    }

    async function quiz(id) {
      const d = await begin(id);
      if (!d || !at(id + '/quiz')) return;
      const box = $('#study-box');
      const cards = pickQuiz(d.cards, d.now), missed = [];
      if (!cards.length) { toast(tr('These cards have no wrong answers to choose from, so there’s no quiz.'), 'err'); location.hash = '#/study/' + id; return; }
      let saving = Promise.resolve();
      const ask = (i) => {
        if (i === cards.length) return finish();
        const c = cards[i], options = choices(c);
        let done = false;
        const after = h('div', { class: 'study-answer', hidden: true, 'aria-live': 'polite' });
        const on = h('button', { class: 'btn primary', hidden: true, onclick: () => ask(i + 1) }, i + 1 < cards.length ? 'Next question' : 'See how you did');
        const pick = (n) => {
          if (done) return;
          done = true;
          const right = options[n] === c.answer;
          if (!right) missed.push(c);
          saving = saving.then(() => note(id, c, right));
          buttons.forEach((b, j) => {
            b.disabled = true;
            if (options[j] === c.answer) { b.classList.add('right'); b.append(icon('check')); } else if (j === n) { b.classList.add('wrong'); b.append(icon('x')); }
          });
          after.replaceChildren(h('p', {}, h('b', {}, right ? 'That’s right.' : 'Not quite. The right answer is marked.')), from(c) || '');
          after.hidden = on.hidden = false;
          on.focus({ preventScroll: true });
          on.scrollIntoView({ block: 'nearest' });
        };
        const buttons = options.map((o, n) => h('button', { class: 'study-choice', type: 'button', onclick: () => pick(n) }, h('span', { class: 'n' }, n + 1), h('span', { class: 'grow', translate: 'no' }, o)));
        box.replaceChildren(...head(id, d.deck, i + 1, cards.length), h('div', { class: 'card study-card' }, h('p', { class: 'study-q', translate: 'no' }, c.question)),
          h('div', { class: 'study-choices' }, buttons), after, h('div', { class: 'row study-buttons' }, on));
        keys((e) => { const n = Number(e.key) - 1; if (!done && n >= 0 && n < options.length) { e.preventDefault(); pick(n); } });
      };
      const finish = async () => {
        if (leave) { leave(); leave = null; }
        await saving;
        if (!at(id + '/quiz')) return;
        box.replaceChildren(h('div', { class: 'card study-end' }, h('h2', {}, tr('{0} of {1} right', cards.length - missed.length, cards.length)),
          missed.length ? h('p', {}, 'These come back when you go over your cards:') : h('p', {}, 'Every one of them.'),
          missed.length ? h('ul', { class: 'study-missed', translate: 'no' }, missed.map((c) => h('li', {}, c.question, h('br'), h('b', {}, c.answer)))) : null,
          h('div', { class: 'row study-buttons' }, h('a', { class: 'btn', href: '#/study/' + id }, 'Back to the deck'),
            h('button', { class: 'btn' + (missed.length ? '' : ' primary'), onclick: () => quiz(id) }, 'Another quiz'),
            missed.length ? h('button', { class: 'btn primary', onclick: () => { const ids = new Set(missed.map((c) => c.id)); history.pushState(null, '', '#/study/' + id + '/cards'); goOver(id, ids); } }, 'Go over the ones you missed') : null)));
        refresh().catch(() => {});
      };
      ask(0);
    }

    // Cards were written or changed, here or on another device.
    let wait = null;
    function changed(ev, mine) {
      if (ev.kind && !here(ev.text)) {
        const el = toast(tr(ev.kind === 'done' ? 'Flashcards ready: {0}' : 'No flashcards could be made: {0}', ev.title), ev.kind === 'done' ? 'good' : 'err');
        el.style.cursor = 'pointer';
        el.addEventListener('click', () => { location.hash = '#/study/' + ev.text; });
      }
      if (mine) return;
      clearTimeout(wait);
      wait = setTimeout(() => {
        const id = location.hash.split('/')[2];
        if (at('')) drawDecks().catch(() => {});
        else if (id && at(id)) drawDeck(id).catch(() => {});
        else refresh().catch(() => {});
      }, 150);
    }
    return { show, changed, refresh, due, make, stop: () => { if (leave) { leave(); leave = null; } } };
  };
})();
