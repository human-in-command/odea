import { api } from '../core/core.js';
import { buildProjectMentioner, mentionEntries } from './project-mentions-pure.js';

/**
 * @typedef {{color_key: string, display_name: string, color_slot: number, color_hex: string | null}} CatalogProject
 * @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/projects/colors'>} CatalogReply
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
/** @type {CatalogProject[]} */
let projects = [];
let mentioner = buildProjectMentioner([]);
let listening = false;

/** @param {ProjectPalette} registered */
export function setProjectPalette(registered) {
  palette = registered;
}

/** @returns {ProjectPalette} */
export function projectPalette() {
  return palette;
}

/** @param {CatalogProject[]} items */
export function setProjectCatalog(items) {
  projects = items.filter((p) => p && p.color_key);
  mentioner = buildProjectMentioner(mentionEntries(projects));
}

export async function loadProjectCatalog() {
  try {
    const reply = /** @type {CatalogReply} */ (await api('GET', '/api/v3/ui/projects/colors'));
    setProjectCatalog(/** @type {CatalogProject[]} */ (reply.items || []));
  } catch (e) {}
  refreshProjectMentions();
  repaintProjectColors();
}

const MENTION_HOST = '.msg-body, .msg-summary';
const MENTION_SKIP = new Set(['A', 'CODE', 'PRE', 'TEXTAREA', 'SCRIPT', 'STYLE']);

/**
 * @param {Node} node
 * @param {Text[]} out
 * @returns {Text[]}
 */
function plainTextNodes(node, out) {
  for (const child of node.childNodes) {
    if (child.nodeType === 3) {
      out.push(/** @type {Text} */ (child));
    } else if (child.nodeType === 1 && !MENTION_SKIP.has(child.nodeName)
      && !(/** @type {Element} */ (child)).classList?.contains('proj-mention')) {
      plainTextNodes(child, out);
    }
  }
  return out;
}

/**
 * @param {{text: string, key: string | null}} piece
 * @returns {Node}
 */
function mentionNode(piece) {
  if (piece.key === null) return document.createTextNode(piece.text);
  const span = document.createElement('span');
  span.className = 'proj-mention';
  span.setAttribute(COLOR_KEY_ATTR, piece.key);
  paintProjectColor(span, projectColorOf(piece.key));
  span.textContent = piece.text;
  return span;
}

/**
 * @param {ParentNode} [root]
 */
export function refreshProjectMentions(root = globalThis.document) {
  if (!root || typeof root.querySelectorAll !== 'function') return;
  for (const host of root.querySelectorAll(MENTION_HOST)) {
    for (const node of plainTextNodes(host, [])) {
      const pieces = projectMentionPieces(node.data);
      if (!pieces.some((piece) => piece.key !== null)) continue;
      for (const piece of pieces) node.parentNode?.insertBefore(mentionNode(piece), node);
      node.parentNode?.removeChild(node);
    }
  }
}

export function repaintProjectColors() {
  if (typeof document === 'undefined') return;
  for (const el of document.querySelectorAll(`[${COLOR_KEY_ATTR}]`)) {
    const key = el.getAttribute(COLOR_KEY_ATTR);
    if (key && projects.some((p) => p.color_key === key)) paintProjectColor(el, projectColorOf(key));
  }
}

let refreshingOnFocus = false;

export function listenProjectCatalogRefresh() {
  if (refreshingOnFocus) return;
  refreshingOnFocus = true;
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) void loadProjectCatalog();
  });
}

/**
 * @param {string} text
 * @returns {Array<{text: string, key: string | null}>}
 */
export function projectMentionPieces(text) {
  return mentioner(text);
}

/**
 * @param {string} key
 * @returns {string}
 */
export function projectColorOf(key) {
  const p = projects.find((item) => item.color_key === key);
  return palette.colorOf(p ? p.color_slot : null, p ? p.color_hex : null);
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
  const known = projects.find((p) => p.color_key === key);
  const nextSlot = slot ?? known?.color_slot ?? null;
  projects = projects.map((p) => (p.color_key === key
    ? { ...p, color_slot: nextSlot ?? p.color_slot, color_hex: hex }
    : p));
  const color = palette.colorOf(nextSlot, hex);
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
