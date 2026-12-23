// @ts-check
/*
 * Odea v2 — events-shared-pure.js: the helpers every event renderer shares (display names,
 * the `event_data` of a message, the notes appended to an arrival line, the parts of a
 * "credit exhausted" line). Pure: no DOM, no network.
 */

import { localizedPublicName } from '../participants/agent-name-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { chainRefusalList } from '../participants/spawn-refusal-pure.js';
import { dateTime } from '../wakeups/wakeups-display-pure.js';
import { providerName } from '../core/tools.js';

/**
 * A thread line as the renderers read it: the server's message, with its `event` and `event_data`
 * read through the `EventPayload` view (the contract's kind union has no field in common with
 * what the renderers read). `wakeup` is read by the delivery line but not declared by the
 * contract (seen while typing). `_mergedFiles` and `_mergedCarrierIds` are the screen's own merges.
 * @typedef {Omit<import('../../../tests/front/types/api.generated.js').MessagingMessageItemResponse, 'event_data'> & {
 *   event_data?: EventPayload,
 *   wakeup?: import('../wakeups/wakeups-pure.js').DeliveryInfo | null,
 *   _mergedFiles?: import('../attachments/attachments-carrier-pure.js').FileEntry[],
 *   _mergedCarrierIds?: (number | undefined)[]}} ThreadLine
 */

/**
 * A rendered line: its family, its tone, the name that opens the sentence and the sentence.
 * `libelle`, `document`, `bloc`, `demande` and `titre` are set only by the kinds that carry them.
 * @typedef {{famille: string, ton: string | null, qui: string | null, texte: string,
 *   libelle?: string | null, document?: number | null, bloc?: number | string | null,
 *   demande?: ThreadLine | null, titre?: string | null, annonce?: boolean, quiRetire?: string | null,
 *   raison?: string | null, mergedData?: EventPayload}} EventRendering
 */

/**
 * A subscription line of a "credit exhausted" event.
 * @typedef {{provider?: string | null, provider_label?: string | null, window?: string | null,
 *   client_zdr?: boolean | null, resets_at?: string | null, reset_time?: string | null}} CreditLine
 */

/**
 * A "not ZDR" line: the subscription and the sessions of the client's project on it.
 * @typedef {{subscription?: string | null, label?: string | null, sessions?: string[] | null}} ZdrLine
 */

/**
 * The `event_data` of a line, read with every key optional: each field the screens read, typed
 * as the server sends it. A field is the union over the kinds that carry it (see EventDataByName
 * for the exact shape of each kind).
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
 * The data of the event named K, as the server serves it (one shape per event name).
 * @template {keyof import('../../../tests/front/types/api.generated.js').EventDataByName} K
 * @typedef {import('../../../tests/front/types/api.generated.js').EventDataByName[K]} EventDataOf
 */

/**
 * A detail an event may lack, read with every key optional.
 * @template T
 * @param {T | undefined} v
 * @returns {Partial<T>}
 */
export const detail = (v) => v || {};

// The parts of a "credit exhausted" line: the subscription, the window and when it resets.

/**
 * The name of a subscription's provider, as the screens say it.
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

/** What a session out of credit waits for: on a client project, no other subscription. */
/** @param {CreditLine} c @returns {string} */
export function creditWait(c) {
  return tp(c.client_zdr ? 'ev.client_zdr_waits' : 'ev.waiting_resume');
}

/** The subscription of a "not ZDR" line, and the sessions of the client's project on it. */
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
 * The display name of an `event_data` value, which until then carried technical addresses.
 * See the module header.
 */
/**
 * @param {string | null | undefined} s
 * @returns {string}
 */
export function readableName(s) {
  if (s == null) return tp('ev.a_session');
  const raw = String(s).trim();
  if (!raw) return tp('ev.a_session');
  // The session code after # ("…@nomade#Parti socialiste"), before anything: a role can
  // itself carry quotation marks ("Conducteur du cycle « … »").
  const hash = raw.indexOf('#');
  if (hash !== -1 && !raw.slice(hash + 1).includes('@')) {
    const code = raw.slice(hash + 1).trim();
    if (code) return code;
  }
  // The quoted role at the end of the address ("…@workstation « Expert UX »").
  const roleName = raw.match(/«\s*([^»]+)»\s*$/);
  if (roleName) return roleName[1].trim();
  const atSign = raw.indexOf('@');
  if (atSign === -1) return localizedPublicName(raw);
  const local = raw.slice(0, atSign).trim();
  if (!local) return raw;
  // A handle without a hyphen is a human's: their name, capitalized.
  if (!local.includes('-')) return local.charAt(0).toUpperCase() + local.slice(1);
  return local; // an agent: repository-tool, without the machine
}

/**
 * The session a value names: the readable name of an address that may carry the role
 * ("…@workstation « Expert UX »") or the code ("…#Lot 638").
 */
/** @param {string | null | undefined} s @returns {string} */
export const sessionName = (s) => readableName(s);

/**
 * The name an event's actor carries; '' when it names nobody.
 * @param {{actor?: {name?: string | null} | null} | null | undefined} d
 * @returns {string}
 */
export const actorName = (d) => (d && d.actor && typeof d.actor.name === 'string' ? d.actor.name : '');

/**
 * `event_data` of a message, always an object (the database carries JSON; an older line,
 * nothing).
 */
/**
 * @param {ThreadLine | null | undefined} m
 * @returns {EventPayload}
 */
export const payload = (m) => (m && typeof m.event_data === 'object' && m.event_data) || {};

/**
 * What an agent said when it imposed the tool, model or effort of a session it launched
 * (`because`, written by the server on the arrival line): ` : « … »`, or nothing. The text is
 * the agent's own, never verified: it goes through `textContent` like the rest of the line.
 */
/** @param {{because?: string | null} | null | undefined} d @returns {string} */
export function becauseNote(d) {
  const reason = d && typeof d.because === 'string' ? d.because.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.because_note', { raison: reason }) : '';
}

/**
 * The note of a launch chain's start line (#1007): the subscription the session started
 * with, and what was refused before, each with its cause — ` : « … »`-style, appended to
 * the arrival line. An older line has no `refusals`: nothing is invented.
 */
/** @param {{provider?: string | null, refusals?: unknown} | null | undefined} d @returns {string} */
export function chainNote(d) {
  const provider = d && typeof d.provider === 'string' ? d.provider.trim() : '';
  const refusals = chainRefusalList(d);
  return provider && refusals ? tp('ev.chain_note', { fournisseur: provider, refus: refusals }) : '';
}

/**
 * Why a participant entered (`reason`, written by the server on the arrival line): `: …`, or nothing. An older line has no reason: the sentence
 * then stops after the name, and no reason is invented (#943).
 */
/** @param {{reason?: unknown} | null | undefined} d @returns {string} */
export function entryReason(d) {
  const raw = d ? d.reason : '';
  const reason = typeof raw === 'string' ? raw.replace(/\s+/g, ' ').trim() : '';
  return reason ? tp('ev.entry_reason', { raison: reason }) : '';
}

/**
 * Does the ⏳ line carry the session's ✅ (`reactions`: the pills of the message, `{emoji,
 * …}`)?
 */
/**
 * @param {{event?: string | null, reactions?: Array<{emoji?: string | null} | null> | null} | null | undefined} m
 *   a thread line, or a message of the page: only the event and its pills are read
 * @returns {boolean}
 */
export function awaitingDelivery(m) {
  return !!(m && m.event === 'waiting_turn'
    && (m.reactions || []).some((p) => p && p.emoji === '✅'));
}
