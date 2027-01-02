import { payload } from './events-shared-pure.ts';
import type { EventRendering, ThreadLine } from './events-shared-pure.ts';

export type EventIconKind =
  | 'fil_ouvert'
  | 'access_changed'
  | 'fil_renomme'
  | 'fil_rouvert'
  | 'fermeture'
  | 'goal_set'
  | 'goal_confirmed'
  | 'arrivee'
  | 'sortie'
  | 'handoff_relais'
  | 'handoff_note'
  | 'invite_approved'
  | 'invite_refused'
  | 'end_warned'
  | 'document'
  | 'feedback'
  | 'doc_pin'
  | 'doc_archive'
  | 'doc_attach'
  | 'block_decision'
  | 'reveil'
  | 'question'
  | 'mandat'
  | 'secret'
  | 'waiting_turn'
  | 'echec'
  | 'neutre';

export const EVENT_ICON_STROKES = new Map<EventIconKind, string[]>([
  ['fil_ouvert', ['M6 21V3.5', 'M6 4.5h11.5l-3 4 3 4H6']],
  ['access_changed', ['M5.5 11h13a1.5 1.5 0 0 1 1.5 1.5v7a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19.5v-7A1.5 1.5 0 0 1 5.5 11z',
    'M8 11V8a4 4 0 0 1 7.6-1.7']],
  ['fil_renomme', ['M12 20h9', 'M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z']],
  ['fil_rouvert', ['M3 12a9 9 0 1 0 3-6.7L3 8', 'M3 3v5h5']],
  ['fermeture', ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M9.5 9.5l5 5M14.5 9.5l-5 5']],
  ['goal_set', ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M12 7.5a4.5 4.5 0 1 1 0 9 4.5 4.5 0 0 1 0-9Z', 'M12 12h.01']],
  ['goal_confirmed', ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M8.5 12.2l2.4 2.4 4.8-5.1']],
  ['arrivee', ['M9.5 4.5V4A1.5 1.5 0 0 1 11 2.5h6.5A1.5 1.5 0 0 1 19 4v16a1.5 1.5 0 0 1-1.5 1.5H11A1.5 1.5 0 0 1 9.5 20v-.5',
    'M3.5 12h11', 'M11 8.5 14.5 12 11 15.5']],
  ['sortie', ['M14.5 4.5V4A1.5 1.5 0 0 0 13 2.5H6.5A1.5 1.5 0 0 0 5 4v16a1.5 1.5 0 0 0 1.5 1.5H13a1.5 1.5 0 0 0 1.5-1.5V21',
    'M9.5 12h11', 'M17 8.5 20.5 12 17 15.5']],
  ['handoff_relais', ['M16 3l4 4-4 4', 'M20 7H9a4 4 0 0 0-4 4', 'M8 21l-4-4 4-4', 'M4 17h11a4 4 0 0 0 4-4']],
  ['handoff_note', ['M8 4.5h8a1.5 1.5 0 0 1 1.5 1.5v13A1.5 1.5 0 0 1 16 20.5H8A1.5 1.5 0 0 1 6.5 19V6A1.5 1.5 0 0 1 8 4.5Z',
    'M9.5 9h5M9.5 12.5h5M9.5 16h3']],
  ['invite_approved', ['M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2', 'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z',
    'M16.5 11.5l2 2 3.5-4']],
  ['invite_refused', ['M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2', 'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z',
    'M17 9l4 4m0-4l-4 4']],
  ['end_warned', ['M6.5 3.5h11', 'M6.5 20.5h11', 'M7.5 3.5c0 4.5 4.5 5.5 4.5 8.5s-4.5 4-4.5 8.5',
    'M16.5 3.5c0 4.5-4.5 5.5-4.5 8.5s4.5 4 4.5 8.5']],
  ['document', ['M7 3.5h7l4 4v13H7z', 'M14 3.5V8h4', 'M10 12.5h5M10 16h5']],
  ['feedback', ['M5.5 4.5h13a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H10l-4 3.5V15.5h-.5a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1z']],
  ['doc_pin', ['M12 16v5', 'M8.5 4.5h7l-1 5.5 2.5 2.5v1.5h-10v-1.5L9.5 10z']],
  ['doc_archive', ['M4 4.5h16v4H4z', 'M5.5 8.5v10a1.5 1.5 0 0 0 1.5 1.5h10a1.5 1.5 0 0 0 1.5-1.5v-10', 'M10 12.5h4']],
  ['doc_attach', ['M10 13.5a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1.5 1.5',
    'M14 10.5a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1.5-1.5']],
  ['block_decision', ['M5.5 4.5h13a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-13a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1z',
    'M8.5 12.2l2.3 2.3 4.7-5']],
  ['reveil', ['M12 6a7 7 0 1 1 0 14 7 7 0 0 1 0-14Z', 'M12 9.5V13l2.5 2M5 4 2.5 6.5M19 4l2.5 2.5']],
  ['question', ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M9.6 9.3a2.5 2.5 0 1 1 3.4 2.3c-.7.3-1 .8-1 1.6',
    'M12 16.6v.4']],
  ['mandat', ['M12 4v16M7 20h10M5 8h14M5 8l-2.5 6a3 3 0 0 0 5 0zM19 8l-2.5 6a3 3 0 0 0 5 0z']],
  ['secret', ['M5.5 11h13a1.5 1.5 0 0 1 1.5 1.5v7a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19.5v-7A1.5 1.5 0 0 1 5.5 11z',
    'M8 11V8a4 4 0 0 1 8 0v3']],
  ['waiting_turn', ['M12 3.5a8.5 8.5 0 1 1 0 17 8.5 8.5 0 0 1 0-17Z', 'M10 9.5v5', 'M14 9.5v5']],
  ['echec', ['M12 4 2.8 19.5h18.4z', 'M12 10v4.6', 'M12 17.4v.4']],
  ['neutre', ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M12 11v6M12 7.5v.5']],
]);

const DIRECT_EVENT_ICONS: Record<string, EventIconKind> = {
  access_changed: 'access_changed',
  opened: 'fil_ouvert',
  renamed: 'fil_renomme',
  reopened: 'fil_rouvert',
  closed: 'fermeture',
  end_warned: 'end_warned',
  invite_approved: 'invite_approved',
  invite_refused: 'invite_refused',
  waiting_turn: 'waiting_turn',
  wake: 'reveil',
  mandate: 'mandat',
  secret_for_human: 'secret',
  question_closed: 'question',
  step_added: 'goal_set',
  step_removed: 'doc_archive',
  step_status: 'block_decision',
  question_reminder: 'question',
  request_withdrawn: 'question',
  answer_automatic: 'question',
  answer_corrected: 'question',
  answer_missing: 'question',
  request_unanswered: 'question',
  block_status: 'block_decision',
  block_remark: 'feedback',
  document_remark: 'feedback',
  launch: 'arrivee',
  launch_done: 'arrivee',
  joined: 'arrivee',
  invite_pending: 'arrivee',
  gateway_proposal: 'arrivee',
  removed: 'sortie',
  left: 'sortie',
  end_requested: 'sortie',
  end_done: 'sortie',
  launch_failed: 'echec',
  end_failed: 'echec',
  closed_cold: 'echec',
  closed_no_agent: 'echec',
  crew_paused: 'waiting_turn',
};

const FAMILY_FALLBACK_ICONS = new Map<string, EventIconKind>([
  ['fil', 'fil_ouvert'],
  ['zdr', 'echec'],
  ['arrivee', 'arrivee'],
  ['sortie', 'sortie'],
  ['document', 'document'],
  ['feedback', 'feedback'],
  ['reveil', 'reveil'],
  ['fermeture', 'fermeture'],
  ['question', 'question'],
  ['mandat', 'mandat'],
  ['secret', 'secret'],
  ['waiting_turn', 'waiting_turn'],
  ['echec', 'echec'],
]);

export function eventIconKind(m: ThreadLine, rendering: EventRendering): EventIconKind {
  const ev = m.event || '';
  const d = payload(m);
  if (ev === 'goal') {
    const action = d.action || (d.confirmed ? 'confirm' : (d.previous ? 'replace' : 'set'));
    if (action === 'confirm' || action === 'achieved') return 'goal_confirmed';
    if (action === 'clear') return 'fermeture';
    return 'goal_set';
  }
  if (ev === 'document') {
    if (d.feedback) return 'feedback';
    if (d.pin_action) return 'doc_pin';
    if (d.archive_action) return 'doc_archive';
    if (d.action === 'attach' || d.action === 'detach') return 'doc_attach';
    return 'document';
  }
  if (ev === 'invited') {
    if (d.cause === 'handoff') {
      if (d.handoff?.stage === 'successor_waiting' || d.handoff?.stage === 'wake_waiting') return 'waiting_turn';
      return d.handoff?.stage === 'note_deposited' || d.handoff?.stage === 'successor_cancelled' ? 'handoff_note' : 'handoff_relais';
    }
    if (d.cause === 'turn_cut_wait') return 'waiting_turn';
    if (d.cause === 'zdr' || d.cause === 'credit_exhausted' || d.cause === 'credit_moved' || d.cause === 'wake_failed') {
      return 'echec';
    }
    if (d.cause === 'gateway' && d.gateway?.step === 'soon') return 'echec';
    return 'arrivee';
  }
  if (ev === 'gateway_proposal_decided') {
    return d.state === 'rejected' || rendering.famille === 'sortie' ? 'sortie' : 'arrivee';
  }
  if (ev && Object.hasOwn(DIRECT_EVENT_ICONS, ev)) {
    return DIRECT_EVENT_ICONS[ev];
  }
  const fam = rendering.famille || '';
  return FAMILY_FALLBACK_ICONS.get(fam) || 'neutre';
}
