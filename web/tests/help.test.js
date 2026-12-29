// Checks Help: every link leads somewhere, and searching finds what people would type.
// Run: node web/tests/help.test.js
'use strict';
const fs = require('fs');
const path = require('path');
const assert = require('assert');
const { topics, topicFor, search } = require('../static/help.js');

const app = fs.readFileSync(path.join(__dirname, '../static/app.js'), 'utf8');
const slug = (s) => s.toLowerCase().replace(/[^a-z]+/g, '-');
const sectionsIn = (fn) => {
  const from = app.indexOf('async function ' + fn + '(');
  const body = app.slice(from, app.indexOf('\n  }\n', from));
  return [...body.matchAll(/\b(?:sectionTitle|settingsPart|part)\('([^']+)'/g)].map((m) => slug(m[1]));
};
const sections = { settings: sectionsIn('showSettings'), account: sectionsIn('showAccount') };
assert(sections.settings.length > 5 && sections.account.length > 5, 'app.js: section titles not found');
const icons = app.slice(app.indexOf('const ICONS = {'), app.indexOf('function icon('));

const strings = (b) => (typeof b === 'string' ? [b] : [].concat(b.ul || [], b.ol || [], (b.keys || []).flat()));
const readers = [];
for (const admin of [true, false]) for (const mobile of [true, false]) for (const portable of [true, false]) readers.push({ admin, mobile, portable });
for (const c of readers) {
  const list = topics(c);
  const ids = new Set(list.map((t) => t.id));
  assert.strictEqual(ids.size, list.length, 'two topics with the same id');
  for (const t of list) {
    assert(new RegExp('\\b' + t.icon + ": '").test(icons), t.id + ': no icon ' + t.icon);
    assert(t.sections.length, t.id + ' is empty');
    for (const sec of t.sections) {
      const where = t.id + ' › ' + sec.title;
      assert(sec.body.length, where + ' is empty');
      for (const text of sec.body.flatMap(strings)) {
        assert(typeof text === 'string' && text && !/undefined|false/.test(text), where + ': ' + text);
        assert.strictEqual((text.match(/\*\*/g) || []).length % 2, 0, where + ': unclosed ** in ' + text);
        for (const [, to] of text.matchAll(/\]\(([^)]+)\)/g)) {
          if (to.startsWith('help:')) { assert(ids.has(to.slice(5)), where + ': no topic ' + to); continue; }
          if (to.startsWith('https://')) continue;
          const [, page, part] = to.match(/^#\/(\w+)(?:\/([\w-]+))?$/) || [];
          assert(page && app.includes("hash.startsWith('#/" + page), where + ': no page ' + to);
          if (!part || to === '#/account/api') continue;
          if (sections[page]) assert(sections[page].some((x) => x.startsWith(part)), where + ': no part ' + to);
          else if (page === 'models') assert(app.includes("['" + part + "', '"), where + ': no tab ' + to);
          else assert(app.includes("'" + to), where + ': no page ' + to);
        }
      }
    }
  }
  // F1 always lands on a topic this reader has (openHelp falls back to the first one).
  for (const hash of ['', '#/', '#/c/1', '#/p/1', '#/models/free', '#/assistants', '#/assistants/knowledge', '#/tools', '#/study', '#/settings', '#/account', ...(c.mobile ? [] : ['#/tasks', '#/listen'])]) {
    assert(ids.has(topicFor(hash, true)), 'no topic for ' + hash);
  }
  assert(ids.has(topicFor('', false)));
}

const pc = topics({ admin: true, mobile: false, portable: false });
const first = (q) => { const hit = search(pc, q)[0]; return hit && hit.topic.id; };
assert.strictEqual(first('forgotten password'), 'signin');
assert.strictEqual(first('backup'), 'backup');
assert.strictEqual(first('slow'), 'trouble');
assert.strictEqual(first('pdf'), 'chat');
assert.strictEqual(first('dark mode'), 'look');
assert.strictEqual(first('WIFI'), 'phone');
assert.strictEqual(first('microphone'), 'voice');
assert.strictEqual(first('meeting'), 'recordings');
assert.strictEqual(first('zzzz'), undefined);
assert(!search(pc, 'backup').some((x) => x.section.title === 'Importing one chat'), 'a topic’s name alone isn’t a match');
assert.strictEqual(first('cut off'), 'chat');
assert.strictEqual(first('every morning'), 'tasks');
assert.strictEqual(first('restore'), 'backup');
assert.strictEqual(first('flashcards'), 'flashcards');
assert.strictEqual(first('quiz'), 'flashcards');
assert.strictEqual(first('not enough free memory'), 'models');
assert.strictEqual(topicFor('#/settings/backup', true), 'backup');
assert.strictEqual(topicFor('#/settings/pictures', true), 'pictures');
assert.strictEqual(first('make a picture'), 'pictures');
assert.strictEqual(topicFor('#/settings/dictate', true), 'anywhere');
assert.strictEqual(first('grammar'), 'anywhere');
assert.strictEqual(search(pc, '  ').length, 0);
console.log('help: ok');
