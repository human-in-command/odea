// @ts-check
/*
 * Odea v2 — all-documents-batch-pure.js: the batch actions of the all-threads Documents view:
 * the actions the bar offers for a selection, the items each one concerns, its requests, and the
 * labels of its banners and questions. Pure: no DOM, no network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { fileable, integer, isReading, presentItems } from './all-documents-basics-pure.js';

/** @typedef {import('./all-documents-basics-pure.js').DocItem} DocItem */
/**
 * One request of a batch action: its route and its body (`ids` in batch, `audience` for a note).
 * @typedef {{ chemin: string, corps?: { ids?: Array<number | null>, audience?: string } }} ActionRequest
 */

/**
 * "Tout ranger (3)": the fileable lines of a group; nothing for one alone, which has its own button.
 * @param {number} n
 * @returns {string}
 */
export function fileAllLabel(n) { return n > 1 ? tp('docs.file_all', { n }) : ''; }

/**
 * The actions of the batch bar, according to the chip and what is checked: `{cle, libelle,
 * danger?}`. File (what is not), Unfile (Filed), Mark new, It is a note / It is for me (not
 * a deck to decide: that one is always for the human), Archive for everyone… (confirmed;
 * Restore in Archived).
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
 * The items concerned by an action (the others are left).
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
 * The batch route of an action of the human's list; null for any other action.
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
 * The request of an action: a single one for filing, unfiling and "new" (in batch); one per
 * document for the rest (`{methode, chemin, corps}`).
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
 * The banner after an action: "6 rangés", "2 remis nouveaux"…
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
 * The action that cancels, if it exists: filing is undone by deranger.
 * @param {string} key
 */
export function cancellation(key) { return key === 'ranger' ? 'deranger' : null; }

/**
 * The question before archiving for everyone.
 * @param {number} n
 * @returns {string}
 */
export function archiveQuestion(n) {
  return tn('dt.archive_confirm', n);
}

/** @param {number} n @returns {string} */
export function checkedLabel(n) { return tn('dt.checked', n); }
