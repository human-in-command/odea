// Pure unit test: the `---` separator line of the Markdown rendering. The bug: `---`
// was displayed as is in a document.
//
// COMMAND (from the repository root):
//   node tests/front/composer/markdown-separator.test.mjs
//
// isSeparator lives in markdown-pure.js (pure, without DOM).

import { fileURLToPath } from 'node:url';

const { isSeparator } = await import(fileURLToPath(new URL(
  '../../../web/js/composer/markdown-pure.js', import.meta.url)));

const oui = ['---', '***', '___', '----------', '- - -', '* * *', '_ _ _', '   ---', '---  '];
const non = ['--', '**', '-- -x', '    ---', '---x', '-*-', '- texte', '**gras**',
  '|---|---|', '---|---', ':---', 'a ---', ''];
let echecs = 0;
for (const l of oui) if (!isSeparator(l)) { echecs++; console.error(`FAIL: "${l}" should be a separator`); }
for (const l of non) if (isSeparator(l)) { echecs++; console.error(`FAIL: "${l}" should not be a separator`); }
console.log(echecs ? `RED — ${echecs} failure(s)` : `GREEN — ${oui.length + non.length} cases`);
process.exit(echecs ? 1 : 0);
