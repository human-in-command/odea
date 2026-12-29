
import { tn, tp } from '../i18n/i18n-pure.ts';
import { fileable, integer, isFiledItem, isReading, pinnable, presentItems } from './all-documents-basics-pure.ts';
import { pinPath } from './documents-paths-pure.ts';

export type DocItem = import('./all-documents-basics-pure.ts').DocItem;
export type BatchAction = { cle: string, libelle: string, danger?: boolean };
export type ActionRequest = { chemin: string, corps?: { ids?: Array<number | null>, audience?: string } };

export function fileAllLabel(n: number): string { return n > 1 ? tp('docs.file_all', { n }) : ''; }

// Reclassify (note/for me) excludes decide-decks, which are always for the human.
export function batchActions(view: string | null | undefined, chosenList: Array<DocItem | null | undefined> | null | undefined) {
  const xs = presentItems(chosenList);
  if (!xs.length) return [];
  const act = (cle: string, libelle: string, danger?: boolean): BatchAction => (danger ? { cle, libelle, danger } : { cle, libelle });
  if (view === 'archives') return [act('restaurer', tp('dt.restore_all'))];
  const out: BatchAction[] = [];
  if (xs.some(fileable)) out.push(act('ranger', tp('docs.dismiss')));
  if (xs.some(isFiledItem)) out.push(act('deranger', tp('dt.put_back')));
  out.push(act('nouveau', tp('dt.mark_new')));
  const reclassifiable = xs.filter((i) => isReading(i.nature));
  if (reclassifiable.some((i) => i.audience !== 'agents')) out.push(act('note', tp('dt.is_note')));
  if (reclassifiable.some((i) => i.audience === 'agents')) out.push(act('pour_moi', tp('dt.is_for_me')));
  const pinnables = xs.filter(pinnable);
  if (pinnables.some((i) => !i.pinned_at)) out.push(act('pin', tp('sec.mark_pin')));
  if (pinnables.some((i) => !!i.pinned_at)) out.push(act('unpin', tp('dt.unpin')));
  out.push(act('archiver', tp('dt.archive_all_dots'), true));
  return out;
}

export function actionTargets(key: string, chosenList: Array<DocItem | null | undefined> | null | undefined): DocItem[] {
  const xs = presentItems(chosenList);
  if (key === 'ranger') return xs.filter(fileable);
  if (key === 'deranger') return xs.filter(isFiledItem);
  if (key === 'note') return xs.filter((i) => isReading(i.nature) && i.audience !== 'agents');
  if (key === 'pour_moi') return xs.filter((i) => isReading(i.nature) && i.audience === 'agents');
  if (key === 'pin') return xs.filter((i) => pinnable(i) && !i.pinned_at);
  if (key === 'unpin') return xs.filter((i) => pinnable(i) && !!i.pinned_at);
  if (key === 'archiver') return xs.filter((i) => !i.archived_at);
  if (key === 'restaurer') return xs.filter((i) => i.archived_at);
  return xs;
}

export function batchPath(key: string): string | null {
  const ACTIONS: Record<string, string> = { ranger: 'file', deranger: 'unfile', nouveau: 'new' };
  const action = ACTIONS[key];
  return action ? `/api/v3/ui/documents/${action}` : null;
}

export function actionRequests(key: string, targets: Array<DocItem | null | undefined> | null | undefined): ActionRequest[] {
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
    if (key === 'restaurer' || key === 'pin' || key === 'unpin') {
      const path = key === 'restaurer'
        ? `${base}/restore`
        : pinPath(integer(i.thread_id), 'travail', integer(i.id), key);
      return { chemin: path, corps: undefined };
    }
    return null;
  }).filter((r) => r !== null);
}

export function doneItemLabel(key: string, n: number): string {
  const m: Record<string, string> = { ranger: 'dt.done_filed', deranger: 'dt.done_unfiled', nouveau: 'dt.done_new',
    note: 'dt.done_note', pour_moi: 'dt.done_for_me', pin: 'dt.done_pinned', unpin: 'dt.done_unpinned',
    archiver: 'dt.done_archived', restaurer: 'dt.done_restored' };
  return m[key] ? tn(m[key], n) : '';
}

export function cancellation(key: string) { return key === 'ranger' ? 'deranger' : null; }

export function archiveQuestion(n: number): string {
  return tn('dt.archive_confirm', n);
}

export function checkedLabel(n: number): string { return tn('dt.checked', n); }
