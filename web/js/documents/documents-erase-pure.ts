
import { tp } from '../i18n/i18n-pure.ts';
import { recordOf } from './documents-names-pure.ts';

// Deck files have no carrier message and archive via their block instead of deleting.
export function deletable(line: import('./documents-names-pure.ts').DocLine | null | undefined): boolean {
  return !!line && (line.genre === 'texte' || line.message_id !== null && line.message_id !== undefined);
}

export function deleteLabel(line: import('./documents-names-pure.ts').DocLine): string { return tp('docs.delete_thing', { quoi: tp(NAMES[String(line.genre)] || 'docs.w_file_le') }); }

export function deletionQuestion(line: import('./documents-names-pure.ts').DocLine): string {
  const name = tp(CE[String(line.genre)] || 'docs.w_file_ce');
  return tp('docs.delete_confirm', { nom: name, titre: line.title });
}

const NAMES: Record<string, string> = { texte: 'docs.w_doc_le', image: 'docs.w_img_le', pdf: 'docs.w_file_le', zip: 'docs.w_file_le' };

const CE: Record<string, string> = { texte: 'docs.w_doc_ce', image: 'docs.w_img_ce', pdf: 'docs.w_file_ce', zip: 'docs.w_file_ce' };

export function carriesHide(m: unknown): boolean { return !!m && typeof m === 'object' && 'hidden' in m; }

export function carriesAttachmentArchive(p: unknown): boolean { return !!p && typeof p === 'object' && 'archived_at' in p; }

export function eraseBody(kind: unknown, cause: unknown) {
  return { reason: cause };
}

export function hiderName(par: unknown, authorHandle?: string | null | undefined, authorName?: string | null | undefined): string {
  if (!par) return tp('docs.someone');
  const rec = recordOf(par);
  if (rec) {
    const handle = typeof rec.handle === 'string' ? rec.handle : '';
    if (authorHandle && handle && handle === authorHandle && authorName) return String(authorName);
    if (rec.display_name) return String(rec.display_name);
    if (rec.name) return String(rec.name);
    if (handle) return handle.split('@')[0] || handle;
    return tp('docs.someone');
  }
  const raw = String(par);
  if (authorHandle && raw === authorHandle && authorName) return String(authorName);
  if (/^operateur:/.test(raw)) return tp('docs.operator');
  return raw.split('@')[0] || raw;
}

export function hiddenLabel(who: unknown, whenAt: unknown): string {
  return tp('docs.hidden_by', { qui: who }) + (whenAt ? ` · ${whenAt}` : '');
}

export function partitionAttachments<T extends { archived_at?: unknown }>(items: T[] | null | undefined) {
  const aliveOnes: T[] = [];
  const archivedOnes: T[] = [];
  for (const p of items || []) (p && p.archived_at ? archivedOnes : aliveOnes).push(p);
  return { vivantes: aliveOnes, archivees: archivedOnes };
}

export function archivedOnesLabel(n: number): string { return tp('docs.archived_n', { n }); }

export function archivedAttachmentLabel(par: unknown, whenAt: unknown): string {
  return tp('docs.piece_archived_by', { qui: hiderName(par) }) + (whenAt ? ` · ${whenAt}` : '');
}

export function archiveReturn(name: unknown): string { return tp('docs.piece_archived_ret', { nom: name || tp('docs.file_noun') }); }

export const CAUSE_MAX = 500;

export function erasureCause(text: unknown): string | null {
  const t = String(text || '').trim();
  return t && t.length <= CAUSE_MAX ? t : null;
}

const WHAT_TO_ERASE: Record<string, string> = { message: 'docs.w_msg_ce', piece: 'docs.w_file_ce', document: 'docs.w_doc_ce' };

// Agent messages cannot be hidden from the UI; remind human when hide/archive is available.
export function eraseText(kind: string, name: unknown, fileable: boolean = true) {
  const what = tp(WHAT_TO_ERASE[kind] || 'docs.w_content_ce');
  const filed = !fileable ? '.' : tp(kind === 'message' ? 'docs.erase_hide_instead' : 'docs.erase_archive_instead');
  return {
    titre: tp('docs.erase_title', { quoi: what }),
    avis: (name ? tp('docs.erase_warn_named', { nom: name }) : tp('docs.erase_warn_plain')) + filed,
  };
}
