import { test } from 'node:test';
import assert from 'node:assert/strict';

const universal = () => new Proxy(function stub() {}, {
  get: (_target, key) => (key === Symbol.toPrimitive ? () => 0 : key === 'then' ? undefined : universal()),
  apply: () => universal(),
  construct: () => universal(),
  set: () => true,
});

class FakeColor {
  constructor(hex) { this.hex = hex; }
}

const fakeThree = new Proxy({ Color: FakeColor }, {
  get: (target, key) => (key in target ? target[key] : universal()),
});
const V = { THREE: fakeThree };

const theme = { dataset: { theme: 'sombre' } };
globalThis.addEventListener = () => {};
globalThis.removeEventListener = () => {};
globalThis.fetch = () => new Promise(() => {});
globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
globalThis.window = { matchMedia: () => ({ matches: false, addEventListener() {} }), addEventListener() {}, removeEventListener() {} };
globalThis.document = { hidden: false, documentElement: theme, addEventListener() {}, querySelector: () => null, createElement: () => universal(), head: { appendChild() {} } };
globalThis.localStorage = { getItem: () => null, setItem() {} };
globalThis.performance = { now: () => 1000 };
globalThis.requestAnimationFrame = () => 1;
globalThis.cancelAnimationFrame = () => {};
globalThis.devicePixelRatio = 1;

const { towerColor } = await import('../../../web/js/network/network-circuit-batches.ts');
const { projectTints } = await import('../../../web/js/network/network-circuit-tracks.ts');
const { forgetPalette } = await import('../../../web/js/network/network-palette.ts');
const { SLOT_COLORS_LIGHT } = await import('../../../web/js/core/tints-pure.ts');

const useTheme = (name) => { theme.dataset.theme = name; forgetPalette(); };

test('dark Circuit: a tower takes its agent shade, and its project color without one', () => {
  useTheme('sombre');
  const project = towerColor(V, { color_slot: 1, shade: null }, '#123456', false).hex;
  assert.equal(project, '#123456');
  const shaded = towerColor(V, { color_slot: 1, shade: 3 }, '#123456', false).hex;
  assert.notEqual(shaded, project);
  assert.equal(towerColor(V, { color_slot: 1, shade: 3 }, '#123456', false).hex, shaded);
});

test('light Circuit: a tower takes its agent shade, and its project color without one', () => {
  useTheme('clair');
  const project = towerColor(V, { color_slot: 1, shade: null }, '#123456', true).hex;
  assert.equal(project, SLOT_COLORS_LIGHT[1]);
  const shaded = towerColor(V, { color_slot: 1, shade: 3 }, '#123456', true).hex;
  assert.notEqual(shaded, project);
});

test('light Circuit: a project line keeps the project color, whatever shade its last agent has', () => {
  useTheme('clair');
  const g = { aviz: new Map([['a', { n: { sess: { repo: 'lien', color_slot: 1, shade: 3 } } }]]), repoTints: new Map([['lien', '#999999']]) };
  assert.equal(projectTints(g, V)('lien').hex, SLOT_COLORS_LIGHT[1]);
});

test('dark Circuit: a project line keeps the scene color of its project', () => {
  useTheme('sombre');
  const g = { aviz: new Map(), repoTints: new Map([['lien', '#abcdef']]) };
  assert.equal(projectTints(g, V)('lien').hex, '#abcdef');
});

test('the disc of a project stands where its group is moved and scaled during a glide', async () => {
  const { circuitGround } = await import('../../../web/js/network/network-circuit-tracks.ts');
  const Any = class { setAttribute() {} };
  const THREE = { BufferGeometry: Any, Float32BufferAttribute: Any, Color: Any, DoubleSide: 2,
    Mesh: class { constructor(geometry, material) { this.material = material; } },
    ShaderMaterial: class { constructor(options) { Object.assign(this, options); } } };
  for (const { material } of circuitGround({ THREE }, { x: 10, z: 20, R: 66 }, '#ff0000', false)) {
    assert.match(material.vertexShader, /modelMatrix\s*\*/);
  }
});

test('a solid project ground lies under the foot of its towers, a see-through one stays above it', async () => {
  const { circuitGround } = await import('../../../web/js/network/network-circuit-tracks.ts');
  const Any = class { constructor(values) { this.values = values; } setAttribute(name, data) { this[name] = data; } };
  const THREE = { BufferGeometry: Any, Float32BufferAttribute: Any, Color: Any, DoubleSide: 2,
    Mesh: class { constructor(geometry) { this.geometry = geometry; } },
    ShaderMaterial: class { constructor(options) { Object.assign(this, options); } } };
  const heights = (under) => circuitGround({ THREE }, { x: 10, z: 20, R: 66 }, '#ff0000', true, undefined, under)
    .map((disc) => disc.geometry.position.values[1]);
  assert.deepEqual(heights(undefined), [0.2, 0.4]);
  const [fill, rim] = heights('#f4f5fb');
  assert.ok(fill < 0, `${fill}`);
  assert.equal(rim, 0.4);
});
