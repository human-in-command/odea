// @ts-check

import { localizedPublicName } from '../participants/agent-name-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { chainRefusalList } from '../participants/spawn-refusal-pure.js';
import { dateTime } from '../wakeups/wakeups-display-pure.js';
import { providerName } from '../core/tools.js';

// Read `event_data` via permissive EventPayload union; `_merged*` fields are screen-only merges.
/**
 * @typedef {Omit<import('../../../tests/front/types/api.generated.js').MessagingMessageItemResponse, 'event_data'> & {
 *   event_data?: EventPayload,
 *   _mergedFiles?: import('../attachments/attachments-carrier-pure.js').FileEntry[],
 *   _mergedCarrierIds?: (number | undefined)[]}} ThreadLine
 */

/**
 * @typedef {{famille: string, ton: string | null, qui: string | null, texte: string,
 *   libelle?: string | null, document?: number | null, bloc?: number | string | null,
 *   demande?: ThreadLine | null, titre?: string | null, quiRetire?: string | null,
 *   raison?: string | null, mergedData?: EventPayload}} EventRendering
 */

/**
 * @typedef {{provider?: string | null, provider_label?: string | null, window?: string | null,
 *   client_zdr?: boolean | null, resets_at?: string | null, reset_time?: string | null}} CreditLine
 */

/**
 * @typedef {{subscription?: string | null, label?: string | null, sessions?: string[] | null}} ZdrLine
 */

/**
 * @typedef {object} EventPayload
 * @property {string} [state] the state of a document line (`draft`) or of a launch or a gateway proposal
 * @property {number[]} [attachment_ids] the attachments of a document ready for review
 * @property {number[]} [attachments] the same, as older lines name them
 * @property {import('../../../tests/front/types/api.generated.js').DomainEventActor} [actor]
 * @property {number} [block_id]
 * @property {number} [document_id]
 * @property {string} [excerpt]
 * @property {string} [title]
 * @property {string} [label]
 * @property {import('../../../tests/front/types/api.generated.js').DomainBlockDecisionStatus} [status]
 * @property {number} [days]
 * @property {string} [days_text]
 * @property {string} [reason]
 * @property {number} [thread_id]
 * @property {boolean} [by_creator]
 * @property {string} [conclusion]
 * @property {string} [creator]
 * @property {import('../../../tests/front/types/api.generated.js').DomainUnansweredRequest[]} [unanswered]
 * @property {import('../../../tests/front/types/api.generated.js').DomainCancelledWakeupItem[] | null} [wakeups]
 * @property {string} [access_mode]
 * @property {import('../../../tests/front/types/api.generated.js').DomainDocumentAction | number | import('../../../tests/front/types/api.generated.js').Apiv3GatewayProposalAction | import('../../../tests/front/types/api.generated.js').DomainInviteApprovalAction | string} [action]
 * @property {import('../../../tests/front/types/api.generated.js').DomainDocumentArchiveAction} [archive_action]
 * @property {string} [audience]
 * @property {number} [block_count]
 * @property {number[]} [blocks]
 * @property {boolean} [deck]
 * @property {number} [deck_id]
 * @property {boolean} [deleted]
 * @property {string} [detail]
 * @property {boolean} [done]
 * @property {string} [effective_access_mode]
 * @property {boolean} [feedback]
 * @property {boolean} [filed]
 * @property {number} [files]
 * @property {string} [last_at]
 * @property {string} [nature]
 * @property {number} [origin_thread_id]
 * @property {import('../../../tests/front/types/api.generated.js').DomainDocumentPinAction} [pin_action]
 * @property {number} [round]
 * @property {string} [summary]
 * @property {number} [remarks]
 * @property {{ key: string, label: string, count: number }[]} [tally]
 * @property {number} [updates]
 * @property {number} [version]
 * @property {string} [session]
 * @property {string} [comment]
 * @property {number} [minutes]
 * @property {string} [decided_by]
 * @property {number} [gateway_id]
 * @property {string} [name]
 * @property {number} [proposal_id]
 * @property {string} [requester]
 * @property {import('../../../tests/front/types/api.generated.js').DomainGatewayProposalState | import('../../../tests/front/types/api.generated.js').DomainLaunchFailureState} [state]
 * @property {number} [duration_h]
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3GatewayPermission} [permissions]
 * @property {number} [target_gateway_id]
 * @property {boolean} [confirmed]
 * @property {string} [goal]
 * @property {string} [previous]
 * @property {number} [agent_id]
 * @property {string} [agent_name]
 * @property {string} [direction]
 * @property {number} [invite_id]
 * @property {string} [owner_name]
 * @property {number} [owner_user_id]
 * @property {string} [team_name]
 * @property {string} [requester_handle]
 * @property {boolean} [auto]
 * @property {string} [because]
 * @property {number} [by_agent_id]
 * @property {number} [by_session_id]
 * @property {import('../../../tests/front/types/api.generated.js').DomainInviteCause | import('../../../tests/front/types/api.generated.js').DomainJoinCause | import('../../../tests/front/types/api.generated.js').DomainRemoveCause | string} [cause]
 * @property {import('../../../tests/front/types/api.generated.js').DomainCreditExhaustedDetail} [credit]
 * @property {import('../../../tests/front/types/api.generated.js').DomainCreditMovedDetail} [credit_moved]
 * @property {import('../../../tests/front/types/api.generated.js').DomainGatewayEventDetail} [gateway]
 * @property {import('../../../tests/front/types/api.generated.js').DomainHandoffDetail} [handoff]
 * @property {string} [history]
 * @property {string} [invitee]
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3InvitePendingState} [pending]
 * @property {string} [provider]
 * @property {import('../../../tests/front/types/api.generated.js').DomainChainRefusal[]} [refusals]
 * @property {number} [session_id]
 * @property {import('../../../tests/front/types/api.generated.js').DomainWakeFailDetail} [wake_fail]
 * @property {import('../../../tests/front/types/api.generated.js').DomainZDRDetail} [zdr]
 * @property {number} [approved_by]
 * @property {string} [participant]
 * @property {string} [machine]
 * @property {number} [silent_seconds]
 * @property {string} [tool]
 * @property {string} [where]
 * @property {string} [isolation]
 * @property {string} [mode]
 * @property {string} [model]
 * @property {string} [model_source]
 * @property {string} [reasoning]
 * @property {string} [role]
 * @property {number} [abandoned_auto]
 * @property {string} [path]
 * @property {string} [reason_code]
 * @property {string} [kind]
 * @property {string} [repository]
 * @property {string} [resets_at]
 * @property {boolean} [sign_in]
 * @property {number} [target_thread_id]
 * @property {number} [creator_agent_id]
 * @property {number} [creator_session_id]
 * @property {boolean} [mandate_lifted]
 * @property {string} [who]
 * @property {import('../../../tests/front/types/api.generated.js').DomainLeftWhoDetail} [who_detail]
 * @property {string} [human_spoke_at]
 * @property {string} [line]
 * @property {boolean} [launch]
 * @property {boolean} [outside]
 * @property {string} [thread_type]
 * @property {string[]} [with]
 * @property {number} [request_id]
 * @property {string} [remind_at]
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3SessionEndReason} [end_reason]
 * @property {boolean} [exited]
 * @property {boolean} [left_self]
 * @property {string} [owner]
 * @property {string} [removed]
 * @property {string} [team]
 * @property {boolean} [third_party]
 * @property {string} [new]
 * @property {string} [old]
 * @property {string} [expires_at]
 * @property {number} [secret_id]
 * @property {number} [ttl_minutes]
 * @property {number[]} [message_ids]
 * @property {string} [since]
 * @property {string} [cadence]
 * @property {number} [delivered_to]
 * @property {string} [next_fire_at]
 * @property {number} [number]
 * @property {string} [text]
 * @property {import('../../../tests/front/types/api.generated.js').DomainWakeWhat} [what]
 */

/**
 * @template {keyof import('../../../tests/front/types/api.generated.js').EventDataByName} K
 * @typedef {import('../../../tests/front/types/api.generated.js').EventDataByName[K]} EventDataOf
 */

/**
 * @template T
 * @param {T | undefined} v
 * @returns {Partial<T>}
 */
export const detail = (v) => v || {};

/**
 * @param {string | null | undefined} provider @returns {string}
 */
export const PROVIDER_LABEL = (provider) => providerName(provider);

/** @param {CreditLine} c @returns {string} */
export function creditProvider(c) {
  return c.provider_label || providerName(c.provider);
}

/** @param {CreditLine} c @returns {string} */
export function creditWindow(c) {
  if (c.window === 'week') return tp('machines.week');
  return c.window || tp('ev.quota');
}

/** @param {CreditLine} c @returns {string} */
export function creditWait(c) {
  return tp(c.client_zdr ? 'ev.client_zdr_waits' : 'ev.waiting_resume');
}

/** @param {ZdrLine} z @returns {string} */
export const zdrSubscription = (z) => {
  const sub = z && z.subscription ? String(z.subscription).trim() : '';
  if (sub) {
    const resolved = providerName(sub);
    if (resolved !== sub) return resolved;
  }
  return (z && z.label) || sub;
};
/** @param {ZdrLine} z @returns {string} */
export const zdrSessions = (z) => (z.sessions || []).join(', ') || tp('ev.a_session');

/** @param {CreditLine} c @returns {string} */
export function creditResumption(c) {
  const when = (c.resets_at ? dateTime(c.resets_at) : '') || c.reset_time || '';
  return when ? tp('ev.resumes', { quand: when }) : '';
}

/**
 * @param {string | null | undefined} s
 * @returns {string}
 */
export function readableName(s) {
  if (s == null) return tp('ev.a_session');
  const raw = String(s).trim();
  if (!raw) return tp('ev.a_session');
  // Extract #code first because roles can contain guillemets.
  const hash = raw.indexOf('#');
  if (hash !== -1 && !raw.slice(hash + 1).includes('@')) {
    const code = raw.slice(hash + 1).trim();
    if (code) return code;
  }
  const roleName = raw.match(/«\s*([^»]+)»\s*$/);
  if (roleName) return roleName[1].trim();
  const atSign = raw.indexOf('@');
  if (atSign === -1) return localizedPublicName(raw);
  const local = raw.slice(0, atSign).trim();
  if (!local) return raw;
  // Handles without hyphens are humans; agent handles carry repo-tool.
  if (!local.includes('-')) return local.charAt(0).toUpperCase() + local.slice(1);
  return local;
}

/** @param {string | null | undefined} s @returns {string} */
export const sessionName = (s) => readableName(s);

/**
 * @param {{actor?: {name?: string | null} | null} | null | undefined} d
 * @returns {string}
 */
export const actorName = (d) => (d && d.actor && typeof d.actor.name === 'string' ? d.actor.name : '');

/**
 * @param {ThreadLine | null | undefined} m
 * @returns {EventPayload}
 */
export const payload = (m) => (m && typeof m.event_data === 'object' && m.event_data) || {};

// Agent-supplied `because` text is untrusted; render via textContent.
/** @param {{because?: string | null} | null | undefined} d @returns {string} */
export function becauseNote(d) {
  const reason = d && typeof d.because === 'string' ? d.because.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.because_note', { raison: reason }) : '';
}

// Launch chain origin and prior refusals (#1007); omit when absent on legacy lines.
/** @param {{provider?: string | null, refusals?: unknown} | null | undefined} d @returns {string} */
export function chainNote(d) {
  const provider = d && typeof d.provider === 'string' ? d.provider.trim() : '';
  const refusals = chainRefusalList(d);
  return provider && refusals ? tp('ev.chain_note', { fournisseur: provider, refus: refusals }) : '';
}

// Entry reason (#943); omit when absent on legacy lines.
/** @param {{reason?: unknown} | null | undefined} d @returns {string} */
export function entryReason(d) {
  const raw = d ? d.reason : '';
  const reason = typeof raw === 'string' ? raw.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.entry_reason', { raison: reason }) : '';
}

/**
 * @param {{event?: string | null, reactions?: Array<{emoji?: string | null} | null> | null} | null | undefined} m
 * @returns {boolean}
 */
export function awaitingDelivery(m) {
  return !!(m && m.event === 'waiting_turn'
    && (m.reactions || []).some((p) => p && p.emoji === '✅'));
}
