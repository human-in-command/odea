import { CITY_CLOSE_PX } from './network-labels-pure.ts';

export const CIRCUIT_REST_PX = 7, CIRCUIT_ICON_PX = 6;
export const CIRCUIT_WIDE_PROJECTS = 8;
export const CIRCUIT_DORMANT_SESSIONS = 2;
export const CIRCUIT_DORMANT_PLATE_MAX_PX = 12;
export const CIRCUIT_DORMANT_PLATE_OPACITY = 0.55;
const SIGN_OF_HEAD = 0.52, SIGN_WORKING = 8, SIGN_STILL = 6.5, SIGN_MOST = 24;


export type CircuitKind = 'working' | 'lead' | 'rest' | 'hibernated' | 'human' | 'thread';

export function circuitNamed({ kind, radius = 0, picked = false, unrelated = false, drawn = true }: {kind: CircuitKind, radius?: number, picked?: boolean, unrelated?: boolean, drawn?: boolean}) {
  if (!drawn) return false;
  if (picked) return true;
  if (unrelated && (kind === 'human' || kind === 'thread')) return false;
  if (kind === 'working' || kind === 'lead' || kind === 'human') return true;
  return radius >= (kind === 'rest' ? CIRCUIT_REST_PX : CITY_CLOSE_PX);
}

export function circuitSignPx(state: 'working'|'rest'|'hibernated', radius: number): number {
  const from = state === 'working' ? 0 : state === 'rest' ? CIRCUIT_ICON_PX : CITY_CLOSE_PX;
  if (radius < from) return 0;
  return Math.min(SIGN_MOST, Math.max(state === 'working' ? SIGN_WORKING : SIGN_STILL, radius * SIGN_OF_HEAD));
}

export function circuitNameRank({ kind, picked = false, near = false, level = 0, threads = 0, shown = false }: {kind: CircuitKind, picked?: boolean, near?: boolean, level?: number, threads?: number, shown?: boolean}): number {
  const rank = picked ? 2000 : near ? 1500 : kind === 'human' ? 800
    : kind === 'working' || kind === 'lead' ? 600 + level * 20 + threads * 6
      : kind === 'rest' ? 420 + level * 5 : kind === 'hibernated' ? 260 : 200;
  return rank + (shown ? 220 : 0);
}

export function isSmallDormantProject({ working = 0, n = 0, recent = false }: { working?: number, n?: number, recent?: boolean }): boolean {
  return working <= 0 && !recent && n <= CIRCUIT_DORMANT_SESSIONS;
}

export function circuitProjectPolicy({ circuit, projectCount, zoomed, hovered, working = 0, n = 0, recent = false }: { circuit: boolean, projectCount: number, zoomed: boolean, hovered: boolean, working?: number, n?: number, recent?: boolean }): { compact: boolean, opacityScale: number } {
  const wide = circuit && projectCount >= CIRCUIT_WIDE_PROJECTS;
  const compact = wide && !zoomed && !hovered && isSmallDormantProject({ working, n, recent });
  return { compact, opacityScale: compact ? CIRCUIT_DORMANT_PLATE_OPACITY : 1 };
}

export function circuitPlateScale(h0: number, least: number, compact: boolean): number {
  if (h0 <= 0) return 1;
  if (compact) return h0 > CIRCUIT_DORMANT_PLATE_MAX_PX ? CIRCUIT_DORMANT_PLATE_MAX_PX / h0 : 1;
  return h0 < least ? least / h0 : 1;
}

export function pinnedShare(foot: {y: number, w: number}, roof: {y: number, w: number}, limit: number): number {
  if (roof.w > 0 && roof.y / roof.w <= limit) return 1;
  if (foot.w <= 0 || foot.y / foot.w >= limit) return 1;
  const t = (limit * foot.w - foot.y) / (roof.y - foot.y - limit * (roof.w - foot.w));
  return t >= 0 && t <= 1 ? t : 1;
}

export function humanGround(x: number, y: number, worldRadius: number, dist: number, tan: number, height: number) {
  const r = worldRadius * (height / 2) / (dist * tan);
  return { x: x - r, y: y - r, w: 2 * r, h: 2 * r };
}

export const circuitOnImage = ({ x, y, z }: {x: number, y: number, z: number}) => Math.abs(x) <= 1 && Math.abs(y) <= 1 && z < 1;

export const CIRCUIT_MOBILE_PX = 600;

export function circuitHumanPolicy({ isMe, invite, teammate, online, picked, near, shown, width }: {isMe: boolean, invite: boolean, teammate: boolean, online: boolean, picked: boolean, near: boolean, shown: boolean, width: number}) {
  const forced = isMe || picked;
  const hiddenMobile = teammate && !isMe && width < CIRCUIT_MOBILE_PX && !online && !picked;
  const named = isMe || !hiddenMobile;
  const datasetCircuit = isMe ? 'me' : invite ? 'invite' : teammate ? 'teammate' : 'human';
  const rank = isMe ? 3000 : circuitNameRank({ kind: online || invite ? 'human' : 'rest', picked, near, shown });
  return { forced, named, datasetCircuit, rank };
}

export function threadClearancePx(ringRadius: number, dist: number, tan: number, height: number, minUp: number, pad: number) {
  return Math.max(minUp, ringRadius * (height / 2) / (Math.max(1, dist) * tan) + pad);
}

export function circuitSignOpacity(dim: boolean, state: 'working'|'rest'|'hibernated', motionSign: string|undefined, { far, still }: {far: number, still: number}): number {
  if (dim) return far;
  if (state === 'hibernated' || motionSign === 'cold') return still;
  return 1;
}
