// @ts-check
/*
 * Odea v2 — decks-table-pure.js: panels that share their choices, shown as one table. The
 * grouping, what a row says, and what "Follow the recommendations" would set. No DOM.
 */

import { isCard, isContent, isToReview, cardTitle, isUntitledDiagram, lines } from './decks-blocks-pure.js';
import { blockChoices } from './decks-choices-pure.js';
import { textPreview, laidOutRows } from './decks-review-pure.js';
import { classifyDeckAttachment } from './decks-attachments-pure.js';
import { recommendedKey } from './decks-answer-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */
/** @typedef {{ ids: number[], choices: DeckChoice[] }} TableGroup */

/**
 * From this many panels in a row with the same choices, they are one table, provided the
 * author recommends a choice on at least one of them.
 */
export const TABLE_MIN = 3;

/** @param {DeckBlock} b @returns {DeckChoice[]} */
const choicesOf = (b) => blockChoices(/** @type {Parameters<typeof blockChoices>[0]} */ (b));

/** @param {DeckBlock} b an image block, or a text with a Markdown image */
const showsImage = (b) => (b.type === 'attachment'
  ? classifyDeckAttachment(b.attachment) === 'image'
  : /!\[[^\]]*\]\(/.test(String(b.content || '')));

/**
 * The panels a row cannot say: those that show an image, stand in a side-by-side row (its
 * first one included) or hold several contents.
 * @param {DeckBlock[]} blocks
 * @returns {Set<number>}
 */
function keptAsCards(blocks) {
  const out = new Set(blocks.filter(showsImage).map((b) => b.id));
  for (const row of laidOutRows(blocks, blocks)) {
    if (row.length > 1) for (const b of row) out.add(b.id);
  }
  for (const b of blocks) if (isContent(b) && !b.archived) out.add(/** @type {number} */ (b.panel));
  return out;
}

/**
 * The tables of a deck, by panel. Read on all the blocks, not on a filtered view: deciding a
 * row never dissolves its table. A heading, a section, an archived panel, a panel with other
 * choices (or none) or one that stays a card ({@link keptAsCards}) ends the run.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, TableGroup>}
 */
export function tableGroups(blocks) {
  /** @type {Map<number, TableGroup>} */
  const out = new Map();
  /** @type {TableGroup} */
  let run = { ids: [], choices: [] };
  let runKey = '';
  let advised = false; // the author recommends a choice on a panel of the run
  const close = () => {
    if (advised && run.ids.length >= TABLE_MIN) for (const id of run.ids) out.set(id, run);
    run = { ids: [], choices: [] };
    runKey = '';
    advised = false;
  };
  const cards = keptAsCards([...(blocks || [])]);
  for (const b of blocks || []) {
    if (isContent(b)) continue; // a content belongs to the panel that opens it
    const choices = isCard(b) && !cards.has(b.id) ? choicesOf(b) : [];
    if (!choices.length) { close(); continue; }
    const key = JSON.stringify(choices.map((c) => [c.key, c.label, !!c.resumes]));
    if (key !== runKey) { close(); runKey = key; run.choices = choices; }
    run.ids.push(b.id);
    if (recommendedKey(b)) advised = true;
  }
  close();
  return out;
}

/**
 * The blocks shown, cut into tables and the rest, in order.
 * @param {readonly DeckBlock[]} shown
 * @param {Map<number, TableGroup>} groups
 * @returns {{ group: TableGroup | null, blocks: DeckBlock[] }[]}
 */
export function tableSegments(shown, groups) {
  /** @type {{ group: TableGroup | null, blocks: DeckBlock[] }[]} */
  const out = [];
  for (const b of shown) {
    const group = groups.get(b.id) || null;
    const last = out[out.length - 1];
    if (last && last.group === group) last.blocks.push(b);
    else out.push({ group, blocks: [b] });
  }
  return out;
}

/** @param {string} text */
const plain = (text) => textPreview({ id: 0, content: text }).excerpt;

/**
 * The rank of each untitled diagram in the whole deck, counted from 1 in deck order. Read on
 * all the blocks, not on a filtered view, so a diagram keeps its rank whatever is shown.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, number>}
 */
export function diagramRanks(blocks) {
  /** @type {Map<number, number>} */
  const out = new Map();
  for (const b of blocks || []) {
    if (isUntitledDiagram(b)) out.set(b.id, out.size + 1);
  }
  return out;
}

/**
 * The name of an untitled diagram: its rank in the deck ("Diagramme 2"), else the plain word.
 * @param {number} [rank]
 * @returns {string}
 */
export function diagramName(rank) {
  return rank ? tp('te.diagram_n', { n: rank }) : tp('te.diagram');
}

/**
 * What a row says of its panel: its title and its first line. An untitled diagram says its
 * caption when it has one, else its rank in the deck ({@link diagramRanks}).
 * @param {DeckBlock} b
 * @param {number} [rank] the diagram's rank in the deck, when it is an untitled diagram
 * @returns {{ title: string, line: string }}
 */
export function rowText(b, rank) {
  if (b.type === 'attachment') {
    const name = b.caption || (b.attachment && b.attachment.name) || `#${b.id}`;
    return { title: String(name), line: '' };
  }
  const l = lines(b).filter((x) => x.trim());
  if (isUntitledDiagram(b)) {
    const caption = String(/** @type {{ caption?: unknown }} */ (b).caption || '').trim();
    if (caption) return { title: caption, line: '' };
    return { title: diagramName(rank), line: '' };
  }
  const title = cardTitle(b);
  if (title) return { title, line: plain(l[1] || '') };
  return { title: plain(l[0] || '') || `#${b.id}`, line: plain(l[1] || '') };
}

/**
 * How many panels of the table the author recommends each choice on; choices recommended
 * nowhere are left out.
 * @param {readonly DeckBlock[]} blocks
 * @param {readonly DeckChoice[]} choices
 * @returns {{ key: string, label: string, n: number }[]}
 */
export function recommendedCounts(blocks, choices) {
  const keys = blocks.map(recommendedKey);
  return choices.map((c) => ({ key: c.key, label: c.label, n: keys.filter((k) => k === c.key).length }))
    .filter((x) => x.n > 0);
}

/**
 * The verdicts "Follow the recommendations" sets: each row still to decide takes its
 * recommended choice. A row decided by hand, or answered by a remark, is left alone.
 * @param {readonly DeckBlock[]} blocks
 * @returns {{ block_id: number, status: string, version: number | undefined }[]}
 */
export function followVerdicts(blocks) {
  return blocks.flatMap((b) => {
    const status = recommendedKey(b);
    return status && isToReview(b) ? [{ block_id: b.id, status, version: b.version }] : [];
  });
}
