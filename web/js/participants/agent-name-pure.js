// @ts-check

/**
 * @typedef {object} AgentNameSource
 * @property {boolean} [human]
 * @property {boolean} [external]
 * @property {boolean} [author_external]
 * @property {boolean} [is_mine]
 * @property {string|null} [agent_type]
 * @property {string|null} [author_type]
 * @property {string|null} [owner_display_name]
 * @property {string|null} [author_owner_display_name]
 * @property {string|{display_name?: string, login?: string}|null} [owner]
 * @property {string|null} [public_name_source]
 * @property {string|null} [author_public_name_source]
 * @property {string|null} [display_name]
 * @property {string|null} [name]
 * @property {string|null} [agent_name]
 * @property {string|null} [author_name]
 * @property {string|null} [agent]
 * @property {string|null} [who]
 * @property {string|null} [author_handle]
 * @property {string|null} [ref]
 * @property {string|null} [author_ref]
 */

import { tp } from '../i18n/i18n-pure.js';

/** @type {Readonly<Record<string, string>>} */
const TOOL_LABELS = Object.freeze({
  'claude-code': 'Claude Code',
  claude: 'Claude Code',
  codex: 'Codex',
  'cursor-agent': 'Cursor',
  'cursor-ide': 'Cursor IDE',
  gemini: 'Gemini',
  grok: 'Grok',
  zcode: 'ZCode',
});

/** @param {string|null|undefined} t @returns {boolean} */
function isHumanOrGuestType(t) {
  const s = String(t || '').trim().toLowerCase();
  return s === 'human' || s === 'guest';
}

/** @param {AgentNameSource|null|undefined} x @returns {boolean} */
export function isExternalAgent(x) {
  if (!x || typeof x !== 'object') return false;
  if (x.human === true) return false;
  if (isHumanOrGuestType(x.agent_type || x.author_type)) return false;
  return !!(x.external || x.author_external || x.is_mine === false);
}

/** @param {string|null|undefined} agentType @returns {string} */
function publicToolLabel(agentType) {
  const s = String(agentType || '').trim().toLowerCase();
  if (!s || s === 'app' || s === 'application' || isHumanOrGuestType(s)) return '';
  return TOOL_LABELS[s] || String(agentType).trim();
}

/** @param {AgentNameSource|null|undefined} x @returns {string} */
function extractOwnerName(x) {
  if (!x || typeof x !== 'object') return '';
  if (x.owner_display_name) return String(x.owner_display_name).trim();
  if (x.author_owner_display_name) return String(x.author_owner_display_name).trim();
  if (typeof x.owner === 'string') return x.owner.trim();
  if (x.owner && typeof x.owner === 'object') {
    return String(x.owner.display_name || x.owner.login || '').trim();
  }
  return '';
}

/** @param {string|null|undefined} owner @param {string|null|undefined} agentType @returns {string} */
export function neutralAgentLabel(owner, agentType) {
  const who = String(owner || '').trim();
  const tool = publicToolLabel(agentType);
  if (who && tool) return tp('agent.neutral_owner_tool', { qui: who, outil: tool });
  if (who) return tp('agent.neutral_owner', { qui: who });
  if (tool) return tp('agent.neutral_tool', { outil: tool });
  return tp('agent.neutral');
}

// Translates English server neutral labels into the active UI language.
/** @param {string} name @returns {string} */
export function localizedPublicName(name) {
  const m = /^(?:agent of (.+?)|external agent)(?: · (.+))?$/.exec(name);
  return m ? neutralAgentLabel(m[1], m[2]) : name;
}

/** @param {AgentNameSource|null|undefined} x @returns {string} */
export function publicNameSource(x) {
  if (!x || typeof x !== 'object') return '';
  const raw = x.public_name_source || x.author_public_name_source || '';
  return String(raw).trim().toLowerCase();
}

// False on fallback labels, which already include the owner's name.
/** @param {AgentNameSource|null|undefined} x @returns {boolean} */
export function shouldAppendOwner(x) {
  if (!x || typeof x !== 'object') return true;
  if (publicNameSource(x) === 'fallback') return false;
  return true;
}

// Safe public display name for external agents; never derives from handle, repo, or machine.
/** @param {AgentNameSource|null|undefined} x @returns {string} */
export function externalAgentDisplayName(x) {
  if (!x || typeof x !== 'object') return neutralAgentLabel('', '');
  const owner = extractOwnerName(x);
  const agentType = x.agent_type || x.author_type || '';
  const src = publicNameSource(x);

  if (src === 'fallback') {
    return neutralAgentLabel(owner, agentType);
  }

  const candidate = String(
    x.display_name || x.name || x.agent_name || x.author_name || x.agent || x.who || x.author_handle || '',
  ).trim();

  // Never render a raw "folder-tool@machine" handle for an external agent.
  if (candidate && !candidate.includes('@')) {
    return candidate;
  }
  return neutralAgentLabel(owner, agentType);
}

// Opaque server ref only for external agents; never exposes handle, machine, or session_code.
/** @param {AgentNameSource|null|undefined} x @returns {string} */
export function externalAgentAddress(x) {
  if (!x || typeof x !== 'object') return '';
  const ref = String(x.ref || x.author_ref || '').trim();
  if (ref && !ref.includes('@')) return ref;
  return '';
}
