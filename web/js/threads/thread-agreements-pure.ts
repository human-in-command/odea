import type { Agreement } from '../for-you/for-you-agreement-pure.ts';

export type { Agreement };

export function pendingThreadAgreements(agreements: readonly Agreement[] | null | undefined, threadId: number): Agreement[] {
  return (agreements || []).filter((a) => a.thread_id === threadId && a.state === 'pending');
}

export function agreementThreadSignature(card: Agreement, lang: string): string {
  return JSON.stringify([
    lang,
    card.id,
    card.state,
    card.gesture,
    card.asked_by || '',
    card.asker_role || '',
    card.asker_seat || '',
    card.crew_name || '',
    card.thread_subject || '',
    card.targets || [],
    card.target_roles || [],
    card.new_subject || '',
    card.new_goal || '',
    card.asker_reason || '',
  ]);
}
