// the "Lancer" door did not offer ZCode when opening. Before a repository was chosen,
// the "Outil" column only showed the tools of the first machine of the offers
// ("demo", sorted before "host"), which does not have ZCode. Before the
// repository, it now shows the tools of all machines; choosing a tool, then a
// repository, keeps a machine that spawns it. Pure logic of machines-pure.js, neither
// DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/machines/spawn-tool-selection.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

// The observed shape: demo first (the server sorts by machine), without ZCode.
const OFFRES = [
  { machine: 'demo', tool: 'claude-code', repositories: ['demo-control'] },
  { machine: 'demo', tool: 'cursor-agent', repositories: ['demo-control'] },
  { machine: 'host', tool: 'claude-code', repositories: ['demo-ops', 'commun'] },
  { machine: 'host', tool: 'cursor-agent', repositories: ['demo-ops', 'commun'] },
  { machine: 'host', tool: 'zcode', repositories: ['demo-ops', 'commun'] },
  { machine: 'demo', tool: 'claude-code', repositories: ['commun'] },
];
const INDISPOS = [
  { machine: 'demo', tool: 'cursor-ide', reason: 'ne se lance pas' },
  { machine: 'nomade', tool: 'claude-code', reason: 'poste éteint' },
  { machine: 'host', tool: 'cursor-ide', reason: 'ne se lance pas' },
];
const outils = P.repoIndex(OFFRES).outils;

test('proposedTools: without repository, tools from all machines (ZCode included)', () => {
  const r = P.offeredTools({ outils, indispos: INDISPOS, machine: 'demo', sansLieu: true });
  assert.deepEqual(r.lancables, ['claude-code', 'cursor-agent', 'zcode']);
  // A tool spawned elsewhere is not greyed for the breakdown of another machine; a tool
  // that spawns nowhere is, only once.
  assert.deepEqual(r.indispos.map((x) => x.tool), ['cursor-ide']);
});

test('proposedTools: with a repository, only tools from its machine (unchanged)', () => {
  const r = P.offeredTools({ outils, indispos: INDISPOS, machine: 'demo', sansLieu: false });
  assert.deepEqual(r.lancables, ['claude-code', 'cursor-agent']);
  assert.deepEqual(r.indispos.map((x) => x.tool), ['cursor-ide']);
  const s = P.offeredTools({ outils, indispos: INDISPOS, machine: 'host', sansLieu: false });
  assert.deepEqual(s.lancables, ['claude-code', 'cursor-agent', 'zcode']);
});

test('proposedTools: without offers, nothing breaks', () => {
  const r = P.offeredTools({ outils: new Map(), indispos: [], machine: '', sansLieu: true });
  assert.deepEqual(r, { lancables: [], indispos: [] });
});

test('machineForTool: current machine if it spawns the tool', () => {
  assert.equal(P.machineForTool(['demo', 'host'], outils, 'claude-code', 'demo'), 'demo');
});

test('machineForTool: otherwise the first one that spawns it (ZCode -> host)', () => {
  assert.equal(P.machineForTool(['demo', 'host'], outils, 'zcode', 'demo'), 'host');
});

test('machineForTool: none spawns it — current if allowed, otherwise the first', () => {
  assert.equal(P.machineForTool(['demo'], outils, 'zcode', 'demo'), 'demo');
  assert.equal(P.machineForTool(['demo'], outils, 'zcode', 'host'), 'demo');
  assert.equal(P.machineForTool([], outils, 'zcode', 'demo'), 'demo');
});
