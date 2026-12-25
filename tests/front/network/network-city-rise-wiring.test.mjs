import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

let nowMs = 1000;
const universal = () => new Proxy(function stub() {}, {
  get: (_target, key) => (key === Symbol.toPrimitive ? () => 0 : key === 'then' ? undefined : universal()),
  apply: () => universal(),
  construct: () => universal(),
  set: () => true,
});

class FakeColor {
  constructor(v = 0xffffff) { this.v = v; this.r = 1; this.g = 1; this.b = 1; }
  getHex() { return typeof this.v === 'number' ? this.v : 0xffffff; }
  lerp() { return this; }
}

const fakeThree = new Proxy({ Color: FakeColor }, {
  get: (target, key) => (key in target ? target[key] : universal()),
});

globalThis.addEventListener = () => {};
globalThis.removeEventListener = () => {};
globalThis.fetch = () => new Promise(() => {});
globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
globalThis.window = { matchMedia: () => ({ matches: false, addEventListener() {} }), addEventListener() {}, removeEventListener() {} };
globalThis.document = { hidden: false, addEventListener() {}, querySelector: () => null, createElement: () => universal(), documentElement: { classList: { add() {}, remove() {} }, dataset: {} }, head: { appendChild() {} } };
globalThis.localStorage = { getItem: () => null, setItem() {} };
globalThis.performance = { now: () => nowMs };
globalThis.requestAnimationFrame = () => 1;
globalThis.cancelAnimationFrame = () => {};
globalThis.devicePixelRatio = 1;

const { graph } = await import('../../../web/js/network/network-graph.js');
const renders = await import('../../../web/js/network/network-renders.js');
const { drawColumnLots } = await import('../../../web/js/network/network-city-batches.js');

function makeColumn(id, y, targetY) {
  const mat = () => ({ visible: true, userData: {}, color: new FakeColor(0x336699), opacity: 1 });
  const mesh = () => ({ visible: true, position: { y: 0 }, scale: { x: 1, y }, material: mat() });
  return {
    colonne: mesh(),
    aretes: mesh(),
    grp: { visible: true },
    veiled: false,
    n: { id, x: 10, y, z: 20, __g5: { x: 10, y: targetY, z: 20 }, __lit: false, sess: { session_id: id, state: 'active' } },
  };
}

function resetGraph() {
  graph.V = { THREE: fakeThree };
  graph.G = { scene: () => ({ add() {}, remove() {} }) };
  graph.geo = {};
  graph.columnLots = new Map();
  graph.aviz = new Map();
  graph.hviz = new Map();
  graph.tviz = new Map();
  graph.courbes = new Map();
  graph.towerRises = undefined;
  graph.roundTowers = undefined;
  graph.towerSnap = false;
  graph.wasForest = false;
  graph.births = undefined;
}

beforeEach(() => {
  nowMs = 1000;
  resetGraph();
  renders.selectRendered('city');
});

test('after leaving the forest, a column gliding from tall to low snaps immediately to the low city height', () => {
  const steady = makeColumn('s1', 30, 30);
  graph.aviz.set('s1', steady);
  drawColumnLots();
  nowMs = 1100;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 30);

  const rebuilt = makeColumn('s1', 200, 30);
  graph.aviz.set('s1', rebuilt);
  nowMs = 1200;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 200);

  rebuilt.n.y = 30;
  rebuilt.colonne.scale.y = 30;
  nowMs = 1300;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 30);

  rebuilt.n.y = 10;
  rebuilt.n.__g5.y = 10;
  rebuilt.colonne.scale.y = 10;
  nowMs = 1400;
  drawColumnLots();
  assert.ok(Math.abs(graph.towerRises.get('s1').h - 29.2) < 1e-9);
});

test('drawing in forest and returning to city with the same columns snaps immediately', () => {
  const col = makeColumn('s1', 30, 30);
  graph.aviz.set('s1', col);
  drawColumnLots();
  nowMs = 1100;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 30);

  graph.towerSnap = true;
  renders.selectRendered('forest');
  col.n.y = 200;
  col.colonne.scale.y = 200;
  nowMs = 1200;
  drawColumnLots();
  assert.equal(graph.towerSnap, false);
  assert.equal(graph.towerRises, undefined);

  renders.selectRendered('city');
  nowMs = 1300;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 200);

  col.n.y = 30;
  col.colonne.scale.y = 30;
  nowMs = 1400;
  drawColumnLots();
  assert.equal(graph.towerRises.get('s1').h, 30);
});
