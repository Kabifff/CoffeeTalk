// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
const assert = require('node:assert/strict');
const C = require('../static/voice-commands.js');

// English built-in commands
assert.equal(C.route('stop listening').kind, 'stopListening');
assert.equal(C.route('good night').kind, 'stopListening');
assert.equal(C.route('what time is it?').kind, 'time');
assert.equal(C.route("what's today's date").kind, 'date');
assert.equal(C.route('new conversation').kind, 'newConversation');
assert.equal(C.route('repeat that').kind, 'repeat');
assert.equal(C.route('compare the answers').kind, 'compare');
assert.deepEqual(C.route('whisper mode'), { kind: 'speakMode', mode: 'whisper', lang: 'en' });
assert.deepEqual(C.route('text only'), { kind: 'speakMode', mode: 'silent', lang: 'en' });
assert.deepEqual(C.route('speak normally'), { kind: 'speakMode', mode: 'normal', lang: 'en' });

// Ask everyone & debate
assert.deepEqual(C.route('ask everyone about black holes'), { kind: 'askEveryone', question: 'Tell me about black holes', lang: 'en' });
assert.deepEqual(C.route('ask everyone that', { lastQuestion: 'Why is Mars red?' }), { kind: 'askEveryone', question: 'Why is Mars red?', lang: 'en' });
assert.deepEqual(C.route('start a debate about remote work'), { kind: 'debate', topic: 'remote work', lang: 'en' });

// Ask named provider (with fuzzy 1-edit match & pronoun reuse)
assert.deepEqual(C.route('ask Claude about photosynthesis'), { kind: 'ask', target: 'claude', question: 'Tell me about photosynthesis', lang: 'en' });
assert.deepEqual(C.route('as Gemini that', { lastQuestion: 'Explain tides' }), { kind: 'ask', target: 'gemini', question: 'Explain tides', lang: 'en' });
assert.deepEqual(C.route('ask CoffeeTalk'), { kind: 'ask', target: 'local', question: '', lang: 'en' });
assert.deepEqual(C.route('ask Chef about sourdough', { assistants: [{ id: 'a1', name: 'Chef' }] }), { kind: 'ask', target: 'assistant:a1', question: 'Tell me about sourdough', lang: 'en' });

// Spanish built-in commands + accents preserved in topic
assert.equal(C.route('deja de escuchar', { lang: 'es' }).kind, 'stopListening');
assert.equal(C.route('qué hora es', { lang: 'es' }).kind, 'time');
assert.equal(C.route('modo susurro', { lang: 'es' }).mode, 'whisper');
assert.deepEqual(C.route('pregunta a todos sobre energía solar', { lang: 'es' }), { kind: 'askEveryone', question: 'Háblame sobre energía solar', lang: 'es' });
assert.deepEqual(C.route('haz un debate sobre trabajo remoto', { lang: 'es' }), { kind: 'debate', topic: 'trabajo remoto', lang: 'es' });
assert.deepEqual(C.route('pregúntale a Claudio lo mismo', { lang: 'es', lastQuestion: '¿Qué es un eclipse?' }), { kind: 'ask', target: 'claude', question: '¿Qué es un eclipse?', lang: 'es' });

// Ordinary question falls through
assert.deepEqual(C.route('how far is the moon'), { kind: 'question', text: 'how far is the moon' });

// Interrupt detection
assert.equal(C.isInterrupt('stop'), true);
assert.equal(C.isInterrupt('hey coffeetalk be quiet'), true);
assert.equal(C.isInterrupt('cállate'), true);
assert.equal(C.isInterrupt('tell me more'), false);

// Custom spoken aliases & bidirectional clash detection
assert.deepEqual(C.route('ask Claire about jazz', { aliases: { claude: 'Claire' } }), { kind: 'ask', target: 'claude', question: 'Tell me about jazz', lang: 'en' });
assert.equal(C.validateAlias('claude', 'Claire', { chatgpt: 'Nova' }).ok, true);
assert.equal(C.validateAlias('claude', 'Gemini', {}).ok, false);
assert.equal(C.validateAlias('claude', 'Nova', { chatgpt: 'Nova' }).ok, false);
assert.equal(C.validateAlias('claude', 'Noval', { chatgpt: 'Nova' }).ok, false);
assert.equal(C.validateAlias('claude', 'a', {}).ok, false);
assert.equal(C.validateAlias('claude', 'whisper mode', {}).ok, false);
assert.equal(C.validateAlias('claude', '', {}).ok, true);

// Offline time/date formatting
assert.match(C.localTimeDate('time', 'en', new Date(2026, 0, 1, 9, 30)), /9:30/);
assert.match(C.localTimeDate('date', 'en', new Date(2026, 0, 1, 9, 30)), /2026/);

console.log('voice-commands.test.js: all checks passed');
