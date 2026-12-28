
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.ts', import.meta.url)));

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
