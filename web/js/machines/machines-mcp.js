// @ts-check
/*
 * Odea v2 — machines-mcp.js: the read-only MCP line of a tool on a machine (Machines drawer and
 * tool sheet): one chip for the project's `.mcp.json`, one for the global servers.
 */

import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * @param {import('./machines-mcp-pure.js').MCPFacts|null|undefined} facts
 * @returns {HTMLElement|null}
 */
export function mcpLine(facts) {
  if (!facts) return null;
  const global = facts.globalKey ? tp(facts.globalKey, { names: facts.names.join(', ') }) : null;
  const chips = [facts.projectKey ? tp(facts.projectKey) : null, global].filter(Boolean);
  return h('div', { class: 'mcp-line' }, chips.map((text) => h('span', { class: 'mcp-chip', text })));
}
