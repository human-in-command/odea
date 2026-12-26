import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CLEARING_RING_UV, DEFAULT_THREAD_MODE, FOREST_COLUMN_GAP, FOREST_ISLAND_MARGIN, HUMAN_ORB_CLEARANCE, THREAD_MODES,
  activityIntensityAt, ancestorsOf, buildGenealogy, buildNeuralTrunksMesh, clearingLayout, clearingRadius,
  contextFactorAt, descendantsOf, forestHomeDistance, forestSkyTarget, forestSpanOf, humanPlaceOf, isHumanThread,
  isThreadOpenAt, neuralFocusLinks, parseThreadsMode, separateProjectIslands, trunkRadiusAt,
} from '../../../web/js/network/network-forest-neural-pure.js';
import {
  buildForestOverlays, dedupExchangeCurves, hoverSummaryOf, visibleForestLabelThreads,
} from '../../../web/js/network/network-forest-neural-canopy-pure.js';
import {
  CROWN_VERTEX, HUMAN_ORB_FRAGMENT, HUMAN_SPINE_VERTEX, NEURON_FRAGMENT, NEURON_VERTEX, OVERLAY_FRAGMENT, OVERLAY_VERTEX,
} from '../../../web/js/network/network-forest-neural-shaders.js';
import {
  frameNeuralForest, makeNeuralForest, setNeuralHuman, setNeuralOverlays, updateNeuralCrowns,
} from '../../../web/js/network/network-forest-neural.js';
import { chainsOf, heightOf } from '../../../web/js/network/network-forest-columns-pure.js';
import { islandsOf } from '../../../web/js/network/network-forest-messages-pure.js';
import { placesStep, scaleForestPlaces } from '../../../web/js/network/network-forest-kept-places-pure.js';
import { DISTANCE } from '../../../web/js/network/network-forest-camera-pure.js';

const MIN = 60000;
const NOW = Date.UTC(2026, 11, 26, 12, 0);

function makeLife(over) {
  return {
    code: 'a', startMs: NOW - 180 * MIN, endMs: Infinity, hibernatedMs: null, wokenMs: null,
    successorCode: null, succession: null, context: [], activity: [],
    sess: { code: 'a', repo: 'odea', state: 'busy', role: 'Lead', hibernated: false },
    lifetimeMin: 60, working: false, ...over,
  };
}

test('clearingLayout never caps large project islands at 340 and keeps constant world ring width', () => {
  const small = clearingLayout(20);
  assert.ok(small.ringR >= 85);
  assert.equal(clearingRadius(20), small.ringR);

  const large = clearingLayout(720);
  assert.ok(large.ringR >= 720 + 46, `large project ring must be >= isl.R + 46, got ${large.ringR}`);
  assert.ok(Math.abs(large.planeHalf * CLEARING_RING_UV - large.ringR) < 1e-6, 'shader ring UV 0.88 lands exactly on ringR');

  const huge = clearingLayout(1200);
  assert.ok(huge.ringR >= 1200 + 46);
  const wSmall = small.planeHalf / small.ringSharp;
  const wLarge = large.planeHalf / large.ringSharp;
  const wHuge = huge.planeHalf / huge.ringSharp;
  assert.ok(Math.abs(wSmall - wLarge) < 1e-6 && Math.abs(wLarge - wHuge) < 1e-6, 'ring thickness in world units stays constant across island sizes');
});

test('trunkRadiusAt gives strong 10-14x contrast between light/empty and generous full context while preventing intra-project collisions', () => {
  const rEmpty = trunkRadiusAt(null);
  const rLight = trunkRadiusAt(contextFactorAt(makeLife({ context: [[NOW - 60 * MIN, 20000]] }), NOW));
  const rFull = trunkRadiusAt(1.0);
  assert.ok(rEmpty >= 5.5 && rEmpty <= 7.0, `empty/no-context ribbon should stay fine and crisp, got ${rEmpty}`);
  assert.ok(rFull >= 62 && rFull <= 74, `full-context ribbon should be generous 62-74u, got ${rFull}`);
  const ratioEmpty = rFull / rEmpty;
  const ratioLight = rFull / rLight;
  assert.ok(ratioEmpty >= 10.0 && ratioEmpty <= 14.0, `contrast ratio full/empty should be 10-14x, got ${ratioEmpty.toFixed(2)}x`);
  assert.ok(ratioLight >= 9.0, `contrast ratio full/20k should be >= 9x, got ${ratioLight.toFixed(2)}x`);
  assert.ok(FOREST_COLUMN_GAP >= rFull * 2 + 20, `FOREST_COLUMN_GAP (${FOREST_COLUMN_GAP}) must prevent collision between two adjacent full-context pylons (${rFull * 2})`);
});

test('separateProjectIslands guarantees zero overlap between every pair of project circles including a huge island', () => {
  const raw = new Map();
  const repoByRoot = new Map();
  for (let i = 0; i < 36; i++) {
    const id = `odea_${i}`;
    const a = (i / 36) * Math.PI * 2;
    const rad = 60 + Math.sqrt((i + 1) / 36) * 560;
    raw.set(id, { x: Math.cos(a) * rad, z: Math.sin(a) * rad });
    repoByRoot.set(id, 'odea');
  }
  const others = [
    { repo: 'sentinel', cx: 260, cz: -140, n: 12 },
    { repo: 'atelier', cx: -200, cz: 220, n: 10 },
    { repo: 'observatoire', cx: 220, cz: 210, n: 10 },
    { repo: 'refuge', cx: -280, cz: -200, n: 8 },
    { repo: 'verger', cx: 50, cz: -260, n: 8 },
  ];
  for (const o of others) {
    for (let i = 0; i < o.n; i++) {
      const id = `${o.repo}_${i}`;
      const a = (i / o.n) * Math.PI * 2;
      const rad = 40 + (i % 3) * 45;
      raw.set(id, { x: o.cx + Math.cos(a) * rad, z: o.cz + Math.sin(a) * rad });
      repoByRoot.set(id, o.repo);
    }
  }
  const separated = separateProjectIslands(raw, repoByRoot);
  const islands = islandsOf([...separated.entries()].map(([id, p]) => ({ repo: repoByRoot.get(id), x: p.x, z: p.z })));
  assert.equal(islands.length, 6);
  for (let i = 0; i < islands.length; i++) {
    for (let j = i + 1; j < islands.length; j++) {
      const a = islands[i], b = islands[j];
      const dist = Math.hypot(a.x - b.x, a.z - b.z);
      const minDist = clearingRadius(a.R) + clearingRadius(b.R) + FOREST_ISLAND_MARGIN;
      assert.ok(dist >= minDist - 0.5, `${a.repo} vs ${b.repo} overlap: dist=${dist.toFixed(1)} < min=${minDist.toFixed(1)}`);
    }
  }
  const odeaPts = [...separated.entries()].filter(([id]) => repoByRoot.get(id) === 'odea').map(([, p]) => p);
  for (let i = 0; i < odeaPts.length; i++) {
    for (let j = i + 1; j < odeaPts.length; j++) {
      const d = Math.hypot(odeaPts[i].x - odeaPts[j].x, odeaPts[i].z - odeaPts[j].z);
      assert.ok(d >= FOREST_COLUMN_GAP - 1, `intra-project columns too close: ${d.toFixed(1)}`);
    }
  }
  const span = forestSpanOf(islands, separated.values());
  const homeD = forestHomeDistance(span);
  const sky = forestSkyTarget({ el: 19, d: homeD }, 2640, span, homeD);
  assert.ok(homeD > 2200 && sky.el >= 80 && sky.d >= homeD);
});

test('full buildModel placement pipeline compacts bloated islands and keeps outer clearing planes disjoint with wide air corridors', () => {
  const fallback = new Map();
  const repoByRoot = new Map();
  const newcomers = [];
  const specs = [
    { id: 'odea', cx: -80, cz: 0, spread: 420, count: 32 },
    { id: 'sentinel', cx: 340, cz: -180, spread: 210, count: 14 },
    { id: 'atelier', cx: -140, cz: 320, spread: 180, count: 12 },
    { id: 'observatoire', cx: 310, cz: 260, spread: 190, count: 12 },
    { id: 'refuge', cx: -380, cz: -260, spread: 140, count: 8 },
    { id: 'verger', cx: 90, cz: -340, spread: 150, count: 10 },
  ];
  for (const r of specs) {
    for (let i = 0; i < r.count; i++) {
      const code = `s_${r.id}_${i}`;
      const ang = (i / r.count) * Math.PI * 2;
      const rad = 50 + Math.sqrt((i + 1) / r.count) * r.spread;
      fallback.set(code, { x: r.cx + Math.cos(ang) * rad, z: r.cz + Math.sin(ang) * rad });
      repoByRoot.set(code, r.id);
      newcomers.push({ id: code, launcherId: null });
    }
  }
  const scaled = scaleForestPlaces(fallback, FOREST_COLUMN_GAP);
  const step = placesStep(new Map(), { give: true, save: true }, newcomers, scaled, FOREST_COLUMN_GAP);
  const shown = separateProjectIslands(step.shown, repoByRoot);
  const islands = islandsOf([...shown.entries()].map(([id, p]) => ({ repo: repoByRoot.get(id), x: p.x, z: p.z })));
  assert.equal(islands.length, 6);
  const odea = islands.find((i) => i.repo === 'odea');
  assert.ok(odea && odea.R < 900, `giant project must stay compact instead of hollow-bloated (R=${odea?.R?.toFixed(1)})`);
  for (let i = 0; i < islands.length; i++) {
    for (let j = i + 1; j < islands.length; j++) {
      const a = islands[i], b = islands[j];
      const layA = clearingLayout(a.R), layB = clearingLayout(b.R);
      const dist = Math.hypot(a.x - b.x, a.z - b.z);
      assert.ok(dist >= layA.ringR + layB.ringR + FOREST_ISLAND_MARGIN - 0.5,
        `${a.repo} vs ${b.repo} ring corridor too tight: ${(dist - layA.ringR - layB.ringR).toFixed(1)}`);
      assert.ok(dist >= layA.planeHalf + layB.planeHalf + 140,
        `${a.repo} vs ${b.repo} outer clearing planes overlap or touch: ${(dist - layA.planeHalf - layB.planeHalf).toFixed(1)}`);
    }
  }
  const span = forestSpanOf(islands, shown.values());
  const homeD = forestHomeDistance(span);
  const sky = forestSkyTarget({ el: 19, d: homeD }, 2640, span, homeD);
  assert.ok(sky.d < DISTANCE.max, `top view distance stays below DISTANCE.max clamp (${sky.d} < ${DISTANCE.max})`);

  const hp = humanPlaceOf(islands);
  assert.ok(HUMAN_ORB_CLEARANCE >= 280, `human orb clearance must keep clearing rim far from project labels (${HUMAN_ORB_CLEARANCE})`);
  for (const isl of islands) {
    const lay = clearingLayout(isl.R);
    const dist = Math.hypot(hp.x - isl.x, hp.z - isl.z);
    assert.ok(dist >= lay.planeHalf + HUMAN_ORB_CLEARANCE - 0.5,
      `human orb (${hp.x.toFixed(1)}, ${hp.z.toFixed(1)}) must stay clear of ${isl.repo}: dist=${dist.toFixed(1)} < ${(lay.planeHalf + HUMAN_ORB_CLEARANCE).toFixed(1)}`);
  }

  const crowded = new Map();
  const crowdedRepo = new Map();
  for (let p = 0; p < 16; p++) {
    for (let k = 0; k < 4; k++) {
      const id = `p${p}_${k}`;
      crowded.set(id, { x: k * 20, z: 0 });
      crowdedRepo.set(id, `proj_${p}`);
    }
  }
  const sep16 = separateProjectIslands(crowded, crowdedRepo);
  const isl16 = islandsOf([...sep16.entries()].map(([id, p]) => ({ repo: crowdedRepo.get(id), x: p.x, z: p.z })));
  for (let i = 0; i < isl16.length; i++) {
    for (let j = i + 1; j < isl16.length; j++) {
      const a = isl16[i], b = isl16[j];
      const layA = clearingLayout(a.R), layB = clearingLayout(b.R);
      const dist = Math.hypot(a.x - b.x, a.z - b.z);
      assert.ok(dist >= layA.planeHalf + layB.planeHalf + 100, `16-project stress pair ${a.repo}/${b.repo} plane gap too small`);
    }
  }
});

test('threads display mode forms a closed list (exchanges default, open and hover options)', () => {
  assert.deepEqual(THREAD_MODES, ['exchanges', 'open', 'hover']);
  assert.equal(DEFAULT_THREAD_MODE, 'exchanges');
  assert.equal(parseThreadsMode('exchanges'), 'exchanges');
  assert.equal(parseThreadsMode('open'), 'open');
  assert.equal(parseThreadsMode('hover'), 'hover');
  assert.equal(parseThreadsMode('v2'), 'exchanges');
  assert.equal(parseThreadsMode(null), 'exchanges');
});

test('NEURON shaders slice cleanly at uAt in fragment shader without per-vertex wy rejection', () => {
  assert.ok(!/wy\s*<=\s*uAt/.test(NEURON_VERTEX), 'vertex shader must never reject individual vertices by wy <= uAt (causes pipe-head stretched triangles)');
  assert.ok(!/min\s*\(\s*position\.y/.test(NEURON_VERTEX), 'vertex shader must not clamp position.y to uAt and squash top rings');
  assert.match(NEURON_VERTEX, /float\s+keep\s*=\s*st\s*<\s*4\.5/, 'vertex shader rejects only whole columns via st < 4.5');
  assert.match(NEURON_VERTEX, /vWorldY\s*=\s*pos\.y/, 'vertex shader passes undeformed world Y to fragment');
  assert.match(NEURON_FRAGMENT, /if\s*\(\s*vWorldY\s*>\s*uAt\s*\+\s*0\.05\s*\)\s*discard;/, 'fragment shader clips cleanly at uAt');
});

test('genealogy cleanly separates handoffs (same axis) from spawns (child lineage)', () => {
  const cParent = chainsOf([
    makeLife({ code: 'p1', startMs: NOW - 240 * MIN, endMs: NOW - 120 * MIN, successorCode: 'p2', succession: 'handoff', sess: { code: 'p1', repo: 'odea', role: 'PO' } }),
    makeLife({ code: 'p2', startMs: NOW - 120 * MIN, endMs: Infinity, sess: { code: 'p2', repo: 'odea', role: 'PO' } }),
  ])[0];
  const cChild = chainsOf([makeLife({ code: 'c1', startMs: NOW - 90 * MIN, endMs: Infinity, sess: { code: 'c1', repo: 'odea', role: 'Worker' } })])[0];
  const cGrand = chainsOf([makeLife({ code: 'g1', startMs: NOW - 30 * MIN, endMs: Infinity, sess: { code: 'g1', repo: 'odea', role: 'Sub' } })])[0];
  const g = buildGenealogy([cParent, cChild, cGrand], [
    { launcher: 'p1', child: 'c1', startMs: NOW - 90 * MIN },
    { launcher: 'c1', child: 'g1', startMs: NOW - 30 * MIN },
  ]);
  assert.equal(g.byRoot.get('p1').handoffs.length, 1);
  assert.equal(g.byRoot.get('p1').handoffs[0].toCode, 'p2');
  assert.deepEqual(ancestorsOf('g1', g.byRoot), ['c1', 'p1']);
  assert.deepEqual(descendantsOf('p1', g.byRoot), ['c1', 'g1']);
});

test('neuralFocusLinks highlights full lineage (ancestors, descendants, birth arcs) and all real threads', () => {
  const c1 = chainsOf([makeLife({ code: 'p1' })])[0];
  const c2 = chainsOf([makeLife({ code: 'c1' })])[0];
  const c3 = chainsOf([makeLife({ code: 'other' })])[0];
  const g = buildGenealogy([c1, c2, c3], [{ launcher: 'p1', child: 'c1', startMs: NOW - 60 * MIN }]);
  const threads = [
    { thread: 10, curves: [{ atMs: NOW - 10 * MIN, people: ['c1', 'other'] }], webs: [{ y0Ms: NOW - 20 * MIN, y1Ms: NOW + 60 * MIN, people: ['c1', 'other'] }] },
    { thread: 11, curves: [{ atMs: NOW - 180 * MIN, people: ['c1', 'p1'] }], webs: [] },
  ];
  const links = neuralFocusLinks({ thread: null, root: 'c1' }, threads, g.byRoot, NOW);
  assert.equal(links.people.get('c1'), 1);
  assert.equal(links.people.get('p1'), 0.92);
  assert.equal(links.people.get('other'), 0.72);
  assert.ok(links.forks.has('p1->c1'));
  assert.ok(links.threads.has(10));
  assert.ok(links.threads.has(11));
});

test('width depends strictly on context (zero diamond on activity spikes or hibernation), glow depends strictly on activity', () => {
  const flatCtxBursty = makeLife({
    code: 'flat', startMs: NOW - 180 * MIN, endMs: Infinity, working: false,
    hibernatedMs: NOW - 60 * MIN, wokenMs: null,
    context: [[NOW - 180 * MIN, 180000]],
    activity: [[NOW - 150 * MIN, 0], [NOW - 120 * MIN, 12], [NOW - 90 * MIN, 0]],
  });
  const noCtxBursty = makeLife({
    code: 'noctx', startMs: NOW - 180 * MIN, endMs: Infinity, working: true,
    context: [],
    activity: [[NOW - 150 * MIN, 0], [NOW - 120 * MIN, 12], [NOW - 90 * MIN, 0]],
  });
  const compacting = makeLife({
    code: 'comp', startMs: NOW - 180 * MIN, endMs: Infinity, working: true,
    context: [[NOW - 180 * MIN, 20000], [NOW - 95 * MIN, 210000], [NOW - 90 * MIN, 24000], [NOW - 10 * MIN, 195000]],
    activity: [[NOW - 95 * MIN, 10], [NOW - 90 * MIN, 10]],
  });
  const chains = [chainsOf([flatCtxBursty])[0], chainsOf([noCtxBursty])[0], chainsOf([compacting])[0]];
  const places = new Map([['flat', { x: 0, z: 0 }], ['noctx', { x: 120, z: 0 }], ['comp', { x: 240, z: 0 }]]);
  const cols = chains.map((chain) => ({ chain, place: places.get(chain[0].code) }));
  const mesh = buildNeuralTrunksMesh(cols, buildGenealogy(chains, []), {
    nowMs: NOW, from: NOW - 180 * MIN, rgbOf: () => [0.4, 0.7, 1], placeOf: (r) => places.get(r),
  });

  const ringsOf = (colIdx, cx) => {
    const byY = new Map();
    for (let i = 0; i < mesh.positions.length; i += 3) {
      const vi = i / 3;
      if (mesh.colIndices[vi] !== colIdx) continue;
      const y = Math.round(mesh.positions[i + 1]);
      if (byY.has(y)) continue;
      byY.set(y, { r: Math.hypot(mesh.positions[i] - cx, mesh.positions[i + 2]), act: mesh.activities[vi] });
    }
    return [...byY.entries()].sort((a, b) => a[0] - b[0]).map(([, v]) => v);
  };

  const flatRings = ringsOf(0, 0);
  const flatRadii = flatRings.map((p) => p.r);
  assert.ok(Math.max(...flatRadii) - Math.min(...flatRadii) < 1e-4, 'constant-context session keeps strictly constant width across activity burst, rest, and hibernation');
  const flatActs = flatRings.map((p) => p.act);
  assert.ok(Math.max(...flatActs) > 0.85 && Math.min(...flatActs) <= 0.08, 'activity glow still rises on bursts and dims cleanly in hibernation');

  const noCtxRings = ringsOf(1, 120);
  const noCtxRadii = noCtxRings.map((p) => p.r);
  assert.ok(Math.max(...noCtxRadii) - Math.min(...noCtxRadii) < 1e-4, 'session without context keeps constant thin width even during activity burst (zero diamond)');
  assert.ok(flatRadii[0] / noCtxRadii[0] >= 4.0, `high-context ribbon must be >=4x wider than no-context filament (${(flatRadii[0] / noCtxRadii[0]).toFixed(2)}x)`);

  const compRings = ringsOf(2, 240);
  const rPre = Math.max(...compRings.slice(0, Math.floor(compRings.length * 0.6)).map((p) => p.r));
  const rPost = Math.min(...compRings.slice(Math.floor(compRings.length * 0.45), Math.floor(compRings.length * 0.65)).map((p) => p.r));
  assert.ok(rPre / rPost >= 3.0, `compaction drops ribbon width sharply (${rPre.toFixed(1)} -> ${rPost.toFixed(1)})`);
  assert.ok(trunkRadiusAt(contextFactorAt(compacting, NOW - 95 * MIN)) / trunkRadiusAt(contextFactorAt(compacting, NOW - 90 * MIN)) >= 3.5);
  assert.equal(activityIntensityAt(flatCtxBursty, NOW - 30 * MIN, NOW), 0.06);
});

test('buildNeuralTrunksMesh caps geometry cleanly at nowMs, emits handoff seams, and preserves strong radial contrast', () => {
  const cParent = chainsOf([
    makeLife({
      code: 'p1', startMs: NOW - 180 * MIN, endMs: NOW - 90 * MIN, successorCode: 'p2', succession: 'handoff',
      context: [[NOW - 180 * MIN, 20000], [NOW - 92 * MIN, 220000]],
    }),
    makeLife({
      code: 'p2', startMs: NOW - 90 * MIN, endMs: Infinity, working: true,
      context: [[NOW - 90 * MIN, 15000], [NOW - 10 * MIN, 210000]],
      activity: [[NOW - 10 * MIN, 12]],
    }),
  ])[0];
  const cLight = chainsOf([makeLife({
    code: 'c1', startMs: NOW - 60 * MIN, endMs: Infinity, working: false,
    context: [[NOW - 60 * MIN, 18000]],
    sess: { code: 'c1', repo: 'odea', state: 'idle', role: 'Quiet', hibernated: false },
  })])[0];
  const places = new Map([['p1', { x: 0, z: 0 }], ['c1', { x: 140, z: 40 }]]);
  const cols = [{ chain: cParent, place: places.get('p1') }, { chain: cLight, place: places.get('c1') }];
  const g = buildGenealogy([cParent, cLight], [{ launcher: 'p1', child: 'c1', startMs: NOW - 60 * MIN }]);
  const mesh = buildNeuralTrunksMesh(cols, g, {
    nowMs: NOW, from: NOW - 240 * MIN, rgbOf: () => [0.4, 0.7, 1], placeOf: (r) => places.get(r),
  });
  const nowY = heightOf(NOW, NOW);
  let maxY = -Infinity, maxHeavyR = 0, maxLightR = 0;
  for (let i = 0; i < mesh.positions.length; i += 3) {
    const x = mesh.positions[i], y = mesh.positions[i + 1], z = mesh.positions[i + 2];
    const ci = mesh.colIndices[i / 3];
    if (y > maxY) maxY = y;
    if (ci === 0) maxHeavyR = Math.max(maxHeavyR, Math.hypot(x - 0, z - 0));
    if (ci === 1) maxLightR = Math.max(maxLightR, Math.hypot(x - 140, z - 40));
  }
  assert.ok(maxY <= nowY + 0.001, `no trunk ring should be built beyond nowMs (${maxY} <= ${nowY})`);
  assert.ok(maxHeavyR / maxLightR >= 3.0, `heavy active column should be >=3x wider than calm low-context column (${maxHeavyR.toFixed(1)} vs ${maxLightR.toFixed(1)})`);
  assert.ok(mesh.seams.some((s) => s > 0.5), 'handoff emits a flush seam vertex band directly on the trunk');
  assert.equal(mesh.birthArcs.length, 1);
  assert.equal(mesh.relayMarkers.length, 1);
});

test('dedupExchangeCurves preserves full exchange history without a 4-item cap while collapsing rapid bursts', () => {
  const curves = [
    { atMs: NOW - 200 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 198 * MIN, people: ['a', 'b'], human: true },
    { atMs: NOW - 170 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 150 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 130 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 110 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 90 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 70 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 50 * MIN, people: ['a', 'b'], human: false },
    { atMs: NOW - 20 * MIN, people: ['a', 'b'], human: false },
  ];
  const deduped = dedupExchangeCurves(curves, NOW);
  assert.equal(deduped.length, 9, 'burst within 6 min collapses to 1, all 9 spaced exchanges remain');
  assert.equal(deduped[0].human, true, 'human flag is preserved when collapsing a burst');
});

test('buildForestOverlays shows calm real exchanges at rest by default and subtracts unrelated arcs on hover', () => {
  const places = new Map([['a', { x: -80, z: 0 }], ['b', { x: 80, z: 40 }], ['c', { x: 240, z: -20 }]]);
  const openThread = {
    thread: 42,
    curves: [
      { atMs: NOW - 95 * MIN, people: ['a', 'b'], human: true, n: 1, node: { x: 0, z: 20 } },
      { atMs: NOW - 75 * MIN, people: ['a', 'b'], human: false, n: 1, node: { x: 0, z: 20 } },
      { atMs: NOW - 55 * MIN, people: ['a', 'b'], human: true, n: 1, node: { x: 0, z: 20 } },
      { atMs: NOW - 35 * MIN, people: ['a', 'b'], human: false, n: 1, node: { x: 0, z: 20 } },
      { atMs: NOW - 15 * MIN, people: ['a', 'b'], human: true, n: 2, node: { x: 0, z: 20 } },
    ],
    webs: [{ y0Ms: NOW - 100 * MIN, y1Ms: NOW + 100 * MIN, node: { x: 0, z: 20 }, people: ['a', 'b'], h: 120, talkedMs: NOW - 15 * MIN }],
  };
  const unrelatedThread = {
    thread: 43,
    curves: [
      { atMs: NOW - 120 * MIN, people: ['b', 'c'], human: false, n: 4, node: { x: 160, z: 10 } },
      { atMs: NOW - 80 * MIN, people: ['b', 'c'], human: false, n: 2, node: { x: 160, z: 10 } },
    ],
    webs: [],
  };
  const threadMeta = new Map([
    [42, { subject: 'Design', open: true, hasHuman: true, openedAtMs: NOW - 120 * MIN, closedAtMs: null }],
    [43, { subject: 'Other', open: false, hasHuman: false, openedAtMs: NOW - 180 * MIN, closedAtMs: NOW - 60 * MIN }],
  ]);
  const birthArcs = [
    { parentRoot: 'a', childRoot: 'b', parentPlace: places.get('a'), childPlace: places.get('b'), y: 2000, atMs: NOW - 90 * MIN, rgb: [0.4, 0.7, 1] },
    { parentRoot: 'b', childRoot: 'c', parentPlace: places.get('b'), childPlace: places.get('c'), y: 2100, atMs: NOW - 70 * MIN, rgb: [0.4, 0.7, 1] },
  ];
  const palette = { mint: [0.6, 1, 0.8], gold: [1, 0.8, 0.3], cyan: [0.2, 0.8, 1], trace: [0.7, 0.9, 0.9], silver: [0.85, 0.9, 0.96] };
  const base = {
    birthArcs, threads: [openThread, unrelatedThread], threadMeta, openedMap: new Map(),
    placeOf: (r) => places.get(r), rgbOf: () => [0.4, 0.7, 1],
    atMs: NOW, atY: 2640, yOff: 0, nowMs: NOW, palette,
  };

  const restDefault = buildForestOverlays({
    ...base, threadsMode: 'exchanges', focus: 0, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set(),
  });
  assert.ok(restDefault.segments.length >= 7 * 12, 'default exchanges mode renders all spaced exchanges at rest');
  const agentSegs = restDefault.segments.filter((s) => s.gold === 0);
  const goldSegs = restDefault.segments.filter((s) => s.gold === 1);
  assert.ok(agentSegs.length > 0 && agentSegs.every((s) => s.o <= 0.42), 'agent-agent rest exchange arcs keep calm low opacity');
  assert.ok(goldSegs.length > 0 && goldSegs.every((s) => s.o >= 0.50 && s.w >= 2.4), 'human gold arcs stand out clearly in width and opacity over agent-agent arcs');

  const restHoverOnly = buildForestOverlays({
    ...base, threadsMode: 'hover', focus: 0, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set(),
  });
  assert.ok(restHoverOnly.segments.length < restDefault.segments.length, 'hover-only mode hides threads at rest (only subtle dashed birth arcs remain)');

  const restOpen = buildForestOverlays({
    ...base, threadsMode: 'open', focus: 0, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set(),
  });
  assert.ok(restOpen.segments.length > restHoverOnly.segments.length, 'open mode draws open-thread canopy bridges');
  assert.ok(restOpen.segments.some((s) => s.gold === 1 && s.o >= 0.80 && s.w >= 3.0), 'open mode highlights human threads in luminous gold');

  const focusedOnA = buildForestOverlays({
    ...base, threadsMode: 'exchanges', focus: 1, linkedThreads: new Set([42]), linkedPeople: new Map([['a', 1], ['b', 0.92]]), linkedForks: new Set(['a->b']),
  });
  assert.ok(focusedOnA.segments.every((s) => s.a[0] <= 85 && s.b[0] <= 85), 'hover subtracts all unrelated threads and birth arcs touching c (x=240)');
  assert.ok(focusedOnA.segments.some((s) => s.o >= 0.88 && s.gold === 1), 'focused human exchanges and lineage light up crisply in gold');
});

test('human threads (1-on-1 and multi-agent) anchor directly to the golden human orb position in exchanges, open, and hover modes', () => {
  const places = new Map([['po', { x: 200, z: 120 }], ['dev', { x: 360, z: 40 }]]);
  const humanPlace = { x: -240, z: 260 };
  const directHuman = {
    thread: 2613,
    curves: [
      { atMs: NOW - 45 * MIN, people: ['po'], human: true, n: 2, node: { x: 200, z: 120 } },
      { atMs: NOW - 15 * MIN, people: ['po'], human: true, n: 1, node: { x: 200, z: 120 } },
    ],
    webs: [],
  };
  const multiHuman = {
    thread: 6879,
    curves: [
      { atMs: NOW - 30 * MIN, people: ['po', 'dev'], human: true, n: 2, node: { x: 280, z: 80 } },
    ],
    webs: [{ y0Ms: NOW - 60 * MIN, y1Ms: NOW + 60 * MIN, node: { x: 280, z: 80 }, people: ['po', 'dev'], h: 120, talkedMs: NOW - 30 * MIN }],
  };
  const threadMeta = new Map([
    [2613, { subject: 'Direct Louis', open: true, hasHuman: true, openedAtMs: NOW - 120 * MIN, closedAtMs: null }],
    [6879, { subject: 'Team Louis', open: true, hasHuman: true, openedAtMs: NOW - 120 * MIN, closedAtMs: null }],
  ]);
  const palette = { mint: [0.6, 1, 0.8], gold: [1, 0.8, 0.36], cyan: [0.2, 0.8, 1], trace: [0.7, 0.9, 0.9], silver: [0.85, 0.9, 0.96] };
  const base = {
    birthArcs: [], threads: [directHuman, multiHuman], threadMeta, openedMap: new Map(),
    placeOf: (r) => places.get(r), rgbOf: () => [0.4, 0.7, 1], humanPlace,
    atMs: NOW, atY: 2640, yOff: 0, nowMs: NOW, palette,
  };
  const ex = buildForestOverlays({ ...base, threadsMode: 'exchanges', focus: 0, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set() });
  const op = buildForestOverlays({ ...base, threadsMode: 'open', focus: 0, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set() });
  const hv = buildForestOverlays({ ...base, threadsMode: 'hover', focus: 1, linkedThreads: new Set([2613]), linkedPeople: new Map([['po', 1]]), linkedForks: new Set() });
  for (const [label, res] of [['exchanges', ex], ['open', op], ['hover', hv]]) {
    assert.ok(res.segments.length >= 14, `${label} renders human gold arcs`);
    assert.ok(res.segments.every((s) => s.gold === 1), `${label} marks all human arcs as gold`);
    const startsAtHuman = res.segments.some((s) => Math.hypot(s.a[0] - humanPlace.x, s.a[2] - humanPlace.z) < 1e-3);
    const endsAtAgent = res.segments.some((s) => Math.hypot(s.b[0] - 200, s.b[2] - 120) < 1e-3);
    assert.ok(startsAtHuman, `${label} gold filaments start directly at the golden human orb (${humanPlace.x}, ${humanPlace.z})`);
    assert.ok(endsAtAgent, `${label} gold filaments connect cleanly to the agent pylon`);
  }
});

test('GPU replay shaders clip overlays by uAt/uOff, glide the human orb in O(1), and reuse pre-allocated instanced buffers with zero rebuilds across replay ticks', () => {
  assert.match(OVERLAY_VERTEX, /uniform\s+float\s+uAt;/, 'overlay vertex shader clips on GPU via uAt');
  assert.match(OVERLAY_VERTEX, /uniform\s+float\s+uOff;/, 'overlay vertex shader shifts by uOff');
  assert.match(OVERLAY_FRAGMENT, /vGold/, 'overlay fragment shader renders distinct luminous gold');
  assert.match(CROWN_VERTEX, /attribute\s+vec4\s+iPosSize;/, 'working tips use instanced billboard attributes');
  assert.match(HUMAN_ORB_FRAGMENT, /uGold/, 'human orb shader uses gold token');
  assert.match(HUMAN_SPINE_VERTEX, /uAt/, 'human time spine tracks uAt on GPU');

  const places = new Map([['a', { x: -100, z: 0 }], ['b', { x: 100, z: 0 }]]);
  const humanPlace = { x: 0, z: 220 };
  const thread = {
    thread: 7,
    curves: [
      { atMs: NOW - 120 * MIN, people: ['a', 'b'], human: true, n: 1, node: { x: 0, z: 0 } },
      { atMs: NOW - 30 * MIN, people: ['a', 'b'], human: false, n: 1, node: { x: 0, z: 0 } },
    ],
    webs: [{ y0Ms: NOW - 120 * MIN, y1Ms: NOW + 60 * MIN, node: { x: 0, z: 0 }, people: ['a', 'b'], h: 120, talkedMs: NOW - 30 * MIN }],
  };
  const palette = { mint: [0.6, 1, 0.8], gold: [1, 0.8, 0.36], cyan: [0.2, 0.8, 1], trace: [0.7, 0.9, 0.9], silver: [0.85, 0.9, 0.96] };
  const threadMeta = new Map([[7, { subject: 'Replay', open: true, hasHuman: true, openedAtMs: NOW - 130 * MIN, closedAtMs: null }]]);
  const s1 = buildForestOverlays({
    threadsMode: 'open', birthArcs: [], threads: [thread], threadMeta, openedMap: new Map(),
    placeOf: (r) => places.get(r), rgbOf: () => [0.4, 0.7, 1], humanPlace, atMs: NOW - 90 * MIN, atY: 1200, yOff: 0, nowMs: NOW,
    focus: 0, fullHistory: true, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set(), palette,
  });
  const s2 = buildForestOverlays({
    threadsMode: 'open', birthArcs: [], threads: [thread], threadMeta, openedMap: new Map(),
    placeOf: (r) => places.get(r), rgbOf: () => [0.4, 0.7, 1], humanPlace, atMs: NOW - 10 * MIN, atY: 2400, yOff: 0, nowMs: NOW,
    focus: 0, fullHistory: true, linkedThreads: new Set(), linkedPeople: new Map(), linkedForks: new Set(), palette,
  });
  assert.deepEqual(s1.segments, s2.segments, 'fullHistory overlays are strictly time-invariant across replay instants');
  assert.ok(s1.segments.every((s) => s.kind === 1 && Number.isFinite(s.yOpen) && Number.isFinite(s.yClose)), 'open canopy bridges encode GPU [yOpen, yClose] windows');

  let geoCreated = 0, geoDisposed = 0;
  class Attr { constructor(arr) { this.array = arr; this.needsUpdate = false; } setUsage() { return this; } }
  class Geo {
    constructor() { geoCreated += 1; this.attributes = new Map(); this.userData = {}; this.instanceCount = 0; }
    setAttribute(k, v) { this.attributes.set(k, v); }
    getAttribute(k) { return this.attributes.get(k); }
    setIndex() {}
    dispose() { geoDisposed += 1; }
  }
  class Vec3 { constructor(x = 0, y = 0, z = 0) { this.x = x; this.y = y; this.z = z; } set(x, y, z) { this.x = x; this.y = y; this.z = z; } }
  const stubThree = {
    Group: class { constructor() { this.children = []; this.visible = true; } add(...a) { this.children.push(...a); } remove() {} clear() {} },
    Scene: class { add() {} },
    OrthographicCamera: class {},
    PlaneGeometry: Geo,
    SphereGeometry: Geo,
    CylinderGeometry: Geo,
    BufferGeometry: Geo,
    InstancedBufferGeometry: Geo,
    Float32BufferAttribute: Attr,
    InstancedBufferAttribute: Attr,
    BufferAttribute: Attr,
    DataTexture: class { constructor(d) { this.image = { data: d }; } dispose() {} },
    ShaderMaterial: class { constructor(o) { Object.assign(this, o); } dispose() {} },
    Mesh: class { constructor(g, m) { this.geometry = g; this.material = m; this.visible = true; this.position = new Vec3(); } },
    Color: class { constructor(r, g, b) { this.r = r; this.g = g; this.b = b; } },
    Vector2: class { constructor(x = 0, y = 0) { this.x = x; this.y = y; } set(x, y) { this.x = x; this.y = y; } },
    Vector3: Vec3,
    DoubleSide: 2, AdditiveBlending: 2, NormalBlending: 1, RGBAFormat: 1, FloatType: 1, LinearFilter: 1, NearestFilter: 1, DynamicDrawUsage: 35048,
  };
  const nf = makeNeuralForest(stubThree, false);
  setNeuralHuman(nf, { place: humanPlace, visible: true, spineBotY: 600 });
  setNeuralOverlays(nf, s1);
  const createdAfterSet = geoCreated;
  const disposedAfterSet = geoDisposed;
  const tips = [{ x: 0, y: 1000, z: 0, r: 1, g: 0.8, b: 0.3, lit: 1 }];
  for (let tick = 0; tick < 60; tick++) {
    const atY = 1000 + tick * 20;
    tips[0].y = atY;
    frameNeuralForest(nf, { atY, yOff: 0, focus: 0, filter: 0, timeSec: tick * 0.016, width: 1280, height: 720, humanDim: 1 });
    updateNeuralCrowns(nf, tips, 1, 0);
  }
  assert.equal(geoCreated, createdAfterSet, '60 replay ticks with human orb create zero geometries');
  assert.equal(geoDisposed, disposedAfterSet, '60 replay ticks with human orb dispose zero geometries');
  assert.equal(nf.human.orbMesh.position.x, humanPlace.x);
  assert.equal(nf.human.orbMesh.position.z, humanPlace.z);
  assert.equal(nf.human.orbMesh.position.y, 1000 + 59 * 20 + 12, 'human orb advances strictly with atY during replay');
  assert.equal(nf.overlayBuilds, 1, 'overlays built once before replay');
});

test('visibleForestLabelThreads avoids label clutter at rest in exchanges/hover modes and shows open threads in open mode', () => {
  const tOpen = { thread: 1, curves: [], webs: [] };
  const tClosed = { thread: 2, curves: [], webs: [] };
  const openedMap = new Map([[1, { opened: NOW - 100 * MIN, closed: Infinity }], [2, { opened: NOW - 100 * MIN, closed: NOW - 30 * MIN }]]);
  const common = { threads: [tOpen, tClosed], threadMeta: new Map(), openedMap, atMs: NOW, nowMs: NOW };

  assert.deepEqual(visibleForestLabelThreads({ ...common, threadsMode: 'exchanges', activePick: null, linkedThreads: new Set() }), []);
  assert.deepEqual(visibleForestLabelThreads({ ...common, threadsMode: 'hover', activePick: null, linkedThreads: new Set() }), []);
  assert.deepEqual(visibleForestLabelThreads({ ...common, threadsMode: 'open', activePick: null, linkedThreads: new Set() }).map((t) => t.thread), [1]);
  assert.deepEqual(visibleForestLabelThreads({ ...common, threadsMode: 'exchanges', activePick: 'a', linkedThreads: new Set([2]) }).map((t) => t.thread), [2]);
});

test('isThreadOpenAt, isHumanThread, and hoverSummaryOf produce clear genealogy and thread list summaries', () => {
  const openedMap = new Map([[1, { opened: NOW - 100 * MIN, closed: Infinity }], [2, { opened: NOW - 100 * MIN, closed: NOW - 30 * MIN }]]);
  assert.equal(isThreadOpenAt(1, new Map(), openedMap, NOW, NOW), true);
  assert.equal(isThreadOpenAt(2, new Map(), openedMap, NOW, NOW), false);

  const cP = chainsOf([makeLife({ code: 'p1', sess: { code: 'p1', repo: 'odea', role: 'Architecte' } })])[0];
  const cC = chainsOf([makeLife({ code: 'c1', sess: { code: 'c1', repo: 'odea', role: 'Expert 3D' } })])[0];
  const g = buildGenealogy([cP, cC], [{ launcher: 'p1', child: 'c1', startMs: NOW - 45 * MIN }]);
  const thread = { thread: 1, curves: [{ atMs: NOW - 10 * MIN, people: ['p1', 'c1'], human: true, n: 3 }], webs: [] };
  assert.equal(isHumanThread(thread, new Map()), true);

  const ctx = {
    columns: [{ chain: cP, place: { x: 0, z: 0 } }, { chain: cC, place: { x: 90, z: 0 } }],
    genealogy: g, threads: [thread], threadMeta: new Map(), openedMap,
    subjects: new Map([['1', 'Forêt Neuronale']]), nameOf: (s) => s.role, atMs: NOW, nowMs: NOW,
  };
  const sChild = hoverSummaryOf('c1', ctx);
  assert.equal(sChild.kind, 'session');
  assert.equal(sChild.parentName, 'Architecte');
  assert.equal(sChild.openThreads, 1);
  assert.equal(sChild.humanThreads, 1);
  assert.equal(sChild.threads.length, 1);
  assert.equal(sChild.threads[0].subject, 'Forêt Neuronale');
  assert.equal(sChild.threads[0].hasHuman, true);

  const sThread = hoverSummaryOf('thread:1', ctx);
  assert.equal(sThread.kind, 'thread');
  assert.equal(sThread.isOpen, true);
  assert.equal(sThread.hasHuman, true);
  assert.equal(sThread.messages, 3);
});
