// Checks where the player thinks it is in a document, and that its words are translated.
// Run: node web/tests/listen.test.js
'use strict';
const assert = require('assert');
const fs = require('fs');
const path = require('path');
global.window = {};
const L = require('../static/listen.js');
require('../static/i18n-strings.js');

assert.strictEqual(L.clock(0), '0:00');
assert.strictEqual(L.clock(65.9), '1:05');
assert.strictEqual(L.clock(3725), '1:02:05');

// Two parts: paragraphs 0 and 1, then 2, 3 and 4.
const parts = [{ n: 0, first: 0, starts: [0, 4], seconds: 12.5 }, { n: 1, first: 2, starts: [0, 20, 41.5], seconds: 60 }];
assert.deepStrictEqual(L.offsets(parts), [0, 12.5, 72.5]);
assert.deepStrictEqual(L.placeAt(parts, 0), { n: 0, at: 0 });
assert.deepStrictEqual(L.placeAt(parts, 12.5), { n: 1, at: 0 });
assert.deepStrictEqual(L.placeAt(parts, 72.5), { n: 1, at: 60 });
assert.strictEqual(L.pieceAt([], 3), -1);
for (const [t, piece] of [[0, 0], [3.9, 0], [4, 1], [12.4, 1], [12.5, 2], [32.5, 3], [60, 4], [99, 4]]) assert.strictEqual(L.pieceAt(parts, t), piece, 'at ' + t);
for (let i = 0; i < 5; i++) assert.strictEqual(L.pieceAt(parts, L.startOf(parts, i)), i);
assert.strictEqual(L.startOf(parts, 5), -1, 'not made yet');

assert.deepStrictEqual(L.lengthOf({ state: 'ready', parts: 2, seconds: 72.5, chars: 1000, done: 1000 }), { seconds: 72.5, sure: true });
assert.deepStrictEqual(L.lengthOf({ state: 'waiting', parts: 1, seconds: 10, chars: 1000, done: 100 }), { seconds: 100, sure: false });
assert(!L.lengthOf({ state: 'waiting', parts: 0, seconds: 0, chars: 1500, done: 0 }).sure);
assert(L.nearEnd({ state: 'ready', seconds: 60, at: 59 }) && !L.nearEnd({ state: 'waiting', seconds: 60, at: 60 }) && !L.nearEnd({ state: 'ready', seconds: 60, at: 20 }));

for (const t of ['https://example.org/a?b=c', 'example.org', 'www.example.org/news/1', ' http://example.org ']) assert(L.oneAddress(t), t);
for (const t of ['Hello', 'Read this: https://example.org', 'One.\nTwo.', 'https://a.org https://b.org', 'and so on...']) assert(!L.oneAddress(t), t);

const src = fs.readFileSync(path.join(__dirname, '../static/listen.js'), 'utf8');
for (const [, text] of src.matchAll(/\btr\('((?:[^'\\]|\\.)+)'/g)) assert(window.KP_STRINGS[text], 'not translated: ' + text);
for (const [, text] of src.matchAll(/icon\('\w+'\), '([^']+)'/g)) assert(window.KP_STRINGS[text], 'not translated: ' + text);
console.log('listen: ok');
