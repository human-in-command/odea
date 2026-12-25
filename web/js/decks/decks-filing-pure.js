// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { swiped } from './decks-choices-pure.js';
import { HEADER_MAX, isContent, isLiveSection, isSection, sections } from './decks-blocks-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */

/** @typedef {{ after: number, label: string, current: boolean }} MoveTarget */

/** @typedef {{ after: number, with_blocks?: boolean }} DepositMove */

/** @typedef {{ status?: number, message?: string, body?: { error?: string, why?: string } | null } | null | undefined} FilingFailure */

export const SECTION_TITLE_MAX = 200;


export const SECTION_DESCRIPTION_MAX = HEADER_MAX;


/**
 * @param {unknown} title
 * @param {unknown} description
 * @returns {{ content: string } | { error: string }}
 */
export function sectionContent(title, description) {
  const t = String(title || '').replace(/\s+/g, ' ').trim();
  const d = String(description || '').replace(/\r\n?/g, '\n').trim();
  if (!t) return { error: tp('trv.sec_title_missing') };
  if (t.length > SECTION_TITLE_MAX) return { error: tp('trv.sec_title_long', { n: t.length, max: SECTION_TITLE_MAX }) };
  if (d.length > SECTION_DESCRIPTION_MAX) {
    return { error: tp('trv.sec_desc_long', { n: d.length, max: SECTION_DESCRIPTION_MAX }) };
  }
  return { content: d ? `${t}\n${d}` : t };
}


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {number | null | undefined} id
 * @returns {number}
 */
export function afterForSection(blocks, id) {
  const aliveList = (blocks || []).filter((b) => !b.archived).map((b) => b.id);
  const i = id == null ? -1 : aliveList.indexOf(id);
  if (i < 0) return aliveList.length ? aliveList[aliveList.length - 1] : 0;
  return i === 0 ? 0 : aliveList[i - 1];
}


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {number} id
 * @returns {DeckBlock[]}
 */
export function sectionBlocks(blocks, id) {
  const l = blocks || [];
  const i = l.findIndex((b) => b.id === id);
  if (i < 0 || !isLiveSection(l[i])) return [];
  /** @type {DeckBlock[]} */
  const out = [];
  for (let k = i + 1; k < l.length && !isLiveSection(l[k]); k++) if (!isContent(l[k])) out.push(l[k]);
  return out;
}


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {number} id
 * @param {boolean} withBlocks
 * @param {(b: DeckBlock) => string} [nameIt]
 * @returns {MoveTarget[]}
 */
export function targetsList(blocks, id, withBlocks, nameIt = (b) => `#${b.id}`) {
  const aliveList = (blocks || []).filter((b) => !b.archived);
  if (withBlocks) {
    const secs = aliveList.filter(isSection);
    const i = secs.findIndex((s) => s.id === id);
    /** @type {MoveTarget[]} */
    const out = [{ after: 0, label: tp('trv.move_top_sec'), current: i === 0 }];
    secs.forEach((s, k) => {
      if (s.id !== id) out.push({ after: s.id, label: tp('trv.move_after_sec_blocks', { nom: nameIt(s) }), current: k === i - 1 });
    });
    return out;
  }
  const found = aliveList.find((b) => b.id === id);
  const panel = found ? found.panel : undefined;
  const places = aliveList.filter((b) => (panel != null ? b.id === panel || b.panel === panel : !isContent(b)));
  const i = places.findIndex((b) => b.id === id);
  /** @type {MoveTarget[]} */
  const out = panel != null ? [] : [{ after: 0, label: tp('trv.move_top_deck'), current: i === 0 }];
  places.forEach((b, k) => {
    if (b.id === id) return;
    const name = isSection(b) ? tp('trv.the_section', { nom: nameIt(b) }) : `#${b.id} · ${nameIt(b)}`;
    out.push({ after: b.id, label: tp('trv.move_after', { nom: name }), current: k === i - 1 });
  });
  return out;
}


/**
 * @param {{ id: number, section?: boolean } | null | undefined} swiped
 * @param {{ id: number, section?: boolean } | null | undefined} target
 * @returns {DepositMove | null}
 */
export function depositMove(swiped, target) {
  if (!swiped || !target || swiped.id === target.id) return null;
  if (swiped.section) return target.section ? { after: target.id, with_blocks: true } : null;
  return { after: target.id };
}


/**
 * @param {{ version?: number }} b
 * @param {number} after
 * @param {boolean} withBlocks
 * @returns {{ version?: number, after: number, with_blocks?: boolean }}
 */
export function moveBody(b, after, withBlocks) {
  return withBlocks ? { version: b.version, after, with_blocks: true } : { version: b.version, after };
}


/**
 * @param {string | number} tid
 * @param {string | number} id
 * @returns {string}
 */
export const movePath = (tid, id) => `/api/v3/ui/threads/${tid}/blocks/${id}/move`;


/**
 * @param {string | number} tid
 * @param {string | number} docId
 * @returns {string}
 */
export const sectionsPath = (tid, docId) => `/api/v3/ui/threads/${tid}/decks/${docId}/sections`;


/**
 * @param {FilingFailure} e
 * @returns {string}
 */
export function filingRefusal(e) {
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
