// @ts-check
/*
 * Odea v2 — events-notices-pure.js: the lines about wake-ups, questions, secrets, pending invitations and guest-gateway
 * proposals.
 * Each renderer takes the `event_data` and the line, and returns `{famille, ton, qui, texte,
 * ...}`, or null to leave the line to the neutral rendering (the server's text). Pure.
 */

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { dateTime } from '../wakeups/wakeups-display-pure.js';
import { actorName, awaitingDelivery, readableName } from './events-shared-pure.js';

/** @typedef {import('./events-shared-pure.js').ThreadLine} ThreadLine */
/** @typedef {import('./events-shared-pure.js').EventRendering} EventRendering */

/**
 * The data of the event named K, as the server serves it (one shape per event name).
 * @template {keyof import('../../../tests/front/types/api.generated.js').EventDataByName} K
 * @typedef {import('../../../tests/front/types/api.generated.js').EventDataByName[K]} EventDataOf
 */


/**
 * The scheduling line of a wake-up, from its server sentence ("Wakeup #41 scheduled for
 * 2026-12-08T08:28:04Z."), as a short local line ("Réveil 41 programmé pour le 08/12
 * 09:28", Paris time); null for any other content.
 */
/**
 * @param {ThreadLine | null | undefined} m
 * @returns {EventRendering | null}
 */
export function scheduledWakeupRendering(m) {
  const sm = /^Wakeup #(\d+) scheduled for (\S+?)\.?$/.exec((m && m.content) || '');
  const when = sm ? dateTime(sm[2]) : '';
  if (!sm || !when) return null;
  return { famille: 'reveil', ton: null, qui: null,
    texte: tp('ev.wakeup_scheduled', { n: sm[1], quand: when }) };
}

/** The stop codes of a wake-up, and the text that says each. */
/** @type {Record<string, string>} */
const STOP_REASONS = {
  thread_closed: 'ev.wakeup_reason_thread_closed',
  thread_archived: 'ev.wakeup_reason_thread_archived',
  missing_recipient: 'ev.wakeup_reason_missing_recipient',
};

const WEEKDAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

/**
 * How often a wake-up rings, from the code of its line: `once`, `every 2h`, `every 5m` or
 * `days 1,3` (1 = Monday). Any other value is shown as it is.
 * @param {string | undefined} code
 */
function cadenceText(code) {
  if (code === 'once') return tp('ev.wakeup_once');
  const every = /^every (\d+)([hm])$/.exec(code || '');
  if (every) return tp(every[2] === 'h' ? 'ev.wakeup_every_h' : 'ev.wakeup_every_m', { n: every[1] });
  const days = /^days ([1-7](?:,[1-7])*)$/.exec(code || '');
  if (days) return days[1].split(',').map((n) => tp(`rev.day_short_${WEEKDAYS[Number(n) - 1]}`)).join(', ');
  return code;
}

/**
 * The line of a stopped wake-up. A team thread names nobody for a withdrawal.
 * @param {EventDataOf<'wake'>} d
 */
function stopText(d) {
  // The system actor stands for no one in particular: it is not a withdrawer.
  const who = d.actor?.kind === 'system' ? '' : actorName(d);
  if (d.reason === 'withdrawn') {
    return who ? tp('ev.wakeup_withdrawn_by', { n: d.number, qui: readableName(who) })
      : tp('ev.wakeup_withdrawn', { n: d.number });
  }
  const key = d.reason && Object.hasOwn(STOP_REASONS, d.reason) ? STOP_REASONS[d.reason] : null;
  return tp('ev.wakeup_stopped', { n: d.number, raison: key ? tp(key) : d.reason });
}

/** The renderers of this family, keyed by event kind. */
export const NOTICE_RENDERERS = {
  /** @param {EventDataOf<'wake'>} d @param {ThreadLine} first */
  wake: (d, first) => {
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
  /** @param {EventDataOf<'question_reminder'>} d @param {ThreadLine} first */
  question_reminder: (d, first) => {
    // `remind_at` in the event data, shown in local time; the raw content is only a fallback.
    const at = d.remind_at ? new Date(d.remind_at) : null;
    if (!at || Number.isNaN(at.getTime())) {
      return { famille: 'question', ton: null, qui: null, texte: first.content || '' };
    }
    const when = at.toLocaleString(currentAppLanguage() === 'en' ? 'en-GB' : 'fr-FR',
      { dateStyle: 'short', timeStyle: 'short' });
    return { famille: 'question', ton: null, qui: null, texte: tp('ev.question_reminder', { quand: when }) };
  },
  /** @param {EventDataOf<'question_closed'>} d */
  question_closed: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'question', ton: null, qui: who, texte: tp('ev.closed_question', { qui: who }) };
  },
  /** @param {EventDataOf<'waiting_turn'>} d @param {ThreadLine} first */
  waiting_turn: (d, first) => {
    // The server's text; "remis ✅" when the session has received the messages (its ✅
    // reaction on the line).
    return { famille: 'neutre', ton: null, qui: null, texte: first.content || '',
      libelle: awaitingDelivery(first) ? tp('ev.remis') : null };
  },
  /** @param {EventDataOf<'secret_for_human'>} d */
  secret_for_human: (d) => {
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
  /** @param {EventDataOf<'invite_pending'>} d */
  invite_pending: (d) => {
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
  /** @param {EventDataOf<'gateway_proposal'>} d @param {ThreadLine} first */
  gateway_proposal: (d, first) => {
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
  /** @param {EventDataOf<'gateway_proposal_decided'>} d @param {ThreadLine} first */
  gateway_proposal_decided: (d, first) => {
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
