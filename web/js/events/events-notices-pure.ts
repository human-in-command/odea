import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { dateTime } from '../wakeups/wakeups-display-pure.ts';
import { actorName, awaitingDelivery, readableName } from './events-shared-pure.ts';
import type { EventPayload, EventRendering, ThreadLine } from './events-shared-pure.ts';

type EventDataOf<K extends keyof import('../../../tests/front/types/api.generated.js').EventDataByName> =
  import('../../../tests/front/types/api.generated.js').EventDataByName[K];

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
};

const WEEKDAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

// Map known cadence codes ('once', 'every Nh/Nm', 'days 1..7', 1 = Monday); pass others through.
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
  const key = d.reason && Object.hasOwn(STOP_REASONS, d.reason) ? STOP_REASONS[d.reason] : null;
  return tp('ev.wakeup_stopped', { n: d.number, raison: key ? tp(key) : d.reason });
}

export const NOTICE_RENDERERS = {
  wake: (d: EventDataOf<'wake'>, first: ThreadLine) => {
    if (d.number == null) {
      return scheduledWakeupRendering(first)
        || { famille: 'reveil', ton: null, qui: null, texte: first.content || '' };
    }
    if (d.what === 'set') {
      return { famille: 'reveil', ton: null, qui: null,
        texte: tp('ev.wakeup_set', { n: d.number, qui: readableName(actorName(d)), texte: d.text, cadence: cadenceText(d.cadence) }) };
    }
    if (d.what === 'stop') {
      return { famille: 'reveil', ton: null, qui: null, texte: stopText(d) };
    }
    return { famille: 'reveil', ton: null, qui: null, texte: tp('ev.wakeup', { n: d.number, texte: d.text }) };
  },
  question_reminder: (d: EventDataOf<'question_reminder'>, first: ThreadLine) => {
    // Prefer structured `remind_at` in local time; fall back to raw content.
    const at = d.remind_at ? new Date(d.remind_at) : null;
    if (!at || Number.isNaN(at.getTime())) {
      return { famille: 'question', ton: null, qui: null, texte: first.content || '' };
    }
    const when = at.toLocaleString(currentAppLanguage() === 'en' ? 'en-GB' : 'fr-FR',
      { dateStyle: 'short', timeStyle: 'short' });
    return { famille: 'question', ton: null, qui: null, texte: tp('ev.question_reminder', { quand: when }) };
  },
  question_closed: (d: EventDataOf<'question_closed'>) => {
    const who = readableName(actorName(d));
    return { famille: 'question', ton: null, qui: who, texte: tp('ev.closed_question', { qui: who }) };
  },
  waiting_turn: (d: EventDataOf<'waiting_turn'>, first: ThreadLine) => {
    // Show "remis" badge once session marks delivery with ✅ reaction.
    return { famille: 'neutre', ton: null, qui: null, texte: first.content || '',
      libelle: awaitingDelivery(first) ? tp('ev.remis') : null };
  },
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
