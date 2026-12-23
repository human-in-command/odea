// @ts-check
/*
 * Odea v2 — network-identity-pure.js: the identity of a session in the scene: its tool, its paying account, its machine. It reads the tool sheet (tools.js, data only): layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

import { ICONS, TOOLS } from '../core/tools.js';

// -- the identity of a session in the scene ---------------------------------------
//
// The user wants to recognize at a glance a session's tool, account and machine. The icon
// says the tool, the ring the paying account, the letter the machine. A working session has
// its card.

/**
 * The tool of a session, as the icon draws it: `claude` (Claude Code), `cursor` (Cursor),
 * `zcode` (ZCode), `codex` (Codex), `gemini` (Gemini), `opencode` (OpenCode), `vibe`
 * (Mistral Vibe), `grok` (Grok Build), or `autre`: the `icon` of the tool sheet.
 * @param {string} agentKind
 * @returns {string}
 */
export function toolOf(agentKind) {
  const f = Object.hasOwn(TOOLS, agentKind) ? TOOLS[agentKind] : null;
  return (f && f.icon) || 'autre';
}

/**
 * The account running a session, from its tool and model: `claude` (Claude subscription),
 * `glm` (GLM Coding Plan: ZCode, or a GLM model), `groupe` (Cursor, team account), `openai`
 * (Codex: ChatGPT account or API key), `google` (Gemini: Google AI Ultra subscription),
 * `autre`.
 * @param {string} agentKind
 * @param {string|null} [model]
 * @returns {string}
 */
export function accountOf(agentKind, model) {
  if (/^glm/i.test(String(model || ''))) return 'glm';
  const f = Object.hasOwn(TOOLS, agentKind) ? TOOLS[agentKind] : null;
  return (f && f.account) || ICONS[toolOf(agentKind)].account;
}

/**
 * The machine of a session: the part after the last `@` of its handle (`` without one or without a handle).
 * @param {string|null|undefined} handle
 * @returns {string}
 */
export function machineOf(handle) {
  const s = String(handle || '');
  const i = s.lastIndexOf('@');
  return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : '';
}
