
import { tn, tp } from '../i18n/i18n-pure.ts';
import { DEFAULT_CHOICE, filterId, filtersOf, keyStroke, statusClass, statusLabel } from './decks-choices-pure.ts';
import { HEADING, accounts, asksDecision, commentedByHuman, headerTitle, isContent, isHeader, isSection, isToReview, lines } from './decks-blocks-pure.ts';
import { isInPreparation } from './decks-progress-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;
export type FilterEntry = import('./decks-choices-pure.ts').FilterEntry;

export type DraftStorage = { getItem(key: string): string | null, setItem(key: string, value: string): void, removeItem(key: string): void } | null | undefined;

export type DeckSummary = { total: number, decided: number, counts: Record<string, number>, parts: { status: string, pct: number, cssClass: string }[] };

export type FilterBanner = { empty: boolean, text: string, action: string };

export type FocusTarget = { block: number | string, what: string };

export type TextPreview = { title: string | null, excerpt: string };

export function visitOnOpen(doc: unknown): boolean {
  return !!doc && !isInPreparation(doc as import('./decks-progress-pure.ts').ProgressDoc);
}

export function summary(blocks: DeckBlock[] | null | undefined, choice: readonly DeckChoice[] = DEFAULT_CHOICE): DeckSummary {
  const c = accounts(blocks, choice);
  const asking = (blocks || []).filter(asksDecision);
  const commented = asking.filter((b) => b.status === 'to_review' && commentedByHuman(b)).length;
  const pct = (n: number) => (asking.length ? Math.round((100 * n) / asking.length) : 0);
  // Commented-without-verdict blocks leave decided count for labels, but stay handled in doneForm.
  return {
    total: asking.length, decided: asking.length - c.to_review - commented, counts: { ...c, commente: commented },
    parts: [
      ...choice.map((x, i) => {
        const k = statusClass(x.key);
        return { status: x.key, pct: pct(c[filterId(x.key)]), cssClass: k === 'neutre' ? `st-neutre ch-${i + 1}` : `st-${k}` };
      }),
      { status: 'commente', pct: pct(commented), cssClass: 'st-commente' },
    ],
  };
}

export function rows(blocks: DeckBlock[] | null | undefined, columns: number = 1): DeckBlock[][] {
  const n = Number.isInteger(columns) && columns > 1 ? Math.min(columns, 3) : 1;
  if (n <= 1) return (blocks || []).map((b) => [b]);
  const out: DeckBlock[][] = [];
  let cur: DeckBlock[] = [];
  const push = () => { if (cur.length) { out.push(cur); cur = []; } };
  for (const b of blocks || []) {
    if (isSection(b)) { push(); out.push([b]); }
    else {
      cur.push(b);
      if (cur.length >= n) push();
    }
  }
  push();
  return out;
}

// Compute row grouping on all blocks so filtered-out panels still separate neighbors.
export function laidOutRows(blocks: DeckBlock[] | null | undefined, all: DeckBlock[] | null | undefined): DeckBlock[][] {
  const row: Map<number, number> = new Map();
  let n = 0;
  let open = false;
  for (const b of all || []) {
    if (b.archived || isContent(b)) continue;
    if (!b.beside || !open || isHeader(b)) n += 1;
    open = !isHeader(b);
    row.set(b.id, n);
  }
  const out: DeckBlock[][] = [];
  let last: number | undefined;
  for (const b of blocks || []) {
    const r = row.get(b.id);
    if (out.length && r !== undefined && r === last) out[out.length - 1].push(b);
    else out.push([b]);
    last = r;
  }
  return out;
}

export function maxDocumentVersion(blocks: (DeckBlock | null | undefined)[] | null | undefined): number {
  let max = 1;
  for (const b of blocks || []) {
    if (b && !b.archived && Number.isInteger(b.version) && (b.version as number) > max) max = (b.version as number);
  }
  return max;
}

export const BOARD_COLUMNS_KEY = 'odea.trv.cols';

export function keepBoardColumns(storage: DraftStorage, cols: number) {
  try {
    if (storage && (cols === 1 || cols === 2 || cols === 3)) storage.setItem(BOARD_COLUMNS_KEY, String(cols));
  } catch (e) {}
}

export function documentFeedbackPath(tid: string | number, docId: string | number): string {
  return `/api/v3/ui/threads/${tid}/decks/${docId}/feedback`;
}

export function stackBottom(blocks: DeckBlock[] | null | undefined, later: Set<number>, choice: readonly DeckChoice[] = DEFAULT_CHOICE, remaining: number = 0): { title: string, subtitle: string, later: DeckBlock[] } {
  const b = summary(blocks, choice);
  const remainder = b.counts.to_review;
  if (!b.total) return { title: tp('trv.deck_end'), subtitle: '', later: [] };
  const slice = tn('trv.blocks_decided_of', b.decided, { total: b.total });
  return {
    title: !remainder && !remaining && b.decided > 0 ? tp('trv.all_decided') : tp('trv.deck_end'),
    subtitle: remainder ? tp('trv.deck_end_sub_rest', { tranche: slice, reste: remainder }) : `${slice}.`,
    later: (blocks || []).filter((x) => isToReview(x) && later.has(x.id)),
  };
}

export const blockDraftKey = (id: string | number): string => `odea.remb.${id}`;

export const documentDraftKey = (id: string | number): string => `odea.remd.${id}`;

export function watchedDrafts<T extends { keep(id: number, v: unknown): void, has(id: number): boolean }>(store: T, onKeep: (id: number, changed: boolean, typed: boolean) => void): T & { type: (id: number, v: unknown) => void } {
  return {
    ...store,
    keep(id, v) { const had = store.has(id); store.keep(id, v); onKeep(id, had !== store.has(id), false); },
    type(id: number, v: unknown) { store.keep(id, v); onKeep(id, false, true); },
  };
}

export function drafts(storage: DraftStorage) {
  const memory: Map<number, string> = new Map();
  const docMemory: Map<number, string> = new Map();
  let persisted: boolean | undefined | null = null;
  const attempt = <T>(f: (s: NonNullable<DraftStorage>) => T, fallback: T | undefined = undefined): T | undefined => {
    if (!storage) return fallback;
    try { return f(storage); } catch (e) { return fallback; }
  };
  const read = (id: number) => {
    if (!memory.has(id)) memory.set(id, attempt((s) => s.getItem(blockDraftKey(id)), null) || '');
    return memory.get(id) || '';
  };
  const readDocument = (id: number) => {
    if (!docMemory.has(id)) docMemory.set(id, attempt((s) => s.getItem(documentDraftKey(id)), null) || '');
    return docMemory.get(id) || '';
  };
  return {
    read,
    keep(id: number, v: unknown) {
      const t = v === null || v === undefined ? '' : String(v);
      memory.set(id, t);
      attempt((s) => (t ? s.setItem(blockDraftKey(id), t) : s.removeItem(blockDraftKey(id))));
    },
    has: (id: number) => read(id).trim() !== '',
    readDocument,
    keepDocument(id: number, v: unknown) {
      const t = v === null || v === undefined ? '' : String(v);
      docMemory.set(id, t);
      attempt((s) => (t ? s.setItem(documentDraftKey(id), t) : s.removeItem(documentDraftKey(id))));
    },
    hasDocument: (id: number) => readDocument(id).trim() !== '',
    blocks: () => [...memory].filter(([, t]) => t.trim()).map(([id]) => id),
    persistent(): boolean {
      if (persisted === null) {
        persisted = attempt((s) => { s.setItem(blockDraftKey('essai'), '1'); s.removeItem(blockDraftKey('essai')); return true; },
          false);
      }
      return !!persisted;
    },
  };
}

export function keptBeforeFilter<T>(current: T | null | undefined, guard: T | null | undefined): T | null {
  return guard ?? current ?? null;
}

export function currentBlock<T>(list: T[], current: T | null | undefined, guard: T | null | undefined): T | null {
  if (current !== null && current !== undefined && list.includes(current)) return current;
  if (guard !== null && guard !== undefined && list.includes(guard)) return guard;
  return list.length ? list[0] : null;
}

const NONE: Record<string, string> = { to_review: 'trv.none_to_see', kept: 'trv.none_kept', to_redo: 'trv.none_redo',
  discarded: 'trv.none_discarded', captures: 'trv.none_files' };

export function filterBanner(filter: string, shown: number, total: number, filters: FilterEntry[] = filtersOf()): FilterBanner | null {
  const f = filters.find(([c]) => c === filter);
  if (!f || filter === 'tout') return null;
  const name = tp('trv.the_filter', { f: f[1] });
  if (!shown) {
    const hidden = total > 1 ? tp('trv.hides_many', { n: total }) : total === 1 ? tp('trv.hides_one')
      : tp('trv.finds_nothing');
    const noneOf = NONE[filter] ? tp(NONE[filter]) : tp('trv.none_custom', { f: f[1] });
    return { empty: true, text: `${noneOf} : ${name} ${hidden}.`, action: tp('trv.show_all') };
  }
  return { empty: false, text: tp('trv.filter_shown', { f: f[1], panels: tn('docs.blocks', shown), total: Math.max(total, shown) }),
    action: tp('trv.show_all') };
}

export function accountLabel(status: string, n: number, choice: readonly DeckChoice[] = DEFAULT_CHOICE): string {
  const keys: Record<string, string> = { kept: 'trv.cnt_kept', discarded: 'trv.cnt_discarded', to_redo: 'trv.cnt_redo',
    to_review: 'trv.cnt_to_see', commente: 'trv.cnt_commented' };
  return keys[status] ? tn(keys[status], n) : `${n} ${statusLabel(status, choice)}`;
}

export function sendClears(sent: unknown, draft: unknown): boolean {
  return String(draft || '').trim() === String(sent || '').trim();
}

// Browser fires change when a redraw removes a focused textarea; ignore unchanged
// values so an already-sent remark draft is not resurrected.
export function followDraft(ta: { value: string, _lastVal?: string, addEventListener: (type: string, fn: () => void) => void }, keep: (text: string) => void) {
  ta._lastVal = ta.value;
  const sync = () => {
    if (ta.value === ta._lastVal) return;
    ta._lastVal = ta.value;
    keep(ta.value);
  };
  ta.addEventListener('input', sync);
  ta.addEventListener('change', sync);
}

export function leaveQuestion(persistent: boolean, hasDraft: number[] | null | undefined, docIds: number[] | null | undefined, documentDraft: boolean): string | null {
  if (persistent) return null;
  const doc = new Set(docIds || []);
  let n = (hasDraft || []).filter((id) => doc.has(id)).length;
  if (documentDraft) n += 1;
  if (!n) return null;
  return n > 1 ? tp('trv.leave_unsent_many', { n })
    : tp('trv.leave_unsent_one');
}

export function hiddenDrafts(filter: string | null | undefined, shown: (number | string)[] | null | undefined, docIds: (number | string)[] | null | undefined, hasDraft: (number | string)[] | null | undefined): { id: number | string, ids: (number | string)[], text: string, action: string } | null {
  if (!filter || filter === 'tout') return null;
  const seenOnes = new Set(shown || []);
  const br = new Set(hasDraft || []);
  const ids = (docIds || []).filter((id) => br.has(id) && !seenOnes.has(id));
  if (!ids.length) return null;
  const text = ids.length === 1 ? tp('trv.draft_hidden_one', { id: ids[0] })
    : tp('trv.draft_hidden_many', { ids: ids.map((x) => `#${x}`).join(', ') });
  return { id: ids[0], ids, text, action: tp('trv.go_back_to_it') };
}

export function focusAfterDecision(before: (number | string)[] | null | undefined, id: number | string, after: (number | string)[] | null | undefined, clicked: string): FocusTarget | null {
  const remainder = new Set(after || []);
  const i = (before || []).indexOf(id);
  if (i >= 0) for (let j = i + 1; j < (before || []).length; j++) if (remainder.has((before || [])[j])) return { block: (before || [])[j], what: 'carte' };
  if (remainder.has(id)) return { block: id, what: `st-${clicked}` };
  if (i >= 0) for (let j = i - 1; j >= 0; j--) if (remainder.has((before || [])[j])) return { block: (before || [])[j], what: 'carte' };
  return null;
}

export function isTouch(dx: number, dy: number, threshold: number = 10): boolean {
  return Math.hypot(dx || 0, dy || 0) < threshold;
}


export const PREVIEW_MAX = 220;

const CODE = /^\s{0,3}(```|~~~)/;

export function textPreview(b: DeckBlock | null | undefined): TextPreview {
  const block: DeckBlock = b || { id: 0 };
  const l = lines(block);
  const title = HEADING.test(l[0] || '') ? headerTitle(block) || null : null;
  const body = (title ? l.slice(1) : l).filter((x) => !CODE.test(x) && !/^\s*\|?\s*:?-{2,}/.test(x));
  let t = body.join(' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[*`]/g, '')
    .replace(/\|/g, ' ')
    .replace(/(^|\s)(#{1,6}|>|[-+]|\d+\.)\s/g, '$1')
    .replace(/\s+/g, ' ')
    .trim();
  if (t.length > PREVIEW_MAX) t = `${t.slice(0, PREVIEW_MAX).trimEnd()}…`;
  return { title, excerpt: t };
}
