
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/sessions/sessions-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const s = (id, machine, extra) => ({ id, machine, ...extra });
const ids = (l) => l.map((x) => x.id);
const tout = () => true;

const cochableImpair = (x) => x.id % 2 === 1;

cas('selection state: none / partial / all, on checkable ones only', () => {
  const l = [s(1, 'a'), s(2, 'a'), s(3, 'a'), s(5, 'a')];
  assert.deepEqual(P.selectionState(l, new Set(), cochableImpair),
    { cochables: 3, cochees: 0, etat: 'aucune' });
  assert.deepEqual(P.selectionState(l, new Set([1]), cochableImpair),
    { cochables: 3, cochees: 1, etat: 'partielle' });
  assert.deepEqual(P.selectionState(l, new Set([1, 3, 5]), cochableImpair),
    { cochables: 3, cochees: 3, etat: 'toutes' });
});

cas('state: a selection outside the visible list does not count', () => {
  const r = P.selectionState([s(1, 'a'), s(3, 'a')], new Set([1, 99]), tout);
  assert.equal(r.cochees, 1);
  assert.equal(r.etat, 'partielle');
});

cas('state: nothing checkable -> none, checkbox to disable', () => {
  const r = P.selectionState([s(2, 'a')], new Set(), cochableImpair);
  assert.deepEqual(r, { cochables: 0, cochees: 0, etat: 'aucune' });
});

cas('toggle: not all checked -> check all visible checkable ones', () => {
  const r = P.toggleSelection([s(1, 'a'), s(2, 'a'), s(3, 'a')], new Set([7]), cochableImpair);
  assert.deepEqual([...r].sort(), [1, 3, 7]);
});

cas('toggle: all checked -> uncheck those in the list, not the others', () => {
  const r = P.toggleSelection([s(1, 'a'), s(3, 'a')], new Set([1, 3, 7]), cochableImpair);
  assert.deepEqual([...r], [7]);
});

cas('toggle: partial state -> complete', () => {
  const r = P.toggleSelection([s(1, 'a'), s(3, 'a')], new Set([1]), tout);
  assert.deepEqual([...r].sort(), [1, 3]);
});

cas('toggle: does not mutate the received set', () => {
  const avant = new Set([1]);
  P.toggleSelection([s(1, 'a'), s(3, 'a')], avant, tout);
  assert.deepEqual([...avant], [1]);
});

cas('toggle: nothing checkable -> selection unchanged', () => {
  const r = P.toggleSelection([s(2, 'a')], new Set([7]), cochableImpair);
  assert.deepEqual([...r], [7]);
});

cas('toggling one group does not affect other groups', () => {
  const r = P.toggleSelection([s(1, 'a')], new Set(), tout);
  assert.deepEqual([...r], [1]);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) throw new Error(`${echecs} failure(s)`);
