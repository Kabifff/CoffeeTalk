// Checks the opening cards: which ones are shown, and that every idea is translated.
// Run: node web/tests/cards.test.js
'use strict';
const assert = require('assert');
const { COLORS, TOPICS, settings, all, deal } = require('../static/cards.js');
global.window = {};
require('../static/i18n-strings.js');

const ideas = TOPICS.flatMap((t) => t.cards);
assert.strictEqual(new Set(ideas.map((c) => c.id)).size, ideas.length, 'two ideas with the same id');
const colors = new Set(COLORS.map(([id]) => id));
for (const c of ideas) {
  assert(colors.has(c.color), c.id + ': no color ' + c.color);
  for (const text of [c.title, c.text]) assert.strictEqual((window.KP_STRINGS[text] || []).filter(Boolean).length, 4, 'not translated: ' + text);
}
for (const t of [...TOPICS.map((x) => x.title), ...COLORS.map(([, name]) => name)]) assert(window.KP_STRINGS[t], 'not translated: ' + t);

const ids = (cards) => cards.map((c) => c.id);
const usual = settings(null);
assert.deepStrictEqual(settings({ locked: true }), usual);
// Every opening shows other cards than the one before, each from another topic.
let last = [];
for (let i = 0; i < 200; i++) {
  const now = deal(usual, { avoid: last });
  assert.strictEqual(now.length, 6);
  assert(!now.some((c) => last.includes(c.id)), 'a card came twice in a row');
  assert.strictEqual(new Set(now.map((c) => c.topic)).size, 6);
  last = ids(now);
}
// The same cards stay when asked, and a gap is filled.
assert.deepStrictEqual(ids(deal(usual, { keep: last })), last);
const less = settings({ off: [last[2]] });
const filled = ids(deal(less, { keep: last }));
assert(filled.length === 6 && !filled.includes(last[2]) && last.every((id, i) => i === 2 || filled.includes(id)));

// Pinned cards come first, in order; even when there are more of them than cards to show.
const own = [{ id: 'mine', title: 'Mine', text: 'Hello' }, { id: 'rest', title: '', text: 'Later', off: true }];
const pinned = settings({ own, pins: ['stars', 'mine', 'rest', 'gone'], count: 4 });
assert.deepStrictEqual(ids(deal(pinned)).slice(0, 2), ['stars', 'mine']);
assert.strictEqual(deal(pinned).length, 4);
assert.strictEqual(deal({ ...pinned, count: 1 }).length, 2);
assert.strictEqual(deal({ ...pinned, count: 0 }).length, 0);
// Only a person's own cards, when the others are off.
const only = settings({ own, off: ideas.map((c) => c.id) });
assert.deepStrictEqual(ids(deal(only, { avoid: ['mine'] })), ['mine']);
// A reworded idea keeps its topic and isn't translated.
const reworded = all(settings({ edited: [{ id: 'quiz', title: 'Test me', text: 'On birds', color: 'brick' }] })).find((c) => c.id === 'quiz');
assert.deepStrictEqual([reworded.title, reworded.mine, reworded.topic], ['Test me', true, 'learn']);
console.log('cards: ok');
