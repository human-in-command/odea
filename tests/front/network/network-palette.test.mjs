// Unit and behavior tests for the Network 3D scene palette: pure fallback table and
// builder (`network-palette-pure.js`), live token reading and caching (`network-palette.js`),
// color resolvers (`repoSlot`, `repoColor`, `colorsHuman`, `colorsThread`), and live refresh
// on `odea:theme` (`network-init.js`).
// CSS token parity, WCAG contrast, Editorial palette bounds, and JS hex scan live in
// `tests/front/shell/theme.test.mjs`.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-palette.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const NP = await import(STATIC + 'js/network/network-palette-pure.js');
const T = await import(STATIC + 'js/core/tints-pure.js');

test('buildScenePalette falls back to SCENE_FOLD when CSS tokens are absent', () => {
  const pal = NP.buildScenePalette(() => '', () => '', { version: 1, clair: false, editorial: false });
  assert.equal(pal.version, 1);
  assert.equal(pal.clair, false);
  assert.equal(pal.editorial, false);
  assert.equal(pal.fond, NP.SCENE_FOLD.fond);
  assert.equal(pal.depots.length, T.SLOT_COLORS.length);
  assert.deepEqual(pal.depots, T.SLOT_COLORS);
  assert.equal(pal.repos, NP.SCENE_FOLD['compte-autre']);
  assert.deepEqual(pal.lueur, [0.6, 0.35, 0.45]);
  assert.equal(pal.additif, true);
  assert.equal(pal.chaleur.length, 5);
});

test('buildScenePalette applies light theme tokens: glow off, normal blending, muted repos', () => {
  const vars = {
    fond: '#f4f1ea',
    lueur: '0',
    melange: 'normal',
    'fil-actif': '#4a45c4',
  };
  const pal = NP.buildScenePalette((k) => vars[k] || '', () => '#555b6e', {
    version: 2, clair: true, editorial: true,
  });
  assert.equal(pal.clair, true);
  assert.equal(pal.editorial, true);
  assert.equal(pal.fond, '#f4f1ea');
  assert.equal(pal.lueur, null, 'light theme disables bloom');
  assert.equal(pal.additif, false, 'light theme uses normal blending');
  assert.equal(pal.fil.actif, '#4a45c4');
  assert.equal(pal.repos, '#555b6e');
});

test('paletteScene caches reads, refreshes after forgetPalette and odea:theme, and resolves entity colors', async () => {
  const env = installFakeDom({
    computedStyle: {
      '--scene-fond': '#0d0e10',
      '--scene-fil-actif': '#b9b6ff',
      '--muted': '#9098a8',
    },
  });
  try {
    env.mountNetworkDom();
    env.doc.documentElement.dataset.theme = 'sombre';
    env.doc.documentElement.dataset.palette = 'editorial';

    const { vendor } = createFakeVendor3D();
    env.win.AgoraVendor3D = vendor;

    const palMod = await import(STATIC + 'js/network/network-palette.js');
    const { initGraph } = await import(STATIC + 'js/network/network-init.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    palMod.forgetPalette();
    const p1 = palMod.paletteScene();
    assert.equal(p1.fond, '#0d0e10');
    assert.equal(p1.editorial, true);
    assert.equal(p1.clair, false);
    assert.equal(palMod.paletteScene(), p1, 'cached until forgetPalette');

    // Entity resolvers read the active palette
    assert.equal(palMod.repoSlot(null), p1.gris);
    assert.equal(palMod.repoSlot(0), p1.depots[0]);
    assert.equal(palMod.repoSlot(T.SLOT_COLORS.length), p1.depots[0], 'slot wraps modulo palette size');
    assert.equal(palMod.colorsHuman({ invite: false }), p1.humain);
    assert.equal(palMod.colorsHuman({ invite: true, humain: { active: true } }), p1.invite);
    assert.equal(palMod.colorsHuman({ invite: true, humain: { active: false } }), p1.inviteClos);
    assert.equal(palMod.colorsThread('actif').aretes, '#b9b6ff');
    assert.equal(palMod.colorsThread('eteint', false).aretes, '#9098a8', 'open idle thread uses legible muted color');
    assert.equal(palMod.colorsThread('eteint', true).aretes, p1.fil.eteint);

    // initGraph installs the odea:theme listener that calls forgetPalette()
    graph.G = null;
    initGraph(() => {});
    env.doc.documentElement.dataset.theme = 'clair';
    env.setStyle({
      '--scene-fond': '#f4f1ea',
      '--scene-lueur': '0',
      '--scene-melange': 'normal',
    });
    globalThis.dispatchEvent(new Event('odea:theme'));

    const p2 = palMod.paletteScene();
    assert.ok(p2.version > p1.version, 'odea:theme invalidated palette cache');
    assert.equal(p2.clair, true);
    assert.equal(p2.fond, '#f4f1ea');
    assert.equal(p2.lueur, null);
  } finally {
    env.restore();
  }
});
