// Pure unit tests: "choose, then send" — the selection state of a decision card
// (`etatSelection`: a touch selects, Escape cancels, "several choices" ticks; the
// button is named "Envoyer B") and the title of a question, which no longer raises a
// finished sentence like "Le problème : …".
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-choose-and-send.test.mjs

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

// -- the selection state ("choose, then send") ----------------------------------

cas('tapping an option selects it alone and names the button', () => {
  assert.deepEqual(P.selectionState({ coches: [], touchee: 1 }),
    { o: [1], libelle: 'Envoyer B' });
  assert.deepEqual(P.selectionState({ coches: [1], touchee: 0 }),
    { o: [0], libelle: 'Envoyer A' });
});

cas('tapping another option changes the choice; tapping the same one clears it', () => {
  assert.deepEqual(P.selectionState({ coches: [1], touchee: 2 }),
    { o: [2], libelle: 'Envoyer C' });
  assert.deepEqual(P.selectionState({ coches: [1], touchee: 1 }),
    { o: [], libelle: 'Envoyer' });
});

cas('Escape clears everything, the button returns to "Envoyer"', () => {
  assert.deepEqual(P.selectionState({ coches: [1], annuler: true }),
    { o: [], libelle: 'Envoyer' });
});

cas('without a gesture, the draft selection is kept as is', () => {
  assert.deepEqual(P.selectionState({ coches: [1] }), { o: [1], libelle: 'Envoyer B' });
  assert.deepEqual(P.selectionState({}), { o: [], libelle: 'Envoyer' });
});

cas('"several choices": tapping checks or unchecks, the button stays "Envoyer"', () => {
  assert.deepEqual(P.selectionState({ coches: [], touchee: 0, multi: true }),
    { o: [0], libelle: 'Envoyer' });
  assert.deepEqual(P.selectionState({ coches: [0], touchee: 2, multi: true }),
    { o: [0, 2], libelle: 'Envoyer' });
  assert.deepEqual(P.selectionState({ coches: [0, 2], touchee: 0, multi: true }),
    { o: [2], libelle: 'Envoyer' });
});

cas('out-of-range indices are ignored', () => {
  assert.deepEqual(P.selectionState({ coches: [1, -1, 9.5] }), { o: [1], libelle: 'Envoyer B' });
});

// -- the title of a question -----------------------------------------------------

const PROBLEME = 'Le problème : le lot du 08/10 a des écarts dans le mail 2 ; '
  + 'ce que ça change : on ne peut pas dire à Alexandre que le mail fait foi '
  + 'tant qu’on n’a pas tranché.';

cas('a finished sentence ("Le problème : …") is no longer a title', () => {
  assert.deepEqual(P.questionTitle(`${PROBLEME}\n\nla suite du corps`),
    { titre: null, corps: `${PROBLEME}\n\nla suite du corps` });
  assert.deepEqual(P.questionTitle(PROBLEME), { titre: null, corps: PROBLEME });
});

cas('a real first line stays a title', () => {
  const t = P.questionTitle('Terminer les sessions ?\n\n**Le problème** : quatre mécanismes.');
  assert.equal(t.titre, 'Terminer les sessions ?');
  assert.equal(t.corps, '**Le problème** : quatre mécanismes.');
  assert.equal(P.questionTitle('Choix du fournisseur\ndétails').titre, 'Choix du fournisseur');
});

cas('a finished sentence followed by a table: all in body, table rendered', () => {
  const t = P.questionTitle(`${PROBLEME}\n\n| a | b |\n|---|---|\n| 1 | 2 |`);
  assert.equal(t.titre, null);
  assert.match(t.corps, /\| a \| b \|/);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
