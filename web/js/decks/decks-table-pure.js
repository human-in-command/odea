// @ts-check
/*
 * Odea v2 — decks-table-pure.js: panels that share their choices, shown as one table. The
 * grouping, what a row says, and what "Follow the recommendations" would set. No DOM.
 */

import { isCard, isContent, isToReview, cardTitle, isUntitledDiagram, lines } from './decks-blocks-pure.js';
import { blockChoices } from './decks-choices-pure.js';
import { textPreview } from './decks-review-pure.js';
import { recommendedKey } from './decks-answer-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */
/** @typedef {{ ids: number[], choices: DeckChoice[] }} TableGroup */

/** From this many panels in a row with the same choices, they are one table. */
export const TABLE_MIN = 3;

/** @param {DeckBlock} b @returns {DeckChoice[]} */
const choicesOf = (b) => blockChoices(/** @type {Parameters<typeof blockChoices>[0]} */ (b));

/**
 * The tables of a deck, by panel. Read on all the blocks, not on a filtered view: deciding a
 * row never dissolves its table. A heading, a section, an archived panel or a panel with
 * other choices (or none) ends the run.
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, TableGroup>}
 */
export function tableGroups(blocks) {
  /** @type {Map<number, TableGroup>} */
  const out = new Map();
  /** @type {TableGroup} */
  let run = { ids: [], choices: [] };
  let runKey = '';
  const close = () => {
    if (run.ids.length >= TABLE_MIN) for (const id of run.ids) out.set(id, run);
    run = { ids: [], choices: [] };
    runKey = '';
  };
  for (const b of blocks || []) {
    if (isContent(b)) continue; // a content belongs to the panel that opens it
    const choices = isCard(b) ? choicesOf(b) : [];
    if (!choices.length) { close(); continue; }
    const key = JSON.stringify(choices.map((c) => [c.key, c.label, !!c.resumes]));
    if (key !== runKey) { close(); runKey = key; run.choices = choices; }
    run.ids.push(b.id);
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
 * What a row says of its panel: its title and its first line.
 * @param {DeckBlock} b
 * @returns {{ title: string, line: string }}
 */
export function rowText(b) {
  if (b.type === 'attachment') {
    const name = b.caption || (b.attachment && b.attachment.name) || `#${b.id}`;
    return { title: String(name), line: '' };
  }
  const l = lines(b).filter((x) => x.trim());
  if (isUntitledDiagram(b)) return { title: tp('te.diagram'), line: '' };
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
