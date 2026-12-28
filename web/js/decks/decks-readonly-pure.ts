
import { tp } from '../i18n/i18n-pure.js';
import { WORDS, isReading } from '../documents/documents-pure.ts';
import { files } from './decks-attachments-pure.ts';

export type ReadOnlyDoc = { kind?: string, archived_at?: string | null };

export type ReadOnlyBlock = { archived?: boolean } & Record<string, unknown>;

export type ReadOnlyThread = { state?: string } & Record<string, unknown>;

export const threadReopenPath = (tid: string | number): string => `/api/v3/admin/threads/${tid}/reopen`;


export function isReadOnlyKind(doc: ReadOnlyDoc | null | undefined): boolean {
  return isReading(doc) || !!(doc && doc.kind === 'read');
}


export function readOnlyCause({ threadState = 'open', doc = null, isPastRound = false, block = null }: { threadState?: string, doc?: ReadOnlyDoc | null, isPastRound?: boolean, block?: ReadOnlyBlock | null } = {}): string | null {
  if (threadState === 'archived') return 'thread_archived';
  if (threadState === 'closed') return 'thread_closed';
  if (doc && doc.archived_at) return 'doc_archived';
  if (isPastRound) return 'past_version';
  if (block && block.archived) return 'block_archived';
  if (threadState && threadState !== 'open') return 'thread_closed';
  return null;
}


export function readOnlyReason({ threadState = 'open', doc = null, isPastRound = false, block = null, selectedRound = null }: { threadState?: string, doc?: ReadOnlyDoc | null, isPastRound?: boolean, block?: ReadOnlyBlock | null, selectedRound?: number | null } = {}): string {
  const cause = readOnlyCause({ threadState, doc, isPastRound, block });
  if (!cause) return '';
  if (cause === 'thread_archived') return tp('te.thread_archived_ro');
  if (cause === 'thread_closed') return tp('te.thread_closed_ro');
  if (cause === 'doc_archived') {
    const w = WORDS.document;
    return tp('te.archived_ro', { nom: w.Noun });
  }
  if (cause === 'past_version') {
    return selectedRound != null ? tp('te.round_past_ro', { n: selectedRound }) : tp('te.past_version_ro');
  }
  return tp('te.block_arch_no_rem');
}


export function threadBannerState(thread: ReadOnlyThread | null | undefined) {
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
