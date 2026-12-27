import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom({ mediaMatches: (q) => q.includes('reduced-motion') });
env.mountNetworkDom();
localStorage.setItem('odea_circuit_new', '1');
localStorage.setItem('odea-network-rendering', 'circuit');

let clock = 1000;
performance.now = () => clock;
let worker;
globalThis.Worker = class {
  constructor() { this.on = {}; this.asked = []; worker = this; }
  addEventListener(type, fn) { this.on[type] = fn; }
  postMessage(data) { this.asked.push(data); }
  terminate() {}
};

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.js');
const { graph } = await load('network/network-graph.js');
const { noteTidy, stepTidy } = await load('network/network-circuit-tidy.js');

const frame = () => { clock += 16; stepTidy(() => {}); };

test('with reduced motion the towers are simply at their new places', () => {
  const n = { id: 's:0', sess: {}, x: 0, y: 9, z: 0 };
  const sessions = [{ id: 's:0', repo: 'atlas' }];
  Object.assign(graph, {
    nodes: new Map([[n.id, n]]), aviz: new Map(), seats: { circuit: new Map() }, g5Memory: null, cityBoard: null,
    cityAsk: { towers: [], plots: [], nets: [], how: {} }, cityArgs: null,
  });
  noteTidy(sessions, [], null, () => ({ sessions: new Map([[n.id, { x: 100, z: 0 }]]), islands: [] }));
  noteTidy([...sessions, { id: 's:1', repo: 'atlas' }], []);
  clock += 6000;
  stepTidy(() => {});
  const move = { id: 's:0', repo: 'atlas', name: '0', from: { x: 0, z: 0 }, to: { x: 100, z: 0 } };
  worker.on.message({ data: { tidy: worker.asked.at(-1).tidy, moves: [move], board: new Map() } });
  worker.on.message({ data: { asked: worker.asked.at(-1).asked, board: new Map(), draft: false } });
  frame();
  assert.equal(n.x, 100);
});
