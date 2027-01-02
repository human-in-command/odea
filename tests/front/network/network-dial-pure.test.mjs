import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOUR, MINUTE, NOW, ago, factsOf, life, message, session, work } from './network-temporal-fixtures.mjs';
import { axisOf, exchangesAt, lineageIndex, lineagesOf, scoreOf } from '../../../web/js/network/network-temporal-pure.ts';
import {
  TEMPORAL_MODES,
  angleOf,
  annularArcPath,
  arcSegmentPath,
  dialAlonePaths,
  dialBridgePath,
  dialExchangePaths,
  dialFrameOf,
  dialGoldOf,
  dialLabelAnchor,
  dialLabelPos,
  dialLaunchPaths,
  dialLineagePaths,
  dialLineageRingsOf,
  dialProjectAt,
  dialProjectRingsOf,
  dialSessionAt,
  dialSpan,
  dialSummaryOf,
  dialTicksOf,
  dialTimeAt,
  fitHubLabel,
  inDialHub,
  normalizeTemporalMode,
  polar,
  polarDiamondPath,
  polarRiverPath,
} from '../../../web/js/network/network-dial-pure.ts';

const axis24 = axisOf(24, NOW);
const desk = dialFrameOf(920, 580);
const phone = dialFrameOf(358, 420);
const ringProject = (key, level) => ({
  key, slot: 0, hex: null, value: new Float64Array(axis24.count).fill(level),
  total: level * axis24.count, messages: 10, sessions: 1, humanSteps: [], handoffs: [], active: true,
});
const numbers = (d) => (d.match(/-?\d+(\.\d+)?/g) || []).map(Number);
const radii = (d, frame) => {
  const nums = numbers(d);
  const out = [];
  for (let i = 0; i + 1 < nums.length; i += 2) out.push(Math.hypot(nums[i] - frame.cx, nums[i + 1] - frame.cy));
  return out;
};

test('temporal mode normalizes to the closed partition or dial list', () => {
  assert.deepEqual(TEMPORAL_MODES, ['partition', 'dial']);
  assert.equal(normalizeTemporalMode('dial'), 'dial');
  assert.equal(normalizeTemporalMode('partition'), 'partition');
  assert.equal(normalizeTemporalMode('other'), 'partition');
  assert.equal(normalizeTemporalMode(null), 'partition');
});

test('dial frame preserves nested concentric zones on desktop and phone', () => {
  for (const frame of [desk, dialFrameOf(700, 520), dialFrameOf(620, 480), dialFrameOf(374, 480), phone, dialFrameOf(320, 360)]) {
    assert.ok(frame.hubR < frame.bandInnerR, `${frame.width}: hub < bandInner`);
    assert.ok(frame.bandInnerR < frame.bandOuterR, `${frame.width}: bandInner < bandOuter`);
    assert.ok(frame.bandOuterR < frame.crownR, `${frame.width}: bandOuter < crown`);
    assert.ok(frame.crownR < frame.outerR, `${frame.width}: crown < outer`);
    assert.ok(frame.outerR < frame.tickLabelR, `${frame.width}: outer < tickLabel`);
    assert.equal(frame.tickLabelR, Math.round((frame.outerR + (frame.narrow ? 9 : 10)) * 10) / 10);
    assert.ok(frame.cx - frame.tickLabelR >= 46, `${frame.width}: horizontal left room`);
    assert.ok(frame.svgWidth - (frame.cx + frame.tickLabelR) >= 46, `${frame.width}: horizontal right room`);
    assert.ok(frame.cy - (frame.tickLabelR + 5) >= 12, `${frame.width}: top margin`);
    assert.ok(frame.svgHeight - (frame.cy + frame.tickLabelR + 5) >= 12, `${frame.width}: bottom margin`);
  }
  assert.equal(desk.narrow, false);
  assert.equal(phone.narrow, true);
  assert.ok(dialFrameOf(620, 900).svgHeight <= 460);
});

test('narrow dial frame stays invariant when container height grows with the list below', () => {
  for (const w of [320, 358, 374, 620]) {
    const base = dialFrameOf(w, 240);
    for (const h of [420, 780, 1400]) {
      const grown = dialFrameOf(w, h);
      assert.equal(grown.narrow, true);
      assert.equal(grown.svgWidth, base.svgWidth, `${w}x${h} svgWidth`);
      assert.equal(grown.svgHeight, base.svgHeight, `${w}x${h} svgHeight`);
      assert.equal(grown.cx, base.cx, `${w}x${h} cx`);
      assert.equal(grown.cy, base.cy, `${w}x${h} cy`);
      assert.equal(grown.outerR, base.outerR, `${w}x${h} outerR`);
      assert.equal(grown.hubR, base.hubR, `${w}x${h} hubR`);
    }
  }
});

test('dial labels anchor hemispherically and stay clear of outer circle, ticks, and SVG edges', () => {
  assert.equal(dialLabelAnchor(0), 'start');
  assert.equal(dialLabelAnchor(Math.PI), 'end');
  assert.equal(dialLabelAnchor(-Math.PI / 2), 'middle');
  assert.equal(dialLabelAnchor(Math.PI / 2), 'middle');
  for (const frame of [desk, dialFrameOf(700, 520), dialFrameOf(374, 480), phone, dialFrameOf(320, 360)]) {
    for (let deg = 0; deg < 360; deg += 5) {
      const a = (deg * Math.PI) / 180;
      const pos = dialLabelPos(frame, a);
      const w = 41, h = 10;
      const x0 = pos.anchor === 'start' ? pos.x : pos.anchor === 'end' ? pos.x - w : pos.x - w / 2;
      const x1 = x0 + w, y0 = pos.y - h / 2, y1 = pos.y + h / 2;
      const nearX = Math.max(x0, Math.min(frame.cx, x1));
      const nearY = Math.max(y0, Math.min(frame.cy, y1));
      assert.ok(Math.hypot(nearX - frame.cx, nearY - frame.cy) >= frame.outerR + 2.5, `${frame.width} ${deg}deg circle`);
      const tx = frame.cx + (frame.outerR + 5) * Math.cos(a), ty = frame.cy + (frame.outerR + 5) * Math.sin(a);
      const ntx = Math.max(x0, Math.min(tx, x1)), nty = Math.max(y0, Math.min(ty, y1));
      assert.ok(Math.hypot(ntx - tx, nty - ty) >= 2.5, `${frame.width} ${deg}deg tick`);
      assert.ok(x0 >= 4 && x1 <= frame.svgWidth - 4, `${frame.width} ${deg}deg horizontal bounds`);
      assert.ok(y0 >= 6 && y1 <= frame.svgHeight - 6, `${frame.width} ${deg}deg vertical bounds`);
    }
  }
});

test('24h dial anchors midnight at top and inverts polar coordinates back to time', () => {
  const span24 = dialSpan(axis24);
  assert.equal(span24.circadian, true);
  assert.ok(Math.abs(span24.sweep - Math.PI * 2) < 1e-9);
  const midnight = new Date(NOW);
  midnight.setHours(0, 0, 0, 0);
  const midMs = midnight.getTime() < axis24.startMs ? midnight.getTime() + 24 * HOUR : midnight.getTime();
  const midAngle = angleOf(axis24, midMs);
  const norm = (a) => ((((a + Math.PI / 2) % (Math.PI * 2)) + Math.PI * 2) % (Math.PI * 2));
  assert.ok(norm(midAngle) < 1e-6 || Math.abs(norm(midAngle) - Math.PI * 2) < 1e-6);

  for (const hours of [6, 24, 168]) {
    const a = axisOf(hours, NOW);
    for (const frame of [desk, phone]) {
      const sample = NOW - 2 * HOUR;
      const midR = (frame.bandInnerR + frame.bandOuterR) / 2;
      const ang = angleOf(a, sample);
      const exactBack = dialTimeAt(a, frame, frame.cx + midR * Math.cos(ang), frame.cy + midR * Math.sin(ang));
      assert.ok(exactBack !== null && Math.abs(exactBack - sample) < 1, `${hours}h ${frame.width} exact`);
      const pt = polar(frame.cx, frame.cy, midR, ang);
      const back = dialTimeAt(a, frame, pt.x, pt.y);
      assert.ok(back !== null && Math.abs(back - sample) < a.stepMs / 4, `${hours}h ${frame.width}`);
      assert.equal(dialTimeAt(a, frame, frame.cx, frame.cy), null);
      assert.equal(dialTimeAt(a, frame, frame.cx, frame.cy - frame.outerR - 20), null);
      const unmeasuredMid = (a.nowMs + a.endMs) / 2;
      if (a.endMs - a.nowMs >= 2 * MINUTE) {
        const afterNow = polar(frame.cx, frame.cy, frame.bandOuterR, angleOf(a, unmeasuredMid));
        assert.equal(dialTimeAt(a, frame, afterNow.x, afterNow.y), null);
      }
    }
  }
});

test('dial ticks never crowd around the bezel on desktop or phone for 6h, 24h, and 7d', () => {
  for (const hours of [6, 24, 168]) {
    const a = axisOf(hours, NOW);
    const nowAngle = angleOf(a, a.nowMs);
    for (const frame of [desk, phone]) {
      const ticks = dialTicksOf(a, frame);
      const labeled = ticks.filter((t) => t.labeled);
      assert.ok(labeled.length >= 2, `${hours}h ${frame.width}`);
      for (const t of labeled) {
        const pt = polar(frame.cx, frame.cy, frame.tickLabelR, t.angle);
        const nowPt = polar(frame.cx, frame.cy, frame.tickLabelR, nowAngle);
        assert.ok(Math.hypot(pt.x - nowPt.x, pt.y - nowPt.y) >= 24, `${hours}h ${frame.width} clear of now`);
      }
      for (let i = 1; i < labeled.length; i += 1) {
        const p0 = polar(frame.cx, frame.cy, frame.tickLabelR, labeled[i - 1].angle);
        const p1 = polar(frame.cx, frame.cy, frame.tickLabelR, labeled[i].angle);
        assert.ok(Math.hypot(p1.x - p0.x, p1.y - p0.y) >= 42, `${hours}h ${frame.width}`);
      }
    }
  }
});

test('concentric project rings share one scale, never overlap, and report overflow cleanly', () => {
  for (const n of [1, 3, 5, 14, 24]) {
    for (const frame of [desk, phone]) {
      const projects = Array.from({ length: n }, (_, i) => ringProject(`p${i}`, 8 / (i + 1)));
      const { rings, overflow } = dialProjectRingsOf(projects, frame);
      assert.equal(rings.length + overflow.length, n);
      assert.ok(rings.length >= 1);
      for (let i = 0; i < rings.length; i += 1) {
        const d = polarRiverPath(projects[i].value, axis24, frame, rings[i]);
        assert.doesNotMatch(d, /NaN|Infinity/);
        const rs = radii(d, frame);
        assert.ok(Math.min(...rs) >= frame.bandInnerR - 2, `${n} rings min radius`);
        assert.ok(Math.max(...rs) <= frame.bandOuterR + 2, `${n} rings max radius`);
      }
      for (let i = 1; i < rings.length; i += 1) {
        assert.ok(rings[i - 1].r - rings[i - 1].half > rings[i].r + rings[i].half, `${n} rings overlap on ${frame.width}`);
      }
      if (rings.length > 1) {
        assert.ok(Math.abs(rings[0].half / rings[1].half - Math.SQRT2) < 0.12);
      }
    }
  }
  assert.deepEqual(dialProjectRingsOf([], desk).rings, []);
});

test('ring thickness follows measured work and messages rather than context size', () => {
  const at = axis24.startMs + 20 * axis24.stepMs;
  const score = scoreOf(factsOf({
    sessions: [
      session('a', { session_id: 10, repo: 'heavy', metrics: { context: 10000 } }),
      session('b', { session_id: 20, repo: 'huge-ctx', metrics: { context: 950000 } }),
    ],
    activity: [
      { id: 10, code: 'a', slices: work('a', at, 480).slices },
      { id: 20, code: 'b', slices: work('b', at, 120).slices },
    ],
    messages: [message('a', at + 1000, { authorNumber: 10 })],
  }), axis24);
  const active = score.projects.filter((p) => p.active);
  const { rings } = dialProjectRingsOf(active, desk);
  assert.equal(rings[0].key, 'heavy');
  assert.ok(rings[0].half > rings[1].half);
});

test('outer gold crown scales petals and stops drops at the innermost reached ring', () => {
  const projects = [ringProject('alpha', 4), ringProject('beta', 2), ringProject('gamma', 1)];
  const { rings } = dialProjectRingsOf(projects, desk);
  const pulses = [
    { step: 10, atMs: NOW - 5 * HOUR, count: 4, projects: ['alpha', 'beta'] },
    { step: 20, atMs: NOW - 3 * HOUR, count: 1, projects: ['alpha'] },
    { step: 30, atMs: NOW - 1 * HOUR, count: 1, projects: ['idle'] },
  ];
  const gold = dialGoldOf(pulses, axis24, desk, rings);
  assert.equal((gold.petals.match(/Z/g) || []).length, 3);
  assert.equal((gold.drops.match(/M/g) || []).length, 2);
  assert.equal(gold.dots.length, 3);
  const dropRadii = radii(gold.drops, desk);
  assert.ok(Math.min(...dropRadii) >= rings[1].r - 0.5, 'drops never pierce the inner hub');
});

test('autonomous sectors, arcs, diamonds, and bridges produce valid SVG paths including full 360 spans', () => {
  const fullSector = annularArcPath(desk.cx, desk.cy, desk.bandInnerR, desk.outerR, 0, Math.PI * 2);
  assert.equal((fullSector.match(/Z/g) || []).length, 2);
  const fullArc = arcSegmentPath(desk.cx, desk.cy, desk.bandOuterR, 0, Math.PI * 2);
  assert.equal((fullArc.match(/A/g) || []).length, 2);
  const alone = dialAlonePaths([{ startMs: NOW - 8 * HOUR, endMs: NOW - 2 * HOUR, messages: 12 }], axis24, desk);
  assert.equal(alone.length, 1);
  assert.doesNotMatch(alone[0], /NaN|Infinity/);
  const diamond = polarDiamondPath(desk.cx, desk.cy, desk.bandOuterR, 0.5, 4);
  assert.match(diamond, /^M.+Z$/);
  const bridge = dialBridgePath(desk.bandOuterR, desk.bandInnerR, 1.2, desk, 7);
  assert.match(bridge, /^M.+C/);
  assert.doesNotMatch(bridge, /NaN|Infinity/);
  const sameOrbitBridge = dialBridgePath(140, 140, 1.2, desk, 8);
  assert.match(sameOrbitBridge, /^M.+C/);
});

test('session focus indexes rings, launches, exchanges, and hit tests by session_id even when codes match', () => {
  const at = axis24.startMs + 80 * axis24.stepMs;
  const sessions = [
    session('dup', { session_id: 101, role: 'First run', started_at: ago(12 * HOUR) }),
    session('dup', { session_id: 202, role: 'Second run', started_at: ago(10 * HOUR) }),
    session('kid', { session_id: 303, role: 'Worker', launcher_code: 'dup', launcher_session_id: 202, started_at: ago(4 * HOUR) }),
  ];
  const lives = new Map([
    [101, { session_id: 101, session_code: 'dup', started_at: ago(12 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] }],
    [202, { session_id: 202, session_code: 'dup', started_at: ago(10 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] }],
    [303, { session_id: 303, session_code: 'kid', started_at: ago(4 * HOUR), ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [] }],
  ]);
  const messages = [
    message('dup', at, { thread: 11, authorNumber: 101, readers: ['dup'], readerNumbers: [202] }),
    message('dup', at + 1000, { thread: 11, authorNumber: 202, readers: ['dup', 'kid'], readerNumbers: [101, 303] }),
    message('kid', at + 2000, { thread: 11, authorNumber: 303, readers: ['dup'], readerNumbers: [202] }),
  ];
  const facts = factsOf({ sessions, lives, messages });
  const { rows: lineages } = lineagesOf(facts, axis24, 'alpha');
  assert.equal(lineages.length, 3);
  const { rings, ringBySessionId, hiddenSessions } = dialLineageRingsOf(lineages, desk, axis24);
  assert.equal(hiddenSessions, 0);
  assert.equal(rings.length, 3);
  assert.ok(ringBySessionId.has(101));
  assert.ok(ringBySessionId.has(202));
  assert.ok(ringBySessionId.has(303));
  assert.notEqual(ringBySessionId.get(101).r, ringBySessionId.get(202).r);
  assert.equal(ringBySessionId.get(303).parentSessionId, 202);

  const launches = dialLaunchPaths(lineages, ringBySessionId, axis24, desk);
  assert.equal((launches.match(/M/g) || []).length, 1);

  const { headOf } = lineageIndex(sessions);
  const exchanges = exchangesAt(messages, axis24, at + 500, headOf, new Set(lineages.map((l) => l.id)));
  const chords = dialExchangePaths(exchanges, lineages, ringBySessionId, angleOf(axis24, at), desk);
  assert.ok(chords.length >= 2);

  const r101 = ringBySessionId.get(101);
  const pt101 = polar(desk.cx, desk.cy, r101.r, angleOf(axis24, at));
  assert.equal(dialSessionAt(rings, axis24, desk, pt101.x, pt101.y)?.sessionId, 101);
  const r202 = ringBySessionId.get(202);
  const pt202 = polar(desk.cx, desk.cy, r202.r, angleOf(axis24, at));
  assert.equal(dialSessionAt(rings, axis24, desk, pt202.x, pt202.y)?.sessionId, 202);

  const paths = dialLineagePaths(lineages[0], axis24, desk, r101.r, r101.half);
  assert.ok(paths.life.length > 0);
  assert.ok(paths.levels.some((d) => d.length > 0));
});

test('dense project focus packs 120 sequential sessions onto hierarchical depth orbits with exact hit testing', () => {
  const lineages = [];
  const rootVal = new Float64Array(axis24.count);
  rootVal[10] = 1;
  lineages.push({
    id: '#1', sessionId: 1, label: 'Root', parent: null, depth: 0,
    spans: [{ startMs: axis24.startMs, endMs: NOW }], value: rootVal, humanAt: [], handoffs: [],
  });
  for (let i = 0; i < 120; i += 1) {
    const startMs = axis24.startMs + i * 10 * MINUTE;
    const endMs = Math.min(NOW, startMs + 6 * MINUTE);
    const value = new Float64Array(axis24.count);
    value[Math.min(axis24.count - 1, i)] = 0.8;
    lineages.push({
      id: `#${i + 2}`, sessionId: i + 2, label: `Worker ${i}`, parent: '#1', depth: 1,
      spans: [{ startMs, endMs }], value, humanAt: [], handoffs: [],
    });
  }
  const { rings, ringBySessionId, orbitCount, hiddenSessions } = dialLineageRingsOf(lineages, desk, axis24);
  assert.ok(orbitCount <= 18);
  assert.equal(hiddenSessions, 0);
  assert.equal(rings.length, 121);
  assert.ok(ringBySessionId.get(1).r > ringBySessionId.get(2).r, 'root depth 0 sits outside depth 1 children');
  const target = ringBySessionId.get(42);
  const mid = (target.startMs + target.endMs) / 2;
  const pt = polar(desk.cx, desk.cy, target.r, angleOf(axis24, mid));
  assert.equal(dialSessionAt(rings, axis24, desk, pt.x, pt.y)?.sessionId, 42);
});

test('hit testing resolves project rings, hub clicks, summary counts, and truncated labels', () => {
  const projects = [ringProject('alpha', 5), ringProject('beta', 2)];
  const { rings } = dialProjectRingsOf(projects, desk);
  const pt = polar(desk.cx, desk.cy, rings[1].r, 0.4);
  assert.equal(dialProjectAt(rings, desk, pt.x, pt.y)?.key, 'beta');
  assert.equal(dialProjectAt(rings, desk, desk.cx, desk.cy), null);
  assert.equal(inDialHub(desk, desk.cx, desk.cy), true);
  assert.equal(inDialHub(desk, desk.cx + desk.outerR, desk.cy), false);

  const score = scoreOf(factsOf({
    sessions: [session('a', { session_id: 1, repo: 'alpha' }), session('b', { session_id: 2, repo: 'beta' })],
    messages: [
      message('a', NOW - HOUR, { thread: 9, authorNumber: 1, readers: ['b'], readerNumbers: [2] }),
      message(null, NOW - 30 * MINUTE, { thread: 9, readers: ['a'], readerNumbers: [1] }),
    ],
  }), axis24);
  const over = dialSummaryOf(score, undefined, (k) => k || 'None');
  assert.equal(over.kind, 'overview');
  assert.equal(over.messages, 2);
  assert.equal(over.human, 1);
  assert.equal(over.bridges, 1);
  const proj = dialSummaryOf(score, score.projects[0], (k) => k);
  assert.equal(proj.kind, 'project');
  assert.equal(proj.title, 'alpha');
  assert.ok(fitHubLabel('very-long-repository-name-that-cannot-fit', phone.hubR).endsWith('…'));
  assert.equal(fitHubLabel('odea', desk.hubR), 'odea');
});
