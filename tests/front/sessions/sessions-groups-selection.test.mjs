// Pure unit tests: the Sessions screen — "Tout sélectionner" on the visible list and
// per group, grouping by machine, memory of the folded groups (sessions-pure.js — no
// import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/sessions/sessions-groups-selection.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/sessions/sessions-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const s = (id, machine, extra) => ({ id, machine, ...extra });
const ids = (l) => l.map((x) => x.id);
const tout = () => true;

// -- grouping by machine ------------------------------------------------------------

cas('groups by machine: alphabetical machine order, received order kept inside the group', () => {
  const r = P.groupByMachine([s(1, 'thinkpad'), s(2, 'demo'), s(3, 'thinkpad'), s(4, 'demo')]);
  assert.deepEqual(r.map((g) => g.titre), ['demo', 'thinkpad']);
  assert.deepEqual(ids(r[0].lignes), [2, 4]);
  assert.deepEqual(ids(r[1].lignes), [1, 3]);
});

cas('groups: the key is stable and prefixed, distinct from the title', () => {
  const r = P.groupByMachine([s(1, 'demo')]);
  assert.equal(r[0].cle, 'poste:demo');
});

cas('groups: a session without machine goes into "sans poste", last', () => {
  const r = P.groupByMachine([s(1, null), s(2, 'zeta'), s(3, '')]);
  assert.deepEqual(r.map((g) => g.titre), ['zeta', 'sans poste']);
  assert.deepEqual(ids(r[1].lignes), [1, 3]);
});

cas('groups: empty or missing list -> no group', () => {
  assert.deepEqual(P.groupByMachine([]), []);
  assert.deepEqual(P.groupByMachine(null), []);
});

cas('regroup only with several machines', () => {
  assert.equal(P.regroup([s(1, 'a'), s(2, 'a')]), false);
  assert.equal(P.regroup([s(1, 'a'), s(2, 'b')]), true);
  assert.equal(P.regroup([]), false);
});

cas('a session machine in group: the counts of each group', () => {
  const r = P.groupByMachine([s(1, 'a'), s(2, 'a'), s(3, 'b')]);
  assert.deepEqual(r.map((g) => g.lignes.length), [2, 1]);
});

// -- selection -------------------------------------------------------------------------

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
  const gs = P.groupByMachine([s(1, 'a'), s(3, 'b')]);
  const r = P.toggleSelection(gs[0].lignes, new Set(), tout);
  assert.deepEqual([...r], [1]);
});

// -- memory of the folded groups -------------------------------------------------------

cas('folds: tolerant reading (empty, unreadable, wrong type)', () => {
  assert.deepEqual([...P.readFolds(null)], []);
  assert.deepEqual([...P.readFolds('')], []);
  assert.deepEqual([...P.readFolds('{pas du json')], []);
  assert.deepEqual([...P.readFolds('{"a":1}')], []);
  assert.deepEqual([...P.readFolds('["poste:a", 3, "poste:b"]')], ['poste:a', 'poste:b']);
});

cas('folds: write then read returns the same set, stable order', () => {
  const t = P.writtenFolds(new Set(['poste:b', 'poste:a']));
  assert.equal(t, '["poste:a","poste:b"]');
  assert.deepEqual([...P.readFolds(t)].sort(), ['poste:a', 'poste:b']);
});

cas('folds: collapse adds, open removes, on a copy', () => {
  const a = new Set(['poste:a']);
  const b = P.withFold(a, 'poste:b', false);
  assert.deepEqual([...b].sort(), ['poste:a', 'poste:b']);
  assert.deepEqual([...a], ['poste:a']);
  assert.deepEqual([...P.withFold(b, 'poste:a', true)], ['poste:b']);
});

cas('folds: a group is open by default', () => {
  assert.equal(P.isOpen(new Set(), 'poste:a'), true);
  assert.equal(P.isOpen(new Set(['poste:a']), 'poste:a'), false);
});

console.log(`${n - echecs}/${n} cas passent`);
process.exit(echecs ? 1 : 0);
