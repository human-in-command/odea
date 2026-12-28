// @ts-check

import { asksDecision, isCard, isHeader, sections } from '../decks/decks-blocks-pure.ts';
import { blockChoices, statusLabel } from '../decks/decks-choices-pure.ts';
import { attachmentKind } from '../decks/decks-attachments-pure.ts';
import { isReading } from '../documents/all-documents-basics-pure.ts';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiDeckInboxItemJSON & { project_name?: string | null }} Deck */

export const DECK_PANELS_SHOWN = 12;
export const DECK_THUMBS_SHOWN = 9;
/** @typedef {import('../decks/decks-blocks-pure.ts').DeckBlock} DeckBlock */

/**
 * Negative request_id avoids colliding with real question request_ids in the pile.
 * @typedef {{ request_id: number, created_at: string, thread_id: number, thread_subject: string, deck: Deck }} DeckEntry
 */

/**
 * @param {Deck} d
 * @returns {boolean}
 */
export function asksHuman(d) { return d.reader?.state === 'to_answer'; }

/** @param {object | null | undefined} read */
const decksOf = (read) => /** @type {{ decks?: Deck[] | null }} */ (read || {}).decks || [];

/**
 * @param {object | null | undefined} read
 * @returns {DeckEntry[]}
 */
export function deckEntries(read) {
  return decksOf(read).filter(asksHuman)
    .map((d) => ({ request_id: -d.id, created_at: d.ready_at || d.created_at,
      thread_id: d.thread_id, thread_subject: d.thread_subject, deck: d }));
}

/**
 * @param {object | null | undefined} read
 * @returns {Deck[]}
 */
export function plainDecks(read) { return decksOf(read).filter((d) => d.reader?.state === 'to_read'); }

/**
 * @param {Deck} d
 * @returns {string}
 */
export function deckKindKey(d) { return isReading(d.nature) ? 'docs.w_doc_Nom' : 'pt.deck_pill'; }

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {DeckBlock[]}
 */
const panelBlocks = (blocks) => (blocks || []).filter((b) => !!b && !isHeader(b) && !b.archived);

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {number}
 */
export function deckBoardCount(blocks) { return sections(panelBlocks(blocks), isCard).length; }

/**
 * @param {DeckBlock | null} head the block that opens a panel
 * @returns {number} its choices: the options of its decision, or 0 when it asks none
 */
const choicesOf = (head) => (head && asksDecision(head) ? ((head.choices && head.choices.length) || 1) : 0);

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, { panel: number, caption: string }>} panel number and caption of each image, by attachment id
 */
export function deckImageMarks(blocks) {
  const numbers = new Map();
  sections(panelBlocks(blocks), isCard).forEach((g, i) => { if (g.head) numbers.set(g.head.id, i + 1); });
  const marks = new Map();
  for (const b of blocks || []) {
    const id = b && attachmentKind(b) === 'image' ? /** @type {any} */ (b).attachment.id : null;
    const panel = id == null ? undefined : numbers.get(b.panel != null ? b.panel : b.id);
    if (panel && !marks.has(id)) marks.set(id, { panel, caption: (b.caption || '').trim() });
  }
  return marks;
}

/**
 * @param {number[]} ids
 * @returns {{ ids: number[], more: number }} the images the card shows, and how many are left
 */
export function thumbWindow(ids) {
  return ids.length > DECK_THUMBS_SHOWN
    ? { ids: ids.slice(0, DECK_THUMBS_SHOWN - 1), more: ids.length - (DECK_THUMBS_SHOWN - 1) }
    : { ids, more: 0 };
}

/**
 * @param {Deck} d
 * @returns {number[]} the images the server announces for the card's previews
 */
export function deckPreviewIds(d) {
  return Array.isArray(d.preview_attachment_ids) ? d.preview_attachment_ids.filter((id) => Number.isInteger(id) && id > 0) : [];
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {number[]} the ids of the live images of the document, in order, without repeats
 */
export function deckBlockImageIds(blocks) {
  /** @type {number[]} */
  const ids = [];
  for (const b of blocks || []) {
    const id = attachmentKind(b) === 'image' ? /** @type {any} */ (b).attachment.id : null;
    if (id != null && !ids.includes(id)) ids.push(id);
  }
  return ids;
}

/**
 * @param {Deck} d
 * @returns {string} the start of the document, as the server gives it
 */
export function deckExcerpt(d) { return typeof d.excerpt === 'string' ? d.excerpt.trim() : ''; }

/**
 * @param {{ title: string, head: DeckBlock | null, blocks: DeckBlock[] }} section
 * @param {readonly (DeckBlock | null | undefined)[]} [members]
 * @returns {string}
 */
function panelTitle(section, members = section.blocks) {
  if (section.title) return section.title;
  const list = [section.head, ...members];
  for (const b of list) {
    if (!b) continue;
    const cap = String(/** @type {{ caption?: unknown }} */ (b).caption || '').replace(/\s+/g, ' ').trim();
    if (cap) return cap;
  }
  for (const b of list) {
    if (!b) continue;
    const name = String(/** @type {{ attachment?: { name?: unknown } | null }} */ (b).attachment?.name || '').trim();
    if (name) return name;
  }
  return '';
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {{ panels: { title: string, choices: number }[], more: number }}
 */
export function deckPanels(blocks) {
  const all = sections(panelBlocks(blocks), isCard).map((s) => ({ title: panelTitle(s), choices: choicesOf(s.head) }));
  return all.length > DECK_PANELS_SHOWN
    ? { panels: all.slice(0, DECK_PANELS_SHOWN), more: all.length - DECK_PANELS_SHOWN }
    : { panels: all, more: 0 };
}

/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {{ id: number, number: number, title: string, excerpt: string, choices: number, verdict: string, imageIds: number[] }[]}
 */
export function deckRichPanels(blocks) {
  const all = (blocks || []).filter((b) => !!b && !b.archived);
  return sections(panelBlocks(all), isCard).map((s, i) => {
    const headId = s.head ? s.head.id : null;
    const members = headId == null ? s.blocks
      : [s.head, ...all.filter((b) => b !== s.head && b.panel === headId)];
    const parts = [];
    /** @type {number[]} */
    const imageIds = [];
    for (const b of members) {
      if (!b) continue;
      if (attachmentKind(b) === 'image') {
        const aid = Number(/** @type {any} */ (b).attachment?.id);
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

/**
 * @param {Deck} d
 * @returns {string}
 */
export function deckSignature(d) {
  return JSON.stringify([d.id, d.thread_id, d.title, d.round, d.ready_at, d.decisions, d.author, d.thread_subject,
    d.context_projects || null, d.color_slot ?? null, d.color_hex || null,
    d.reader?.state, d.reader?.remaining, d.reader?.unread]);
}
