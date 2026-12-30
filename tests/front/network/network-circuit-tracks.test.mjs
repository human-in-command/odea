import test from 'node:test';
import assert from 'node:assert/strict';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.ts';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIT } from '../../../web/js/network/network-palette-pure.ts';
import { chamferRing, circuitRibbonOf, circuitShownTracks, circuitTrackWidth, dedupeTrackWays, heatTier, HEAT_TIERS, ringAcrossProfile, ringPerpProfile, tierFinish, tierPadOpacity, tierTrackOpacity, trackHeat, trackOpacity, CIRCUIT_HUMAN, CIRCUIT_ROUTING, trackLift } from '../../../web/js/network/network-circuit-tracks-pure.ts';
import { ROUND, clearSpot, lengthOf, pointAt, trackRouter, waysOf } from '../../../web/js/network/network-city-tracks-pure.ts';
import { planCity } from '../../../web/js/network/network-city-plan-pure.ts';
import { layoutProjectRadial } from '../../../web/js/network/network-circuit-layout-pure.ts';

test('a track is as wide as those who take part, capped below diagonal step', () => {
  assert.deepEqual([2, 3, 5, 20].map((n) => Math.round(circuitTrackWidth(n) * 10) / 10), [4, 5.8, 7.5, 7.5]);
  assert.ok(circuitTrackWidth(100) <= 7.5);
  assert.ok(circuitTrackWidth(100) < 11 / Math.SQRT2);
});

test('brightness rises with the messages of the last hour, and human rest opacity sits around 0.68-0.72', () => {
  assert.deepEqual([0, 1, 8, 30, 500].map(trackHeat), [0, 0.2, 0.6, 1, 1]);
  assert.equal(Math.round(trackOpacity(0, false, false) * 1000) / 1000, 0.405);
  assert.equal(Math.round(trackOpacity(1, false, true) * 1000) / 1000, 0.892);
  assert.equal(Math.round(trackOpacity(1, true, true) * 100) / 100, 0.97);
  const darkRest = trackOpacity(0, true, false);
  const lightRest = trackOpacity(0, true, true);
  assert.ok(darkRest >= 0.67 && darkRest <= 0.72, `dark rest ${darkRest}`);
  assert.ok(lightRest >= 0.68 && lightRest <= 0.73, `light rest ${lightRest}`);
});

test('a human track lightens while a message is carried or the place is busy, in the dark theme', () => {
  assert.deepEqual([trackLift(1, 0), trackLift(0, 0), trackLift(0, 1)], [0.55, 0, 0.45]);
  const lum = (hex) => [1, 3, 5].reduce((s, i) => s + parseInt(hex.slice(i, i + 2), 16), 0);
  assert.ok(lum(CIRCUIT_GOLD_LIT) > lum(CIRCUIT_GOLD_HOT), 'the lit gold is brighter than the rest gold');
  assert.notEqual(CIRCUIT_GOLD_LIT, CIRCUIT_GOLD_HOT);
});

test('the human\'s ground tracks are a luminous warm gold and cross-repo agent tracks are metallic silver', () => {
  assert.equal(CIRCUIT_GOLD_HOT, '#ffcc5c');
  assert.equal(CIRCUIT_GOLD_LIT, '#ffe7a3');
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(CIRCUIT_GOLD_HOT.slice(i, i + 2), 16));
  const hue = (60 * (g - b)) / (Math.max(r, g, b) - Math.min(r, g, b));
  assert.ok(r >= g && g > b, 'warm: red over green over blue');
  assert.ok(hue >= 39 && hue <= 42, `gold hue, got ${hue}`);
  assert.ok((Math.max(r, g, b) - Math.min(r, g, b)) / Math.max(r, g, b) >= 0.6, 'saturated');
  assert.ok(r + g + b > 168 + 120 + 32, 'brighter than the city gold it follows');
  for (const hex of [CIRCUIT_CROSS.dark, CIRCUIT_CROSS.light]) {
    const [cr, cg, cb] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    const spread = Math.max(cr, cg, cb) - Math.min(cr, cg, cb);
    assert.ok(spread <= 30, `neutral silver ${hex} (spread ${spread})`);
  }
});

test('dedupeTrackWays eliminates coincident trunks while preserving distinct parallel tracks and split branches', () => {
  const t1 = { way: [{ x: 0, z: 0 }, { x: 44, z: 0 }], width: 5, priority: 100 };
  const t2 = { way: [{ x: 0, z: 0 }, { x: 22, z: 0 }, { x: 33, z: 11 }], width: 3, priority: 90 };
  const t3 = { way: [{ x: 0, z: 0 }, { x: 22, z: 0 }, { x: 33, z: -11 }], width: 3, priority: 80 };
  const exact = { way: [{ x: 10, z: 0.2 }, { x: 30, z: 0.2 }], width: 5, priority: 70 };
  const parallel = { way: [{ x: 0, z: 5 }, { x: 22, z: 5 }, { x: 33, z: -6 }], width: 5, priority: 60 };
  const res = dedupeTrackWays([t1, t2, t3, exact, parallel]);
  assert.equal(res[0].ways.length, 1);
  assert.deepEqual(res[0].ways[0], [{ x: 0, z: 0 }, { x: 44, z: 0 }]);
  assert.equal(res[1].ways.length, 1);
  assert.deepEqual(res[1].ways[0], [{ x: 22, z: 0 }, { x: 33, z: 11 }]);
  assert.equal(res[2].ways.length, 1);
  assert.deepEqual(res[2].ways[0], [{ x: 22, z: 0 }, { x: 33, z: -11 }]);
  assert.equal(res[3].ways.length, 0, 'coincident track within 0.6 unit is deduplicated');
  assert.equal(res[4].ways.length, 1, 'distinct parallel track keeps full route to diagonal');
});

test('circuitRibbonOf builds 3D chamfered geometry, welds interior T-junctions, and prevents endpoint spikes', () => {
  const trunks = [{ a: { x: -40, z: 0 }, b: { x: 40, z: 0 }, width: 6 }];
  const branch = [{ x: -20, z: 20 }, { x: 0, z: 0 }];
  const { points, normals } = circuitRibbonOf(branch, 4, 1.3, trunks);
  assert.equal(points.length, 72);
  assert.equal(normals.length, 72);
  for (let i = 0; i < normals.length; i += 3) {
    assert.ok(Math.abs(Math.hypot(normals[i], normals[i + 1], normals[i + 2]) - 1) < 1e-6);
    assert.ok(normals[i + 1] > 0, 'surface normal points upward');
    assert.ok(Math.abs(normals[i] * 1 + normals[i + 2] * -1) < 1e-6, '3D normal orthogonal to segment direction');
  }
  const minEndZ = Math.min(...points.filter((_, i) => i % 3 === 2));
  assert.ok(minEndZ >= 2.4 && minEndZ <= 3.1, `branch end z=${minEndZ} welds 0.5 inside trunk edge z=3`);
  assert.deepEqual(ringAcrossProfile(6), [1, -1, 1, 1, -1, -1]);
  const radial = ringPerpProfile(4);
  assert.equal(radial.length, 48);
  assert.deepEqual(radial.slice(0, 6).map((v) => Math.round(v)), [1, 0, 1, 0, 0, 1]);
  const ring3d = chamferRing({ x: 0, z: 0 }, 4.8, 2.9, 2.03, 0.34, 48);
  assert.equal(ring3d.points.length, 48 * 4 * 6 * 3);
  assert.equal(ring3d.normals.length, 48 * 4 * 6 * 3);
});

test('circuitRibbonOf assigns per-segment 3D normals across 45-degree bends and avoids dangling endpoint bevels', () => {
  const bent = circuitRibbonOf([{ x: 0, z: 0 }, { x: 20, z: 0 }, { x: 40, z: 20 }], 4, 1.3);
  for (let i = 0; i < 72; i += 3) {
    assert.ok(Math.abs(bent.normals[i]) < 1e-6, 'first segment along +x has zero nx');
  }
  const s2 = Math.SQRT1_2;
  for (let i = 72; i < 144; i += 3) {
    assert.ok(Math.abs(bent.normals[i] * s2 + bent.normals[i + 2] * s2) < 1e-6, '45-deg segment normal is orthogonal to (s2, 0, s2)');
  }
  const trunks = [{ a: { x: 0, z: -20 }, b: { x: 0, z: 20 }, width: 8 }, { a: { x: 7, z: -20 }, b: { x: 7, z: 20 }, width: 8 }];
  assert.equal(circuitRibbonOf([{ x: 0, z: 0 }, { x: 7, z: 0 }], 4, 1.3, trunks).points.length, 0, 'collapsed bridge micro-stub omitted');
  const diagEnd = [{ a: { x: 11, z: 0 }, b: { x: 22, z: -11 }, width: 7.5 }];
  const parallel = circuitRibbonOf([{ x: 0, z: 0 }, { x: 11, z: 0 }], 5, 1.3, diagEnd);
  const xs = parallel.points.filter((_, idx) => idx % 3 === 0);
  assert.equal(Math.max(...xs), 11, 'parallel end meeting trunk endpoint stays flush without asymmetric bevel spike');
});

const plots = [{ repo: 'a', x: -260, z: 120, R: 150 }, { repo: 'b', x: 260, z: 120, R: 150 }];
const towers = [['a1', -300, 80], ['a2', -220, 80], ['a3', -260, 190], ['a4', -340, 150], ['b1', 220, 90], ['b2', 300, 160], ['b3', 250, 200]]
  .map(([id, x, z]) => ({ id, x, z, r: 12, repo: id[0] })).concat({ id: 'me', x: 0, z: 0, r: CIRCUIT_HUMAN, repo: '' });
const nets = [{ id: 't1', ends: ['a1', 'a2'] }, { id: 't2', ends: ['a1', 'a2', 'a3', 'a4'] }, { id: 't3', ends: ['b1', 'b2', 'b3', 'me'] },
  { id: 't4', ends: ['a2', 'me'] }, { id: 't5', ends: ['b1', 'me'] }, { id: 't6', ends: ['a3', 'b3'] }];
const laid = (how) => { const router = trackRouter(towers, plots, nets, new Map(), how); router.lay(); return router.board; };
const circuit = { ...CIRCUIT_ROUTING, human: 'me' };

const cityBoard = [
  ['t1', [['a1', 80, 2]]],
  ['t2', [['a1', 53, 3], ['a2', 71, 3], ['a3', 74, 3], ['a4', 79, 3]]],
  ['t4', [['a2', 252, 3]]],
  ['t3', [['b1', 47, 3], ['b3', 84, 3], ['b2', 105, 3], ['me', 264, 3]]],
  ['t5', [['b1', 266, 5]]],
  ['t6', [['a3', 517, 3]]],
];

test('without settings the board is the one the city laid before the Circuit had any', () => {
  assert.deepEqual([...laid(undefined)].map(([id, l]) => [id, l.tracks.map((t) => [t.end, Math.round(lengthOf(t.points)), t.points.length])]), cityBoard);
  assert.ok([...laid(undefined).values()].every((l) => l.tracks.every((t) => !t.drawn)));
});

test('tracks of a thread join in a trunk, and a message still has the whole way', () => {
  const board = laid(circuit), joined = [...board.values()].flatMap((l) => l.tracks.filter((t) => t.drawn).map((t) => [l, t]));
  assert.ok(joined.length > 0);
  for (const [l, t] of joined) {
    assert.ok(lengthOf(t.drawn) < lengthOf(t.points));
    const way = waysOf(l, l.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')))).ways.get(t.end);
    assert.deepEqual(way.at(-1), l.pad);
  }
});

test('no two rings overlap, none is under a tower, and a ring of the human stands near the session', () => {
  const board = laid(circuit);
  const hubs = [...board].map(([id, l]) => [id, waysOf(l, l.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')))).hub]);
  for (const [i, [a, p]] of hubs.entries()) {
    for (const [b, q] of hubs.slice(i + 1)) assert.ok(Math.hypot(p.x - q.x, p.z - q.z) >= 2 * ROUND - 1, `${a} and ${b}`);
    for (const t of towers) assert.ok(Math.hypot(p.x - t.x, p.z - t.z) > t.r, `${a} under ${t.id}`);
  }
  for (const [id, session] of [['t4', 'a2'], ['t5', 'b1']]) {
    const hub = hubs.find(([k]) => k === id)[1], s = towers.find((t) => t.id === session);
    assert.ok(Math.hypot(hub.x - s.x, hub.z - s.z) < Math.hypot(hub.x, hub.z), id);
  }
});

test('a hidden participant leaves the others their whole way, not a branch off a trunk no one draws', () => {
  const tracks = [{ end: 'a', drawn: undefined }, { end: 'b', drawn: 'to the trunk' }, { end: 'c', drawn: 'to the trunk' }];
  const shown = (hidden) => circuitShownTracks(tracks, ['a', 'b', 'c'], (e) => e !== hidden).map((s) => [s.track.end, s.trunk]);
  assert.deepEqual(shown(null), [['a', undefined], ['b', 'to the trunk'], ['c', 'to the trunk']]);
  assert.deepEqual(shown('a'), [['b', undefined], ['c', undefined]]);
});

test('the ring of a track of two reaches the one free stretch, beyond where the city looks', () => {
  const laidNet = { sig: 'a@0 b@1', tracks: [{ net: 'n', end: 'a', points: [{ x: 0, z: 0 }, { x: 400, z: 0 }] }], cells: [], pad: null };
  const wide = [{ id: 'a', repo: 'p', x: 0, z: 0, r: 360 }, { id: 'b', repo: 'p', x: 400, z: 0, r: 12 }];
  const at = pointAt(laidNet.tracks[0].points, clearSpot(laidNet, new Map([['n', laidNet]]), wide, 'me'));
  assert.ok(at.x >= 360 + ROUND && at.x <= 400 - 12 - ROUND, `${at.x}`);
});

test('a project of sixty where nobody launched anybody crosses no more than in the city', () => {
  let seed = 3; const rnd = (n) => { seed = (seed * 48271) % 2147483647; return seed % n; };
  const members = Array.from({ length: 60 }, (_, i) => ({ id: `s${i}`, started: 1000 + i, repo: 'p', code: `c${i}`, launcher: null, isMine: true }));
  const threads = Array.from({ length: 30 }, (_, k) => { const who = new Set(); while (who.size < (k % 4 ? 2 : 4)) who.add(`s${rnd(60)}`); return { id: `t${k}`, ends: [...who] }; });
  const crossings = (circuit) => {
    const at = circuit ? layoutProjectRadial(members, threads).seats
      : new Map(planCity(members.map((m) => ({ ...m })), { ...G5, nets: threads }).m.map((n) => [n.id, { x: n.lx, z: n.lz }]));
    const lines = threads.flatMap(({ ends }, k) => {
      const p = ends.map((e) => at.get(e)), mid = { x: p.reduce((s, q) => s + q.x, 0) / p.length, z: p.reduce((s, q) => s + q.z, 0) / p.length };
      return p.length === 2 ? [[p[0], p[1], k]] : p.map((q) => [q, mid, k]);
    });
    const side = (a, b, c) => Math.sign((b.x - a.x) * (c.z - a.z) - (b.z - a.z) * (c.x - a.x));
    return lines.reduce((sum, [a, b, k], i) => sum + lines.slice(i + 1).filter(([c, d, o]) => o !== k
      && side(a, b, c) * side(a, b, d) < 0 && side(c, d, a) * side(c, d, b) < 0).length, 0);
  };
  const circuit = crossings(true), city = crossings(false);
  assert.ok(circuit <= city, `${circuit} against ${city}`);
});

test('a ring rather touches another ring than go under a tower', () => {
  const track = (end, x1) => ({ sig: 'a@0 b@1', tracks: [{ net: 'n', end, points: [{ x: 0, z: 0 }, { x: x1, z: 0 }] }], cells: [], pad: null });
  const mine = track('a', 400), other = { ...track('a', 1), pad: { x: 374, z: 0 } };
  const wide = [{ id: 'a', repo: 'p', x: 0, z: 0, r: 360 }, { id: 'b', repo: 'p', x: 400, z: 0, r: 12 }];
  const at = pointAt(mine.tracks[0].points, clearSpot(mine, new Map([['n', mine], ['o', other]]), wide, 'me'));
  assert.ok(at.x >= 360 + ROUND - 2.7 && at.x <= 388 - ROUND + 2.7, `${at.x}`);
});

test('a ring left under another by the first pass moves off it', () => {
  const at = (id, x, z, r) => ({ id, repo: 'p', x, z, r });
  const spots = [at('a', 130, 0, 12), at('b', 270, 0, 12), at('c', 200, -150, 130), at('d', 200, 150, 130)];
  const kept = (id, ...ends) => [id, { sig: ends.map((t) => `${t.id}@${t.x},${t.z}`).join(' '), cells: [[]], pad: null,
    tracks: [{ net: id, end: ends[0].id, points: ends.map(({ x, z }) => ({ x, z })) }] }];
  const short = kept('n', spots[0], spots[1]);
  short[1].spot = 0.5;
  const router = trackRouter(spots, [{ repo: 'p', x: 200, z: 0, R: 400 }], [{ id: 'n', ends: ['a', 'b'] }, { id: 'o', ends: ['c', 'd'] }],
    new Map([short, kept('o', spots[2], spots[3])]), { human: 'me' });
  router.lay();
  const [p, q] = [...router.board.values()].map((l) => pointAt(l.tracks[0].points, l.spot));
  assert.ok(Math.hypot(p.x - q.x, p.z - q.z) >= 2 * ROUND - 1, `${p.x},${p.z} on ${q.x},${q.z}`);
});

test('a ring of a thread without the human stays off their circle', () => {
  const laidNet = { sig: 'a@-100,0 b@100,0', tracks: [{ net: 'n', end: 'a', points: [{ x: -100, z: 0 }, { x: 100, z: 0 }] }], cells: [], pad: null };
  const towers = [{ id: 'a', repo: 'p', x: -100, z: 0, r: 8 }, { id: 'b', repo: 'p', x: 100, z: 0, r: 8 }, { id: 'me', repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const at = pointAt(laidNet.tracks[0].points, clearSpot(laidNet, new Map([['n', laidNet]]), towers, 'me'));
  assert.ok(Math.hypot(at.x, at.z) >= 70, `${at.x}`);
});

test('a ring rather bites a tower by a hair than touch another ring', () => {
  const laidNet = { sig: 'a@0 c@600', tracks: [{ net: 'n', end: 'a', points: [{ x: 0, z: 0 }, { x: 600, z: 0 }] }], cells: [], pad: null };
  const towers = [{ id: 'a', repo: 'p', x: 0, z: 0, r: 360 }, { id: 'b', repo: 'p', x: 400, z: 0, r: 22.4 }, { id: 'c', repo: 'p', x: 600, z: 0, r: 149.6 }];
  const other = { ...laidNet, pad: { x: 437, z: 0 } };
  const at = pointAt(laidNet.tracks[0].points, clearSpot(laidNet, new Map([['n', laidNet], ['o', other]]), towers, 'me'));
  assert.ok(at.x < 400, `${at.x}`);
});

test('circuitRibbonOf produces identical geometry with cached trunk keys on 61 and 92 sessions', () => {
  const makeWays = (nSessions) => {
    let seed = 42 + nSessions;
    const rnd = (n) => { seed = (seed * 48271) % 2147483647; return seed % n; };
    const seats = Array.from({ length: nSessions }, (_, i) => {
      const ring = 1 + (i % 3);
      const angle = (i / nSessions) * Math.PI * 2;
      return { x: Math.round(Math.cos(angle) * ring * 90), z: Math.round(Math.sin(angle) * ring * 90) };
    });
    const hubs = [];
    const items = [];
    for (let k = 0; k < Math.round(nSessions * 1.5); k++) {
      const a = seats[rnd(nSessions)];
      const b = seats[rnd(nSessions)];
      if (a === b) continue;
      const hub = { x: Math.round((a.x + b.x) * 0.5), z: Math.round((a.z + b.z) * 0.5) };
      hubs.push(hub);
      items.push({ way: [a, { x: a.x, z: hub.z }, hub], width: 4 + (k % 3), priority: 100 - (k % 50) });
      items.push({ way: [b, { x: b.x, z: hub.z }, hub], width: 4 + (k % 3), priority: 100 - (k % 50) });
    }
    return { items, hubs };
  };

  for (const nSessions of [61, 92]) {
    const { items, hubs } = makeWays(nSessions);
    const deduped = dedupeTrackWays(items);
    const claimed = deduped.length ? deduped[0].claimed : [];
    for (const { item, ways } of deduped) {
      for (const w of ways) {
        const cached = circuitRibbonOf(w, item.width, 1.3, claimed, hubs);
        const uncached = circuitRibbonOf(w, item.width, 1.3, claimed.map((s) => ({ ...s })), hubs);
        assert.deepEqual(cached, uncached);
      }
    }
  }
});

test('circuitRibbonOf invalidates cached trunk keys when trunks grows', () => {
  const trunks = [{ a: { x: -40, z: 0 }, b: { x: 40, z: 0 }, width: 6 }];
  const branch = [{ x: -20, z: 20 }, { x: 0, z: 0 }];
  const first = circuitRibbonOf(branch, 4, 1.3, trunks);
  trunks.push({ a: { x: -20, z: 0 }, b: { x: -20, z: 40 }, width: 6 });
  const second = circuitRibbonOf(branch, 4, 1.3, trunks);
  assert.notDeepEqual(second, first);
});

test('three heat tiers are a closed list, and a thread with no recent message is cold', () => {
  assert.deepEqual(HEAT_TIERS, ['cold', 'warm', 'hot']);
  assert.deepEqual([0, 1, 3, 8, 30].map((m) => heatTier(trackHeat(m))), ['cold', 'cold', 'warm', 'warm', 'hot']);
});

test('track and pad opacity: warm keeps the solid rest of today, cold fades, hot is full', () => {
  assert.deepEqual(HEAT_TIERS.map((t) => tierTrackOpacity(t, false)), [0.4, 0.86, 1]);
  assert.deepEqual(HEAT_TIERS.map((t) => tierTrackOpacity(t, true)), [0.55, 0.98, 1]);
  assert.deepEqual(HEAT_TIERS.map((t) => tierPadOpacity(t)), [0.45, 1, 1]);
});

test('track width grows from cold to hot, warm is the baseline, and hot stays under the diagonal step', () => {
  for (const who of [2, 3, 5, 20, 100]) {
    const [cold, warm, hot] = HEAT_TIERS.map((t) => circuitTrackWidth(who, t));
    assert.equal(warm, circuitTrackWidth(who), `warm is the default for ${who}`);
    assert.ok(cold < warm && warm < hot, `${who}: ${cold} < ${warm} < ${hot}`);
    assert.ok(hot < 11 / Math.SQRT2, `${who}: hot ${hot} under the diagonal step`);
  }
});

test('finish: warm is the current metal, cold is matte and unlit, hot is brighter with more glow', () => {
  const base = { roughness: 0.14, metalness: 0.92, envMapIntensity: 1.75, glow: 0.09 };
  const [cold, warm, hot] = HEAT_TIERS.map((t) => tierFinish(t, base));
  assert.deepEqual(warm, base);
  assert.ok(cold.roughness > warm.roughness && warm.roughness > hot.roughness);
  assert.ok(cold.metalness < warm.metalness && hot.metalness >= warm.metalness);
  assert.ok(cold.envMapIntensity < warm.envMapIntensity && warm.envMapIntensity < hot.envMapIntensity);
  assert.equal(cold.glow, 0);
  assert.ok(warm.glow < hot.glow);
  assert.ok(hot.roughness <= 1 && cold.roughness <= 1);
});

test('the gradation runs the same way for gold, silver and project tracks, in light and dark themes', () => {
  const bases = [
    { roughness: 0.14, metalness: 0.92, envMapIntensity: 1.45, glow: 0.08 },
    { roughness: 0.15, metalness: 0.88, envMapIntensity: 1.45, glow: 0.08 },
    { roughness: 0.14, metalness: 0.92, envMapIntensity: 1.75, glow: 0.09 },
    { roughness: 0.28, metalness: 0.84, envMapIntensity: 1.0, glow: 0.10 },
    { roughness: 0.28, metalness: 0.84, envMapIntensity: 1.35, glow: 0.16 },
  ];
  for (const base of bases) {
    const [cold, warm, hot] = HEAT_TIERS.map((t) => tierFinish(t, base));
    assert.ok(cold.roughness > warm.roughness && warm.roughness > hot.roughness, JSON.stringify(base));
    assert.ok(cold.metalness < warm.metalness && warm.metalness <= hot.metalness, JSON.stringify(base));
    assert.ok(cold.envMapIntensity < warm.envMapIntensity && warm.envMapIntensity < hot.envMapIntensity, JSON.stringify(base));
    assert.ok(cold.glow < warm.glow && warm.glow < hot.glow, JSON.stringify(base));
  }
});
