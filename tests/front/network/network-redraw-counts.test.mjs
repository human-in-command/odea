import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const finder = (entries) => (_, code) => entries.get(code);
const entries = new Map();

const env = installFakeDom();
env.mountNetworkDom();
localStorage.setItem('odea-network-rendering', 'circuit');
let clock = 1000;
performance.now = () => clock;

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
await load('network/network.ts');
const { graph } = await load('network/network-graph.ts');
const { setG5 } = await load('network/network-g5.ts');
const { selectRendered } = await load('network/network-renders.ts');
const { setCurrent } = await load('shell/state.ts');
const { recordNetworkTelemetry } = await load('core/telemetry.ts');

const sent = [];
globalThis.fetch = async (_url, { body }) => { sent.push(...JSON.parse(body).events); return { ok: true }; };

const camera = { fov: 18, position: new (createFakeVendor3D().THREE.Vector3)(0, 800, 800), matrixWorldInverse: {}, projectionMatrix: {}, lookAt() {}, updateMatrixWorld() {} };

function arrive(repo, number, launcher = null) {
  const code = `${repo}${number}`, node = { id: `s:${code}`, x: 0, y: 0, z: 0,
    sess: { session_id: graph.nodes.size + 1, code, chain: code, repo, live_launcher_code: launcher, state: 'listening', is_mine: true, liaisons: [], started_at: new Date(1e12 + graph.nodes.size).toISOString() } };
  graph.nodes.set(node.id, node);
  entries.set(code, { node });
}

function redraw() {
  clock += 5000;
  sent.length = 0;
  setG5();
  clearTimeout(graph.g5T);
  clearTimeout(graph.decayT);
  recordNetworkTelemetry({ kind: 'network_open_stalled' });
  const event = sent.find(({ step }) => step === 'layout_recompute');
  if (!event) return null;
  const read = (name) => Number(event.details.match(new RegExp(`\\b${name}=([\\d.]+)`))?.[1]);
  return { moved: read('moved'), placed: read('placed'), travel: read('max_travel') };
}

function scene() {
  const { THREE } = createFakeVendor3D();
  Object.assign(graph, { V: { THREE }, nodes: new Map(), links: new Map(), find: finder(entries), aviz: new Map(), tviz: new Map(), hviz: new Map(), labels: new Map(),
    seats: null, rim: null, g5: null, g5Memory: null, donneesNeuves: true,
    G: { camera: () => camera, scene: () => new THREE.Group(), graphData: () => ({ nodes: [...graph.nodes.values()] }), d3ReheatSimulation() {} } });
  setCurrent('reseau');
  selectRendered('circuit');
  for (let i = 0; i < 3; i++) arrive('near', i, i ? 'near0' : null);
  for (let i = 0; i < 2; i++) arrive('far', i, i ? 'far0' : null);
  return redraw();
}

test('sessions placed for the first time have not moved', () => {
  assert.deepEqual(scene(), { moved: 0, placed: 5, travel: 0 });
  assert.equal(redraw(), null);
  arrive('near', 3, 'near0');
  assert.deepEqual(redraw(), { moved: 0, placed: 1, travel: 0 });
});

test('a project pushed aside counts its towers and the longest way', () => {
  scene();
  const ground = graph.seats.get('far');
  graph.seats = new Map(graph.seats).set('far', { ...ground, at: { x: ground.at.x + 30, z: ground.at.z + 40 } });
  assert.deepEqual(redraw(), { moved: 2, placed: 0, travel: 50 });
});

test('coming back to the tab places every point again without counting a move', () => {
  scene();
  graph.away = { read: true };
  assert.deepEqual(redraw(), { moved: 0, placed: 5, travel: 0 });
});
