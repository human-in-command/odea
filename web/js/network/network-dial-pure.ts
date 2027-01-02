import { smoothed } from './network-partition-pure.ts';
import { stepAt } from './network-temporal-pure.ts';
import type { Alone, Axis, Exchange, Lineage, Project, Pulse, Score } from './network-temporal-pure.ts';

const HOUR_MS = 3600000;
const DAY_HOURS = 24;
const TAU = Math.PI * 2;
const TOP = -Math.PI / 2;
const OPEN_SEAM = 0.18;
const NARROW_WIDTH = 680;
const MAX_NARROW_DIAL_H = 460;
const MAX_RINGS = 18;
const LEVELS = [0.15, 0.5];
const LEVEL_RATIOS = [0.38, 0.68, 1];
const PACK_GAP_RAD = 0.055;
const MIN_TICK_ARC = 56;
const NOW_LABEL_CLEAR_RAD = 0.24;

export const TEMPORAL_MODES = Object.freeze(['partition', 'dial'] as const);
export type TemporalMode = (typeof TEMPORAL_MODES)[number];

export type DialFrame = {
  width: number; height: number; narrow: boolean; cx: number; cy: number;
  outerR: number; crownR: number; bandOuterR: number; bandInnerR: number;
  hubR: number; tickLabelR: number; svgWidth: number; svgHeight: number; listWidth: number;
};
export type DialSpan = { startAngle: number; sweep: number; circadian: boolean };
export type DialTextAnchor = 'start' | 'middle' | 'end';
export type DialLabelPos = { x: number; y: number; anchor: DialTextAnchor };
export type DialTick = { atMs: number; angle: number; day: boolean; major: boolean; labeled: boolean };
export type DialProjectRing = { key: string; r: number; half: number; maxHalf: number; outer: number; inner: number };
export type DialGold = { petals: string; drops: string; dots: { x: number; y: number }[] };
export type DialSessionRing = {
  sessionId: number; lineageId: string; parentSessionId: number | null;
  label: string; depth: number; orbit: number; r: number; half: number; startMs: number; endMs: number;
};
export type DialSummary = {
  kind: 'overview' | 'project'; title: string; messages: number;
  projects: number; sessions: number; human: number; bridges: number; handoffs: number;
};

const r1 = (n: number) => Math.round(n * 10) / 10;
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

export function normalizeTemporalMode(value: string | null | undefined): TemporalMode {
  return value === 'dial' ? 'dial' : 'partition';
}

export function dialFrameOf(width: number, height: number): DialFrame {
  const narrow = width < NARROW_WIDTH;
  const listWidth = narrow ? width : clamp(Math.round(width * 0.27), 200, 260);
  const dialW = narrow ? width : Math.max(240, width - listWidth - 16);
  const marginX = narrow ? 56 : 60;
  const marginY = narrow ? 28 : 30;
  const maxRByW = dialW / 2 - marginX;
  const dialH = narrow
    ? Math.max(220, Math.min(MAX_NARROW_DIAL_H, Math.round(2 * (Math.max(72, maxRByW) + marginY))))
    : Math.max(260, height);
  const outerR = Math.max(72, r1(Math.min(maxRByW, dialH / 2 - marginY)));
  const tickLabelR = r1(outerR + (narrow ? 9 : 10));
  const crownR = r1(outerR - (narrow ? 9 : 11));
  const bandOuterR = r1(crownR - (narrow ? 12 : 14));
  const bandInnerR = r1(Math.max(36, outerR * 0.34));
  const hubR = r1(Math.max(28, bandInnerR - (narrow ? 6 : 8)));
  return {
    width, height, narrow, cx: r1(dialW / 2), cy: r1(dialH / 2),
    outerR, crownR, bandOuterR, bandInnerR, hubR, tickLabelR,
    svgWidth: dialW, svgHeight: Math.ceil(dialH), listWidth,
  };
}

export function dialSpan(axis: Axis): DialSpan {
  const hours = Math.round((axis.endMs - axis.startMs) / HOUR_MS);
  if (hours === DAY_HOURS) {
    const d = new Date(axis.startMs);
    const dayMinutes = d.getHours() * 60 + d.getMinutes() + d.getSeconds() / 60 + d.getMilliseconds() / 60000;
    return { startAngle: TOP + (dayMinutes / (DAY_HOURS * 60)) * TAU, sweep: TAU, circadian: true };
  }
  return { startAngle: TOP + OPEN_SEAM / 2, sweep: TAU - OPEN_SEAM, circadian: false };
}

export function angleOf(axis: Axis, atMs: number): number {
  const { startAngle, sweep } = dialSpan(axis);
  return startAngle + ((atMs - axis.startMs) / (axis.endMs - axis.startMs)) * sweep;
}

export function polar(cx: number, cy: number, r: number, angle: number): { x: number; y: number } {
  return { x: r1(cx + r * Math.cos(angle)), y: r1(cy + r * Math.sin(angle)) };
}

export function dialLabelAnchor(angle: number): DialTextAnchor {
  const cos = Math.cos(angle);
  if (cos > 0.35) return 'start';
  if (cos < -0.35) return 'end';
  return 'middle';
}

export function dialLabelPos(frame: DialFrame, angle: number): DialLabelPos {
  const cos = Math.cos(angle), sin = Math.sin(angle);
  return {
    x: r1(frame.cx + frame.tickLabelR * cos),
    y: r1(frame.cy + (frame.tickLabelR + 5) * sin),
    anchor: dialLabelAnchor(angle),
  };
}

function angleDelta(a: number, b: number): number {
  const diff = Math.abs((((a - b) % TAU) + TAU) % TAU);
  return Math.min(diff, TAU - diff);
}

export function dialTimeAt(axis: Axis, frame: DialFrame, x: number, y: number): number | null {
  const dx = x - frame.cx, dy = y - frame.cy, dist = Math.hypot(dx, dy);
  if (dist < frame.hubR || dist > frame.outerR + 8) return null;
  const { startAngle, sweep } = dialSpan(axis);
  const delta = (((Math.atan2(dy, dx) - startAngle) % TAU) + TAU) % TAU;
  if (delta > sweep) return null;
  const t = axis.startMs + (delta / sweep) * (axis.endMs - axis.startMs);
  return t < axis.startMs || t > axis.nowMs ? null : t;
}

export function dialTicksOf(axis: Axis, frame: DialFrame): DialTick[] {
  const hours = Math.round((axis.endMs - axis.startMs) / HOUR_MS);
  const { sweep } = dialSpan(axis);
  const arc = sweep * frame.tickLabelR;
  const nowAngle = angleOf(axis, axis.nowMs);
  const fits = (stepH: number) => (arc / hours) * stepH >= MIN_TICK_ARC;
  let stepH = 24, labelEvery = 24;
  if (hours <= 6) {
    stepH = 1;
    labelEvery = [1, 2, 3].find(fits) || 3;
  } else if (hours <= 24) {
    stepH = 1;
    labelEvery = frame.outerR < 115 ? 6 : ([3, 6].find(fits) || 6);
  } else {
    labelEvery = fits(24) ? 24 : 48;
  }
  const d = new Date(axis.startMs);
  d.setMinutes(0, 0, 0);
  d.setHours(stepH === 24 ? 0 : Math.floor(d.getHours() / stepH) * stepH);
  const out: DialTick[] = [];
  const nowClearRad = Math.max(NOW_LABEL_CLEAR_RAD, 38 / frame.tickLabelR);
  let lastLabeledAngle: number | null = null;
  for (let n = 0; d.getTime() < axis.endMs; n += 1) {
    const atMs = d.getTime();
    if (atMs >= axis.startMs) {
      const angle = angleOf(axis, atMs);
      const day = d.getHours() === 0;
      const major = stepH === 24 ? n % (labelEvery / 24) === 0 : d.getHours() % labelEvery === 0;
      const clearNow = angleDelta(angle, nowAngle) >= nowClearRad;
      const clearPrev = lastLabeledAngle === null || angleDelta(angle, lastLabeledAngle) * frame.tickLabelR >= MIN_TICK_ARC * 0.85;
      const labeled = major && clearNow && clearPrev;
      if (labeled) lastLabeledAngle = angle;
      out.push({ atMs, angle, day, major, labeled });
    }
    d.setHours(d.getHours() + stepH);
  }
  return out;
}

export function arcSegmentPath(cx: number, cy: number, r: number, a0: number, a1: number): string {
  const span = a1 - a0;
  if (!(span > 0) || !(r > 0)) return '';
  if (span >= TAU - 0.002) {
    const mid = a0 + Math.PI;
    return arcSegmentPath(cx, cy, r, a0, mid) + arcSegmentPath(cx, cy, r, mid, a1);
  }
  const p0 = polar(cx, cy, r, a0), p1 = polar(cx, cy, r, a1);
  return `M${p0.x} ${p0.y}A${r1(r)} ${r1(r)} 0 ${span > Math.PI ? 1 : 0} 1 ${p1.x} ${p1.y}`;
}

export function annularArcPath(cx: number, cy: number, rIn: number, rOut: number, a0: number, a1: number): string {
  const span = a1 - a0;
  if (!(span > 0) || !(rOut > rIn) || !(rOut > 0)) return '';
  const inner = Math.max(0.5, rIn);
  if (span >= TAU - 0.002) {
    const mid = a0 + Math.PI;
    return annularArcPath(cx, cy, inner, rOut, a0, mid) + annularArcPath(cx, cy, inner, rOut, mid, a1);
  }
  const large = span > Math.PI ? 1 : 0;
  const o0 = polar(cx, cy, rOut, a0), o1 = polar(cx, cy, rOut, a1);
  const i1 = polar(cx, cy, inner, a1), i0 = polar(cx, cy, inner, a0);
  return `M${o0.x} ${o0.y}A${r1(rOut)} ${r1(rOut)} 0 ${large} 1 ${o1.x} ${o1.y}`
    + `L${i1.x} ${i1.y}A${r1(inner)} ${r1(inner)} 0 ${large} 0 ${i0.x} ${i0.y}Z`;
}

export function polarDiamondPath(cx: number, cy: number, r: number, angle: number, size: number): string {
  const cos = Math.cos(angle), sin = Math.sin(angle);
  const ox = cx + r * cos, oy = cy + r * sin;
  const rx = cos * size, ry = sin * size, tx = -sin * size, ty = cos * size;
  return `M${r1(ox + rx)} ${r1(oy + ry)}L${r1(ox + tx)} ${r1(oy + ty)}`
    + `L${r1(ox - rx)} ${r1(oy - ry)}L${r1(ox - tx)} ${r1(oy - ty)}Z`;
}

export function dialProjectRingsOf(projects: Project[], frame: DialFrame): { rings: DialProjectRing[]; overflow: Project[]; peak: number } {
  if (!projects.length) return { rings: [], overflow: [], peak: 0 };
  const bandSpan = Math.max(0, frame.bandOuterR - frame.bandInnerR);
  const maxCount = Math.max(1, Math.min(MAX_RINGS, Math.floor(bandSpan / (frame.narrow ? 6.5 : 8))));
  const shown = projects.slice(0, maxCount), overflow = projects.slice(maxCount);
  const peaks = shown.map((p) => Math.sqrt(Math.max(0, ...smoothed(p.value))));
  const top = Math.max(0, ...peaks), sum = peaks.reduce((a, b) => a + b, 0);
  const least = Math.min(frame.narrow ? 11 : 15, bandSpan / shown.length);
  const extra = Math.max(0, bandSpan - least * shown.length);
  const maxSlot = frame.narrow ? 34 : 50;
  const slots = shown.map((_, i) => Math.min(maxSlot, least + (sum > 0 ? (extra * peaks[i]) / sum : extra / shown.length)));
  const pad = Math.max(0, (bandSpan - slots.reduce((a, b) => a + b, 0)) / (shown.length + 1));
  const gap = shown.length > 10 ? 1.4 : 2.4;
  let cursor = frame.bandOuterR - pad;
  const rings: DialProjectRing[] = shown.map((p, i) => {
    const slot = slots[i], outer = r1(cursor), inner = r1(cursor - slot);
    cursor -= slot + pad;
    const maxHalf = r1(Math.max(0.8, (slot - gap) / 2));
    return { key: p.key, r: r1((outer + inner) / 2), half: maxHalf, maxHalf, outer, inner };
  });
  const scale = Math.min(...rings.map((ring, i) => (peaks[i] > 0 ? ring.maxHalf / peaks[i] : Infinity)));
  rings.forEach((ring, i) => { ring.half = Number.isFinite(scale) ? r1(peaks[i] * scale) : 0; });
  return { rings, overflow, peak: top * top };
}

function smoothPolarChain(pts: { x: number; y: number }[], prefix: string): string {
  if (!pts.length) return '';
  if (pts.length === 1) return `${prefix}${pts[0].x} ${pts[0].y}`;
  let out = `${prefix}${pts[0].x} ${pts[0].y}`;
  for (let i = 1; i < pts.length - 1; i += 1) {
    const p = pts[i], n = pts[i + 1];
    out += `Q${p.x} ${p.y} ${r1((p.x + n.x) / 2)} ${r1((p.y + n.y) / 2)}`;
  }
  const end = pts[pts.length - 1];
  return `${out}L${end.x} ${end.y}`;
}

export function polarRiverPath(values: ArrayLike<number>, axis: Axis, frame: DialFrame, ring: DialProjectRing): string {
  const smooth = smoothed(values), peak = Math.max(0, ...smooth);
  const thick = (v: number) => (peak > 0 && v > 0 ? Math.max(0.8, Math.sqrt(v / peak) * ring.half) : 0.45);
  const last = Math.max(0, stepAt(axis, axis.nowMs));
  const samples: [number, number][] = [[angleOf(axis, axis.startMs), thick(smooth[0] || 0)]];
  for (let i = 0; i < last; i += 1) samples.push([angleOf(axis, axis.startMs + (i + 0.5) * axis.stepMs), thick(smooth[i])]);
  samples.push([angleOf(axis, axis.nowMs), thick(smooth[last] || 0)]);
  const outer = samples.map(([a, h]) => polar(frame.cx, frame.cy, ring.r + h, a));
  const inner = samples.map(([a, h]) => polar(frame.cx, frame.cy, Math.max(2, ring.r - h), a)).reverse();
  return `${smoothPolarChain(outer, 'M')}${smoothPolarChain(inner, 'L')}Z`;
}

export function dialGoldOf(pulses: Pulse[], axis: Axis, frame: DialFrame, rings: DialProjectRing[]): DialGold {
  const byKey = new Map(rings.map((ring) => [ring.key, ring]));
  const most = Math.max(1, ...pulses.map((p) => p.count)), halfW = frame.narrow ? 1.4 : 1.9;
  let petals = '', drops = '';
  const dots: { x: number; y: number }[] = [];
  for (const p of pulses) {
    const angle = angleOf(axis, Math.min(p.atMs, axis.nowMs));
    const cos = Math.cos(angle), sin = Math.sin(angle);
    const tx = -sin * halfW, ty = cos * halfW;
    const r0 = frame.crownR - 1.5, rTop = frame.crownR + 3 + 7 * Math.sqrt(p.count / most);
    const bx = frame.cx + r0 * cos, by = frame.cy + r0 * sin, ex = frame.cx + rTop * cos, ey = frame.cy + rTop * sin;
    petals += `M${r1(bx - tx)} ${r1(by - ty)}L${r1(ex - tx)} ${r1(ey - ty)}L${r1(ex + tx)} ${r1(ey + ty)}L${r1(bx + tx)} ${r1(by + ty)}Z`;
    const reached = p.projects.flatMap((key) => byKey.get(key) || []);
    for (const ring of reached) dots.push(polar(frame.cx, frame.cy, ring.r, angle));
    if (reached.length) {
      const pStart = polar(frame.cx, frame.cy, frame.crownR - 2, angle);
      const pEnd = polar(frame.cx, frame.cy, Math.min(...reached.map((ring) => ring.r)), angle);
      drops += `M${pStart.x} ${pStart.y}L${pEnd.x} ${pEnd.y}`;
    }
  }
  return { petals, drops, dots };
}

export function dialAlonePaths(alone: Alone[], axis: Axis, frame: DialFrame): string[] {
  return alone
    .map((a) => annularArcPath(frame.cx, frame.cy, frame.bandInnerR - 2, frame.outerR, angleOf(axis, a.startMs), angleOf(axis, a.endMs)))
    .filter(Boolean);
}

export function dialBridgePath(r0: number, r1End: number, angle: number, frame: DialFrame, thread: number): string {
  const p0 = polar(frame.cx, frame.cy, r0, angle), p1 = polar(frame.cx, frame.cy, r1End, angle);
  const dr = Math.abs(r1End - r0);
  if (dr < 1) {
    const midR = Math.max(frame.hubR + 4, r0 - 12);
    const c0 = polar(frame.cx, frame.cy, midR, angle - 0.08), c1 = polar(frame.cx, frame.cy, midR, angle + 0.08);
    return `M${p0.x} ${p0.y}C${c0.x} ${c0.y} ${c1.x} ${c1.y} ${p1.x} ${p1.y}`;
  }
  const bendAngle = clamp(Math.min(44, 12 + dr * 0.34) / Math.max(24, (r0 + r1End) / 2), 0.1, 0.42) * (thread % 2 === 0 ? 1 : -1);
  const c0 = polar(frame.cx, frame.cy, r0, angle + bendAngle), c1 = polar(frame.cx, frame.cy, r1End, angle + bendAngle);
  return `M${p0.x} ${p0.y}C${c0.x} ${c0.y} ${c1.x} ${c1.y} ${p1.x} ${p1.y}`;
}

function lineageExtent(lineage: Lineage, axis: Axis): { startMs: number; endMs: number } {
  if (lineage.spans.length) return { startMs: lineage.spans[0].startMs, endMs: lineage.spans[lineage.spans.length - 1].endMs };
  let first = -1, last = -1;
  for (let i = 0; i < lineage.value.length; i += 1) if (lineage.value[i] > 0) { if (first < 0) first = i; last = i; }
  if (first >= 0) return { startMs: axis.startMs + first * axis.stepMs, endMs: Math.min(axis.nowMs, axis.startMs + (last + 1) * axis.stepMs) };
  return { startMs: axis.startMs, endMs: axis.nowMs };
}

type PackedEntry = { lineage: Lineage; parentSessionId: number | null; startMs: number; endMs: number; weight: number };
type OrbitBucket = { depth: number; weight: number; items: PackedEntry[] };

function packLineagesIntoOrbits(entries: PackedEntry[], axis: Axis, maxOrbits: number): { kept: OrbitBucket[]; hiddenSessions: number } {
  const gapMs = (PACK_GAP_RAD / dialSpan(axis).sweep) * (axis.endMs - axis.startMs);
  const byDepth = new Map<number, PackedEntry[]>();
  for (const item of entries) {
    const list = byDepth.get(item.lineage.depth) || [];
    list.push(item);
    byDepth.set(item.lineage.depth, list);
  }
  const buckets: OrbitBucket[] = [];
  for (const depth of [...byDepth.keys()].sort((a, b) => a - b)) {
    const list = (byDepth.get(depth) || []).sort((a, b) => a.startMs - b.startMs || a.lineage.sessionId - b.lineage.sessionId);
    const open: { endMs: number; bucket: OrbitBucket }[] = [];
    for (const item of list) {
      const slot = open.find((b) => item.startMs >= b.endMs + gapMs);
      if (slot) {
        slot.endMs = Math.max(slot.endMs, item.endMs);
        slot.bucket.weight += item.weight;
        slot.bucket.items.push(item);
      } else {
        const bucket: OrbitBucket = { depth, weight: item.weight, items: [item] };
        open.push({ endMs: item.endMs, bucket });
        buckets.push(bucket);
      }
    }
  }
  if (buckets.length <= maxOrbits) return { kept: buckets, hiddenSessions: 0 };
  const ranked = buckets.map((bucket, idx) => ({ bucket, idx }))
    .sort((a, b) => a.bucket.depth - b.bucket.depth || b.bucket.weight - a.bucket.weight || a.idx - b.idx);
  const chosen = new Set(ranked.slice(0, maxOrbits).map((x) => x.idx));
  return {
    kept: buckets.filter((_, idx) => chosen.has(idx)),
    hiddenSessions: buckets.filter((_, idx) => !chosen.has(idx)).reduce((n, b) => n + b.items.length, 0),
  };
}

export function dialLineageRingsOf(lineages: Lineage[], frame: DialFrame, axis: Axis): {
  rings: DialSessionRing[]; ringBySessionId: Map<number, DialSessionRing>; orbitCount: number; hiddenSessions: number;
} {
  if (!lineages.length) return { rings: [], ringBySessionId: new Map(), orbitCount: 0, hiddenSessions: 0 };
  const sessionIdByLineageId = new Map(lineages.map((l) => [l.id, l.sessionId]));
  const entries: PackedEntry[] = lineages.map((l) => {
    const ext = lineageExtent(l, axis);
    let weight = 0;
    for (let i = 0; i < l.value.length; i += 1) weight += l.value[i];
    return { lineage: l, parentSessionId: l.parent !== null ? (sessionIdByLineageId.get(l.parent) ?? null) : null, ...ext, weight };
  });
  const bandSpan = Math.max(0, frame.bandOuterR - frame.bandInnerR);
  const maxOrbits = Math.max(1, Math.min(MAX_RINGS, Math.floor(bandSpan / (frame.narrow ? 7.5 : 9))));
  const packed = entries.length <= maxOrbits
    ? { kept: entries.map((e) => ({ depth: e.lineage.depth, weight: e.weight, items: [e] })), hiddenSessions: 0 }
    : packLineagesIntoOrbits(entries, axis, maxOrbits);
  const orbitCount = packed.kept.length;
  const pitch = Math.min(frame.narrow ? 24 : 30, bandSpan / Math.max(1, orbitCount));
  const pad = Math.max(0, (bandSpan - pitch * orbitCount) / (orbitCount + 1));
  const half = r1(clamp((pitch - 2.4) / 2, 1.8, 6.5));
  const rings: DialSessionRing[] = [];
  const ringBySessionId = new Map<number, DialSessionRing>();
  packed.kept.forEach((bucket, orbit) => {
    const r = r1(frame.bandOuterR - pad - (orbit + 0.5) * pitch - orbit * pad);
    for (const item of bucket.items) {
      const ring: DialSessionRing = {
        sessionId: item.lineage.sessionId, lineageId: item.lineage.id, parentSessionId: item.parentSessionId,
        label: item.lineage.label, depth: item.lineage.depth, orbit, r, half, startMs: item.startMs, endMs: item.endMs,
      };
      rings.push(ring);
      ringBySessionId.set(ring.sessionId, ring);
    }
  });
  return { rings, ringBySessionId, orbitCount, hiddenSessions: packed.hiddenSessions };
}

export function dialLineagePaths(lineage: Lineage, axis: Axis, frame: DialFrame, r: number, half: number): { life: string; levels: string[] } {
  const life = lineage.spans.map((s) => arcSegmentPath(frame.cx, frame.cy, r, angleOf(axis, s.startMs), angleOf(axis, s.endMs))).join('');
  const levels = LEVEL_RATIOS.map(() => '');
  const stepAngle = dialSpan(axis).sweep / axis.count, gap = stepAngle * r > 5 ? 0.004 : 0;
  const nowAngle = angleOf(axis, axis.nowMs);
  for (let i = 0; i < lineage.value.length; i += 1) {
    const v = lineage.value[i];
    if (!(v > 0)) continue;
    const level = LEVELS.filter((t) => v >= t).length, h = Math.max(1.2, half * LEVEL_RATIOS[level]);
    const a0 = angleOf(axis, axis.startMs + i * axis.stepMs), a1 = Math.min(a0 + stepAngle - gap, nowAngle);
    if (a1 > a0) levels[level] += annularArcPath(frame.cx, frame.cy, r - h, r + h, a0, a1);
  }
  return { life, levels };
}

export function dialLaunchPaths(lineages: Lineage[], ringBySessionId: Map<number, DialSessionRing>, axis: Axis, frame: DialFrame): string {
  let out = '';
  for (const l of lineages) {
    const ring = ringBySessionId.get(l.sessionId);
    const parent = ring && ring.parentSessionId !== null ? ringBySessionId.get(ring.parentSessionId) : undefined;
    const start = l.spans[0]?.startMs;
    if (!ring || !parent || start === undefined || start <= axis.startMs) continue;
    const angle = angleOf(axis, start), back = Math.max(angleOf(axis, axis.startMs), angle - 0.05);
    const p0 = polar(frame.cx, frame.cy, parent.r, back), c0 = polar(frame.cx, frame.cy, parent.r, angle);
    const c1 = polar(frame.cx, frame.cy, ring.r, back), p1 = polar(frame.cx, frame.cy, ring.r, angle);
    out += `M${p0.x} ${p0.y}C${c0.x} ${c0.y} ${c1.x} ${c1.y} ${p1.x} ${p1.y}`;
  }
  return out;
}

export function dialExchangePaths(
  exchanges: Exchange[], lineages: Lineage[], ringBySessionId: Map<number, DialSessionRing>, angle: number, frame: DialFrame,
): string[] {
  const sessionIdByLineageId = new Map(lineages.map((l) => [l.id, l.sessionId]));
  const out: string[] = [];
  for (const e of exchanges) {
    const fromId = sessionIdByLineageId.get(e.from), toId = sessionIdByLineageId.get(e.to);
    if (fromId === undefined || toId === undefined) continue;
    const fromRing = ringBySessionId.get(fromId), toRing = ringBySessionId.get(toId);
    if (fromRing && toRing) out.push(dialBridgePath(fromRing.r, toRing.r, angle, frame, e.thread));
  }
  return out;
}

export function dialProjectAt(rings: DialProjectRing[], frame: DialFrame, x: number, y: number): DialProjectRing | null {
  const dist = Math.hypot(x - frame.cx, y - frame.cy);
  if (dist < frame.bandInnerR - 6 || dist > frame.bandOuterR + 6) return null;
  let best: DialProjectRing | null = null;
  for (const ring of rings) {
    const d = Math.abs(ring.r - dist);
    if (d <= Math.max(ring.maxHalf + 4, 8) && (!best || d < Math.abs(best.r - dist))) best = ring;
  }
  return best;
}

export function dialSessionAt(rings: DialSessionRing[], axis: Axis, frame: DialFrame, x: number, y: number): DialSessionRing | null {
  if (!rings.length) return null;
  const dist = Math.hypot(x - frame.cx, y - frame.cy);
  if (dist < frame.bandInnerR - 6 || dist > frame.bandOuterR + 6) return null;
  let bestR = rings[0].r, bestDiff = Math.abs(bestR - dist);
  for (const ring of rings) {
    const diff = Math.abs(ring.r - dist);
    if (diff < bestDiff) { bestDiff = diff; bestR = ring.r; }
  }
  const onOrbit = rings.filter((ring) => Math.abs(ring.r - bestR) < 0.5);
  if (bestDiff > Math.max(onOrbit[0].half + 5, 10)) return null;
  if (onOrbit.length === 1) return onOrbit[0];
  const t = dialTimeAt(axis, frame, x, y);
  if (t === null) return onOrbit[0];
  const containing = onOrbit.find((ring) => t >= ring.startMs && t <= ring.endMs);
  if (containing) return containing;
  let nearest = onOrbit[0];
  let nearestGap = Math.min(Math.abs(t - nearest.startMs), Math.abs(t - nearest.endMs));
  for (const ring of onOrbit.slice(1)) {
    const gap = Math.min(Math.abs(t - ring.startMs), Math.abs(t - ring.endMs));
    if (gap < nearestGap) { nearestGap = gap; nearest = ring; }
  }
  return nearest;
}

export function inDialHub(frame: DialFrame, x: number, y: number): boolean {
  return Math.hypot(x - frame.cx, y - frame.cy) <= frame.hubR;
}

export function dialSummaryOf(score: Score, focus: Project | undefined, projectName: (key: string) => string): DialSummary {
  if (focus) {
    return {
      kind: 'project', title: projectName(focus.key), messages: focus.messages, projects: 1,
      sessions: focus.sessions, human: focus.humanSteps.length,
      bridges: score.bridges.filter((b) => b.from === focus.key || b.to === focus.key).length, handoffs: focus.handoffs.length,
    };
  }
  return {
    kind: 'overview', title: '', messages: score.totals.messages,
    projects: score.projects.filter((p) => p.active).length,
    sessions: score.projects.reduce((n, p) => n + p.sessions, 0),
    human: score.totals.human, bridges: score.totals.threads, handoffs: score.totals.handoffs,
  };
}

export function fitHubLabel(text: string, hubR: number): string {
  const maxChars = Math.max(6, Math.floor((hubR * 1.6) / 7));
  return text.length <= maxChars ? text : `${text.slice(0, maxChars - 1)}…`;
}
