import { tp } from '../i18n/i18n-pure.ts';
import {
  SET, LABELS, QUICK_SET, CATEGORIES_EMOJIS, ALL_LABELS, LABEL_KEYS, CATEGORY_KEYS,
} from './reactions-catalog-pure.ts';

export { SET, LABELS, QUICK_SET, CATEGORIES_EMOJIS, ALL_LABELS };

export type ReactionPill = {
  emoji: string;
  libelle?: string;
  label?: string;
  count: number;
  mine: boolean;
  who?: Array<{name: string, me?: boolean}> | null;
};
export type ReactableMessage = {
  _local?: boolean;
  thread_id?: (string|number|null);
  author?: unknown;
  kind?: string;
  deleted?: boolean;
  hidden?: boolean;
};
export type FilteredEmojiCategory = {
  id: string;
  titre: string;
  items: Array<[string, string, string]>;
};
export type PaletteRect = {
  top: number;
  bottom: number;
  left: number;
  right: number;
};
export type PaletteSize = {
  width: number;
  height: number;
};

export function emojiLabel(emoji: string, fallbackFold: string | null | undefined): string {
  if (fallbackFold && LABEL_KEYS[fallbackFold]) return tp(LABEL_KEYS[fallbackFold]);
  const fr = ALL_LABELS[emoji];
  if (fr && LABEL_KEYS[fr]) return tp(LABEL_KEYS[fr]);
  return fallbackFold || fr || emoji;
}

function isSingleEmojiClient(s: unknown): boolean {
  if (typeof s !== 'string') return false;
  const t = s.trim();
  if (!t || t.length > 16) return false;
  if (typeof Intl !== 'undefined' && Intl.Segmenter) {
    const segs = [...new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(t)];
    if (segs.length !== 1) return false;
  }
  return /\p{Extended_Pictographic}/u.test(t);
}

function normalizeEmojiSearch(s: string | null | undefined): string {
  return String(s || '')
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .trim();
}

// Offer any pasted single Unicode emoji directly even if outside the catalog.
export function filterEmojis(query: string | null | undefined): FilteredEmojiCategory[] {
  const raw = String(query || '').trim();
  const translateCategory = (cat: { id: string, titre: string }, items: Array<[string, string, string]>): FilteredEmojiCategory => ({
    id: cat.id,
    titre: CATEGORY_KEYS[cat.id] ? tp(CATEGORY_KEYS[cat.id]) : cat.titre,
    items: items.map(([e, lib, keys]) => ([e, emojiLabel(e, lib), keys] as [string, string, string])),
  });
  if (!raw) return CATEGORIES_EMOJIS.map((c) => translateCategory(c, c.items));
  const q = normalizeEmojiSearch(raw);
  const words = q.split(/\s+/).filter(Boolean);
  const out: FilteredEmojiCategory[] = [];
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
      items: [([raw, emojiLabel(raw, raw), ''] as [string, string, string])],
    });
  }
  return out;
}

export function insertAtCursor(text: string, start: number, end: number, addition: string): {valeur: string; curseur: number} {
  const s = String(text || '');
  const a = String(addition || '');
  const d = Number.isFinite(start) ? Math.max(0, Math.min(s.length, start)) : s.length;
  const f = Number.isFinite(end) ? Math.max(d, Math.min(s.length, end)) : d;
  const value = s.slice(0, d) + a + s.slice(f);
  return { valeur: value, curseur: d + a.length };
}

export function whoText(p: ReactionPill | null | undefined): string {
  const names = ((p && p.who) || []).map((w, i) => (w.me ? tp(i ? 'rx.you_low' : 'rx.you_cap') : w.name));
  if (names.length < 2) return names[0] || '';
  return `${names.slice(0, -1).join(', ')} ${tp('rx.and')} ${names[names.length - 1]}`;
}

export function bubble(p: ReactionPill): { qui: string, libelle: string, aide: string } {
  return { qui: whoText(p), libelle: emojiLabel(p.emoji, p.label),
    aide: tp(p.mine ? 'rx.click_remove' : 'rx.click_add') };
}

export function tagLabel(p: ReactionPill): string {
  const b = bubble(p);
  return `${b.libelle}, ${p.count} : ${b.qui}. ${b.aide}`;
}

export function action(pills: ReactionPill[] | null | undefined, emoji: string): 'retirer' | 'poser' {
  const p = (pills || []).find((x) => x.emoji === emoji);
  return p && p.mine ? 'retirer' : 'poser';
}

export function setOnes(pills: ReactionPill[] | null | undefined): string[] {
  return (pills || []).filter((p) => p.mine).map((p) => p.emoji);
}

export function canReact(m: ReactableMessage | null | undefined): boolean {
  return !!(m && !m._local && m.thread_id != null && m.author && m.kind !== 'system'
    && !m.deleted && !m.hidden);
}

export function reactionPath(tid: string | number, mid: string | number, emoji: string): string {
  return `/api/v3/ui/threads/${tid}/messages/${mid}/reactions/${encodeURIComponent(emoji)}`;
}

export function fingerprint(pills: ReactionPill[] | null | undefined): string {
  return (pills || []).map((p) => `${p.emoji}${p.count}${p.mine ? '*' : ''}:${
    (p.who || []).map((w) => w.name).join(',')}`).join('|');
}

export function toRedraw(displayed: Map<number, string>, card: Record<number, ReactionPill[] | undefined> | null | undefined): number[] {
  const out = [];
  for (const [id, sig] of displayed) {
    if (fingerprint((card || {})[id]) !== sig) out.push(id);
  }
  return out.sort((a, b) => a - b);
}

export function createReactionWrites(): { generation: () => number, confirm: (mid: number) => void, confirmedAfter: (mid: number, since: number) => boolean } {
  let last = 0;
  const confirmedAt: Map<number, number> = new Map();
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

export function pollRedrawIds(displayed: Map<number, string>, card: Record<number, ReactionPill[] | undefined> | null | undefined, writes: ReturnType<typeof createReactionWrites>, since: number): number[] {
  return toRedraw(displayed, card).filter((id) => !writes.confirmedAfter(id, since));
}

export function computePalettePosition(
  anchorRect: PaletteRect,
  paletteSize: PaletteSize,
  viewport: PaletteSize,
  { gap = 6, padding = 8, align = 'right' }: {gap?: number; padding?: number; align?: string} = {},
): {top: number; left: number; placement: string} {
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

  let top: number;
  let placement: string;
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
