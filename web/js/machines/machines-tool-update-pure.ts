import { COMPAT } from './machines-tool-version-pure.ts';

type Progress = import('../../../tests/front/types/api.generated.js').Apiv3ToolUpdateProgress;

export type ToolUpdateView = {
  labelKey: string,
  labelArgs: Record<string, string>,
  tone: 'offer' | 'waiting' | 'done' | 'failed',
  button: 'update' | 'retry' | null,
  tipKey: string | null,
  warning: { labelKey: string, labelArgs: Record<string, string> } | null,
};

type ToolUpdateFacts = {
  available?: string | null,
  availableCompat?: string | null,
  testedMin?: string | null,
  testedMax?: string | null,
  capable: boolean,
  mine: boolean,
  update?: Progress | null,
};

const FAILURE_KEYS = {
  tool_busy: 'machines.update_failed_tool_busy',
  update_failed: 'machines.update_failed',
  version_unchanged: 'machines.update_failed_version_unchanged',
};

function testedWarning(f: ToolUpdateFacts): ToolUpdateView['warning'] {
  if (f.availableCompat !== COMPAT.UNTESTED_NEWER) return null;
  return f.testedMin && f.testedMax
    ? { labelKey: 'machines.update_untested', labelArgs: { min: f.testedMin, max: f.testedMax } }
    : { labelKey: 'machines.update_untested_open', labelArgs: {} };
}

function blockedTip(f: ToolUpdateFacts): string | null {
  if (!f.capable) return 'machines.update_unsupported_tip';
  return f.mine ? null : 'machines.update_not_owner_tip';
}

export function toolUpdateView(f: ToolUpdateFacts): ToolUpdateView | null {
  const update = f.update;
  const quiet = { labelArgs: {}, button: null, tipKey: null, warning: null };
  if (update?.state === 'requested' || update?.state === 'in_progress') {
    return { ...quiet, labelKey: 'machines.update_waiting', tone: 'waiting' };
  }
  const offered = f.available && !(update?.state === 'done' && f.available === update.version_after) ? f.available : null;
  if (!offered) {
    return update?.state === 'done' && update.version_after
      ? { ...quiet, labelKey: 'machines.update_done', labelArgs: { version: update.version_after }, tone: 'done' }
      : null;
  }
  const tipKey = blockedTip(f);
  const offer = { tipKey, warning: testedWarning(f) };
  if (update?.state === 'failed') {
    return { ...offer, labelKey: FAILURE_KEYS[update.cause || 'update_failed'] || FAILURE_KEYS.update_failed,
      labelArgs: {}, tone: 'failed', button: tipKey ? null : 'retry' };
  }
  return { ...offer, labelKey: 'machines.update_available', labelArgs: { version: offered }, tone: 'offer', button: tipKey ? null : 'update' };
}
