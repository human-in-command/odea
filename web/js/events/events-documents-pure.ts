import { tn, tp } from '../i18n/i18n-pure.ts';
import { actorName, readableName } from './events-shared-pure.ts';
import type { EventPayload } from './events-shared-pure.ts';

type EventDataOf<K extends keyof import('../../../tests/front/types/api.generated.js').EventDataByName> =
  import('../../../tests/front/types/api.generated.js').EventDataByName[K];

function feedbackCounts(d: EventPayload) {
  if (!d.tally && !d.remarks) return d.summary || '';
  const tally = (d.tally || []).map((t) => `${t.count} ${String(localizeBlockStatusLabel(t.key, t.label)).toLowerCase()}`).join(', ');
  return [tally, d.remarks ? tn('ev.n_remarks', d.remarks) : ''].filter(Boolean).join(' · ');
}

export function documentText(d: EventPayload): string {
  const who = readableName(actorName(d));
  const said = (key: string) => tp(key, { qui: who, titre: d.title });
  if (d.action === 'ready') return said('ev.ready_doc');
  if (d.action === 'attach') {
    const ro = d.effective_access_mode === 'read' || d.access_mode === 'read';
    return tp(ro ? 'ev.attached_doc_ro' : 'ev.attached_doc', { qui: who, titre: d.title, origin: d.origin_thread_id || '' });
  }
  if (d.action === 'detach') return said('ev.detached_doc');
  if (d.files) {
    return tp('ev.added_files_to', { qui: who, fichiers: tn('ev.n_files', d.files), titre: d.title });
  }
  if (d.version != null) return tp('ev.updated_doc', { qui: who, titre: d.title, version: d.version });
  if (d.archive_action === 'restore') return said('ev.restored_doc');
  if (d.archive_action === 'archive' && d.done) return said('ev.done_with_doc');
  if (d.archive_action === 'archive') return said('ev.archived_doc');
  if (d.pin_action === 'pin') return said('ev.pinned_doc');
  if (d.pin_action === 'unpin') return said('ev.unpinned_doc');
  if (d.feedback) {
    const counts = feedbackCounts(d);
    return said('ev.sent_feedback') + (counts ? ` (${counts})` : '');
  }
  if (d.deck) return said('ev.opened_assembly');
  if (d.deleted) return said('ev.deleted_doc');
  return said('ev.deposited_doc');
}

// Map legacy EN/FR status labels (including feminine/accented variants) to canonical i18n keys.
function localizeBlockStatusLabel(status: string | undefined, label: string | null | undefined): string | null {
  if (!label) return null;
  const folded = String(label).trim().toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');
  if (status === 'kept' && (folded === 'retained' || folded === 'kept' || folded === 'keep' || folded === 'retenu' || folded === 'garder')) {
    return tp('trv.st_kept');
  }
  if (status === 'to_redo' && (folded === 'to redo' || folded === 'redo' || folded === 'a refaire' || folded === 'reprendre')) {
    return tp('trv.st_redo');
  }
  if (status === 'discarded' && (folded === 'discarded' || folded === 'discard' || folded === 'ecarte' || folded === 'ecarter')) {
    return tp('trv.st_discarded');
  }
  return label;
}

function statusVerb(status: string | undefined): { avant: string; apres: string } {
  switch (status) {
    case 'kept': return { avant: tp('ev.v_kept'), apres: '' };
    case 'discarded': return { avant: tp('ev.v_rejected'), apres: '' };
    case 'to_redo': return { avant: tp('ev.v_marked'), apres: tp('ev.to_redo') };
    case 'to_review': return { avant: tp('ev.v_deferred'), apres: tp('ev.to_see') };
    default: return { avant: tp('ev.v_decided'), apres: '' };
  }
}

export const DOCUMENT_RENDERERS = {
  document: (d: EventDataOf<'document'>) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who, texte: documentText(d) };
  },
  block_status: (d: EventDataOf<'block_status'>) => {
    const who = readableName(actorName(d));
    const v = statusVerb(d.status);
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.bloc_status', { qui: who, verbe: v.avant, extrait: d.excerpt, apres: v.apres }),
      libelle: localizeBlockStatusLabel(d.status, d.label), document: d.document_id || null, bloc: d.block_id || null };
  },
  block_remark: (d: EventDataOf<'block_remark'>) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.remark_on_bloc', { qui: who, extrait: d.excerpt }),
      libelle: null, document: d.document_id || null, bloc: d.block_id || null };
  },
  document_remark: (d: EventDataOf<'document_remark'>) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.remark_on_doc', { qui: who, titre: d.title }),
      libelle: null, document: d.document_id || null };
  },
};
