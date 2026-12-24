import { test } from 'node:test';
import assert from 'node:assert/strict';
import { toLight } from '../../../web/js/network/network-forest-messages.js';

const count = (/** @type {string} */ text, /** @type {RegExp} */ pattern) => (text.match(pattern) || []).length;

test('a light drawing declares the gold once, whether or not its source declares it, and keeps one main', () => {
  const declared = { fragmentShader: 'uniform float uAt,uGold; varying vec4 vC; void main(){ gl_FragColor=vec4(1.0); }', uniforms: { uAt: { value: 0 } } };
  toLight(declared, true, 9);
  assert.equal(count(declared.fragmentShader, /uniform\s+float\s+[^;]*\buGold\b/g), 1);
  assert.equal(count(declared.fragmentShader, /void\s+main\s*\(/g), 1);
  const bare = { fragmentShader: 'void main() { gl_FragColor=vec4(1.0); }', uniforms: {} };
  toLight(bare, false, 0);
  assert.equal(count(bare.fragmentShader, /uniform\s+float\s+[^;]*\buGold\b/g), 1);
  assert.equal(count(bare.fragmentShader, /void\s+main\s*\(/g), 1);
  assert.ok(bare.uniforms.uGold);
});

test('a light drawing blends normally, and its gold halo weighs by the gold, not by a colour test', () => {
  const glow = { fragmentShader: 'void main(){ gl_FragColor=vec4(1.0); }', uniforms: {}, blending: 2 };
  toLight(glow, true, 9);
  assert.equal(glow.blending, 1);
  assert.ok(glow.fragmentShader.includes('(uGold>0.5?1.0:0.35)'));
  assert.ok(!glow.fragmentShader.includes('ink(c).b<0.01'));
});
