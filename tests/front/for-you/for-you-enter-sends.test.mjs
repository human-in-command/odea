// Pure unit test: on the phone, Enter in the text field of a "Pour toi" card inserts
// a line break; on desktop it sends, except with Shift (unchanged).
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-enter-sends.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/for-you/for-you-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

cas('on desktop, Enter sends; Shift+Enter does not', () => {
  assert.equal(P.enterSends('Enter', false, false), true);
  assert.equal(P.enterSends('Enter', true, false), false);
});

cas('a held Enter key does not send', () => {
  assert.equal(P.enterSends('Enter', false, false, true), false);
});

cas('on a phone, Enter never sends', () => {
  assert.equal(P.enterSends('Enter', false, true), false);
  assert.equal(P.enterSends('Enter', true, true), false);
});

cas('another key does not send', () => {
  assert.equal(P.enterSends('a', false, false), false);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
