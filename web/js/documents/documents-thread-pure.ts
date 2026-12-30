
import { tn, tp } from '../i18n/i18n-pure.ts';
import { deckStanding, isFiledLine, isInPreparationReader, isNew, isNote, lineNature, lineState, listFromDeck, presentLines, readerOf, recordOf, sign } from './documents-names-pure.ts';

export type ThreadIndex = { byDeck: Map<number, import('./documents-names-pure.ts').DocLine>, byDoc: Map<number, import('./documents-names-pure.ts').DocLine>,
   byTitle: Map<unknown, import('./documents-names-pure.ts').DocLine>, complet: boolean };

export function documentsCard(lines: import('./documents-names-pure.ts').DocLine[] | null | undefined, { recents: recentOnes = 5, total = null }: { recents?: number, total?: number | null } = {}) {
  const l = lines || [];
  const account = total != null ? total : l.length;
  return {
    count: account,
    montrees: l.slice(0, recentOnes),
    others: Math.max(0, Math.min(account, l.length) - recentOnes),
    tronque: total != null && total > l.length,
  };
}

// `attachments` param ignored (rendered in card footer); kept for legacy callers.
export function merge(documents: Array<import('./documents-names-pure.ts').DocLine | null | undefined> | null | undefined, attachments: unknown, decks: Array<import('./documents-names-pure.ts').DocLine | null | undefined> | null | undefined): import('./documents-names-pure.ts').DocLine[] {
  const lines: import('./documents-names-pure.ts').DocLine[] = [];
  // Once decks carry nature, GET .../decks is the unified list; older servers send both.
  if (!listFromDeck(decks)) {
    for (const d of presentLines(documents)) {
      const line: import('./documents-names-pure.ts').DocLine = { genre: 'texte', key: `d${d.id}`, id: d.id, title: d.title,
        author: d.author, created_at: d.created_at,
        archived_at: d.archived_at || null, archived_by: d.archived_by || null,
        pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
      if (Number.isInteger(d.remarks)) line.remarks = d.remarks;
      if (typeof d.version === 'number' && Number.isInteger(d.version) && d.version > 1) line.version_max = d.version;
      if (Array.isArray(d.preview_attachment_ids)) line.preview_attachment_ids = d.preview_attachment_ids;
      if (typeof d.excerpt === 'string' && d.excerpt) line.excerpt = d.excerpt;
      if (typeof d.has_images === 'boolean') line.has_images = d.has_images;
      if (typeof d.has_text === 'boolean') line.has_text = d.has_text;
      if (typeof d.has_files === 'boolean') line.has_files = d.has_files;
      lines.push(line);
    }
  }
  for (const d of presentLines(decks)) {
    const line: import('./documents-names-pure.ts').DocLine = { genre: 'travail', key: `t${d.id}`, id: d.id, title: d.title,
      author: d.owner, created_at: d.modified_at || d.created_at, blocks: d.block_count || 0,
      archived_at: d.archived_at || null, archived_by: d.archived_by || null,
      pinned_at: d.pinned_at || null, pinned_by: d.pinned_by || null };
    if (d.nature === 'read' || d.nature === 'decide') line.nature = d.nature;
    if (Number.isInteger(d.to_review)) line.to_review = d.to_review;
    if (typeof d.version_max === 'number' && Number.isInteger(d.version_max) && d.version_max > 1) line.version_max = d.version_max;
    if (d.audience) line.audience = d.audience;
    if (d.human_state) line.human_state = d.human_state;
    if (Number.isInteger(d.remarks)) line.remarks = d.remarks;
    if (Array.isArray(d.preview_attachment_ids)) line.preview_attachment_ids = d.preview_attachment_ids;
    if (typeof d.excerpt === 'string' && d.excerpt) line.excerpt = d.excerpt;
    if (typeof d.has_images === 'boolean') line.has_images = d.has_images;
    if (typeof d.has_text === 'boolean') line.has_text = d.has_text;
    if (typeof d.has_files === 'boolean') line.has_files = d.has_files;
    if (d.state) line.deck_state = d.state;
    if (d.reader) line.reader = d.reader;
    if (Number.isInteger(d.round)) line.round = d.round;
    lines.push(line);
  }
  const t = (l: import('./documents-names-pure.ts').DocLine) => Date.parse(String(l.created_at)) || 0;
  const docFirst = (l: import('./documents-names-pure.ts').DocLine) => (l.genre === 'texte' ? 0 : 1);
  return lines.sort((a, b) => (t(b) - t(a)) || (Number(b.id) - Number(a.id)) || docFirst(a) - docFirst(b));
}

export function linkOldOnes(lines: Array<import('./documents-names-pure.ts').DocLine | null | undefined> | null | undefined, documents: Array<import('./documents-names-pure.ts').DocLine | null | undefined> | null | undefined) {
  const par: Map<unknown, unknown> = new Map();
  for (const d of presentLines(documents)) {
    const t = Number(d.deck_id);
    if (Number.isInteger(t) && t > 0) par.set(t, d.id);
  }
  const all = presentLines(lines);
  if (!par.size) return all;
  return all.map((l) => (l.genre === 'travail' && par.has(l.id) ? { ...l, regard: par.get(l.id) } : l));
}

export function remarkSummaries(lines: import('./documents-names-pure.ts').DocLine[] | null | undefined): Map<string, { total: number }> {
  return new Map((lines || []).filter((l) => l && l.key !== undefined && l.key !== null)
    .map((l) => ([String(l.key),
      { total: typeof l.remarks === 'number' && Number.isInteger(l.remarks) ? l.remarks : 0 }] as [string, { total: number }])));
}

export function isDepositLine(m: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  const d = m && recordOf(m.event_data);
  return !!m && m.kind === 'system' && m.event === 'document' && !!d && !!d.title
    && !d.deck && !d.deleted && !d.files && !d.archive_action && !d.pin_action;
}

export function isArchiveLine(m: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  const d = m && recordOf(m.event_data);
  const g = d && d.archive_action;
  return !!m && m.kind === 'system' && m.event === 'document'
    && (g === 'archive' || g === 'restore');
}

export function isPinLine(m: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  const d = m && recordOf(m.event_data);
  const g = d && d.pin_action;
  return !!m && m.kind === 'system' && m.event === 'document'
    && (g === 'pin' || g === 'unpin');
}

export function depositDocument(m: import('./documents-names-pure.ts').DocLine | null | undefined, docList: import('./documents-names-pure.ts').DocLine[] | null | undefined): unknown {
  const d = m && recordOf(m.event_data);
  if (!m || !d || !isDepositLine(m)) return null;
  if (d.document_id) return d.document_id;
  const sameOnes = (docList || []).filter((x) => x.title === d.title);
  const same = sameOnes.find((x) => x.created_at === m.created_at);
  if (same) return same.id;
  const before = sameOnes.filter((x) => String(x.created_at) <= String(m.created_at))
    .sort((a, b) => (String(a.created_at) < String(b.created_at) ? 1 : -1));
  return before.length ? before[0].id : null;
}

export function threadLineSign(m: import('./documents-names-pure.ts').DocLine | null | undefined): string {
  const d = m && recordOf(m.event_data);
  if (d && (d.nature === 'lire' || d.nature === 'read')) return tp('msg.to_read');
  if (d && (d.nature === 'trancher' || d.nature === 'decide' || d.deck || d.files)) return tp('msg.to_decide');
  return tp('msg.to_read');
}

function sectionOf(l: import('./documents-names-pure.ts').DocLine): 'pending' | 'sent' | 'filed' {
  return deckStanding(l)?.section || 'pending';
}

// Answered decks await nothing until redelivered; pinned stay visible even when filed.
export function classifyCard(lines: import('./documents-names-pure.ts').DocLine[] | null | undefined) {
  const pins: import('./documents-names-pure.ts').DocLine[] = [];
  const forYou: import('./documents-names-pure.ts').DocLine[] = [];
  const sent: import('./documents-names-pure.ts').DocLine[] = [];
  const notes: import('./documents-names-pure.ts').DocLine[] = [];
  const filedOnes: import('./documents-names-pure.ts').DocLine[] = [];
  const preparing: import('./documents-names-pure.ts').DocLine[] = [];
  for (const l of lines || []) {
    if (!l) continue;
    if (!l.archived_at && isInPreparationReader(l)) { preparing.push(l); continue; }
    if (!l.archived_at && l.pinned_at) { pins.push(l); continue; }
    if (l.archived_at || isFiledLine(l)) filedOnes.push(l);
    else if (isNote(l)) notes.push(l);
    else (sectionOf(l) === 'sent' ? sent : forYou).push(l);
  }
  pins.sort((a, b) => String(a.pinned_at).localeCompare(String(b.pinned_at)) || (Number(a.id) - Number(b.id)));
  return { epingles: pins, preparing, pourToi: forYou, notes, ranges: filedOnes, sent, nouveaux: forYou.filter(isNew).length };
}

const STATE_WORDS: Record<string, string> = { new: 'docs.state_nouveau', open: 'docs.state_ouvert', modified: 'docs.state_modifie' };

export function stateWord(l: import('./documents-names-pure.ts').DocLine | null | undefined): string {
  if (lineNature(l) === 'decide') return '';
  const e = lineState(l);
  if (!e) return '';
  return STATE_WORDS[e.state] ? tp(STATE_WORDS[e.state]) : '';
}

export function filedWord(l: import('./documents-names-pure.ts').DocLine | null | undefined): string {
  if (l && l.archived_at) return tp('docs.filed_archived_all');
  const standing = deckStanding(l);
  if (standing && standing.section === 'filed') return standing.sign.label;
  return tp('docs.state_range');
}

export function dateRange(l: import('./documents-names-pure.ts').DocLine | null | undefined): string | null {
  if (l && l.archived_at) return String(l.archived_at);
  const e = lineState(l);
  return (e && e.filed_at) || null;
}

export function newOnesLabel(n: number): string { return n ? tn('docs.new_count', n) : ''; }

export function attachmentsLabel(n: number): string { return tp('docs.card_files', { n }); }

export function filingFeedback(titles: unknown[] | null | undefined): string {
  const t = titles || [];
  if (t.length === 1) return tp('docs.filed_one_ret', { titre: t[0] });
  return tp('docs.filed_many_ret', { n: t.length });
}

export function fileAwayHelp(l: import('./documents-names-pure.ts').DocLine | null | undefined): string {
  const opened = !isNew(l);
  if (lineNature(l) === 'decide') {
    return tp(opened ? 'docs.file_tip_decide_open' : 'docs.file_tip_decide_unread');
  }
  return opened ? tp('docs.file_tip_read')
    : tp('docs.file_tip_unread');
}

function readerSignature(l: import('./documents-names-pure.ts').DocLine): string {
  const reader = readerOf(l);
  if (!reader) return '';
  return `:${reader.state}:${reader.remaining}:${reader.unread ? 1 : 0}:${reader.answered ? 1 : 0}:${l.deck_state || ''}`;
}

export function cardSignature(lines: import('./documents-names-pure.ts').DocLine[] | null | undefined): string {
  return (lines || []).map((l) => {
    const e: {state?: string, comment?: string|null, filed_at?: string|null} = lineState(l) || {};
    return `${l.key}:${l.title}:${l.nature || ''}:${l.audience || ''}:${l.to_review ?? ''}:${e.state || ''}:${e.comment || ''}:`
      + `${e.filed_at || ''}:${l.seen_at ? 1 : 0}:${l.regard || ''}:${l.archived_at || ''}:${l.pinned_at || ''}`
      + readerSignature(l);
  }).join('|');
}

export function pageCategory(doc: import('./documents-names-pure.ts').DocLine | null | undefined): 'trancher' | 'note' | 'pour_toi' {
  if (!doc) return 'pour_toi';
  if (doc.nature === 'decide') return 'trancher';
  return isNote(doc) ? 'note' : 'pour_toi';
}

export function filedBannerLabel(e: import('./documents-names-pure.ts').DocLine | null | undefined, whenAt: unknown): string {
  const c = e && e.comment;
  const labels: Record<string, string> = { read: tp('docs.banner_read'), unopened: tp('docs.banner_unread'),
    decided: tp('docs.banner_decided'), automatic: tp('docs.banner_auto') };
  const t = labels[String(c)] || tp('docs.banner_filed');
  return whenAt && c !== 'automatic' ? `${t} · ${whenAt}` : t;
}

export function nextInList<T extends { thread_id?: unknown, id?: unknown }>(before: T[] | null | undefined, after: T[] | null | undefined, key: string): T | null {
  const k: (x: T) => string = (x) => `${x.thread_id}:${x.id}`;
  const remainingOnes = (after || []).filter((x) => x && k(x) !== key && !isInPreparationReader(x));
  if (!remainingOnes.length) return null;
  const a = before || [];
  const i = a.findIndex((x) => x && k(x) === key);
  if (i >= 0) {
    for (const x of a.slice(i + 1)) {
      const y = remainingOnes.find((r) => k(r) === k(x));
      if (y) return y;
    }
  }
  return remainingOnes[0];
}

export function indexThreadDocuments(lines: import('./documents-names-pure.ts').DocLine[] | null | undefined): ThreadIndex {
  const byDeck: Map<number, import('./documents-names-pure.ts').DocLine> = new Map();
  const byDoc: Map<number, import('./documents-names-pure.ts').DocLine> = new Map();
  const byTitle: Map<unknown, import('./documents-names-pure.ts').DocLine> = new Map();
  const list = lines || [];
  for (const l of list) {
    if (!l) continue;
    if (l.genre === 'travail') {
      byDeck.set(Number(l.id), l);
      if (l.regard != null) byDoc.set(Number(l.regard), l);
    } else {
      byDoc.set(Number(l.id), l);
    }
    if (l.title && !byTitle.has(l.title)) byTitle.set(l.title, l);
  }
  return { byDeck: byDeck, byDoc: byDoc, byTitle: byTitle, complet: list.length < 200 };
}

export function threadLineDocumentStatus(m: import('./documents-names-pure.ts').DocLine | null | undefined, index: ThreadIndex | null | undefined) {
  if (!index || !m || m.event !== 'document') return null;
  const d = recordOf(m.event_data) || ({} as import('./documents-names-pure.ts').DocLine);
  let l = null;
  if (d.document_id != null) {
    const id = Number(d.document_id);
    l = (d.deck || d.files)
      ? (index.byDeck.get(id) || index.byDoc.get(id))
      : (index.byDoc.get(id) || index.byDeck.get(id));
  }
  if (!l && d.title) l = index.byTitle.get(d.title) || null;
  if (!l) return index.complet ? { settled: true, label: tp('docs.st_deleted'), classe: 'archive' } : null;
  return documentStatusOf(l);
}

function documentStatusOf(l: import('./documents-names-pure.ts').DocLine) {
  const natureKind = lineNature(l);
  if (l.archived_at) return { settled: true, label: tp('core.palier_archive'), classe: 'archive', nature: natureKind };
  const standing = deckStanding(l);
  if (standing && readerOf(l)?.state === 'filed') {
    return { settled: true, label: standing.sign.label, classe: standing.sign.classe, nature: natureKind };
  }
  if (isNote(l)) return { settled: true, label: tp('docs.state_note'), classe: 'note', nature: natureKind };
  // Empty decks (0 blocks) stay discreet until blocks are deposited.
  if (l.genre === 'travail' && !l.blocks) {
    return { settled: true, empty: true, label: tp('docs.st_empty'), classe: 'range', nature: natureKind };
  }
  return standing ? readerStatus(l, standing, natureKind) : { settled: false, nature: natureKind };
}

function readerStatus(l: import('./documents-names-pure.ts').DocLine, standing: import('./documents-names-pure.ts').DeckStanding, natureKind: 'read' | 'decide') {
  const { label, classe } = standing.sign;
  if (readerOf(l)?.state === 'to_answer') return { settled: false, label, classe, nature: natureKind };
  if (natureKind === 'read' && standing.section === 'pending') return { settled: false, nature: natureKind };
  return { settled: true, label, classe, nature: natureKind };
}

export type ThreadDocSignatureInput = { archived_at?: unknown, state?: unknown, comment?: unknown,
   to_review?: unknown, blocks?: unknown, audience?: unknown, genre?: unknown, nature?: unknown,
   deck_state?: unknown, human_state?: { state?: unknown, comment?: unknown } | null,
   reader?: unknown };

export function threadDocSignature(l: ThreadDocSignatureInput): string {
  const e = l.state || (l.human_state && l.human_state.state) || '';
  const c = l.comment || (l.human_state && l.human_state.comment) || '';
  return [l.archived_at ? 1 : 0, e, c, l.to_review ?? '', l.blocks ?? '', l.audience || '',
    l.genre || '', l.nature || '', l.deck_state || ''].join(':') + readerSignature(l);
}
