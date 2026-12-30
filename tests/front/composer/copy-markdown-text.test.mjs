
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const M = await import(fileURLToPath(new URL('../../../web/js/composer/markdown-pure.ts', import.meta.url)));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

cas('a code block is copied verbatim, including spaces and blank lines', () => {
  assert.equal(M.closingContent(['  Wi-Fi : a$b`c', '', 'fin  ']), '  Wi-Fi : a$b`c\n\nfin  ');
});
cas('only the trailing empty newline is dropped', () => {
  assert.equal(M.closingContent(['x', '']), 'x');
  assert.equal(M.closingContent([]), '');
});
cas('message text: Markdown source, nothing for a secret or empty message', () => {
  assert.equal(M.textToCopy({}, '**gras**\n```\ncode\n```'), '**gras**\n```\ncode\n```');
  assert.equal(M.textToCopy({ secret: { id: 1 } }, 'masqué'), '');
  assert.equal(M.textToCopy({ deleted: true }, 'x'), '');
  assert.equal(M.textToCopy({}, '  \n'), '');
  assert.equal(M.textToCopy({}, null), '');
});

console.log(`${n - echecs}/${n} cases pass`);
if (echecs) throw new Error(`${echecs} failure(s)`);
