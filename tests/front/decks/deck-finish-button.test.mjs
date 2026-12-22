// Pure unit tests: "I'm done" is always available in a review deck to decide. As
// long as blocks remain without a decision, it shows discreetly (secondary button,
// "N without decision" next to it); once everything is decided — a block commented by
// a human counts as handled, an archived block no longer holds — it takes the shape
// of the large button, as from the start for a review deck to read. It replaces the
// former rule (the button hidden as long as something remained to see), which the
// human reversed: they comment instead of deciding and had no action left to say
// they were done. The screen (decks/decks-screen.js) sets the button from `doneForm`;
// the phone menu keeps its own, whatever the rule.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-finish-button.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let T;
try { T = await import(js('decks/decks-pure.js')); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const trancher = { nature: 'decide' };
const texte = (id, status, plus = {}) => ({ id, type: 'text', status, ...plus });
const humain = { author: { agent_type: 'human' } };

cas('to decide: always available, discreet while blocks remain undecided', () => {
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'to_review')]), { shape: 'discret', remaining: 1 });
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'kept'), texte(2, 'to_review')]),
    { shape: 'discret', remaining: 1 });
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'to_review'), texte(2, 'to_review'), texte(3, 'discarded')]),
    { shape: 'discret', remaining: 2 });
});

cas('to decide: everything is decided, large primary button', () => {
  assert.deepEqual(T.doneForm(trancher,
    [texte(1, 'kept'), texte(2, 'to_redo'), { id: 3, type: 'attachment', status: 'discarded' }]),
    { shape: 'grand', remaining: 0 });
});

cas('to decide: a status outside choices counts as decided', () => {
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'inconnu')]), { shape: 'grand', remaining: 0 });
});

cas('to decide: a block commented by a human counts as decided, not by an agent remark', () => {
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'to_review', { remarks: [humain] })]),
    { shape: 'grand', remaining: 0 });
  assert.deepEqual(T.doneForm(trancher,
    [texte(1, 'to_review', { remarks: [{ author: { agent_type: 'claude-code' } }] })]),
    { shape: 'discret', remaining: 1 });
});

cas('to decide: archived blocks no longer hold back the button', () => {
  assert.deepEqual(T.doneForm(trancher, [texte(1, 'kept'), texte(2, 'to_review', { archived: true })]),
    { shape: 'grand', remaining: 0 });
});

cas('to decide: section headers have nothing to decide', () => {
  assert.deepEqual(T.doneForm(trancher,
    [{ id: 1, type: 'text', content: '## Partie', heading_only: true, status: null }, texte(2, 'discarded')]),
    { shape: 'grand', remaining: 0 });
});

cas('to decide, still empty: nothing to decide, large button', () => {
  assert.deepEqual(T.doneForm(trancher, []), { shape: 'grand', remaining: 0 });
});

cas('to read: large button from the start, even if a block lingers, without undecided count', () => {
  assert.deepEqual(T.doneForm({ nature: 'read' }, [texte(1, 'to_review')]),
    { shape: 'grand', remaining: 0 });
  assert.deepEqual(T.doneForm({ nature: 'read' }, []), { shape: 'grand', remaining: 0 });
  // a text without nature (older server) is a document to read
  assert.deepEqual(T.doneForm({ genre: 'texte' }, [texte(1, 'to_review')]),
    { shape: 'grand', remaining: 0 });
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
