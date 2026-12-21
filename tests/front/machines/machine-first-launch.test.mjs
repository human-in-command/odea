// The "Launch" door starts with the MACHINE (only connected ones, that is those with
// an offer: the server only serves live machines), then the repositories OF THAT
// machine, then the tool. No more choice of mode (plan / ask) in the interface:
// Cursor goes without `mode`. Pure logic of machines-pure.js, neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/machines/machine-first-launch.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

const OFFRES = [
  { machine: 'demo', tool: 'claude-code', repositories: ['commun', 'demo-control'] },
  { machine: 'demo', tool: 'cursor-agent', repositories: ['demo-control'], modes: ['plan', 'ask'],
    models: [{ id: 'm1' }] },
  { machine: 'host', tool: 'claude-code', repositories: ['demo-ops', 'commun'] },
  { machine: 'host', tool: 'zcode', repositories: ['demo-ops'] },
];

test('connected machines: one per machine with an offer, in server order', () => {
  assert.deepEqual(P.connectedMachines(OFFRES), ['demo', 'host']);
  assert.deepEqual(P.connectedMachines([]), []);
  assert.deepEqual(P.connectedMachines(null), []);
  assert.deepEqual(P.connectedMachines([{ machine: '', tool: 'x' }, null]), []);
});

test('repositories of a machine: only those on that machine, never mixed', () => {
  const demo = P.machineRepos(OFFRES, 'demo');
  assert.deepEqual(demo.map((d) => d.nom), ['commun', 'demo-control']);
  assert.ok(demo.every((d) => d.machines.length === 1 && d.machines[0] === 'demo'));
  const host = P.machineRepos(OFFRES, 'host');
  assert.deepEqual(host.map((d) => d.nom), ['commun', 'demo-ops']);
  assert.deepEqual(P.machineRepos(OFFRES, 'nomade'), []);
  assert.deepEqual(P.machineRepos(OFFRES, ''), []);
});

test('preselected machine: the current one if connected, otherwise the first', () => {
  assert.equal(P.initialMachine(['demo', 'host'], 'host'), 'host');
  assert.equal(P.initialMachine(['demo', 'host'], 'nomade'), 'demo');
  assert.equal(P.initialMachine(['demo', 'host'], ''), 'demo');
  assert.equal(P.initialMachine(['host'], ''), 'host');
  assert.equal(P.initialMachine([], 'demo'), '');
});

test('no mode in the interface: the launch payload never carries one', () => {
  // even from an offer of an old machine that still declares modes.
  const o = OFFRES[1];
  assert.deepEqual(P.launchFields('', o.models, null), {});
  assert.deepEqual(P.launchFields('m1', o.models, null), { model: 'm1' });
  assert.equal('mode' in P.launchFields('m1', o.models, null), false);
});
