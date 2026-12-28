import { asksDecision, isCard, isHeader, sections } from '../decks/decks-blocks-pure.ts';
import { blockChoices, statusLabel } from '../decks/decks-choices-pure.ts';
import { attachmentKind } from '../decks/decks-attachments-pure.ts';
import { isReading } from '../documents/all-documents-basics-pure.ts';

export type Deck = import('../../../tests/front/types/api.generated.js').UiDeckInboxItemJSON & { project_name?: string | null };

export const DECK_PANELS_SHOWN = 12;
export const DECK_THUMBS_SHOWN = 9;
export type DeckBlock = import('../decks/decks-blocks-pure.ts').DeckBlock;

/** Negative request_id avoids colliding with real question request_ids in the pile. */
export type DeckEntry = { request_id: number, created_at: string, thread_id: number, thread_subject: string, deck: Deck };

export function asksHuman(d: Deck): boolean { return d.reader?.state === 'to_answer'; }

const decksOf = (read: object | null | undefined) => ((read || {}) as { decks?: Deck[] | null }).decks || [];

export function deckEntries(read: object | null | undefined): DeckEntry[] {
  return decksOf(read).filter(asksHuman)
    .map((d) => ({ request_id: -d.id, created_at: d.ready_at || d.created_at,
      thread_id: d.thread_id, thread_subject: d.thread_subject, deck: d }));
}

export function plainDecks(read: object | null | undefined): Deck[] { return decksOf(read).filter((d) => d.reader?.state === 'to_read'); }

export function deckKindKey(d: Deck): string { return isReading(d.nature) ? 'docs.w_doc_Nom' : 'pt.deck_pill'; }

const panelBlocks = (blocks: DeckBlock[] | null | undefined): DeckBlock[] => (blocks || []).filter((b) => !!b && !isHeader(b) && !b.archived);

export function deckBoardCount(blocks: DeckBlock[] | null | undefined): number { return sections(panelBlocks(blocks), isCard).length; }

const choicesOf = (head: DeckBlock | null): number => (head && asksDecision(head) ? ((head.choices && head.choices.length) || 1) : 0);

export function deckImageMarks(blocks: DeckBlock[] | null | undefined): Map<number, { panel: number, caption: string }> {
  const numbers = new Map();
  sections(panelBlocks(blocks), isCard).forEach((g, i) => { if (g.head) numbers.set(g.head.id, i + 1); });
  const marks = new Map();
  for (const b of blocks || []) {
    const id = b && attachmentKind(b) === 'image' ? (b as any).attachment.id : null;
    const panel = id == null ? undefined : numbers.get(b.panel != null ? b.panel : b.id);
    if (panel && !marks.has(id)) marks.set(id, { panel, caption: (b.caption || '').trim() });
  }
  return marks;
}

export function thumbWindow(ids: number[]): { ids: number[], more: number } {
  return ids.length > DECK_THUMBS_SHOWN
    ? { ids: ids.slice(0, DECK_THUMBS_SHOWN - 1), more: ids.length - (DECK_THUMBS_SHOWN - 1) }
    : { ids, more: 0 };
}

export function deckPreviewIds(d: Deck): number[] {
  return Array.isArray(d.preview_attachment_ids) ? d.preview_attachment_ids.filter((id) => Number.isInteger(id) && id > 0) : [];
}

export function deckBlockImageIds(blocks: DeckBlock[] | null | undefined): number[] {
  const ids: number[] = [];
  for (const b of blocks || []) {
    const id = attachmentKind(b) === 'image' ? (b as any).attachment.id : null;
    if (id != null && !ids.includes(id)) ids.push(id);
  }
  return ids;
}

export function deckExcerpt(d: Deck): string { return typeof d.excerpt === 'string' ? d.excerpt.trim() : ''; }

function panelTitle(section: { title: string, head: DeckBlock | null, blocks: DeckBlock[] }, members: readonly (DeckBlock | null | undefined)[] = section.blocks): string {
  if (section.title) return section.title;
  const list = [section.head, ...members];
  for (const b of list) {
    if (!b) continue;
    const cap = String((b as { caption?: unknown }).caption || '').replace(/\s+/g, ' ').trim();
    if (cap) return cap;
  }
  for (const b of list) {
    if (!b) continue;
    const name = String((b as { attachment?: { name?: unknown } | null }).attachment?.name || '').trim();
    if (name) return name;
  }
  return '';
}

export function deckPanels(blocks: DeckBlock[] | null | undefined): { panels: { title: string, choices: number }[], more: number } {
  const all = sections(panelBlocks(blocks), isCard).map((s) => ({ title: panelTitle(s), choices: choicesOf(s.head) }));
  return all.length > DECK_PANELS_SHOWN
    ? { panels: all.slice(0, DECK_PANELS_SHOWN), more: all.length - DECK_PANELS_SHOWN }
    : { panels: all, more: 0 };
}

export function deckRichPanels(blocks: DeckBlock[] | null | undefined): { id: number, number: number, title: string, excerpt: string, choices: number, verdict: string, imageIds: number[] }[] {
  const all = (blocks || []).filter((b) => !!b && !b.archived);
  return sections(panelBlocks(all), isCard).map((s, i) => {
    const headId = s.head ? s.head.id : null;
    const members = headId == null ? s.blocks
      : [s.head, ...all.filter((b) => b !== s.head && b.panel === headId)];
    const parts = [];
    const imageIds: number[] = [];
    for (const b of members) {
      if (!b) continue;
      if (attachmentKind(b) === 'image') {
        const aid = Number((b as any).attachment?.id);
        if (Number.isInteger(aid) && aid > 0 && !imageIds.includes(aid)) imageIds.push(aid);
      }
      const raw = String(b.content || b.description || '').trim();
      if (!raw) continue;
      const rawLines = raw.replace(/\r\n?/g, '\n').split('\n');
      const cleaned = (b === s.head && s.title && rawLines[0]?.replace(/^#+\s*/, '').trim().includes(s.title))
        ? rawLines.slice(1).join(' ').trim() : raw;
      if (cleaned) parts.push(cleaned);
    }
    const rawSt = s.head?.status || '';
    const verdict = rawSt && rawSt !== 'to_review' && rawSt !== 'open' ? statusLabel(rawSt, blockChoices(s.head)) : '';
    return {
      id: headId ?? i + 1,
      number: i + 1,
      title: panelTitle(s, members),
      excerpt: parts.join(' ').replace(/\s+/g, ' ').trim(),
      choices: choicesOf(s.head),
      verdict,
      imageIds: imageIds.slice(0, 4),
    };
  });
}

export function deckSignature(d: Deck): string {
  return JSON.stringify([d.id, d.thread_id, d.title, d.round, d.ready_at, d.decisions, d.author, d.thread_subject,
    d.context_projects || null, d.color_slot ?? null, d.color_hex || null,
    d.reader?.state, d.reader?.remaining, d.reader?.unread]);
}
