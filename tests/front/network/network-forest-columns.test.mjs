import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildColumnsMesh, chainsOf, columnStates, STRIDE,
} from '../../../web/js/network/network-forest-columns-pure.js';
import {
  disposeColumns, makeColumns, setColumns, setInstant, setStates,
} from '../../../web/js/network/network-forest-columns.js';

class Stub {
  constructor(data) { Object.assign(this, { data }); }
  setAttribute(name, attribute) { (this.attributes ||= {})[name] = attribute; }
  setIndex(index) { this.index = index; }
  dispose() { this.disposed = true; }
  clear() { this.children = []; }
  add(child) { (this.children ||= []).push(child); }
}

const THREE = {
  Group: class extends Stub {},
  Mesh: class extends Stub { constructor(geometry, material) { super(); this.geometry = geometry; this.material = material; } },
  BufferGeometry: class extends Stub {},
  InterleavedBuffer: class extends Stub { constructor(array, stride) { super(array); this.stride = stride; } },
  InterleavedBufferAttribute: class extends Stub { constructor(buffer, size, offset) { super(); Object.assign(this, { buffer, size, offset }); } },
  BufferAttribute: class extends Stub { constructor(array, size) { super(array); this.size = size; } },
  ShaderMaterial: class extends Stub { constructor(options) { super(); Object.assign(this, options); } },
  DataTexture: class extends Stub {
    constructor(data, width, height) { super(data); Object.assign(this, { image: { data, width, height } }); }
  },
  RGBAFormat: 1, FloatType: 2, NearestFilter: 3, DoubleSide: 4, AdditiveBlending: 5,
};

const NOW = Date.UTC(2026, 11, 24, 18, 30);

function lineage() {
  const chain = chainsOf([{
    code: 'a', startMs: NOW - 3 * 3600000, endMs: Infinity, hibernatedMs: null, wokenMs: null, successorCode: null,
    succession: null, efforts: [], context: [[NOW - 3 * 3600000, 80000]], activity: [[NOW - 600000, 3]], sess: {},
    lifetimeMin: 60, working: true,
  }])[0];
  return [{ chain, place: { x: 0, z: 0 } }];
}

test('the columns draw in three batches: the solid, the glass and the glow, whatever their number', () => {
  const view = makeColumns(THREE);
  assert.equal(view.group.children.length, 3);
  const columns = lineage();
  const mesh = buildColumnsMesh(columns, { nowMs: NOW, from: NOW - 840 * 60000, rgbOf: () => [0.2, 0.4, 0.6] });
  setColumns(view, mesh, columns.length);
  const [solid, glass, glow] = view.group.children;
  assert.equal(solid.geometry, glass.geometry);
  assert.equal(glow.geometry.attributes.aMeta.buffer.stride, STRIDE);
  assert.equal(solid.geometry.attributes.aCol.size, 3);
  assert.equal(solid.renderOrder, 1);
  assert.equal(glass.renderOrder, 2);
  assert.equal(glow.material.blending, THREE.AdditiveBlending);
});

test('the state of each column is read by the shader, one texel per column, and set in place', () => {
  const view = makeColumns(THREE);
  const columns = lineage();
  setColumns(view, buildColumnsMesh(columns, { nowMs: NOW, from: NOW - 840 * 60000, rgbOf: () => [1, 1, 1] }), columns.length);
  assert.equal(view.shared.tState.value.image.width, 1);
  setStates(view, columnStates(columns, NOW, NOW, () => null));
  assert.equal(view.shared.tState.value.image.data[0], 0);
  setInstant(view, 2640, 5700, -5.5);
  assert.equal(view.shared.uAt.value, 2640);
  assert.equal(view.solid.uniforms.uDist.value, 5700);
  assert.equal(view.shared.uOff.value, -5.5);
});

test('the texture follows the number of columns, and disposing frees the materials and the geometry', () => {
  const view = makeColumns(THREE);
  setColumns(view, buildColumnsMesh([], { nowMs: NOW, from: NOW, rgbOf: () => null }), 0);
  assert.equal(view.shared.tState.value.image.width, 1);
  const columns = [...lineage(), ...lineage()];
  setColumns(view, buildColumnsMesh(columns, { nowMs: NOW, from: NOW - 840 * 60000, rgbOf: () => [1, 1, 1] }), 2);
  assert.equal(view.shared.tState.value.image.width, 2);
  const [solid, , glow] = view.group.children;
  disposeColumns(view);
  assert.equal(solid.geometry.disposed, true);
  assert.equal(glow.geometry.disposed, true);
  assert.equal(view.group.children.length, 0);
});

test('SOLID and GLASS shaders draw 1 px crease edges from vU and SOLID draws hibernation stripes', () => {
  const view = makeColumns(THREE);
  assert.ok(view.solid.fragmentShader.includes('min(vU, 1.0 - vU) / max(fwidth(vU), 1e-5)'));
  assert.ok(view.glass.fragmentShader.includes('min(vU, 1.0 - vU) / max(fwidth(vU), 1e-5)'));
  assert.ok(view.solid.fragmentShader.includes('vF > 2.5 && vF < 3.5 && vSt < 3.5'));
  assert.ok(view.solid.fragmentShader.includes('stripes'));
});
