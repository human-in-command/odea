// @ts-check
/*
 * Odea v2 — events-documents-pure.js: the lines about documents and the feedback on their blocks: deposit,
 * attach, files, archive, pin, decisions and remarks on a block or a document.
 * Each renderer takes the `event_data` and the line, and returns `{famille, ton, qui, texte,
 * ...}`, or null to leave the line to the neutral rendering (the server's text). Pure.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { actorName, readableName } from './events-shared-pure.js';

/**
 * The data of the event named K, as the server serves it (one shape per event name).
 * @template {keyof import('../../../tests/front/types/api.generated.js').EventDataByName} K
 * @typedef {import('../../../tests/front/types/api.generated.js').EventDataByName[K]} EventDataOf
 */


/**
 * What an answer holds, in the language of the interface; a line written before the counts
 * were sent says what the server wrote.
 * @param {import('./events-shared-pure.js').EventPayload} d
 */
function feedbackCounts(d) {
  if (!d.tally && !d.remarks) return d.summary || '';
  const tally = (d.tally || []).map((t) => `${t.count} ${String(localizeBlockStatusLabel(t.key, t.label)).toLowerCase()}`).join(', ');
  return [tally, d.remarks ? tn('ev.n_remarks', d.remarks) : ''].filter(Boolean).join(' · ');
}

/**
 * The deposit of a document, the opening of a deck, adding files, archiving, deletion
 * ("domain/events.py::_document").
 * @param {import('./events-shared-pure.js').EventPayload} d
 * @returns {string}
 */
export function documentText(d) {
  const who = readableName(actorName(d));
  /** @param {string} key */
  const said = (key) => tp(key, { qui: who, titre: d.title });
  if (d.action === 'ready') return said('ev.ready_doc');
  if (d.action === 'attach') {
    const ro = d.effective_access_mode === 'read' || d.access_mode === 'read';
    return tp(ro ? 'ev.attached_doc_ro' : 'ev.attached_doc', { qui: who, titre: d.title, origin: d.origin_thread_id || '' });
  }
  if (d.action === 'detach') return said('ev.detached_doc');
  if (d.files) {
    return tp('ev.added_files_to', { qui: who, fichiers: tn('ev.n_files', d.files), titre: d.title });
  }
  // A new version of the document (`deposer --remplace`).
  if (d.version != null) return tp('ev.updated_doc', { qui: who, titre: d.title, version: d.version });
  if (d.archive_action === 'restore') return said('ev.restored_doc');
  // The human's "I'm done"
  if (d.archive_action === 'archive' && d.done) return said('ev.done_with_doc');
  if (d.archive_action === 'archive') return said('ev.archived_doc');
  // Pin or unpin a document of the thread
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

/**
 * The action of a decision on a block: the wording that says the status. The default choices
 * have their verb, their feminine variants too (keys come from the set label: "Retenue" →
 * `retenue`), and a free choice reads "has decided" (its label is shown next to it). Pure.
 * @param {string | undefined} status
 * @param {string | null | undefined} label
 * @returns {string | null}
 */
function localizeBlockStatusLabel(status, label) {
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

/**
 * @param {string | undefined} status
 * @returns {{avant: string, apres: string}}
 */
function statusVerb(status) {
  switch (status) {
    case 'kept': return { avant: tp('ev.v_kept'), apres: '' };
    case 'discarded': return { avant: tp('ev.v_rejected'), apres: '' };
    case 'to_redo': return { avant: tp('ev.v_marked'), apres: tp('ev.to_redo') };
    case 'to_review': return { avant: tp('ev.v_deferred'), apres: tp('ev.to_see') };
    default: return { avant: tp('ev.v_decided'), apres: '' };
  }
}

/** The renderers of this family, keyed by event kind. */
export const DOCUMENT_RENDERERS = {
  /** @param {EventDataOf<'document'>} d */
  document: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who, texte: documentText(d) };
  },
  /** @param {EventDataOf<'block_status'>} d */
  block_status: (d) => {
    const who = readableName(actorName(d));
    const v = statusVerb(d.status);
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.bloc_status', { qui: who, verbe: v.avant, extrait: d.excerpt, apres: v.apres }),
      libelle: localizeBlockStatusLabel(d.status, d.label), document: d.document_id || null, bloc: d.block_id || null };
  },
  /** @param {EventDataOf<'block_remark'>} d */
  block_remark: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.remark_on_bloc', { qui: who, extrait: d.excerpt }),
      libelle: null, document: d.document_id || null, bloc: d.block_id || null };
  },
  /** @param {EventDataOf<'document_remark'>} d */
  document_remark: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'document', ton: 'accent', qui: who,
      texte: tp('ev.remark_on_doc', { qui: who, titre: d.title }),
      libelle: null, document: d.document_id || null };
  },
};
