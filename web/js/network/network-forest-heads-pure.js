// @ts-check

import { columnAt, lifeAt, STATE } from './network-forest-columns-pure.js';

const HALO_LIFT = 4;
const HALO_SIZE = 50 + 85 * Math.sqrt(1);
const HALO_ALPHA = 0.5;

/**
 * @typedef {import('./network-forest-columns-pure.js').Life} Life
 * @typedef {{ chain: Life[], place: { x: number, z: number } }} HeadColumn
 * @typedef {{ tool: string, x: number, y: number, z: number, work: boolean, rgb: [number, number, number], lit: number }} Head
 */

/**
 * @param {HeadColumn[]} columns
 * @param {number} atMs the instant looked at
 * @param {number} nowMs the present
 * @returns {Map<string, boolean>} the sessions at work at the instant, by code: the state the columns draw then
 */
export function workingAt(columns, atMs, nowMs) {
  /** @type {Map<string, boolean>} */
  const out = new Map();
  for (const column of columns) {
    const life = lifeAt(column.chain, atMs);
    if (life) out.set(life.code, columnAt(column.chain, atMs, nowMs).state === STATE.working);
  }
  return out;
}

/**
 * @param {Head[]} heads
 * @param {number} focus the share of a choice in force: 0 without one, 1 with it fully framed
 * @returns {number[]} eight values per head at work: a halo above it, its size, its colour and its alpha; a head not linked to the choice fades
 */
export function haloValues(heads, focus = 0) {
  return heads.filter((h) => h.work).flatMap((h) => [h.x, h.y + HALO_LIFT, h.z, HALO_SIZE, h.rgb[0], h.rgb[1], h.rgb[2],
    HALO_ALPHA * (h.lit > 0 ? 1 : 1 - 0.92 * focus)]);
}

/**
 * @param {HeadColumn[]} columns
 * @param {{ atMs: number, at: number, works: Map<string, boolean>, lit: Map<string, number>, rgbOf: (code: string) => [number, number, number] | null, toolOf: (agentType: string) => string }} input
 * @returns {Head[]} the heads of the columns with a session at the instant, at the height of the instant
 */
export function headsAt(columns, input) {
  /** @type {Head[]} */
  const out = [];
  for (const column of columns) {
    const life = lifeAt(column.chain, input.atMs);
    const rgb = life ? input.rgbOf(life.code) : null;
    if (!life || !rgb) continue;
    out.push({ tool: input.toolOf(life.sess.agent_type), x: column.place.x, y: input.at + 2, z: column.place.z,
      work: input.works.get(life.code) === true, rgb, lit: input.lit.get(column.chain[0].code) ?? 0 });
  }
  return out;
}
