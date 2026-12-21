// the order of the offered tools (that of the server) and the default choice, which
// is never a deprecated tool. Pure logic of machines-pure.js — neither DOM nor
// network.
//
// COMMAND (from the repository root):
//   node tests/front/machines/spawn-tool-order.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

const refs = [
  { machine: 'host', tool: 'claude-code', deprecated: false, niveau: 6 },
  { machine: 'host', tool: 'cursor-agent', deprecated: false, niveau: 6 },
  { machine: 'host', tool: 'zcode', deprecated: false, niveau: 4 },
  { machine: 'host', tool: 'cursor-ide', deprecated: true, niveau: 0 },
];

test('server order is preserved, even when a deprecated tool comes first', () => {
  const vus = ['cursor-ide', 'zcode', 'cursor-agent', 'claude-code', 'codex'];
  assert.deepEqual(P.toolOrder(vus, refs),
    ['claude-code', 'cursor-agent', 'zcode', 'cursor-ide', 'codex']);
});

test('another machine does not mix its order', () => {
  const r = [...refs, { machine: 'nomade', tool: 'cursor-agent', deprecated: false, niveau: 6 },
    { machine: 'nomade', tool: 'cursor-ide', deprecated: true, niveau: 0 }];
  assert.deepEqual(P.toolOrder(['cursor-ide', 'cursor-agent'], r.filter((o) => o.machine === 'nomade')),
    ['cursor-agent', 'cursor-ide']);
});

test('default choice: first non-deprecated tool', () => {
  const outils = ['claude-code', 'cursor-agent', 'cursor-ide'];
  assert.equal(P.defaultToolChoice(outils, { deprecies: ['cursor-ide'] }), 'claude-code');
});

test('default choice: leading deprecated tool is skipped', () => {
  assert.equal(P.defaultToolChoice(
    ['cursor-ide', 'cursor-agent'], { deprecies: new Set(['cursor-ide']) }), 'cursor-agent');
});

test('default choice: an already-selected deprecated tool is preserved', () => {
  assert.equal(P.defaultToolChoice(
    ['claude-code', 'cursor-ide'], { deprecies: ['cursor-ide'], garder: 'cursor-ide' }), 'cursor-ide');
});

test('default choice: lone deprecated tool remains the choice', () => {
  assert.equal(P.defaultToolChoice(['cursor-ide'], { deprecies: ['cursor-ide'] }), 'cursor-ide');
});

test('default choice: forbidden tool does not win, even if the only non-deprecated one', () => {
  assert.equal(P.defaultToolChoice(
    ['cursor-agent', 'cursor-ide'],
    { deprecies: ['cursor-ide'], interdits: ['cursor-agent'] }), 'cursor-ide');
});

test('label: deprecated tag only when server says deprecated', () => {
  assert.equal(P.toolLabel('cursor-ide', true), 'cursor-ide — déprécié');
  assert.equal(P.toolLabel('cursor-agent', false), 'cursor-agent');
  assert.equal(P.deprecatedMark(), 'déprécié');
});

test('machine: inventory-only tool keeps its place, deprecated stays after', () => {
  const installations = [{ tool: 'cursor-agent' }, { tool: 'cursor-ide' }];
  const inventaire = [{ tool: 'cursor-agent' }, { tool: 'zcode' }, { tool: 'cursor-ide' }];
  const sessions = [{ tool: 'codex' }, { tool: 'cursor-ide' }];
  assert.deepEqual(P.toolsInOrder(installations, inventaire, sessions),
    ['cursor-agent', 'zcode', 'cursor-ide', 'codex']);
});
