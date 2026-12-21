// Pure unit tests: a ticked repository absent from disk — its box (greyed,
// untickable, the reason said), its place in the group, the summary and the label of
// the card, a server that does not say `manquant`, and the 409 `depot_manquant` said
// plainly (machines-pure.js: neither DOM nor network).
//
// COMMAND (from the repository root):
//   node --test tests/front/machines/missing-repositories.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

const depot = (x) => ({ key: 'c:\\sources\\a', path: 'C:\\Sources\\a', name: 'a',
  tools: ['claude-code'], state: 'confirmed', checked: true, under_root: null, declared: true, ...x });
const manquant = (x) => depot({ tools: [], declared: false, missing: true, ...x });

test('checkbox: a missing repository stays checked, unchecking removes it, reason stated', () => {
  const c = P.repoSlot(manquant({ key: 'c:\\sources\\trading', path: 'c:\\sources\\trading', name: 'trading' }), []);
  assert.equal(c.coche, true);
  assert.equal(c.vers, 'excluded');
  assert.equal(c.classe, 'manquant');
  assert.equal(c.etiquette, null);
  assert.equal(c.note, 'absent du disque à la dernière découverte — décocher le retire');
  assert.match(c.aide, /Odea refuse d’y lancer/);
  assert.match(c.aide, /il revient s’il réapparaît/);
});

test('checkbox: without `manquant` (older server), previous display', () => {
  const c = P.repoSlot(depot({ tools: [], declared: false }), []);
  assert.equal(c.classe, 'exclu');
  assert.deepEqual(c.etiquette, ['plus déclaré', 'faint']);
  const f = P.repoSlot(manquant({ missing: false }), []);
  assert.equal(f.classe, 'exclu');
  assert.deepEqual(f.etiquette, ['plus déclaré', 'faint']);
});

test('group: a missing repository keeps its place by name, undeclared stays at the end', () => {
  const racines = [{ path: 'C:\\Sources', state: 'confirmed' }];
  const g = P.repoGroups([
    depot({ key: 'c:\\sources\\zeta', name: 'zeta' }),
    manquant({ key: 'c:\\sources\\beta', path: 'c:\\sources\\beta', name: 'beta' }),
    depot({ key: 'c:\\sources\\alpha', name: 'alpha' }),
    depot({ key: 'c:\\sources\\gamma', name: 'gamma', tools: [], declared: false, state: 'excluded', checked: false }),
  ], racines);
  assert.equal(g.length, 1);
  assert.deepEqual(g[0].depots.map((d) => d.name), ['alpha', 'beta', 'zeta', 'gamma']);
});

const err = (body, status = 409) => ({ status, body });
const WHY = 'Lancement refusé : le dépôt c:\\sources\\trading est coché sur demo mais absent de la dernière '
  + 'découverte du poste (effacé ou déplacé ?) : il n\'est plus offert au lancement. Sa case est gardée : '
  + 'il revient s\'il réapparaît.';

test('409 depot_manquant: by chosen repository, in plain language, without question mark', () => {
  const t = P.missingRefusal(err({ error: 'depot_manquant', why: WHY }), { machine: 'demo', repository: 'trading' });
  assert.equal(t, 'Le projet « trading » n’est plus sur le disque de demo : choisir un autre projet. '
    + 'Sa case reste cochée dans Projets ; il reviendra s’il réapparaît.');
  assert.doesNotMatch(t, /\?/);
});

test('409 depot_manquant: by folder, else message key, else "Ce dépôt"', () => {
  assert.match(P.missingRefusal(err({ error: 'depot_manquant', why: WHY }), { machine: 'demo', folder: 'C:\\Sources\\trading\\src' }),
    /^Le projet du dossier C:\\Sources\\trading\\src n’est plus sur le disque de demo : /);
  assert.match(P.missingRefusal(err({ error: 'depot_manquant', why: WHY }), null),
    /^Le projet c:\\sources\\trading n’est plus sur le disque : /);
  assert.match(P.missingRefusal(err({ error: 'depot_manquant' }), {}), /^Ce projet n’est plus sur le disque : /);
});

test('409 depot_manquant: any other refusal returns null', () => {
  assert.equal(P.missingRefusal(err({ error: 'repository_needs_approval', machine: 'demo', key: 'x' }), {}), null);
  assert.equal(P.missingRefusal(err({ error: 'depot_manquant' }, 400), {}), null);
  assert.equal(P.missingRefusal(null, {}), null);
  assert.equal(P.missingRefusal({ status: 409 }, {}), null);
});
