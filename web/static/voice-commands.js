// CoffeeTalk voice commands: English & Spanish hands-free commands, assistant routing, and barge-in detection.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
((root, factory) => {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.KPCommands = factory();
})(typeof globalThis !== 'undefined' ? globalThis : window, () => {
  function normalize(s) {
    return (s || '')
      .toLowerCase()
      .replace(/['’]/g, '')
      .replace(/[^\p{L}\p{N}]+/gu, ' ')
      .trim();
  }

  function fold(s) {
    return (s || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '');
  }

  function distance(a, b) {
    if (a === b) return 0;
    if (!a.length) return b.length;
    if (!b.length) return a.length;
    let prev = Array.from({ length: b.length + 1 }, (_, i) => i);
    for (let i = 1; i <= a.length; i++) {
      const cur = [i];
      for (let j = 1; j <= b.length; j++) {
        cur[j] = a[i - 1] === b[j - 1] ? prev[j - 1] : 1 + Math.min(prev[j - 1], prev[j], cur[j - 1]);
      }
      prev = cur;
    }
    return prev[b.length];
  }

  const GRAMMARS = {
    en: {
      phrases: [
        [{ kind: 'speakMode', mode: 'whisper' }, ['whisper', 'whisper mode', 'speak quietly']],
        [{ kind: 'speakMode', mode: 'silent' }, ['text only', 'stop talking', 'silent mode', 'be silent']],
        [{ kind: 'speakMode', mode: 'normal' }, ['speak normally', 'speak up', 'normal mode', 'talk to me']],
        [{ kind: 'stopListening' }, ['stop listening', 'stopped listening', 'stop', 'go to sleep', 'good night', 'goodnight', 'goodbye', 'good bye', 'bye', 'thats all', 'nevermind', 'never mind']],
        [{ kind: 'time' }, ['what time is it', 'whats the time', 'what is the time', 'tell me the time']],
        [{ kind: 'date' }, ['what day is it', 'whats the date', 'what is the date', 'what is todays date', 'whats todays date']],
        [{ kind: 'newConversation' }, ['new conversation', 'start a new conversation', 'start over', 'forget this conversation', 'end conversation', 'end the conversation']],
        [{ kind: 'compare' }, ['compare the answers', 'compare their answers', 'compare them', 'summarize the answers', 'how do they differ']],
        [{ kind: 'repeat' }, ['repeat that', 'say that again', 'repeat the answer']],
      ],
      ask: /^(?:please )?(?:ask|as|asked) (.+)$/,
      everyone: /^(?:everyone|every one|everybody|every body|them all|all of them|the round ?table)(?: (.*))?$/,
      debate: /^(?:have a |hold a |start a )?debate (?:about |on |whether )?(.+)$/,
      about: 'about ',
      tellMe: 'Tell me about ',
      earlier: new Set(['this', 'that', 'it', 'the same thing', 'the same question']),
      names: {
        local: ['coffeetalk', 'coffee'],
        claude: ['claude', 'cloud', 'clod', 'clot'],
        chatgpt: ['chatgpt', 'gpt'],
        gemini: ['gemini'],
      },
    },
    es: {
      phrases: [
        [{ kind: 'speakMode', mode: 'whisper' }, ['habla bajo', 'habla mas bajo', 'susurra', 'modo susurro']],
        [{ kind: 'speakMode', mode: 'silent' }, ['solo texto', 'no hables', 'modo silencioso']],
        [{ kind: 'speakMode', mode: 'normal' }, ['habla normal', 'habla mas alto', 'modo normal']],
        [{ kind: 'stopListening' }, ['deja de escuchar', 'deje de escuchar', 'para', 'a dormir', 'buenas noches', 'adios']],
        [{ kind: 'time' }, ['que hora es', 'dime la hora']],
        [{ kind: 'date' }, ['que dia es', 'que dia es hoy', 'que fecha es', 'que fecha es hoy', 'dime la fecha']],
        [{ kind: 'newConversation' }, ['nueva conversacion', 'una nueva conversacion', 'empieza de nuevo', 'olvida esta conversacion', 'termina la conversacion']],
        [{ kind: 'compare' }, ['compara las respuestas', 'para las respuestas', 'compara sus respuestas', 'en que se diferencian']],
        [{ kind: 'repeat' }, ['repite eso', 'repitelo', 'dilo otra vez', 'repite la respuesta']],
      ],
      ask: /^(?:pregunta|preguntale|preguntales)(?: (?:a|la|de))? (.+)$/,
      everyone: /^(?:todos|todo|todas)(?: (.*))?$/,
      debate: /^(?:haz un |empieza un )?debate (?:sobre |si )?(.+)$/,
      about: 'sobre ',
      tellMe: 'Háblame sobre ',
      earlier: new Set(['esto', 'eso', 'lo mismo', 'la misma pregunta']),
      names: {
        local: ['cafe', 'coffeetalk'],
        claude: ['claude', 'claudio'],
        chatgpt: ['profesor', 'chatgpt', 'gpt'],
        gemini: ['gemini', 'geminis'],
      },
    },
  };

  const INTERRUPT_WORDS = new Set([
    'stop', 'be quiet', 'quiet', 'thats enough', 'enough',
    'para', 'callate', 'silencio', 'basta',
  ]);

  function cleanAlias(raw) {
    return fold(normalize(raw)).replace(/\s+/g, '');
  }

  function buildAliases(grammar, extraAssistants, customAliases) {
    const allNames = {};
    for (const [id, list] of Object.entries(grammar.names)) {
      allNames[id] = [...list];
    }
    if (customAliases && typeof customAliases === 'object') {
      for (const [id, raw] of Object.entries(customAliases)) {
        if (!allNames[id]) continue;
        const n = cleanAlias(raw);
        if (n.length >= 2 && !allNames[id].includes(n)) allNames[id].unshift(n);
      }
    }
    if (Array.isArray(extraAssistants)) {
      for (const a of extraAssistants) {
        if (!a || !a.id || !a.name) continue;
        const n = cleanAlias(a.name);
        if (n.length >= 2) allNames['assistant:' + a.id] = [n];
      }
    }
    return allNames;
  }

  function aliasesClash(a, b) {
    if (!a || !b) return false;
    if (a === b) return true;
    const minLen = Math.min(a.length, b.length);
    if (minLen >= 4 && (a.startsWith(b) || b.startsWith(a))) return true;
    if (a.length >= 6 && b.length >= 6 && distance(a, b) <= 1) return true;
    return false;
  }

  /**
   * Validates a custom spoken alias for target ('local' | 'claude' | 'chatgpt' | 'gemini')
   * against all other assistants' built-in and custom aliases (bidirectional clash detection).
   * Returns { ok: true } or { ok: false, error: string }.
   */
  function validateAlias(target, candidate, customAliases = {}, lang = 'en') {
    const trimmed = (candidate || '').trim();
    if (!trimmed) return { ok: true };
    const clean = cleanAlias(trimmed);
    if (clean.length < 2) {
      return { ok: false, error: 'Spoken name must have at least 2 letters.' };
    }
    const g = GRAMMARS[lang === 'es' ? 'es' : 'en'];
    for (const [cmd, list] of g.phrases) {
      if (list.some((p) => cleanAlias(p) === clean)) {
        return { ok: false, error: `"${trimmed}" clashes with a built-in voice command.` };
      }
      void cmd;
    }
    const all = buildAliases(g, [], customAliases);
    const display = { local: 'CoffeeTalk', claude: 'Claude', chatgpt: 'ChatGPT', gemini: 'Gemini' };
    for (const [other, names] of Object.entries(all)) {
      if (other === target) continue;
      if (names.some((existing) => aliasesClash(clean, existing))) {
        return { ok: false, error: `"${trimmed}" is too close to ${display[other] || other}'s spoken name.` };
      }
    }
    return { ok: true };
  }

  function findNamed(text, grammar, extraAssistants, customAliases) {
    const words = text.split(' ').filter(Boolean);
    const allNames = buildAliases(grammar, extraAssistants, customAliases);
    let best = null;
    for (const [id, aliases] of Object.entries(allNames)) {
      for (const alias of aliases) {
        const maxWords = Math.min(4, words.length);
        for (let count = 1; count <= maxWords; count++) {
          const joined = fold(words.slice(0, count).join(''));
          const edits = distance(joined, alias);
          const budget = alias.length >= 6 ? 1 : 0;
          if (edits <= budget) {
            if (!best || edits < best.edits || (edits === best.edits && count > best.count)) {
              best = { id, edits, count };
            }
          }
        }
      }
    }
    if (!best) return null;
    return { target: best.id, remainder: words.slice(best.count).join(' ') };
  }

  function extractQuestion(text, lastQuestion, grammar) {
    const trimmed = (text || '').trim();
    const folded = fold(trimmed);
    const hasAbout = folded.startsWith(grammar.about);
    const topic = hasAbout ? trimmed.slice(grammar.about.length).trim() : trimmed;
    const topicFold = fold(topic);
    if (!topic || topicFold === grammar.about.trim()) return null;
    if (grammar.earlier.has(topicFold)) return lastQuestion || null;
    return hasAbout ? grammar.tellMe + topic : topic;
  }

  /**
   * Parses a spoken utterance into a structured voice command (EN or ES, auto-checking active language first).
   * Returns an object with `kind`: stopListening | time | date | newConversation | repeat | compare |
   * speakMode | debate | askEveryone | ask | question | unknown.
   */
  function route(spoken, { lastQuestion = null, lang = 'en', assistants = [], aliases = null } = {}) {
    const original = normalize(spoken);
    const text = fold(original);
    if (!text) return { kind: 'unknown' };

    const langs = lang === 'es' ? ['es', 'en'] : ['en', 'es'];
    for (const code of langs) {
      const g = GRAMMARS[code];
      for (const [cmd, list] of g.phrases) {
        if (list.includes(text)) return { ...cmd, lang: code };
      }
      const dm = text.match(g.debate);
      if (dm && dm[1]) {
        return { kind: 'debate', topic: original.slice(original.length - dm[1].length).trim(), lang: code };
      }
      const am = text.match(g.ask);
      if (am && am[1]) {
        const asked = am[1];
        const rest = original.slice(original.length - asked.length);
        const em = asked.match(g.everyone);
        if (em) {
          const tail = em[1] ? rest.slice(rest.length - em[1].length) : '';
          const q = extractQuestion(tail, lastQuestion, g);
          return q ? { kind: 'askEveryone', question: q, lang: code } : { kind: 'unknown' };
        }
        const named = findNamed(rest, g, assistants, aliases);
        if (named) {
          const q = extractQuestion(named.remainder, lastQuestion, g) || '';
          return { kind: 'ask', target: named.target, question: q, lang: code };
        }
      }
    }
    return { kind: 'question', text: original };
  }

  /** Checks whether a phrase is a voice interruption command (used when headphones are connected). */
  function isInterrupt(spoken) {
    const text = fold(normalize(spoken));
    if (!text) return false;
    if (INTERRUPT_WORDS.has(text)) return true;
    for (const stop of INTERRUPT_WORDS) {
      if (text.endsWith(' ' + stop)) return true;
    }
    return false;
  }

  /** Formats the current local time or date for offline voice replies. */
  function localTimeDate(kind, lang = 'en', now = new Date()) {
    const locale = lang === 'es' ? 'es' : lang === 'fr' ? 'fr' : lang === 'de' ? 'de' : lang === 'no' ? 'nb' : 'en-US';
    if (kind === 'time') {
      const formatted = new Intl.DateTimeFormat(locale, { hour: 'numeric', minute: '2-digit' }).format(now);
      return lang === 'es' ? `Son las ${formatted}.` : `It's ${formatted}.`;
    }
    const formatted = new Intl.DateTimeFormat(locale, { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' }).format(now);
    return lang === 'es' ? `Hoy es ${formatted}.` : `Today is ${formatted}.`;
  }

  return { route, isInterrupt, localTimeDate, validateAlias, normalize, fold, distance };
});
