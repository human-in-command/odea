
import { errorInfo } from '../core/core-pure.ts';

export type RefusalData = {
  state?: string;
  role?: string;
  machine?: string;
  tool?: string;
  model?: string;
  label?: string;
  provider?: string;
  resets_at?: string;
  reason?: string;
  reason_code?: string;
  sign_in?: boolean;
  repository?: string;
  path?: string;
  tool_version?: string;
  tested_min?: string;
  tested_max?: string;
  kind?: string;
  refusals?: { label?: string, provider?: string, cause?: string }[];
};

import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { formatDateTime } from '../core/formats-pure.ts';
import { toolDisplayName } from '../core/tools.ts';

export function formatSpawnRefusalHeadline(d: RefusalData) {
  const failed = d.state === 'failed';
  const role = String(d.role || '').trim();
  const machine = String(d.machine || '').trim();
  const tool = String(d.tool || '').trim();
  const model = String(d.model || '').trim();
  const toolModel = tool && model && !model.startsWith(`${tool}/`) ? `${tool}/${model}` : (model || tool);
  let headline = role
    ? tp(failed ? 'ev.spawn_failed_role' : 'ev.spawn_refused_role', { role })
    : tp(failed ? 'ev.spawn_failed' : 'ev.spawn_refused');
  if (machine) headline += tp('ev.spawn_on_machine', { machine });
  if (toolModel) headline += ` (${toolModel})`;
  return headline;
}

function untestedText(facts: { tool?: string, tool_version?: string, machine?: string, tested_min?: string, tested_max?: string }) {
  return tp('ev.untested_major_version', {
    tool: toolDisplayName(facts.tool), version: facts.tool_version || '', machine: facts.machine || '',
    min: facts.tested_min || '', max: facts.tested_max || '',
  });
}

function exhaustedFailureText(d: RefusalData) {
  const main = tp('ev.account_exhausted', { label: String(d.label || d.provider || '').trim(), outil: toolDisplayName(d.tool) });
  const reset = d.resets_at ? new Date(d.resets_at) : null;
  if (reset && Number.isFinite(reset.getTime())) {
    return `${main} ${tp('ev.account_exhausted_reset', { reset: formatDateTime(reset, currentAppLanguage()) })}`;
  }
  return main;
}

export function failureReason(d: RefusalData) {
  const reason = String(d.reason || '').trim();
  if (d.sign_in) {
    const what = tp('ev.sign_in_again', { outil: d.tool || '', suite: d.machine ? tp('ev.on_machine', { machine: d.machine }) : '' });
    return reason ? `${reason}. ${what}` : what;
  }
  const code = String(d.reason_code || '').trim();
  if (code === 'tool_to_confirm' || code === 'tool_excluded' || code === 'no_usable_model'
    || code === 'project_commands_not_approved') {
    return tp(`ev.${code}`, { outil: d.tool || '', machine: d.machine || '' });
  }
  if (code === 'repository_needs_approval' || code === 'repository_not_approved') {
    return tp('ev.repository_needs_approval', {
      repository: String(d.repository || d.path || '').trim(),
      machine: d.machine || '', outil: d.tool || '',
    });
  }
  if (code === 'account_exhausted') return exhaustedFailureText(d);
  if (code === 'untested_major_version') return untestedText(d);
  return reason;
}

export function launchRefusalText(err: unknown, body?: object | null, approveHere?: boolean) {
  const b = errorInfo(err).body;
  if (!b) return null;
  const code = String(b.error || b.reason_code || '').trim();
  const sent = ((body || {}) as Record<string, unknown>);
  // The server puts the facts of a refusal under `details`: one of them wins over what was sent.
  const details = ((((b.details || {}) as import('../../../tests/front/types/api.generated.js').Apiv3LaunchRefusalDetails)) as Record<string, unknown>);
  const val = (...keys: string[]) => {
    for (const facts of [details, sent]) {
      for (const k of keys) if (facts[k]) return String(facts[k]);
    }
    return '';
  };
  if (code === 'repository_needs_approval' || code === 'repository_not_approved') {
    return tp(approveHere ? 'ev.repository_approve_here' : 'ev.repository_needs_approval', {
      repository: val('path', 'repository', 'folder'),
      machine: val('machine'), outil: val('tool'),
    });
  }
  if (code === 'tool_to_confirm' || code === 'tool_excluded' || code === 'no_usable_model'
    || code === 'project_commands_not_approved') {
    return tp(`ev.${code}`, { outil: val('tool'), machine: val('machine') });
  }
  if (code === 'untested_major_version') {
    return untestedText({
      tool: val('tool'), tool_version: val('tool_version'), machine: val('machine'),
      tested_min: val('tested_min'), tested_max: val('tested_max'),
    });
  }
  if (code === 'account_exhausted') {
    return exhaustedFailureText({ label: val('label', 'provider'), tool: val('tool'), resets_at: String(details.resets_at || '') });
  }
  return null;
}

export function chainRefusalList(d: { refusals?: unknown } | null | undefined) {
  const refusals = ((d && Array.isArray(d.refusals) ? d.refusals : []) as NonNullable<RefusalData['refusals']>);
  return refusals
    .map((r) => r && (r.label || r.provider)
      ? tp('ev.chain_refused', { qui: String(r.label || r.provider).trim(), raison: String(r.cause || '').trim() })
      : '')
    .filter(Boolean)
    .join(', ');
}

export function renderSpawnRefusal(d: RefusalData) {
  const headline = formatSpawnRefusalHeadline(d);
  let reason = failureReason(d);
  const refusals = chainRefusalList(d);
  if (refusals) reason = reason ? `${reason}. ${tp('ev.chain_failures', { liste: refusals })}` : tp('ev.chain_failures', { liste: refusals });
  const text = reason ? tp('ev.spawn_headline_reason', { headline, reason }) : headline;
  return { famille: 'echec', ton: 'warn', qui: null, texte: text };
}

export function isStructuredSpawnRefusal(event: string | undefined, d: RefusalData) {
  if (event === 'spawn_refused') return true;
  return event === 'launch_failed' && (d.kind === 'spawn_refused' || !!(d.role || d.tool || d.model));
}
