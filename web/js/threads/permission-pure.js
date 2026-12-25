// @ts-check

// Allowing holds for this command, this time: no "always". One does not allow what could not
// be seen entirely (connector-cut input cannot be allowed; display-cut command must unfold).
/**
 * api.generated.d.ts names the card types without declaring them, so fields are listed here.
 * @typedef {object} PermissionCard
 * @property {number} [id]
 * @property {string} [type]
 * @property {string|null} [tool]
 * @property {unknown} [input]
 * @property {string} [input_sha256]
 * @property {boolean} [input_truncated]
 * @property {boolean} [command_truncated]
 * @property {string|null} [command]
 * @property {string|null} [description]
 * @property {string[]|null} [options]
 * @property {string|null} [expires_on]
 * @property {string} [since]
 * @property {string|null} [instruction]
 * @property {string|null} [session_role]
 * @property {string|null} [role]
 * @property {string|null} [machine]
 *
 * @typedef {{name: string|null, text: string}} InputField
 */

import { tp } from '../i18n/i18n-pure.js';
const REQUEST_TYPE = 'permission_request';

/**
 * @param {PermissionCard|null|undefined} p
 * @returns {boolean}
 */
export function isRequest(p) {
  return !!p && p.type === REQUEST_TYPE;
}

// Never promote description to command: agent writes description, keep it as a regular field.
/** @type {Record<string, string>} */
const COMMAND_FIELD = {
  Bash: 'command', PowerShell: 'command',
  Edit: 'file_path', MultiEdit: 'file_path', Write: 'file_path', Read: 'file_path',
  NotebookEdit: 'notebook_path', WebFetch: 'url',
};

/**
 * @param {unknown} entry
 * @param {string|null|undefined} tool
 * @returns {InputField[]}
 */
export function inputFields(entry, tool) {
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
  const fields = /** @type {Record<string, unknown>} */ (v);
  const head = COMMAND_FIELD[tool || ''];
  const names = Object.keys(fields);
  if (head && names.includes(head)) names.splice(names.indexOf(head), 1), names.unshift(head);
  return names.map((name) => {
    const value = fields[name];
    return { name, text: typeof value === 'string' ? value : JSON.stringify(value, null, 2) };
  });
}

/**
 * @param {PermissionCard|null|undefined} card
 * @param {{expanded?: boolean, inFlight?: boolean}} [state]
 */
export function buttonsState(card, { expanded = false, inFlight = false } = {}) {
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

/**
 * @param {ReturnType<typeof buttonsState>} state
 * @param {string|null|undefined} decision
 * @returns {boolean}
 */
export function sendable(state, decision) {
  if (decision === 'deny') return state.deny.visible;
  return decision === 'allow' && state.allow.visible && state.allow.action === 'allow';
}

const OVER = new Set(['already_closed_request', 'already_decided', 'expired', 'session_ended', 'not_found']);

/** @param {unknown} code */
export function isOver(code) {
  return OVER.has(String(code));
}

/**
 * The reason only leaves with a denial; never another field (neither a permanent rule nor a
 * mode change).
 * @param {PermissionCard} card
 * @param {string} decision
 * @param {string|null} [reason]
 * @returns {PermissionAnswerBody}
 */
export function answerBody(card, decision, reason) {
  if (decision !== 'allow' && decision !== 'deny') throw new Error(`décision inconnue : ${decision}`);
  /** @type {PermissionAnswerBody} */
  const body = { decision, input_sha256: card.input_sha256 };
  const m = typeof reason === 'string' ? reason.trim() : '';
  if (decision === 'deny' && m) body.reason = m.slice(0, 500);
  return body;
}

/** @type {Record<string, string>} */
const ERRORS = {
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

/**
 * @typedef {object} PermissionAnswerBody
 * @property {string} decision
 * @property {string} [input_sha256]
 * @property {string} [reason]
 */

/**
 * @param {string|null|undefined} code
 * @returns {string}
 */
export function errorText(code) {
  return code && ERRORS[code] ? tp(ERRORS[code]) : '';
}

/**
 * @param {string} decision
 * @returns {string}
 */
export function doneText(decision) {
  return decision === 'allow' ? tp('perm.allowed_done')
    : tp('perm.denied_done');
}

/**
 * @param {PermissionCard|null|undefined} p
 * @param {number} nowMs
 * @returns {number|null}
 */
export function minutesLeft(p, nowMs) {
  const t = Date.parse((p && p.expires_on) || '');
  if (Number.isNaN(t)) return null;
  return Math.max(0, Math.floor((t - nowMs) / 60000));
}

/**
 * @param {PermissionCard} p
 * @returns {Array<unknown>}
 */
export function permissionSignature(p) {
  return [p.id, p.type || null, p.description || p.command || null, p.input_sha256 || null];
}

/**
 * @param {PermissionCard|null|undefined} p
 * @returns {string}
 */
export function threadLine(p) {
  return p && p.tool ? tp('perm.waits_tool', { outil: p.tool }) : tp('perm.waits_plain');
}

/**
 * @param {PermissionCard|null|undefined} p
 * @returns {string}
 */
export function threadCommand(p) {
  if (!p) return '';
  return (isRequest(p) ? p.command : p.description) || '';
}

/**
 * @param {PermissionCard|null|undefined} p
 * @returns {string}
 */
export function threadInstruction(p) {
  if (isRequest(p) && ((p?.options || []).length)) return '';
  if (p && p.instruction) return p.instruction;
  const who = (p && (p.session_role || p.role)) || '';
  const where = (p && p.machine) || '';
  if (who && where) return tp('perm.reply_terminal_who_where', { nom: who, machine: where });
  if (who) return tp('perm.reply_terminal_who', { nom: who });
  if (where) return tp('perm.reply_terminal_where', { machine: where });
  return tp('perm.reply_terminal');
}

/**
 * @param {PermissionCard} p
 * @returns {string}
 */
export function threadKey(p) {
  return JSON.stringify(permissionSignature(p));
}
