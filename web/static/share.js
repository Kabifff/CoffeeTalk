// CoffeeTalk: things shared from other apps on the phone. SPDX-License-Identifier: AGPL-3.0-or-later
// The Android app (Shares.kt) hands over what came from another app's Share menu. app.js puts it in
// a chat; this gets it out of the app, and the words out of a web page.
'use strict';
window.KPShare = (() => {
  // Parts of a page that aren't what it's about.
  const NOISE = 'script, style, noscript, template, svg, canvas, iframe, object, form, button, select, textarea, dialog, nav, aside, footer, [hidden], [aria-hidden="true"], [role="navigation"], [role="banner"], [role="complementary"], [role="contentinfo"], [role="dialog"], [role="search"]';
  const BLOCK = new Set('ADDRESS ARTICLE BLOCKQUOTE DD DETAILS DIV DL DT FIGCAPTION FIGURE H1 H2 H3 H4 H5 H6 HEADER HR LI MAIN OL P PRE SECTION SUMMARY TABLE TR UL'.split(' '));
  const words = (el) => el.textContent.replace(/\s+/g, ' ').trim().length;

  // The words of an element, with a line for each paragraph, list item and table row.
  function textOf(root) {
    let out = '';
    const line = () => { if (out && !out.endsWith('\n')) out += '\n'; };
    const walk = (node, pre) => {
      if (node.nodeType === 3) {
        const t = pre ? node.nodeValue : node.nodeValue.replace(/\s+/g, ' ');
        out += !pre && (!out || /\s$/.test(out)) ? t.trimStart() : t;
        return;
      }
      if (node.nodeType !== 1) return;
      const tag = node.tagName.toUpperCase();
      if (tag === 'BR') { out += '\n'; return; }
      const block = BLOCK.has(tag);
      if (block) line();
      if (/^(H[1-6]|P|TABLE|UL|OL|PRE|BLOCKQUOTE)$/.test(tag) && out) out += '\n';
      if (/^H[1-6]$/.test(tag)) out += '#'.repeat(Number(tag[1])) + ' ';
      if (tag === 'LI') out += '- ';
      if ((tag === 'TD' || tag === 'TH') && node.previousElementSibling) out += ' | ';
      for (const kid of node.childNodes) walk(kid, pre || tag === 'PRE');
      if (block) line();
    };
    walk(root, false);
    return out.replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
  }

  // The title and words of a web page. The page is only read: DOMParser runs none of its scripts
  // and loads none of its pictures.
  function readPage(html) {
    const doc = new DOMParser().parseFromString(html, 'text/html');
    const meta = (q) => doc.querySelector(q)?.getAttribute('content')?.trim() || '';
    const title = meta('meta[property="og:title"]') || doc.title.trim() || '';
    doc.querySelectorAll(NOISE).forEach((e) => e.remove());
    const all = words(doc.body);
    // The article, when the page marks one that holds a good part of its words.
    const best = [...doc.querySelectorAll('article, main, [role="main"]')].sort((a, b) => words(b) - words(a))[0];
    return { title, text: textOf(best && words(best) > all * 0.4 ? best : doc.body) };
  }

  // A page's bytes as text, in the alphabet it says it uses.
  function decode(buf, type) {
    const head = new TextDecoder('latin1').decode(buf.slice(0, 4096));
    const name = (/charset=["']?([\w-]+)/i.exec(type) || /<meta[^>]+charset=["']?([\w-]+)/i.exec(head) || [])[1] || 'utf-8';
    try { return new TextDecoder(name).decode(buf); } catch (_) { return new TextDecoder().decode(buf); }
  }

  const get = async (src) => {
    const r = await fetch(src);
    if (!r.ok) throw new Error('gone');
    return r;
  };
  // A shared file, as if it had been picked with the attach button.
  const file = async (item) => new File([await (await get(item.src)).blob()], item.name, { type: item.type });
  // A shared web page as { title, text }, or null when there's little to read, as on pages that
  // need signing in or are drawn by scripts.
  async function page(item) {
    if (!item.src) return null;
    const p = readPage(decode(await (await get(item.src)).arrayBuffer(), item.type));
    return p.text.length < 200 ? null : { title: p.title || item.name, text: p.text };
  }
  return { file, page, readPage, decode };
})();
