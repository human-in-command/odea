import { CIRCUIT_CLOSE_PX } from './network-labels-pure.ts';
import { NAME_GAP_PX, NAME_RETURN_WAIT_MS, boxesOverlap } from './network-view-names-pure.ts';
import type { Box } from './network-view-names-pure.ts';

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
  return radius >= (kind === 'rest' ? CIRCUIT_REST_PX : CIRCUIT_CLOSE_PX);
}

export function circuitSignPx(state: 'working'|'rest'|'hibernated', radius: number): number {
  const from = state === 'working' ? 0 : state === 'rest' ? CIRCUIT_ICON_PX : CIRCUIT_CLOSE_PX;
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

export interface CircuitMatrixSnapshot {
  id: number;
  elements: readonly number[] | null;
}

export interface CircuitCameraSnapshot {
  id: number;
  fov: number | undefined;
  x: number | undefined;
  y: number | undefined;
  z: number | undefined;
  matrixWorldInverse: CircuitMatrixSnapshot;
  projectionMatrix: CircuitMatrixSnapshot;
}

export interface CircuitPlateSnapshot {
  g: number;
  d: number;
  h2: number;
  b: number;
}

export interface CircuitTowerSnapshot {
  id: string;
  hasSess: boolean;
  sessState: string;
  agentType: string;
  sceneState: string;
  x: number | undefined;
  y: number | undefined;
  z: number | undefined;
  lit: boolean;
  width: number;
  head: boolean;
  rank: number;
  visible: boolean;
  dim: boolean;
  signId: number;
  motionSign: string;
}

export interface CircuitPendingSnapshot {
  key: string;
  elId: number;
  hum: boolean;
  nx: number;
  ny: number;
  y: number | undefined;
  hasNode: boolean;
  nodeX: number | undefined;
  nodeY: number | undefined;
  nodeZ: number | undefined;
  sessionId: number | undefined;
  head: boolean;
  rank: number;
  width: number;
  invite: boolean;
  teammate: boolean;
  online: boolean;
  humanScaleX: number;
  near: boolean;
  gold: boolean;
  ringed: boolean;
  circuitRing: boolean;
  className: string;
  text: string;
  datasetCircuit: string | undefined;
  datasetCtxNature: string | undefined;
  datasetTie: string | undefined;
  datasetSign: string | undefined;
  overflow: string;
  opacity: string;
  transition: string;
  transform: string;
  shown: boolean;
  leftAtMs: number | undefined;
}

export interface CircuitNamesSnapshot {
  camera: CircuitCameraSnapshot;
  width: number;
  height: number;
  zoneTop: number;
  zoneBottom: number;
  hover: string | null;
  chosen: string | null;
  sheetSession: number | null;
  meId: string | null;
  light: boolean;
  lang: string;
  circuitAsked: string | null;
  circuitChoseAt: number | undefined;
  circuitLeftId: number;
  circuitNear: boolean;
  plates: readonly CircuitPlateSnapshot[];
  towers: readonly CircuitTowerSnapshot[];
  pending: readonly CircuitPendingSnapshot[];
}

export interface CircuitNamesCache {
  snapshot: CircuitNamesSnapshot;
  nextDueMs: number | null;
  computedAtMs: number;
}

export interface CircuitFreeName {
  id: string;
  box: Box;
  shown: boolean;
}

function sameNumber(a: number | undefined, b: number | undefined): boolean {
  return a === b || (a !== a && b !== b);
}

function sameMatrix(a: CircuitMatrixSnapshot, b: CircuitMatrixSnapshot): boolean {
  if (a.id !== b.id) return false;
  if (a.elements === b.elements) return true;
  if (!a.elements || !b.elements || a.elements.length !== b.elements.length) return false;
  for (let i = 0; i < a.elements.length; i++) {
    if (!sameNumber(a.elements[i], b.elements[i])) return false;
  }
  return true;
}

function sameCamera(a: CircuitCameraSnapshot, b: CircuitCameraSnapshot): boolean {
  return a.id === b.id
    && sameNumber(a.fov, b.fov)
    && sameNumber(a.x, b.x)
    && sameNumber(a.y, b.y)
    && sameNumber(a.z, b.z)
    && sameMatrix(a.matrixWorldInverse, b.matrixWorldInverse)
    && sameMatrix(a.projectionMatrix, b.projectionMatrix);
}

function samePlates(a: readonly CircuitPlateSnapshot[], b: readonly CircuitPlateSnapshot[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    const x = a[i], y = b[i];
    if (!sameNumber(x.g, y.g) || !sameNumber(x.d, y.d) || !sameNumber(x.h2, y.h2) || !sameNumber(x.b, y.b)) return false;
  }
  return true;
}

function sameTowers(a: readonly CircuitTowerSnapshot[], b: readonly CircuitTowerSnapshot[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    const x = a[i], y = b[i];
    if (
      x.id !== y.id
      || x.hasSess !== y.hasSess
      || x.sessState !== y.sessState
      || x.agentType !== y.agentType
      || x.sceneState !== y.sceneState
      || !sameNumber(x.x, y.x)
      || !sameNumber(x.y, y.y)
      || !sameNumber(x.z, y.z)
      || x.lit !== y.lit
      || !sameNumber(x.width, y.width)
      || x.head !== y.head
      || !sameNumber(x.rank, y.rank)
      || x.visible !== y.visible
      || x.dim !== y.dim
      || x.signId !== y.signId
      || x.motionSign !== y.motionSign
    ) return false;
  }
  return true;
}

function samePending(a: readonly CircuitPendingSnapshot[], b: readonly CircuitPendingSnapshot[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    const x = a[i], y = b[i];
    if (
      x.key !== y.key
      || x.elId !== y.elId
      || x.hum !== y.hum
      || !sameNumber(x.nx, y.nx)
      || !sameNumber(x.ny, y.ny)
      || !sameNumber(x.y, y.y)
      || x.hasNode !== y.hasNode
      || !sameNumber(x.nodeX, y.nodeX)
      || !sameNumber(x.nodeY, y.nodeY)
      || !sameNumber(x.nodeZ, y.nodeZ)
      || !sameNumber(x.sessionId, y.sessionId)
      || x.head !== y.head
      || !sameNumber(x.rank, y.rank)
      || !sameNumber(x.width, y.width)
      || x.invite !== y.invite
      || x.teammate !== y.teammate
      || x.online !== y.online
      || !sameNumber(x.humanScaleX, y.humanScaleX)
      || x.near !== y.near
      || x.gold !== y.gold
      || x.ringed !== y.ringed
      || x.circuitRing !== y.circuitRing
      || x.className !== y.className
      || x.text !== y.text
      || x.datasetCircuit !== y.datasetCircuit
      || x.datasetCtxNature !== y.datasetCtxNature
      || x.datasetTie !== y.datasetTie
      || x.datasetSign !== y.datasetSign
      || x.overflow !== y.overflow
      || x.opacity !== y.opacity
      || x.transition !== y.transition
      || x.transform !== y.transform
      || x.shown !== y.shown
      || !sameNumber(x.leftAtMs, y.leftAtMs)
    ) return false;
  }
  return true;
}

export function circuitNamesSnapshotsEqual(a: CircuitNamesSnapshot, b: CircuitNamesSnapshot): boolean {
  return sameCamera(a.camera, b.camera)
    && sameNumber(a.width, b.width)
    && sameNumber(a.height, b.height)
    && sameNumber(a.zoneTop, b.zoneTop)
    && sameNumber(a.zoneBottom, b.zoneBottom)
    && a.hover === b.hover
    && a.chosen === b.chosen
    && a.sheetSession === b.sheetSession
    && a.meId === b.meId
    && a.light === b.light
    && a.lang === b.lang
    && a.circuitAsked === b.circuitAsked
    && sameNumber(a.circuitChoseAt, b.circuitChoseAt)
    && a.circuitLeftId === b.circuitLeftId
    && a.circuitNear === b.circuitNear
    && samePlates(a.plates, b.plates)
    && sameTowers(a.towers, b.towers)
    && samePending(a.pending, b.pending);
}

export function circuitNamesCacheHit(
  cache: CircuitNamesCache | null | undefined,
  next: CircuitNamesSnapshot,
  nowMs: number,
): boolean {
  if (!cache) return false;
  if (nowMs < cache.computedAtMs) return false;
  if (cache.nextDueMs !== null && nowMs >= cache.nextDueMs) return false;
  return circuitNamesSnapshotsEqual(cache.snapshot, next);
}

export function nextCircuitNamesDueMs({
  free,
  leftAt,
  choseAtMs,
  choseNow,
  nowMs,
  chooseMs,
  returnWaitMs = NAME_RETURN_WAIT_MS,
  gapPx = NAME_GAP_PX,
}: {
  free: readonly CircuitFreeName[];
  leftAt: Record<string, number>;
  choseAtMs: number;
  choseNow: boolean;
  nowMs: number;
  chooseMs: number;
  returnWaitMs?: number;
  gapPx?: number;
}): number | null {
  let earliest: number | null = null;
  const chooseDue = choseAtMs + chooseMs;
  const pushDue = (t: number) => {
    if (earliest === null || t < earliest) earliest = t;
  };
  for (const item of free) {
    if (item.shown) continue;
    const left = leftAt[item.id];
    const returnDue = left != null ? left + returnWaitMs : null;
    if (returnDue !== null && returnDue > nowMs) pushDue(Math.max(chooseDue, returnDue));
    else if (!choseNow) pushDue(chooseDue);
  }
  if (!choseNow && (earliest === null || chooseDue < earliest)) {
    const shownBoxes: Box[] = [];
    for (const item of free) {
      if (!item.shown) continue;
      const left = leftAt[item.id];
      if (left != null && left + returnWaitMs > chooseDue) {
        pushDue(chooseDue);
        break;
      }
      if (shownBoxes.some((b) => boxesOverlap(b, item.box, gapPx))) {
        pushDue(chooseDue);
        break;
      }
      shownBoxes.push(item.box);
    }
  }
  return earliest;
}
