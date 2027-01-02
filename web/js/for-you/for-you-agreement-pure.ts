import { tp } from '../i18n/i18n-pure.ts';
import { SCREENS, filled, makeView } from './for-you-system-kinds-pure.ts';
import type { Names, SystemView } from './for-you-system-kinds-pure.ts';

export type Agreement = import('../../../tests/front/types/api.generated.js').Apiv3Agreement;

const GESTURES = new Set(['open_thread', 'enter_thread', 'leave_thread', 'launch_session', 'close_thread', 'wake', 'rename_thread', 'reopen_thread']);

function sentenceOf(card: Agreement, gesture: string, subject: string, hasTargets: boolean): string {
  if (gesture === 'open_thread' && !subject) return 'open_thread_unnamed';
  if (gesture === 'launch_session' && !subject) return 'launch_session_new';
  if (card.new_goal) return 'change_goal';
  if (card.new_subject) return 'rename_to';
  return hasTargets && ['enter_thread', 'leave_thread', 'wake'].includes(gesture) ? `${gesture}_of` : gesture;
}

function sessionCodeOf(address: string): string {
  const hash = address.indexOf('#');
  return hash >= 0 ? address.slice(hash + 1) : '';
}

function formatAgreementActor(address: string, role: string | undefined, duplicateRoles: ReadonlySet<string>, names: Names): string {
  if (role) {
    if (duplicateRoles.has(role)) {
      const code = sessionCodeOf(address);
      if (code) return `${role} · ${code}`;
    }
    return role;
  }
  return names.agent(address);
}

export function agreementView(card: Agreement, names: Names): SystemView {
  const path = `/api/v3/agreements/${card.id}/answer`;
  const subject = card.thread_subject || (card.thread_id ? `#${card.thread_id}` : '');
  const gesture = GESTURES.has(card.gesture) ? card.gesture : 'other';
  const roleCounts = new Map<string, number>();
  const countRole = (role: string | undefined) => {
    if (role) roleCounts.set(role, (roleCounts.get(role) || 0) + 1);
  };
  if (card.asked_by) countRole(card.asker_role);
  const targetRoles = card.target_roles || [];
  (card.targets || []).forEach((_, i) => countRole(targetRoles[i]));
  const duplicateRoles = new Set([...roleCounts.entries()].filter(([, n]) => n > 1).map(([r]) => r));
  const targets = (card.targets || []).map((target, i) => formatAgreementActor(target, targetRoles[i], duplicateRoles, names)).join(', ');
  const named = sentenceOf(card, gesture, subject, Boolean(targets));
  const next = card.new_goal || card.new_subject || '';
  const who = card.asked_by ? formatAgreementActor(card.asked_by, card.asker_role, duplicateRoles, names) : tp('pt.an_agent');
  return makeView('agreement', card.id, card, {
    urgent: true, yields: true, asks: true, who: 'Odea', at: card.created_at, threadId: card.thread_id ?? null,
    threadSubject: card.thread_subject || '', screen: SCREENS.sessions(), title: tp('ag.title'),
    lines: [tp(`ag.${named}`, { who, thread: subject, targets, next }),
      gesture === 'open_thread' && targets ? tp('ag.with', { targets }) : '',
      tp('ag.consequence', { crew: card.crew_name || '' }),
      card.asker_reason ? tp('pt.their_reason', { reason: card.asker_reason }) : ''].filter(Boolean),
    details: filled([{ label: tp('ag.d_crew'), text: card.crew_name }, { label: tp('ag.d_seat'), text: card.asker_seat }]),
    choices: [
      { id: 'yes', label: tp('ag.accept'), detail: tp('ag.accept_detail'), path, body: { answer: 'yes' } },
      { id: 'no', label: tp('ke.refuse'), detail: tp('ag.refuse_detail'), path, body: { answer: 'no' },
        reason: { field: 'reason', placeholder: tp('ag.refuse_ph'), required: true } },
    ],
  });
}
