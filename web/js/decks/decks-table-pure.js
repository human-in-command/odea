// @ts-check

import { isCard, isContent, isToReview, cardTitle, isUntitledDiagram, lines } from './decks-blocks-pure.js';
import { blockChoices } from './decks-choices-pure.js';
import { textPreview, laidOutRows } from './decks-review-pure.js';
import { recommendedKey } from './decks-answer-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-choices-pure.js').DeckChoice} DeckChoice */
/** @typedef {{ ids: number[], choices: DeckChoice[] }} TableGroup */

export const TABLE_MIN = 3;

const ROW_LINE_MAX = 80;

/** @param {DeckBlock} b @returns {DeckChoice[]} */
const choicesOf = (b) => blockChoices(/** @type {Parameters<typeof blockChoices>[0]} */ (b));

/** @param {DeckBlock} b */
const showsMedia = (b) => b.type === 'attachment' || /!\[[^\]]*\]\(/.test(String(b.content || ''));

/**
 * @param {DeckBlock[]} blocks
 * @returns {Set<number>}
 */
function keptAsCards(blocks) {
  const out = new Set(blocks.filter(showsMedia).map((b) => b.id));
  for (const row of laidOutRows(blocks, blocks)) {
    if (row.length > 1) for (const b of row) out.add(b.id);
  }
  for (const b of blocks) if (isContent(b) && !b.archived) out.add(/** @type {number} */ (b.panel));
  return out;
}

// Group across all blocks (not filtered view) so deciding a row never dissolves its table.
/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {Map<number, TableGroup>}
 */
export function tableGroups(blocks) {
  /** @type {Map<number, TableGroup>} */
  const out = new Map();
  /** @type {TableGroup} */
  let run = { ids: [], choices: [] };
  let runKey = '';
  let advised = false;
  const close = () => {
    if (advised && run.ids.length >= TABLE_MIN) for (const id of run.ids) out.set(id, run);
    run = { ids: [], choices: [] };
    runKey = '';
    advised = false;
  };
  const cards = keptAsCards([...(blocks || [])]);
  for (const b of blocks || []) {
    if (isContent(b)) continue;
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

// Rank across all blocks so diagram numbers stay stable under filters.
/**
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
 * @param {number} [rank]
 * @returns {string}
 */
export function diagramName(rank) {
  return rank ? tp('te.diagram_n', { n: rank }) : tp('te.diagram');
}

/**
 * @param {DeckBlock} b
 * @param {number} [rank]
 * @returns {{ title: string, line: string, more: boolean }}
 */
export function rowText(b, rank) {
  const l = lines(b).filter((x) => x.trim());
  if (isUntitledDiagram(b)) {
    const caption = String(/** @type {{ caption?: unknown }} */ (b).caption || '').trim();
    if (caption) return { title: caption, line: '', more: false };
    return { title: diagramName(rank), line: '', more: false };
  }
  const line = plain(l[1] || '');
  const title = cardTitle(b) || plain(l[0] || '') || `#${b.id}`;
  return { title, line, more: l.length > 2 || Math.max(title.length, line.length) > ROW_LINE_MAX };
}

/**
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
 * @param {readonly DeckBlock[]} blocks
 * @returns {{ block_id: number, status: string, version: number | undefined }[]}
 */
export function followVerdicts(blocks) {
  return blocks.flatMap((b) => {
    const status = recommendedKey(b);
    return status && isToReview(b) ? [{ block_id: b.id, status, version: b.version }] : [];
  });
}
