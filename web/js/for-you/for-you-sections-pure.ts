import { tn, tp, currentAppLanguage } from '../i18n/i18n-pure.ts';
import { errorStatus } from '../core/core-pure.ts';
import { normalizePermissions, permissionLabel } from '../threads/gateway-pure.ts';
import { contextAlerts } from '../sessions/sessions-pure.ts';
import { deckEntries, deckSignature, plainDecks } from './for-you-deck-pure.ts';
import { permissionSignature } from '../threads/permission-pure.ts';
import { threadWorkingInfo, threadBackgroundJobInfo } from '../activity/activity-threads-pure.ts';

export type Payload = import('../../../tests/front/types/api.generated.js').UiForYouPayloadJSON;
export type Question = import('../../../tests/front/types/api.generated.js').UiForYouQuestionJSON;
export type PayloadThread = import('../../../tests/front/types/api.generated.js').UiForYouThreadJSON;
export type AgentInvite = import('../../../tests/front/types/api.generated.js').UiForYouAgentInviteJSON;
export type GatewayProposal = import('../../../tests/front/types/api.generated.js').UiForYouGatewayProposalJSON;
export type UnapprovedRepo = import('../../../tests/front/types/api.generated.js').ForYouUnapprovedRepoJSON;
export type ReconnectStarted = import('../../../tests/front/types/api.generated.js').UiReconnectStartedJSON;
/**
 * A thread card of "For You": a thread of the payload, or one the user follows, which the
 * screen builds from the thread list (`followed`, without the fields only the payload has).
 */
export type PayloadOnlyKey = 'last_message_kind' | 'me_participant' | 'context_projects' | 'background_job_agents'
  | 'has_background_job' | 'last_message_author' | 'last_message_silent';
export type ForYouThread = Omit<PayloadThread, PayloadOnlyKey | 'next_wakeup' | 'mark' | 'last_message_id'
    | 'last_visible_message_id'>
  & Partial<Pick<PayloadThread, PayloadOnlyKey>>
  & {next_wakeup: {at: string, body: string, recurring?: boolean} | null,
    mark: PayloadThread['mark'] | import('../../../tests/front/types/api.generated.js').Apiv3ThreadMark,
    last_message_id: number | null, last_visible_message_id?: number | null,
    followed?: boolean};
/** The last read as the screen keeps it: the payload with every list present. */
export type ListKey = 'abandoned_handoffs' | 'compactions' | 'context_sessions' | 'decks'
  | 'disconnections' | 'documents' | 'enrollments' | 'factor_changes' | 'gateway_proposals'
  | 'join_requests' | 'launch_consents' | 'new_logins' | 'pending_agent_invites' | 'permissions' | 'project_alerts'
  | 'questions' | 'unapproved_repositories';
export type ForYouData = {[K in ListKey]: NonNullable<Payload[K]>} & Pick<Payload, 'badge' | 'short_code' | 'guide' | 'unread'>
  & {all_questions: Question[], threads: ForYouThread[], code_to_set: string,
    tints?: Payload['tints'] | null};

export const CLICK_THRESHOLD = 10;
export const GESTURE_THRESHOLD = 104;

export function classifyGesture(dx: number, dy: number, traveled: number) {
  const ax = Math.abs(dx), ay = Math.abs(dy);
  const far = Math.max(traveled || 0, Math.hypot(dx, dy));
  if (far < CLICK_THRESHOLD) return 'clic';
  if (dx <= -GESTURE_THRESHOLD && ax > ay) return 'suiv';
  if (dx >= GESTURE_THRESHOLD && ax > ay) return 'reco';
  return 'rien';
}

export function enterSends(keyStroke: string, maj: boolean, phone: boolean, repeat: boolean = false) {
  // Ignore key repeat so holding Enter after picking an option does not send.
  return keyStroke === 'Enter' && !maj && !phone && !repeat;
}

export function disconnectionsTitle(deco: NonNullable<Payload['disconnections']>) {
  if (deco.length === 1) return tp('pt.deco_one', { tool: deco[0].tool_name, machine: deco[0].machine });
  return tp('pt.deco_many', { n: deco.length });
}

export type ReconnectStream = Partial<ReconnectStarted> & {step: string};
export type ReconnectCard = {view: 'bouton' | 'attente' | 'lien' | 'fait', button?: string, line?: string,
  code?: boolean, follow: boolean, cancel?: boolean, error?: boolean};

export function reconnectState(stream: ReconnectStream | null | undefined, machineName?: string): ReconnectCard {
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
      const what = ({ failed: tp('pt.reco_failed'), expired: tp('pt.reco_expired'), cancelled: tp('pt.reco_cancelled') } as Record<string, string>)[stream.step] || tp('pt.reco_stopped');
      return { view: 'bouton', button: tp('pt.reco_retry'), follow: false, error: stream.step !== 'cancelled',
        line: `${what}${stream.message ? ` : ${stream.message}` : ''}` };
    }
  }
}

/**
 * Redraw only when the card changes: a redraw under the mouse swallows a click and wipes
 * a field being typed in.
 */
export function reconnectPaintKey(stream: ReconnectStream | null | undefined, sending: boolean, error: unknown) {
  const f = stream || ({} as Partial<ReconnectStream>);
  return JSON.stringify([f.id || '', f.step || '', f.url || '', f.user_code || '',
    !!f.awaiting_code, f.message || '', !!sending, error ? (errorStatus(error) || 1) : 0]);
}

export function newQuestionsToNotify<Q extends {request_id: number, auto_departs_at?: string}>(questions: (Q | null)[] | null | undefined, seen: Set<number>, quiet: boolean): Q[] {
  const out: Q[] = [];
  for (const q of questions || []) {
    if (!q || q.auto_departs_at || seen.has(q.request_id)) continue;
    seen.add(q.request_id);
    if (!quiet) out.push(q);
  }
  return out;
}

export function waitingQuestionCount(questions: { request_id: number, auto_departs_at?: string }[] | null | undefined, done?: Set<number | string>) {
  return (questions || []).filter((q) => !(done && done.has(q.request_id)) && !q.auto_departs_at).length;
}

export function withoutGone(read: { questions?: Question[] | null, decks?: {id: number}[] | null, badge?: number | null }, gone: (requestId: number) => boolean) {
  const questions = read.questions || [];
  const decks = read.decks || [];
  const keptQuestions = questions.filter((q) => !gone(q.request_id));
  const keptDecks = decks.filter((d) => !gone(-d.id));
  const counted = questions.filter((q) => gone(q.request_id) && !q.auto_departs_at).length
    + decks.length - keptDecks.length;
  return { questions: keptQuestions, decks: keptDecks,
    badge: read.badge == null ? read.badge : Math.max(0, read.badge - counted) };
}

const noAge = (k: string, v: unknown) => (
  k === 'age_min' || k === 'measured_at' ? undefined : v);

function hasVolatileAgeKey(val: unknown): boolean {
  if (!val || typeof val !== 'object') return false;
  if (Array.isArray(val)) {
    for (let i = 0; i < val.length; i++) if (hasVolatileAgeKey(val[i])) return true;
    return false;
  }
  const rec = (val as Record<string, unknown>);
  if ('age_min' in rec || 'measured_at' in rec) return true;
  for (const k in rec) {
    const child = rec[k];
    if (child && typeof child === 'object' && hasVolatileAgeKey(child)) return true;
  }
  return false;
}

const stringifyNoAge = (val: unknown) => (hasVolatileAgeKey(val) ? JSON.stringify(val, noAge) : JSON.stringify(val));

export function forYouTopSignature(d?: Partial<ForYouData> | null, done?: Set<number | string> | null): string {
  const x = d || ({} as Partial<ForYouData>);
  const openOnes = (x.questions || []).filter((q) => !(done && done.has(q.request_id)));
  const alerts = contextAlerts(x.context_sessions).map(
    (s: NonNullable<Payload['context_sessions']>[number]) => [s.session_id,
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

export function forYouThreadsSignature(d?: Partial<ForYouData> | null): string {
  const x = d || ({} as Partial<ForYouData>);
  return stringifyNoAge(x.threads || []);
}

export function forYouParts(d?: Partial<ForYouData> | null, done?: Set<number | string> | null) {
  return {
    top: forYouTopSignature(d, done),
    threads: forYouThreadsSignature(d),
  };
}

export function questionSignature(q: Question | null | undefined, goal: string | null | undefined) {
  return stringifyNoAge([q || null, goal || null]);
}

export function threadSignature(f: ForYouThread | null | undefined, unread: boolean) {
  return stringifyNoAge([f || null, !!unread]);
}

export function compareKeys<K>(before: Map<K, string> | null | undefined, after: {key: K, sig: string}[] | null | undefined) {
  const kept: K[] = [];
  const changed: K[] = [];
  const added: K[] = [];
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

export function cardAction(before: {rid: number, sig: string | undefined} | null, after: {rid: number, sig: string | null} | null) {
  if (!after) return 'rien';
  if (!before || before.rid !== after.rid) return 'entrer';
  return before.sig === after.sig ? 'garder' : 'refaire';
}

/** Strip >3 sub-ms digits for browsers whose Date.parse rejects them; avoids server age_min (breaks 304). */
export function ageMinute(iso: string | null | undefined, nowStampMs: number) {
  const d = Date.parse(String(iso == null ? '' : iso).replace(/(\.\d{3})\d+/, '$1'));
  return Number.isFinite(d) ? Math.max(0, Math.floor((nowStampMs - d) / 60000)) : null;
}

export const RESTARTS = [
  { get label() { return tp('pt.relance_concise'); },
    get text() { return tp('pt.relance_concise_text'); } },
  { get label() { return tp('pt.relance_context'); },
    get text() { return tp('pt.relance_context_text'); } },
];

export function pendingInviteView(inv: Partial<AgentInvite> | null | undefined) {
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

export function gatewayProposalView(p: Partial<GatewayProposal> | null | undefined) {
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

export function forYouThreadWorking(f: Partial<ForYouThread> | null | undefined) {
  return threadWorkingInfo(f);
}

export function forYouThreadBackgroundJob(f: Partial<ForYouThread> | null | undefined) {
  return threadBackgroundJobInfo(f);
}

/** Followed threads are not participated; absent me_participant (old server) defaults to true. */
export function forYouThreadTakesPart(f: Partial<ForYouThread> | null | undefined) {
  if (!f || f.followed) return false;
  return f.me_participant !== false;
}

export function unapprovedRepositoryView(repo: Partial<UnapprovedRepo> | null | undefined, lang: string = currentAppLanguage()) {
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

export function unapprovedRepositoriesTitle(count: number, lang: string = currentAppLanguage()) {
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
