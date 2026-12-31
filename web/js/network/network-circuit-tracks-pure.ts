export const CIRCUIT_ROUTING = { trunk: 0.35, rounds: 4 };
export const CIRCUIT_GROUNDS = { clear: 210, behind: 130, plate: 105 };
export const CIRCUIT_HUMAN = 19;
export const CIRCUIT_VIA = { out: 4.8, in: 2.9, hole: 3.1 };

export const trackLift = (way: number, heat: number) => (way > 0 ? 0.55 : 0.45 * heat);

export const HEAT_TIERS = ['cold', 'warm', 'hot'] as const;
export type HeatTier = (typeof HEAT_TIERS)[number];

const TRACK_WIDTH_CAP = 11 / Math.SQRT2 - 0.1;
const TIER_WIDTH: Record<HeatTier, number> = { cold: 0.72, warm: 1, hot: 1.04 };
const TIER_FINISH: Record<HeatTier, { rough: number; metal: number; env: number; glow: number }> = {
  cold: { rough: 2.4, metal: 0.55, env: 0.3, glow: 0 },
  warm: { rough: 1, metal: 1, env: 1, glow: 1 },
  hot: { rough: 0.8, metal: 1, env: 1.2, glow: 1.5 },
};

export const circuitTrackWidth = (who: number, tier: HeatTier = 'warm') => Math.min(TRACK_WIDTH_CAP, (1.5 + Math.min(6, 2.5 + 1.8 * Math.max(0, who - 2))) * TIER_WIDTH[tier]);

export const trackHeat = (messages: number) => Math.round(Math.min(1, Math.sqrt(Math.max(0, messages) / 30)) * 5) / 5;

export const heatTier = (heat: number): HeatTier => (heat < 0.3 ? 'cold' : heat < 0.7 ? 'warm' : 'hot');

export const tierTrackOpacity = (tier: HeatTier, strong: boolean) => (tier === 'hot' ? 1 : tier === 'warm' ? (strong ? 0.98 : 0.86) : strong ? 0.55 : 0.4);

export const tierPadOpacity = (tier: HeatTier) => (tier === 'cold' ? 0.45 : 1);

export const tierFinish = (tier: HeatTier, base: { roughness: number; metalness: number; envMapIntensity: number; glow: number }) => {
  const f = TIER_FINISH[tier];
  return { roughness: Math.min(1, base.roughness * f.rough), metalness: base.metalness * f.metal, envMapIntensity: base.envMapIntensity * f.env, glow: base.glow * f.glow };
};

export const trackOpacity = (heat: number, human: boolean, light: boolean) => ((human ? 0.74 : 0.44) + (human ? 0.26 : 0.48) * heat) * (light ? 0.97 : 0.92);

export function circuitShownTracks(tracks: import('./network-circuit-routing-pure.ts').Track[], ends: Iterable<string>, seen: (id: string) => boolean) {
  const cut = [...ends].some((e) => !seen(e));
  return tracks.filter((t) => seen(t.end)).map((track) => ({ track, trunk: cut ? undefined : track.drawn }));
}

export type At = {x: number, z: number};
export type SegmentRef = {a: At, b: At, width: number};

const KEY_PREC = 1000, PERP_PREC = 20, MIN_SEG = 1.8;

function canonicalLine(a: At, b: At) {
  const dx = b.x - a.x, dz = b.z - a.z, len = Math.hypot(dx, dz);
  if (len < 1e-4) return null;
  let ux = dx / len, uz = dz / len;
  if (ux < -1e-6 || (Math.abs(ux) <= 1e-6 && uz < 0)) { ux = -ux; uz = -uz; }
  const perp = a.x * -uz + a.z * ux;
  const tA = a.x * ux + a.z * uz, tB = b.x * ux + b.z * uz;
  const key = `${Math.round(ux * KEY_PREC)}|${Math.round(uz * KEY_PREC)}|${Math.round(perp * PERP_PREC)}`;
  return { key, ux, uz, tA, tB, len };
}

function subtractIntervals(lo: number, hi: number, used: Array<[number, number]>): Array<[number, number]> {
    let spans: Array<[number, number]> = [[lo, hi]];
  for (const [u0, u1] of used) {
        const next: Array<[number, number]> = [];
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

export function dedupeTrackWays<T extends { priority: number; way: At[]; width: number }>(items: T[]): Array<{item: T, ways: At[][], claimed: SegmentRef[]}> {
  const ordered = items.map((item, idx) => ({ item, idx })).sort((a, b) => b.item.priority - a.item.priority || a.idx - b.idx);
  const lineSpans: Map<string, Array<[number, number]>> = new Map();
  const claimed: SegmentRef[] = [], lines: TrunkLine[] = [];
  const results: Array<{item: T, ways: At[][], claimed: SegmentRef[], idx: number}> = [];
  for (const { item, idx } of ordered) {
    const way = item.way;
    const ways: At[][] = [];
    let cur: At[] = [];
    for (let i = 1; i < way.length; i++) {
      const a = way[i - 1], b = way[i], info = canonicalLine(a, b);
      if (!info) continue;
      const forward = info.tB >= info.tA;
      const lo = Math.min(info.tA, info.tB), hi = Math.max(info.tA, info.tB);
      const used = [...(lineSpans.get(info.key) || [])];
      const midX = (a.x + b.x) * 0.5, midZ = (a.z + b.z) * 0.5;
      for (const { seg, tx, tz } of lines) {
        if (Math.abs(info.ux * tx + info.uz * tz) < 0.992) continue;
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
        const seg = { a: p0, b: p1, width: item.width }, line = trunkLine(seg);
        claimed.push(seg);
        if (line) lines.push(line);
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

function junctionOffsets(pEnd: At, u: At, n: At, rb: number, segLen: number, trunks: TrunkLine[], own: Set<string>): [number, number] {
  let bestAbs = 0, bestS = ([0, 0] as [number, number]);
  for (const { seg, tx, tz, len, key, back } of trunks) {
    const proj = ((pEnd.x - seg.a.x) * tx + (pEnd.z - seg.a.z) * tz);
    if (proj < -0.5 || proj > len + 0.5) continue;
    const perp = Math.abs((pEnd.x - seg.a.x) * -tz + (pEnd.z - seg.a.z) * tx);
    if (perp > 0.5 || own.has(key) || own.has(back)) continue;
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

const mixEdge = (pA: number[], pB: number[], f: number) => {
  const t = (f + 1) * 0.5;
  return [pA[0] + (pB[0] - pA[0]) * t, pA[1] + (pB[1] - pA[1]) * t];
};

const unit3 = (sx: number, sy: number, sz: number): [number, number, number] => {
  const l = Math.hypot(sx, sy, sz) || 1;
  return [sx / l, sy / l, sz / l];
};

const ptKey = (p: At) => `${p.x.toFixed(1)},${p.z.toFixed(1)}`;

const segKey = (a: At, b: At) => `${ptKey(a)}|${ptKey(b)}`;

type TrunkLine = { seg: SegmentRef; tx: number; tz: number; len: number; key: string; back: string };

function trunkLine(seg: SegmentRef): TrunkLine | null {
  const dx = seg.b.x - seg.a.x, dz = seg.b.z - seg.a.z, len = Math.hypot(dx, dz);
  if (len < 1e-4) return null;
  return { seg, tx: dx / len, tz: dz / len, len, key: segKey(seg.a, seg.b), back: segKey(seg.b, seg.a) };
}

const trunkLineCache: WeakMap<SegmentRef[], { size: number; lines: TrunkLine[] }> = new WeakMap();

function cachedTrunkLines(trunks: SegmentRef[]): TrunkLine[] {
  let kept = trunkLineCache.get(trunks);
  if (!kept || kept.size !== trunks.length) {
    kept = { size: trunks.length, lines: trunks.flatMap((seg) => trunkLine(seg) || []) };
    trunkLineCache.set(trunks, kept);
  }
  return kept.lines;
}

export function circuitRibbonOf(way: At[], width: number, y: number, trunks: SegmentRef[] = [], hubs: At[] = []): {points: number[], normals: number[]} {
  if (way.length < 2) return { points: [], normals: [] };
  const heading = way.slice(1).map((b, i) => {
    const a = way[i], d = Math.hypot(b.x - a.x, b.z - a.z) || 1;
    return { x: (b.x - a.x) / d, z: (b.z - a.z) / d, len: d };
  });
  const rb = width / 2;
    const sides: Array<[number[], number[]]> = way.map((p, i) => {
    const u = heading[Math.max(0, i - 1)], v = heading[Math.min(heading.length - 1, i)];
    const nx = -(u.z + v.z), nz = u.x + v.x, l = Math.hypot(nx, nz) || 1;
    const k = rb / Math.max(0.7, (nx * -u.z + nz * u.x) / l) / l;
    return [[p.x + nx * k, p.z + nz * k], [p.x - nx * k, p.z - nz * k]];
  });
  if (trunks.length) {
    const atHub = (p: At) => hubs.some((h) => Math.hypot(h.x - p.x, h.z - p.z) < 0.5);
    const own = new Set<string>();
    for (let i = 1; i < way.length; i++) own.add(segKey(way[i - 1], way[i]));
    const others = cachedTrunkLines(trunks);
    const hEnd = heading[heading.length - 1], nEnd = { x: -hEnd.z, z: hEnd.x };
    const [sL, sR] = atHub(way[way.length - 1]) ? [0, 0] : junctionOffsets(way[way.length - 1], hEnd, nEnd, rb, hEnd.len, others, own);
    const hStart = heading[0], uStart = { x: -hStart.x, z: -hStart.z }, nStart = { x: -hStart.z, z: hStart.x };
    const [bL, bR] = atHub(way[0]) ? [0, 0] : junctionOffsets(way[0], uStart, nStart, rb, hStart.len, others, own);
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
  const points: number[] = [];
  const normals: number[] = [];
  for (let i = 1; i < sides.length; i++) {
    const h = heading[i - 1], px = h.z, pz = -h.x;
    const chL = unit3(-px * 0.78, 0.62, -pz * 0.78);
    const chR = unit3(px * 0.78, 0.62, pz * 0.78);
    const topL = unit3(-px * 0.44, 0.90, -pz * 0.44);
    const topR = unit3(px * 0.44, 0.90, pz * 0.44);
        const strips: Array<[number, number, [number, number, number], [number, number, number]]> = [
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
      points.push(a0[0], y0, a0[1], b0[0], y0, b0[1], a1[0], y1, a1[1], b0[0], y0, b0[1], b1[0], y1, b1[1], a1[0], y1, a1[1]);
      normals.push(...n0, ...n0, ...n1, ...n0, ...n1, ...n1);
    }
  }
  return { points, normals };
}

export function chamferRing(at: At, outR: number, inR: number, baseY: number, height: number, pieces: number): {points: number[], normals: number[]} {
  const span = Math.max(0.1, outR - inR), step = (Math.PI * 2) / pieces;
  const prof = [
    { r: inR, h: 0 },
    { r: inR + span * 0.24, h: height * 0.66 },
    { r: inR + span * 0.50, h: height },
    { r: outR - span * 0.24, h: height * 0.66 },
    { r: outR, h: 0 },
  ];
  const nSlope = (dr: number, dh: number, c: number, s: number) => {
    const sign = dr >= 0 ? 1 : -1;
    return unit3(sign * c * Math.abs(dh), Math.abs(dr), sign * s * Math.abs(dh));
  };
  const points: number[] = [];
  const normals: number[] = [];
  for (let i = 0; i < pieces; i++) {
    const a0 = i * step, a1 = (i + 1) * step;
    const c0 = Math.cos(a0), s0 = Math.sin(a0), c1 = Math.cos(a1), s1 = Math.sin(a1);
    const in0 = nSlope(-1, 1.25, c0, s0), in1 = nSlope(-1, 1.25, c1, s1);
    const topIn0 = nSlope(-1, 0.44, c0, s0), topIn1 = nSlope(-1, 0.44, c1, s1);
    const topOut0 = nSlope(1, 0.44, c0, s0), topOut1 = nSlope(1, 0.44, c1, s1);
    const out0 = nSlope(1, 1.25, c0, s0), out1 = nSlope(1, 1.25, c1, s1);
        const strips: Array<[number, number, [number, number, number], [number, number, number], [number, number, number], [number, number, number]]> = [
      [0, 1, in0, in0, in1, in1],
      [1, 2, topIn0, [0, 1, 0], topIn1, [0, 1, 0]],
      [2, 3, [0, 1, 0], topOut0, [0, 1, 0], topOut1],
      [3, 4, out0, out0, out1, out1],
    ];
    for (const [k0, k1, nA0, nA1, nB0, nB1] of strips) {
      const r0 = prof[k0].r, y0 = baseY + prof[k0].h, r1 = prof[k1].r, y1 = baseY + prof[k1].h;
      points.push(
        at.x + c0 * r0, y0, at.z + s0 * r0, at.x + c1 * r0, y0, at.z + s1 * r0, at.x + c0 * r1, y1, at.z + s0 * r1,
        at.x + c1 * r0, y0, at.z + s1 * r0, at.x + c1 * r1, y1, at.z + s1 * r1, at.x + c0 * r1, y1, at.z + s0 * r1,
      );
      normals.push(...nA0, ...nB0, ...nA1, ...nB0, ...nB1, ...nA1);
    }
  }
  return { points, normals };
}

export function ringAcrossProfile(vertexCount: number): number[] {
  const pattern = [1, -1, 1, 1, -1, -1];
  return Array.from({ length: vertexCount }, (_, i) => pattern[i % 6]);
}

export function ringPerpProfile(pieces: number): number[] {
  const perp: number[] = [];
  const step = (Math.PI * 2) / pieces;
  for (let i = 0; i < pieces; i++) {
    const a0 = i * step, a1 = (i + 1) * step;
    const c0 = Math.cos(a0), s0 = Math.sin(a0), c1 = Math.cos(a1), s1 = Math.sin(a1);
    perp.push(c0, s0, c0, s0, c1, s1, c1, s1, c0, s0, c1, s1);
  }
  return perp;
}

type TrackWay = { way: At[]; width: number; priority: number };
export type Ribbon = { index: number; points: number[]; normals: number[] };

const RIBBONS_KEPT = 4;

function ribbonsInput(items: TrackWay[], hubs: At[], y: number): number[] {
  const input = [y, items.length];
  input.push(...items.map((_, i) => i).sort((a, b) => items[b].priority - items[a].priority || a - b));
  for (const { way, width } of items) {
    input.push(width, way.length);
    for (const { x, z } of way) input.push(x, z);
  }
  for (const { x, z } of hubs) input.push(x, z);
  return input;
}

const sameInput = (a: number[], b: number[]) => a.length === b.length && a.every((v, i) => v === b[i]);

export function ribbonMemory() {
  const kept: Array<{ input: number[]; ribbons: Ribbon[] }> = [];
  return (items: TrackWay[], hubs: At[], y: number): Ribbon[] => {
    const input = ribbonsInput(items, hubs, y), found = kept.findIndex((k) => sameInput(k.input, input));
    let entry = found < 0 ? undefined : kept.splice(found, 1)[0];
    if (!entry) {
      const deduped = dedupeTrackWays(items);
      const claimed = deduped.length ? deduped[0].claimed : [];
      entry = { input, ribbons: deduped.flatMap(({ item, ways }, index) => ways.flatMap((way) => {
        const made = circuitRibbonOf(way, item.width, y, claimed, hubs);
        return made.points.length ? { index, ...made } : [];
      })) };
    }
    kept.unshift(entry);
    kept.length = Math.min(kept.length, RIBBONS_KEPT);
    return entry.ribbons;
  };
}
