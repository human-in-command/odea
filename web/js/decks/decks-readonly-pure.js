// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { WORDS, isReading } from '../documents/documents-pure.js';
import { files } from './decks-attachments-pure.js';

/** @typedef {{ kind?: string, archived_at?: string | null }} ReadOnlyDoc */

/** @typedef {{ archived?: boolean } & Record<string, unknown>} ReadOnlyBlock */

/** @typedef {{ state?: string } & Record<string, unknown>} ReadOnlyThread */

/**
 * @param {string | number} tid
 * @returns {string}
 */
export const threadReopenPath = (tid) => `/api/v3/admin/threads/${tid}/reopen`;


/**
 * @param {ReadOnlyDoc | null | undefined} doc
 * @returns {boolean}
 */
export function isReadOnlyKind(doc) {
  return isReading(doc) || !!(doc && doc.kind === 'read');
}


/**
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


/** @param {ReadOnlyThread | null | undefined} thread */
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


export function blockCommentButtonState({ readOnlyReason: reason = '', remarkCount = 0 } = {}) {
  if (!reason) {
    return { disabled: false, mode: 'write', title: tp('te.write_block_tip') };
  }
  if (remarkCount > 0) {
    return { disabled: false, mode: 'modal_readonly', title: tp('te.view_remarks_ro_tip', { reason }) };
  }
  return { disabled: true, mode: 'disabled', title: reason };
}


export function verdictButtonTitle({ choiceLabel = '', shortcut = '', isActive = false, readOnlyReason: reason = '' } = {}) {
  if (reason) return reason;
  const base = isActive ? tp('te.reset_review') : choiceLabel;
  return shortcut ? `${base} (${shortcut})` : base;
}
