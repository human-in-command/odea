// Allowing holds for this command, this time: no "always". One does not allow what could not
// be seen entirely (connector-cut input cannot be allowed; display-cut command must unfold).
/** api.generated.d.ts names the card types without declaring them, so fields are listed here. */
export type PermissionCard = {
  id?: number;
  type?: string;
  tool?: string|null;
  input?: unknown;
  input_sha256?: string;
  input_truncated?: boolean;
  command_truncated?: boolean;
  command?: string|null;
  description?: string|null;
  options?: string[]|null;
  expires_on?: string|null;
  since?: string;
  instruction?: string|null;
  session_role?: string|null;
  role?: string|null;
  machine?: string|null;
};
export type InputField = {name: string|null, text: string};

import { tp } from '../i18n/i18n-pure.ts';
const REQUEST_TYPE = 'permission_request';

export function isRequest(p: PermissionCard|null|undefined): boolean {
  return !!p && p.type === REQUEST_TYPE;
}

// Never promote description to command: agent writes description, keep it as a regular field.
const COMMAND_FIELD: Record<string, string> = {
  Bash: 'command', PowerShell: 'command',
  Edit: 'file_path', MultiEdit: 'file_path', Write: 'file_path', Read: 'file_path',
  NotebookEdit: 'notebook_path', WebFetch: 'url',
};

export function inputFields(entry: unknown, tool: string|null|undefined): InputField[] {
  if (typeof entry !== 'string') return [];
  let v;
  try {
    v = JSON.parse(entry);
  } catch (e) {
    return [{ name: null, text: entry }];
  }
  if (typeof v !== 'object' || v === null || Array.isArray(v)) {
    return [{ name: null, text: JSON.stringify(v, null, 2) }];
  }
  const fields = (v as Record<string, unknown>);
  const head = COMMAND_FIELD[tool || ''];
  const names = Object.keys(fields);
  if (head && names.includes(head)) names.splice(names.indexOf(head), 1), names.unshift(head);
  return names.map((name) => {
    const value = fields[name];
    return { name, text: typeof value === 'string' ? value : JSON.stringify(value, null, 2) };
  });
}

export function buttonsState(card: PermissionCard|null|undefined, { expanded = false, inFlight = false }: {expanded?: boolean, inFlight?: boolean} = {}) {
  const p = card;
  const options = (p && p.options) || [];
  const a = { visible: options.includes('allow'), enabled: !inFlight, action: 'allow', label: tp('perm.allow') };
  const r = { visible: options.includes('deny'), enabled: !inFlight };
  let notice = '';
  if (a.visible && p?.input_truncated) {
    a.visible = false;
    notice = tp('perm.input_truncated_full');
  } else if (a.visible && p?.command_truncated && !expanded) {
    a.action = 'deplier';
    a.label = tp('perm.read_full');
  }
  return { allow: a, deny: r, notice };
}

export function sendable(state: ReturnType<typeof buttonsState>, decision: string|null|undefined): boolean {
  if (decision === 'deny') return state.deny.visible;
  return decision === 'allow' && state.allow.visible && state.allow.action === 'allow';
}

const OVER = new Set(['already_closed_request', 'already_decided', 'expired', 'session_ended', 'not_found']);

export function isOver(code: unknown) {
  return OVER.has(String(code));
}

/**
 * The reason only leaves with a denial; never another field (neither a permanent rule nor a
 * mode change).
 */
export function answerBody(card: PermissionCard, decision: string, reason?: string|null): PermissionAnswerBody {
  if (decision !== 'allow' && decision !== 'deny') throw new Error(`décision inconnue : ${decision}`);
  const body: PermissionAnswerBody = { decision, input_sha256: card.input_sha256 };
  const m = typeof reason === 'string' ? reason.trim() : '';
  if (decision === 'deny' && m) body.reason = m.slice(0, 500);
  return body;
}

const ERRORS: Record<string, string> = {
  already_closed_request: 'perm.err_closed',
  already_decided: 'perm.err_closed',
  expired: 'perm.err_expired',
  input_changed: 'perm.err_changed',
  input_truncated: 'perm.err_truncated',
  session_ended: 'perm.err_ended',
  unknown_option: 'perm.err_unsupported',
  permission_answers_disabled: 'perm.err_disabled',
  not_found: 'perm.err_unknown',
};

export type PermissionAnswerBody = {
  decision: string;
  input_sha256?: string;
  reason?: string;
};

export function errorText(code: string|null|undefined): string {
  return code && ERRORS[code] ? tp(ERRORS[code]) : '';
}

export function doneText(decision: string): string {
  return decision === 'allow' ? tp('perm.allowed_done')
    : tp('perm.denied_done');
}

export function minutesLeft(p: PermissionCard|null|undefined, nowMs: number): number|null {
  const t = Date.parse((p && p.expires_on) || '');
  if (Number.isNaN(t)) return null;
  return Math.max(0, Math.floor((t - nowMs) / 60000));
}

export function permissionSignature(p: PermissionCard): Array<unknown> {
  return [p.id, p.type || null, p.description || p.command || null, p.input_sha256 || null];
}

export function threadLine(p: PermissionCard|null|undefined): string {
  return p && p.tool ? tp('perm.waits_tool', { outil: p.tool }) : tp('perm.waits_plain');
}

export function threadCommand(p: PermissionCard|null|undefined): string {
  if (!p) return '';
  return (isRequest(p) ? p.command : p.description) || '';
}

export function threadInstruction(p: PermissionCard|null|undefined): string {
  if (isRequest(p) && ((p?.options || []).length)) return '';
  if (p && p.instruction) return p.instruction;
  const who = (p && (p.session_role || p.role)) || '';
  const where = (p && p.machine) || '';
  if (who && where) return tp('perm.reply_terminal_who_where', { nom: who, machine: where });
  if (who) return tp('perm.reply_terminal_who', { nom: who });
  if (where) return tp('perm.reply_terminal_where', { machine: where });
  return tp('perm.reply_terminal');
}

export function threadKey(p: PermissionCard): string {
  return JSON.stringify(permissionSignature(p));
}
