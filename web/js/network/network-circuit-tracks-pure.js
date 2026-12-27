// @ts-check

export const CIRCUIT_ROUTING = { trunk: 0.35, rounds: 4 };
export const CIRCUIT_GROUNDS = { clear: 210, behind: 130, plate: 105 };
export const CIRCUIT_HUMAN = 19;
export const CIRCUIT_VIA = { out: 4.8, in: 2.9, hole: 3.1 };

/** @param {number} way the pointer's forward on the thread (-1 back, 0 at rest, 1 set forward by a hover) @param {number} heat the activity of the last hour */
export const trackLift = (way, heat) => (way > 0 ? 0.55 : 0.45 * heat);

/** @param {number} who those who take part, the human included */
export const circuitTrackWidth = (who) => 1.5 + Math.min(6, 2.5 + 1.8 * Math.max(0, who - 2));

/** @param {number} messages of the last hour */
export const trackHeat = (messages) => Math.round(Math.min(1, Math.sqrt(Math.max(0, messages) / 30)) * 5) / 5;

/** @param {number} heat @param {boolean} human a thread of the human's @param {boolean} light */
export const trackOpacity = (heat, human, light) => ((human ? 0.74 : 0.44) + (human ? 0.26 : 0.48) * heat) * (light ? 0.97 : 0.92);

/**
 * @param {import('./network-city-tracks-pure.js').Track[]} tracks @param {Iterable<string>} ends of the thread
 * @param {(id: string) => boolean} seen
 */
export function circuitShownTracks(tracks, ends, seen) {
  const cut = [...ends].some((e) => !seen(e));
  return tracks.filter((t) => seen(t.end)).map((track) => ({ track, trunk: cut ? undefined : track.drawn }));
}

/** @typedef {{x: number, z: number}} At */
/** @typedef {{a: At, b: At, width: number}} SegmentRef */

const KEY_PREC = 1000, PERP_PREC = 20, MIN_SEG = 1.8;

/** @param {At} a @param {At} b */
function canonicalLine(a, b) {
  const dx = b.x - a.x, dz = b.z - a.z, len = Math.hypot(dx, dz);
  if (len < 1e-4) return null;
  let ux = dx / len, uz = dz / len;
  if (ux < -1e-6 || (Math.abs(ux) <= 1e-6 && uz < 0)) { ux = -ux; uz = -uz; }
  const perp = a.x * -uz + a.z * ux;
  const tA = a.x * ux + a.z * uz, tB = b.x * ux + b.z * uz;
  const key = `${Math.round(ux * KEY_PREC)}|${Math.round(uz * KEY_PREC)}|${Math.round(perp * PERP_PREC)}`;
  return { key, ux, uz, tA, tB, len };
}

/**
 * @param {number} lo @param {number} hi @param {Array<[number, number]>} used
 * @returns {Array<[number, number]>}
 */
function subtractIntervals(lo, hi, used) {
  /** @type {Array<[number, number]>} */
  let spans = [[lo, hi]];
  for (const [u0, u1] of used) {
    /** @type {Array<[number, number]>} */
    const next = [];
    for (const [s0, s1] of spans) {
      if (u1 <= s0 + 0.05 || u0 >= s1 - 0.05) { next.push([s0, s1]); continue; }
      if (u0 > s0 + MIN_SEG) next.push([s0, u0]);
      if (u1 < s1 - MIN_SEG) next.push([u1, s1]);
    }
    spans = next;
    if (!spans.length) break;
  }
  return spans;
}

/**
 * @template {{way: At[], width: number, priority: number}} T
 * @param {T[]} items
 * @returns {Array<{item: T, ways: At[][], claimed: SegmentRef[]}>}
 */
export function dedupeTrackWays(items) {
  const ordered = items.map((item, idx) => ({ item, idx })).sort((a, b) => b.item.priority - a.item.priority || a.idx - b.idx);
  /** @type {Map<string, Array<[number, number]>>} */ const lineSpans = new Map();
  /** @type {SegmentRef[]} */ const claimed = [];
  /** @type {Array<{item: T, ways: At[][], claimed: SegmentRef[], idx: number}>} */ const results = [];
  for (const { item, idx } of ordered) {
    const way = item.way;
    /** @type {At[][]} */ const ways = [];
    /** @type {At[]} */ let cur = [];
    for (let i = 1; i < way.length; i++) {
      const a = way[i - 1], b = way[i], info = canonicalLine(a, b);
      if (!info) continue;
      const forward = info.tB >= info.tA;
      const lo = Math.min(info.tA, info.tB), hi = Math.max(info.tA, info.tB);
      const used = [...(lineSpans.get(info.key) || [])];
      for (const seg of claimed) {
        const dx = seg.b.x - seg.a.x, dz = seg.b.z - seg.a.z, slen = Math.hypot(dx, dz);
        if (slen < 1e-4) continue;
        const tx = dx / slen, tz = dz / slen;
        if (Math.abs(info.ux * tx + info.uz * tz) < 0.992) continue;
        const midX = (a.x + b.x) * 0.5, midZ = (a.z + b.z) * 0.5;
        const lat = Math.abs((midX - seg.a.x) * -tz + (midZ - seg.a.z) * tx);
        if (lat > 0.6) continue;
        const p0 = seg.a.x * info.ux + seg.a.z * info.uz, p1 = seg.b.x * info.ux + seg.b.z * info.uz;
        used.push([Math.min(p0, p1), Math.max(p0, p1)]);
      }
      const kept = subtractIntervals(lo, hi, used);
      if (!forward) kept.reverse();
      const ownUsed = lineSpans.get(info.key) || [];
      for (const [k0, k1] of kept) {
        ownUsed.push([k0, k1]);
        lineSpans.set(info.key, ownUsed);
        const s0 = ((forward ? k0 : k1) - info.tA) / (info.tB - info.tA);
        const s1 = ((forward ? k1 : k0) - info.tA) / (info.tB - info.tA);
        const p0 = { x: a.x + (b.x - a.x) * s0, z: a.z + (b.z - a.z) * s0 };
        const p1 = { x: a.x + (b.x - a.x) * s1, z: a.z + (b.z - a.z) * s1 };
        claimed.push({ a: p0, b: p1, width: item.width });
        if (cur.length && Math.hypot(cur[cur.length - 1].x - p0.x, cur[cur.length - 1].z - p0.z) < 0.05) {
          cur.push(p1);
        } else {
          if (cur.length >= 2 && (cur.length > 2 || Math.hypot(cur[1].x - cur[0].x, cur[1].z - cur[0].z) >= MIN_SEG)) ways.push(cur);
          cur = [p0, p1];
        }
      }
    }
    if (cur.length >= 2 && (cur.length > 2 || Math.hypot(cur[1].x - cur[0].x, cur[1].z - cur[0].z) >= MIN_SEG)) ways.push(cur);
    results.push({ item, ways, claimed, idx });
  }
  return results.sort((a, b) => a.idx - b.idx).map(({ item, ways, claimed: c }) => ({ item, ways, claimed: c }));
}

/**
 * @param {At} pEnd @param {At} u @param {At} n
 * @param {number} rb @param {number} segLen
 * @param {SegmentRef[]} trunks
 * @returns {[number, number]}
 */
function junctionOffsets(pEnd, u, n, rb, segLen, trunks) {
  let bestAbs = 0, bestS = /** @type {[number, number]} */ ([0, 0]);
  for (const seg of trunks) {
    const dx = seg.b.x - seg.a.x, dz = seg.b.z - seg.a.z, len = Math.hypot(dx, dz);
    if (len < 1e-4) continue;
    const tx = dx / len, tz = dz / len;
    const proj = ((pEnd.x - seg.a.x) * tx + (pEnd.z - seg.a.z) * tz);
    if (proj < -0.5 || proj > len + 0.5) continue;
    const perp = Math.abs((pEnd.x - seg.a.x) * -tz + (pEnd.z - seg.a.z) * tx);
    if (perp > 0.5) continue;
    let nx = -tz, nz = tx;
    let dotU = u.x * nx + u.z * nz;
    if (dotU < 0) { nx = -nx; nz = -nz; dotU = -dotU; }
    if (dotU < 0.25 || dotU <= bestAbs) continue;
    const dotN = n.x * nx + n.z * nz, dotT = n.x * tx + n.z * tz, uDotT = u.x * tx + u.z * tz, rt = seg.width / 2;
    const target = Math.max(0, rt - 0.5);
    const cap = Math.min(segLen * 0.9, seg.width * 1.5);
    const rawL = Math.max(-cap, Math.min(0, (-target - rb * dotN) / dotU));
    const rawR = Math.max(-cap, Math.min(0, (-target + rb * dotN) / dotU));
    const atL = proj + rb * dotT + rawL * uDotT;
    const atR = proj - rb * dotT + rawR * uDotT;
    if (atL < -0.25 || atL > len + 0.25 || atR < -0.25 || atR > len + 0.25) continue;
    bestAbs = dotU;
    bestS = [rawL, rawR];
  }
  return bestS;
}

const TRACK_PROFILE = [
  { f: -1.0, h: 0.0 },
  { f: -0.72, h: 0.48 },
  { f: 0.0, h: 0.72 },
  { f: 0.72, h: 0.48 },
  { f: 1.0, h: 0.0 },
];

/** @param {number[]} pA @param {number[]} pB @param {number} f */
const mixEdge = (pA, pB, f) => {
  const t = (f + 1) * 0.5;
  return [pA[0] + (pB[0] - pA[0]) * t, pA[1] + (pB[1] - pA[1]) * t];
};

/** @param {number} sx @param {number} sy @param {number} sz @returns {[number, number, number]} */
const unit3 = (sx, sy, sz) => {
  const l = Math.hypot(sx, sy, sz) || 1;
  return [sx / l, sy / l, sz / l];
};

/** @param {At} p */
const ptKey = (p) => `${p.x.toFixed(1)},${p.z.toFixed(1)}`;

/** @param {At} a @param {At} b */
const segKey = (a, b) => `${ptKey(a)}|${ptKey(b)}`;

/** @type {WeakMap<SegmentRef[], Array<[string, string]>>} */
const trunkKeyCache = new WeakMap();

/** @param {SegmentRef[]} trunks @returns {Array<[string, string]>} */
function cachedTrunkKeys(trunks) {
  let keys = trunkKeyCache.get(trunks);
  if (!keys || keys.length !== trunks.length) {
    keys = trunks.map((s) => {
      const ka = ptKey(s.a), kb = ptKey(s.b);
      return [`${ka}|${kb}`, `${kb}|${ka}`];
    });
    trunkKeyCache.set(trunks, keys);
  }
  return keys;
}

/**
 * @param {At[]} way @param {number} width @param {number} y @param {SegmentRef[]} [trunks] @param {At[]} [hubs]
 * @returns {{points: number[], normals: number[]}}
 */
export function circuitRibbonOf(way, width, y, trunks = [], hubs = []) {
  if (way.length < 2) return { points: [], normals: [] };
  const heading = way.slice(1).map((b, i) => {
    const a = way[i], d = Math.hypot(b.x - a.x, b.z - a.z) || 1;
    return { x: (b.x - a.x) / d, z: (b.z - a.z) / d, len: d };
  });
  const rb = width / 2;
  /** @type {Array<[number[], number[]]>} */
  const sides = way.map((p, i) => {
    const u = heading[Math.max(0, i - 1)], v = heading[Math.min(heading.length - 1, i)];
    const nx = -(u.z + v.z), nz = u.x + v.x, l = Math.hypot(nx, nz) || 1;
    const k = rb / Math.max(0.7, (nx * -u.z + nz * u.x) / l) / l;
    return [[p.x + nx * k, p.z + nz * k], [p.x - nx * k, p.z - nz * k]];
  });
  if (trunks.length) {
    const atHub = (/** @type {At} */ p) => hubs.some((h) => Math.hypot(h.x - p.x, h.z - p.z) < 0.5);
    const own = new Set();
    for (let i = 1; i < way.length; i++) own.add(segKey(way[i - 1], way[i]));
    const keys = cachedTrunkKeys(trunks);
    /** @type {SegmentRef[]} */
    const others = [];
    for (let i = 0; i < trunks.length; i++) {
      const [fwd, rev] = keys[i];
      if (!own.has(fwd) && !own.has(rev)) others.push(trunks[i]);
    }
    const hEnd = heading[heading.length - 1], nEnd = { x: -hEnd.z, z: hEnd.x };
    const [sL, sR] = atHub(way[way.length - 1]) ? [0, 0] : junctionOffsets(way[way.length - 1], hEnd, nEnd, rb, hEnd.len, others);
    const hStart = heading[0], uStart = { x: -hStart.x, z: -hStart.z }, nStart = { x: -hStart.z, z: hStart.x };
    const [bL, bR] = atHub(way[0]) ? [0, 0] : junctionOffsets(way[0], uStart, nStart, rb, hStart.len, others);
    if (way.length === 2 && (-bL - sL >= hStart.len - 1.5 || -bR - sR >= hStart.len - 1.5)) {
      return { points: [], normals: [] };
    }
    if (sL < 0 || sR < 0) {
      const last = sides[sides.length - 1];
      last[0] = [last[0][0] + hEnd.x * sL, last[0][1] + hEnd.z * sL];
      last[1] = [last[1][0] + hEnd.x * sR, last[1][1] + hEnd.z * sR];
    }
    if (bL < 0 || bR < 0) {
      const first = sides[0];
      first[0] = [first[0][0] + uStart.x * bL, first[0][1] + uStart.z * bL];
      first[1] = [first[1][0] + uStart.x * bR, first[1][1] + uStart.z * bR];
    }
  }
  /** @type {number[]} */ const points = [];
  /** @type {number[]} */ const normals = [];
  for (let i = 1; i < sides.length; i++) {
    const h = heading[i - 1], px = h.z, pz = -h.x;
    const chL = unit3(-px * 0.78, 0.62, -pz * 0.78);
    const chR = unit3(px * 0.78, 0.62, pz * 0.78);
    const topL = unit3(-px * 0.44, 0.90, -pz * 0.44);
    const topR = unit3(px * 0.44, 0.90, pz * 0.44);
    /** @type {Array<[number, number, [number, number, number], [number, number, number]]>} */
    const strips = [
      [0, 1, chL, chL],
      [1, 2, topL, [0, 1, 0]],
      [2, 3, [0, 1, 0], topR],
      [3, 4, chR, chR],
    ];
    for (const [k0, k1, n0, n1] of strips) {
      const a0 = mixEdge(sides[i - 1][0], sides[i - 1][1], TRACK_PROFILE[k0].f), y0 = y + TRACK_PROFILE[k0].h;
      const a1 = mixEdge(sides[i - 1][0], sides[i - 1][1], TRACK_PROFILE[k1].f), y1 = y + TRACK_PROFILE[k1].h;
      const b0 = mixEdge(sides[i][0], sides[i][1], TRACK_PROFILE[k0].f);
      const b1 = mixEdge(sides[i][0], sides[i][1], TRACK_PROFILE[k1].f);
      points.push(a0[0], y0, a0[1], a1[0], y1, a1[1], b0[0], y0, b0[1], b0[0], y0, b0[1], a1[0], y1, a1[1], b1[0], y1, b1[1]);
      normals.push(...n0, ...n1, ...n0, ...n0, ...n1, ...n1);
    }
  }
  return { points, normals };
}

/**
 * @param {At} at @param {number} outR @param {number} inR @param {number} baseY @param {number} height @param {number} pieces
 * @returns {{points: number[], normals: number[]}}
 */
export function chamferRing(at, outR, inR, baseY, height, pieces) {
  const span = Math.max(0.1, outR - inR), step = (Math.PI * 2) / pieces;
  const prof = [
    { r: inR, h: 0 },
    { r: inR + span * 0.24, h: height * 0.66 },
    { r: inR + span * 0.50, h: height },
    { r: outR - span * 0.24, h: height * 0.66 },
    { r: outR, h: 0 },
  ];
  const nSlope = (/** @type {number} */ dr, /** @type {number} */ dh, /** @type {number} */ c, /** @type {number} */ s) => {
    const sign = dr >= 0 ? 1 : -1;
    return unit3(sign * c * Math.abs(dh), Math.abs(dr), sign * s * Math.abs(dh));
  };
  /** @type {number[]} */ const points = [];
  /** @type {number[]} */ const normals = [];
  for (let i = 0; i < pieces; i++) {
    const a0 = i * step, a1 = (i + 1) * step;
    const c0 = Math.cos(a0), s0 = Math.sin(a0), c1 = Math.cos(a1), s1 = Math.sin(a1);
    const in0 = nSlope(-1, 1.25, c0, s0), in1 = nSlope(-1, 1.25, c1, s1);
    const topIn0 = nSlope(-1, 0.44, c0, s0), topIn1 = nSlope(-1, 0.44, c1, s1);
    const topOut0 = nSlope(1, 0.44, c0, s0), topOut1 = nSlope(1, 0.44, c1, s1);
    const out0 = nSlope(1, 1.25, c0, s0), out1 = nSlope(1, 1.25, c1, s1);
    /** @type {Array<[number, number, [number, number, number], [number, number, number], [number, number, number], [number, number, number]]>} */
    const strips = [
      [0, 1, in0, in0, in1, in1],
      [1, 2, topIn0, [0, 1, 0], topIn1, [0, 1, 0]],
      [2, 3, [0, 1, 0], topOut0, [0, 1, 0], topOut1],
      [3, 4, out0, out0, out1, out1],
    ];
    for (const [k0, k1, nA0, nA1, nB0, nB1] of strips) {
      const r0 = prof[k0].r, y0 = baseY + prof[k0].h, r1 = prof[k1].r, y1 = baseY + prof[k1].h;
      points.push(
        at.x + c0 * r0, y0, at.z + s0 * r0, at.x + c0 * r1, y1, at.z + s0 * r1, at.x + c1 * r0, y0, at.z + s1 * r0,
        at.x + c1 * r0, y0, at.z + s1 * r0, at.x + c0 * r1, y1, at.z + s0 * r1, at.x + c1 * r1, y1, at.z + s1 * r1,
      );
      normals.push(...nA0, ...nA1, ...nB0, ...nB0, ...nA1, ...nB1);
    }
  }
  return { points, normals };
}

/**
 * @param {number} vertexCount @returns {number[]}
 */
export function ringAcrossProfile(vertexCount) {
  const pattern = [1, -1, 1, 1, -1, -1];
  return Array.from({ length: vertexCount }, (_, i) => pattern[i % 6]);
}

/**
 * @param {number} pieces @returns {number[]}
 */
export function ringPerpProfile(pieces) {
  /** @type {number[]} */ const perp = [];
  const step = (Math.PI * 2) / pieces;
  for (let i = 0; i < pieces; i++) {
    const a0 = i * step, a1 = (i + 1) * step;
    const c0 = Math.cos(a0), s0 = Math.sin(a0), c1 = Math.cos(a1), s1 = Math.sin(a1);
    perp.push(c0, s0, c0, s0, c1, s1, c1, s1, c0, s0, c1, s1);
  }
  return perp;
}
