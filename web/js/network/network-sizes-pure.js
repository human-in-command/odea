// @ts-check
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.js';

// Keep sphere and outer ring (1.568 * r) inside FOOT.in (#2698).
export const HUMAN_BASE_RADIUS = 5;
export const HUMAN_GUEST_BASE_RADIUS = 10;
export const HUMAN_MAX_RADIUS = Math.floor(CIRCUIT_HUMAN * 0.58);

/** @param {number} share
 * @param {boolean} [invite]
 * @returns {number} */
export function humanRadius(share, invite = false) {
  const clamped = Math.max(0, Math.min(1, Number.isFinite(share) ? share : 0));
  const floor = invite ? HUMAN_GUEST_BASE_RADIUS : HUMAN_BASE_RADIUS;
  return floor + (HUMAN_MAX_RADIUS - floor) * clamped;
}
