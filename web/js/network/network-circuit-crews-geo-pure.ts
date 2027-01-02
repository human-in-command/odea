import type { Box } from './network-view-names-pure.ts';
import { boxesOverlap } from './network-view-names-pure.ts';

export const CREW_BRACKET_Y = 0.62;
export const CREW_AUTHORITY_Y = 0.66;
export const CREW_COLLAR_Y = 0.70;
export const CREW_WIREFRAME_BASE_Y = 0.45;
export const CREW_LEADER_FLOAT_LIFT = 5.0;

const BRACKET_SEGMENTS = 28;
const BRACKET_PAD = 11;
const BRACKET_MIN_HALF_X = 24;
const BRACKET_MIN_HALF_Z = 20;
const BRACKET_HALF_SPAN = 0.34 * Math.PI;
const PLATE_EXCLUSION_HALF_W = 24;
const PLATE_EXCLUSION_DEPTH = 14;
const RING_FACTORS = [0, 0.34, 0.62, 0.84, 1.0];
const RING_ANGLES = 32;
const LABEL_GAP_PX = 6;

const WIRE_RING_DASHES = 12;
const WIRE_RING_DUTY = 0.56;
const WIRE_VERTICAL_RIBS = 6;
const WIRE_VERTICAL_DASHES = 2;
const WIRE_STROKE = 0.68;

export interface Point2D {
  x: number;
  z: number;
}

export interface ObstacleDisc {
  x: number;
  z: number;
  r: number;
}

export interface IslandDisc {
  x: number;
  z: number;
  R: number;
}

export interface ResolvedBracketBounds {
  cx: number;
  cz: number;
  rx: number;
  rz: number;
  serifLen: number;
  halfSpan: number;
}

function overlapsPlateZone(x: number, z: number, r: number, island: IslandDisc): boolean {
  const plateZ = island.z + island.R;
  return Math.abs(x - island.x) < PLATE_EXCLUSION_HALF_W + r * 0.5
    && z + r > plateZ - PLATE_EXCLUSION_DEPTH;
}

export function findEmptySeatSpot(
  island: IslandDisc,
  obstacles: readonly ObstacleDisc[],
  anchor: Point2D,
  seatRadius: number,
): Point2D {
  const maxInnerR = Math.max(0, island.R - seatRadius - 2);
  const candidates: Point2D[] = [];
  for (const factor of RING_FACTORS) {
    const dist = maxInnerR * factor;
    if (dist < 1e-3) {
      candidates.push({ x: island.x, z: island.z });
      continue;
    }
    for (let i = 0; i < RING_ANGLES; i++) {
      const angle = (i / RING_ANGLES) * Math.PI * 2 - Math.PI / 2;
      candidates.push({ x: island.x + Math.cos(angle) * dist, z: island.z + Math.sin(angle) * dist });
    }
  }
  const outerDist = island.R + seatRadius * 0.35;
  for (let i = 0; i < RING_ANGLES; i++) {
    const angle = (i / RING_ANGLES) * Math.PI * 2 - Math.PI / 2;
    candidates.push({ x: island.x + Math.cos(angle) * outerDist, z: island.z + Math.sin(angle) * outerDist });
  }

  for (const gap of [14, 10, 6, 3, 1]) {
    let best: Point2D | null = null;
    let bestScore = Infinity;
    for (const cand of candidates) {
      let minClearance = Infinity;
      let collided = false;
      for (const obs of obstacles) {
        const d = Math.hypot(cand.x - obs.x, cand.z - obs.z) - (obs.r + seatRadius);
        if (d < gap) { collided = true; break; }
        if (d < minClearance) minClearance = d;
      }
      if (collided) continue;
      const distCenter = Math.hypot(cand.x - island.x, cand.z - island.z);
      const outsidePenalty = Math.max(0, distCenter + seatRadius - island.R + 1) * 40;
      const platePenalty = overlapsPlateZone(cand.x, cand.z, seatRadius, island) ? 180 : 0;
      const anchorDist = Math.hypot(cand.x - anchor.x, cand.z - anchor.z);
      const clearance = Math.min(36, Number.isFinite(minClearance) ? minClearance : 36);
      const score = outsidePenalty + platePenalty + anchorDist * 0.2 - clearance * 2.2;
      if (score < bestScore) {
        bestScore = score;
        best = cand;
      }
    }
    if (best) return best;
  }
  return { x: island.x + island.R * 0.65, z: island.z };
}

export function computeBracketBounds(members: readonly ObstacleDisc[]): ResolvedBracketBounds {
  let minX = Infinity, maxX = -Infinity, minZ = Infinity, maxZ = -Infinity;
  for (const m of members) {
    minX = Math.min(minX, m.x - m.r);
    maxX = Math.max(maxX, m.x + m.r);
    minZ = Math.min(minZ, m.z - m.r);
    maxZ = Math.max(maxZ, m.z + m.r);
  }
  const cx = (minX + maxX) / 2;
  const cz = (minZ + maxZ) / 2;
  const rx = Math.max(BRACKET_MIN_HALF_X, (maxX - minX) / 2 + BRACKET_PAD);
  const rz = Math.max(BRACKET_MIN_HALF_Z, (maxZ - minZ) / 2 + BRACKET_PAD * 0.9);
  const serifLen = Math.min(14, Math.max(6, rx * 0.24));
  return { cx, cz, rx, rz, serifLen, halfSpan: BRACKET_HALF_SPAN };
}

export function bracketCurvePoints(
  bounds: ResolvedBracketBounds,
  side: 'left' | 'right',
  segments = BRACKET_SEGMENTS,
): Point2D[] {
  const { cx, cz, rx, rz, serifLen, halfSpan } = bounds;
  const sign = side === 'right' ? 1 : -1;
  const pts: Point2D[] = [];

  const startX = cx + sign * rx * Math.cos(-halfSpan);
  const startZ = cz + rz * Math.sin(-halfSpan);
  pts.push({ x: startX - sign * serifLen, z: startZ });

  for (let i = 0; i <= segments; i++) {
    const a = -halfSpan + (i / segments) * (halfSpan * 2);
    pts.push({
      x: cx + sign * rx * Math.cos(a),
      z: cz + rz * Math.sin(a),
    });
  }

  const endX = cx + sign * rx * Math.cos(halfSpan);
  const endZ = cz + rz * Math.sin(halfSpan);
  pts.push({ x: endX - sign * serifLen, z: endZ });
  return pts;
}

function unitNormal(ax: number, az: number, bx: number, bz: number): [number, number] {
  const dx = bx - ax;
  const dz = bz - az;
  const len = Math.hypot(dx, dz);
  if (len < 1e-6) return [0, 1];
  return [-dz / len, dx / len];
}

export function ribbonTriangles(points: readonly Point2D[], width: number, y: number): number[] {
  if (points.length < 2 || width <= 0) return [];
  const half = width / 2;
  const leftX: number[] = [];
  const leftZ: number[] = [];
  const rightX: number[] = [];
  const rightZ: number[] = [];

  for (let i = 0; i < points.length; i++) {
    const prev = points[Math.max(0, i - 1)];
    const curr = points[i];
    const next = points[Math.min(points.length - 1, i + 1)];

    let nx: number, nz: number;
    let scale = half;
    if (i === 0) {
      [nx, nz] = unitNormal(curr.x, curr.z, next.x, next.z);
    } else if (i === points.length - 1) {
      [nx, nz] = unitNormal(prev.x, prev.z, curr.x, curr.z);
    } else {
      const [n1x, n1z] = unitNormal(prev.x, prev.z, curr.x, curr.z);
      const [n2x, n2z] = unitNormal(curr.x, curr.z, next.x, next.z);
      const mx = n1x + n2x;
      const mz = n1z + n2z;
      const mLen = Math.hypot(mx, mz);
      if (mLen < 1e-4) {
        nx = n1x;
        nz = n1z;
      } else {
        nx = mx / mLen;
        nz = mz / mLen;
        const dot = Math.max(0.45, nx * n1x + nz * n1z);
        scale = Math.min(half * 2.1, half / dot);
      }
    }
    leftX.push(curr.x + nx * scale);
    leftZ.push(curr.z + nz * scale);
    rightX.push(curr.x - nx * scale);
    rightZ.push(curr.z - nz * scale);
  }

  const out: number[] = [];
  for (let i = 0; i < points.length - 1; i++) {
    out.push(
      leftX[i], y, leftZ[i],
      rightX[i], y, rightZ[i],
      leftX[i + 1], y, leftZ[i + 1],
      leftX[i + 1], y, leftZ[i + 1],
      rightX[i], y, rightZ[i],
      rightX[i + 1], y, rightZ[i + 1],
    );
  }
  return out;
}

export function dashedLineTriangles(
  from: Point2D,
  to: Point2D,
  y: number,
  width = 0.85,
  dashLen = 2.2,
  gapLen = 3.2,
  insetStart = 0,
  insetEnd = 0,
): number[] {
  const dx = to.x - from.x;
  const dz = to.z - from.z;
  const dist = Math.hypot(dx, dz);
  if (dist <= insetStart + insetEnd + 0.5) return [];
  const ux = dx / dist;
  const uz = dz / dist;
  const nx = -uz * (width / 2);
  const nz = ux * (width / 2);

  const out: number[] = [];
  const endDist = dist - insetEnd;
  const stride = dashLen + gapLen;
  for (let d = insetStart; d < endDist; d += stride) {
    const d1 = Math.min(endDist, d + dashLen);
    if (d1 - d < 0.3) break;
    const ax = from.x + ux * d;
    const az = from.z + uz * d;
    const bx = from.x + ux * d1;
    const bz = from.z + uz * d1;
    out.push(
      ax + nx, y, az + nz,
      ax - nx, y, az - nz,
      bx + nx, y, bz + nz,
      bx + nx, y, bz + nz,
      ax - nx, y, az - nz,
      bx - nx, y, bz - nz,
    );
  }
  return out;
}

function pushQuad(
  out: number[],
  ax: number, ay: number, az: number,
  bx: number, by: number, bz: number,
  cx: number, cy: number, cz: number,
  dx: number, dy: number, dz: number,
): void {
  out.push(
    ax, ay, az, bx, by, bz, cx, cy, cz,
    ax, ay, az, cx, cy, cz, dx, dy, dz,
  );
}

function addDashedRing3D(
  out: number[],
  cx: number,
  cz: number,
  r: number,
  y: number,
  stroke: number,
  dashes = WIRE_RING_DASHES,
  duty = WIRE_RING_DUTY,
): void {
  const step = (Math.PI * 2) / dashes;
  const arc = step * duty;
  const half = stroke / 2;
  const rIn = Math.max(0.5, r - half);
  const rOut = r + half;
  const sub = 3;

  for (let i = 0; i < dashes; i++) {
    const a0 = i * step;
    for (let s = 0; s < sub; s++) {
      const t0 = a0 + (s / sub) * arc;
      const t1 = a0 + ((s + 1) / sub) * arc;
      const c0 = Math.cos(t0), s0 = Math.sin(t0);
      const c1 = Math.cos(t1), s1 = Math.sin(t1);
      pushQuad(
        out,
        cx + c0 * rOut, y, cz + s0 * rOut,
        cx + c0 * rIn, y, cz + s0 * rIn,
        cx + c1 * rIn, y, cz + s1 * rIn,
        cx + c1 * rOut, y, cz + s1 * rOut,
      );
      pushQuad(
        out,
        cx + c0 * r, y - half, cz + s0 * r,
        cx + c0 * r, y + half, cz + s0 * r,
        cx + c1 * r, y + half, cz + s1 * r,
        cx + c1 * r, y - half, cz + s1 * r,
      );
    }
  }
}

export function wireframeCylinderTriangles(
  cx: number,
  cz: number,
  r: number,
  h: number,
  yBase = CREW_WIREFRAME_BASE_Y,
  stroke = WIRE_STROKE,
): number[] {
  const out: number[] = [];
  const yTop = yBase + Math.max(2, h);
  addDashedRing3D(out, cx, cz, r, yBase, stroke);
  addDashedRing3D(out, cx, cz, r, yTop, stroke);

  const span = yTop - yBase;
  const half = stroke * 0.45;
  const segStep = span / WIRE_VERTICAL_DASHES;
  for (let i = 0; i < WIRE_VERTICAL_RIBS; i++) {
    const a = (i / WIRE_VERTICAL_RIBS) * Math.PI * 2;
    const rx = cx + Math.cos(a) * r;
    const rz = cz + Math.sin(a) * r;
    const tx = -Math.sin(a) * half;
    const tz = Math.cos(a) * half;
    const nx = Math.cos(a) * half;
    const nz = Math.sin(a) * half;
    for (let k = 0; k < WIRE_VERTICAL_DASHES; k++) {
      const y0 = yBase + k * segStep + segStep * 0.14;
      const y1 = yBase + (k + 1) * segStep - segStep * 0.14;
      if (y1 <= y0) continue;
      pushQuad(out, rx - tx, y0, rz - tz, rx + tx, y0, rz + tz, rx + tx, y1, rz + tz, rx - tx, y1, rz - tz);
      pushQuad(out, rx - nx, y0, rz - nz, rx + nx, y0, rz + nz, rx + nx, y1, rz + nz, rx - nx, y1, rz - nz);
    }
  }
  return out;
}

export interface LeaderRingSpec {
  floatY: number;
  ringRadius: number;
  tubeRadius: number;
  fillRadius: number;
  collarOuter: number;
  collarInner: number;
}

export function leaderRingGeometrySpec(r: number, h: number): LeaderRingSpec {
  return {
    floatY: Math.max(2, h) + CREW_LEADER_FLOAT_LIFT,
    ringRadius: r * 1.12,
    tubeRadius: Math.max(0.75, r * 0.09),
    fillRadius: r * 1.06,
    collarOuter: r * 1.32,
    collarInner: r * 1.20,
  };
}

export interface CrewDomLabelInput {
  id: string;
  kind: 'seat' | 'badge';
  anchorX: number;
  anchorY: number;
  topY: number;
  bottomY: number;
  w: number;
  h: number;
  ahead: boolean;
}

export interface CrewDomLabelPlaced {
  id: string;
  visible: boolean;
  x: number;
  y: number;
}

export interface CrewViewport {
  width: number;
  height: number;
  zoneTop: number;
  zoneBottom: number;
  margin?: number;
}

function clampBox(box: Box, vp: CrewViewport): Box {
  const m = vp.margin ?? 6;
  const maxX = Math.max(m, vp.width - box.w - m);
  const maxY = Math.max(vp.zoneTop + m, vp.height - vp.zoneBottom - box.h - m);
  return {
    x: Math.min(Math.max(box.x, m), maxX),
    y: Math.min(Math.max(box.y, vp.zoneTop + m), maxY),
    w: box.w,
    h: box.h,
  };
}

function overlapArea(a: Box, b: Box, gap = 0): number {
  const ox = Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x) + gap;
  if (ox <= 0) return 0;
  const oy = Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y) + gap;
  return oy > 0 ? ox * oy : 0;
}

function totalOverlapArea(box: Box, obstacles: readonly Box[], gap = 0): number {
  let area = 0;
  for (const obs of obstacles) area += overlapArea(box, obs, gap);
  return area;
}

function badgeLabelCandidates(item: CrewDomLabelInput): Box[] {
  const { anchorX: ax, anchorY: ay, w, h } = item;
  return [
    { x: ax + 6, y: ay + 8, w, h },
    { x: ax + 14, y: ay + 18, w, h },
    { x: ax + 24, y: ay + 12, w, h },
    { x: ax + 10, y: ay - h * 0.5, w, h },
    { x: ax + 24, y: ay - h * 0.5, w, h },
    { x: ax - w * 0.2, y: ay + 20, w, h },
    { x: ax + 24, y: ay + 26, w, h },
    { x: ax + 14, y: ay - h - 12, w, h },
    { x: ax + 26, y: ay - h - 20, w, h },
    { x: ax - w - 12, y: ay + 10, w, h },
    { x: ax - w - 22, y: ay + 20, w, h },
    { x: ax - w - 22, y: ay - h * 0.5, w, h },
    { x: ax - w - 22, y: ay - h - 16, w, h },
  ];
}

function seatLabelCandidates(item: CrewDomLabelInput): Box[] {
  const { anchorX: ax, anchorY: ay, topY, bottomY, w, h } = item;
  return [
    { x: ax - w / 2, y: topY - h - 8, w, h },
    { x: ax - w / 2, y: bottomY + 8, w, h },
    { x: ax + 16, y: ay - h / 2, w, h },
    { x: ax - w - 16, y: ay - h / 2, w, h },
    { x: ax + 18, y: topY - h - 6, w, h },
    { x: ax + 18, y: bottomY + 6, w, h },
    { x: ax - w - 18, y: topY - h - 6, w, h },
    { x: ax - w - 18, y: bottomY + 6, w, h },
    { x: ax + 28, y: ay - h / 2, w, h },
    { x: ax - w - 28, y: ay - h / 2, w, h },
    { x: ax - w / 2, y: topY - h - 22, w, h },
    { x: ax - w / 2, y: bottomY + 22, w, h },
    { x: ax + 26, y: topY - h - 18, w, h },
    { x: ax + 26, y: bottomY + 18, w, h },
    { x: ax - w - 26, y: topY - h - 18, w, h },
    { x: ax - w - 26, y: bottomY + 18, w, h },
    { x: ax + 44, y: ay - h / 2, w, h },
    { x: ax - w - 44, y: ay - h / 2, w, h },
    { x: ax - w / 2, y: topY - h - 38, w, h },
    { x: ax - w / 2, y: bottomY + 38, w, h },
    { x: ax + 42, y: topY - h - 24, w, h },
    { x: ax + 42, y: bottomY + 24, w, h },
    { x: ax - w - 42, y: topY - h - 24, w, h },
    { x: ax - w - 42, y: bottomY + 24, w, h },
  ];
}

export function placeCrewDomLabels(
  items: readonly CrewDomLabelInput[],
  vp: CrewViewport,
  obstacles: readonly Box[],
): CrewDomLabelPlaced[] {
  const taken: Box[] = obstacles.map((b) => ({ ...b }));
  const out: CrewDomLabelPlaced[] = [];

  for (const item of items) {
    if (!item.ahead || item.anchorX < -item.w || item.anchorX > vp.width + item.w
      || item.anchorY < -item.h || item.anchorY > vp.height + item.h) {
      out.push({ id: item.id, visible: false, x: 0, y: 0 });
      continue;
    }

    const candidates = item.kind === 'badge' ? badgeLabelCandidates(item) : seatLabelCandidates(item);
    let chosen: Box | null = null;
    let bestFallback: Box | null = null;
    let bestRawOverlap = Infinity;
    let bestPaddedOverlap = Infinity;

    for (const raw of candidates) {
      const clamped = clampBox(raw, vp);
      if (!taken.some((b) => boxesOverlap(b, clamped, LABEL_GAP_PX))) {
        chosen = clamped;
        break;
      }
      const rawOverlap = totalOverlapArea(clamped, taken, 0);
      const paddedOverlap = totalOverlapArea(clamped, taken, LABEL_GAP_PX);
      if (
        rawOverlap < bestRawOverlap
        || (rawOverlap === bestRawOverlap && paddedOverlap < bestPaddedOverlap)
      ) {
        bestRawOverlap = rawOverlap;
        bestPaddedOverlap = paddedOverlap;
        bestFallback = clamped;
      }
    }

    const placed = chosen ?? bestFallback ?? clampBox(candidates[0], vp);
    taken.push(placed);
    out.push({ id: item.id, visible: true, x: placed.x + placed.w / 2, y: placed.y + placed.h });
  }
  return out;
}
