// @ts-check
/*
 * Odea v2 — events-lifecycle-pure.js: the lines about the life of a thread and of its participants: opening,
 * goal, launches, invitations, arrivals, departures, ends, closing, renames.
 * Each renderer takes the `event_data` and the line, and returns `{famille, ton, qui, texte,
 * ...}`, or null to leave the line to the neutral rendering (the server's text). Pure.
 */

import { renderHandoffEvent } from './handoff-events-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { endLabel } from '../sessions/sessions-pure.js';
import { failureReason, isStructuredSpawnRefusal, renderSpawnRefusal } from '../participants/spawn-refusal-pure.js';
import { PROVIDER_LABEL, actorName, detail, becauseNote, chainNote, creditProvider, creditResumption, creditWait, creditWindow, entryReason, readableName, sessionName, zdrSessions, zdrSubscription } from './events-shared-pure.js';

/** @typedef {import('./events-shared-pure.js').EventRendering} EventRendering */
/** @typedef {import('./events-shared-pure.js').EventPayload} EventPayload */
/** @typedef {import('./events-shared-pure.js').ThreadLine} ThreadLine */

/**
 * The data of the event named K, as the server serves it (one shape per event name).
 * @template {keyof import('../../../tests/front/types/api.generated.js').EventDataByName} K
 * @typedef {import('../../../tests/front/types/api.generated.js').EventDataByName[K]} EventDataOf
 */


/**
 * The guest of a gateway line: who was invited, who joined, who was removed.
 * @param {string} event @param {EventPayload} d @returns {string}
 */
const gatewayGuest = (event, d) => String((event === 'invited' ? d.invitee : event === 'joined' ? d.participant : d.removed) || '');

/**
 * The life of a guest by code (`cause == 'gateway'`): the guest is the invitee, the
 * participant or the removed one, the actor the person acting.
 */
/**
 * @param {string} event
 * @param {EventPayload} d
 * @returns {EventRendering | null}
 */
export function gatewayRendering(event, d) {
  const guest = gatewayGuest(event, d);
  const par = actorName(d) ? readableName(actorName(d)) : '';
  const gw = detail(d.gateway);
  const step = gw.step || (event === 'joined' ? 'entry' : null);
  /** @param {string} family @param {string | null} tone @param {string | null} who @param {string} key @returns {EventRendering} */
  const line = (family, tone, who, key) => ({ famille: family, ton: tone, qui: who,
    texte: tp(`ev.guest_${key}`, { qui: guest, par, dans: gw.in || '' }) });
  if (step === 'code') return line('arrivee', null, par, 'code');
  if (step === 'entry') return line('arrivee', 'live', guest, 'entree');
  if (step === 'revoked') return line('sortie', null, par, 'revoque');
  if (step === 'extended') return line('arrivee', null, par, 'prolonge');
  if (step === 'soon') return line('echec', 'warn', null, 'bientot');
  if (step === 'expired') return line('sortie', null, null, gw.never_joined ? 'jamais' : 'expiree');
  return null;
}

/**
 * Was the participant removed by the system itself (a session that ended, a muted one…)?
 * @param {EventPayload} d @returns {boolean}
 */
export function removedBySystem(d) {
  if (['system', 'session_ended', 'muted'].includes(String(d.cause))) return true;
  if (['availability', 'team', 'departure'].includes(String(d.cause))) return false;
  return !!d.actor && d.actor.kind === 'system';
}

/**
 * Leaving the thread, all routes ("domain/events.py::_retrait"), with the display name; the
 * consequences (creation passed on, mandate lifted) stay in the detail.
 */
/** @param {EventPayload} d @returns {string} */
function withdrawalText(d) {
  const who = readableName(d.removed);
  if (d.left_self) return tp('ev.left_thread', { qui: who });
  if (removedBySystem(d)) return tp('ev.left_thread_session_ended', { qui: who, raison: endLabel(d.end_reason) });
  if (d.cause === 'departure') return tp('ev.left_thread_org_departure', { qui: who });
  if (d.cause === 'team') return tp('ev.left_thread_team_removal', { qui: who });
  if (d.cause === 'availability') return tp('ev.no_longer_available_to', { qui: who, equipe: d.team });
  if (d.exited) return tp('ev.went_out', { qui: who });
  return tp('ev.removed_by', { qui: who, par: readableName(actorName(d)) });
}

/**
 * Who left: the name its departure detail carries, else the address.
 * @param {any} d @returns {string}
 */
const leftName = (d) => (d.who_detail && d.who_detail.name) || d.who || '';

/**
 * How long a thread was silent before it closed itself: the days text, else the count.
 * @param {any} d @returns {string|number|undefined}
 */
export const closedColdDays = (d) => (d.days_text ? d.days_text : (d.days > 0 ? d.days : undefined));

/** The renderers of the thread itself (opening, goal, closing, renames), by event kind. */
const THREAD_RENDERERS = {
  /** @param {EventDataOf<'opened'>} d */
  opened: (d) => {
    // "Without me": opened for others, the creator does not enter.
    const link = d.outside ? tp('ev.for') : tp('ev.with');
    const withIt = Array.isArray(d.with) ? `${link}${d.with.map(readableName).join(', ')}` : '';
    const forWhom = d.launch ? tp('ev.to_launch') : withIt;
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who, texte: tp('ev.opened_thread', { qui: who }) + forWhom };
  },
  /** @param {EventDataOf<'goal'>} d */
  goal: (d) => {
    const who = readableName(actorName(d));
    if (d.confirmed) {
      return { famille: 'fil', ton: null, qui: who,
        texte: tp('ev.goal_confirmed', { qui: who, but: d.goal }) };
    }
    return { famille: 'fil', ton: null, qui: who,
      texte: tp(d.previous ? 'ev.goal_replaced' : 'ev.goal_set', { qui: who, but: d.goal }) };
  },
  /** @param {EventDataOf<'closed'>} d */
  closed: (d) => {
    const who = readableName(actorName(d));
    // Conclusion proposed, not required: without it, "Emma a fermé le fil", nothing
    // invented.
    return { famille: 'fermeture', ton: null, qui: who,
      texte: tp('ev.closed_thread', { qui: who }) + (d.conclusion ? tp('ev.conclusion', { texte: d.conclusion }) : '') };
  },
  /** @param {EventDataOf<'closed_cold'>} d */
  closed_cold: (d) => {
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.auto_closed', { jours: closedColdDays(d) }) };
  },
  /** @param {EventDataOf<'closed_no_agent'>} d */
  closed_no_agent: (d) => {
    // The wake-ups the close cancelled are named, never dropped silently.
    const list = Array.isArray(d.wakeups) ? d.wakeups : [];
    const named = list.map((w) => `#${w.number} « ${w.start} »`).join(', ');
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.closed_no_agent') + (list.length ? tp('ev.closed_no_agent_wakeups', { n: list.length, liste: named }) : '') };
  },
  /** @param {EventDataOf<'reopened'>} d */
  reopened: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: d.reason ? tp('ev.reopened_thread', { qui: who, motif: d.reason }) : tp('ev.reopened_thread_bare', { qui: who }) };
  },
  /** @param {EventDataOf<'renamed'>} d */
  renamed: (d) => {
    if (d.session) {
      const who = sessionName(d.session);
      return { famille: 'fil', ton: null, qui: who,
        texte: tp('ev.session_renamed', { qui: who, role: d.role, par: readableName(actorName(d)) }) };
    }
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: tp('ev.thread_renamed', { qui: who, ancien: d.old, nouveau: d.new }) };
  },
  /** @param {EventDataOf<'mandate'>} d */
  mandate: (d) => {
    const who = readableName(actorName(d));
    return { famille: 'mandat', ton: null, qui: who,
      texte: tp('ev.holds_mandate', { qui: who }) };
  },
};

/** The renderers of its participants (launches, invitations, arrivals, departures, ends). */
const PARTICIPANT_RENDERERS = {
  /** @param {EventDataOf<'launch'>} d */
  launch: (d) => {
    const roleName = d.role ? ` ${tp('ev.quoted', { texte: d.role })}` : '';
    const who = readableName(actorName(d));
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.requested_session', { qui: who }) + roleName };
  },
  /** @param {EventDataOf<'launch_done'>} d */
  launch_done: (d) => {
    return { famille: 'arrivee', ton: 'live', qui: null,
      texte: tp('ev.session_launched') + (d.machine ? tp('ev.on_machine', { machine: d.machine }) : '') };
  },
  /** @param {EventPayload} d */
  spawn_refused: (d) => {
    return renderSpawnRefusal(d);
  },
  /** @param {EventDataOf<'launch_failed'>} d @param {ThreadLine} first */
  launch_failed: (d, first) => {
    if (isStructuredSpawnRefusal(first.event, d)) {
      return renderSpawnRefusal(d);
    }
    // The breaker of automatic handoffs: no reason, only how many were given up.
    if (!d.reason && (d.abandoned_auto ?? 0) > 0) {
      return { famille: 'echec', ton: 'warn', qui: null,
        texte: tp('ev.auto_handoffs_suspended', { n: d.abandoned_auto }) };
    }
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.launch_failed', { suite: d.machine ? tp('ev.on_machine', { machine: d.machine }) : '', raison: d.reason }) };
  },
  /** @param {EventDataOf<'invited'>} d */
  invited: (d) => {
    // Alert in the thread of a session blocked on exhausted credit.
    if (d.cause === 'credit_exhausted') {
      const c = detail(d.credit);
      const who = sessionName(c.session);
      if (c.suspended) {
        return { famille: 'echec', ton: 'warn', qui: who,
          texte: tp('ev.waits_suspended', { qui: who, fournisseur: creditProvider(c) }) };
      }
      const u = Math.round(Number(c.utilization) || 100);
      const resumption = creditResumption(c);
      const next = c.target_tool ? tp('ev.auto_switch_to', { outil: c.target_tool }) : creditWait(c);
      return { famille: 'echec', ton: 'warn', qui: who,
        texte: tp('ev.credit_exhausted', { qui: who, fournisseur: creditProvider(c), fenetre: creditWindow(c), pct: u, reprise: resumption, suite: next }) };
    }
    if (d.cause === 'credit_moved') {
      const m = detail(d.credit_moved);
      const who = sessionName(m.session);
      // A line shown to a team: only that the session changed.
      if (!m.tool && !m.provider) {
        return { famille: 'echec', ton: 'warn', qui: who, texte: tp('ev.credit_changed', { qui: who }) };
      }
      const target = m.model ? `${m.tool}/${m.model}` : String(m.tool || '');
      const key = `ev.moved_cause_${m.credit_reason}`;
      const cause = m.credit_reason && tp(key) !== key ? tp(key) : String(m.credit_reason || '');
      const parts = { qui: who, fournisseur: PROVIDER_LABEL(m.provider), cible: target, cause };
      return { famille: 'echec', ton: 'warn', qui: who,
        texte: tp(cause ? 'ev.credit_moved' : 'ev.credit_moved_bare', parts) };
    }
    if (d.cause === 'turn_cut_wait') {
      const c = detail(d.credit);
      const who = sessionName(c.session);
      // A line shown to a team names no subscription.
      const text = creditProvider(c) ? tp('ev.turn_cut_wait', { qui: who, fournisseur: creditProvider(c) }) : tp('ev.turn_cut_wait_bare', { qui: who });
      return { famille: 'echec', ton: 'warn', qui: who, texte: text };
    }
    if (d.cause === 'zdr') {
      // A client's project meets a subscription that is not ZDR (domain/thread_zdr.go).
      const z = detail(d.zdr);
      return z.client
        ? { famille: 'echec', ton: 'warn', qui: null,
          texte: tp('ev.zdr_client', { qui: zdrSessions(z), abonnement: zdrSubscription(z) }) }
        : { famille: 'zdr', ton: 'warn', qui: null,
          texte: tp('ev.zdr_talk', { abonnement: zdrSubscription(z) }) };
    }
    if (d.cause === 'wake_failed') {
      const w = detail(d.wake_fail);
      return { famille: 'echec', ton: 'warn', qui: sessionName(w.session),
        texte: tp('ev.wake_failed', { qui: sessionName(w.session), raison: failureReason(w) }) };
    }
    if (d.cause === 'handoff') {
      return renderHandoffEvent(detail(d.handoff), readableName);
    }
    if (d.pending === 'expired') {
      return { famille: 'arrivee', ton: null, qui: null,
        texte: tp('ev.invitation_expired', { invite: readableName(d.invitee), qui: readableName(actorName(d)) }) };
    }
    if (d.pending === 'accepted') {
      const who = readableName(d.invitee);
      return { famille: 'arrivee', ton: 'live', qui: who,
        texte: tp('ev.invited_by', { qui: who, par: readableName(actorName(d)) }) + entryReason(d) };
    }
    const pendingWait = d.pending === 'pending' ? tp('ev.pending_dash') : '';
    const who = readableName(d.invitee);
    return { famille: 'arrivee', ton: d.pending === 'pending' ? null : 'live', qui: who,
      texte: tp('ev.invited_by', { qui: who, par: readableName(actorName(d)) }) + entryReason(d) + pendingWait };
  },
  /** @param {EventDataOf<'joined'>} d */
  joined: (d) => {
    const who = readableName(d.participant);
    // A launched session whose launcher imposed a choice: by whom, and why.
    const note = d.cause === 'launch' ? becauseNote(d) + chainNote(d) : '';
    const launcher = note && actorName(d) ? tp('ev.launched_by', { qui: readableName(actorName(d)) }) : '';
    if (d.cause === 'launch') {
      return { famille: 'arrivee', ton: 'live', qui: who,
        texte: tp('ev.joined_thread', { qui: who }) + launcher + note };
    }
    // Came in by itself: the line says so, and why (#943).
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.came_on_own', { qui: who }) + entryReason(d) };
  },
  /** @param {EventDataOf<'removed'>} d */
  removed: (d) => {
    const who = readableName(d.removed);
    return { famille: 'sortie', ton: null, qui: who, texte: withdrawalText(d) };
  },
  /** @param {EventDataOf<'left'>} d */
  left: (d) => {
    if (d.auto) return null; // automatic departure: the server's text (neutral)
    const who = readableName(leftName(d));
    return { famille: 'sortie', ton: null, qui: who,
      texte: tp('ev.left_thread', { qui: who }) + (d.reason ? tp('ev.reason_label', { raison: d.reason }) : '') };
  },
  /** @param {EventDataOf<'end_requested'>} d */
  end_requested: (d) => {
    return { famille: 'sortie', ton: null, qui: null,
      texte: tp('ev.end_requested', { qui: readableName(actorName(d)), session: sessionName(d.session) }) };
  },
  /** @param {EventDataOf<'end_done'>} d */
  end_done: (d) => {
    const who = sessionName(d.session);
    return { famille: 'sortie', ton: null, qui: who, texte: tp('ev.ended', { qui: who }) };
  },
  /** @param {EventDataOf<'end_failed'>} d */
  end_failed: (d) => {
    // An end that failed before any session was known: only the action is.
    if (!d.session && Number(d.action) > 0) {
      return { famille: 'echec', ton: 'warn', qui: null,
        texte: tp('ev.orphan_end_failed', { action: d.action, raison: d.reason }) };
    }
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.end_failed', { session: sessionName(d.session), raison: d.reason }) };
  },
};

/** The renderers of this family, keyed by event kind. */
export const LIFECYCLE_RENDERERS = { ...THREAD_RENDERERS, ...PARTICIPANT_RENDERERS };
