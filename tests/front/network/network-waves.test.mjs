// Unit and behavior tests: the waves at the foot of a session in the Network view tell its
// level, 0 to 4 (agora#107): their number, strength, reach, drawing read from the theme,
// undulation gating (`waveUndulates`, `setWaves`), and legend text in both languages
// (`buildToolbar`).
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-waves.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const W = await import(STATIC + 'js/network/network-waves-pure.js');
const { G5 } = await import(STATIC + 'js/network/network-g5-pure.js');
const { DICT, setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');

test('one more wave per level: none for basic, four for max', () => {
  assert.deepEqual(['basic', 'standard', 'advanced', 'expert', 'max'].map(W.waveCount), [0, 1, 2, 3, 4]);
  assert.deepEqual([10, 20, 30, 40, 50].map(W.waveCount), [0, 1, 2, 3, 4]);
});

test('an unknown level draws no wave', () => {
  for (const level of [null, undefined, '', 'unheard-of', 7]) assert.equal(W.waveCount(level), 0);
});

test('full at work, paler at rest, paler still unreachable, almost off under the hover of another', () => {
  const working = W.waveStrength({ working: true }), rest = W.waveStrength();
  const unreachable = W.waveStrength({ unreachable: true });
  const dimmed = W.waveStrength({ working: true, dimmed: true });
  assert.equal(working, 1);
  assert.ok(working > rest && rest > unreachable && unreachable > dimmed && dimmed > 0);
});

test('the waves appear with their session', () => {
  assert.equal(W.waveStrength({ working: true, birth: 0 }), 0);
  assert.equal(W.waveStrength({ working: true, birth: 0.5 }), 0.5);
  assert.equal(W.waveStrength({ working: true, birth: 3 }), 1);
});

test('the waves clear the foot of their column and stop short of the next one', () => {
  assert.ok(W.WAVES.first > G5.columnRadius * 1.28 + W.WAVES.step, 'the collar is not one more wave');
  assert.ok(W.waveReach(1.5) < G5.sessionGap + G5.columnRadius, 'the neighbouring column');
});

test('the drawing comes from the theme, within bounds', () => {
  assert.deepEqual(W.waveDrawing({ color: 'c', sides: 6, stroke: 1.5, dashes: [12, 0.8], fill: 0.2 }),
    { color: 'c', sides: 6, stroke: 1.5, dashes: 12, share: 0.8, fill: 0.2 });
});

test('a missing or absurd drawing falls back to a plain thin circle', () => {
  const plain = { color: 'c', sides: 0, stroke: 1.1, dashes: 0, share: 1, fill: 0 };
  assert.deepEqual(W.waveDrawing({ color: 'c', sides: NaN, stroke: NaN, dashes: [], fill: NaN }), plain);
  assert.equal(W.waveDrawing({ color: 'c', sides: 2 }).sides, 0, 'no polygon of two sides');
  assert.ok(W.waveDrawing({ color: 'c', stroke: 40 }).stroke < W.WAVES.step * 0.6, 'two waves never merge');
});

test('the waves undulate only at work, and never under reduced motion', async () => {
  assert.equal(W.waveUndulates(true, false), true);
  assert.equal(W.waveUndulates(false, false), false);
  assert.equal(W.waveUndulates(true, true), false);
  assert.equal(W.waveUndulates(false, true), false);

  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { setWaves } = await import(STATIC + 'js/network/network-viz.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const calls = [];
    graph.waves = { add: (...args) => calls.push(args) };

    const baseNode = { id: 's:a#1', x: 10, z: 20, sess: { level: 'expert', state: 'listening' } };
    setWaves({ n: baseNode, travaille: true, dim: false }, 1000);
    setWaves({ n: baseNode, travaille: false, dim: false }, 1000);
    assert.equal(calls.length, 2);
    assert.equal(calls[0][4], true, 'working session undulates when motion is not reduced');
    assert.equal(calls[1][4], false, 'resting session does not undulate');
  } finally {
    env.restore();
  }
});

test('at work the crests never blink, and the waves stay countable (agora#202)', () => {
  const { beat, speed, foot, first, step, max, push, low, rest } = W.WAVES;
  assert.ok(beat > 1000, 'under three flashes a second, by far');
  assert.ok(foot + beat * speed > first + step * (max - 1), 'a crest crosses the last wave before the next one leaves');
  assert.ok(push < step / 3, 'a wave pushed out keeps clear of the next one');
  assert.ok(low > rest, 'even between two crests, working is brighter than resting');
});

test('each session has its own place in the beat, the same from one frame to the next', () => {
  const ids = ['s:a#1', 's:a#2', 's:b#1'];
  const phases = ids.map(W.wavePhase);
  assert.equal(new Set(phases).size, 3);
  assert.ok(phases.every((p) => p >= 0 && p < 1));
  assert.deepEqual(ids.map(W.wavePhase), phases);
});

test('the legend names the waves, in both languages', async () => {
  assert.ok(DICT.fr['net.lg_waves'] && DICT.en['net.lg_waves'], 'net.lg_waves in both FR and EN');

  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { buildToolbar } = await import(STATIC + 'js/network/network-toolbar.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');

    setAppLanguage('en');
    buildToolbar(() => {});
    assert.ok(graph.legendEl.textContent.includes(DICT.en['net.lg_waves']),
      'legend includes English wave explanation');

    env.mountNetworkDom();
    setAppLanguage('fr');
    buildToolbar(() => {});
    assert.ok(graph.legendEl.textContent.includes(DICT.fr['net.lg_waves']),
      'legend includes French wave explanation');
  } finally {
    env.restore();
  }
});
