// @ts-check

import { CITY_CLOSE_PX } from './network-labels-pure.js';

export const CIRCUIT_REST_PX = 7, CIRCUIT_ICON_PX = 6;
export const CIRCUIT_WIDE_PROJECTS = 8;
export const CIRCUIT_DORMANT_SESSIONS = 2;
export const CIRCUIT_DORMANT_PLATE_MAX_PX = 12;
export const CIRCUIT_DORMANT_PLATE_OPACITY = 0.55;
const SIGN_OF_HEAD = 0.52, SIGN_WORKING = 8, SIGN_STILL = 6.5, SIGN_MOST = 24;

/** @typedef {'working'|'lead'|'rest'|'hibernated'|'human'|'thread'} CircuitKind */

/**
 * @param {{kind: CircuitKind, radius?: number, picked?: boolean, unrelated?: boolean, drawn?: boolean, armed?: boolean, wide?: boolean, scheduledFilter?: boolean}} of
 */
export function circuitNamed({ kind, radius = 0, picked = false, unrelated = false, drawn = true, armed = false, wide = false, scheduledFilter = false }) {
  if (!drawn) return false;
  if (picked) return true;
  if (unrelated && (kind === 'human' || kind === 'thread')) return false;
  if (kind === 'working' || kind === 'lead' || kind === 'human') return true;
  if (armed && (wide || scheduledFilter)) return true;
  return radius >= (kind === 'rest' ? CIRCUIT_REST_PX : CITY_CLOSE_PX);
}

/**
 * Wide zoomed-out views collapse wakeups and human threads into compact markers until hovered, zoomed, or filtered.
 * @param {{kind: 'human'|'thread', picked?: boolean, armed?: boolean, wide?: boolean, zoomed?: boolean, scheduledFilter?: boolean}} of
 * @returns {boolean}
 */
export function circuitThreadCompact({ kind, picked = false, armed = false, wide = false, zoomed = false, scheduledFilter = false }) {
  if (!wide || picked || zoomed) return false;
  if (scheduledFilter && armed) return false;
  return armed || kind === 'human';
}

/**
 * @param {'working'|'rest'|'hibernated'} state
 * @param {number} radius
 * @returns {number} half the side of the icon on screen, 0 when it does not show
 */
export function circuitSignPx(state, radius) {
  const from = state === 'working' ? 0 : state === 'rest' ? CIRCUIT_ICON_PX : CITY_CLOSE_PX;
  if (radius < from) return 0;
  return Math.min(SIGN_MOST, Math.max(state === 'working' ? SIGN_WORKING : SIGN_STILL, radius * SIGN_OF_HEAD));
}

/**
 * @param {{kind: CircuitKind, picked?: boolean, near?: boolean, level?: number, threads?: number, shown?: boolean, wide?: boolean, armed?: boolean}} of
 * @returns {number} the higher is placed first
 */
export function circuitNameRank({ kind, picked = false, near = false, level = 0, threads = 0, shown = false, wide = false, armed = false }) {
  const demotedWide = wide && (kind === 'human' || (armed && kind !== 'working' && kind !== 'lead'));
  const rank = picked ? 2000 : near ? 1500
    : kind === 'human' ? (wide ? (armed ? 520 : 500) : 800)
      : kind === 'working' || kind === 'lead' ? 600 + level * 20 + threads * 6
        : armed && wide ? 520
          : kind === 'rest' ? 420 + level * 5 : kind === 'hibernated' ? 260 : 200;
  // Wide view keeps demoted compact markers below working/lead sessions even when already shown (#2654).
  return rank + (shown ? (demotedWide ? 40 : 220) : 0);
}

/**
 * @param {{ working?: number, n?: number, recent?: boolean }} project
 * @returns {boolean}
 */
export function isSmallDormantProject({ working = 0, n = 0, recent = false }) {
  return working <= 0 && !recent && n <= CIRCUIT_DORMANT_SESSIONS;
}

/**
 * @param {{ circuit: boolean, projectCount: number, zoomed: boolean, hovered: boolean,
 *   working?: number, n?: number, recent?: boolean }} of
 * @returns {{ compact: boolean, opacityScale: number }}
 */
export function circuitProjectPolicy({ circuit, projectCount, zoomed, hovered, working = 0, n = 0, recent = false }) {
  const wide = circuit && projectCount >= CIRCUIT_WIDE_PROJECTS;
  const compact = wide && !zoomed && !hovered && isSmallDormantProject({ working, n, recent });
  return { compact, opacityScale: compact ? CIRCUIT_DORMANT_PLATE_OPACITY : 1 };
}

/**
 * @param {number} h0 natural plate height in px
 * @param {number} least minimum plate height in px
 * @param {boolean} compact
 * @returns {number}
 */
export function circuitPlateScale(h0, least, compact) {
  if (h0 <= 0) return 1;
  if (compact) return h0 > CIRCUIT_DORMANT_PLATE_MAX_PX ? CIRCUIT_DORMANT_PLATE_MAX_PX / h0 : 1;
  return h0 < least ? least / h0 : 1;
}

/**
 * @param {{y: number, w: number}} foot in clip space
 * @param {{y: number, w: number}} roof
 * @param {number} limit in normalized device height
 * @returns {number} 1 when the roof is under the limit or the whole tower over it
 */
export function pinnedShare(foot, roof, limit) {
  if (roof.w > 0 && roof.y / roof.w <= limit) return 1;
  if (foot.w <= 0 || foot.y / foot.w >= limit) return 1;
  const t = (limit * foot.w - foot.y) / (roof.y - foot.y - limit * (roof.w - foot.w));
  return t >= 0 && t <= 1 ? t : 1;
}

/** @param {number} x @param {number} y @param {number} worldRadius @param {number} dist @param {number} tan @param {number} height */
export function humanGround(x, y, worldRadius, dist, tan, height) {
  const r = worldRadius * (height / 2) / (dist * tan);
  return { x: x - r, y: y - r, w: 2 * r, h: 2 * r };
}

/** @param {{x: number, y: number, z: number}} at in normalized device coordinates */
export const circuitOnImage = ({ x, y, z }) => Math.abs(x) <= 1 && Math.abs(y) <= 1 && z < 1;

export const CIRCUIT_MOBILE_PX = 600;

/**
 * @param {{isMe: boolean, invite: boolean, teammate: boolean, online: boolean, picked: boolean, near: boolean, shown: boolean, width: number}} of
 */
export function circuitHumanPolicy({ isMe, invite, teammate, online, picked, near, shown, width }) {
  const forced = isMe || picked;
  const hiddenMobile = teammate && !isMe && width < CIRCUIT_MOBILE_PX && !online && !picked;
  const named = isMe || !hiddenMobile;
  const datasetCircuit = isMe ? 'me' : invite ? 'invite' : teammate ? 'teammate' : 'human';
  const rank = isMe ? 3000 : circuitNameRank({ kind: online || invite ? 'human' : 'rest', picked, near, shown });
  return { forced, named, datasetCircuit, rank };
}

/** @param {number} ringRadius @param {number} dist @param {number} tan @param {number} height @param {number} minUp @param {number} pad */
export function threadClearancePx(ringRadius, dist, tan, height, minUp, pad) {
  return Math.max(minUp, ringRadius * (height / 2) / (Math.max(1, dist) * tan) + pad);
}

/**
 * @param {boolean} dim @param {'working'|'rest'|'hibernated'} state @param {string|undefined} motionSign
 * @param {{far: number, still: number}} weights
 * @returns {number}
 */
export function circuitSignOpacity(dim, state, motionSign, { far, still }) {
  if (dim) return far;
  if (state === 'hibernated' || motionSign === 'cold') return still;
  return 1;
}
