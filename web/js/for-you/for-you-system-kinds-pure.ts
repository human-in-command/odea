import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { alertText } from '../admin/logins-pure.ts';
import { formatProjectAlertSummary } from '../projects/repositories-pure.ts';
import { launchConsentView } from '../machines/launch-consent-pure.ts';
import { enrollmentText, factorLine, factorReminderKey, requestAuthor } from './for-you-pure.ts';
import { asksKey, keyRequestLines, modeConsequenceKeys, requestAwaitsAnswer, settingValueKey } from './for-you-subscription-request-pure.ts';
import type { SubscriptionRequestCard } from './for-you-subscription-request-pure.ts';
import { secretRecipientText } from './for-you-secret-approval-pure.ts';
import type { SecretApproval } from './for-you-secret-approval-pure.ts';
import { sessionEndCanAnswer, sessionEndStatusKey } from './for-you-session-end-pure.ts';
import type { SessionEnd } from './for-you-session-end-pure.ts';
import { formatShortDayTime } from '../core/formats-pure.ts';
import { requestLines, requestTitle } from './for-you-structure-request-pure.ts';
import type { StructureRequestCard } from './for-you-structure-request-pure.ts';
import { gatewayProposalView, pendingInviteView, unapprovedRepositoryView } from './for-you-sections-pure.ts';

export type SharedContext = {
  project_name?: string|null;
  color_slot?: number|null;
  color_hex?: string|null;
  thread_id?: number|null;
  thread_subject?: string|null;
};
export type Payload = import('./for-you-sections-pure.ts').Payload;

export const SYSTEM_REASON_MAX = 4000;

export type Choice = {
  id: string;
  label: string;
  detail?: string;
  path: string;
  body: Record<string, unknown>;
  toast?: string;
  reason?: {field: string, placeholder: string, required?: boolean, always?: boolean};
  stays?: boolean;
  result?: 'gateway';
};

export type SystemView = {
  key: string;
  kind: string;
  urgent: boolean;
  yields?: boolean;
  asks: boolean;
  item: any;
  permission?: import('./for-you-system-pure.ts').Permission;
  at: string;
  until?: string;
  who: string;
  project: string;
  colorSlot: number|null;
  colorHex: string|null;
  threadId: number|null;
  threadSubject: string;
  screen: {href: string, label: string};
  title: string;
  lines: string[];
  details: {label: string, text: string}[];
  choices: Choice[];
  seen: {path: string, body: Record<string, unknown>, label?: string}|null;
  link: {href: string, label: string}|null;
  close?: {path: string};
  partial?: boolean;
  aid: string|number|null;
  stamp: string|null;
};

export type Names = {
  session: (item: any) => string;
  agent: (address: string) => string;
  admin?: boolean;
  tool?: (id: string) => string;
  provider?: (id: string) => string;
};

export const SCREENS = {
  sessions: () => ({ href: '/sessions', label: tp('sys.see_session') }),
  machines: () => ({ href: '/machines', label: tp('sys.see_machines') }),
  subscriptions: () => ({ href: '/subscriptions', label: tp('sys.see_subscriptions') }),
  logins: () => ({ href: '/logins', label: tp('sys.see_logins') }),
  enrollments: () => ({ href: '/enrollments', label: tp('sys.see_enrollments') }),
};

export function makeView(kind: string, id: string|number, item: any, fields: Partial<SystemView> & {title: string}): SystemView {
  const context = (item || {} as SharedContext);
  return {
    key: `sys-${kind}-${id}`, kind, item, urgent: false, asks: false, at: '', who: '',
    project: context.project_name || '', colorSlot: context.color_slot ?? null, colorHex: context.color_hex ?? null,
    threadId: context.thread_id ?? null, threadSubject: context.thread_subject || '',
    screen: SCREENS.sessions(), lines: [], details: [], choices: [], seen: null, link: null, aid: null, stamp: null,
    ...fields,
  };
}

export const filled = (list: {label: string, text: string|null|undefined}[]) => (list.filter((d) => d.text) as {label: string, text: string}[]);

function odeaRequestView(kind: string, id: number, item: any, fields: Partial<SystemView> & {title: string}): SystemView {
  return makeView(kind, id, item, { urgent: true, yields: true, asks: true, who: 'Odea', ...fields });
}

function subscriptionRequestLines(card: SubscriptionRequestCard, names: Names): string[] {
  const tool = names.tool || ((id: string) => id);
  if (asksKey(card)) {
    return keyRequestLines({ ...card, stops_tools: (card.stops_tools || []).map(tool) }).map((line) => tp(line.key, line.values));
  }
  const named = (value: string): string => {
    const key = settingValueKey(card.setting, value);
    if (key) return tp(key);
    return card.setting === 'preferred_tool' ? tool(value) : value;
  };
  return [tp(`sr.change_${card.setting}`, { before: named(card.value_before), value: named(card.value) }),
    ...modeConsequenceKeys(card).map((key) => tp(key))];
}

function subscriptionRequestView(card: SubscriptionRequestCard, names: Names): SystemView {
  const path = `/api/v3/ui/subscription-requests/${card.id}`;
  const key = asksKey(card);
  const provider = (names.provider || ((id: string) => id))(card.provider);
  return odeaRequestView('subscription', card.id, card, {
    at: card.requested_at, threadId: card.thread_id, screen: SCREENS.subscriptions(),
    until: tp('ke.until', { when: formatShortDayTime(new Date(card.expires_at)) }),
    title: tp(key ? 'ke.title' : 'sr.title', { label: card.label, provider }),
    lines: [card.requester ? tp('ke.from', { who: names.agent(card.requester) }) : '',
      ...subscriptionRequestLines(card, names),
      card.why ? tp('sr.why', { why: card.why }) : '',
      key ? tp('ke.unanswered') : ''].filter(Boolean),
    choices: [
      { id: 'approve', label: tp(key ? 'ke.accept' : 'sr.accept'), path: `${path}/approve`, body: {},
        toast: key ? tp('ke.on_its_way', { machine: card.machine }) : undefined },
      { id: 'refuse', label: tp('ke.refuse'), path: `${path}/refuse`, body: {} },
    ],
  });
}

export const subscriptionRequestViews = (cards: SubscriptionRequestCard[], names: Names) =>
  cards.filter(requestAwaitsAnswer).map((card) => subscriptionRequestView(card, names));

function secretApprovalView(card: SecretApproval, names: Names): SystemView {
  const path = `/api/v3/ui/secret-approvals/${card.id}`;
  const recipient = secretRecipientText(card, (names.tool || ((t) => t))(card.recipient_tool));
  const recipientLine = tp(recipient.key, recipient.values);
  return odeaRequestView('secret', card.id, card, {
    at: card.requested_at, threadId: card.thread_id, screen: SCREENS.sessions(),
    until: tp('sa.expires', { when: formatShortDayTime(new Date(card.expires_at)) }),
    title: tp('sa.title'),
    lines: [card.label || tp('sa.no_label'),
      tp('sa.from', { who: names.agent(card.sender), code: card.sender_session_code, when: formatShortDayTime(new Date(card.requested_at)) }),
      recipientLine,
      tp('sa.destroyed')],
    choices: [
      { id: 'approve', label: tp('sa.accept'), detail: tp('sa.accept_detail'), path: `${path}/approve`, body: {} },
      { id: 'refuse', label: tp('sa.refuse'), detail: tp('sa.refuse_detail'), path: `${path}/refuse`, body: {} },
    ],
  });
}

export const secretApprovalViews = (cards: SecretApproval[], names: Names) =>
  cards.map((card) => secretApprovalView(card, names));

function sessionEndView(card: SessionEnd, names: Names): SystemView {
  const path = `/api/v3/ui/session-termination-requests/${card.id}`;
  const status = sessionEndStatusKey(card);
  const base = {
    at: card.requested_at, threadId: card.thread_id, screen: SCREENS.sessions(), title: tp('se.title'), who: names.agent(card.requester),
    lines: [tp('se.session', { code: card.session_code, tool: card.tool, machine: card.machine }), card.reason,
      ...(status ? [tp(status)] : [])],
  };
  if (!sessionEndCanAnswer(card)) return makeView('session_end', `${card.id}-answered`, card, { urgent: true, ...base });
  return odeaRequestView('session_end', card.id, card, {
    ...base,
    choices: [
      { id: 'approve', label: tp('se.end'), detail: tp('se.end_detail'), path: `${path}/approve`, body: {} },
      { id: 'refuse', label: tp('se.keep'), detail: tp('se.keep_detail'), path: `${path}/refuse`, body: {} },
    ],
  });
}

export const sessionEndViews = (cards: SessionEnd[], names: Names) => cards.map((card) => sessionEndView(card, names));

function structureRequestView(card: StructureRequestCard): SystemView {
  const path = `/api/v3/ui/structure-requests/${card.id}`;
  const reason = { field: 'reason', placeholder: tp('structures.req_reason'), always: true };
  const { author } = card;
  const choices: Choice[] = card.gesture === 'remove'
    ? [
      { id: 'accept', label: tp('structures.dissolve_graceful'), path: `${path}/accept`, body: { apply_now: false }, reason },
      { id: 'accept_now', label: tp('structures.dissolve_now'), path: `${path}/accept`, body: { apply_now: true }, reason },
      { id: 'refuse', label: tp('structures.req_no'), path: `${path}/refuse`, body: {}, reason },
    ]
    : [
      { id: 'accept', label: tp('structures.req_yes'), path: `${path}/accept`, body: {}, reason },
      { id: 'refuse', label: tp('structures.req_no'), path: `${path}/refuse`, body: {}, reason },
    ];
  return makeView('structure', card.id, card, {
    urgent: true, yields: true, asks: true, at: card.created_at,
    who: card.structure_name, project: author ? author.role || `${author.agent}#${author.session_code}` : 'Odea',
    screen: { href: '/structures', label: tp('structures.req_see') }, title: requestTitle(card), lines: requestLines(card),
    close: { path: `${path}/close` }, partial: !card.plans, stamp: `${currentAppLanguage()}:${JSON.stringify(card)}`,
    choices,
  });
}

export const structureRequestViews = (cards: StructureRequestCard[]) => cards.map(structureRequestView);

export function inviteView(inv: any): SystemView {
  const v = pendingInviteView(inv);
  const path = `/api/v3/ui/pending-invites/${inv.id}/decide`;
  const toast = (key: string) => tp(key, { agent: v.agentName });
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

export function gatewayView(p: any): SystemView {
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

export function repositoryView(repo: any): SystemView {
  const v = unapprovedRepositoryView(repo);
  const choice = (id: string, label: string, state: string, toast: string) => ({
    id, label, toast, path: '/api/v3/ui/machines/choices',
    body: { machine_id: v.machineId, kind: 'repository', key: v.key, state } });
  return makeView('repository', v.id, repo, {
    urgent: true, asks: true, at: v.requestedAt, who: v.machine || v.name, screen: SCREENS.machines(),
    title: v.machine ? tp('sys.repo_title', { name: v.name, machine: v.machine }) : tp('sys.repo_title_plain', { name: v.name }),
    lines: [v.tools.join(' · ')].filter(Boolean), details: filled([{ label: tp('sys.d_path'), text: v.path }]),
    choices: [choice('confirmed', v.approveLabel, 'confirmed', v.approvedToast),
      choice('excluded', v.ignoreLabel, 'excluded', v.ignoredToast)],
  });
}

export function disconnectionView(d: any): SystemView {
  return makeView('disconnection', d.id, d, {
    urgent: true, asks: true, at: d.since || '', who: d.machine, screen: SCREENS.machines(), aid: d.id,
    title: tp('pt.deco_one', { tool: d.tool_name, machine: d.machine }),
    lines: [!d.reconnectable && d.instruction ? d.instruction : ''].filter(Boolean),
    details: filled([{ label: tp('sys.d_reason'), text: d.reason }]),
  });
}

export function consentView(c: any): SystemView {
  const v = launchConsentView({ kind: c.kind, request: c.request, machine: c.machine, tool: c.tool_name || c.tool, mine: true });
  return makeView('consent', `${c.machine_id}:${c.tool}`, c, {
    asks: v.canGive, who: c.machine, screen: SCREENS.machines(), title: v.sentence,
    lines: [v.status].filter(Boolean),
    choices: v.canGive ? [{ id: 'accept', label: tp('consent.accept'), path: `/api/v3/ui/machines/${c.machine_id}/consent`,
      body: { tool: c.tool }, stays: true }] : [],
  });
}

export function projectAlertView(a: any): SystemView {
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

export function compactionView(a: any, names: Names): SystemView {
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

export function joinView(d: any): SystemView {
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
        body: { agent: d.ref, history: true } },
      { id: 'reject', label: tp('sys.refuse'), detail: tp('sys.join_reject_d'), path: `${base}/reject`, body: {},
        reason: { field: 'reason', placeholder: tp('pt.join_refuse_ph') } },
      { id: 'dismiss', label: tp('pt.join_ignore'), detail: tp('sys.join_ignore_d'), path: `${base}/dismiss`, body: {} },
    ],
  });
}

export function enrollmentView(e: any): SystemView {
  return makeView('enrollment', e.user_code, e, {
    asks: true, at: e.requested_at, who: e.machine, screen: SCREENS.enrollments(), title: tp('pt.enroll_one'),
    lines: [enrollmentText(e, Date.now()), tp('enrol.reminder')],
    link: { href: '/enrollments', label: tp('pt.open_approval') }, stamp: `${e.user_code}:${currentAppLanguage()}`,
  });
}

export function loginView(l: any): SystemView {
  return makeView('login', l.id, l, {
    at: l.at, who: l.display_name || l.login || tp('sys.your_account'), screen: SCREENS.logins(), title: tp('pt.new_login'),
    lines: [alertText(l), tp('pt.new_login_server_tip')],
    details: filled([{ label: tp('sys.d_ip'), text: l.ip }]),
    seen: { path: `/api/v3/ui/logins/${l.id}/seen`, body: {}, label: tp('pt.thats_me') },
    link: { href: '/logins', label: tp('pt.see_log') },
  });
}

export function factorView(a: any, names: Names): SystemView {
  return makeView('factor', a.id, a, {
    at: a.at, who: tp('sys.your_account'), screen: SCREENS.logins(), title: factorLine(a),
    lines: [a.origin === 'public' ? tp('sys.from_internet') : tp('pt.from_lan'),
      tp(factorReminderKey(a.kind, names.admin !== false))],
    details: filled([{ label: tp('sys.d_ip'), text: a.ip }]),
    seen: { path: `/api/v3/ui/auth-factors/alerts/${a.id}/seen`, body: {}, label: tp('pt.thats_me') },
    link: { href: '/logins', label: tp('pt.my_factors') },
  });
}
