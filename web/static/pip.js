// CoffeeTalk Pip companion: atomic-age animated mascot with 9 moods, reduced motion, and screen-reader labels.
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
'use strict';
window.KPPip = (() => {
  const NS = 'http://www.w3.org/2000/svg';
  const MOODS = {
    sleeping:  'Pip is sleeping',
    paused:    'Pip is paused',
    listening: 'Pip is listening',
    wake:      'Pip heard you',
    thinking:  'Pip is thinking',
    speaking:  'Pip is speaking',
    happy:     'Pip is happy',
    trouble:   'Pip ran into a problem',
    offline:   'Pip is offline',
  };

  function el(tag, attrs = {}) {
    const node = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, String(v));
    return node;
  }

  function reducedMotion() {
    return localStorage.getItem('kp_stillPip') === '1' ||
      (typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  /**
   * Builds an interactive or display Pip SVG element in the 108x108 icon coordinate space,
   * styled with CoffeeTalk's atomic-age colors (CSS variables).
   * Returns { svg, setMood(mood), setStill(on), setLevel(lvl) }.
   */
  function create({ mood = 'listening', size = 180, still = reducedMotion() } = {}) {
    const svg = el('svg', {
      viewBox: '0 0 108 108',
      width: size,
      height: size,
      role: 'img',
      class: 'pip-face',
      'aria-label': MOODS[mood] || MOODS.listening,
    });
    svg.dataset.mood = mood;
    if (still) svg.dataset.still = '1';

    // Outer atomic starburst halo (reacts subtly to mic level when listening)
    const halo = el('circle', { class: 'pip-halo', cx: 54, cy: 56, r: 47 });
    // Astronaut helmet (warm faded enamel) & deep atomic-teal visor
    const helmet = el('rect', { class: 'pip-helmet', x: 20, y: 12, width: 68, height: 88, rx: 34, ry: 34 });
    const visor = el('rect', { class: 'pip-visor', x: 25, y: 20, width: 58, height: 68, rx: 27, ry: 27 });

    // Antenna star group (pulses, spins while thinking, droops when sleeping/paused)
    const starWrap = el('g', { class: 'pip-star-wrap' });
    const star = el('path', {
      class: 'pip-star',
      d: 'M54 7 L58 20 L71 24 L58 28 L54 41 L50 28 L37 24 L50 20 Z',
    });
    starWrap.append(star);

    // Dynamic facial expression container
    const face = el('g', { class: 'pip-features' });
    svg.append(halo, helmet, visor, face, starWrap);

    let happyTimer = null;

    function drawFace(m) {
      face.replaceChildren();
      const eyeXs = [43, 65];
      if (m === 'sleeping' || m === 'paused' || m === 'offline') {
        eyeXs.forEach((x) => face.append(el('line', { class: 'pip-stroke', x1: x - 6, y1: 55, x2: x + 6, y2: 55 })));
      } else if (m === 'trouble') {
        face.append(
          el('line', { class: 'pip-stroke', x1: 37, y1: 55, x2: 49, y2: 50 }),
          el('line', { class: 'pip-stroke', x1: 71, y1: 55, x2: 59, y2: 50 }),
        );
      } else if (m === 'wake') {
        eyeXs.forEach((x) => face.append(el('circle', { class: 'pip-fill', cx: x, cy: 53, r: 6 })));
      } else if (m === 'thinking') {
        const g = el('g', { class: 'pip-glance' });
        eyeXs.forEach((x) => g.append(el('circle', { class: 'pip-fill', cx: x, cy: 50, r: 4 })));
        face.append(g);
      } else if (m === 'happy') {
        eyeXs.forEach((x) => face.append(el('path', { class: 'pip-stroke', d: `M${x - 7.5} 56 A7.5 7.5 0 0 1 ${x + 7.5} 56` })));
      } else {
        // listening & speaking: cheerful curved eyes with gentle blink class
        const g = el('g', { class: 'pip-eyes-blink' });
        eyeXs.forEach((x) => g.append(el('path', { class: 'pip-stroke', d: `M${x - 7} 55 A7 6 0 0 1 ${x + 7} 55` })));
        face.append(g);
      }

      if (m === 'speaking') {
        face.append(el('ellipse', { class: 'pip-fill pip-mouth-speak', cx: 54, cy: 72, rx: 6, ry: 5 }));
      } else if (m === 'happy') {
        face.append(el('path', { class: 'pip-stroke', d: 'M44 68 A10 7 0 0 0 64 68' }));
      } else if (m === 'trouble') {
        face.append(el('path', { class: 'pip-stroke', d: 'M47 75 A7 5 0 0 1 61 75' }));
      } else if (m === 'wake') {
        face.append(el('circle', { class: 'pip-fill', cx: 54, cy: 71, r: 3.5 }));
      } else if (m === 'thinking') {
        [0, 1, 2].forEach((i) => face.append(el('circle', {
          class: `pip-fill pip-dot pip-dot-${i}`,
          cx: 46 + 8 * i,
          cy: 71,
          r: 2.5,
        })));
      } else if (m === 'offline') {
        face.append(el('line', { class: 'pip-stroke', x1: 49, y1: 71, x2: 59, y2: 71 }));
      }
    }

    drawFace(mood);

    function setMood(next, { autoRevert = true } = {}) {
      if (happyTimer) { clearTimeout(happyTimer); happyTimer = null; }
      const m = MOODS[next] ? next : 'listening';
      svg.dataset.mood = m;
      svg.setAttribute('aria-label', MOODS[m]);
      drawFace(m);
      if (m === 'happy' && autoRevert) {
        happyTimer = setTimeout(() => {
          if (svg.dataset.mood === 'happy') setMood('listening', { autoRevert: false });
        }, 3000);
      }
    }

    function setStill(on) {
      if (on) svg.dataset.still = '1';
      else delete svg.dataset.still;
    }

    function setLevel(lvl) {
      svg.style.setProperty('--lvl', Math.max(0, Math.min(1, Number(lvl) || 0)).toFixed(2));
    }

    function destroy() {
      if (happyTimer) { clearTimeout(happyTimer); happyTimer = null; }
    }

    return { svg, setMood, setStill, setLevel, destroy };
  }

  return { MOODS, create, reducedMotion };
})();
