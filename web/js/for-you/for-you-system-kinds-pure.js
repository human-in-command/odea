// @ts-check

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { alertText } from '../admin/logins-pure.ts';
import { formatProjectAlertSummary } from '../projects/repositories-pure.ts';
import { launchConsentView } from '../machines/launch-consent-pure.ts';
import { enrollmentText, factorLine, factorReminderKey, requestAuthor } from './for-you-pure.js';
import { gatewayProposalView, pendingInviteView, unapprovedRepositoryView } from './for-you-sections-pure.js';

/**
 * @typedef {object} SharedContext
 * @property {string|null} [project_name]
 * @property {number|null} [color_slot]
 * @property {string|null} [color_hex]
 * @property {number|null} [thread_id]
 * @property {string|null} [thread_subject]
 */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */

/**
 * @typedef {object} Choice
 * @property {string} id
 * @property {string} label
 * @property {string} [detail]
 * @property {string} path
 * @property {Record<string, unknown>} body
 * @property {string} [toast]
 * @property {{field: string, placeholder: string}} [reason]
 * @property {boolean} [stays] the item stays after the answer
 * @property {'gateway'} [result] the card shows what the answer returned
 */

/**
 * @typedef {object} SystemView
 * @property {string} key
 * @property {string} kind
 * @property {boolean} urgent
 * @property {boolean} asks
 * @property {any} item
 * @property {string} at
 * @property {string} who
 * @property {string} project
 * @property {number|null} colorSlot
 * @property {string|null} colorHex
 * @property {number|null} threadId
 * @property {string} threadSubject
 * @property {{href: string, label: string}} screen
 * @property {string} title
 * @property {string[]} lines
 * @property {{label: string, text: string}[]} details
 * @property {Choice[]} choices
 * @property {{path: string, body: Record<string, unknown>, label?: string}|null} seen
 * @property {{href: string, label: string}|null} link
 * @property {string|number|null} aid
 * @property {string|null} stamp replaces the texts in the redraw signature
 */

/**
 * @typedef {object} Names
 * @property {(item: any) => string} session
 * @property {(address: string) => string} agent
 * @property {boolean} [admin]
 */

export const SCREENS = {
  sessions: () => ({ href: '/sessions', label: tp('sys.see_session') }),
  machines: () => ({ href: '/machines', label: tp('sys.see_machines') }),
  logins: () => ({ href: '/logins', label: tp('sys.see_logins') }),
  enrollments: () => ({ href: '/enrollments', label: tp('sys.see_enrollments') }),
};

/**
 * @param {string} kind
 * @param {string|number} id
 * @param {any} item
 * @param {Partial<SystemView> & {title: string}} fields
 * @returns {SystemView}
 */
export function makeView(kind, id, item, fields) {
  const context = /** @type {SharedContext} */ (item || {});
  return {
    key: `sys-${kind}-${id}`, kind, item, urgent: false, asks: false, at: '', who: '',
    project: context.project_name || '', colorSlot: context.color_slot ?? null, colorHex: context.color_hex ?? null,
    threadId: context.thread_id ?? null, threadSubject: context.thread_subject || '',
    screen: SCREENS.sessions(), lines: [], details: [], choices: [], seen: null, link: null, aid: null, stamp: null,
    ...fields,
  };
}

/** @param {{label: string, text: string|null|undefined}[]} list */
export const filled = (list) => /** @type {{label: string, text: string}[]} */ (list.filter((d) => d.text));

/** @param {any} inv @returns {SystemView} */
export function inviteView(inv) {
  const v = pendingInviteView(inv);
  const path = `/api/v3/ui/pending-invites/${inv.id}/decide`;
  const toast = (/** @type {string} */ key) => tp(key, { agent: v.agentName });
  return makeView('invite', inv.id, inv, {
    urgent: true, asks: true, at: inv.created_at, who: v.threadSubject || `#${v.threadId}`,
    threadId: v.threadId, threadSubject: v.threadSubject, title: v.title,
    lines: [v.reason ? tp('pt.pending_invite_reason', { reason: v.reason, requester: v.requester }) : '',
      [v.agentName, v.agentMeta, v.teamMeta].filter(Boolean).join(' · ')].filter(Boolean),
    details: filled([tp('pt.pending_invite_hint_ext'), tp('pt.pending_invite_hint_bill'), tp('pt.pending_invite_hint_revoke')]
      .map((text) => ({ label: tp('sys.d_note'), text }))),
    choices: [
      { id: 'thread_only', label: tp('pt.pending_invite_thread_title'), detail: tp('pt.pending_invite_thread_desc', { agent: v.agentName }),
        path, body: { action: 'thread_only' }, toast: toast('pt.pending_invite_toast_thread') },
      { id: 'lend_team', label: tp('pt.pending_invite_lend_title'), detail: tp('pt.pending_invite_lend_desc', { agent: v.agentName }),
        path, body: { action: 'lend_team', direction: 'both' }, toast: toast('pt.pending_invite_toast_lend') },
      { id: 'refuse', label: tp('pt.pending_invite_refuse_title'), detail: tp('pt.pending_invite_refuse_desc', { requester: v.requester }),
        path, body: { action: 'refuse' }, toast: toast('pt.pending_invite_toast_refuse') },
    ],
  });
}

/** @param {any} p @returns {SystemView} */
export function gatewayView(p) {
  const v = gatewayProposalView(p);
  const base = `/api/v3/ui/gateway-proposals/${p.id}`;
  const terms = v.action === 'revoke' ? []
    : [tp('pt.gw_prop_duration', { duration: v.duration }), v.permissionsLabel, v.historyLabel];
  return makeView('gateway', p.id, p, {
    urgent: true, asks: true, at: p.created_at, who: v.threadSubject, threadId: p.thread_id, threadSubject: v.threadSubject,
    title: v.title, lines: [[...terms, v.readUpToLabel].filter(Boolean).join(' · '), v.hint].filter(Boolean),
    choices: [
      { id: 'approve', label: tp('pt.gw_prop_approve'), path: `${base}/approve`, body: {}, result: 'gateway',
        toast: tp('pt.gw_prop_toast_approved', { name: v.name }) },
      { id: 'reject', label: tp('pt.gw_prop_refuse'), path: `${base}/reject`, body: {},
        toast: tp('pt.gw_prop_toast_refused', { name: v.name }) },
    ],
  });
}

/** @param {any} repo @returns {SystemView} */
export function repositoryView(repo) {
  const v = unapprovedRepositoryView(repo);
  const choice = (/** @type {string} */ id, /** @type {string} */ label, /** @type {string} */ state, /** @type {string} */ toast) => ({
    id, label, toast, path: '/api/v3/ui/machines/choices',
    body: { machine_id: v.machineId, kind: 'repository', key: v.key, state } });
  return makeView('repository', v.id, repo, {
    urgent: true, asks: true, at: v.requestedAt || '', who: v.machine || v.name, screen: SCREENS.machines(),
    title: v.machine ? tp('sys.repo_title', { name: v.name, machine: v.machine }) : tp('sys.repo_title_plain', { name: v.name }),
    lines: [v.tools.join(' · ')].filter(Boolean), details: filled([{ label: tp('sys.d_path'), text: v.path }]),
    choices: [choice('confirmed', v.approveLabel, 'confirmed', v.approvedToast),
      choice('excluded', v.ignoreLabel, 'excluded', v.ignoredToast)],
  });
}

/** @param {any} d @returns {SystemView} */
export function disconnectionView(d) {
  return makeView('disconnection', d.id, d, {
    urgent: true, asks: true, at: d.since || '', who: d.machine, screen: SCREENS.machines(), aid: d.id,
    title: tp('pt.deco_one', { tool: d.tool_name, machine: d.machine }),
    lines: [!d.reconnectable && d.instruction ? d.instruction : ''].filter(Boolean),
    details: filled([{ label: tp('sys.d_reason'), text: d.reason }]),
  });
}

/** @param {any} c @returns {SystemView} */
export function consentView(c) {
  const v = launchConsentView({ kind: c.kind, request: c.request, machine: c.machine, tool: c.tool_name || c.tool, mine: true });
  return makeView('consent', `${c.machine_id}:${c.tool}`, c, {
    asks: v.canGive, who: c.machine, screen: SCREENS.machines(), title: v.sentence,
    lines: [v.status].filter(Boolean),
    choices: v.canGive ? [{ id: 'accept', label: tp('consent.accept'), path: `/api/v3/ui/machines/${c.machine_id}/consent`,
      body: { tool: c.tool }, stays: true }] : [],
  });
}

/** @param {any} a @returns {SystemView} */
export function projectAlertView(a) {
  const dispute = a.kind === 'dispute_unanswered';
  const path = `/api/v3/ui/projects/alerts/${a.id}/resolve`;
  const keep = { id: 'keep', label: dispute ? tp('pt.project_alert_keep_sheet') : tp('pt.project_alert_keep', { v: a.new_version }),
    path, body: { action: 'keep' } };
  const restore = !dispute && a.base_version != null
    ? [{ id: 'restore', label: tp('pt.project_alert_restore', { v: a.base_version }), path, body: { action: 'restore' } }] : [];
  const name = a.display_name || `#${a.repository_id}`;
  return makeView('alert', a.id, a, {
    asks: true, at: a.created_at || '', who: name, project: a.project_name || name,
    screen: { href: `/projects/${a.repository_id}`, label: tp('pt.project_alert_open') },
    title: formatProjectAlertSummary(a, tp), lines: [!dispute && a.reason ? a.reason : ''].filter(Boolean),
    choices: [keep, ...restore],
  });
}

/** @param {any} a @param {Names} names @returns {SystemView} */
export function compactionView(a, names) {
  const who = names.session(a);
  const path = `/api/v3/ui/actions/${a.id}/close`;
  return makeView('compaction', a.id, a, {
    asks: true, at: a.requested_on, who, aid: a.id, title: tp('sys.compact_title', { who }),
    lines: [a.human_line || tp('pt.compact_hint'), a.why].filter(Boolean),
    details: filled([{ label: tp('sys.d_asked'), text: a.requester ? tp('sys.origin_by', { who: names.agent(a.requester) }) : '' }]),
    choices: [{ id: 'done', label: tp('pt.compact_done'), path, body: { state: 'done' } },
      { id: 'cancelled', label: tp('common.cancel'), path, body: { state: 'cancelled' } }],
  });
}

/** @param {any} d @returns {SystemView} */
export function joinView(d) {
  const author = requestAuthor(d);
  const agent = author.name || d.agent || d.who;
  const thread = d.thread_subject || `#${d.thread_id}`;
  const base = `/api/v3/ui/join-requests/${d.id}`;
  return makeView('join', d.id, d, {
    asks: true, at: d.requested_on, who: thread, threadId: d.thread_id, threadSubject: thread,
    title: tp('sys.join_title', { agent, thread }),
    lines: [d.reason ? tp('pt.their_reason', { reason: d.reason }) : '', ].filter(Boolean),
    details: filled([{ label: tp('sys.d_address'), text: author.address }, { label: tp('sys.d_project'), text: author.repo }]),
    choices: [
      { id: 'invite', label: tp('pt.join_invite'), detail: tp('sys.join_invite_d'), path: `/api/v3/ui/threads/${d.thread_id}/participants`,
        body: { participant: d.ref, history: true } },
      { id: 'reject', label: tp('sys.refuse'), detail: tp('sys.join_reject_d'), path: `${base}/reject`, body: {},
        reason: { field: 'reason', placeholder: tp('pt.join_refuse_ph') } },
      { id: 'dismiss', label: tp('pt.join_ignore'), detail: tp('sys.join_ignore_d'), path: `${base}/dismiss`, body: {} },
    ],
  });
}

/** @param {any} e @returns {SystemView} */
export function enrollmentView(e) {
  return makeView('enrollment', e.user_code, e, {
    asks: true, at: e.requested_at, who: e.machine, screen: SCREENS.enrollments(), title: tp('pt.enroll_one'),
    lines: [enrollmentText(e, Date.now()), tp('enrol.reminder')],
    link: { href: '/enrollments', label: tp('pt.open_approval') }, stamp: `${e.user_code}:${currentAppLanguage()}`,
  });
}

/** @param {any} l @returns {SystemView} */
export function loginView(l) {
  return makeView('login', l.id, l, {
    at: l.at, who: l.display_name || l.login || tp('sys.your_account'), screen: SCREENS.logins(), title: tp('pt.new_login'),
    lines: [alertText(l), tp('pt.new_login_server_tip')],
    details: filled([{ label: tp('sys.d_ip'), text: l.ip }]),
    seen: { path: `/api/v3/ui/logins/${l.id}/seen`, body: {}, label: tp('pt.thats_me') },
    link: { href: '/logins', label: tp('pt.see_log') },
  });
}

/** @param {any} a @param {Names} names @returns {SystemView} */
export function factorView(a, names) {
  return makeView('factor', a.id, a, {
    at: a.at, who: tp('sys.your_account'), screen: SCREENS.logins(), title: factorLine(a),
    lines: [a.origin === 'public' ? tp('sys.from_internet') : tp('pt.from_lan'),
      tp(factorReminderKey(a.kind, names.admin !== false))],
    details: filled([{ label: tp('sys.d_ip'), text: a.ip }]),
    seen: { path: `/api/v3/ui/auth-factors/alerts/${a.id}/seen`, body: {}, label: tp('pt.thats_me') },
    link: { href: '/logins', label: tp('pt.my_factors') },
  });
}
