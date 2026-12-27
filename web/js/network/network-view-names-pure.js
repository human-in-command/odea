// @ts-check

export const NAME_RETURN_WAIT_MS = 700;
export const NAME_GAP_PX = 6;

/**
 * @typedef {{ x: number, y: number, w: number, h: number }} Box
 * @typedef {{ id: string, box: Box }} NameItem
 */

/**
 * @param {number | null | undefined} leftAtMs when the name left, in milliseconds, or never
 * @param {number} nowMs
 * @returns {boolean}
 */
export function nameMayReturn(leftAtMs, nowMs) {
  return leftAtMs == null || nowMs - leftAtMs >= NAME_RETURN_WAIT_MS;
}

/**
 * @param {Box} a
 * @param {Box} b
 * @param {number} [gap]
 * @returns {boolean}
 */
export function boxesOverlap(a, b, gap = 0) {
  return a.x < b.x + b.w + gap && b.x < a.x + a.w + gap && a.y < b.y + b.h + gap && b.y < a.y + a.h + gap;
}

/**
 * @param {NameItem[]} names already sorted: the first is placed first
 * @param {Record<string, number>} leftAt the instant each name left, in milliseconds
 * @param {number} nowMs
 * @param {number} [gap]
 * @returns {string[]} the ids placed, in order
 */
export function placeNames(names, leftAt, nowMs, gap = NAME_GAP_PX) {
  /** @type {Box[]} */
  const placed = [];
  /** @type {string[]} */
  const ids = [];
  for (const name of names) {
    if (!nameMayReturn(leftAt[name.id], nowMs)) continue;
    if (placed.some((b) => boxesOverlap(b, name.box, gap))) continue;
    placed.push(name.box);
    ids.push(name.id);
  }
  return ids;
}

/**
 * @param {{ name?: string } | null | undefined} x
 * @returns {string}
 */
export function humLabel(x) {
  return x && x.name ? x.name.charAt(0).toUpperCase() + x.name.slice(1) : '';
}

/**
 * @param {{ peerName?: string | null, label?: string | null } | null | undefined} node
 * @param {Array<{ name?: string, display_name?: string, invite?: boolean, teammate?: boolean }> | null | undefined} [humans]
 * @returns {string}
 */
export function humanNodeLabel(node, humans) {
  if (!node) return '';
  const me = (humans || []).find((x) => !x.invite && !x.teammate);
  return humLabel(me) || me?.display_name || humLabel(node.peerName ? { name: node.peerName } : null) || node.label || '';
}
