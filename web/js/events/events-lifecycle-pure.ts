import { renderHandoffEvent } from './handoff-events-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { endLabel } from '../sessions/sessions-pure.ts';
import { failureReason, isStructuredSpawnRefusal, renderSpawnRefusal } from '../participants/spawn-refusal-pure.ts';
import { PROVIDER_LABEL, actorName, detail, becauseNote, chainNote, creditProvider, creditResumption, creditWait, creditWindow, entryReason, readableName, sessionName, zdrSessions, zdrSubscription } from './events-shared-pure.ts';
import type { EventPayload, EventRendering, ThreadLine } from './events-shared-pure.ts';

type EventDataOf<K extends keyof import('../../../tests/front/types/api.generated.js').EventDataByName> =
  import('../../../tests/front/types/api.generated.js').EventDataByName[K];

const gatewayGuest = (event: string, d: EventPayload): string =>
  String((event === 'invited' ? d.invitee : event === 'joined' ? d.participant : d.removed) || '');

const sysLine = (family: string, tone: string | null, who: string | null, text: string): EventRendering =>
  ({ famille: family, ton: tone, qui: who, texte: text });

export function gatewayRendering(event: string, d: EventPayload): EventRendering | null {
  const guest = gatewayGuest(event, d);
  const par = actorName(d) ? readableName(actorName(d)) : '';
  const gw = detail(d.gateway);
  const step = gw.step || (event === 'joined' ? 'entry' : null);
  const line = (family: string, tone: string | null, who: string | null, key: string): EventRendering =>
    sysLine(family, tone, who, tp(`ev.guest_${key}`, { qui: guest, par, dans: gw.in || '' }));
  if (step === 'code') return line('arrivee', null, par, 'code');
  if (step === 'entry') return line('arrivee', 'live', guest, 'entree');
  if (step === 'revoked') return line('sortie', null, par, 'revoque');
  if (step === 'extended') return line('arrivee', null, par, 'prolonge');
  if (step === 'soon') return line('echec', 'warn', null, 'bientot');
  if (step === 'expired') return line('sortie', null, null, gw.never_joined ? 'jamais' : 'expiree');
  return null;
}

export function removedBySystem(d: EventPayload): boolean {
  if (['system', 'session_ended', 'muted'].includes(String(d.cause))) return true;
  if (['availability', 'team', 'departure'].includes(String(d.cause))) return false;
  return !!d.actor && d.actor.kind === 'system';
}

function withdrawalText(d: EventPayload): string {
  const who = readableName(d.removed);
  if (d.left_self) return tp('ev.left_thread', { qui: who });
  if (removedBySystem(d)) return tp('ev.left_thread_session_ended', { qui: who, raison: endLabel(d.end_reason) });
  if (d.cause === 'departure') return tp('ev.left_thread_org_departure', { qui: who });
  if (d.cause === 'team') return tp('ev.left_thread_team_removal', { qui: who });
  if (d.cause === 'availability') return tp('ev.no_longer_available_to', { qui: who, equipe: d.team });
  if (d.exited) return tp('ev.went_out', { qui: who });
  return tp('ev.removed_by', { qui: who, par: readableName(actorName(d)) });
}

const leftName = (d: { who_detail?: { name?: string | null } | null; who?: string | null }): string =>
  (d.who_detail && d.who_detail.name) || d.who || '';

export const closedColdDays = (d: { days_text?: string | number | null; days?: number | null }): string | number | undefined =>
  (d.days_text ? d.days_text : ((d.days as number) > 0 ? d.days! : undefined));

const THREAD_RENDERERS = {
  access_changed: (d: EventDataOf<'access_changed'>) => {
    const who = readableName(actorName(d));
    const key = d.to === 'invitation' ? 'ev.access_changed_invitation' : 'ev.access_changed_free';
    return sysLine('fil', null, who, tp(key, { qui: who }));
  },
  opened: (d: EventDataOf<'opened'>) => {
    const link = d.outside ? tp('ev.for') : tp('ev.with');
    const withIt = Array.isArray(d.with) ? `${link}${d.with.map(readableName).join(', ')}` : '';
    const forWhom = d.launch ? tp('ev.to_launch') : withIt;
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who, texte: tp('ev.opened_thread', { qui: who }) + forWhom };
  },
  goal: (d: EventDataOf<'goal'>) => {
    const who = readableName(actorName(d));
    const action = d.action || (d.confirmed ? 'confirm' : (d.previous ? 'replace' : 'set'));
    if (action === 'confirm') {
      return sysLine('fil', null, who, tp('ev.goal_confirmed', { qui: who, but: d.goal }));
    }
    if (action === 'achieved') {
      return sysLine('fil', 'live', who, tp('ev.goal_achieved', { qui: who, but: d.goal }));
    }
    if (action === 'clear') {
      return sysLine('fil', null, who, tp('ev.goal_cleared', { qui: who }));
    }
    return sysLine('fil', null, who, tp(action === 'replace' ? 'ev.goal_replaced' : 'ev.goal_set', { qui: who, but: d.goal }));
  },
  closed: (d: EventDataOf<'closed'>) => {
    const who = readableName(actorName(d));
    // Conclusion is optional; never invent one when absent.
    return { famille: 'fermeture', ton: null, qui: who,
      texte: tp('ev.closed_thread', { qui: who }) + (d.conclusion ? tp('ev.conclusion', { texte: d.conclusion }) : '') };
  },
  closed_cold: (d: EventDataOf<'closed_cold'>) => {
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.auto_closed', { jours: closedColdDays(d) }) };
  },
  closed_no_agent: (d: EventDataOf<'closed_no_agent'>) => {
    // Cancelled wake-ups are listed explicitly, never silently dropped.
    const list = Array.isArray(d.wakeups) ? d.wakeups : [];
    const named = list.map((w) => `#${w.number} « ${w.start} »`).join(', ');
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.closed_no_agent') + (list.length ? tp('ev.closed_no_agent_wakeups', { n: list.length, liste: named }) : '') };
  },
  reopened: (d: EventDataOf<'reopened'>) => {
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: d.reason ? tp('ev.reopened_thread', { qui: who, motif: d.reason }) : tp('ev.reopened_thread_bare', { qui: who }) };
  },
  renamed: (d: EventDataOf<'renamed'>) => {
    if (d.session) {
      const who = sessionName(d.session);
      return { famille: 'fil', ton: null, qui: who,
        texte: tp('ev.session_renamed', { qui: who, role: d.role, par: readableName(actorName(d)) }) };
    }
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: tp('ev.thread_renamed', { qui: who, ancien: d.old, nouveau: d.new }) };
  },
  mandate: (d: EventDataOf<'mandate'>) => {
    const who = readableName(actorName(d));
    return sysLine('mandat', null, who, tp('ev.holds_mandate', { qui: who }));
  },
};

const PARTICIPANT_RENDERERS = {
  launch: (d: EventDataOf<'launch'>) => {
    const roleName = d.role ? ` ${tp('ev.quoted', { texte: d.role })}` : '';
    const who = readableName(actorName(d));
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.requested_session', { qui: who }) + roleName };
  },
  launch_done: (d: EventDataOf<'launch_done'>) => {
    return { famille: 'arrivee', ton: 'live', qui: null,
      texte: tp('ev.session_launched') + (d.machine ? tp('ev.on_machine', { machine: d.machine }) : '') };
  },
  spawn_refused: (d: EventPayload) => {
    return renderSpawnRefusal(d);
  },
  launch_failed: (d: EventDataOf<'launch_failed'>, first: ThreadLine) => {
    if (isStructuredSpawnRefusal(first.event, d)) {
      return renderSpawnRefusal(d);
    }
    // Auto-handoff circuit breaker omits reason and reports abandoned count only.
    if (!d.reason && (d.abandoned_auto ?? 0) > 0) {
      return { famille: 'echec', ton: 'warn', qui: null,
        texte: tp('ev.auto_handoffs_suspended', { n: d.abandoned_auto }) };
    }
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.launch_failed', { suite: d.machine ? tp('ev.on_machine', { machine: d.machine }) : '', raison: d.reason }) };
  },
  invited: (d: EventDataOf<'invited'>) => {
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
      // Team-visible line hides subscription/tool/provider details.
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
      // Team-visible line omits subscription name.
      const text = creditProvider(c) ? tp('ev.turn_cut_wait', { qui: who, fournisseur: creditProvider(c) }) : tp('ev.turn_cut_wait_bare', { qui: who });
      return { famille: 'echec', ton: 'warn', qui: who, texte: text };
    }
    if (d.cause === 'zdr') {
      // Client project matched a non-ZDR subscription (server/internal/domain/thread_zdr.go).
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
  joined: (d: EventDataOf<'joined'>) => {
    const who = readableName(d.participant);
    const note = d.cause === 'launch' ? becauseNote(d) + chainNote(d) : '';
    const launcher = note && actorName(d) ? tp('ev.launched_by', { qui: readableName(actorName(d)) }) : '';
    if (d.cause === 'launch') {
      return { famille: 'arrivee', ton: 'live', qui: who,
        texte: tp('ev.joined_thread', { qui: who }) + launcher + note };
    }
    // Self-joined participant: include entry reason (#943).
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.came_on_own', { qui: who }) + entryReason(d) };
  },
  removed: (d: EventDataOf<'removed'>) => {
    const who = readableName(d.removed);
    return { famille: 'sortie', ton: null, qui: who, texte: withdrawalText(d) };
  },
  left: (d: EventDataOf<'left'>) => {
    const who = readableName(leftName(d));
    if (d.auto) {
      return { famille: 'sortie', ton: null, qui: who,
        texte: tp('ev.left_thread_auto', { qui: who }) };
    }
    return { famille: 'sortie', ton: null, qui: who,
      texte: tp('ev.left_thread', { qui: who }) + (d.reason ? tp('ev.reason_label', { raison: d.reason }) : '') };
  },
  end_requested: (d: EventDataOf<'end_requested'>) => {
    return { famille: 'sortie', ton: null, qui: null,
      texte: tp('ev.end_requested', { qui: readableName(actorName(d)), session: sessionName(d.session) }) };
  },
  end_done: (d: EventDataOf<'end_done'>) => {
    const who = sessionName(d.session);
    return { famille: 'sortie', ton: null, qui: who, texte: tp('ev.ended', { qui: who }) };
  },
  end_warned: (d: EventDataOf<'end_warned'>) => {
    const who = sessionName(d.session);
    return sysLine('sortie', 'warn', who, tp('ev.end_warned', { qui: who, minutes: d.minutes }));
  },
  end_failed: (d: EventDataOf<'end_failed'>) => {
    // Failure before session existed: report action id only.
    if (!d.session && Number(d.action) > 0) {
      return { famille: 'echec', ton: 'warn', qui: null,
        texte: tp('ev.orphan_end_failed', { action: d.action, raison: d.reason }) };
    }
    return { famille: 'echec', ton: 'warn', qui: null,
      texte: tp('ev.end_failed', { session: sessionName(d.session), raison: d.reason }) };
  },
};

export const LIFECYCLE_RENDERERS = { ...THREAD_RENDERERS, ...PARTICIPANT_RENDERERS };
