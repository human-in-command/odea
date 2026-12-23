// @ts-check
/*
 * Odea v2 — machines-mcp.js: the MCP line of a tool on a machine (Machines drawer and tool
 * sheet): one chip for the project's `.mcp.json`, one for the global servers. Also the machine's
 * global MCP allowlist (Machines drawer): allow, exclude, remove a decision.
 */

import { api, clear, errorBox, h, toolName } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { globalMcpConfirm, globalMcpList } from './machines-mcp-pure.js';
import { isMine } from './machines-view-pure.js';

/**
 * Confirmations awaiting an answer, by machine and server: a refresh of the screen keeps them.
 * @type {Map<string, {decision: import('./machines-mcp-pure.js').GlobalMCPDecision,
 *   key: string, params: {name: string, names: string}}>}
 */
const asking = new Map();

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

/**
 * @param {string | number} machineId
 * @param {import('./machines-mcp-pure.js').GlobalMCPRow} row
 * @param {boolean} editable
 * @param {() => Promise<unknown>} reload
 * @returns {HTMLElement}
 */
function allowlistRow(machineId, row, editable, reload) {
  const id = `${machineId}|${row.name}`;
  const msg = h('div', { class: 'inv-msg mb-msg', role: 'status' });
  /** @type {HTMLElement} */
  let el;
  const redraw = () => { const next = allowlistRow(machineId, row, editable, reload); el.replaceWith(next); };
  /**
   * @param {import('./machines-mcp-pure.js').GlobalMCPDecision} decision
   * @param {boolean} confirm
   */
  const send = async (decision, confirm) => {
    const buttons = Array.from(el.querySelectorAll('button'));
    const disabled = buttons.map((b) => b.disabled);
    buttons.forEach((b) => { b.disabled = true; });
    clear(msg);
    try {
      if (decision === 'removed') {
        await api('POST', '/api/v3/ui/machines/choices/remove', { machine_id: machineId, key: row.name, confirm });
      } else {
        await api('POST', '/api/v3/ui/machines/choices',
          { machine_id: machineId, kind: 'global_mcp', key: row.name, state: decision, confirm });
      }
      asking.delete(id);
      await reload();
    } catch (caught) {
      // A caught value is unknown under strict typing; the refusal status and body are read from it (a 409 asks for confirmation).
      const e = /** @type {{status?: number, body?: Record<string, unknown>}} */ (caught);
      const ask = e.status === 409 ? globalMcpConfirm(e.body, row.name, decision) : null;
      if (ask) {
        asking.set(id, { decision, ...ask });
        redraw();
        return;
      }
      buttons.forEach((b, i) => { b.disabled = !!disabled[i]; });
      if (e.status !== 401) msg.appendChild(errorBox(e));
    }
  };
  /**
   * @param {string} what
   * @param {string} label
   * @param {() => void} run
   * @param {string} [extra]
   */
  const button = (what, label, run, extra = '') => h('button', { class: `btn small${extra}`, type: 'button',
    text: label, 'aria-label': `${label} · ${row.name}`, dataset: { key: `mcp|${id}|${what}` }, onclick: run });

  const pending = asking.get(id);
  const actions = [];
  if (editable && !pending) {
    if (row.canAllow) actions.push(button('allow', tp('machines.mcp_allow'), () => send('confirmed', false)));
    if (row.canExclude) {
      const exclude = button('exclude', tp('machines.exclude'), () => send('excluded', false));
      if (row.excludeBlocked) {
        exclude.setAttribute('disabled', '');
        exclude.setAttribute('title', tp('machines.mcp_also_file'));
      }
      actions.push(exclude);
    }
    if (row.canRemove) actions.push(button('remove', tp('machines.mcp_remove'), () => send('removed', false)));
  }
  const notes = [row.tools.map(toolName).join(', '), ...row.noteKeys.map((k) => tp(k))].filter(Boolean);
  el = h('div', { class: 'ml-sub-row' },
    h('div', { class: 'ml-sub-main' },
      h('strong', { class: 'mono', text: row.name }),
      h('span', { class: 'ml-chip-state', text: tp(row.statusKey) }),
      notes.length ? h('span', { class: 'ml-muted', text: `· ${notes.join(' · ')}` }) : null),
    h('div', { class: 'ml-sub-right mcp-actions' }, actions),
    pending ? h('div', { class: 'mcp-ask' },
      h('p', { text: tp(pending.key, pending.params) }),
      h('div', { class: 'mcp-actions' },
        button('cancel', tp('common.cancel'), () => { asking.delete(id); redraw(); }),
        button('confirm', tp('machines.mcp_confirm'), () => send(pending.decision, true), ' danger'))) : null,
    msg);
  return el;
}

/**
 * The global MCP allowlist of a machine, null when there is nothing to show.
 * @param {{id: string | number, mine?: boolean, host?: (import('./machines-mcp-pure.js').RawAllowlistHost
 *   & {connector?: unknown}) | null}} machine
 * @param {() => Promise<unknown>} reload
 * @returns {HTMLElement|null}
 */
export function mcpAllowlist(machine, reload) {
  const host = machine.host;
  const list = globalMcpList(host);
  if (!list) return null;
  // isMine reads only the optional `mine`; host has no such field, so the weak-type check needs the cast.
  const editable = !!(host && host.connector && isMine(/** @type {Parameters<typeof isMine>[0]} */ (host)));
  return h('div', { class: 'ml-roots-block' },
    h('h3', { class: 'ml-sub-heading', text: tp('machines.mcp_list_title') }),
    h('p', { class: 'ml-muted', text: tp(list.auditKey) }),
    h('div', { class: 'ml-sub-list' }, list.rows.map((row) => allowlistRow(machine.id, row, editable, reload))));
}
