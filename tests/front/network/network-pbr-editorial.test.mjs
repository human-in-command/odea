// Unit and behavior tests for the Editorial PBR metallic foundation (`network-palette-pure.js`,
// `network-metal.js`, `network-init.js`): CSS variable hooks and defaults, procedural PMREM
// environment map and MeshStandardMaterial factories, Editorial-only gating, and GPU disposal
// on palette switch and `beforeunload`.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-pbr-editorial.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const NP = await import(STATIC + 'js/network/network-palette-pure.js');

test('resolveEditorialMetalConfig exposes all 5 CSS variable hooks with safe defaults and clamping', () => {
  const dark = NP.resolveEditorialMetalConfig(() => '', { version: 1, clair: false });
  assert.equal(dark.goldColor, 0xe6c373);
  assert.equal(dark.silverColor, 0xb6c0ce);
  assert.equal(dark.envIntensity, 1.35);
  assert.equal(dark.goldRoughness, 0.22);
  assert.equal(dark.silverRoughness, 0.26);

  const light = NP.resolveEditorialMetalConfig(() => '', { version: 2, clair: true });
  assert.equal(light.goldColor, 0xb88f3b);
  assert.equal(light.silverColor, 0x8a929e);
  assert.equal(light.envIntensity, 1.0);

  const custom = {
    '--scene-metal-or': '#f3d48a',
    '--scene-metal-argent': '#c0cad8',
    '--scene-metal-env': '99',
    '--scene-metal-or-rugosite': '0.01',
    '--scene-metal-argent-rugosite': '0.45',
  };
  const resolved = NP.resolveEditorialMetalConfig((k) => custom[k] || '', { version: 3, clair: false });
  assert.equal(resolved.goldColor, '#f3d48a');
  assert.equal(resolved.silverColor, '#c0cad8');
  assert.equal(resolved.envIntensity, 4, 'envIntensity is clamped to [0, 4]');
  assert.equal(resolved.goldRoughness, 0.04, 'goldRoughness is clamped to [0.04, 1]');
  assert.equal(resolved.silverRoughness, 0.45);
});

test('editorialGoldMat and editorialSilverMat build MeshStandardMaterial instances with expected metalness', async () => {
  const env = installFakeDom();
  try {
    const { vendor, THREE } = createFakeVendor3D();
    const { forgetPalette } = await import(STATIC + 'js/network/network-palette.js');
    const { editorialGoldMat, editorialSilverMat, forgetMetalConfig } = await import(STATIC + 'js/network/network-metal.js');

    env.doc.documentElement.dataset.theme = 'sombre';
    env.doc.documentElement.dataset.palette = 'editorial';
    forgetPalette();
    forgetMetalConfig();

    const gold = editorialGoldMat(vendor);
    const silver = editorialSilverMat(vendor);
    assert.ok(gold instanceof THREE.MeshStandardMaterial);
    assert.ok(silver instanceof THREE.MeshStandardMaterial);
    assert.equal(gold.metalness, 0.92);
    assert.equal(silver.metalness, 0.88);
    assert.equal(gold.roughness, 0.22);
    assert.equal(silver.roughness, 0.26);
    assert.equal(gold.envMapIntensity, 1.35);
  } finally {
    env.restore();
  }
});

test('syncEditorialPbr is gated on Editorial, builds PMREM + lights, and disposes cleanly on palette switch and beforeunload', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { vendor, THREE, graphApi, state, pmremCalls } = createFakeVendor3D();
    env.win.AgoraVendor3D = vendor;

    const { forgetPalette } = await import(STATIC + 'js/network/network-palette.js');
    const { syncEditorialPbr, disposeEditorialPbr, forgetMetalConfig } = await import(STATIC + 'js/network/network-metal.js');
    const { initGraph } = await import(STATIC + 'js/network/network-init.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    // Non-Editorial palette: no PMREM, no scene.environment, no studio lights
    env.doc.documentElement.dataset.theme = 'sombre';
    env.doc.documentElement.dataset.palette = 'sideral';
    forgetPalette();
    forgetMetalConfig();
    graph.pbr = null;
    syncEditorialPbr(graphApi, vendor);
    assert.equal(graph.pbr, null);
    assert.equal(state.scene.environment, null);
    assert.equal(pmremCalls.length, 0);

    // Editorial dark: builds PMREM equirectangular env map + directional & hemisphere lights
    env.doc.documentElement.dataset.palette = 'editorial';
    forgetPalette();
    forgetMetalConfig();
    syncEditorialPbr(graphApi, vendor);
    assert.ok(graph.pbr, 'Editorial activates PBR state');
    assert.equal(pmremCalls.length, 1);
    assert.equal(pmremCalls[0].sourceTex.mapping, THREE.EquirectangularReflectionMapping);
    assert.equal(pmremCalls[0].disposed, true, 'PMREMGenerator disposed after baking env map');
    assert.equal(state.scene.environment, graph.pbr.envRT.texture);
    const lightChildren = graph.pbr.lights.children;
    assert.equal(lightChildren.filter((c) => c instanceof THREE.DirectionalLight).length, 2);
    assert.equal(lightChildren.filter((c) => c instanceof THREE.HemisphereLight).length, 1);
    assert.equal(state.renderer.toneMapping, THREE.ACESFilmicToneMapping);

    // Leaving Editorial disposes envRT, clears scene.environment, removes lights, restores toneMapping
    const createdRT = graph.pbr.envRT;
    env.doc.documentElement.dataset.palette = 'forge';
    forgetPalette();
    forgetMetalConfig();
    syncEditorialPbr(graphApi, vendor);
    assert.equal(graph.pbr, null);
    assert.equal(createdRT.disposed, true);
    assert.equal(state.scene.environment, null);
    assert.equal(state.renderer.toneMapping, THREE.NoToneMapping);

    // initGraph wires beforeunload -> disposeEditorialPbr
    env.doc.documentElement.dataset.palette = 'editorial';
    forgetPalette();
    forgetMetalConfig();
    graph.G = null;
    initGraph(() => {});
    assert.ok(graph.pbr, 'initGraph activates Editorial PBR via setScene');
    const rtBeforeUnload = graph.pbr.envRT;
    globalThis.dispatchEvent(new Event('beforeunload'));
    assert.equal(graph.pbr, null);
    assert.equal(rtBeforeUnload.disposed, true);
    assert.equal(state.scene.environment, null);
    disposeEditorialPbr(graphApi);
  } finally {
    env.restore();
  }
});
