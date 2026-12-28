// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import {
  SET, LABELS, QUICK_SET, CATEGORIES_EMOJIS, ALL_LABELS, LABEL_KEYS, CATEGORY_KEYS,
} from './reactions-catalog-pure.js';

export { SET, LABELS, QUICK_SET, CATEGORIES_EMOJIS, ALL_LABELS };

/**
 * @typedef {object} ReactionPill
 * @property {string} emoji
 * @property {string} [libelle]
 * @property {string} [label]
 * @property {number} count
 * @property {boolean} mine
 * @property {Array<{name: string, me?: boolean}> | null} [who]
 *
 * @typedef {object} ReactableMessage
 * @property {boolean} [_local]
 * @property {(string|number|null)} [thread_id]
 * @property {unknown} [author]
 * @property {string} [kind]
 * @property {boolean} [deleted]
 * @property {boolean} [hidden]
 *
 * @typedef {object} FilteredEmojiCategory
 * @property {string} id
 * @property {string} titre
 * @property {Array<[string, string, string]>} items
 *
 * @typedef {object} PaletteRect
 * @property {number} top
 * @property {number} bottom
 * @property {number} left
 * @property {number} right
 *
 * @typedef {object} PaletteSize
 * @property {number} width
 * @property {number} height
 */

/**
 * @param {string} emoji
 * @param {string | null | undefined} fallbackFold
 * @returns {string}
 */
export function emojiLabel(emoji, fallbackFold) {
  if (fallbackFold && LABEL_KEYS[fallbackFold]) return tp(LABEL_KEYS[fallbackFold]);
  const fr = ALL_LABELS[emoji];
  if (fr && LABEL_KEYS[fr]) return tp(LABEL_KEYS[fr]);
  return fallbackFold || fr || emoji;
}

/**
 * @param {unknown} s
 * @returns {boolean}
 */
function isSingleEmojiClient(s) {
  if (typeof s !== 'string') return false;
  const t = s.trim();
  if (!t || t.length > 16) return false;
  if (typeof Intl !== 'undefined' && Intl.Segmenter) {
    const segs = [...new Intl.Segmenter('fr', { granularity: 'grapheme' }).segment(t)];
    if (segs.length !== 1) return false;
  }
  return /\p{Extended_Pictographic}/u.test(t);
}

/** @param {string | null | undefined} s
 * @returns {string}
 */
function normalizeEmojiSearch(s) {
  return String(s || '')
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .trim();
}

// Offer any pasted single Unicode emoji directly even if outside the catalog.
/**
 * @param {string | null | undefined} query
 * @returns {FilteredEmojiCategory[]}
 */
export function filterEmojis(query) {
  const raw = String(query || '').trim();
  /**
   * @param {{ id: string, titre: string }} cat
   * @param {Array<[string, string, string]>} items
   * @returns {FilteredEmojiCategory}
   */
  const translateCategory = (cat, items) => ({
    id: cat.id,
    titre: CATEGORY_KEYS[cat.id] ? tp(CATEGORY_KEYS[cat.id]) : cat.titre,
    items: items.map(([e, lib, keys]) => /** @type {[string, string, string]} */ ([e, emojiLabel(e, lib), keys])),
  });
  if (!raw) return CATEGORIES_EMOJIS.map((c) => translateCategory(c, c.items));
  const q = normalizeEmojiSearch(raw);
  const words = q.split(/\s+/).filter(Boolean);
  /** @type {FilteredEmojiCategory[]} */
  const out = [];
  for (const cat of CATEGORIES_EMOJIS) {
    const items = cat.items.filter(([e, lib, keys]) => {
      const tr = emojiLabel(e, lib);
      const hay = normalizeEmojiSearch(`${e} ${lib} ${tr} ${keys || ''}`);
      return words.every((m) => hay.includes(m));
    });
    if (items.length) out.push(translateCategory(cat, items));
  }
  const already = out.some((c) => c.items.some(([e]) => e === raw));
  if (!already && isSingleEmojiClient(raw)) {
    out.unshift({
      id: 'direct',
      titre: tp('rx.cat_direct'),
      items: [/** @type {[string, string, string]} */ ([raw, emojiLabel(raw, raw), ''])],
    });
  }
  return out;
}

/**
 * @param {string} text
 * @param {number} start
 * @param {number} end
 * @param {string} addition
 * @returns {{valeur: string; curseur: number}}
 */
export function insertAtCursor(text, start, end, addition) {
  const s = String(text || '');
  const a = String(addition || '');
  const d = Number.isFinite(start) ? Math.max(0, Math.min(s.length, start)) : s.length;
  const f = Number.isFinite(end) ? Math.max(d, Math.min(s.length, end)) : d;
  const value = s.slice(0, d) + a + s.slice(f);
  return { valeur: value, curseur: d + a.length };
}

/**
 * @param {ReactionPill | null | undefined} p
 * @returns {string}
 */
export function whoText(p) {
  const names = ((p && p.who) || []).map((w, i) => (w.me ? tp(i ? 'rx.you_low' : 'rx.you_cap') : w.name));
  if (names.length < 2) return names[0] || '';
  return `${names.slice(0, -1).join(', ')} ${tp('rx.and')} ${names[names.length - 1]}`;
}

/**
 * @param {ReactionPill} p
 * @returns {{ qui: string, libelle: string, aide: string }}
 */
export function bubble(p) {
  return { qui: whoText(p), libelle: emojiLabel(p.emoji, p.label),
    aide: tp(p.mine ? 'rx.click_remove' : 'rx.click_add') };
}

/**
 * @param {ReactionPill} p
 * @returns {string}
 */
export function tagLabel(p) {
  const b = bubble(p);
  return `${b.libelle}, ${p.count} : ${b.qui}. ${b.aide}`;
}

/**
 * @param {ReactionPill[] | null | undefined} pills
 * @param {string} emoji
 * @returns {'retirer' | 'poser'}
 */
export function action(pills, emoji) {
  const p = (pills || []).find((x) => x.emoji === emoji);
  return p && p.mine ? 'retirer' : 'poser';
}

/**
 * @param {ReactionPill[] | null | undefined} pills
 * @returns {string[]}
 */
export function setOnes(pills) {
  return (pills || []).filter((p) => p.mine).map((p) => p.emoji);
}

/**
 * @param {ReactableMessage | null | undefined} m
 * @returns {boolean}
 */
export function canReact(m) {
  return !!(m && !m._local && m.thread_id != null && m.author && m.kind !== 'system'
    && !m.deleted && !m.hidden);
}

/**
 * @param {string | number} tid
 * @param {string | number} mid
 * @param {string} emoji
 * @returns {string}
 */
export function reactionPath(tid, mid, emoji) {
  return `/api/v3/ui/threads/${tid}/messages/${mid}/reactions/${encodeURIComponent(emoji)}`;
}

/**
 * @param {ReactionPill[] | null | undefined} pills
 * @returns {string}
 */
export function fingerprint(pills) {
  return (pills || []).map((p) => `${p.emoji}${p.count}${p.mine ? '*' : ''}:${
    (p.who || []).map((w) => w.name).join(',')}`).join('|');
}

/**
 * @param {Map<number, string>} displayed
 * @param {Record<number, ReactionPill[] | undefined> | null | undefined} card
 * @returns {number[]}
 */
export function toRedraw(displayed, card) {
  const out = [];
  for (const [id, sig] of displayed) {
    if (fingerprint((card || {})[id]) !== sig) out.push(id);
  }
  return out.sort((a, b) => a - b);
}

/**
 * @returns {{ generation: () => number, confirm: (mid: number) => void, confirmedAfter: (mid: number, since: number) => boolean }}
 */
export function createReactionWrites() {
  let last = 0;
  /** @type {Map<number, number>} */
  const confirmedAt = new Map();
  return {
    generation: () => last,
    confirm(mid) {
      last += 1;
      confirmedAt.set(mid, last);
    },
    confirmedAfter(mid, since) {
      const at = confirmedAt.get(mid);
      return at !== undefined && at > since;
    },
  };
}

/**
 * @param {Map<number, string>} displayed
 * @param {Record<number, ReactionPill[] | undefined> | null | undefined} card
 * @param {ReturnType<typeof createReactionWrites>} writes
 * @param {number} since
 * @returns {number[]}
 */
export function pollRedrawIds(displayed, card, writes, since) {
  return toRedraw(displayed, card).filter((id) => !writes.confirmedAfter(id, since));
}

/**
 * @param {PaletteRect} anchorRect
 * @param {PaletteSize} paletteSize
 * @param {PaletteSize} viewport
 * @param {{gap?: number; padding?: number; align?: string}} [opts]
 * @returns {{top: number; left: number; placement: string}}
 */
export function computePalettePosition(
  anchorRect,
  paletteSize,
  viewport,
  { gap = 6, padding = 8, align = 'right' } = {},
) {
  const width = Math.max(0, Number(paletteSize && paletteSize.width) || 0);
  const height = Math.max(0, Number(paletteSize && paletteSize.height) || 0);
  const vw = Math.max(0, Number(viewport && viewport.width) || 0);
  const vh = Math.max(0, Number(viewport && viewport.height) || 0);
  const aTop = Number(anchorRect && anchorRect.top) || 0;
  const aBottom = Number(anchorRect && anchorRect.bottom) || 0;
  const aLeft = Number(anchorRect && anchorRect.left) || 0;
  const aRight = Number(anchorRect && anchorRect.right) || 0;

  const preferredLeft = align === 'left' ? aLeft : aRight - width;
  const maxLeft = Math.max(padding, vw - width - padding);
  const left = Math.max(padding, Math.min(preferredLeft, maxLeft));

  const belowTop = aBottom + gap;
  const aboveTop = aTop - gap - height;
  const spaceBelow = vh - padding - belowTop;
  const spaceAbove = (aTop - gap) - padding;
  const maxTop = Math.max(padding, vh - height - padding);

  /** @type {number} */
  let top;
  /** @type {string} */
  let placement;
  if (belowTop + height <= vh - padding) {
    top = Math.max(padding, belowTop);
    placement = 'below';
  } else if (aboveTop >= padding || spaceAbove > spaceBelow) {
    top = Math.max(padding, Math.min(aboveTop, maxTop));
    placement = 'above';
  } else {
    top = Math.max(padding, Math.min(belowTop, maxTop));
    placement = 'below';
  }

  return { top, left, placement };
}
