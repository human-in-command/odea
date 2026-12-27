// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { plainDecks } from './for-you-deck-pure.js';
import { initials } from '../core/formats-pure.js';
import { displayName } from '../sessions/sessions-pure.js';
import { externalAgentAddress, externalAgentDisplayName, isExternalAgent } from '../participants/agent-name-pure.js';
export { initials };
import { carrierSummary } from '../attachments/attachments-pure.js';

/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/**
 * @typedef {import('../participants/agent-name-pure.js').AgentNameSource & {handle?: string | null,
 *   session_code?: string | null, session_role?: string | null, repo?: string | null}} CardSource
 */
/** @typedef {{name: string, address: string, repo: string | null}} CardAuthor */

const FACTOR_LINE_KEYS = /** @type {Record<string, string>} */ ({
  'passkey added': 'pt.passkey_added',
  'passkey removed': 'pt.passkey_removed',
  'code changed': 'pt.code_changed',
});

/**
 * @param {{kind: string, action: string, label: string | null}} change
 * @returns {string}
 */
export function factorLine(change) {
  const line = tp(FACTOR_LINE_KEYS[`${change.kind} ${change.action}`] || 'pt.factor_changed');
  return change.label ? `${line} (${change.label})` : line;
}

/**
 * Admin is not told to contact themselves if their code changed.
 * @param {string} kind
 * @param {boolean} knownAdmin
 * @returns {string}
 */
export function factorReminderKey(kind, knownAdmin) {
  if (kind !== 'code') return 'pt.factor_reminder';
  return knownAdmin ? 'pt.code_reminder_admin' : 'pt.code_reminder';
}

export function enrollmentReminder() { return tp('enrol.reminder'); }

/**
 * @param {CardSource | null | undefined} x
 * @returns {CardAuthor}
 */
export function cardAuthor(x) {
  if (isExternalAgent(x)) {
    const roleName = (x && x.session_role) || null;
    const pubName = externalAgentDisplayName(x);
    return { name: roleName || pubName || tp('pt.an_agent'),
      address: externalAgentAddress(x),
      repo: null };
  }
  const handle = (x && x.handle) || '';
  const code = (x && x.session_code) || null;
  const roleName = (x && x.session_role) || null;
  const name = displayName(roleName, code, x && x.repo) || handle.split('@')[0] || tp('pt.an_agent');
  return { name, address: code && handle ? `${handle}#${code}` : handle,
    repo: (x && x.repo) || null };
}

/**
 * @param {CardAuthor} a
 */
export function smallLine(a) {
  return a.address || '';
}

/**
 * @param {string | null | undefined} name
 * @param {Partial<CardAuthor> | null | undefined} a
 */
export function cardHead(name, a) {
  return { name: name || tp('pt.an_agent'), repo: (a && a.repo) || null };
}

/**
 * @param {Partial<Question> | null | undefined} q
 */
export function questionAuthor(q) {
  if (!q) return cardAuthor(null);
  return cardAuthor({
    handle: q.author_handle,
    name: q.author_external ? q.author_handle : undefined,
    agent_type: q.author_agent_type,
    session_code: q.author_session_code,
    session_role: q.author_session_role,
    repo: q.author_repo,
    external: !!q.author_external,
    public_name_source: q.author_public_name_source,
    owner_display_name: q.author_owner_display_name,
    ref: q.author_ref,
  });
}

/**
 * @param {Partial<NonNullable<Payload['join_requests']>[number]>} d
 * @returns {CardAuthor}
 */
export function requestAuthor(d) {
  if (isExternalAgent(d)) {
    const pubName = externalAgentDisplayName(d);
    return { name: d.session_role || pubName || tp('pt.an_agent'),
      address: externalAgentAddress(d), repo: null };
  }
  const code = d.session_code || null;
  return { name: displayName(d.session_role, code, d.repository) || d.agent || d.who || '',
    address: d.ref || d.who || '', repo: d.repository || null };
}

/**
 * @param {NonNullable<Payload['enrollments']>[number]} e
 * @param {number} nowStampMs
 */
export function enrollmentText(e, nowStampMs) {
  const what = e.kind === 'application' ? tp('pt.enrol_app') : tp('pt.enrol_machine');
  const ip = e.requested_ip ? tp('pt.enrol_from_ip', { ip: e.requested_ip }) : tp('pt.enrol_from_unknown');
  return tp('pt.enrol_line', { quoi: what, machine: e.machine, ip, code: e.user_code, min: ageMinute(e.requested_at, nowStampMs) });
}

/**
 * Strip Markdown because 200-char excerpts can cut mid-token (e.g. unclosed **).
 * @param {string | null | undefined} text
 */
export function readableExcerpt(text) {
  const raw = String(text == null ? '' : text);
  const carrier = carrierSummary(raw);
  if (carrier) return carrier;
  const lines = raw.replace(/\r\n?/g, '\n').replace(/```[^\n]*/g, '').split('\n').map((l) => {
    const chip = /^\s*(?:[-*+]|\d+[.)])\s+/.test(l);
    const x = l.replace(/^\s*#{1,6}\s+/, '').replace(/^\s*>\s?/, '').replace(/^\s*(?:[-*+]|\d+[.)])\s+/, '').trim();
    return x ? { x, bullet: chip } : null;
  }).filter((l) => l !== null);
  const s0 = lines.map((l, i) => (i && l.bullet ? `· ${l.x}` : l.x)).join(' ');
  const s = s0.replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/`([^`]*)`/g, '$1')
    .replace(/(\*\*|__)(\S(?:.*?\S)?)\1/g, '$2')
    .replace(/(^|[^\w*])\*(\S(?:.*?\S)?)\*(?!\w)/g, '$1$2')
    .replace(/\*\*|`/g, '');
  return s.replace(/\s+/g, ' ').trim();
}

export const TITLE_MAX = 160;
export const QUESTION_LINE_MAX = 240;

/**
 * @param {string | null | undefined} text
 * @returns {boolean}
 */
export function isQuestionParagraph(text) {
  const s = String(text == null ? '' : text).trim();
  return s.length > 0 && s.length <= QUESTION_LINE_MAX && /[?？]$/.test(s);
}

/**
 * Skip trailing '.' or ';' so finished sentences ("The problem: ...") stay in body.
 * @param {string | null | undefined} content
 */
export function questionTitle(content) {
  const raw = String(content == null ? '' : content).replace(/\r\n?/g, '\n').trim();
  const i = raw.indexOf('\n');
  const firstOne = (i < 0 ? raw : raw.slice(0, i)).trim();
  if (!firstOne || /^(```|\||[-*+]\s|\d+[.)]\s|>)/.test(firstOne)) return { title: null, body: raw };
  const title = readableExcerpt(firstOne);
  if (!title || title.length > TITLE_MAX || /[.;]$/.test(title)) return { title: null, body: raw };
  return { title, body: i < 0 ? '' : raw.slice(i + 1).trim() };
}

/**
 * @param {{checked?: number[], touched?: number | null, cancel?: boolean, multi?: boolean}} [gesture]
 */
export function selectionState({ checked: checkedList = [], touched = null, cancel = false, multi = false } = {}) {
  const letter = (/** @type {number} */ i) => String.fromCharCode(65 + i);
  const guard = (checkedList || []).filter((i) => Number.isInteger(i) && i >= 0);
  if (multi) {
    if (touched == null) return { o: guard, label: tp('pt.send') };
    const o = guard.includes(touched)
      ? guard.filter((i) => i !== touched)
      : guard.concat([touched]).sort((a, b) => a - b);
    return { o, label: tp('pt.send') };
  }
  if (cancel) return { o: [], label: tp('pt.send') };
  if (touched != null && guard.length === 1 && guard[0] === touched) return { o: [], label: tp('pt.send') };
  if (touched != null) return { o: [touched], label: tp('pt.send_letter', { l: letter(touched) }) };
  return { o: guard, label: guard.length ? tp('pt.send_letter', { l: letter(guard[0]) }) : tp('pt.send') };
}

/**
 * Drop single-token markers ("A — ...") so the letter badge is not duplicated.
 * @param {string | null | undefined} text
 */
export function splitOption(text) {
  const s = String(text == null ? '' : text).trim();
  const m = /\s[—–]\s/.exec(s);
  if (!m || m.index === 0) return { title: s, detail: null };
  const title = s.slice(0, m.index).trim();
  const detail = s.slice(m.index + m[0].length).trim();
  if (!detail) return { title: s, detail: null };
  if (/^[\p{L}\p{N}][.):]?$/u.test(title)) return { title: detail, detail: null };
  return { title, detail };
}

/**
 * Prioritize remind_back cards; trim sub-ms precision for browsers without >3 fraction digits.
 * @template {{request_id: number, created_at?: string, remind_back?: boolean}} Q
 * @param {Q[] | null | undefined} questions
 * @param {number[] | null | undefined} tard
 * @param {boolean} [newestFirst]
 */
export function stackOrder(questions, tard, newestFirst = false) {
  const age = (/** @type {Q} */ q) => {
    const d = Date.parse(String(q.created_at || '').replace(/(\.\d{3})\d+/, '$1'));
    return Number.isFinite(d) ? d : -Infinity;
  };
  const back = (/** @type {Q} */ q) => (q.remind_back ? 0 : 1);
  const sortBy = (questions || []).slice().sort((a, b) => back(a) - back(b)
    || (newestFirst ? -1 : 1) * (age(a) - age(b) || a.request_id - b.request_id));
  const rank = new Map((tard || []).map((id, i) => [id, i]));
  return {
    toDecide: sortBy.filter((q) => !rank.has(q.request_id)),
    later: sortBy.filter((q) => rank.has(q.request_id))
      .sort((a, b) => (rank.get(a.request_id) ?? 0) - (rank.get(b.request_id) ?? 0)),
  };
}

/**
 * @param {number[]} ids
 * @param {number | null | undefined} before
 */
export function currentItem(ids, before) {
  if (before != null && ids.includes(before)) return before;
  return ids.length ? ids[0] : null;
}

/**
 * @param {number[]} ids
 * @param {number} id
 */
export function following(ids, id) {
  const i = ids.indexOf(id);
  if (i < 0) return ids.length ? ids[0] : null;
  return ids[(i + 1) % ids.length];
}

/**
 * @param {number[]} ids
 * @param {number} id
 */
export function afterWithdrawal(ids, id) {
  const remainder = ids.filter((x) => x !== id);
  if (!remainder.length) return null;
  const i = ids.indexOf(id);
  return i >= 0 && i < remainder.length ? remainder[i] : remainder[0];
}

/**
 * @param {number[] | null | undefined} tard
 * @param {number} id
 */
export function bringBackLate(tard, id) {
  return (tard || []).filter((x) => x !== id);
}

/**
 * @param {number[] | null | undefined} tard
 * @param {number[]} aliveList
 */
export function keepAlive(tard, aliveList) {
  const v = new Set(aliveList);
  return (tard || []).filter((x) => v.has(x));
}

/**
 * @param {{ checked?: boolean, multi?: boolean, index?: number, recommended?: boolean }} [opts]
 * @returns {{ chosen: boolean, checked: boolean, keyText: string, ariaPressed: string, titleKey: string }}
 */
export function optionButtonState({ checked = false, multi = false, index = 0, recommended = false } = {}) {
  const isChecked = !!checked;
  const isMulti = !!multi;
  const chosen = !isMulti && isChecked;
  const letter = String.fromCharCode(65 + index);
  const keyText = letter;
  const ariaPressed = String(isChecked);
  const titleKey = isMulti ? 'pt.opt_tip_multi'
    : recommended ? 'pt.opt_tip_reco'
      : 'pt.opt_tip_single';
  return { chosen, checked: isMulti && isChecked, keyText, ariaPressed, titleKey };
}

import { ageMinute } from './for-you-sections-pure.js';

export {
  later, CLICK_THRESHOLD, GESTURE_THRESHOLD, classifyGesture, enterSends, disconnectionsTitle, reconnectState, reconnectPaintKey, newQuestionsToNotify, waitingQuestionCount, forYouParts, forYouTopSignature, forYouThreadsSignature, questionSignature, threadSignature, compareKeys, cardAction, ageMinute, RESTARTS, forYouBadgeCount, pendingInviteView, gatewayProposalView, forYouThreadWorking, forYouThreadBackgroundJob, forYouThreadTakesPart, unapprovedRepositoryView, unapprovedRepositoriesTitle, unapprovedRepositoriesHero,
} from './for-you-sections-pure.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */
/** @typedef {import('./for-you-sections-pure.js').ForYouThread} ForYouThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem} ThreadListItem */

/**
 * @param {Question[]} questions
 * @returns {string[]}
 */
export function referenceTexts(questions) {
  /** @type {string[]} */
  const texts = [];
  for (const q of questions) {
    if (q && q.content) texts.push(q.content);
    if (q && q.summary) texts.push(q.summary);
    if (q && Array.isArray(q.options)) {
      for (const o of q.options) {
        const optText = typeof o === 'string' ? o : (o && (o.label || o.text || o.title));
        if (optText) texts.push(String(optText));
      }
    }
  }
  return texts;
}

/**
 * @param {ThreadListItem} item
 * @returns {ForYouThread}
 */
export function followedThread(item) {
  // a and texte are legacy wakeup field names kept as fallbacks.
  const wake = /** @type {(NonNullable<ThreadListItem['next_wakeup']> & {a?: string, texte?: string}) | null} */ (item.next_wakeup);
  /** @type {ForYouThread} */
  const thread = {
    thread_id: item.id, subject: item.subject, goal: item.goal, last_activity_at: item.last_activity_at,
    state: item.state, pinned: !!item.pinned, mark: item.mark || null,
    next_wakeup: wake ? { at: wake.at || wake.a || '', body: wake.body || wake.texte || '' } : null,
    last_message_id: item.last_message_id, excerpts: [], followed: true,
    scope: item.scope,
    has_working_agent: !!item.has_working_agent,
    working_via: item.working_via || null,
    working_agents: Array.isArray(item.working_agents) ? item.working_agents : [],
    spaces: Array.isArray(item.spaces) ? item.spaces : [],
    all_spaces: !!item.all_spaces,
    awaits_me: !!item.awaits_me, my_wakeup: !!item.my_wakeup,
  };
  if (Object.prototype.hasOwnProperty.call(item, 'last_visible_message_id')) {
    thread.last_visible_message_id = item.last_visible_message_id;
    thread.last_message_author = item.last_message_author;
    thread.last_message_silent = item.last_message_silent;
  }
  if (Object.prototype.hasOwnProperty.call(item, 'me_participant')) thread.me_participant = item.me_participant;
  return thread;
}

/**
 * @param {Payload & {code_to_set?: string}} data
 * @param {Question[]} questions
 * @param {ForYouThread[]} threads
 * @returns {ForYouData}
 */
export function screenData(data, questions, threads) {
  return { questions, all_questions: questions, threads, badge: data.badge, compactions: data.compactions || [],
    context_sessions: data.context_sessions || [],
    join_requests: data.join_requests || [],
    new_logins: data.new_logins || [], short_code: !!data.short_code,
    factor_changes: data.factor_changes || [],
    enrollments: data.enrollments || [],
    abandoned_handoffs: data.abandoned_handoffs || [],
    documents: data.documents || [],
    decks: data.decks || [],
    permissions: data.permissions || [],
    launch_consents: data.launch_consents || [],
    disconnections: data.disconnections || [],
    project_alerts: data.project_alerts || [],
    pending_agent_invites: data.pending_agent_invites || [],
    gateway_proposals: data.gateway_proposals || [],
    unapproved_repositories: data.unapproved_repositories || [],
    guide: data.guide || null,
    code_to_set: data.code_to_set || '',
    tints: data.tints || null };
}

/**
 * @param {ForYouData} d
 * @param {number} decisions
 */
export function waitingCounts(d, decisions) {
  const deco = d.disconnections || [];
  return { nq: decisions, nc: (d.compactions || []).length, not: (d.join_requests || []).length,
    notAvailable: plainDecks(d).length, np: (d.permissions || []).length, deco, nd: deco.length,
    npa: (d.project_alerts || []).length, npi: (d.pending_agent_invites || []).length,
    ngp: (d.gateway_proposals || []).length, nur: (d.unapproved_repositories || []).length,
    nlc: (d.launch_consents || []).length };
}
