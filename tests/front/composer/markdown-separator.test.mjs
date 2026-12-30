
import { fileURLToPath } from 'node:url';

const { isSeparator } = await import(fileURLToPath(new URL(
  '../../../web/js/composer/markdown-pure.ts', import.meta.url)));

const oui = ['---', '***', '___', '----------', '- - -', '* * *', '_ _ _', '   ---', '---  '];
const non = ['--', '**', '-- -x', '    ---', '---x', '-*-', '- texte', '**gras**',
  '|---|---|', '---|---', ':---', 'a ---', ''];
let echecs = 0;
for (const l of oui) if (!isSeparator(l)) { echecs++; console.error(`FAIL: "${l}" should be a separator`); }
for (const l of non) if (isSeparator(l)) { echecs++; console.error(`FAIL: "${l}" should not be a separator`); }
console.log(echecs ? `RED — ${echecs} failure(s)` : `GREEN — ${oui.length + non.length} cases`);
if (echecs) throw new Error(`${echecs} failure(s)`);
