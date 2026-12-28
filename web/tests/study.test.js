// Checks flashcard rounds and quizzes, and that the pages are translated.
// Run: node web/tests/study.test.js
'use strict';
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { pickRound, pickQuiz, choices, findQuote } = require('../static/study.js');
global.window = {};
require('../static/i18n-strings.js');

const now = 1000;
const card = (id, more) => ({ id, answer: 'yes', wrong: ['a', 'b', 'c'], stage: 0, dueAt: 0, ...more });
const cards = [card('new'), card('later', { stage: 2, dueAt: 2000 }), card('back', { stage: 1, dueAt: 900 }), card('missed', { dueAt: 950 }), card('own', { wrong: [], stage: 3, dueAt: 3000 })];
const ids = (list) => list.map((c) => c.id);
for (let i = 0; i < 50; i++) {
  assert.deepStrictEqual(ids(pickRound(cards, now)), ['missed', 'back', 'new']);
  assert.deepStrictEqual(ids(pickQuiz(cards, now)), ['missed', 'back', 'new', 'later']);
}
const known = cards.filter((c) => c.dueAt > now);
assert.strictEqual(pickRound(known, now).length, 0);
assert.strictEqual(pickRound(known, now, true).length, 2);
const many = Array.from({ length: 60 }, (_, i) => card('c' + i));
assert.strictEqual(pickRound(many, now).length, 20);
assert.strictEqual(new Set(ids(pickQuiz(many, now))).size, 10);
for (let i = 0; i < 50; i++) assert.strictEqual(choices(card('x', { wrong: ['a', 'b', 'c', 'd', 'e'] })).filter((x) => x === 'yes').length, 1);

const text = 'One. The  Eagle\nlanded (at last)? Two.';
assert.strictEqual(text.slice(...findQuote(text, 'The Eagle landed (at last)?')), 'The  Eagle\nlanded (at last)?');
assert.strictEqual(findQuote(text, 'Columbia'), null);
assert.strictEqual(findQuote(text, ''), null);

// Every sentence and button in study.js has its four translations.
const src = fs.readFileSync(path.join(__dirname, '../static/study.js'), 'utf8');
const shown = [...src.matchAll(/(?:tr\(|field\(|\}, |, |\? |: )'([^']*[a-z]{3}[^']*)'/g)].map((m) => m[1]).filter((s) => /^[A-Z{🔒]/u.test(s));
shown.push(...[...src.matchAll(/tr\('([a-z][^']*)'/g)].map((m) => m[1]),
  'Reading and writing questions…', 'Stopped.', 'This model couldn’t write flashcards. Try a different one.', 'That’s all the good questions the model found in these documents.'); // from the server
assert(shown.length > 60, 'strings not found');
for (const s of shown) assert.strictEqual((window.KP_STRINGS[s] || []).filter(Boolean).length, 4, 'not translated: ' + s);
console.log('study: ok');
