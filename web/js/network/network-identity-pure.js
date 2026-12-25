// @ts-check

import { ICONS, TOOLS } from '../core/tools.js';

/**
 * @param {string} agentKind
 * @returns {string}
 */
export function toolOf(agentKind) {
  const f = Object.hasOwn(TOOLS, agentKind) ? TOOLS[agentKind] : null;
  return (f && f.icon) || 'autre';
}

/**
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
 * @param {string|null|undefined} handle
 * @returns {string}
 */
export function machineOf(handle) {
  const s = String(handle || '');
  const i = s.lastIndexOf('@');
  return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : '';
}
