// @ts-check
/*
 * Odea v2 — for-you-sections-pure.js: the interactive side of "For You": selection and
 * stacking of questions, gestures, progress, reconnection and signature/change detection of
 * the cards. Pure: no DOM, no network.
 */

import { tn, tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { normalizePermissions, permissionLabel } from '../threads/gateway-pure.js';
import { contextAlerts } from '../sessions/sessions-pure.js';
import { deckEntries, deckSignature, plainDecks } from './for-you-deck-pure.js';
import { permissionSignature } from '../threads/permission-pure.js';
import { threadWorkingInfo, threadBackgroundJobInfo } from '../activity/activity-threads-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouPayloadJSON} Payload */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouQuestionJSON} Question */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouThreadJSON} PayloadThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouAgentInviteJSON} AgentInvite */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiForYouGatewayProposalJSON} GatewayProposal */
/** @typedef {import('../../../tests/front/types/api.generated.js').ForYouUnapprovedRepoJSON} UnapprovedRepo */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiReconnectStartedJSON} ReconnectStarted */
/**
 * A thread card of "For You": a thread of the payload, or one the user follows, which the
 * screen builds from the thread list (`followed`, without the fields only the payload has).
 * @typedef {'last_message_kind' | 'me_participant' | 'context_projects' | 'background_job_agents'
 *   | 'has_background_job' | 'last_message_author' | 'last_message_silent'} PayloadOnlyKey
 * @typedef {Omit<PayloadThread, PayloadOnlyKey | 'next_wakeup' | 'mark' | 'last_message_id'
 *     | 'last_visible_message_id'>
 *   & Partial<Pick<PayloadThread, PayloadOnlyKey>>
 *   & {next_wakeup: {at: string, body: string, recurring?: boolean} | null,
 *     mark: PayloadThread['mark'] | import('../../../tests/front/types/api.generated.js').Apiv3ThreadMark,
 *     last_message_id: number | null, last_visible_message_id?: number | null,
 *     followed?: boolean}} ForYouThread
 */
/**
 * The last read as the screen keeps it: the payload with every list present.
 * @typedef {'abandoned_handoffs' | 'compactions' | 'context_sessions' | 'decks'
 *   | 'disconnections' | 'documents' | 'enrollments' | 'factor_changes' | 'gateway_proposals'
 *   | 'join_requests' | 'launch_consents' | 'new_logins' | 'pending_agent_invites' | 'permissions' | 'project_alerts'
 *   | 'questions' | 'unapproved_repositories'} ListKey
 * @typedef {{[K in ListKey]: NonNullable<Payload[K]>} & Pick<Payload, 'badge' | 'short_code' | 'guide' | 'unread'>
 *   & {all_questions: Question[], threads: ForYouThread[], code_to_set: string}} ForYouData
 */

/**
 * Put `id` "later": it goes last.
 * @param {number[] | null | undefined} tard
 * @param {number} id
 */
export function later(tard, id) {
  return (tard || []).filter((x) => x !== id).concat([id]);
}

export const MAX_SEGMENTS = 16;

/** @typedef {{segments: string[], part?: undefined} | {segments?: undefined, part: number}} Progress */

/**
 * The progress bar: `faits` decided here, `aTrancher` with the top card at rank `ici` (-1:
 * none), `tard` put later. Returns the list of segments (`fait`, `ici`, `''`, `tard`), or `{
 * part }` (0 to 1) when there would be too many to read.
 * @param {number} facts
 * @param {number} toDecide
 * @param {number} tard
 * @param {number} here
 * @returns {Progress}
 */
export function progressValue(facts, toDecide, tard, here) {
  const total = facts + toDecide + tard;
  if (!total) return { segments: [] };
  if (total > MAX_SEGMENTS) return { part: facts / total };
  const s = [];
  for (let i = 0; i < facts; i++) s.push('fait');
  for (let i = 0; i < toDecide; i++) s.push(i === here ? 'ici' : '');
  for (let i = 0; i < tard; i++) s.push('tard');
  return { segments: s };
}

/** Below this (px), a press that moves remains a tap. */
export const CLICK_THRESHOLD = 10;
/** Beyond this (px), a clear swipe counts as a gesture. */
export const GESTURE_THRESHOLD = 80;

/**
 * The gesture of a finger, from its final displacement (`dx`, `dy`) and the largest gap
 * reached (`parcouru`): `clic` if it never exceeded the tap threshold, `tard` (to the left),
 * `suivante` (upward), otherwise `rien`. A finger that slid then came back is not a click:
 * an option never leaves from a swipe.
 * @param {number} dx
 * @param {number} dy
 * @param {number} traveled
 */
export function classifyGesture(dx, dy, traveled) {
  const ax = Math.abs(dx), ay = Math.abs(dy);
  const far = Math.max(traveled || 0, Math.hypot(dx, dy));
  if (far < CLICK_THRESHOLD) return 'clic';
  if (dx <= -GESTURE_THRESHOLD && ax > ay) return 'tard';
  if (dy <= -GESTURE_THRESHOLD && ay > ax) return 'suivante';
  return 'rien';
}

/**
 * The "the rest" line under the pile on phones: what waits under the cards, as counts; empty
 * when there is nothing.
 * @param {{access?: number, requests?: number, sessions?: number, decks?: number,
 *   documents?: number, threads?: number}} c
 */
export function remainderSummary(c) {
  const p = [];
  if (c.access) p.push(tn('pt.rest_access', c.access));
  if (c.requests) p.push(tn('pt.rest_requests', c.requests));
  if (c.sessions) p.push(tn('pt.rest_sessions', c.sessions));
  if (c.decks) p.push(tn('pt.rest_decks', c.decks));
  if (c.documents) p.push(tn('pt.rest_docs', c.documents));
  if (c.threads) p.push(tn('pt.rest_threads', c.threads));
  return p.join(' · ');
}

// -- Enter on phones ----------------------------------------------------------------

/**
 * Enter typed in the text field of a card: does it send the answer? On desktop yes, without
 * Shift; on phones never: Enter makes a new line and the answer leaves by its button.
 * @param {string} keyStroke
 * @param {boolean} maj
 * @param {boolean} phone
 * @param {boolean} [repeat]
 */
export function enterSends(keyStroke, maj, phone, repeat = false) {
  // A held key never sends: the Enter that chose an option moved the focus to the field, its
  // repeats land there.
  return keyStroke === 'Enter' && !maj && !phone && !repeat;
}

// -- the card no longer closes ------------------------------------------------------

/**
 * The body of a question: on desktop, in full; on phones, folded if it overflows, and an
 * opened fold stays open.
 * @param {boolean} phone
 * @param {boolean} expanded
 * @param {boolean} overflows
 */
export function bodyMode(phone, expanded, overflows) {
  if (!phone) return 'entier';
  if (expanded) return 'deplie';
  return overflows ? 'replie' : 'entier';
}

/**
 * Whether the content of a box is taller than the box (a 2 px tolerance for rounding).
 * @param {number} scrollHeight
 * @param {number} clientHeight
 */
export function overflowsBox(scrollHeight, clientHeight) {
  return scrollHeight > clientHeight + 2;
}

/**
 * Whether the top card takes its height (`tall`) on the phone: its content overflows the
 * screen. Never on desktop.
 * @param {boolean} phone
 * @param {number} scrollHeight
 * @param {number} clientHeight
 */
export function cardIsTall(phone, scrollHeight, clientHeight) {
  return phone && overflowsBox(scrollHeight, clientHeight);
}

/**
 * The title of "For You" when a tool is cut off on a machine (without a waiting decision).
 * @param {NonNullable<Payload['disconnections']>} deco
 */
export function disconnectionsTitle(deco) {
  if (deco.length === 1) return tp('pt.deco_one', { outil: deco[0].tool_name, machine: deco[0].machine });
  return tp('pt.deco_many', { n: deco.length });
}

/**
 * A reconnection flow of a cut-off tool, as any of the reconnect routes answers it.
 * @typedef {Partial<ReconnectStarted> & {step: string}} ReconnectStream
 */
/**
 * @typedef {{view: 'bouton' | 'attente' | 'lien' | 'fait', button?: string, line?: string,
 *   code?: boolean, follow: boolean, cancel?: boolean, error?: boolean}} ReconnectCard
 */

/**
 * What the card of a cut-off tool shows of its reconnection (`flux`: GET
 * /api/v3/ui/reconnects/<id>, or null). `view`: `bouton` (Reconnect, or Retry after a
 * failure), `attente` (the machine is working), `lien` (open the page; `code`: paste the
 * code), `fait`. `line`: the state sentence; `follow`: reread the flow.
 * @param {ReconnectStream | null | undefined} stream
 * @param {string} [machineName]
 * @returns {ReconnectCard}
 */
export function reconnectState(stream, machineName) {
  const machineEntry = machineName || tp('pt.reco_machine');
  if (!stream) return { view: 'bouton', button: tp('pt.reco_btn'), line: '', follow: false };
  switch (stream.step) {
    case 'request':
    case 'requested':
      return { view: 'attente', line: tp('pt.reco_starting', { poste: machineEntry }), follow: true, cancel: true };
    case 'link':
      return { view: 'lien', code: !!stream.awaiting_code, follow: true, cancel: true,
        line: stream.awaiting_code ? '' : tp('pt.reco_waiting_page') };
    case 'code':
    case 'verification':
      return { view: 'attente', line: tp('pt.reco_checking', { poste: machineEntry }), follow: true, cancel: false };
    case 'done':
      return { view: 'fait', line: tp('pt.reco_done', { msg: stream.message || tp('pt.reco_reconnected') }),
        follow: false };
    default: {
      const what = /** @type {Record<string, string>} */ ({ failed: tp('pt.reco_failed'), expired: tp('pt.reco_expired'), cancelled: tp('pt.reco_cancelled') })[stream.step] || tp('pt.reco_stopped');
      return { view: 'bouton', button: tp('pt.reco_retry'), follow: false, error: stream.step !== 'cancelled',
        line: `${what}${stream.message ? ` : ${stream.message}` : ''}` };
    }
  }
}

/**
 * What the card of a cut-off tool draws, as one string: the card is redrawn only when it
 * changes. A redraw under the mouse swallows a click and wipes a field being typed in, and
 * the flow is reread every 2 s while it is followed.
 * @param {ReconnectStream | null | undefined} stream
 * @param {boolean} sending
 * @param {{status?: number} | null | undefined} error
 */
export function reconnectPaintKey(stream, sending, error) {
  const f = stream || /** @type {Partial<ReconnectStream>} */ ({});
  return JSON.stringify([f.id || '', f.step || '', f.url || '', f.user_code || '',
    !!f.awaiting_code, f.message || '', !!sending, error ? (error.status || 1) : 0]);
}

/**
 * The questions of a read to notify: those whose `request_id` was never seen. Each one is
 * marked seen (`seen`, a Set, is updated). A quiet read (`quiet`: the first read, or the
 * first one after a Work / Personal filter change, whose questions arrive all at once) marks
 * without notifying. A question about to be answered automatically notifies nothing and stays
 * unseen: it notifies if it comes back to the person.
 * @template {{request_id: number, auto_departs_at?: string}} Q
 * @param {(Q | null)[] | null | undefined} questions
 * @param {Set<number>} seen
 * @param {boolean} quiet
 * @returns {Q[]}
 */
export function newQuestionsToNotify(questions, seen, quiet) {
  /** @type {Q[]} */
  const out = [];
  for (const q of questions || []) {
    if (!q || q.auto_departs_at || seen.has(q.request_id)) continue;
    seen.add(q.request_id);
    if (!quiet) out.push(q);
  }
  return out;
}

/**
 * How many questions wait for the person: not yet answered from here (`done`, a Set) and not
 * about to be answered automatically.
 * @param {{ request_id: number, auto_departs_at?: string }[] | null | undefined} questions
 * @param {Set<number | string>} [done]
 */
export function waitingQuestionCount(questions, done) {
  return (questions || []).filter((q) => !(done && done.has(q.request_id)) && !q.auto_departs_at).length;
}

/**
 * The fields that move every minute: they update in place and do not count in a signature.
 */
const noAge = (/** @type {string} */ k, /** @type {unknown} */ v) => (
  k === 'age_min' || k === 'measured_at' ? undefined : v);

/**
 * What "For You" displays, in two parts compared from one reread to the next: `top` (the
 * decisions still open outside `fait`, access, requests, sessions beyond the threshold,
 * documents) and `threads`. Ages move every minute and are updated in place: they do not count.
 * A reread that only changes threads only redraws the threads: the top card, its fold and
 * its input stay.
 * @param {Partial<ForYouData> | null} [d]
 * @param {Set<number | string> | null} [done]
 */
export function forYouParts(d, done) {
  const x = d || /** @type {Partial<ForYouData>} */ ({});
  const openOnes = (x.questions || []).filter((q) => !(done && done.has(q.request_id)));
  const alerts = contextAlerts(x.context_sessions).map(
    (/** @type {NonNullable<Payload['context_sessions']>[number]} */ s) => [s.session_id,
      'percent' in s.metrics ? s.metrics.percent : undefined]);
  return {
    top: JSON.stringify([openOnes, x.compactions || [], alerts, x.join_requests || [],
      x.new_logins || [], !!x.short_code, x.enrollments || [], x.abandoned_handoffs || [],
      x.factor_changes || [], x.guide || null,
      // a choice set on a deck card changes what it has left to review: its card stays
      plainDecks(x).map((d) => [d.id, d.to_review, d.spaces || [], !!d.all_spaces]),
      deckEntries(x, done || undefined).map(({ deck: d }) => [deckSignature(d), d.spaces || [], !!d.all_spaces]),
      (x.permissions || []).map((p) => [permissionSignature(p), p.spaces || [], !!p.all_spaces]),
      x.launch_consents || [],
      (x.disconnections || []).map((d) => [d.id, d.reason]),
      (x.project_alerts || []).map((a) => [a.id, a.kind, a.new_version, a.spaces || [], !!a.all_spaces]),
      (x.pending_agent_invites || []).map((i) => [i.id, i.thread_id, i.target_agent_id, i.team_id, i.reason, i.spaces || [], !!i.all_spaces]),
      (x.gateway_proposals || []).map((g) => [g.id, g.thread_id, g.action || 'create', g.target_gateway_id || null, g.read_up_to || null, g.name, g.duration_h, g.history_scope, g.permissions || 'read_write', g.spaces || [], !!g.all_spaces]),
      (x.unapproved_repositories || []).map((r) => [r.machine, r.key, r.path, r.name, (r.tools || []).join(','), r.spaces || [], !!r.all_spaces])], noAge),
    threads: JSON.stringify(x.threads || [], noAge),
  };
}

// -- an in-place update, what stays and what changes --------------------------------

/**
 * The signature of a question as a card displays it, ages aside; `but` is the goal of its
 * thread (the thread tooltip on the card). Two reads giving the same signature give the same
 * card.
 * @param {Question | null | undefined} q
 * @param {string | null | undefined} goal
 */
export function questionSignature(q, goal) {
  return JSON.stringify([q || null, goal || null], noAge);
}

/**
 * The signature of a thread as a card displays it, ages aside. `unread`: the "new" state
 * comes from the browser (what it has read), not from the server.
 * @param {ForYouThread | null | undefined} f
 * @param {boolean} unread
 */
export function threadSignature(f, unread) {
  return JSON.stringify([f || null, !!unread], noAge);
}

/**
 * Compares what is displayed with what must be. `before`: Map key → signature (what is drawn,
 * in order); `after`: list of `{ key, sig }` in the wanted order. Returns `kept` (same
 * key, same signature: the node stays), `changed` (same key, other signature: the node is
 * redone), `added`, `removed`, and `moved` (true if the kept cards no longer
 * follow one another in the same order: they must be placed again).
 * @template K
 * @param {Map<K, string> | null | undefined} before
 * @param {{key: K, sig: string}[] | null | undefined} after
 */
export function compareKeys(before, after) {
  /** @type {K[]} */
  const kept = [];
  /** @type {K[]} */
  const changed = [];
  /** @type {K[]} */
  const added = [];
  const wantedOnes = new Set();
  for (const { key, sig } of after || []) {
    wantedOnes.add(key);
    if (!before || !before.has(key)) added.push(key);
    else if (before.get(key) === sig) kept.push(key);
    else changed.push(key);
  }
  const drawnOnes = before ? [...before.keys()] : [];
  const removed = drawnOnes.filter((c) => !wantedOnes.has(c));
  const remain = new Set([...kept, ...changed]);
  const previousOne = drawnOnes.filter((c) => remain.has(c));
  const newItem = (after || []).map((x) => x.key).filter((c) => remain.has(c));
  const moved = previousOne.length !== newItem.length || previousOne.some((c, i) => c !== newItem[i]);
  return { kept, changed, added, removed, moved };
}

/**
 * What becomes of the top card after a reread. `before`: the one drawn (`{ rid, sig }`, or
 * null); `after`: the one needed (or null). `garder`: same question, nothing changed: the
 * node stays, with its text, fold and selection; `refaire`: same question, a field changed:
 * the card is redone in place, without entering again; `entrer`: another question (or the
 * first): only that one plays its entrance; `rien`: no more card.
 * @param {{rid: number, sig: string | undefined} | null} before
 * @param {{rid: number, sig: string | null} | null} after
 */
export function cardAction(before, after) {
  if (!after) return 'rien';
  if (!before || before.rid !== after.rid) return 'entrer';
  return before.sig === after.sig ? 'garder' : 'refaire';
}

/**
 * The age of a timestamp in whole minutes (`nowStampMs`: the corrected server clock): the count
 * the server's `age_min` used to show. Computed here, the field is no longer sent (it
 * prevented the 304 of the poll). null: unreadable timestamp.
 * @param {string | null | undefined} iso
 * @param {number} nowStampMs
 */
export function ageMinute(iso, nowStampMs) {
  // Some browsers only read 3 fraction digits (noyau.parse): the server's microseconds are
  // trimmed.
  const d = Date.parse(String(iso == null ? '' : iso).replace(/(\.\d{3})\d+/, '$1'));
  return Number.isFinite(d) ? Math.max(0, Math.floor((nowStampMs - d) / 60000)) : null;
}

/**
 * The two follow-ups under a question: one click answers with this fixed text and asks the
 * agent to ask the same question differently.
 */
export const RESTARTS = [
  { get label() { return tp('pt.relance_concise'); },
    get text() { return tp('pt.relance_concise_text'); } },
  { get label() { return tp('pt.relance_context'); },
    get text() { return tp('pt.relance_context_text'); } },
];

/**
 * Computes the effective badge count for the "For You" tab, ensuring pending team agent
 * invites are always reflected even if the server badge is absent or behind.
 * @param {Partial<ForYouData> | null | undefined} data
 * @param {number} [openQuestionsCount]
 */
export function forYouBadgeCount(data, openQuestionsCount = 0) {
  const pending = ((data && data.pending_agent_invites) || []).length +
    ((data && data.gateway_proposals) || []).length +
    ((data && data.unapproved_repositories) || []).length;
  if (data && data.badge != null) {
    return Math.max(Number(data.badge) || 0, pending);
  }
  return (Number(openQuestionsCount) || 0) + pending;
}

/**
 * Formats a pending team agent invite record into display fields for the 1-click approval card.
 * @param {Partial<AgentInvite> | null | undefined} inv
 */
export function pendingInviteView(inv) {
  const rawReq = String((inv && inv.requester_handle) || '').trim();
  const requester = (rawReq.includes('@') ? rawReq.split('@')[0] : rawReq) || tp('pt.an_agent');
  const agentName = String((inv && inv.target_agent_name) || '').trim() || tp('pt.an_agent');
  const machineName = String((inv && inv.target_machine_name) || '').trim();
  const threadSubject = String((inv && inv.thread_subject) || '').trim();
  const teamName = String((inv && inv.team_name) || '').trim();
  const reason = inv && inv.reason ? String(inv.reason).trim() : '';
  return {
    id: inv ? inv.id : null,
    requester,
    agentName,
    machineName,
    threadId: inv ? inv.thread_id : null,
    threadSubject,
    teamId: inv ? inv.team_id : null,
    teamName,
    reason,
    createdAt: inv ? inv.created_at : null,
    title: tp('pt.pending_invite_title', { requester, agent: agentName, subject: threadSubject }),
    agentMeta: [machineName, tp('pt.pending_invite_private')].filter(Boolean).join(' · '),
    teamMeta: teamName ? tp('pt.pending_invite_team', { team: teamName }) : '',
  };
}

/**
 * Formats a pending guest gateway proposal into display fields for its approval card.
 * @param {Partial<GatewayProposal> | null | undefined} p
 */
export function gatewayProposalView(p) {
  const rawReq = String((p && p.requester_handle) || '').trim();
  const requester = (rawReq.includes('@') ? rawReq.split('@')[0] : rawReq) || tp('pt.an_agent');
  const action = p && (p.action === 'rearm' || p.action === 'extend' || p.action === 'revoke') ? p.action : 'create';
  const name = String((p && p.name) || '').trim();
  const hours = Number(p && p.duration_h) || 0;
  const duration = hours && hours % 24 === 0 ? tp('pt.gw_prop_days', { n: hours / 24 }) : tp('pt.gw_prop_hours', { n: hours });
  const historyLabel = p && p.history_scope === 'all' ? tp('pt.gw_prop_history_all') : tp('pt.gw_prop_history_since');
  const permissions = normalizePermissions(p && p.permissions);
  const permissionsLabel = permissionLabel(permissions);
  const targetGatewayId = p && p.target_gateway_id != null ? Number(p.target_gateway_id) : null;
  const targetSuffix = targetGatewayId ? ` (#${targetGatewayId})` : '';
  const readUpTo = p && p.read_up_to != null && Number(p.read_up_to) > 0 ? Number(p.read_up_to) : null;
  const eyebrow = action === 'rearm' ? tp('pt.gw_prop_eyebrow_rearm')
    : action === 'extend' ? tp('pt.gw_prop_eyebrow_extend')
    : action === 'revoke' ? tp('pt.gw_prop_eyebrow_revoke')
    : tp('pt.gw_prop_eyebrow');
  const title = action === 'rearm' ? tp('pt.gw_prop_title_rearm', { requester, name })
    : action === 'extend' ? tp('pt.gw_prop_title_extend', { requester, name })
    : action === 'revoke' ? tp('pt.gw_prop_title_revoke', { requester, name, target: targetSuffix })
    : tp('pt.gw_prop_title', { requester, name });
  const hint = action === 'rearm' ? tp('pt.gw_prop_hint_rearm')
    : action === 'extend' ? tp('pt.gw_prop_hint_extend')
    : action === 'revoke' ? tp('pt.gw_prop_hint_revoke')
    : tp('pt.gw_prop_hint');
  const approvedTitle = action === 'rearm' ? tp('pt.gw_prop_approved_rearm', { name })
    : action === 'extend' ? tp('pt.gw_prop_approved_extend', { name })
    : action === 'revoke' ? tp('pt.gw_prop_approved_revoke', { name })
    : tp('pt.gw_prop_approved', { name });
  return {
    action,
    targetGatewayId,
    readUpTo,
    readUpToLabel: readUpTo ? tp('pt.gw_prop_read_up_to', { id: readUpTo }) : null,
    eyebrow,
    title,
    hint,
    approvedTitle,
    requester,
    name,
    threadSubject: String((p && p.thread_subject) || '').trim() || `#${(p && p.thread_id) || ''}`,
    duration,
    historyLabel,
    permissions,
    permissionsLabel,
  };
}

/**
 * Computes the spinning-diamond activity view for a thread card in For You,
 * using the server-computed transitive working state fields (`has_working_agent`,
 * `working_via`, `working_agents`).
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadWorking(f) {
  return threadWorkingInfo(f);
}

/**
 * Computes the background-job pulsing-dots view for a thread card in For You,
 * using the server-computed transitive background job fields (`has_background_job`,
 * `background_job_agents`).
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadBackgroundJob(f) {
  return threadBackgroundJobInfo(f);
}

/**
 * Does the signed-in human take part in this "For You" thread? The server says it
 * (`me_participant`, the rule of the thread list), which files a thread between agents apart
 * from their own threads, as the thread column does. A thread only followed (`followed`) is not
 * participated. The field absent (older server): participated, as before.
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadTakesPart(f) {
  if (!f || f.followed) return false;
  return f.me_participant !== false;
}

/**
 * Formats an unapproved repository entry into localized display fields for the
 * 1-click Approve / Ignore card in "For You".
 * @param {Partial<UnapprovedRepo> | null | undefined} repo
 * @param {string} [lang]
 */
export function unapprovedRepositoryView(repo, lang = currentAppLanguage()) {
  const isFr = lang === 'fr';
  const machine = String((repo && repo.machine) || '').trim();
  const path = String((repo && (repo.path || repo.key)) || '').trim();
  const key = String((repo && (repo.key || repo.path)) || '').trim();
  const cleanPath = path.replace(/\\+/g, '/').replace(/\/+$/, '');
  const fallbackName = cleanPath ? cleanPath.slice(cleanPath.lastIndexOf('/') + 1) : '';
  const name = String((repo && repo.name) || '').trim() || fallbackName || key;
  const tools = repo && Array.isArray(repo.tools) ? repo.tools.filter(Boolean) : [];
  const requestedAt = (repo && repo.requested_at) || null;
  const id = `${machine}:${key}`;
  const title = isFr
    ? (machine ? `Approuver le dépôt ${name} sur ${machine} ?` : `Approuver le dépôt ${name} ?`)
    : (machine ? `Approve repository ${name} on ${machine}?` : `Approve repository ${name}?`);
  return {
    id,
    machineId: (repo && repo.machine_id) || null,
    machine,
    key,
    path,
    name,
    tools,
    requestedAt,
    eyebrow: isFr ? 'Approbation de dépôt' : 'Repository approval',
    title,
    approveLabel: isFr ? 'Approuver' : 'Approve',
    ignoreLabel: isFr ? 'Ignorer' : 'Ignore',
    approvedToast: isFr
      ? (machine ? `Dépôt ${name} approuvé sur ${machine}.` : `Dépôt ${name} approuvé.`)
      : (machine ? `Approved repository ${name} on ${machine}.` : `Approved repository ${name}.`),
    ignoredToast: isFr
      ? (machine ? `Dépôt ${name} ignoré sur ${machine}.` : `Dépôt ${name} ignoré.`)
      : (machine ? `Ignored repository ${name} on ${machine}.` : `Ignored repository ${name}.`),
  };
}

/**
 * Hero title for "For You" when unapproved repositories await owner approval.
 * @param {number} count
 * @param {string} [lang]
 */
export function unapprovedRepositoriesTitle(count, lang = currentAppLanguage()) {
  const n = Number(count) || 0;
  if (lang === 'fr') {
    return n === 1 ? '1 dépôt à approuver' : `${n} dépôts à approuver`;
  }
  return n === 1 ? '1 repository to approve' : `${n} repositories to approve`;
}

/**
 * Hero subtitle for "For You" when unapproved repositories await owner approval.
 */
export function unapprovedRepositoriesHero(lang = currentAppLanguage()) {
  return lang === 'fr'
    ? 'Approuve ou ignore ces dépôts pour autoriser ou bloquer les sessions agents dessus.'
    : 'Approve or ignore these repositories to allow or block agent sessions on them.';
}
