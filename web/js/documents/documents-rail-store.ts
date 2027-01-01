// Leaf module: never imports documents.js or documents-screen.js.

import { $, api, h, navigate, timeDateWhen, when } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import {
  attachmentsLabel, cardSignature, classifyCard, countersPath, dateRange as filedDate,
  documentsCard, fileAwayHelp, filedWord, filingFeedback, isFiledLine, isNew, isNote, jumpLabel,
  lineAccount, lineHelp, lineNature, linkOldOnes, listFromDeck, listPath,
  merge, newOnesLabel, othersLabel, pinPath, remarkSummaries, sign, signClass,
  stateWord, whatsNewLabel,
} from './documents-pure.ts';
import { layerPath, validRef } from './documents-screen-pure.ts';
import { icon, pinIcon } from '../attachments/attachments.ts';
import { recordImages } from '../viewer/viewer.ts';
import { authorName, refreshPillsDocuments } from '../messages/messages.ts';
import { originSign } from '../structures/structure-sign.ts';

export type DocLine = { key?: string, id?: number, genre?: string, title?: string,
   created_at?: string, seen_at?: string | null, state?: string | null,
   comment?: string | null, filed_at?: string | null, audience?: string | null,
   pinned_at?: string | null, pinned_by?: string | null, archived_at?: string | null,
   author?: unknown, news?: unknown, deck_id?: number | null };
export type DocList = { items?: DocLine[], total?: number };
export type AttachmentList = { items?: Array<Record<string, unknown>>, total?: number };
export type RailEl = HTMLElement & { __tid?: number, __docs?: DocList, __pieces?: AttachmentList | null,
   __travaux?: DocLine[], __jumpDocs?: HTMLElement | null };
export type CounterEntry = { news: unknown, seen_at: string | null, state: string | null,
   comment: string | null, filed_at: string | null, audience: string | null,
   pinned_at: string | null, pinned_by: string | null };
export type FeedbackEntry = { texte: string, erreur?: boolean, annuler?: () => Promise<void>, key?: string };

const FRESH_NEW_MS = 4000;
const READ_WAITING_MS = 1500;
const BACK_MS = 8000;

let newOne: { tid: number | null, map: Map<number, CounterEntry>, le: number, seq: number, fait: boolean } = { tid: null, map: new Map(), le: 0, seq: 0, fait: false };
const actionsList: Map<string, { t: number, poser: (before: Partial<CounterEntry>) => Partial<CounterEntry> }> = new Map();
const feedback: Map<number, FeedbackEntry> = new Map();
const expanding = new Set();
const filedExpanding = new Set();

function openDocLayer(tid: number, ref: string | null | undefined) {
  if (!ref || !validRef(ref)) return;
  navigate(layerPath(tid, ref));
}

// Null on failure so last known list stays displayed.
export function readWorksRail(tid: number, opts?: Record<string, unknown>): Promise<DocLine[] | null> {
  return api('GET', `/api/v3/ui/threads/${tid}/decks?limit=200&drafts=true`, undefined, opts)
    .then((r) => (r && r.items) || [], () => null);
}

function visitKey(tid: number, id: number): string { return `${tid}:${id}`; }

function entryOf(it: Record<string, unknown>): CounterEntry {
  return {
    news: whatsNewLabel(it.news) ? it.news : null,
    seen_at: ((it.seen_at || null) as string | null),
    state: ((it.state || null) as string | null),
    comment: ((it.comment || null) as string | null),
    filed_at: ((it.filed_at || null) as string | null),
    audience: ((it.audience || null) as string | null),
    pinned_at: ((it.pinned_at || null) as string | null),
    pinned_by: ((it.pinned_by || null) as string | null),
  };
}

export async function readCounters(tid: number, gone: number): Promise<Map<number, CounterEntry>> {
  const map: Map<number, CounterEntry> = new Map();
  let after = '';
  for (let page = 0; page < 4; page++) {
    const r = await api('GET', countersPath(tid, after));
    for (const it of (r && r.items) || []) {
      if (!it || it.thread_id !== tid) continue;
      const g = actionsList.get(visitKey(tid, it.id));
      if (g && g.t >= gone) {
        map.set(it.id, (g.poser(entryOf(it)) as CounterEntry));
        continue;
      }
      if (g) actionsList.delete(visitKey(tid, it.id));
      map.set(it.id, entryOf(it));
    }
    if (!r || !r.has_more || !r.next_cursor) break;
    after = r.next_cursor;
  }
  return map;
}

function requestWhatsNew(rail: RailEl, tid: number) {
  if (newOne.tid === tid && Date.now() - newOne.le < FRESH_NEW_MS) return;
  const seq = ++newOne.seq;
  const gone = Date.now();
  if (newOne.tid !== tid) {
    newOne.map = new Map();
    newOne.fait = false;
    setTimeout(() => {
      if (newOne.tid !== tid || newOne.fait || !rail.isConnected) return;
      newOne.fait = true;
      setDocuments(rail, tid, rail.__docs, rail.__pieces, rail.__travaux);
    }, READ_WAITING_MS);
  }
  newOne.le = gone;
  newOne.tid = tid;
  readCounters(tid, gone).then((map) => {
    if (seq !== newOne.seq || !rail.isConnected) return;
    newOne = { tid, map, le: Date.now(), seq, fait: true };
    setDocuments(rail, tid, rail.__docs, rail.__pieces, rail.__travaux);
  }, () => {
    if (seq !== newOne.seq) return;
    newOne.le = 0;
    if (newOne.fait) return;
    newOne.fait = true;
    if (rail.isConnected) setDocuments(rail, tid, rail.__docs, rail.__pieces, rail.__travaux);
  });
}

function knownReadings(tid: number, lines: DocLine[]): boolean {
  return (newOne.tid === tid && newOne.fait) || !lines.some((l) => lineNature(l) === 'read' && !l.seen_at);
}

function repose(tid: number) {
  const rail = ($('.thread-rail') as RailEl | null);
  if (rail && rail.isConnected && rail.__tid === tid) {
    setDocuments(rail, tid, rail.__docs, rail.__pieces, rail.__travaux);
  }
}

function recordAction(tid: number, docId: number, putDown: (before: Partial<CounterEntry>) => Partial<CounterEntry>, t: number = Date.now()) {
  actionsList.set(visitKey(tid, docId), { t, poser: putDown });
  if (newOne.tid === tid) {
    newOne.map.set(docId, (putDown(newOne.map.get(docId) || {}) as CounterEntry));
    newOne.le = 0;
  }
  repose(tid);
}

// A visit or a filing moves the document: the panel reads its state again and guesses nothing.
export function recordVisitDocument(tid: number, _docId: number) {
  newOne.le = 0;
  rereadList(tid);
}

export function recordStateDocument(tid: number, _docId: number, _change: Record<string, unknown>) {
  newOne.le = 0;
  rereadList(tid);
}

let rereads = 0;

async function rereadList(tid: number) {
  const rail = ($('.thread-rail') as RailEl | null);
  if (!rail || rail.__tid !== tid) return;
  const seq = ++rereads;
  const [decks, counters] = await Promise.all([
    readWorksRail(tid),
    readCounters(tid, Date.now()).catch(() => null),
  ]);
  if (seq !== rereads || rail.__tid !== tid) return;
  if (decks) rail.__travaux = decks;
  if (counters) newOne = { tid, map: counters, le: Date.now(), seq: newOne.seq + 1, fait: true };
  repose(tid);
}

export function recordPinDocument(tid: number, docId: number, pin: string | null | undefined, byPin: string | null = null) {
  const rail = ($('.thread-rail') as RailEl | null);
  if (rail && rail.__tid === tid && Array.isArray(rail.__travaux)) {
    rail.__travaux = rail.__travaux.map((d) => (
      d && d.id === docId ? { ...d, pinned_at: pin || null, pinned_by: byPin || null } : d));
  }
  recordAction(tid, docId, (before) => ({ ...before, pinned_at: pin || null, pinned_by: byPin || null }));
}

function setBack(tid: number, r: FeedbackEntry) {
  const key = `${Date.now()}`;
  feedback.set(tid, { ...r, key });
  repose(tid);
  setTimeout(() => {
    const x = feedback.get(tid);
    if (x && x.key === key) { feedback.delete(tid); repose(tid); }
  }, BACK_MS);
}

async function togglePinLine(tid: number, l: DocLine, after: (() => void) | null = null) {
  if (!l || l.archived_at) return;
  const action = l.pinned_at ? 'unpin' : 'pin';
  let update;
  try {
    update = await api('POST', pinPath(tid, l.genre, l.id, action));
  } catch (e) {
    setBack(tid, { texte: tp('docs.pin_failed'), erreur: true });
    return;
  }
  const pin = update && 'pinned_at' in update ? update.pinned_at : (action === 'pin' ? new Date().toISOString() : null);
  const byPin = update && 'pinned_by' in update ? update.pinned_by : null;
  if (l.genre === 'travail') {
    if (l.id != null) recordPinDocument(tid, l.id, pin, byPin);
  } else {
    const rail = ($('.thread-rail') as RailEl | null);
    if (rail && rail.__tid === tid && rail.__docs && Array.isArray(rail.__docs.items)) {
      rail.__docs = {
        ...rail.__docs,
        items: rail.__docs.items.map((d) => (
          d && d.id === l.id ? { ...d, pinned_at: pin, pinned_by: byPin } : d)),
      };
    }
    if (update && update.deck_id) recordPinDocument(tid, update.deck_id, pin, byPin);
    else repose(tid);
  }
  if (after) after();
}

function withWhatsNew(lines: DocLine[], tid: number): DocLine[] {
  if (newOne.tid !== tid || !newOne.map.size) return lines;
  return lines.map((l) => {
    if (!l || l.genre !== 'travail' || l.id == null) return l;
    const n = newOne.map.get(l.id);
    if (!n) return l;
    const out: DocLine = { ...l, seen_at: n.seen_at, state: n.state, comment: n.comment || null, filed_at: n.filed_at || null };
    if (n.audience) out.audience = n.audience;
    if (n.news) out.news = n.news;
    if ('pinned_at' in n) {
      out.pinned_at = n.pinned_at || null;
      out.pinned_by = n.pinned_by || null;
    }
    return out;
  });
}

async function fileLines(tid: number, lines: DocLine[]) {
  const ls = lines.filter((l) => l && l.genre === 'travail' && l.id != null);
  if (!ls.length) return;
  const ids = ls.map((l) => (l.id as number));
  try {
    await api('POST', listPath('file'), { ids });
  } catch (e) {
    setBack(tid, { texte: tp('docs.file_failed'), erreur: true });
    return;
  }
  await rereadList(tid);
  setBack(tid, {
    texte: filingFeedback(ls.map((l) => l.title)),
    annuler: async () => {
      feedback.delete(tid);
      try {
        await api('POST', listPath('unfile'), { ids });
      } catch (e) {
        setBack(tid, { texte: tp('docs.undo_failed'), erreur: true });
        return;
      }
      await rereadList(tid);
    },
  });
}

function documentLine(tid: number, l: DocLine, summary: { total?: number } | undefined, group: 'pour' | 'epingle' | 'note' | 'range' | 'prep' = 'pour', file: ((ls: DocLine[]) => void) | null = null, togglePin: ((l: DocLine) => void) | null = null): HTMLElement {
  const decide = lineNature(l) === 'decide';
  const pinValue = group === 'epingle' || !!l.pinned_at;
  const isFiled = isFiledLine(l);
  const fresh = isNew(l) ? '' : whatsNewLabel(l.news);
  const newItem = (group === 'pour' || (group === 'epingle' && !isNote(l) && !isFiled)) && isNew(l);
  const count = summary ? (summary.total || 0) : 0;
  const doc = !decide;
  const whenAt = filedDate(l);
  const rawHead = group === 'prep' ? '' : group === 'note' ? tp('docs.state_note')
    : group === 'range' ? `${filedWord(l)}${whenAt ? ` · ${when(whenAt)}` : ''}`
      : group === 'epingle' ? (isFiled ? filedWord(l) : isNote(l) ? tp('docs.state_note') : stateWord(l))
        : stateWord(l);
  const head = (fresh && rawHead === tp('docs.state_modifie')) ? '' : rawHead;
  const account = [head, group !== 'range' && (decide || count) ? lineAccount(l, count) : null,
    authorName(l.author)].filter(Boolean).join(' · ');
  const timestamp = group === 'range' ? null
    : ((group === 'pour' || group === 'epingle') ? timeDateWhen(l.created_at) : when(l.created_at));
  const base = lineHelp(l);
  const modifiedPillInTitle = group !== 'range' && group !== 'epingle' && !!fresh;
  const modifiedTagInMeta = group === 'epingle' && !!fresh;
  const line = h('button', {
    class: `doc-l doc-${l.genre}${doc ? ' lire' : ''}${newItem ? ' neuf' : ''}${group === 'range' ? ' row-line' : ''}${pinValue ? ' epinglee' : ''}`,
    type: 'button',
    title: fresh ? `${base} — ${fresh}` : base,
    onclick: () => openDocLayer(tid, l.key),
  },
  (group === 'pour' || (group === 'epingle' && newItem)) ? h('span', { class: 'doc-l-pt', 'aria-label': newItem ? tp('docs.state_nouveau') : null }) : null,
  h('span', { class: 'doc-l-ic', 'aria-hidden': 'true' },
    icon(doc ? 'texte' : 'blocs', '15')),
  h('span', { class: 'doc-l-n' },
    h('span', { class: 'doc-l-t' }, h('b', { text: l.title }),
      (group === 'pour' || group === 'epingle') && decide ? h('span', { class: `doc-sign ${signClass(l)}`, text: sign(l) }) : null,
      modifiedPillInTitle ? h('span', { class: 'doc-sign modifie', text: tp('docs.state_modifie'), title: fresh }) : null),
    h('span', { class: 'doc-l-m' },
      modifiedTagInMeta ? h('span', { class: 'doc-l-mod', text: tp('docs.state_modifie'), title: fresh }) : null,
      h('span', { class: 'doc-l-m-txt', text: account }),
      timestamp ? h('span', { class: 'doc-l-m-dt', text: timestamp }) : null,
      group === 'epingle' ? originSign(l, false) : null)));
  const actions: HTMLElement[] = [];
  if (togglePin && !l.archived_at && group !== 'prep') {
    const pin = h('button', {
      class: `doc-l-pin${pinValue ? ' on' : ''}`,
      type: 'button',
      'aria-pressed': String(pinValue),
      title: pinValue ? tp('docs.pin_on_tip') : tp('docs.pin_off_tip'),
      'aria-label': tp(pinValue ? 'docs.unpin_aria' : 'docs.pin_aria', { titre: l.title }),
    },
    pinIcon(pinValue, 13));
    pin.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); togglePin(l); });
    actions.push(pin);
  }
  if (group === 'pour' && file && l.genre === 'travail') {
    const checked = h('button', {
      class: 'doc-l-ok',
      type: 'button',
      title: fileAwayHelp(l),
      'aria-label': tp(decide ? 'docs.file_no_reply_aria' : 'docs.file_aria', { titre: l.title }),
      text: '✓',
    });
    checked.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); file([l]); });
    actions.push(checked);
  }
  if (!actions.length) return line;
  return h('div', { class: `doc-l-r${group === 'epingle' ? ' pin-r' : ''}` }, line, ...actions);
}

function buildDocumentsCard({
  rail, tid, docList, attachments, decks, lines, cl, summaries, nbFiles, back, expanded, filedOpen, sig,
}: {
  rail: RailEl;
  tid: number;
  docList: DocList;
  attachments: AttachmentList | null;
  decks: DocLine[];
  lines: DocLine[];
  cl: ReturnType<typeof classifyCard>;
  summaries: Map<string, { total?: number }>;
  nbFiles: number;
  back: FeedbackEntry | null;
  expanded: boolean;
  filedOpen: boolean;
  sig: string;
}): HTMLElement {
  const file = (ls: DocLine[]) => fileLines(tid, ls);
  const togglePin = (l: DocLine) => togglePinLine(tid, l);
  const line = (l: DocLine, group: 'pour' | 'epingle' | 'note' | 'range' | 'prep') => documentLine(tid, l, summaries && l.key ? summaries.get(String(l.key)) : undefined, group, file, togglePin);
  const card = documentsCard(cl.pourToi);
  const shown = expanded ? cl.pourToi : card.montrees;
  const allOnes = cl.pourToi.filter((l: DocLine) => l && l.genre === 'travail');
  const newOnes = newOnesLabel(cl.nouveaux);
  const fileAll = allOnes.length > 1 ? h('button', {
    class: 'doc-all', type: 'button', text: tp('docs.card_file_all'),
    title: tp('docs.file_all_tip', { n: allOnes.length }), onclick: () => fileLines(tid, allOnes),
  }) : null;
  const backLine = back ? h('div', { class: `doc-back${back.erreur ? ' err' : ''}`, role: back.erreur ? 'alert' : 'status' },
    h('span', { text: back.texte }),
    back.annuler ? h('button', { class: 'doc-back-b', type: 'button', text: tp('common.cancel'), onclick: back.annuler }) : null) : null;
  const pinsBlock = cl.epingles.length ? h('div', {
    class: `doc-sec-pins${(shown.length || back) ? ' with-suite' : ''}`,
    role: 'region', 'aria-label': tp('docs.pinned_region'),
  },
  h('div', { class: 'section-title doc-head doc-head-pins', title: tp('docs.card_pinned_tip') },
    pinIcon(true, 12), h('span', { text: tp('docs.card_pinned', { n: cl.epingles.length }) })),
  cl.epingles.map((l: DocLine) => line(l, 'epingle'))) : null;
  const filedFold = cl.ranges.length ? h('div', {
    class: 'doc-sec-filed', role: 'region', 'aria-label': tp('docs.card_filed', { n: cl.ranges.length }),
  },
  h('button', {
    class: 'doc-others doc-filed-toggle', type: 'button', 'aria-expanded': String(filedOpen),
    title: filedOpen ? tp('docs.collapse_list') : tp('docs.card_filed_tip'),
    text: `${filedOpen ? '▾' : '▸'} ${tp('docs.card_filed', { n: cl.ranges.length })}`,
    onclick: () => {
      if (filedExpanding.has(tid)) filedExpanding.delete(tid); else filedExpanding.add(tid);
      setDocuments(rail, tid, docList, attachments, decks);
    },
  }),
  filedOpen ? cl.ranges.map((l: DocLine) => line(l, 'range')) : null) : null;
  const btnDocs = lines.length ? h('button', {
    class: 'doc-footer-btn', type: 'button', title: tp('docs.open_all_tip'),
    onclick: () => openDocLayer(tid, 'docs'),
  }, icon('blocs', '14'), h('span', { text: tp('docs.card_all', { n: lines.length }) }),
  h('span', { class: 'doc-fich-v', 'aria-hidden': 'true', text: '›' })) : null;
  const attachmentBtn = nbFiles ? h('button', {
    class: 'doc-footer-btn', type: 'button', title: tp('docs.open_files_tip'),
    'aria-label': attachmentsLabel(nbFiles), onclick: () => openDocLayer(tid, 'files'),
  }, icon('fichier', '14'), h('span', { text: tp('docs.card_files', { n: nbFiles }) }),
  h('span', { class: 'doc-fich-v', 'aria-hidden': 'true', text: '›' })) : null;
  return h('div', { class: 'thread-docs card', dataset: { sig }, 'aria-label': tp('docs.card_region') },
    pinsBlock,
    (shown.length || back) ? h('div', { class: 'section-title doc-head' },
      h('span', { text: tp('docs.card_mine') }), newOnes ? h('span', { class: 'doc-new-ones', text: newOnes }) : null,
      h('span', { class: 'pt-fill' }), fileAll) : null,
    backLine,
    shown.map((l: DocLine) => line(l, 'pour')),
    card.others > 0 ? h('button', {
      class: 'doc-others', type: 'button', text: expanded ? tp('docs.card_less') : othersLabel(card.others),
      title: expanded ? tp('docs.collapse_list') : tp('docs.show_all_pending'),
      onclick: () => {
        if (expanding.has(tid)) expanding.delete(tid); else expanding.add(tid);
        setDocuments(rail, tid, docList, attachments, decks);
      },
    }) : null,
    cl.preparing.length ? h('div', { class: 'doc-sec-prep' },
      h('div', { class: 'section-title doc-head' }, h('span', { text: tp('docs.tour_preparation') })),
      cl.preparing.map((l: DocLine) => line(l, 'prep'))) : null,
    filedFold,
    (btnDocs || attachmentBtn) ? h('div', { class: `doc-footer-duo${!cl.epingles.length && !cl.preparing.length && !shown.length && !back ? ' alone' : ''}` }, btnDocs, attachmentBtn) : null);
}

export function setDocuments(rail: RailEl, tid: number, docList: DocList | null | undefined, attachments: AttachmentList | null | undefined, decks: DocLine[] | null | undefined) {
  if (docList) rail.__docs = docList;
  else docList = rail.__docs || { items: [] };
  if (attachments) rail.__pieces = attachments;
  else attachments = rail.__pieces || null;
  if (decks) rail.__travaux = decks;
  else decks = rail.__travaux || [];
  const unified = listFromDeck(decks);
  const lines = (
    withWhatsNew(linkOldOnes(merge(docList.items, null, decks), unified ? docList.items : null), tid) as DocLine[]
  );
  rail.__tid = tid;
  refreshPillsDocuments(tid, lines);
  requestWhatsNew(rail, tid);
  const cl = classifyCard(lines);
  const nbFiles = (attachments && attachments.total) || 0;
  recordImages(tid, ((attachments && attachments.items) || []).map((p) => ({ ...p, auteur: p.author })));
  const totalDocs = unified ? decks.length : (docList.total || 0) + decks.length;
  const summaries = remarkSummaries(lines);
  const jump = rail.__jumpDocs;
  if (jump) {
    const lib = jumpLabel(lines.length, nbFiles, knownReadings(tid, lines) ? cl.pourToi.length : 0);
    jump.hidden = !lib;
    if (lib && jump.textContent !== lib) jump.textContent = lib;
  }
  const back = feedback.get(tid) || null;
  const expanded = expanding.has(tid);
  const filedOpen = filedExpanding.has(tid);
  const sig = [
    cardSignature(lines),
    lines.map((l) => (summaries.get(String(l.key)) || {}).total || 0).join(','),
    lines.map((l) => whatsNewLabel(l.news)).join(','),
    expanded ? '1' : '0', filedOpen ? 'f1' : 'f0', cl.ranges.length, totalDocs, nbFiles, back ? back.key : '',
  ].join('|');
  const attachmentOld = $('.thread-attachment', rail);
  if (attachmentOld) attachmentOld.remove();
  const old = $('.thread-docs', rail);
  if (old && old.dataset.sig === sig) return;
  if (!lines.length && !nbFiles) { if (old) old.remove(); return; }
  if (!old && lines.length && !knownReadings(tid, lines)) return;
  const block = buildDocumentsCard({
    rail, tid, docList, attachments, decks, lines, cl, summaries, nbFiles, back, expanded, filedOpen, sig,
  });
  if (old) old.replaceWith(block);
  else rail.insertBefore(block, $('.thread-people', rail));
}

export async function loadViewDocsThread(tid: number, refresh: (() => void) | null = null) {
  const [docList, decks, counters] = await Promise.all([
    api('GET', `/api/v3/threads/${tid}/documents?limit=200&order=recent`),
    readWorksRail(tid),
    readCounters(tid, Date.now()).catch(() => new Map()),
  ]);
  if (counters && counters.size) newOne = { tid, map: counters, le: Date.now(), seq: newOne.seq, fait: true };
  const unified = listFromDeck(decks || []);
  const lines = (withWhatsNew(
    linkOldOnes(merge((docList && docList.items) || [], null, decks || []), unified ? (docList && docList.items) : null),
    tid,
  ) as DocLine[]);
  const cl = classifyCard(lines);
  const summaries = remarkSummaries(lines);
  const file = async (ls: DocLine[]) => { await fileLines(tid, ls); if (refresh) refresh(); };
  const togglePin = (l: DocLine) => togglePinLine(tid, l, refresh);
  const render = (l: DocLine, group: 'pour' | 'epingle' | 'note' | 'range' | 'prep') => documentLine(tid, l, summaries && l.key ? summaries.get(String(l.key)) : undefined, group, file, togglePin);
  return { cl, total: lines.length, rendre: render, summaries, file, togglePin };
}
