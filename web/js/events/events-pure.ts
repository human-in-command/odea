import { DOCUMENT_RENDERERS, documentText } from './events-documents-pure.ts';
import { LIFECYCLE_RENDERERS, closedColdDays, gatewayRendering, removedBySystem } from './events-lifecycle-pure.ts';
import { NOTICE_RENDERERS, scheduledWakeupRendering } from './events-notices-pure.ts';
import {
  actorName, awaitingDelivery, becauseNote, chainNote, creditProvider, creditResumption, creditWait,
  creditWindow, payload, readableName, sessionName, zdrSessions, zdrSubscription,
  detail,
} from './events-shared-pure.ts';
import type { EventPayload, EventRendering, ThreadLine } from './events-shared-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { failureReason, formatSpawnRefusalHeadline, isStructuredSpawnRefusal } from '../participants/spawn-refusal-pure.ts';

export { awaitingDelivery, readableName };
export type { EventPayload, EventRendering, ThreadLine };

export interface ThreadGroup {
  m: ThreadLine;
  members: ThreadLine[];
  rendering: EventRendering | null;
}

export interface DocState {
  state?: string | null;
  settled?: boolean | null;
  filesFollowed?: boolean | null;
  label?: string | null;
  nature?: string | null;
  classe?: string | null;
  question?: string | null;
}

export type KindRenderer = (d: EventPayload, first: ThreadLine) => EventRendering | null;

const KIND_RENDERERS = { ...LIFECYCLE_RENDERERS, ...DOCUMENT_RENDERERS, ...NOTICE_RENDERERS } as Record<string, KindRenderer>;

const invitationByLaunch = (m: ThreadLine | null | undefined): boolean =>
  !!m && m.event === 'invited' && payload(m).cause === 'launch';
const isHandoffLaunchRequested = (m: ThreadLine | null | undefined): boolean => {
  if (!m || m.event !== 'invited') return false;
  const d = payload(m);
  return d.cause === 'handoff' && d.handoff?.stage === 'launch_requested' && Number(d.handoff?.handoff_id) > 0;
};
const isHandoffTakeover = (m: ThreadLine | null | undefined): boolean => {
  if (!m || m.event !== 'invited') return false;
  const d = payload(m);
  const stage = d.handoff?.stage;
  return d.cause === 'handoff' && stage !== 'launch_requested' && stage !== 'note_deposited';
};
const withdrawalBySystem = (m: ThreadLine | null | undefined): boolean =>
  !!m && m.event === 'removed' && removedBySystem(payload(m));
const isDeckFileAddition = (m: ThreadLine | null | undefined): boolean => {
  if (!m || m.kind !== 'system' || m.event !== 'document') return false;
  const d = payload(m);
  return Number(d.files) > 0 && d.document_id != null;
};

// Withdrawn question whose card is outside loaded pages: omit card title.
function loneWithdrawnQuestionRendering(withdrawn: ThreadLine): EventRendering {
  const d = payload(withdrawn);
  const who = readableName(actorName(d));
  return {
    famille: 'question', ton: null, qui: null,
    texte: tp('ev.question_withdrawn_by', { qui: who }) + (d.reason ? ` — ${d.reason}` : ''),
    demande: null, titre: null,
  };
}


export function eventRendering(m: ThreadLine | null | undefined): EventRendering | null {
  if (!m || m.kind !== 'system') return null;
  return groupRendering([m]);
}


function groupRendering(members: ThreadLine[]): EventRendering | null {
  const first = members[0];
  const d = payload(first);
  if (d.cause === 'gateway' && first.event && ['invited', 'joined', 'removed'].includes(first.event)) {
    const rendered = gatewayRendering(first.event, d);
    if (rendered) return rendered;
  }

  const invitationData = members.find(invitationByLaunch);
  if (invitationData) {
    const launch = members.find((m) => m.event === 'launch');
    const launchedBy = launch ? tp('ev.launched_by', { qui: readableName(actorName(payload(launch))) }) : '';
    const who = sessionName(payload(invitationData).invitee);
    return { famille: 'arrivee', ton: 'live', qui: who,
      texte: tp('ev.joined_thread', { qui: who }) + launchedBy + becauseNote(payload(invitationData)) + chainNote(payload(invitationData)) };
  }
  const endDone = members.find((m) => m.event === 'end_done');
  const endRequested = members.find((m) => m.event === 'end_requested');
  const withdrawal = members.find(withdrawalBySystem);
  if (members.length > 1 && (endDone || endRequested || withdrawal)) {
    const session = sessionName((endDone && payload(endDone).session)
      || (endRequested && payload(endRequested).session) || payload(withdrawal).removed);
    const par = endRequested ? tp('ev.by', { qui: readableName(actorName(payload(endRequested))) }) : '';
    return { famille: 'sortie', ton: null, qui: session,
      texte: tp('ev.ended', { qui: session }) + par + (withdrawal ? tp('ev.and_left') : '') };
  }
  const goal = members.find((m) => m.event === 'goal');
  if (goal && first.event === 'opened') {
    const who = readableName(actorName(d));
    return { famille: 'fil', ton: null, qui: who,
      texte: tp('ev.opened_thread_goal', { qui: who, but: payload(goal).goal }) };
  }
  if (members.length > 1 && isHandoffLaunchRequested(first)) {
    const takeover = [...members].reverse().find(isHandoffTakeover);
    if (takeover) {
      const takeoverData = payload(takeover);
      return KIND_RENDERERS.invited(takeoverData, takeover);
    }
  }
  if (first.event === 'request_withdrawn') return loneWithdrawnQuestionRendering(first);
  if (first.kind === 'request' && members.length > 1) {
    const withdrawn = members[1];
    const rd = payload(withdrawn);
    const title = first.summary
      || String(first.content || '').split('\n')[0].trim();
    const whoWithdraws = readableName(actorName(rd));
    return {
      famille: 'question', ton: null, qui: null,
      texte: tp('ev.question_withdrawn_by', { qui: whoWithdraws })
        + (rd.reason ? ` — ${rd.reason}` : ''),
      demande: first,
      quiRetire: whoWithdraws, raison: rd.reason || null, titre: title,
    };
  }

  if (members.length > 1 && isDeckFileAddition(first)) {
    const totalFiles = members.reduce((sum, x) => sum + (Number(payload(x).files) || 0), 0);
    const lastPayload = payload(members[members.length - 1]);
    const mergedData = { ...d, ...lastPayload, files: totalFiles };
    const who = readableName(actorName(mergedData));
    return { famille: 'document', ton: 'accent', qui: who, texte: documentText(mergedData), mergedData };
  }

  // Scheduled wake-up lines omit `event` and `event_data`; match server sentence.
  if (!first.event) {
    const scheduled = scheduledWakeupRendering(first);
    if (scheduled) return scheduled;
  }
  const renderer = first.event && Object.hasOwn(KIND_RENDERERS, first.event) ? KIND_RENDERERS[first.event] : null;
  const rendered = renderer ? renderer(d, first) : null;
  if (rendered) return rendered;
  // Unknown or legacy lines without `event` fall back to neutral server text.
  return { famille: 'neutre', ton: null, qui: null,
    texte: (first && first.content) || '' };
}





export function isBlockLine(m: ThreadLine | null | undefined): boolean {
  return !!m && m.kind === 'system'
    && (m.event === 'block_status' || m.event === 'block_remark');
}

export function isDocumentRemarkLine(m: ThreadLine | null | undefined): boolean {
  return !!m && m.kind === 'system' && m.event === 'document_remark';
}

export function mergeEvents(items: ThreadLine[] | null | undefined): ThreadGroup[] {
  const out: ThreadGroup[] = [];
  for (const m of items || []) {
    const latest = out[out.length - 1];
    if (latest && groupAccepts(latest, m)) {
      latest.members.push(m);
      latest.rendering = groupRendering(latest.members);
      continue;
    }
    const handoffId = isHandoffTakeover(m) ? Number(payload(m).handoff?.handoff_id) : 0;
    if (handoffId > 0) {
      let matched = false;
      for (let i = out.length - 1; i >= 0 && out[i].rendering !== null; i--) {
        const g = out[i];
        if (g.members.length === 1 && isHandoffLaunchRequested(g.members[0])
          && Number(payload(g.members[0]).handoff?.handoff_id) === handoffId) {
          g.members.push(m);
          g.rendering = groupRendering(g.members);
          matched = true;
          break;
        }
      }
      if (matched) continue;
    }
    out.push({ m, members: [m], rendering: eventRendering(m) });
  }
  return out;
}

// Absorb `request_withdrawn` pills even when messages separate the request and its withdrawal.
export function pageWithdrawals(groups: ThreadGroup[] | null | undefined) {
  const values = new Map();
  const lines = new Map();
  for (const g of groups || []) {
    const m = g && g.m;
    if (m && m.event === 'request_withdrawn' && !(g.rendering && g.rendering.demande)) {
      const d = payload(m);
      values.set(Number(d.request_id), { qui: readableName(actorName(d)), raison: d.reason || null });
      lines.set(Number(d.request_id), m.id);
    }
  }
  const absorbed = new Set();
  for (const g of groups || []) {
    const m = g && g.m;
    if (m && m.kind === 'request' && m.removed_at && lines.has(m.id)
      && !(g.rendering && g.rendering.demande)) {
      absorbed.add(lines.get(m.id));
    }
  }
  return { valeurs: values, absorbees: absorbed };
}

// Patch in-memory request on withdrawal so poll renders reduced card without refetching.
export function withdrawnQuestion<T extends object>(question: T, line: ThreadLine): T & { removed_at: string; removal_reason: string | null } {
  const d = payload(line);
  return Object.assign({}, question, { removed_at: line.created_at, removal_reason: d.reason || null });
}

// Mark in-memory request answered immediately without waiting for poll refetch.
export function answeredQuestion<T extends object>(question: T, answer: ThreadLine): T & { answered_at: string } {
  return Object.assign({}, question, { answered_at: answer.created_at });
}

function groupAccepts(group: ThreadGroup, m: ThreadLine): boolean {
  const firstOnes = group.members;
  const first = firstOnes[0];
  const events = firstOnes.map((x) => x.event);
  if (!eventRendering(m)) return false;
  if (!group.rendering) {
    return first.kind === 'request' && firstOnes.length === 1
      && m.event === 'request_withdrawn' && payload(m).request_id === first.id;
  }
  if (events.includes('launch')) {
    return (firstOnes.length === 1 && (m.event === 'launch_done' || invitationByLaunch(m)))
      || (firstOnes.length === 2 && events.includes('launch_done') && invitationByLaunch(m));
  }
  if (invitationByLaunch(first)) return false;
  if (events.includes('end_requested') || events.includes('end_done')) {
    if (events.includes('end_done')) return firstOnes.length === 2 && withdrawalBySystem(m);
    return m.event === 'end_done' || withdrawalBySystem(m);
  }
  if (withdrawalBySystem(first)) return false;
  if (first.event === 'opened') return firstOnes.length === 1 && m.event === 'goal';
  if (isHandoffLaunchRequested(first) && firstOnes.length === 1 && isHandoffTakeover(m)) {
    return Number(payload(first).handoff?.handoff_id) === Number(payload(m).handoff?.handoff_id);
  }
  if (first.kind === 'request') {
    return firstOnes.length === 1 && m.event === 'request_withdrawn'
      && payload(m).request_id === first.id;
  }
  if (isDeckFileAddition(first) && isDeckFileAddition(m)) {
    const d1 = payload(first);
    const d2 = payload(m);
    return Number(d1.document_id) === Number(d2.document_id)
      && readableName(actorName(d1)) === readableName(actorName(d2));
  }
  return false;
}

function launchFailedAlert(d: EventPayload) {
  if (!d.reason && (d.abandoned_auto ?? 0) > 0) {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.auto_handoffs_suspended', { n: d.abandoned_auto }), subtitle: null };
  }
  return { niveau: 'alerte', qui: null,
    action: tp('ev.action_launch_failed', { suite: d.machine ? tp('ev.on_machine', { machine: d.machine }) : '' }),
    subtitle: d.reason || null };
}

function endFailedAlert(d: EventPayload) {
  if (!d.session && Number(d.action) > 0) {
    return { niveau: 'alerte', qui: null, action: tp('ev.action_orphan_end_failed'), subtitle: d.reason || null };
  }
  return { niveau: 'alerte', qui: null,
    action: tp('ev.action_end_failed', { session: sessionName(d.session) }),
    subtitle: d.reason || null };
}

// Hide draft file additions in thread view; keep legacy pills lacking state.
export function isDraftFilePill(m: ThreadLine | null | undefined, docState: DocState | null = null): boolean {
  if (!m || m.kind !== 'system' || m.event !== 'document') return false;
  const d = payload(m);
  if (!(Number(d.files) > 0) || d.action === 'ready') return false;
  return d.state === 'draft' || !!(docState && docState.state === 'draft');
}

export interface EventLevel {
  niveau: string;
  qui: string | null;
  action: string;
  subtitle: string | null;
  nature?: string;
  round?: number | null;
  attachmentIds?: number[];
}

export function classifyEvent(m: ThreadLine | null | undefined, docState: DocState | null = null): EventLevel | null {
  if (!m || m.kind !== 'system' || !m.event) return null;
  const d = payload(m);
  if (m.event === 'document') {
    if (d.feedback || d.archive_action || d.pin_action || d.deleted || d.audience === 'note') return null;
    if (isDraftFilePill(m, docState)) return null;
    // Demote settled docs/decks and followed deck openings to discreet pills.
    if (docState && docState.settled) return null;
    const who = readableName(actorName(d));
    const title = d.title || null;
    if (d.action === 'ready') {
      const round = Number(d.round) > 1 ? Number(d.round) : null;
      const nature = d.nature === 'decide' ? 'decide' : 'read';
      const attachmentIds = Array.isArray(d.attachment_ids)
        ? d.attachment_ids.filter((id) => Number.isInteger(Number(id)) && Number(id) > 0).map(Number)
        : (Array.isArray(d.attachments)
          ? d.attachments.filter((id) => Number.isInteger(Number(id)) && Number(id) > 0).map(Number)
          : []);
      return {
        niveau: 'action',
        qui: who,
        action: tp('ev.action_ready_doc'),
        subtitle: title,
        nature,
        round,
        attachmentIds,
      };
    }
    if (d.deck && !d.files && docState && docState.filesFollowed) return null;
    if (d.files) {
      const n = d.files;
      return { niveau: 'action', qui: who,
        action: tp('ev.action_added_files', { fichiers: tn('ev.n_files', n) }), subtitle: title };
    }
    if (d.version != null) {
      return { niveau: 'action', qui: who,
        action: tp('ev.action_updated', { version: d.version }), subtitle: title };
    }
    if (d.deck) {
      return { niveau: 'action', qui: who,
        action: tp('ev.action_opened_assembly'), subtitle: title };
    }
    return { niveau: 'action', qui: who,
      action: tp('ev.action_added_doc'), subtitle: title };
  }
  if (m.event === 'invited' && d.cause === 'credit_exhausted') {
    const c = detail(d.credit);
    const who = sessionName(c.session);
    if (c.suspended) {
      return { niveau: 'alerte', qui: who,
        action: tp('ev.action_waits_suspended', { fournisseur: creditProvider(c) }),
        subtitle: tp('ev.suspended_resume_hint') };
    }
    const u = Math.round(Number(c.utilization) || 100);
    const resumption = creditResumption(c);
    const next = c.target_tool ? tp('ev.switch_to', { outil: c.target_tool }) : creditWait(c);
    return { niveau: 'alerte', qui: who,
      action: tp('ev.action_blocked', { fournisseur: creditProvider(c) }),
      subtitle: tp('ev.subtitle_window', { fenetre: creditWindow(c), pct: u, reprise: resumption, suite: next }) };
  }
  if (isStructuredSpawnRefusal(m.event, d)) {
    const reason = failureReason(d);
    return {
      niveau: 'alerte',
      qui: null,
      action: formatSpawnRefusalHeadline(d),
      subtitle: reason || null,
    };
  }
  if (m.event === 'launch_failed') return launchFailedAlert(d);
  if (m.event === 'invited' && d.cause === 'zdr' && d.zdr && d.zdr.client) {
    return { niveau: 'alerte', qui: zdrSessions(d.zdr),
      action: tp('ev.action_zdr_client', { abonnement: zdrSubscription(d.zdr) }),
      subtitle: tp('ev.zdr_client_hint') };
  }
  if (m.event === 'invited' && d.cause === 'wake_failed') {
    const w = detail(d.wake_fail);
    return { niveau: 'alerte', qui: sessionName(w.session),
      action: tp('ev.action_wake_failed'), subtitle: failureReason(w) || null };
  }
  if (m.event === 'end_failed') return endFailedAlert(d);
  if (m.event === 'closed_cold') {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.action_auto_closed'),
      subtitle: closedColdDays(d) != null ? tp('ev.no_message_for', { jours: closedColdDays(d) }) : null };
  }
  if (m.event === 'closed_no_agent') {
    return { niveau: 'alerte', qui: null, action: tp('ev.action_closed_no_agent'), subtitle: null };
  }
  if (m.event === 'invited' && d.pending === 'expired') {
    return { niveau: 'alerte', qui: null,
      action: tp('ev.action_invitation_expired'),
      subtitle: tp('ev.invited_by_paren', { qui: readableName(d.invitee), par: readableName(actorName(d)) }) };
  }
  if (m.event === 'invite_pending') {
    const owner = String(d.owner_name || '').trim() || tp('ev.a_session');
    const agent = String(d.agent_name || '').trim() || tp('ev.a_session');
    const requester = readableName(d.requester_handle);
    return {
      niveau: 'alerte',
      qui: null,
      action: tp('ev.action_invite_pending', { owner }),
      subtitle: tp('ev.invite_pending_sub', { agent, requester }),
    };
  }
  return null;
}

export function isPendingInviteForCurrentUser(
  eventData: { owner_user_id?: number | string | null; owner_name?: string | null } | null | undefined,
  currentUser: { id?: number | string | null; display_name?: string | null; login?: string | null } | null | undefined,
): boolean {
  if (!eventData || !currentUser) return false;
  if (eventData.owner_user_id != null && currentUser.id != null) {
    return Number(eventData.owner_user_id) === Number(currentUser.id);
  }
  const owner = String(eventData.owner_name || '').trim().toLowerCase();
  if (!owner) return false;
  const candidates = [currentUser.display_name, currentUser.login]
    .filter(Boolean)
    .map((s) => String(s).trim().toLowerCase());
  return candidates.includes(owner);
}
