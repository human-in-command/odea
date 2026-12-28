import test from 'node:test';
import assert from 'node:assert/strict';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { renderNetwork } = await load('network/network.js');
const { setCurrent } = await load('shell/state.ts');
const { setOverviewData } = await load('network/network-view-state.js');
const { setAppLanguage } = await load('i18n/i18n-pure.ts');
const { OFFERED_RENDERS, RENDERS, rendered, selectRendered } = await load('network/network-renders.js');
const { keptRendering } = await load('network/network-rendering-choice.js');
const { loadBundle3d } = await load('network/network-bundle.js');
const { graph } = await load('network/network-graph.ts');
const { followIslands } = await load('network/network-follow.js');
const { PLATE_MIN_PX } = await load('network/network-g5-facts.ts');

const phone = () => env.setMedia((q) => q === '(max-width: 899px)');
const bundles = () => env.doc.head.childNodes.filter((n) => String(n.src).includes('agora-3d'));

test('the Circuit is offered first to everyone, and the former City keeps its own name', () => {
  assert.deepEqual(OFFERED_RENDERS, ['circuit', 'partition']);
  assert.ok(rendered().circuit);
  localStorage.setItem('odea-network-rendering', 'unknown');
  assert.equal(keptRendering(OFFERED_RENDERS), 'circuit');
  for (const [language, city] of [['fr', 'Ville'], ['en', 'City']]) {
    setAppLanguage(language);
    assert.deepEqual([RENDERS.city.nom, RENDERS.circuit.nom], [city, 'Circuit'], language);
  }
});

test('a phone asks for the bundle for the Circuit, not for the former City', () => {
  phone();
  selectRendered('city');
  loadBundle3d();
  assert.equal(bundles().length, 0);
  selectRendered('circuit');
  loadBundle3d();
  assert.equal(bundles().length, 1);
});

test('a phone draws the scene of the Circuit, not that of the former City', () => {
  phone();
  setCurrent('reseau');
  setOverviewData({
    sharing: { active: false },
    teams: [],
    window: {
      hours: 24, buckets: 12, bucket_min: 120,
      counts: { listening: 0, busy: 0, silent: 0, humans: 0, threads: 0, messages: 0 },
      sessions: [], threads: [], humans: [], guests: [],
    },
  });
  const drawn = () => Boolean(env.doc.querySelector('#graph-wrap .no-webgl'));
  selectRendered('city');
  renderNetwork();
  assert.equal(drawn(), false);
  selectRendered('circuit');
  renderNetwork();
  assert.equal(drawn(), true);
});

test('the plates of the projects are smaller on a view as narrow as a phone', () => {
  const V = createFakeVendor3D();
  const T = V.THREE || V;
  const plaque = { position: new T.Vector3(), scale: new T.Vector3(1, 1, 1), center: new T.Vector2() };
  Object.assign(graph, {
    V: { THREE: T }, host: null, g5: null, b2Badges: [], b2OrgEl: null, regleG5: null, nodes: new Map(),
    iles: [{ il: { repo: 'r', x: 0, z: 0, R: 10 }, grp: { visible: true }, plaque, w: 4, h: 0.01 }],
  });
  const cam = { position: new T.Vector3(0, 800, 800), matrixWorld: {}, getWorldDirection: (v) => v.set(0, 0, -1) };
  const heightAt = (width) => {
    followIslands(cam, 250, width);
    return Math.round(plaque.scale.y * 250);
  };
  const wide = heightAt(1200), narrow = heightAt(390);
  assert.equal(wide, PLATE_MIN_PX);
  assert.ok(narrow < wide);
});
