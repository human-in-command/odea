// @ts-check

/**
 * @typedef {{
 *   colorOf: (slot: number | null | undefined, hex: string | null | undefined) => string,
 *   slotCount: number,
 *   slotColor: (slot: number) => string,
 * }} ProjectPalette
 */

export const COLOR_KEY_ATTR = 'data-proj-color-key';
export const COLOR_EVENT = 'odea:project-color';

/** @type {ProjectPalette} */
let palette = { colorOf: () => '', slotCount: 0, slotColor: () => '' };
let listening = false;

/** @param {ProjectPalette} registered */
export function setProjectPalette(registered) {
  palette = registered;
}

/** @returns {ProjectPalette} */
export function projectPalette() {
  return palette;
}

/**
 * @param {unknown} el
 * @param {string} color
 */
export function paintProjectColor(el, color) {
  const node = /** @type {{style?: {setProperty?: (name: string, value: string) => void}}} */ (el);
  if (node && node.style && typeof node.style.setProperty === 'function') {
    node.style.setProperty('--proj-color', color);
  }
}

/**
 * @param {string} key
 * @param {number | null} slot
 * @param {string | null} hex
 */
export function applyProjectColor(key, slot, hex) {
  const color = palette.colorOf(slot, hex);
  for (const el of document.querySelectorAll(`[${COLOR_KEY_ATTR}]`)) {
    if (el.getAttribute(COLOR_KEY_ATTR) === key) paintProjectColor(el, color);
  }
}

export function listenProjectColor() {
  if (listening) return;
  listening = true;
  window.addEventListener(COLOR_EVENT, (ev) => {
    const d = /** @type {CustomEvent<{repo: string, slot: number | null, color: string | null}>} */ (ev).detail;
    if (d && typeof d.repo === 'string') applyProjectColor(d.repo, d.slot, d.color);
  });
}
