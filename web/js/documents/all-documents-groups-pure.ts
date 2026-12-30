
import { tn, tp } from '../i18n/i18n-pure.ts';
import { compareText } from '../core/formats-pure.ts';
import { applyFilters, holdsWords } from '../core/filter-bar-pure.ts';
import { readKind, documentSign, readerOf, whatsNewLabel, attachedThreadsBadge, attachedThreadsCount, attachedThreadsList } from './documents-pure.ts';

import { API_VIEWS, countOf, docExcerpt, docPreviewAttachmentIds, fileable, integer, isAgentNote, isFiledItem, isDraftDocument, isInPreparationItem, isReading, modified, pinnable, presentItems, text, viewState } from './all-documents-basics-pure.ts';
import { nextVersionLabel, preparationAgentsLabel, preparationOf, preparationPanelsLabel, preparationProgressPct } from '../decks/decks-progress-pure.ts';
import { dayLabel, day, inPeriod, whenAt } from './all-documents-dates-pure.ts';

// Re-export split pure modules for existing callers.
export * from './all-documents-dates-pure.ts';
export * from './all-documents-keys-pure.ts';
export * from './all-documents-batch-pure.ts';
export { fileable, pinnable } from './all-documents-basics-pure.ts';

export type DocItem = import('./all-documents-basics-pure.ts').DocItem;
export type ViewInput = import('./all-documents-basics-pure.ts').ViewInput;
export type FilterDimension = import('../core/filter-bar-pure.ts').FilterDimension;
export type LineView = ReturnType<typeof line>;
export type GroupView = { cle: string, titre: string, sous: string, filId: number | null, jour?: string,
   rang?: number, items: DocItem[] };

export function lineSign(item: DocItem | null | undefined): { label: string, classe: string, aide: string } {
  const name = tp('docs.kind_document');
  if (isInPreparationItem(item)) return { label: '', classe: 'prep', aide: tp('dt.tip_in_preparation') };
  const before = documentSign(isReading(item && item.nature) ? 'read' : 'decide', item);
  const state = item && item.state;
  if (item && item.archived_at) return { label: tp('core.palier_archive'), classe: 'archive', aide: tp('dt.tip_archived', { nom: name }) };
  if (!item || !state) return before;
  if (isFiledItem(item)) {
    if (item.resuming) return { label: tp('dt.with_agents_low'), classe: 'reprise', aide: tp('dt.tip_rework', { nom: name }) };
    return before;
  }
  if (!isReading(item.nature)) return before;
  if (item.audience === 'agents') return { label: tp('docs.state_note'), classe: 'note', aide: tp('dt.tip_note', { nom: name }) };
  if (state === 'new') return readerOf(item)?.answered ? before : { label: tp('docs.state_nouveau'), classe: 'neuf', aide: tp('dt.tip_new', { nom: name }) };
  if (state === 'modified') return { label: tp('docs.state_modifie'), classe: 'modifie', aide: tp('dt.tip_mod', { nom: name }) };
  return { label: tp('docs.state_ouvert'), classe: 'ouvert', aide: tp('dt.tip_open', { nom: name }) };
}

function turnOf(item: DocItem): string {
  if (isInPreparationItem(item)) return 'preparation';
  const turn = typeof item.turn === 'string' && TURN_ORDER.includes(item.turn) ? item.turn : 'none';
  const reader = readerOf(item);
  if (!reader) return turn;
  if (reader.state === 'to_answer') return 'human';
  return turn === 'human' ? 'none' : turn;
}

export function authorOf(item: DocItem | null | undefined) {
  return (item && typeof item.author === 'string' && item.author.trim()) || '';
}

function versionOf(item: DocItem | null | undefined): number | null {
  const v = item && item.version_max;
  return typeof v === 'number' && Number.isInteger(v) && v > 1 ? v : null;
}

const READ_ROLE_CLASSES = new Set(['neuf', 'modifie', 'ouvert']);

export function readRoleBadge(item: DocItem | null | undefined, signClass: string): { label: string, cls: string } | null {
  if (!item || !isReading(item.nature) || item.archived_at || item.audience === 'agents' || isDraftDocument(item)) return null;
  if (!READ_ROLE_CLASSES.has(signClass)) return null;
  return { label: tp('docs.sign_lire'), cls: 'lire' };
}

export function line(item: DocItem | null | undefined, now: Date) {
  const n = (item && item.news) || {};
  // Modified diff applies only after first visit; unseen docs use the "new" badge.
  const state = item && item.state;
  const inPrep = isInPreparationItem(item);
  const prep = preparationOf(item);
  const nextVerText = nextVersionLabel(item);
  const whatsNew = inPrep ? '' : (!state || state === 'modified' ? whatsNewLabel(n) : '');
  const kind = itemKind(item);
  const sg = lineSign(item);
  const roleName = (item && typeof item.author_role === 'string' && item.author_role.trim()) || '';
  const prepProgress = inPrep && prep && prep.total_panels > 0
    ? { decided: prep.written_panels, total: prep.total_panels, pct: preparationProgressPct(prep), label: preparationPanelsLabel(prep) }
    : null;
  return {
    id: integer(item && item.id),
    filId: integer(item && item.thread_id),
    titre: text(item && item.title),
    genre: kind,
    fil: text(item && item.thread_subject),
    auteur: authorOf(item),
    role: roleName,
    signe: sg.label,
    classe: sg.classe,
    aide: sg.aide,
    lecture: isReading(item && item.nature),
    // Bold/dot only for unread human documents (excludes agent notes and drafts in preparation).
    nouveau: !inPrep && !!item && !!readerOf(item)?.unread && item.audience !== 'agents' && !item.archived_at,
    modifie: !inPrep && modified(n),
    nouveautes: whatsNew,
    quand: whenAt(item && item.activity_at, now),
    cree: item && item.created_at ? whenAt(item.created_at, now) : '',
    chemin: documentPath(item),
    rangeable: fileable(item),
    pinned: !!(item && item.pinned_at),
    pinnable: pinnable(item),
    versionMax: inPrep ? null : versionOf(item),
    enReprise: !!(item && item.resuming),
    round: inPrep ? null : docRound(item),
    draft: !inPrep && isDraftDocument(item),
    inPreparation: inPrep,
    agentsLabel: inPrep ? preparationAgentsLabel(prep) : '',
    nextVersionBadge: nextVerText ? { label: nextVerText, cls: 'prep-next' } : null,
    progress: inPrep ? prepProgress : docProgress(item),
    previewIds: inPrep ? [] : docPreviewAttachmentIds(item),
    excerpt: inPrep ? '' : docExcerpt(item),
    attachedBadge: attachedThreadsBadge(item),
    roleBadge: inPrep ? null : readRoleBadge(item, sg.classe),
    attachedCount: attachedThreadsCount(item),
    attachedThreads: attachedThreadsList(item),
  };
}

export function lineMeta(l: LineView, group: string | null | undefined) {
  const author = group === 'auteur' ? '' : l && l.auteur;
  return [
    l && l.inPreparation ? l.agentsLabel : author,
    group === 'fil' ? '' : l && l.fil,
    l && l.quand,
  ].filter(Boolean);
}

export function lineHelp(l: LineView) {
  const who = l.auteur ? tp('dt.by_author', { a: l.auteur }) + (l.role ? ` (${l.role})` : '') : '';
  const dates = [l.cree ? tp('dt.posted_at', { d: l.cree }) : '', l.quand && l.quand !== '—' ? tp('dt.active_at', { d: l.quand }) : ''].filter(Boolean).join(', ');
  return [`${l.titre} — ${l.aide}`, who, dates].filter(Boolean).join(' · ');
}

export function filterBy(items: Array<DocItem | null | undefined> | null | undefined, e: ViewInput | null | undefined, now: Date = new Date()): DocItem[] {
  const x = viewState(e);
  const shown = presentItems(items).filter((i) => (!isDraftDocument(i) || isInPreparationItem(i))
    && (x.vue === 'notes' || !isAgentNote(i))
    && inPeriod(i.activity_at, x.periode, now)
    && holdsWords([i.title, i.thread_subject, i.author, docExcerpt(i)].join(' '), x.query));
  // applyFilters types rows as object[] and returns the same items.
  return (applyFilters(shown, documentDims(shown), x.filters) as DocItem[]);
}

// Group historical copies ("Mail X, v1".."v15") under the latest one.
const RE_VERSION_COPY = /^(.*?)(?:\s*[,—–·(-]+\s*|\s+)v(\d+)\)?\s*$/i;

export function titleSeriesKey(title: unknown): string | null {
  const m = String(title || '').trim().match(RE_VERSION_COPY);
  if (!m) return null;
  const base = m[1].trim().toLowerCase().replace(/\s+/g, ' ');
  return base.length >= 4 ? base : null;
}

export function regroupCopiedVersions(items: Array<DocItem | null | undefined> | null | undefined) {
  const out = [];
  const byKey = new Map();
  for (const it of items || []) {
    const base = it ? titleSeriesKey(it.title) : null;
    const key = it && base && it.thread_id ? `${it.thread_id}|${base}` : null;
    if (!key) {
      out.push({ principal: it, precedents: [] });
      continue;
    }
    let entry = byKey.get(key);
    if (!entry) {
      entry = { principal: it, precedents: [] };
      byKey.set(key, entry);
      out.push(entry);
    } else {
      entry.precedents.push(it);
    }
  }
  return out;
}

export function threadStateLabel(state: unknown) {
  if (state === 'closed') return tp('docs.state_ferme');
  if (state === 'open') return tp('docs.state_ouvert');
  return state ? String(state) : '';
}

export const TURN_ORDER = ['human', 'agent', 'none', 'preparation'];

export function groupUp(items: Array<DocItem | null | undefined> | null | undefined, group: string = 'fil', now: Date = new Date()): GroupView[] {
  const g: Map<string, GroupView> = new Map();
  const append = (key: string, newItem: () => Omit<GroupView, 'items'>, i: DocItem) => {
    let entry = g.get(key);
    if (!entry) {
      entry = { ...newItem(), items: [] };
      g.set(key, entry);
    }
    entry.items.push(i);
  };
  for (const i of presentItems(items)) {
    if (group === 'date') {
      const j = day(i.activity_at);
      append(`j${j}`, () => ({ cle: `j${j}`, titre: dayLabel(j, now), sous: '', filId: null, jour: j }), i);
    } else if (group === 'auteur') {
      const a = authorOf(i) || NO_AUTHOR;
      append(`a${a}`, () => ({ cle: `a${a}`, titre: a, sous: '', filId: null }), i);
    } else if (group === 'tour') {
      const t = turnOf(i);
      append(`t${t}`, () => ({ cle: `t${t}`, titre: tp(`docs.tour_${t}`), sous: '', filId: null, rang: TURN_ORDER.indexOf(t) }), i);
    } else {
      const id = integer(i.thread_id) || 0;
      append(`f${id}`, () => ({
        cle: `f${id}`, titre: text(i.thread_subject) || tp('dt.untitled_thread'), filId: id || null,
        sous: [id ? `#${id}` : '', threadStateLabel(i.thread_state)].filter(Boolean).join(' · '),
      }), i);
    }
  }
  const out = [...g.values()];
  if (group === 'date') out.sort((a, b) => (b.jour || '').localeCompare(a.jour || ''));
  if (group === 'auteur') out.sort((a, b) => compareText(a.titre, b.titre));
  if (group === 'tour') out.sort((a, b) => (a.rang ?? 0) - (b.rang ?? 0));
  return out;
}

// Key drives in-place DOM reuse so unchanged rows keep their nodes.
export function lineSignature(l: LineView, group: string | null | undefined, checked: unknown, cursor: unknown) {
  return [l.titre, l.signe, l.classe, l.nouveau, l.nouveautes, l.quand, l.auteur, l.fil, l.rangeable,
    l.pinned ? 1 : 0, l.pinnable ? 1 : 0,
    l.inPreparation ? 1 : 0, l.agentsLabel || '', l.nextVersionBadge ? l.nextVersionBadge.label : '',
    l.progress && 'label' in l.progress ? l.progress.label : '',
    l.attachedCount || 0, group, checked ? 1 : 0, cursor ? 1 : 0].join('\u0001');
}

export function emptyLabel(view: string | null | undefined, filter: unknown): string {
  if (filter) return tp('dt.empty_filters');
  switch (view) {
    case 'pour_moi': return tp('dt.empty_for_me');
    case 'a_trancher': return tp('dt.empty_decide');
    case 'notes': return tp('dt.empty_notes');
    case 'ranges': return tp('dt.empty_filed');
    case 'archives': return tp('dt.empty_archived');
    default: return tp('dt.empty_default');
  }
}

export function nextCursor(page: { has_more?: unknown, next_cursor?: unknown } | null | undefined): string | null {
  if (!page || !page.has_more || !page.next_cursor) return null;
  return String(page.next_cursor);
}

function itemKind(item: DocItem | null | undefined) {
  const natureKind = isReading(item && item.nature) ? 'read' : 'decide';
  return readKind({ nature: natureKind, block_count: item && item.blocks });
}

export function viewCount(accounts: Record<string, unknown> | null | undefined, view: string): string {
  const n = accounts && accounts[API_VIEWS[view]];
  return Number.isInteger(n) ? String(n) : '';
}

export const NO_AUTHOR = 'Auteur inconnu';
export const CONTENT_TYPES = [
  { cle: '', key: 'docs.ct_all' },
  { cle: 'images', key: 'docs.ct_images' },
  { cle: 'text', key: 'docs.ct_text' },
  { cle: 'files', key: 'docs.ct_files' },
];
export function matchesContentType(item: DocItem | null | undefined, contentType: string | null | undefined): boolean {
  if (!contentType) return true;
  if (!item) return false;
  const previewIds = docPreviewAttachmentIds(item);
  const hasImages = item.has_images === true || previewIds.length > 0 || Number(item.images_count) > 0;
  const hasFiles = item.has_files === true || item.kind === 'file' || Number(item.files_count) > 0 || hasImages;
  const hasText = item.has_text === true || docExcerpt(item).length > 0 || (isReading(item.nature) && !hasImages);
  if (contentType === 'images') return hasImages;
  if (contentType === 'text') return hasText;
  if (contentType === 'files') return hasFiles;
  return true;
}
export function docRound(item: DocItem | null | undefined): number | null {
  const r = item && item.round;
  return typeof r === 'number' && Number.isInteger(r) && r > 1 ? r : null;
}
export function docProgress(item: DocItem | null | undefined) {
  if (!item || isReading(item.nature)) return null;
  const total = countOf(item.decisions) ?? countOf(item.total_blocks) ?? countOf(item.blocks) ?? 0;
  if (!(total > 0)) return null;
  const reader = readerOf(item);
  let decided = reader?.state === 'to_answer' ? total - reader.remaining : countOf(item.decided_blocks) ?? countOf(item.decided);
  const toReview = countOf(item.to_review);
  if (decided === null && toReview !== null) decided = Math.max(0, total - toReview);
  if (decided === null) return null;
  const clamped = Math.min(total, Math.max(0, decided));
  return { decided: clamped, total, pct: Math.round((clamped / total) * 100) };
}
export function contentKinds(item: DocItem | null | undefined): string[] {
  return CONTENT_TYPES.map((c) => c.cle).filter((k) => k && matchesContentType(item, k));
}
export function documentDims(items: Array<DocItem | null | undefined> | null | undefined): FilterDimension[] {
  const subjects = new Map(presentItems(items).map((i) => ([integer(i.thread_id), text(i.thread_subject)] as [number | null, string])));
  // Saved view filters hold numeric thread IDs, hence the cast through unknown.
  const threadDim = ({ key: 'thread', label: tp('dt.flt_thread'),
    of: (i: DocItem | null | undefined) => integer(i && i.thread_id),
    name: (id: number | null) => `#${id} ${subjects.get(id) || ''}`.trim() } as unknown);
  return [
    { key: 'kind', label: tp('docs.ct_aria'), inline: true, of: contentKinds, name: (k: string) => tp(`docs.ct_${k}`) },
    { key: 'project', label: tp('usage.repo'),
      of: (i: DocItem | null | undefined) => {
        const projects = i && i.context_projects;
        return Array.isArray(projects) ? projects : [];
      }, name: String },
    { key: 'author', label: tp('dt.flt_author'), of: authorOf, name: String },
    (threadDim as FilterDimension),
  ];
}
export function documentPath(item: DocItem | null | undefined): string | null {
  const thread = integer(item && item.thread_id);
  const id = integer(item && item.id);
  if (!thread || !id) return null;
  return `/threads/${thread}/doc/t${id}`;
}
