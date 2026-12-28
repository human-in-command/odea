// Tool-decision and missing-model refusals arrive as reason codes with tool/machine data (#971)
// so sentences render in the UI language; unknown reasons pass through as received.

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
  kind?: string;
  refusals?: { label?: string, provider?: string, cause?: string }[];
};

import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatDateTime } from '../core/formats-pure.ts';

export function formatSpawnRefusalHeadline(d: RefusalData) {
  const isEn = currentAppLanguage() === 'en';
  const failed = d.state === 'failed';
  const role = String(d.role || '').trim();
  const machine = String(d.machine || '').trim();
  const tool = String(d.tool || '').trim();
  const model = String(d.model || '').trim();
  // A model already qualified by the tool's own provider (`opencode/muse…`) is not prefixed again.
  const toolModel = tool && model && !model.startsWith(`${tool}/`) ? `${tool}/${model}` : (model || tool);
  let headline = isEn
    ? (role ? `Spawn ${failed ? 'failed' : 'refused'} for "${role}"` : `Spawn ${failed ? 'failed' : 'refused'}`)
    : `Lancement ${failed ? 'échoué' : 'refusé'}${role ? ` pour « ${role} »` : ''}`;
  if (machine) headline += isEn ? ` on ${machine}` : ` sur ${machine}`;
  if (toolModel) headline += ` (${toolModel})`;
  return headline;
}

function exhaustedFailureText(d: RefusalData) {
  const main = tp('ev.account_exhausted', { label: String(d.label || d.provider || '').trim(), outil: String(d.tool || '').trim() });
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
  // Known codes render in the UI language with remedy (#1039); unknown codes pass through raw.
  const code = String(d.reason_code || '').trim();
  if (code === 'tool_to_confirm' || code === 'tool_excluded' || code === 'no_usable_model') {
    return tp(`ev.${code}`, { outil: d.tool || '', machine: d.machine || '' });
  }
  if (code === 'repository_needs_approval' || code === 'repository_not_approved') {
    return tp('ev.repository_needs_approval', {
      repository: String(d.repository || d.path || '').trim(),
      machine: d.machine || '', outil: d.tool || '',
    });
  }
  if (code === 'account_exhausted') return exhaustedFailureText(d);
  return reason;
}

// Synchronous launch refusal sentence in the UI language, or null if unknown (#1039).
export function launchRefusalText(err: { body?: object | null } | null | undefined, body?: object | null, approveHere?: boolean) {
  const b = ((err && err.body) as Record<string, unknown> | null | undefined);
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
  if (code === 'tool_to_confirm' || code === 'tool_excluded' || code === 'no_usable_model') {
    return tp(`ev.${code}`, { outil: val('tool'), machine: val('machine') });
  }
  if (code === 'account_exhausted') {
    return exhaustedFailureText({ label: val('label', 'provider'), tool: val('tool'), resets_at: String(details.resets_at || '') });
  }
  return null;
}

// #1007: formats prior refusals collected along a launch chain.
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
  const isEn = currentAppLanguage() === 'en';
  const headline = formatSpawnRefusalHeadline(d);
  let reason = failureReason(d);
  // A chain's final failure also lists what was refused before (#1007 B).
  const refusals = chainRefusalList(d);
  if (refusals) reason = reason ? `${reason}. ${tp('ev.chain_failures', { liste: refusals })}` : tp('ev.chain_failures', { liste: refusals });
  const text = reason ? (isEn ? `${headline}: ${reason}` : `${headline} : ${reason}`) : headline;
  return { famille: 'echec', ton: 'warn', qui: null, texte: text };
}

export function isStructuredSpawnRefusal(event: string | undefined, d: RefusalData) {
  if (event === 'spawn_refused') return true;
  return event === 'launch_failed' && (d.kind === 'spawn_refused' || !!(d.role || d.tool || d.model));
}
