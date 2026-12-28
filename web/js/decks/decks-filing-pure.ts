
import { tp } from '../i18n/i18n-pure.ts';
import { swiped } from './decks-choices-pure.ts';
import { HEADER_MAX, isContent, isLiveSection, isSection, sections } from './decks-blocks-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;

export type MoveTarget = { after: number, label: string, current: boolean };

export type DepositMove = { after: number, with_blocks?: boolean };

export type FilingFailure = { status?: number, message?: string, body?: { error?: string, why?: string } | null } | null | undefined;

export const SECTION_TITLE_MAX = 200;


export const SECTION_DESCRIPTION_MAX = HEADER_MAX;


export function sectionContent(title: unknown, description: unknown): { content: string } | { error: string } {
  const t = String(title || '').replace(/\s+/g, ' ').trim();
  const d = String(description || '').replace(/\r\n?/g, '\n').trim();
  if (!t) return { error: tp('trv.sec_title_missing') };
  if (t.length > SECTION_TITLE_MAX) return { error: tp('trv.sec_title_long', { n: t.length, max: SECTION_TITLE_MAX }) };
  if (d.length > SECTION_DESCRIPTION_MAX) {
    return { error: tp('trv.sec_desc_long', { n: d.length, max: SECTION_DESCRIPTION_MAX }) };
  }
  return { content: d ? `${t}\n${d}` : t };
}


export function afterForSection(blocks: DeckBlock[] | null | undefined, id: number | null | undefined): number {
  const aliveList = (blocks || []).filter((b) => !b.archived).map((b) => b.id);
  const i = id == null ? -1 : aliveList.indexOf(id);
  if (i < 0) return aliveList.length ? aliveList[aliveList.length - 1] : 0;
  return i === 0 ? 0 : aliveList[i - 1];
}


export function sectionBlocks(blocks: DeckBlock[] | null | undefined, id: number): DeckBlock[] {
  const l = blocks || [];
  const i = l.findIndex((b) => b.id === id);
  if (i < 0 || !isLiveSection(l[i])) return [];
  const out: DeckBlock[] = [];
  for (let k = i + 1; k < l.length && !isLiveSection(l[k]); k++) if (!isContent(l[k])) out.push(l[k]);
  return out;
}


export function targetsList(blocks: DeckBlock[] | null | undefined, id: number, withBlocks: boolean, nameIt: (b: DeckBlock) => string = (b) => `#${b.id}`): MoveTarget[] {
  const aliveList = (blocks || []).filter((b) => !b.archived);
  if (withBlocks) {
    const secs = aliveList.filter(isSection);
    const i = secs.findIndex((s) => s.id === id);
    const out: MoveTarget[] = [{ after: 0, label: tp('trv.move_top_sec'), current: i === 0 }];
    secs.forEach((s, k) => {
      if (s.id !== id) out.push({ after: s.id, label: tp('trv.move_after_sec_blocks', { nom: nameIt(s) }), current: k === i - 1 });
    });
    return out;
  }
  const found = aliveList.find((b) => b.id === id);
  const panel = found ? found.panel : undefined;
  const places = aliveList.filter((b) => (panel != null ? b.id === panel || b.panel === panel : !isContent(b)));
  const i = places.findIndex((b) => b.id === id);
  const out: MoveTarget[] = panel != null ? [] : [{ after: 0, label: tp('trv.move_top_deck'), current: i === 0 }];
  places.forEach((b, k) => {
    if (b.id === id) return;
    const name = isSection(b) ? tp('trv.the_section', { nom: nameIt(b) }) : `#${b.id} · ${nameIt(b)}`;
    out.push({ after: b.id, label: tp('trv.move_after', { nom: name }), current: k === i - 1 });
  });
  return out;
}


export function depositMove(swiped: { id: number, section?: boolean } | null | undefined, target: { id: number, section?: boolean } | null | undefined): DepositMove | null {
  if (!swiped || !target || swiped.id === target.id) return null;
  if (swiped.section) return target.section ? { after: target.id, with_blocks: true } : null;
  return { after: target.id };
}


export function moveBody(b: { version?: number }, after: number, withBlocks: boolean): { version?: number, after: number, with_blocks?: boolean } {
  return withBlocks ? { version: b.version, after, with_blocks: true } : { version: b.version, after };
}


export const movePath = (tid: string | number, id: string | number): string => `/api/v3/ui/threads/${tid}/blocks/${id}/move`;


export const sectionsPath = (tid: string | number, docId: string | number): string => `/api/v3/ui/threads/${tid}/decks/${docId}/sections`;


export function filingRefusal(e: FilingFailure): string {
  const b = (e && e.body) || {};
  if (e && e.status === 0) return tp('trv.err_no_reply');
  if (b.error === 'stale_version') return tp('trv.err_stale_reorder');
  if (b.error === 'secret_refuse') return tp('trv.err_sec_secret');
  if (b.error === 'thread_closed') return tp('trv.err_closed_reorder');
  if (b.error === 'document_archived') return tp('trv.err_archived_reorder');
  if (b.error === 'block_archived') return tp('trv.err_block_archived_move');
  if (e && (e.status === 404 || e.status === 405) && (!b.error || b.error === 'not_found' || b.error === 'method_not_allowed')) {
    return tp('trv.err_no_reorder_srv');
  }
  return b.why || (e && e.message) || tp('trv.err_action_failed');
}
