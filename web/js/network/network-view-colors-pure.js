// @ts-check
import { freeColor, nearGold, rankedShade, sceneTint, LIGHT_SCENE_BACKGROUNDS } from '../core/tints-pure.js';

/** @typedef {[number, number, number]} RGB */

/**
 * @param {string} hex
 * @returns {RGB | null}
 */
function parseHex(hex) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return null;
  const n = parseInt(m[1], 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

/**
 * @param {RGB} c
 * @returns {string}
 */
function toHex(c) {
  return '#' + c.map((v) => Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16).padStart(2, '0')).join('');
}

/**
 * @param {RGB} c
 * @returns {number}
 */
function luminance(c) {
  return 0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2];
}

/**
 * @param {string} hex
 * @param {boolean} divide
 * @param {number} maxLuminance
 * @returns {string | null}
 */
function lighten(hex, divide, maxLuminance) {
  const c = parseHex(hex);
  if (!c) return null;
  const top = divide ? Math.max(...c) : 1;
  if (top === 0) return toHex([0, 0, 0]);
  /** @param {number} x */
  const power = (x) => (x / top) ** 1.7;
  const v = /** @type {RGB} */ ([power(c[0]), power(c[1]), power(c[2])]);
  const factor = Math.min(1, maxLuminance / luminance(v));
  const out = /** @type {RGB} */ ([v[0] * factor, v[1] * factor, v[2] * factor]);
  return toHex(out);
}

/**
 * @param {string} hex a project color, `#rrggbb`
 * @returns {string | null} its light version, luminance at most 0.36
 */
export function lightProjectColor(hex) {
  return lighten(hex, true, 0.36);
}

/** @param {{color_hex?: string|null, color_slot?: number|null}} session @param {string[]} slots dark theme @returns {string | null} */
export function darkSessionColor({ color_hex: hex, color_slot: slot }, slots) {
  const own = freeColor(hex);
  return own && !nearGold(own) ? sceneTint(own, false) : slot == null ? null : slots[slot % slots.length];
}

/** @param {{color_hex?: string|null, color_slot?: number|null}} session @param {string[]} slots light theme column @returns {string | null} the color of the project, without any shade */
export function lightProjectOf(session, slots) {
  const own = freeColor(session.color_hex);
  if (own && !nearGold(own)) {
    const dark = sceneTint(own, false);
    return dark ? lightProjectColor(dark) : null;
  }
  return session.color_slot == null ? null : slots[session.color_slot % slots.length];
}

/** @param {{color_hex?: string|null, color_slot?: number|null, shade?: number|null}} session @param {string[]} slots light theme column @returns {string | null} */
export function lightSessionColor(session, slots) {
  return rankedShade(lightProjectOf(session, slots), session.shade, LIGHT_SCENE_BACKGROUNDS);
}
