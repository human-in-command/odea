import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { isRequest, permissionSignature } from '../threads/permission-pure.ts';
import { SCREENS, compactionView, consentView, disconnectionView, enrollmentView, factorView, filled, gatewayView,
  inviteView, joinView, loginView, makeView, projectAlertView, repositoryView, secretApprovalViews,
  sessionEndViews, structureRequestViews, subscriptionRequestViews } from './for-you-system-kinds-pure.ts';
import { agreementView } from './for-you-agreement-pure.ts';

export type SystemView = import('./for-you-system-kinds-pure.ts').SystemView;
export type Names = import('./for-you-system-kinds-pure.ts').Names;
export type Payload = import('./for-you-sections-pure.ts').Payload;
export type Handoff = NonNullable<Payload['abandoned_handoffs']>[number] & import('./for-you-system-kinds-pure.ts').SharedContext & {abandon_cause?: string|null};
export type LaunchRefusal = NonNullable<Payload['launch_refusals']>[number];
export type Permission = import('../threads/permission-pure.ts').PermissionCard & import('./for-you-system-kinds-pure.ts').SharedContext & {id: number, repo?: string|null, spaces?: string[]|null, all_spaces?: boolean};

const CAUSES = new Set(['note_expired', 'launch_refused', 'launch_failed', 'successor_not_declared',
  'session_ended', 'sleep_cancelled', 'other']);

export const causeText = (cause: string|null|undefined) => tp(`sys.cause_${cause && CAUSES.has(cause) ? cause : 'other'}`);

export function answerable(p: Permission) {
  return isRequest(p) && (p.options || []).some((o) => o === 'allow' || o === 'deny');
}

export function permissionView(p: Permission, names: Names): SystemView {
  const who = names.session(p);
  const request = isRequest(p);
  const title = request ? tp('perm.ask_title')
    : p.tool ? tp('perm.wait_title_tool', { tool: p.tool }) : tp('perm.wait_title');
  const line = p.tool && p.machine ? tp('sys.perm_line', { who, tool: p.tool, machine: p.machine })
    : tp('sys.perm_line_plain', { who });
  const what = p.description && p.description !== p.command ? p.description : '';
  return makeView('permission', p.id, p, {
    urgent: true, permission: p, asks: answerable(p), at: p.since || '', who, project: p.project_name || p.repo || '', title,
    lines: [line, what, request ? '' : p.instruction || ''].filter(Boolean),
    seen: request ? null : { path: `/api/v3/ui/actions/${p.id}/close`, body: { state: 'cancelled' } },
  });
}

function origin(r: Handoff, names: Names) {
  if (r.trigger_kind === 'hibernate') return tp('sys.origin_hibernate');
  if (r.trigger_kind === 'auto') return tp('sys.origin_auto');
  return r.requester ? tp('sys.origin_by', { who: names.agent(r.requester) }) : '';
}

function triedToolsText(tools: string[] | null | undefined, names: Names): string {
  if (!Array.isArray(tools) || !tools.length) return '';
  const toolName = names.tool || ((id: string) => id);
  return tools.map((t) => String(t || '').trim()).filter(Boolean).map((t) => toolName(t) || t).join(', ');
}

function launchRefusalTitle(kind: LaunchRefusal['kind'] | string | null | undefined): string {
  if (kind === 'hibernate_wake') return tp('sys.launch_refusal_hibernate_wake');
  if (kind === 'auto_handoff') return tp('sys.launch_refusal_auto_handoff');
  return tp('sys.launch_refusal_auto_launch');
}

export function handoffView(r: Handoff, names: Names): SystemView {
  const silent = r.state === 'done';
  const who = r.previous?.name || tp('sys.the_session');
  const successor = r.successor?.name || tp('sys.the_successor');
  return makeView('handoff', r.id, r, {
    at: (silent ? r.done_at : r.abandoned_at) || '', who, screen: SCREENS.sessions(),
    title: silent ? tp('sys.silent_title', { successor, who }) : tp('sys.handoff_title', { who }),
    lines: silent ? [tp('sys.silent_line'), tp('sys.silent_check')]
      : [causeText(r.abandon_cause), tp('sys.handoff_stays')],
    details: filled([
      { label: tp('sys.d_reason'), text: silent ? '' : r.reason },
      { label: tp('sys.d_asked'), text: origin(r, names) },
      { label: tp('sys.d_machine'), text: String(r.machine || '').trim() },
      { label: tp('sys.d_tried_tools'), text: triedToolsText(r.tried_tools, names) },
    ]),
    seen: { path: `/api/v3/ui/handoffs/${r.id}/seen`, body: {} },
  });
}

export function launchRefusalView(r: LaunchRefusal, names: Names): SystemView {
  const machine = String(r.machine || '').trim();
  const repo = String(r.repo || '').trim();
  const project = String(r.project_name || '').trim() || repo;
  const who = String(r.session?.name || '').trim() || machine || tp('sys.the_session');
  const reason = String(r.reason || '').trim();
  const screen = (r.kind === 'hibernate_wake' || r.kind === 'auto_handoff') && r.session
    ? SCREENS.sessions()
    : SCREENS.machines();
  return makeView('launch_refusal', r.id, r, {
    at: r.occurred_at || '',
    who,
    project,
    screen,
    title: launchRefusalTitle(r.kind),
    lines: [reason || tp('sys.launch_refusal_no_reason')],
    details: filled([
      { label: tp('sys.d_machine'), text: machine },
      { label: tp('sys.d_project'), text: repo && repo !== project ? repo : '' },
      { label: tp('sys.d_tried_tools'), text: triedToolsText(r.tried_tools, names) },
    ]),
    seen: { path: `/api/v3/ui/launch-refusals/${r.id}/seen`, body: {} },
  });
}

export const noChoiceHeld = (): {id: string|null, reason: string} => ({ id: null, reason: '' });

export function systemViews(data: Record<string, any> | null | undefined, names: Names): SystemView[] {
  const each = (list: string, view: (item: any) => SystemView) => (data?.[list] || []).map(view);
  return [
    ...structureRequestViews(data?.structure_requests || []),
    ...subscriptionRequestViews(data?.subscription_requests || [], names),
    ...secretApprovalViews(data?.secret_approvals || [], names),
    ...sessionEndViews(data?.session_ends || [], names),
    ...each('agreements', (a) => agreementView(a, names)),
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
    ...each('launch_refusals', (r) => launchRefusalView(r, names)),
    ...each('enrollments', enrollmentView),
    ...each('new_logins', loginView),
    ...each('factor_changes', (a) => factorView(a, names)),
  ];
}

export function systemKeys(data: Record<string, any> | null | undefined) {
  return systemViews(data, { session: () => '', agent: (a) => a }).map((v) => v.key);
}

export function viewSignature(v: SystemView) {
  const p = v.kind === 'permission' ? permissionSignature(v.item) : null;
  return JSON.stringify([currentAppLanguage(), v.stamp ?? [v.title, v.lines, v.details, v.until], v.who, v.project, v.colorSlot,
    v.colorHex, v.threadId, v.asks, v.choices.map((c) => [c.id, c.label]), p]);
}
