// CoffeeTalk interface languages. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// The interface is written in English. Text in other languages comes from i18n-strings.js, keyed
// by the English text. Plain text is translated as it appears on screen (a MutationObserver), so
// the app's code stays in English; text with values in it goes through KPI18N.t('… {0} …', value).
// What people and models write is never translated.
'use strict';
(() => {
  const LANGS = [['en', 'English'], ['es', 'Español'], ['fr', 'Français'], ['no', 'Norsk'], ['de', 'Deutsch']];
  const INDEX = { es: 0, fr: 1, no: 2, de: 3 };
  const LOCALE = { en: 'en', es: 'es', fr: 'fr', no: 'nb-NO', de: 'de' };

  function detect() {
    const saved = localStorage.getItem('kp_lang');
    if (saved && LANGS.some(([c]) => c === saved)) return saved;
    for (const l of navigator.languages || [navigator.language || 'en']) {
      const c = String(l).toLowerCase().split('-')[0];
      if (c === 'nb' || c === 'nn' || c === 'no') return 'no';
      if (INDEX[c] !== undefined || c === 'en') return c;
    }
    return 'en';
  }
  const lang = detect();
  const col = INDEX[lang];
  const strings = window.KP_STRINGS || {};
  document.documentElement.lang = lang === 'no' ? 'nb' : lang;

  function lookup(text) {
    if (col === undefined) return null;
    const row = strings[text];
    return row && row[col] ? row[col] : null;
  }
  // t('Shared by {0}', name): the translation with the values filled in.
  function t(text, ...vals) {
    const out = lookup(text) || text;
    return vals.length ? out.replace(/\{(\d)\}/g, (_, i) => (vals[i] === undefined ? '' : vals[i])) : out;
  }

  // Where text is someone's own words, a model's reply, a name, or code: leave it alone.
  const SKIP = '.md, .msg.user .bubble, .thinking, pre, code, textarea, [contenteditable], .chat-item .t, .topbar .title, .code-box, .mono, [translate="no"], .model-card h3, .maker, .tool-name, .report-text';
  const ATTRS = ['placeholder', 'title', 'aria-label'];
  // Labels and hints on text boxes are the app's own, even though what is typed in them is not.
  const ATTR_SKIP = '.md, .msg.user .bubble, .thinking, .report-text, [translate="no"]';

  function swap(text) {
    const core = text.trim();
    if (!core || core.length > 600) return null;
    const tr = lookup(core);
    if (!tr) return null;
    const lead = text.slice(0, text.indexOf(core)), trail = text.slice(text.indexOf(core) + core.length);
    return lead + tr + trail;
  }
  function translateNode(root) {
    if (root.nodeType === 3) {
      const el = root.parentElement;
      if (!el || el.closest(SKIP)) return;
      const out = swap(root.data);
      if (out !== null && out !== root.data) root.data = out;
      return;
    }
    if (root.nodeType !== 1) return;
    if (root.closest(SKIP)) {
      if (!root.closest(ATTR_SKIP)) {
        if (root.matches('textarea, input')) translateAttrs(root);
        root.querySelectorAll('textarea, input').forEach(translateAttrs);
      }
      return;
    }
    translateAttrs(root);
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => {
        if (n.nodeType !== 1 || !n.matches(SKIP)) return NodeFilter.FILTER_ACCEPT;
        if (n.matches('textarea, input') && !n.closest(ATTR_SKIP)) translateAttrs(n);
        return NodeFilter.FILTER_REJECT;
      },
    });
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (n.nodeType === 1) { translateAttrs(n); continue; }
      const out = swap(n.data);
      if (out !== null && out !== n.data) n.data = out;
    }
  }
  function translateAttrs(el) {
    for (const a of ATTRS) {
      const v = el.getAttribute(a);
      if (!v) continue;
      const out = swap(v);
      if (out !== null && out !== v) el.setAttribute(a, out);
    }
  }

  if (col !== undefined) {
    const start = () => {
      translateNode(document.body);
      new MutationObserver((records) => {
        for (const r of records) {
          if (r.type === 'attributes') { if (!r.target.closest(ATTR_SKIP) && (!r.target.closest(SKIP) || r.target.matches('textarea, input'))) translateAttrs(r.target); continue; }
          if (r.type === 'characterData') { translateNode(r.target); continue; }
          r.addedNodes.forEach(translateNode);
        }
      }).observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
    };
    if (document.body) start(); else document.addEventListener('DOMContentLoaded', start);
  }

  window.KPI18N = {
    lang, locale: LOCALE[lang], languages: LANGS, t,
    setLang(code) {
      localStorage.setItem('kp_lang', code);
      // The Android app's own screens follow too, when it supports it.
      try { window.KaffepratApp?.setLanguage?.(code); } catch (_) { /* older app */ }
      location.reload();
    },
  };
})();
