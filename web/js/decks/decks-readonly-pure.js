// @ts-check
/*
 * Odea v2 — decks-readonly-pure.js: why a deck is read-only, the thread reopen banner, and the tooltips of
 * the block buttons.
 *
 * Pure logic: neither DOM nor network.
 */

import { tp } from '../i18n/i18n-pure.js';
import { WORDS, isReading } from '../documents/documents-pure.js';
import { files } from './decks-attachments-pure.js';

/** Operator endpoint to reopen a closed thread without leaving the current document. */
// -- read-only reasons, thread reopen banner, and button tooltips

/**
 * The fields of a document this module reads.
 * @typedef {{ kind?: string, archived_at?: string | null }} ReadOnlyDoc
 */

/**
 * The fields of a block this module reads.
 * @typedef {{ archived?: boolean } & Record<string, unknown>} ReadOnlyBlock
 */

/**
 * The fields of a thread this module reads.
 * @typedef {{ state?: string } & Record<string, unknown>} ReadOnlyThread
 */

/**
 * @param {string | number} tid
 * @returns {string}
 */
export const threadReopenPath = (tid) => `/api/v3/admin/threads/${tid}/reopen`;


/**
 * True for read-only-kind documents (no block verdicts).
 * @param {ReadOnlyDoc | null | undefined} doc
 * @returns {boolean}
 */
export function isReadOnlyKind(doc) {
  return isReading(doc) || !!(doc && doc.kind === 'read');
}


/**
 * Returns the machine cause blocking writes on a document or block, or null when writable.
 * Causes: 'thread_archived', 'thread_closed', 'doc_archived', 'past_version', 'block_archived'.
 * @param {{ threadState?: string, doc?: ReadOnlyDoc | null, isPastRound?: boolean, block?: ReadOnlyBlock | null }} [options]
 * @returns {string | null}
 */
export function readOnlyCause({ threadState = 'open', doc = null, isPastRound = false, block = null } = {}) {
  if (threadState === 'archived') return 'thread_archived';
  if (threadState === 'closed') return 'thread_closed';
  if (doc && doc.archived_at) return 'doc_archived';
  if (isPastRound) return 'past_version';
  if (block && block.archived) return 'block_archived';
  if (threadState && threadState !== 'open') return 'thread_closed';
  return null;
}


/**
 * Returns a localized human-readable explanation whenever commenting or deciding is blocked,
 * or an empty string when writable.
 * @param {{ threadState?: string, doc?: ReadOnlyDoc | null, isPastRound?: boolean, block?: ReadOnlyBlock | null, selectedRound?: number | null }} [options]
 * @returns {string}
 */
export function readOnlyReason({ threadState = 'open', doc = null, isPastRound = false, block = null, selectedRound = null } = {}) {
  const cause = readOnlyCause({ threadState, doc, isPastRound, block });
  if (!cause) return '';
  if (cause === 'thread_archived') return tp('te.thread_archived_ro');
  if (cause === 'thread_closed') return tp('te.thread_closed_ro');
  if (cause === 'doc_archived') {
    const w = isReadOnlyKind(doc) ? WORDS.document : WORDS.assemblage;
    return tp('te.archived_ro', { nom: w.Noun });
  }
  if (cause === 'past_version') {
    return selectedRound != null ? tp('te.round_past_ro', { n: selectedRound }) : tp('te.past_version_ro');
  }
  return tp('te.block_arch_no_rem');
}


/**
 * Computes the top read-only thread banner model for a closed or archived parent thread,
 * or null when the thread is open or unknown.
 * @param {ReadOnlyThread | null | undefined} thread
 */
export function threadBannerState(thread) {
  if (!thread || !thread.state || thread.state === 'open') return null;
  if (thread.state === 'archived') {
    return {
      state: 'archived',
      text: tp('te.thread_archived_ro'),
      canReopen: false,
      reopenLabel: '',
      reopenShortLabel: '',
    };
  }
  if (thread.state === 'closed') {
    return {
      state: 'closed',
      text: tp('te.thread_closed_ro'),
      canReopen: true,
      reopenLabel: tp('te.reopen_to_comment'),
      reopenShortLabel: tp('te.reopen_thread_short'),
    };
  }
  return null;
}


/**
 * Computes the disabled state, click behavior, and tooltip of a block comment button so
 * read-only mode never produces dead clicks or misleading write tooltips.
 */
export function blockCommentButtonState({ readOnlyReason: reason = '', remarkCount = 0 } = {}) {
  if (!reason) {
    return { disabled: false, mode: 'write', title: tp('te.write_block_tip') };
  }
  if (remarkCount > 0) {
    return { disabled: false, mode: 'modal_readonly', title: tp('te.view_remarks_ro_tip', { reason }) };
  }
  return { disabled: true, mode: 'disabled', title: reason };
}


/**
 * Computes the tooltip of a verdict button: shows the read-only reason when blocked,
 * otherwise the choice label (or reset label when active) with its keyboard shortcut.
 */
export function verdictButtonTitle({ choiceLabel = '', shortcut = '', isActive = false, readOnlyReason: reason = '' } = {}) {
  if (reason) return reason;
  const base = isActive ? tp('te.reset_review') : choiceLabel;
  return shortcut ? `${base} (${shortcut})` : base;
}
