// @ts-check

export const NAME_RETURN_WAIT_MS = 700;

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
 * @returns {boolean}
 */
export function boxesOverlap(a, b) {
  return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}

/**
 * @param {NameItem[]} names already sorted: the first is placed first
 * @param {Record<string, number>} leftAt the instant each name left, in milliseconds
 * @param {number} nowMs
 * @returns {string[]} the ids placed, in order
 */
export function placeNames(names, leftAt, nowMs) {
  /** @type {Box[]} */
  const placed = [];
  /** @type {string[]} */
  const ids = [];
  for (const name of names) {
    if (!nameMayReturn(leftAt[name.id], nowMs)) continue;
    if (placed.some((b) => boxesOverlap(b, name.box))) continue;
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
