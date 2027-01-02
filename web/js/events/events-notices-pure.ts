import { tn, tp } from '../i18n/i18n-pure.ts';
import { languageLocale } from '../core/formats-pure.ts';
import { dateTime } from '../wakeups/wakeups-display-pure.ts';
import { actorName, awaitingDelivery, readableName, sessionName } from './events-shared-pure.ts';
import type { EventPayload, EventRendering, ThreadLine } from './events-shared-pure.ts';

type EventDataOf<K extends keyof import('../../../tests/front/types/api.generated.js').EventDataByName> =
  import('../../../tests/front/types/api.generated.js').EventDataByName[K];

const sysLine = (family: string, tone: string | null, who: string | null, text: string): EventRendering =>
  ({ famille: family, ton: tone, qui: who, texte: text });

export function scheduledWakeupRendering(m: ThreadLine | null | undefined): EventRendering | null {
  const sm = /^Wakeup #(\d+) scheduled for (\S+?)\.?$/.exec((m && m.content) || '');
  const when = sm ? dateTime(sm[2]) : '';
  if (!sm || !when) return null;
  return { famille: 'reveil', ton: null, qui: null,
    texte: tp('ev.wakeup_scheduled', { n: sm[1], quand: when }) };
}

const STOP_REASONS: Record<string, string> = {
  thread_closed: 'ev.wakeup_reason_thread_closed',
  thread_archived: 'ev.wakeup_reason_thread_archived',
  missing_recipient: 'ev.wakeup_reason_missing_recipient',
  ended_during_pause: 'ev.wakeup_reason_ended_during_pause',
};

const STEP_STATES: Record<string, string> = {
  to_discuss: 'ev.step_state_to_discuss',
  in_progress: 'ev.step_state_in_progress',
  done: 'ev.step_state_done',
};

const UNANSWERED_CAUSES: Record<EventDataOf<'request_unanswered'>['cause'], string> = {
  seat_left: 'ev.request_unanswered',
  crew_removed: 'ev.request_unanswered_crew',
  past_closed: 'ev.request_unanswered_past',
};

function stepLine(key: string, d: EventDataOf<'step_added' | 'step_removed' | 'step_status'>, state = '') {
  const who = readableName(actorName(d));
  return sysLine('fil', null, who, tp(key, { who, text: d.body, state }));
}

const WEEKDAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

function cadenceText(code: string | undefined) {
  if (code === 'once') return tp('ev.wakeup_once');
  const every = /^every (\d+)([hm])$/.exec(code || '');
  if (every) return tp(every[2] === 'h' ? 'ev.wakeup_every_h' : 'ev.wakeup_every_m', { n: every[1] });
  const days = /^days ([1-7](?:,[1-7])*)$/.exec(code || '');
  if (days) return days[1].split(',').map((n) => tp(`rev.day_short_${WEEKDAYS[Number(n) - 1]}`)).join(', ');
  return code;
}

// System actor is not a named withdrawer; keep team threads anonymous.
function stopText(d: EventDataOf<'wake'>) {
  const who = d.actor?.kind === 'system' ? '' : actorName(d);
  if (d.reason === 'withdrawn') {
    return who ? tp('ev.wakeup_withdrawn_by', { n: d.number, qui: readableName(who) })
      : tp('ev.wakeup_withdrawn', { n: d.number });
  }
  if (d.reason === 'missed_during_pause') {
    const when = d.next_fire_at ? dateTime(d.next_fire_at) : '';
    const text = String(d.text || '').trim();
    if (when && text) return tp('ev.wakeup_missed_at_text', { n: d.number, when, text });
    if (when) return tp('ev.wakeup_missed_at', { n: d.number, when });
    if (text) return tp('ev.wakeup_missed_text', { n: d.number, text });
    return tp('ev.wakeup_missed', { n: d.number });
  }
  const key = d.reason && Object.hasOwn(STOP_REASONS, d.reason) ? STOP_REASONS[d.reason] : null;
  return tp('ev.wakeup_stopped', { n: d.number, raison: key ? tp(key) : d.reason });
}

function occurrenceText(d: EventDataOf<'wake'>) {
  const base = tp('ev.wakeup', { n: d.number, texte: d.text });
  if (d.empty_seats && d.empty_seats.length > 0) {
    return tn('ev.wakeup_empty_seat', d.empty_seats.length, { base, seats: d.empty_seats.join(', ') });
  }
  if (d.delivered_to === 0 && d.seats && d.seats.length > 0) {
    return tn('ev.wakeup_empty_seat', d.seats.length, { base, seats: d.seats.join(', ') });
  }
  return base;
}

export const NOTICE_RENDERERS = {
  wake: (d: EventDataOf<'wake'>, first: ThreadLine) => {
    if (d.what === 'set' && d.number != null) {
      return sysLine('reveil', null, null,
        tp('ev.wakeup_set', { n: d.number, qui: readableName(actorName(d)), texte: d.text, cadence: cadenceText(d.cadence) }));
    }
    if (d.what === 'stop' && d.number != null) {
      return sysLine('reveil', null, null, stopText(d));
    }
    if (d.what === 'occurrence' || d.cause === 'turn_cut_resume') {
      if (d.number != null) {
        return sysLine('reveil', null, null, occurrenceText(d));
      }
      return sysLine('reveil', null, null, d.text || first.content || '');
    }
    if (d.number == null) {
      return scheduledWakeupRendering(first)
        || sysLine('reveil', null, null, d.text || first.content || '');
    }
    return sysLine('reveil', null, null, occurrenceText(d));
  },
  question_reminder: (d: EventDataOf<'question_reminder'>, first: ThreadLine) => {
    const at = d.remind_at ? new Date(d.remind_at) : null;
    if (!at || Number.isNaN(at.getTime())) {
      return { famille: 'question', ton: null, qui: null, texte: first.content || '' };
    }
    const when = at.toLocaleString(languageLocale(),
      { dateStyle: 'short', timeStyle: 'short' }).replace(/\u202f|\u00a0/g, ' ');
    return { famille: 'question', ton: null, qui: null, texte: tp('ev.question_reminder', { quand: when }) };
  },
  question_expired: (d: EventDataOf<'question_expired'>) => sysLine('question', null, null, tp(d.answers ? 'ev.question_expired_settled' : 'ev.question_expired', {})),
  answer_missing: (d: EventDataOf<'answer_missing'>) => {
    const awaited = (d.seats || []).map((name) => tp('ev.answer_missing_seat', { name }));
    if (d.owner_awaited) awaited.push(tp('ev.answer_missing_owner'));
    return sysLine('question', 'warn', null, awaited.length
      ? tp('ev.answer_missing', { n: d.thread_id, qui: awaited.join(tp('ev.answer_missing_or')) })
      : tp('ev.answer_missing_no_one', { n: d.thread_id }));
  },
  request_unanswered: (d: EventDataOf<'request_unanswered'>) => sysLine('question', 'warn', null, tp(UNANSWERED_CAUSES[d.cause] || 'ev.request_unanswered', { n: d.request_id })),
  crew_paused: (d: EventDataOf<'crew_paused'>) => {
    const seats = (d.seats || []).map((name) => tp('ev.crew_paused_seat', { name })).join(tp('ev.crew_paused_and'));
    return sysLine('echec', 'warn', null, seats
      ? tp('ev.crew_paused', { crew: d.crew_name || '', seats })
      : tp('ev.crew_paused_bare', { crew: d.crew_name || '' }));
  },
  question_closed: (d: EventDataOf<'question_closed'>) => {
    const who = readableName(actorName(d));
    return sysLine('question', null, who, tp('ev.closed_question', { qui: who }));
  },
  waiting_turn: (d: EventDataOf<'waiting_turn'>, first: ThreadLine) => {
    const who = d.session ? sessionName(d.session) : null;
    const count = Array.isArray(d.message_ids) ? d.message_ids.length : 0;
    const since = d.since ? dateTime(d.since) : '';
    const base = who ? tp('ev.waiting_turn', { qui: who }) : tp('ev.waiting_turn_bare');
    const sincePart = since ? tp('ev.waiting_turn_since', { quand: since }) : '';
    const countPart = count > 0 ? tn('ev.n_messages_waiting', count) : '';
    return {
      famille: 'waiting_turn',
      ton: null,
      qui: who,
      texte: base + sincePart + countPart,
      libelle: awaitingDelivery(first) ? tp('ev.remis') : null,
    };
  },
  step_added: (d: EventDataOf<'step_added'>) => stepLine('ev.step_added', d),
  step_removed: (d: EventDataOf<'step_removed'>) => stepLine('ev.step_removed', d),
  step_status: (d: EventDataOf<'step_status'>) => (d.from === d.to
    ? stepLine('ev.step_updated', d)
    : stepLine('ev.step_status', d, tp(STEP_STATES[d.to]))),
  secret_for_human: (d: EventDataOf<'secret_for_human'>) => {
    const who = readableName(actorName(d));
    const label = d.label != null ? String(d.label).trim() : '';
    return {
      famille: 'secret',
      ton: 'accent',
      qui: who,
      texte: label
        ? tp('ev.secret_for_human', { qui: who, label })
        : tp('ev.secret_for_human_bare', { qui: who }),
    };
  },
  invite_pending: (d: EventDataOf<'invite_pending'>) => {
    const owner = String(d.owner_name || '').trim() || tp('ev.a_session');
    const agent = String(d.agent_name || '').trim() || tp('ev.a_session');
    const requester = readableName(d.requester_handle);
    return {
      famille: 'arrivee',
      ton: 'warn',
      qui: null,
      texte: tp('ev.invite_pending', { owner, agent, requester }),
    };
  },
  invite_approved: (d: EventDataOf<'invite_approved'>) => {
    const owner = String(d.owner_name || '').trim() || tp('ev.a_session');
    const agent = String(d.agent_name || '').trim() || tp('ev.a_session');
    const team = String(d.team_name || '').trim();
    const key = d.action === 'lend_team'
      ? (team ? 'ev.invite_approved_team' : 'ev.invite_approved_team_bare')
      : 'ev.invite_approved_thread';
    return sysLine('arrivee', 'live', owner, tp(key, { owner, agent, team }));
  },
  invite_refused: (d: EventDataOf<'invite_refused'>) => {
    const owner = String(d.owner_name || '').trim() || tp('ev.a_session');
    const agent = String(d.agent_name || '').trim() || tp('ev.a_session');
    return sysLine('sortie', null, owner, tp('ev.invite_refused', { owner, agent }));
  },
  gateway_proposal: (d: EventDataOf<'gateway_proposal'>, first: ThreadLine) => {
    const action = d.action === 'rearm' || d.action === 'extend' || d.action === 'revoke' ? d.action : 'create';
    const rawContent = String((first && first.content) || '');
    let name = String(d.name || '').trim();
    if (!name) {
      const m = rawContent.match(/"([^"]+)"/);
      if (m) name = m[1].trim();
    }
    if (!name) return null;
    const rawAuthor = first && first.author && (first.author.session_role || first.author.session_code || first.author.handle || first.author.name);
    let rawRequester = d.requester || rawAuthor || '';
    if (!rawRequester) {
      const m = rawContent.match(/^(\S+)\s+proposed\b/);
      if (m) rawRequester = m[1];
    }
    const who = readableName(rawRequester);
    const hours = Number(d.duration_h) || 0;
    const duration = hours && hours % 24 === 0
      ? tp('pt.gw_prop_days', { n: hours / 24 })
      : tp('pt.gw_prop_hours', { n: hours });
    return {
      famille: 'arrivee',
      ton: 'warn',
      qui: who,
      texte: tp(`ev.gw_prop_${action}`, { qui: who, nom: name, duree: duration }),
    };
  },
  gateway_proposal_decided: (d: EventDataOf<'gateway_proposal_decided'>, first: ThreadLine) => {
    let action = d.action === 'rearm' || d.action === 'extend' || d.action === 'revoke' ? d.action : 'create';
    let state = d.state === 'rejected' ? 'rejected' : 'approved';
    let name = String(d.name || '').trim();
    let decidedBy = String(d.decided_by || '').trim();
    let reason = String(d.reason || '').trim();
    if (!name || !decidedBy) {
      const rawContent = String((first && first.content) || '');
      const m = rawContent.match(/^Guest gateway "([^"]+)" (?:(rearm|extension|revocation) )?proposed by \S+ was (approved|declined) by ([^:]+?)(?::\s*(.+))?$/);
      if (m) {
        if (!name) name = m[1].trim();
        if (m[2] === 'rearm') action = 'rearm';
        else if (m[2] === 'extension') action = 'extend';
        else if (m[2] === 'revocation') action = 'revoke';
        if (!d.state) state = m[3] === 'declined' ? 'rejected' : 'approved';
        if (!decidedBy) decidedBy = m[4].trim();
        if (!reason && m[5]) reason = m[5].trim();
      }
    }
    if (!name || !decidedBy) return null;
    const par = readableName(decidedBy);
    const sentence = tp(`ev.gw_prop_${state}_${action}`, { par, nom: name })
      + (state === 'rejected' && reason ? ` — ${reason}` : '');
    return {
      famille: state === 'approved' ? 'arrivee' : 'sortie',
      ton: state === 'approved' ? 'live' : null,
      qui: par,
      texte: sentence,
    };
  },
};
