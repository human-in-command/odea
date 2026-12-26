// @ts-check
// Coordinates relative to view center except isInImage (top-left); ImageState is { z, x, y } from view center.

import { tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {{
 *   id: number | string, type?: string, created_at?: string, name?: string, titre?: string, auteur?: unknown,
 *   bloc?: string | null, panelId?: number | null, block?: { caption?: unknown } | null,
 *   message_id?: number | null, render?: () => unknown,
 *   rank?: number | null, total?: number, [key: string]: unknown
 * }} ViewerImage
 */

/**
 * @typedef {{ w: number, h: number, max: number }} ImageSize
 */

/**
 * @typedef {{ z: number, x: number, y: number }} ImageState
 */

/**
 * @typedef {{ cle?: string, key?: string }} ViewerChoice
 */

export const ZOOM_MAX = 6;
export const ZOOM_DOUBLE = 2.5;
// Relative to fitted (1.0): lets small enlarged images zoom back down to real size or 0.25x.
export const ZOOM_MIN = 0.25;
const ENLARGED_MAX = 2;
const IMAGE = /^image\/(png|jpeg|gif|webp)$/;

/**
 * @param {ViewerImage} a
 * @param {ViewerImage} b
 * @returns {number}
 */
function order(a, b) {
  return (Date.parse(a.created_at || '') || 0) - (Date.parse(b.created_at || '') || 0) || Number(a.id) - Number(b.id);
}

/**
 * @param {Array<Partial<ViewerImage>> | null | undefined} olderOnes
 * @param {Array<Partial<ViewerImage>> | null | undefined} newEntries
 * @returns {ViewerImage[]}
 */
export function mergeImages(olderOnes, newEntries) {
  /** @type {Map<number | string, ViewerImage>} */
  const par = new Map();
  for (const p of [...(olderOnes || []), ...(newEntries || [])]) {
    if (!p || !IMAGE.test(p.type || '')) continue;
    const id = /** @type {number | string} */ (p.id);
    const seen = par.get(id) || /** @type {ViewerImage} */ ({ id });
    /** @type {ViewerImage} */
    const x = { ...seen };
    for (const [k, v] of Object.entries(p)) if (v !== undefined && v !== null) x[k] = v;
    par.set(id, x);
  }
  return [...par.values()].sort(order);
}

/**
 * @param {ViewerImage[] | null | undefined} list
 * @param {number | string} id
 * @returns {number}
 */
export function indexById(list, id) {
  return (list || []).findIndex((p) => p.id === id);
}

/**
 * @param {number} i
 * @param {number} n
 * @param {number} direction
 * @returns {number | null}
 */
export function neighbor(i, n, direction) {
  const j = i + direction;
  return i >= 0 && j >= 0 && j < n ? j : null;
}

/**
 * @param {{ type?: string | null } | null | undefined} p
 * @returns {boolean}
 */
export function isVideo(p) {
  return /^video\//.test((p && p.type) || '');
}

/** @param {{ closest?: (selector: string) => unknown } | null | undefined} target */
const onVideo = (target) => !!(target && target.closest && target.closest('video, audio'));

/**
 * @param {{ closest?: (selector: string) => unknown } | null | undefined} target
 * @returns {boolean}
 */
export function pressIsForTheControl(target) {
  return !!(target && target.closest && target.closest('button, video, .video-doc'));
}

/**
 * @param {{ closest?: (selector: string) => unknown } | null | undefined} target
 * @param {string} key
 * @returns {boolean}
 */
export function videoKeepsKey(target, key) {
  return (key === 'ArrowLeft' || key === 'ArrowRight') && onVideo(target);
}

/**
 * @param {number} i
 * @param {number} n
 * @returns {string}
 */
export function counter(i, n) {
  return i >= 0 && n > 1 ? `${i + 1} / ${n}` : '';
}

/**
 * @param {number} i
 * @param {number} n
 * @param {ViewerImage | null | undefined} following
 * @returns {string}
 */
export function deckCounter(i, n, following) {
  if (!(i >= 0) || !(n > 1)) return '';
  const t = tp('visio.deck_counter', { i: i + 1, n });
  const s = following ? imageTitle(following).trim() : '';
  return s ? tp('visio.deck_next', { t, s }) : t;
}

/**
 * @param {{ name?: string } | null | undefined} p
 * @param {string | null | undefined} author
 * @param {string | null | undefined} whenAt
 * @returns {string}
 */
export function caption(p, author, whenAt) {
  return [p && p.name, author, whenAt].filter(Boolean).join(' · ');
}

/**
 * @param {{ titre?: string, name?: string } | null | undefined} p
 * @returns {string}
 */
export function imageTitle(p) {
  return (p && (p.titre || p.name)) || '';
}

/**
 * @param {{ message_id?: number | null } | null | undefined} p
 * @returns {boolean}
 */
export function answerPossible(p) {
  return !!(p && p.message_id);
}

/**
 * At least 2x real size so large boards on phone screens remain readable.
 * @param {{ w: number } | null | undefined} size
 * @param {number} nw
 * @returns {number}
 */
export function zoomMax(size, nw) {
  if (!size || !(size.w > 0) || !(nw > 0)) return ZOOM_MAX;
  return Math.max(ZOOM_MAX, (2 * nw) / size.w);
}

/**
 * @param {number} z
 * @param {number} [max]
 * @returns {number}
 */
export function clamp(z, max = ZOOM_MAX) {
  if (!(z >= ZOOM_MIN)) return ZOOM_MIN;
  return z > max ? max : z;
}

/**
 * @param {number} z
 * @param {number} [max]
 * @returns {number}
 */
export function toggleZoom(z, max = ZOOM_MAX) {
  return Math.abs(z - 1) <= 0.05 ? Math.min(ZOOM_DOUBLE, max) : 1;
}

/**
 * @param {number} z
 * @param {number} deltaY
 * @param {number} mode
 * @param {number} [max]
 * @returns {number}
 */
export function wheelZoom(z, deltaY, mode, max = ZOOM_MAX) {
  const k = mode === 1 ? 0.05 : mode === 2 ? 0.5 : 0.0015;
  return clamp(z * Math.exp(-deltaY * k), max);
}

/**
 * @param {number} nw
 * @param {number} nh
 * @param {number} vw
 * @param {number} vh
 * @returns {ImageSize}
 */
export function fittedSize(nw, nh, vw, vh) {
  if (!(nw > 0) || !(nh > 0)) return { w: vw, h: vh, max: ZOOM_MAX };
  const k = Math.min(vw / nw, vh / nh, ENLARGED_MAX);
  const t = { w: nw * k, h: nh * k };
  return { ...t, max: zoomMax(t, nw) };
}

/**
 * @param {number} v
 * @param {number} max
 * @returns {number}
 */
function bound(v, max) {
  return v > max ? max : v < -max ? -max : v;
}

/**
 * @param {ImageState} e
 * @param {ImageSize} size
 * @param {{ w: number, h: number }} view
 * @returns {ImageState}
 */
export function limitTo(e, size, view) {
  const z = clamp(e.z, size.max);
  const mx = Math.max(0, (size.w * z - view.w) / 2);
  const my = Math.max(0, (size.h * z - view.h) / 2);
  return { z, x: bound(e.x, mx) + 0, y: bound(e.y, my) + 0 };
}

/**
 * @param {ImageState} e
 * @param {number} z1
 * @param {{ x: number, y: number }} focusPoint
 * @param {ImageSize} size
 * @param {{ w: number, h: number }} view
 * @returns {ImageState}
 */
export function zoomAround(e, z1, focusPoint, size, view) {
  const z = clamp(z1, size.max);
  const r = z / e.z;
  return limitTo({ z, x: focusPoint.x - (focusPoint.x - e.x) * r, y: focusPoint.y - (focusPoint.y - e.y) * r },
    size, view);
}

/**
 * @param {{ x: number, y: number }} a
 * @param {{ x: number, y: number }} b
 * @returns {number}
 */
export function distance(a, b) { return Math.hypot(a.x - b.x, a.y - b.y); }
/**
 * @param {{ x: number, y: number }} a
 * @param {{ x: number, y: number }} b
 * @returns {{ x: number, y: number }}
 */
export function middle(a, b) { return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; }

/**
 * @param {ImageState & { d: number, m: { x: number, y: number } }} dep
 * @param {number} d1
 * @param {{ x: number, y: number }} m1
 * @param {ImageSize} size
 * @param {{ w: number, h: number }} view
 * @returns {ImageState}
 */
export function pinch(dep, d1, m1, size, view) {
  const z = clamp(dep.z * (dep.d > 0 ? d1 / dep.d : 1), size.max);
  const r = z / dep.z;
  return limitTo({ z, x: m1.x - (dep.m.x - dep.x) * r, y: m1.y - (dep.m.y - dep.y) * r },
    size, view);
}

/**
 * @param {{ t: number, x: number, y: number } | null | undefined} before
 * @param {{ t: number, x: number, y: number }} after
 * @param {number} [ms]
 * @param {number} [px]
 * @returns {boolean}
 */
export function doubleTap(before, after, ms = 350, px = 30) {
  return !!before && after.t - before.t <= ms && Math.hypot(after.x - before.x, after.y - before.y) <= px;
}

/**
 * @param {number} dx
 * @param {number} dy
 * @param {{ w: number, h: number }} view
 * @returns {string}
 */
export function decision(dx, dy, view) {
  const sx = Math.max(60, view.w * 0.18);
  const sy = Math.max(80, view.h * 0.12);
  if (dy > sy && dy > Math.abs(dx) * 1.2) return 'fermer';
  if (Math.abs(dx) > sx && Math.abs(dx) > Math.abs(dy) * 1.2) return dx < 0 ? 'suivant' : 'precedent';
  return 'rien';
}

/**
 * @param {{ x: number, y: number }} p
 * @param {ImageState} e
 * @param {{ w: number, h: number }} size
 * @param {{ w: number, h: number }} view
 * @returns {boolean}
 */
export function isInImage(p, e, size, view) {
  const halfWidth = (size.w * e.z) / 2;
  const halfH = (size.h * e.z) / 2;
  const cx = view.w / 2 + e.x;
  const cy = view.h / 2 + e.y;
  return Math.abs(p.x - cx) <= halfWidth && Math.abs(p.y - cy) <= halfH;
}

/**
 * Leave margin around fitted image so Odea screenshots stay distinct from the app, plus arrow room on desktop.
 * @param {boolean} mouse
 * @returns {{ x: number, y: number }}
 */
export function margins(mouse) {
  return mouse ? { x: 76, y: 20 } : { x: 12, y: 12 };
}

/**
 * @param {number} nw
 * @param {number} nh
 * @param {number} vw
 * @param {number} vh
 * @param {{ x: number, y: number }} m
 * @returns {ImageSize}
 */
export function sizeWithMargins(nw, nh, vw, vh, m) {
  return fittedSize(nw, nh, Math.max(1, vw - 2 * m.x), Math.max(1, vh - 2 * m.y));
}

/**
 * @typedef {{
 *   id?: number | string, type?: string, archived?: boolean, panel?: number | string | null,
 *   heading?: unknown, description?: unknown, version?: number, author?: string | null,
 *   modified_at?: string, created_at?: string
 * }} DeckBlock
 */

/**
 * @typedef {{ block?: number | string, body?: unknown, author?: string | null, created_at?: string, id?: number }} DeckRemark
 */

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {DeckRemark[] | null | undefined} remarks
 * @param {number | string} blockId
 * @returns {{ section: { titre: string, texte: string } | null, remarks: DeckRemark[] }}
 */
export function blockContext(blocks, remarks, blockId) {
  /** @type {DeckBlock | null} */
  let section = null;
  /** @type {number | string | null} */
  let panelId = null;
  for (const b of blocks || []) {
    if (!b) continue;
    if (b.type === 'section' && !b.archived) section = b;
    if (b.id === blockId) {
      panelId = b.panel != null ? b.panel : null;
      break;
    }
  }
  const s = section ? {
    titre: (typeof section.heading === 'string' ? section.heading : '').trim(),
    texte: (typeof section.description === 'string' ? section.description : '').trim(),
  } : null;
  const rs = (remarks || []).filter((r) => r && (r.block === blockId || (panelId !== null && r.block === panelId)) && String(r.body || '').trim())
    .sort((a, b) => (Date.parse(a.created_at || '') || 0) - (Date.parse(b.created_at || '') || 0) || Number(a.id || 0) - Number(b.id || 0));
  return { section: s && (s.titre || s.texte) ? s : null, remarks: rs };
}

/** @type {Record<string, string>} */
const DEFAULT_VIEWER_LETTERS = { kept: 'G', to_redo: 'R', discarded: 'E' };

/**
 * @param {ViewerChoice[] | null | undefined} choices
 * @returns {boolean}
 */
export function isDefaultChoiceSet(choices) {
  if (!Array.isArray(choices) || choices.length !== 3) return false;
  const keys = new Set(choices.map((c) => c && (c.cle || c.key)));
  return keys.size === 3 && keys.has('kept') && keys.has('to_redo') && keys.has('discarded');
}

/**
 * @param {ViewerChoice | null | undefined} choice
 * @param {number} index
 * @param {ViewerChoice[] | null | undefined} allChoices
 * @returns {string}
 */
export function viewerChoiceShortcut(choice, index, allChoices) {
  const key = (choice && (choice.cle || choice.key)) || '';
  if (isDefaultChoiceSet(allChoices) && DEFAULT_VIEWER_LETTERS[key]) {
    return DEFAULT_VIEWER_LETTERS[key];
  }
  return String(index + 1);
}

/**
 * Letters map only to the default 3 choices; custom choices use digits 1-4.
 * @param {string | null | undefined} key
 * @param {ViewerChoice[] | null | undefined} choices
 * @returns {{ status: string | undefined } | null}
 */
export function viewerKeyStroke(key, choices) {
  if (!Array.isArray(choices) || !choices.length) return null;
  const k = key && key.length === 1 ? key.toLowerCase() : '';
  if (/^[1-4]$/.test(k)) {
    const c = choices[Number(k) - 1];
    return c ? { status: c.cle || c.key } : null;
  }
  if (isDefaultChoiceSet(choices)) {
    if (k === 'g') return { status: 'kept' };
    if (k === 'r') return { status: 'to_redo' };
    if (k === 'e') return { status: 'discarded' };
  }
  return null;
}
