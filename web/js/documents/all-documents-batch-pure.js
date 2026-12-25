// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { fileable, integer, isReading, presentItems } from './all-documents-basics-pure.js';

/** @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem */
/**
 * @typedef {{ chemin: string, corps?: { ids?: Array<number | null>, audience?: string } }} ActionRequest
 */

/**
 * @param {number} n
 * @returns {string}
 */
export function fileAllLabel(n) { return n > 1 ? tp('docs.file_all', { n }) : ''; }

// Reclassify (note/for me) excludes decide-decks, which are always for the human.
/**
 * @param {string | null | undefined} view
 * @param {Array<DocItem | null | undefined> | null | undefined} chosenList
 */
export function batchActions(view, chosenList) {
  const xs = presentItems(chosenList);
  if (!xs.length) return [];
  if (view === 'archives') return [{ cle: 'restaurer', libelle: tp('dt.restore_all') }];
  const out = [];
  if (xs.some(fileable)) out.push({ cle: 'ranger', libelle: tp('docs.dismiss') });
  if (xs.some((i) => i.state === 'filed')) out.push({ cle: 'deranger', libelle: tp('dt.put_back') });
  out.push({ cle: 'nouveau', libelle: tp('dt.mark_new') });
  const reclassifiable = xs.filter((i) => isReading(i.nature));
  if (reclassifiable.some((i) => i.audience !== 'agents')) out.push({ cle: 'note', libelle: tp('dt.is_note') });
  if (reclassifiable.some((i) => i.audience === 'agents')) out.push({ cle: 'pour_moi', libelle: tp('dt.is_for_me') });
  out.push({ cle: 'archiver', libelle: tp('dt.archive_all_dots'), danger: true });
  return out;
}

/**
 * @param {string} key
 * @param {Array<DocItem | null | undefined> | null | undefined} chosenList
 * @returns {DocItem[]}
 */
export function actionTargets(key, chosenList) {
  const xs = presentItems(chosenList);
  if (key === 'ranger') return xs.filter(fileable);
  if (key === 'deranger') return xs.filter((i) => i.state === 'filed');
  if (key === 'note') return xs.filter((i) => isReading(i.nature) && i.audience !== 'agents');
  if (key === 'pour_moi') return xs.filter((i) => isReading(i.nature) && i.audience === 'agents');
  if (key === 'archiver') return xs.filter((i) => !i.archived_at);
  if (key === 'restaurer') return xs.filter((i) => i.archived_at);
  return xs;
}

/**
 * @param {string} key
 * @returns {string | null}
 */
export function batchPath(key) {
  /** @type {Record<string, string>} */
  const ACTIONS = { ranger: 'file', deranger: 'unfile', nouveau: 'new' };
  const action = ACTIONS[key];
  return action ? `/api/v3/ui/documents/${action}` : null;
}

/**
 * @param {string} key
 * @returns {ActionRequest[]}
 * @param {Array<DocItem | null | undefined> | null | undefined} targets
 */
export function actionRequests(key, targets) {
  const xs = presentItems(targets);
  const ids = xs.map((i) => integer(i.id)).filter(Boolean);
  if (!ids.length) return [];
  const batch = batchPath(key);
  if (batch) return [{ chemin: batch, corps: { ids } }];
  return xs.filter((i) => integer(i.id) && integer(i.thread_id)).map((i) => {
    const base = `/api/v3/ui/threads/${integer(i.thread_id)}/decks/${integer(i.id)}`;
    if (key === 'note' || key === 'pour_moi') {
      return { chemin: `${base}/audience`, corps: { audience: key === 'note' ? 'agents' : 'human' } };
    }
    if (key === 'archiver') return { chemin: `${base}/archive`, corps: undefined };
    if (key === 'restaurer') return { chemin: `${base}/restore`, corps: undefined };
    return null;
  }).filter((r) => r !== null);
}

/**
 * @param {string} key
 * @param {number} n
 * @returns {string}
 */
export function doneItemLabel(key, n) {
  /** @type {Record<string, string>} */
  const m = { ranger: 'dt.done_filed', deranger: 'dt.done_unfiled', nouveau: 'dt.done_new',
    note: 'dt.done_note', pour_moi: 'dt.done_for_me', archiver: 'dt.done_archived', restaurer: 'dt.done_restored' };
  return m[key] ? tn(m[key], n) : '';
}

/**
 * @param {string} key
 */
export function cancellation(key) { return key === 'ranger' ? 'deranger' : null; }

/**
 * @param {number} n
 * @returns {string}
 */
export function archiveQuestion(n) {
  return tn('dt.archive_confirm', n);
}

/** @param {number} n @returns {string} */
export function checkedLabel(n) { return tn('dt.checked', n); }
