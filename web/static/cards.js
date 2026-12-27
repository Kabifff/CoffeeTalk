// The opening cards: ideas on the New chat page. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// The ideas that come with CoffeeTalk, and which ones to show; app.js draws them. What a person
// changed is kept with their account (internal/store/cards.go). An idea's id must stay the same
// once released: choices are saved by it. Titles and texts are translated in i18n-strings.js.
'use strict';
(() => {
  const COLORS = [['accent', 'Accent color'], ['river', 'Blue'], ['orange', 'Orange'], ['lilac', 'Purple'], ['magenta', 'Pink'], ['brick', 'Red']];
  const TOPICS = [
    { id: 'food', title: 'Food and coffee', color: 'orange', cards: [
      ['skillet', 'Help me cook', 'Give me a cast iron skillet recipe for a weeknight dinner, with tips for keeping the seasoning happy.'],
      ['pourover', 'Brew better', 'How do I dial in a light roast for pour-over? Walk me through grind, ratio and time.', 'brick'],
      ['fridge', 'Use what’s in the fridge', 'Help me make dinner from what I already have. Ask me what’s in the fridge and pantry, then suggest three meals.'],
      ['meals', 'Plan the week’s meals', 'Plan five easy weeknight dinners that share ingredients, and write the shopping list by store section.'],
    ] },
    { id: 'out', title: 'Weekends and outdoors', color: 'accent', cards: [
      ['weekend', 'Plan a weekend', 'Plan a relaxed fall weekend in Saint Paul with parks, coffee shops and something for kids.'],
      ['camping', 'Pack for camping', 'Make a packing list for a two-night camping trip with a family. Ask me about the season and our gear first.'],
      ['rainy', 'Rainy day ideas', 'Give me ten things to do at home with kids on a rainy day, using things most homes already have.'],
      ['stars', 'Look at the stars', 'What can a beginner find in the night sky without a telescope? Explain how to spot five things.'],
    ] },
    { id: 'learn', title: 'Learn something', color: 'river', cards: [
      ['simple', 'Explain it simply', 'Explain how LoRa mesh radios like Meshtastic pass messages along, in plain words.'],
      ['quiz', 'Quiz me', 'Ask me what I’d like to be quizzed on, then give me ten questions one at a time. Tell me how I did at the end.'],
      ['history', 'A story from history', 'Tell me a true, little-known story from history in about five minutes of reading, and say which parts historians still argue about.'],
      ['plan', 'Learn a new skill', 'I want to learn something new in 30 days. Ask me what it is and how much time I have, then make a day-by-day plan.'],
    ] },
    { id: 'write', title: 'Writing', color: 'lilac', cards: [
      ['invite', 'Write something', 'Write a friendly invitation for a neighborhood radio meetup at a local pizza place.'],
      ['email', 'Answer a tricky email', 'Help me answer a difficult email politely but firmly. Ask me to paste it and tell you what I want to happen.'],
      ['shorter', 'Make it shorter', 'I’ll paste some writing. Make it half as long and easier to read, and keep my own voice.'],
      ['toast', 'Write a toast', 'Help me write a short, warm toast. Ask me who it’s for, what the occasion is, and for one good story.'],
    ] },
    { id: 'lang', title: 'Languages', color: 'magenta', cards: [
      ['norwegian', 'Practice a language', 'Let’s practice Norwegian. Ask me simple questions and gently correct my answers.'],
      ['travel', 'Phrases for a trip', 'Teach me 15 useful phrases for a trip, with how to say them. Ask me where I’m going first.'],
      ['cafe', 'Order at a café', 'Pretend you work at a café and let me order in the language I’m learning. Ask me which one, and keep it easy.'],
      ['words', 'Where words come from', 'Tell me the surprising origins of five everyday words.'],
    ] },
    { id: 'radio', title: 'Radio and computers', color: 'river', cards: [
      ['ham', 'Get into ham radio', 'I’m curious about ham radio. What do I need to get started, and what can I do with the first license?'],
      ['antenna', 'Build an antenna', 'Walk me through building a simple dipole antenna for the 2-meter band, with the lengths and how to test it.'],
      ['script', 'Write a small script', 'Help me write a small script that saves me time on the computer. Ask me what I do over and over, and which system I use.', 'accent'],
      ['fix', 'Fix a computer problem', 'Help me track down a computer problem step by step. Ask me one question at a time and start with the simplest checks.', 'brick'],
    ] },
    { id: 'home', title: 'Home and plans', color: 'brick', cards: [
      ['decide', 'Help me decide', 'Help me make a decision. Ask me about the choices and what matters most to me, then lay out the pros and cons.'],
      ['todo', 'Sort out my to-do list', 'I’ll paste everything on my mind. Turn it into a short list for today, one for this week, and things I can let go.'],
      ['clean', 'Tidy up in an hour', 'I have one hour before guests arrive. Give me a room-by-room cleaning plan with times.'],
      ['repair', 'Fix it myself', 'Help me fix something around the house. Ask me what’s wrong, tell me what tools I need, and say when to call a professional.'],
    ] },
    { id: 'fun', title: 'Just for fun', color: 'magenta', cards: [
      ['adventure', 'Play an adventure', 'Run a text adventure for me in a retro-futuristic city. Describe each scene in a few lines, then ask what I do.'],
      ['bedtime', 'Tell a bedtime story', 'Tell a gentle bedtime story for kids. Ask me for a name, an animal and a place to put in it.', 'lilac'],
      ['riddles', 'Give me riddles', 'Give me three riddles, from easy to hard, one at a time. Offer a hint before you tell me an answer.', 'orange'],
      ['whatif', 'What if?', 'Pick a wild “what if” question about the world and think it through with me, step by step.', 'accent'],
    ] },
  ];
  for (const t of TOPICS) t.cards = t.cards.map(([id, title, text, color]) => ({ id, title, text, color: color || t.color }));

  // What a person chose, with everything filled in. Nothing chosen yet gives the usual settings.
  function settings(s) {
    s = s && !s.locked ? s : {};
    return { change: s.change || 'open', count: s.count ?? 6, tap: s.tap || 'send', own: s.own || [], edited: s.edited || [], off: s.off || [], pins: s.pins || [] };
  }
  // Every card there is, the person's own first. mine marks words they wrote, which aren't translated.
  function all(s) {
    const edited = new Map(s.edited.map((c) => [c.id, c]));
    const off = new Set(s.off);
    return [...s.own.map((c) => ({ ...c, topic: 'own', mine: true, off: !!c.off })),
      ...TOPICS.flatMap((t) => t.cards.map((c) => ({ ...c, ...edited.get(c.id), topic: t.id, mine: edited.has(c.id), off: off.has(c.id) })))];
  }
  function shuffled(list, rand) {
    list = list.slice();
    for (let i = list.length - 1; i > 0; i--) {
      const j = Math.floor(rand() * (i + 1));
      [list[i], list[j]] = [list[j], list[i]];
    }
    return list;
  }
  // The cards to show: the pinned ones, then the ones to keep, then others by chance. The ones to
  // avoid (shown last time) come only when there aren't enough others, and topics are mixed.
  function deal(s, { keep = [], avoid = [], rand = Math.random } = {}) {
    if (!s.count) return [];
    const left = new Map(all(s).filter((c) => !c.off).map((c) => [c.id, c]));
    const out = [];
    const take = (id) => { const c = left.get(id); if (c) { left.delete(id); out.push(c); } };
    s.pins.forEach(take);
    keep.forEach((id) => { if (out.length < s.count) take(id); });
    const old = new Set(avoid);
    const rest = shuffled([...left.values()], rand);
    const topics = new Set(out.map((c) => c.topic));
    for (const list of [rest.filter((c) => !old.has(c.id)), rest.filter((c) => old.has(c.id))]) {
      for (const mixed of [true, false]) {
        for (const c of list) {
          if (out.length >= s.count) return out;
          if (!left.has(c.id) || (mixed && c.topic !== 'own' && topics.has(c.topic))) continue;
          topics.add(c.topic);
          take(c.id);
        }
      }
    }
    return out;
  }

  const api = { COLORS, TOPICS, settings, all, deal };
  if (typeof module !== 'undefined') module.exports = api;
  else window.KPCards = api;
})();
