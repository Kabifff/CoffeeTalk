// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// Checks which bits of a reply CoffeeTalk draws as math (app.js, takeMath). Run: node web/tests/math.test.js
'use strict';
const fs = require('fs');
const src = fs.readFileSync(require('path').join(__dirname, '../static/app.js'), 'utf8');
const start = src.indexOf("  const MATH_OPEN = ");
const end = src.indexOf("  function putMath(");
eval(src.slice(start, end).replace(/^  const /gm, 'var ') + '; global.takeMath = takeMath;');
const cases = [
  ['$5 and $10', []],
  ['costs $5, about $5.50 total', []],
  ['price is $3 and $4.', []],
  ['$x$ and $y^2$', ['x', 'y^2']],
  ['`$x$` in code', []],
  ['```\n$$a$$\n```\nthen $b$', ['b']],
  ['\\(a+b\\) and \\[c\\]', ['c!', 'a+b']], // display math is taken out first
  ['$$\n\\frac{1}{2}\n$$', ['\\frac{1}{2}!']],
  ['$ 5$ nope', []],
  ['escaped \\$5 and $x$', ['x']],
  ['US$100 vs $z$', ['z']],
  ['between $1 and $2 (a $3 fee)', []],
  ['inline $a_1 + a_2$ here', ['a_1 + a_2']],
  ['two lines $a\nb$ no', []],
];
let bad = 0;
for (const [input, want] of cases) {
  const got = takeMath(input).maths.map((m) => m.tex + (m.display ? '!' : ''));
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (!ok) { bad++; console.log('FAIL', JSON.stringify(input), '->', JSON.stringify(got), 'want', JSON.stringify(want)); }
}
console.log(bad ? bad + ' failed' : 'all ' + cases.length + ' passed');
process.exitCode = bad ? 1 : 0;
