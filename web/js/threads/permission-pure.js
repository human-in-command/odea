/*
 * Odea v2 — permission-pure.js: answering from "For You" a permission a session is waiting
 * for (docs/conception-permissions.md, part 2). Pure: neither DOM nor network, tested by
 * `node --test tests/front/threads/permission-answer.test.mjs`.
 *
 * The card shows the REAL command (taken by the server from the tool input, never from the
 * `description` field written by the agent) and the full input, unfoldable. Allowing holds
 * for this command, this time: no "always". One does not allow what could not be seen
 * entirely: an input cut by the connector cannot be allowed; a command cut on display can
 * only be allowed with the input unfolded. The answer carries the fingerprint of the
 * displayed input: if it changed since, the server refuses.
 *
 * Never a dead button. Command cut, input folded: the main action is called "Read the whole
 * command" and unfolds; input cut: no button, a readable text in its place. Unfolded, the
 * input reads field by field, texts with their real line breaks.
 */

// @ts-check

/**
 * A permission card as served: an alert or an answerable request. Only what the screens read is
 * listed: `api.generated.d.ts` names the two server cards (PermissionRequestCard,
 * PermissionWaitCard) without declaring them, so there is no generated type to take.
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
 * Is a "For You" card a request to answer?
 * @param {PermissionCard|null|undefined} p
 * @returns {boolean}
 */
export function isRequest(p) {
  return !!p && p.type === REQUEST_TYPE;
}

// The field carrying the command, per tool (the same as the server's,
// `domain/permission_request._CHAMP_COMMANDE`): it goes first. Never `description`: a Bash
// has it, the agent writes it, it stays one field among the others, under its name.
/** @type {Record<string, string>} */
const COMMAND_FIELD = {
  Bash: 'command', PowerShell: 'command',
  Edit: 'file_path', MultiEdit: 'file_path', Write: 'file_path', Read: 'file_path',
  NotebookEdit: 'notebook_path', WebFetch: 'url',
};

/**
 * The tool input, field by field: `[{ name, text }]`. A text is shown as is (its real line
 * breaks, not `\n`), the rest as indented JSON; the command field first, then the others in
 * their order. Nothing is hidden. Not a JSON object: a single line without a name.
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
 * The state of the actions. `expanded`: the full input is open; `inFlight`: an answer is
 * leaving. The main action (`allow`) only exists if the tool can receive "allow": `action` says
 * what it does: `deplier` (command cut, input folded: "Read the whole command") or
 * `allow`. Input cut by the connector: no button, `notice` says it in its place. Never a
 * greyed button without a reason: only `inFlight` greys.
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
 * The body of `POST /api/v3/ui/permissions/{id}/answer`. The reason only leaves with a denial
 * (it is passed to the session). Never another field: neither a permanent rule nor a mode
 * change.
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
 * The text of a server refusal, by its code; '': unknown code (the general error box says
 * it).
 * @param {string|null|undefined} code
 * @returns {string}
 */
export function errorText(code) {
  return code && ERRORS[code] ? tp(ERRORS[code]) : '';
}

/**
 * What the card says after an accepted answer.
 * @param {string} decision
 * @returns {string}
 */
export function doneText(decision) {
  return decision === 'allow' ? tp('perm.allowed_done')
    : tp('perm.denied_done');
}

/**
 * The time left before the deadline, in whole minutes (0 at the lowest); null without a
 * readable deadline.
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
 * What counts, to redraw, of a permission card (alert or request): another input is another
 * card.
 * @param {PermissionCard} p
 * @returns {Array<unknown>}
 */
export function permissionSignature(p) {
  return [p.id, p.type || null, p.description || p.command || null, p.input_sha256 || null];
}

// -- in the thread
// ------------------------------------------------------------------------------
//
// While a thread session waits for a permission, the thread says it above the composer:
// "<session> is waiting for your permission for <tool>: <command>", Allow / Deny when the
// tool can receive the answer (same door as "For You"), otherwise where to answer. "Seen" in
// "For You" does not remove it: only the end of the blockage does (the server no longer
// serves it).

/**
 * What follows the session name, in the thread.
 * @param {PermissionCard|null|undefined} p
 * @returns {string}
 */
export function threadLine(p) {
  return p && p.tool ? tp('perm.waits_tool', { outil: p.tool }) : tp('perm.waits_plain');
}

/**
 * The command shown: the one the server takes from the input (request), otherwise the one
 * the connector read (alert); '' if unknown.
 * @param {PermissionCard|null|undefined} p
 * @returns {string}
 */
export function threadCommand(p) {
  if (!p) return '';
  return (isRequest(p) ? p.command : p.description) || '';
}

/**
 * Where to answer when the thread cannot (alert, or request without any option): the
 * server's instruction, otherwise the terminal.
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
 * The key of a zone entry: it redraws when it changes, and stays as is otherwise (reason
 * being typed, unfolded input).
 * @param {PermissionCard} p
 * @returns {string}
 */
export function threadKey(p) {
  return JSON.stringify(permissionSignature(p));
}
