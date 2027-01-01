import assert from 'node:assert/strict';
import { test } from 'node:test';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { ceilingLine, held, shapeLine, teamCeiling } from '../../../web/js/structures/structure-totals-pure.ts';
import { EXAMPLE } from './structure-example.mjs';

const seat = (key, heldBy, more = {}) => ({ key, held_by: heldBy, ...more });
const french = (body) => () => {
  setAppLanguage('fr');
  try { body(); } finally { setAppLanguage('en'); }
};

test('the most agents of a team is not the sum of the holders: the sessions under a seat cap it', () => {
  assert.equal(teamCeiling(EXAMPLE.structure.plan), 10);
});

test('a seat without limit is bounded by a limit above it, and stays without limit otherwise', () => {
  assert.equal(teamCeiling({ seats: [seat('lead', 1, { sessions_under: 5 }), seat('desk', 'unlimited', { above: 'lead' })] }), 6);
  assert.equal(teamCeiling({ seats: [seat('lead', 1), seat('desk', 'unlimited', { above: 'lead' })] }), Infinity);
  assert.equal(teamCeiling({ seats: [seat('lead', 'unlimited', { sessions_under: 0 })] }), Infinity);
});

test('a plan whose seats sit above each other is still counted', () => {
  assert.equal(teamCeiling({ seats: [seat('one', 1, { above: 'two' }), seat('two', 1, { above: 'one' })] }), 0);
});

test('the totals say each team, all of them, and what the plan is made of', french(() => {
  assert.equal(ceilingLine(10, 2), '10 agents au plus par équipe · 20 pour les 2 équipes');
  assert.equal(ceilingLine(10, 0), '10 agents au plus par équipe');
  assert.equal(ceilingLine(Infinity, 2), 'Agents par équipe : sans limite');
  assert.equal(shapeLine(EXAMPLE.structure.plan), '6 postes · 9 fils stables · 1 fil temporaire');
  assert.equal(held('7 agents en poste', 10, 3, 3), '7 agents en poste, 10 au plus');
  assert.equal(held('7 agents en poste', Infinity, 3, 3), '7 agents en poste, sans limite');
}));

test('a team is lent the ceiling of the shown plan only when it follows it and nothing is unsaved', french(() => {
  assert.equal(held('7 agents en poste', 10, 2, 3), '7 agents en poste');
  assert.equal(held('7 agents en poste', 10, 3, null), '7 agents en poste');
}));
