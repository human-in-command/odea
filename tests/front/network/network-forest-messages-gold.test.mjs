import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeMessages, setMessages } from '../../../web/js/network/network-forest-messages.js';

class Attribute {
  constructor(array) { this.array = array; this.needsUpdate = false; }
  setUsage() { return this; }
}

class Geometry {
  constructor() { this.attributes = new Map(); this.instanceCount = 0; this.userData = {}; }
  setAttribute(name, attribute) { this.attributes.set(name, attribute); }
  getAttribute(name) { return this.attributes.get(name); }
  setIndex() {}
  dispose() {}
}

class Vector2 {
  constructor() { this.x = 0; this.y = 0; }
  set(x, y) { this.x = x; this.y = y; return this; }
}

const THREE = new Proxy({
  Group: class { constructor() { this.children = []; } add(o) { this.children.push(o); } clear() { this.children = []; } },
  Mesh: class { constructor(g, m) { this.geometry = g; this.material = m; this.visible = true; } },
  Vector2,
  Float32BufferAttribute: Attribute,
  InstancedBufferAttribute: Attribute,
  InstancedBufferGeometry: Geometry,
  ShaderMaterial: class { constructor(o) { Object.assign(this, o); } dispose() {} },
  DynamicDrawUsage: 35048,
  AdditiveBlending: 2,
  NormalBlending: 1,
  DoubleSide: 2,
}, {
  get(target, name) {
    if (name in target) return target[name];
    throw new Error(`the test's THREE has no ${String(name)}`);
  },
});

const T0 = Date.UTC(2026, 11, 24, 10, 0);
const MIN = 60000;
const palette = { wax: [1, 0.8, 0.3], gold: [1, 0.9, 0.5], mint: [0.4, 1, 0.8] };
const place = { x: 0, z: 0 };

/**
 * @param {any[]} humans the human's links of the model
 * @returns {boolean} whether a gold line of the messages reaches the node of the link, at x = 40
 */
function goldReachesNode(humans) {
  const m = makeMessages(THREE, false, palette);
  setMessages(m, {
    nowMs: T0 + 200 * MIN,
    placeOf: () => place,
    rgbOf: () => [1, 0, 0],
    threads: [],
    births: [],
    humans,
    islands: [],
  });
  const gold = m.parts.gold.geometry;
  const { iA, iB } = gold.userData.arrays;
  const reaches = (/** @type {Float32Array} */ a, /** @type {number} */ i) => Math.abs(a[i * 4] - 40) < 1e-3;
  return [...Array(gold.instanceCount).keys()].some((i) => reaches(iA, i) || reaches(iB, i));
}

test('a human link older than two hours keeps its gold trail to the node: the view, not the model, shows it by the instant', () => {
  const link = { atMs: T0, root: 'a1', node: { x: 40, z: 0 }, place };
  assert.equal(goldReachesNode([]), false);
  assert.equal(goldReachesNode([link]), true);
});

test('the outer human halo is softened in light theme to avoid an orange smudge', async () => {
  const { frameMessages } = await import('../../../web/js/network/network-forest-messages.js');
  const link = { atMs: T0, root: 'a1', node: { x: 40, z: 0 }, place };
  const sample = (light) => {
    const m = makeMessages(THREE, light, palette);
    setMessages(m, { nowMs: T0 + 10 * MIN, placeOf: () => place, rgbOf: () => [1, 0, 0], threads: [], births: [], humans: [link], islands: [] });
    frameMessages(m, { atMs: T0 + 10 * MIN, at: 2640, dist: 5700, width: 800, height: 600, focus: 0, dt: 16, reduced: true, works: new Map(), linked: new Set() });
    return { size: m.parts.goldGlows.geometry.getAttribute('iA').array[3], alpha: m.parts.goldGlows.geometry.getAttribute('iC').array[3] };
  };
  const dark = sample(false), light = sample(true);
  assert.equal(dark.size, 210);
  assert.ok(light.size < dark.size && light.alpha < dark.alpha * 0.3);
});
