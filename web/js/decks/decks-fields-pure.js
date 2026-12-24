// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { remarksLabel } from './decks-merge-pure.js';
import { classifyDeckAttachment } from './decks-attachments-pure.js';

/**
 * @typedef {{ id: number, type?: string, caption?: string | null, attachment?: any, remarks?: unknown[] }} CommentedBlock
 */

/**
 * @typedef {{ kind: 'image' | 'file', rank: number, total: number }} PartRank
 */

/**
 * @param {number} id
 * @returns {Set<number>}
 */
export function onlyOpenField(id) {
  return new Set([id]);
}

/**
 * @template {{ block: number }} T
 * @param {T | null} passage
 * @param {number} id
 * @param {string} draft the text kept on the passage's block
 * @returns {T | null}
 */
export function passageAfterOpening(passage, id, draft) {
  if (!passage || passage.block === id || String(draft || '').trim()) return passage;
  return null;
}

/**
 * @param {'bureau' | 'mobile'} mode
 * @param {number} id
 * @returns {{ f: string } | null}
 */
export function focusOfChosenPanel(mode, id) {
  return mode === 'bureau' ? { f: `c${id}` } : null;
}

/**
 * @param {{ mode: string, id: number | null, archived: boolean }} o
 * @returns {'sheet' | 'field' | 'side'}
 */
export function remarkKeyTarget({ mode, id, archived }) {
  if (mode === 'mobile') return 'sheet';
  return id == null || archived ? 'side' : 'field';
}

/**
 * @param {CommentedBlock} c
 * @returns {'image' | 'file'}
 */
function kindOfPart(c) {
  return c.type === 'attachment' && c.attachment && classifyDeckAttachment(c.attachment) === 'image' ? 'image' : 'file';
}

/**
 * @param {CommentedBlock[]} contents the further contents of one panel, in order
 * @param {number} index
 * @returns {PartRank}
 */
export function partRank(contents, index) {
  const part = contents[index];
  const kind = kindOfPart(part);
  const same = contents.filter((c) => kindOfPart(c) === kind);
  return { kind, rank: same.indexOf(part) + 1, total: same.length };
}

/**
 * @param {CommentedBlock} part
 * @param {PartRank} rank
 * @returns {string}
 */
export function partCommentName(part, rank) {
  const rem = remarksLabel((part.remarks || []).length);
  const caption = String(part.caption || '').replace(/\s+/g, ' ').trim();
  if (caption) return tp('te.part_aria_caption', { cap: caption, rem });
  const what = tp(rank.kind === 'image' ? 'te.kind_image' : 'te.kind_file');
  return tp('te.part_aria_rank', { what, i: rank.rank, n: rank.total, rem });
}
