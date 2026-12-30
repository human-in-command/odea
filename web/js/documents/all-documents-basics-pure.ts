
import { readerOf, whatsNewLabel } from './documents-pure.ts';
import { isInPreparation } from '../decks/decks-progress-pure.ts';

export type DocItem = { preview_attachment_ids?: unknown, preview_attachment_id?: unknown,
   excerpt?: unknown, deck_state?: unknown, doc_state?: unknown, state?: unknown,
   round?: unknown, audience?: unknown, id?: unknown, thread_id?: unknown, title?: unknown,
   thread_subject?: unknown, thread_state?: unknown, author?: unknown, author_role?: unknown,
   nature?: unknown, turn?: unknown, resuming?: unknown, archived_at?: unknown,
   pinned_at?: unknown, pinned_by?: unknown,
   activity_at?: unknown, created_at?: unknown, version_max?: unknown, news?: unknown,
   comment?: unknown, blocks?: unknown, total_blocks?: unknown, decided_blocks?: unknown,
   decided?: unknown, decisions?: unknown, to_review?: unknown, has_images?: unknown, has_files?: unknown,
   has_text?: unknown, images_count?: unknown, files_count?: unknown, kind?: unknown,
   context_projects?: unknown, attached_count?: unknown, reader?: unknown, preparation?: unknown };
export type ViewInput = { vue?: unknown, periode?: unknown, query?: unknown,
   filters?: Record<string, string[]> | null, groupe?: unknown };
export const VIEWS = [
  { cle: 'pour_moi', libelle: 'Pour moi' },
  { cle: 'a_trancher', libelle: 'À trancher' },
  { cle: 'notes', libelle: 'Notes des agents' },
  { cle: 'ranges', libelle: 'Rangés' },
  { cle: 'archives', libelle: 'Archivés' },
];
export const DEFAULT_VIEW = 'pour_moi';
// Chip keys are local to the screen (memory/labels); API uses its own view names.
export const API_VIEWS: Record<string, string> = { pour_moi: 'for_me', a_trancher: 'to_decide', notes: 'notes', ranges: 'filed', archives: 'archived' };
export const PERIODS = [
  { cle: '', libelle: 'Toute date' },
  { cle: 'jour', libelle: 'Aujourd’hui' },
  { cle: '7j', libelle: '7 jours' },
  { cle: '30j', libelle: '30 jours' },
];
export const GROUPS = [
  { cle: 'tour', libelle: 'Par tour' },
  { cle: 'fil', libelle: 'Par fil' },
  { cle: 'date', libelle: 'Par date' },
  { cle: 'auteur', libelle: 'Par auteur' },
];

export const VIEW_KEYS = new Set(VIEWS.map((v) => v.cle));
const PERIOD_KEYS = new Set(PERIODS.map((p) => p.cle));
const GROUP_KEYS = new Set(GROUPS.map((g) => g.cle));

export function docPreviewAttachmentIds(item: DocItem | null | undefined) {
  if (!item) return [];
  if (Array.isArray(item.preview_attachment_ids) && item.preview_attachment_ids.length) {
    return item.preview_attachment_ids.map((id) => Number(id)).filter((id) => Number.isInteger(id) && id > 0);
  }
  const single = Number(item.preview_attachment_id);
  if (Number.isInteger(single) && single > 0) return [single];
  return [];
}
export function docExcerpt(item: DocItem | null | undefined) {
  const raw = item && typeof item.excerpt === 'string' ? item.excerpt : '';
  return raw.replace(/\s+/g, ' ').trim();
}
export function isDraftDocument(item: DocItem | null | undefined) {
  if (!item || !(item.deck_state === 'draft' || item.doc_state === 'draft' || item.state === 'draft')) return false;
  // A deck back in draft for a later round was delivered before, so it stays listed (#130).
  return !(Number(item.round) > 1);
}
export function isInPreparationItem(item: DocItem | null | undefined): boolean {
  return isInPreparation(item);
}
export function isAgentNote(item: DocItem | null | undefined) {
  return !!(item && item.audience === 'agents');
}
export function modified(n: Parameters<typeof whatsNewLabel>[0]) { return whatsNewLabel(n) !== ''; }
export function isReading(natureKind: unknown) { return natureKind !== 'decide'; }
// Keep explicit grouping choice only ('' when none) so default grouping is not persisted as a choice.
export function viewState(e: ViewInput | null | undefined) {
  const x = e || {};
  const viewKey = typeof x.vue === 'string' && VIEW_KEYS.has(x.vue) ? x.vue : DEFAULT_VIEW;
  return {
    vue: viewKey,
    periode: typeof x.periode === 'string' && PERIOD_KEYS.has(x.periode) ? x.periode : '',
    query: typeof x.query === 'string' ? x.query : '',
    filters: x.filters && typeof x.filters === 'object' ? x.filters : {},
    groupe: typeof x.groupe === 'string' && GROUP_KEYS.has(x.groupe) ? x.groupe : '',
  };
}

export function groupOf(e: any) {
  const x = viewState(e);
  return x.groupe || (x.vue === 'pour_moi' ? 'tour' : 'fil');
}

// Persist groupeChoisi only; legacy stored `groupe` was never an explicit user choice.
export function memoryOf(e: any) {
  const x = viewState(e);
  return { vue: x.vue, groupeChoisi: x.groupe || null };
}

export function rememberedView(raw: string|null) {
  let stored: any = null;
  try { stored = JSON.parse(raw || 'null'); } catch (err) { stored = null; }
  if (!stored || typeof stored !== 'object') return {};
  return { vue: stored.vue, groupe: stored.groupeChoisi };
}

export function fileable(item: DocItem | null | undefined) {
  return !!item && !item.archived_at && !isFiledItem(item) && !isInPreparationItem(item);
}

export function pinnable(item: DocItem | null | undefined) {
  return !!item && !item.archived_at && item.thread_state === 'open' && !isInPreparationItem(item);
}

export function isFiledItem(item: DocItem) {
  return readerOf(item)?.state === 'filed';
}

export function integer(n: unknown): number | null {
  const v = typeof n === 'string' && /^\d+$/.test(n) ? Number(n) : n;
  return typeof v === 'number' && Number.isInteger(v) && v > 0 ? v : null;
}

export function text(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

export function presentItems(list: Array<DocItem | null | undefined> | null | undefined): DocItem[] {
  const out: DocItem[] = [];
  for (const i of list || []) if (i) out.push(i);
  return out;
}

export function countOf(v: unknown): number | null {
  return typeof v === 'number' && Number.isInteger(v) ? v : null;
}
