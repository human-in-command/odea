// @ts-check

import { tn, tp, currentAppLanguage } from '../i18n/i18n-pure.js';
import { normalizePermissions, permissionLabel } from '../threads/gateway-pure.js';
import { contextAlerts } from '../sessions/sessions-pure.ts';
import { deckEntries, deckSignature, plainDecks } from './for-you-deck-pure.js';
import { permissionSignature } from '../threads/permission-pure.js';
import { threadWorkingInfo, threadBackgroundJobInfo } from '../activity/activity-threads-pure.ts';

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
 *   & {all_questions: Question[], threads: ForYouThread[], code_to_set: string,
 *     tints?: Payload['tints'] | null}} ForYouData
 */

export const CLICK_THRESHOLD = 10;
export const GESTURE_THRESHOLD = 104;

/**
 * @param {number} dx
 * @param {number} dy
 * @param {number} traveled
 */
export function classifyGesture(dx, dy, traveled) {
  const ax = Math.abs(dx), ay = Math.abs(dy);
  const far = Math.max(traveled || 0, Math.hypot(dx, dy));
  if (far < CLICK_THRESHOLD) return 'clic';
  if (dx <= -GESTURE_THRESHOLD && ax > ay) return 'suiv';
  if (dx >= GESTURE_THRESHOLD && ax > ay) return 'reco';
  return 'rien';
}

/**
 * @param {string} keyStroke
 * @param {boolean} maj
 * @param {boolean} phone
 * @param {boolean} [repeat]
 */
export function enterSends(keyStroke, maj, phone, repeat = false) {
  // Ignore key repeat so holding Enter after picking an option does not send.
  return keyStroke === 'Enter' && !maj && !phone && !repeat;
}

/**
 * @param {NonNullable<Payload['disconnections']>} deco
 */
export function disconnectionsTitle(deco) {
  if (deco.length === 1) return tp('pt.deco_one', { tool: deco[0].tool_name, machine: deco[0].machine });
  return tp('pt.deco_many', { n: deco.length });
}

/**
 * @typedef {Partial<ReconnectStarted> & {step: string}} ReconnectStream
 */
/**
 * @typedef {{view: 'bouton' | 'attente' | 'lien' | 'fait', button?: string, line?: string,
 *   code?: boolean, follow: boolean, cancel?: boolean, error?: boolean}} ReconnectCard
 */

/**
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
 * Redraw only when the card changes: a redraw under the mouse swallows a click and wipes
 * a field being typed in.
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
 * @param {{ request_id: number, auto_departs_at?: string }[] | null | undefined} questions
 * @param {Set<number | string>} [done]
 */
export function waitingQuestionCount(questions, done) {
  return (questions || []).filter((q) => !(done && done.has(q.request_id)) && !q.auto_departs_at).length;
}

/**
 * @param {{ questions?: Question[] | null, decks?: {id: number}[] | null, badge?: number | null }} read
 * @param {(requestId: number) => boolean} gone
 */
export function withoutGone(read, gone) {
  const questions = read.questions || [];
  const decks = read.decks || [];
  const keptQuestions = questions.filter((q) => !gone(q.request_id));
  const keptDecks = decks.filter((d) => !gone(-d.id));
  const counted = questions.filter((q) => gone(q.request_id) && !q.auto_departs_at).length
    + decks.length - keptDecks.length;
  return { questions: keptQuestions, decks: keptDecks,
    badge: read.badge == null ? read.badge : Math.max(0, read.badge - counted) };
}

const noAge = (/** @type {string} */ k, /** @type {unknown} */ v) => (
  k === 'age_min' || k === 'measured_at' ? undefined : v);

/** @param {unknown} val @returns {boolean} */
function hasVolatileAgeKey(val) {
  if (!val || typeof val !== 'object') return false;
  if (Array.isArray(val)) {
    for (let i = 0; i < val.length; i++) if (hasVolatileAgeKey(val[i])) return true;
    return false;
  }
  const rec = /** @type {Record<string, unknown>} */ (val);
  if ('age_min' in rec || 'measured_at' in rec) return true;
  for (const k in rec) {
    const child = rec[k];
    if (child && typeof child === 'object' && hasVolatileAgeKey(child)) return true;
  }
  return false;
}

/** @param {unknown} val */
const stringifyNoAge = (val) => (hasVolatileAgeKey(val) ? JSON.stringify(val, noAge) : JSON.stringify(val));

/** @param {Partial<ForYouData> | null} [d] @param {Set<number | string> | null} [done] @returns {string} */
export function forYouTopSignature(d, done) {
  const x = d || /** @type {Partial<ForYouData>} */ ({});
  const openOnes = (x.questions || []).filter((q) => !(done && done.has(q.request_id)));
  const alerts = contextAlerts(x.context_sessions).map(
    (/** @type {NonNullable<Payload['context_sessions']>[number]} */ s) => [s.session_id,
      'percent' in s.metrics ? s.metrics.percent : undefined]);
  return stringifyNoAge([openOnes, x.compactions || [], alerts, x.join_requests || [],
    x.new_logins || [], !!x.short_code, x.enrollments || [], x.abandoned_handoffs || [],
    x.factor_changes || [], x.guide || null,
    plainDecks(x).map((d) => [d.id, d.reader?.state, d.reader?.remaining, d.reader?.unread, d.spaces || [], !!d.all_spaces]),
    deckEntries(x).map(({ deck: d }) => [deckSignature(d), d.spaces || [], !!d.all_spaces]),
    (x.permissions || []).map((p) => [permissionSignature(p), p.spaces || [], !!p.all_spaces]),
    x.launch_consents || [],
    (x.disconnections || []).map((d) => [d.id, d.reason]),
    (x.project_alerts || []).map((a) => [a.id, a.kind, a.new_version, a.spaces || [], !!a.all_spaces]),
    (x.pending_agent_invites || []).map((i) => [i.id, i.thread_id, i.target_agent_id, i.team_id, i.reason, i.spaces || [], !!i.all_spaces]),
    (x.gateway_proposals || []).map((g) => [g.id, g.thread_id, g.action || 'create', g.target_gateway_id || null, g.read_up_to || null, g.name, g.duration_h, g.history_scope, g.permissions || 'read_write', g.spaces || [], !!g.all_spaces]),
    (x.unapproved_repositories || []).map((r) => [r.machine, r.key, r.path, r.name, (r.tools || []).join(','), r.spaces || [], !!r.all_spaces])]);
}

/** @param {Partial<ForYouData> | null} [d] @returns {string} */
export function forYouThreadsSignature(d) {
  const x = d || /** @type {Partial<ForYouData>} */ ({});
  return stringifyNoAge(x.threads || []);
}

/**
 * @param {Partial<ForYouData> | null} [d]
 * @param {Set<number | string> | null} [done]
 */
export function forYouParts(d, done) {
  return {
    top: forYouTopSignature(d, done),
    threads: forYouThreadsSignature(d),
  };
}

/**
 * @param {Question | null | undefined} q
 * @param {string | null | undefined} goal
 */
export function questionSignature(q, goal) {
  return stringifyNoAge([q || null, goal || null]);
}

/**
 * @param {ForYouThread | null | undefined} f
 * @param {boolean} unread
 */
export function threadSignature(f, unread) {
  return stringifyNoAge([f || null, !!unread]);
}

/**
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
 * @param {{rid: number, sig: string | undefined} | null} before
 * @param {{rid: number, sig: string | null} | null} after
 */
export function cardAction(before, after) {
  if (!after) return 'rien';
  if (!before || before.rid !== after.rid) return 'entrer';
  return before.sig === after.sig ? 'garder' : 'refaire';
}

/**
 * Strip >3 sub-ms digits for browsers whose Date.parse rejects them; avoids server age_min (breaks 304).
 * @param {string | null | undefined} iso
 * @param {number} nowStampMs
 */
export function ageMinute(iso, nowStampMs) {
  const d = Date.parse(String(iso == null ? '' : iso).replace(/(\.\d{3})\d+/, '$1'));
  return Number.isFinite(d) ? Math.max(0, Math.floor((nowStampMs - d) / 60000)) : null;
}

export const RESTARTS = [
  { get label() { return tp('pt.relance_concise'); },
    get text() { return tp('pt.relance_concise_text'); } },
  { get label() { return tp('pt.relance_context'); },
    get text() { return tp('pt.relance_context_text'); } },
];

/**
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
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadWorking(f) {
  return threadWorkingInfo(f);
}

/**
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadBackgroundJob(f) {
  return threadBackgroundJobInfo(f);
}

/**
 * Followed threads are not participated; absent me_participant (old server) defaults to true.
 * @param {Partial<ForYouThread> | null | undefined} f
 */
export function forYouThreadTakesPart(f) {
  if (!f || f.followed) return false;
  return f.me_participant !== false;
}

/**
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

export function unapprovedRepositoriesHero(lang = currentAppLanguage()) {
  return lang === 'fr'
    ? 'Approuve ou ignore ces dépôts pour autoriser ou bloquer les sessions agents dessus.'
    : 'Approve or ignore these repositories to allow or block agent sessions on them.';
}
