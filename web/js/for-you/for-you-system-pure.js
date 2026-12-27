// @ts-check

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { isRequest, permissionSignature } from '../threads/permission-pure.js';
import { SCREENS, compactionView, consentView, disconnectionView, enrollmentView, factorView, filled, gatewayView,
  inviteView, joinView, loginView, makeView, projectAlertView, repositoryView } from './for-you-system-kinds-pure.js';

/** @typedef {import('./for-you-system-kinds-pure.js').SystemView} SystemView */
/** @typedef {import('./for-you-system-kinds-pure.js').Names} Names */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/** @typedef {NonNullable<Payload['abandoned_handoffs']>[number] & import('./for-you-system-kinds-pure.js').SharedContext & {abandon_cause?: string|null}} Handoff */
/** @typedef {import('../threads/permission-pure.js').PermissionCard & import('./for-you-system-kinds-pure.js').SharedContext & {id: number, repo?: string|null, spaces?: string[]|null, all_spaces?: boolean}} Permission */

const CAUSES = new Set(['note_expired', 'launch_refused', 'launch_failed', 'successor_not_declared',
  'session_ended', 'sleep_cancelled', 'other']);

/** @param {string|null|undefined} cause */
export const causeText = (cause) => tp(`sys.cause_${cause && CAUSES.has(cause) ? cause : 'other'}`);

/** @param {Permission} p */
export function answerable(p) {
  return isRequest(p) && (p.options || []).some((o) => o === 'allow' || o === 'deny');
}

/** @param {Permission} p @param {Names} names @returns {SystemView} */
export function permissionView(p, names) {
  const who = names.session(p);
  const request = isRequest(p);
  const title = request ? tp('perm.ask_title')
    : p.tool ? tp('perm.wait_title_tool', { tool: p.tool }) : tp('perm.wait_title');
  const line = p.tool && p.machine ? tp('sys.perm_line', { who, tool: p.tool, machine: p.machine })
    : tp('sys.perm_line_plain', { who });
  const what = p.description && p.description !== p.command ? p.description : '';
  return makeView('permission', p.id, p, {
    urgent: true, asks: answerable(p), at: p.since || '', who, project: p.project_name || p.repo || '', title,
    lines: [line, what, request ? '' : p.instruction || ''].filter(Boolean),
    seen: request ? null : { path: `/api/v3/ui/actions/${p.id}/close`, body: { state: 'cancelled' } },
  });
}

/** @param {Handoff} r @param {Names} names */
function origin(r, names) {
  if (r.trigger_kind === 'hibernate') return tp('sys.origin_hibernate');
  if (r.trigger_kind === 'auto') return tp('sys.origin_auto');
  return r.requester ? tp('sys.origin_by', { who: names.agent(r.requester) }) : '';
}

/** @param {Handoff} r @param {Names} names @returns {SystemView} */
export function handoffView(r, names) {
  const silent = r.state === 'done';
  const who = r.previous?.name || tp('sys.the_session');
  const successor = r.successor?.name || tp('sys.the_successor');
  return makeView('handoff', r.id, r, {
    at: (silent ? r.done_at : r.abandoned_at) || '', who, screen: SCREENS.sessions(),
    title: silent ? tp('sys.silent_title', { successor, who }) : tp('sys.handoff_title', { who }),
    lines: silent ? [tp('sys.silent_line'), tp('sys.silent_check')]
      : [causeText(r.abandon_cause), tp('sys.handoff_stays')],
    details: filled([{ label: tp('sys.d_reason'), text: silent ? '' : r.reason }, { label: tp('sys.d_asked'), text: origin(r, names) }]),
    seen: { path: `/api/v3/ui/handoffs/${r.id}/seen`, body: {} },
  });
}

/**
 * @param {Record<string, any> | null | undefined} data
 * @param {Names} names
 * @returns {SystemView[]}
 */
export function systemViews(data, names) {
  const each = (/** @type {string} */ list, /** @type {(item: any) => SystemView} */ view) => (data?.[list] || []).map(view);
  return [
    ...each('permissions', (p) => permissionView(p, names)),
    ...each('pending_agent_invites', inviteView),
    ...each('gateway_proposals', gatewayView),
    ...each('unapproved_repositories', repositoryView),
    ...each('disconnections', disconnectionView),
    ...each('launch_consents', consentView),
    ...each('project_alerts', projectAlertView),
    ...each('compactions', (a) => compactionView(a, names)),
    ...each('join_requests', joinView),
    ...each('abandoned_handoffs', (r) => handoffView(r, names)),
    ...each('enrollments', enrollmentView),
    ...each('new_logins', loginView),
    ...each('factor_changes', (a) => factorView(a, names)),
  ];
}

/** @param {Record<string, any> | null | undefined} data */
export function systemKeys(data) {
  return systemViews(data, { session: () => '', agent: (a) => a }).map((v) => v.key);
}

/** @param {SystemView} v */
export function viewSignature(v) {
  const p = v.kind === 'permission' ? permissionSignature(v.item) : null;
  return JSON.stringify([currentAppLanguage(), v.stamp ?? [v.title, v.lines, v.details], v.who, v.project, v.colorSlot,
    v.colorHex, v.threadId, v.asks, v.choices.map((c) => [c.id, c.label]), p]);
}
