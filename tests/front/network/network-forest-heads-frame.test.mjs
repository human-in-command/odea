import { test } from 'node:test';
import assert from 'node:assert/strict';
import { frameHeads, makeHeads } from '../../../web/js/network/network-forest-heads.js';

class Attribute {
  constructor(array) { this.array = array; this.needsUpdate = false; }
}

class Geometry {
  constructor() { this.attributes = new Map(); this.instanceCount = 0; this.disposed = false; }
  setAttribute(name, attribute) { this.attributes.set(name, attribute); }
  getAttribute(name) { return this.attributes.get(name); }
  setIndex() {}
  dispose() { this.disposed = true; }
}

class Vector2 {
  constructor() { this.x = 0; this.y = 0; }
  set(x, y) { this.x = x; this.y = y; return this; }
}

const THREE = {
  Group: class { constructor() { this.children = []; } add(o) { this.children.push(o); } clear() { this.children = []; } },
  Vector2,
  Float32BufferAttribute: Attribute,
  InstancedBufferAttribute: Attribute,
  InstancedBufferGeometry: Geometry,
  ShaderMaterial: class { constructor(o) { this.uniforms = o.uniforms; } dispose() {} },
  Mesh: class { constructor(g, m) { this.geometry = g; this.material = m; this.visible = false; } },
};

const head = (/** @type {number} */ i) => ({ tool: 'codex', x: i, y: 0, z: 0, work: false, rgb: [1, 0, 0] });

test('a tool with more heads than its draw call holds gets a new geometry that carries them all', () => {
  const h = makeHeads(THREE, false, { dark: [0, 0, 0] });
  h.textures.set('codex', {});
  frameHeads(h, Array.from({ length: 16 }, (_, i) => head(i)), 100, 100);
  const entry = h.byTool.get('codex');
  const first = entry.geometry;
  assert.equal(first.instanceCount, 16);
  frameHeads(h, Array.from({ length: 17 }, (_, i) => head(i)), 100, 100);
  assert.notEqual(entry.geometry, first);
  assert.equal(first.disposed, true);
  assert.equal(entry.mesh.geometry, entry.geometry);
  assert.equal(entry.geometry.instanceCount, 17);
  assert.ok(entry.geometry.getAttribute('iA').array.length >= 17 * 4);
});
