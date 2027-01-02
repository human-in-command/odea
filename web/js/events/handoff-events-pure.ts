export interface HandoffEventData {
  stage?: string;
  predecessor?: string;
  successor?: string;
  hibernated?: boolean;
  requested_by?: string;
  requester?: string;
  reason?: string;
  changes?: Record<string, [string, string]>;
  account_switch?: boolean;
  tool?: string;
  model?: string;
  model_set?: boolean;
  reasoning?: string;
  reasoning_set?: boolean;
  arbitration?: string;
  trigger?: string;
  wait_cause?: string;
  context?: number;
  threshold?: number;
  relay?: number;
}

export interface HandoffEventView {
  famille: string;
  ton: string | null;
  qui: string | null;
  texte: string;
  short?: string;
}

import { mentionText as autoHandoffMention } from '../sessions/auto-handoff-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { toolDisplayName } from '../core/tools.ts';

function handoffReasonSuffix(d: HandoffEventData, readableName: (name: string) => string): string {
  const asked = d.requested_by === 'agent' && !d.requester ? tp('ev.asked_by_itself')
    : d.requested_by ? tp('ev.asked_by', { qui: readableName(d.requester || '') }) : '';
  const why = d.reason ? (asked ? tp('ev.colon') : tp('ev.sep')) + d.reason : '';
  return asked + why;
}

function handoffChangeParts(d: HandoffEventData): string[] {
  return Object.entries(d.changes || {})
    .map(([what, [from, to]]) => tp('ev.changed_' + what, { avant: from, apres: to }));
}

function handoffExtraSuffix(d: HandoffEventData, includeChanges: boolean): string {
  const parts = [
    d.account_switch ? tp('ev.account_switch') : autoHandoffMention(d),
    ...(includeChanges ? handoffChangeParts(d) : []),
    d.tool ? tp('ev.tool_of', { outil: d.tool }) : null,
    d.model || d.model_set ? tp('ev.model_of', { modele: d.model || tp('ev.tool_default_short') }) : null,
    d.reasoning || d.reasoning_set ? tp('ev.effort_of', { effort: d.reasoning || tp('ev.tool_default_short') }) : null,
    d.arbitration ? tp('ev.arbitration', { trace: d.arbitration }) : null,
  ].filter(Boolean);
  return parts.map((x) => tp('ev.sep') + x).join('');
}

function wakeWaitingTextKey(cause?: string): string {
  if (cause === 'no_credit') return 'ev.handoff_wake_waiting_no_credit';
  if (cause === 'seat_levels') return 'ev.handoff_wake_waiting_seat_levels';
  return 'ev.handoff_wake_waiting';
}

export function renderHandoffEvent(d: HandoffEventData, readableName: (name: string) => string): HandoffEventView {
  const prev = String(d.predecessor || '');

  if (d.stage === 'note_deposited' || d.stage === 'wake_waiting' || d.stage === 'successor_waiting' || d.stage === 'successor_cancelled') {
    const who = readableName(prev);
    const hibernating = d.hibernated ? tp('ev.sep') + tp('ev.handoff_hibernating') : '';
    const text = d.stage === 'note_deposited'
      ? tp('ev.handoff_note_deposited', { qui: who }) + hibernating + handoffReasonSuffix(d, readableName) + handoffExtraSuffix(d, false)
      : d.stage === 'wake_waiting'
        ? tp(wakeWaitingTextKey(d.wait_cause), { qui: who })
        : tp('ev.handoff_' + d.stage, { qui: who });
    return {
      famille: 'fil',
      ton: null,
      qui: who,
      texte: text,
    };
  }

  if (d.stage === 'launch_requested' || d.stage === 'replaced') {
    const replaced = d.stage === 'replaced';
    const who = readableName(replaced ? String(d.successor || '') : prev);
    const changes = handoffChangeParts(d).map((x) => tp('ev.sep') + x).join('');
    return {
      famille: 'arrivee',
      ton: null,
      qui: replaced ? who : null,
      texte: replaced
        ? tp('ev.handoff_replaced', { qui: who, predecessor: readableName(prev) })
        : tp('ev.handoff_launch_requested', { qui: who }) + changes,
    };
  }

  // Legacy rows and Stage 3 takeover: keep session name once.
  const next = String(d.successor || '');
  const same = readableName(next) === readableName(prev);
  const who = d.relay || same ? readableName(next) : readableName(prev.includes('«') ? prev : next.split('#')[0]);
  const tool = d.relay ? d.changes?.tool : undefined;
  const tools = tool ? `, ${toolDisplayName(tool[0])} → ${toolDisplayName(tool[1])}` : '';
  const params = { qui: who, n: d.relay, tools };
  const short = d.relay ? tp('ev.handoff_relay', params) : undefined;
  const changes = Object.fromEntries(Object.entries(d.changes || {}).filter(([what]) => !d.relay || what !== 'tool'));
  const suffix = handoffReasonSuffix(d, readableName) + handoffExtraSuffix({ ...d, changes }, true);
  return {
    famille: 'arrivee',
    ton: 'live',
    qui: who,
    short,
    texte: (short || tp('ev.fresh_session', params)) + suffix,
  };
}
