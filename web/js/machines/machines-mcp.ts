
import { api, clear, errorBox, h, toolName } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { formatDateTime } from '../core/formats-pure.ts';
import { globalMcpConfirm, globalMcpList, mcpListReadAt } from './machines-mcp-pure.ts';
import type { GlobalMCPDecision, GlobalMCPRow, MCPFacts, RawAllowlistHost } from './machines-mcp-pure.ts';
import { isMine } from './machines-view-pure.ts';

const asking: Map<string, {decision: GlobalMCPDecision, key: string, params: {name: string, names: string}}> = new Map();

export function mcpLine(facts: MCPFacts | null | undefined): HTMLElement | null {
  if (!facts) return null;
  const global = facts.globalKey ? tp(facts.globalKey, { names: facts.names.join(', ') }) : null;
  const chips = [facts.projectKey ? tp(facts.projectKey) : null, global].filter(Boolean);
  return h('div', { class: 'mcp-line' }, chips.map((text) => h('span', { class: 'mcp-chip', text })));
}

function allowlistRow(machineId: string | number, row: GlobalMCPRow, editable: boolean, reload: () => Promise<unknown>): HTMLElement {
  const id = `${machineId}|${row.name}`;
  const msg = h('div', { class: 'inv-msg mb-msg', role: 'status' });
  let el: HTMLElement;
  const redraw = () => { const next = allowlistRow(machineId, row, editable, reload); el.replaceWith(next); };
  const send = async (decision: GlobalMCPDecision, confirm: boolean) => {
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
      // Caught value is unknown under strict typing; read status and body (409 asks for confirmation).
      const e = (caught as {status?: number, body?: Record<string, unknown>});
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
  const button = (what: string, label: string, run: () => void, extra: string = '') => h('button', { class: `btn small${extra}`, type: 'button',
    text: label, 'aria-label': `${label} · ${row.name}`, dataset: { key: `mcp|${id}|${what}` }, onclick: run });

  const pending = asking.get(id);
  const actions: HTMLElement[] = [];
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

export function mcpAllowlist(machine: {id: string | number, mine?: boolean, host?: (RawAllowlistHost
  & {connector?: unknown}) | null}, reload: () => Promise<unknown>): HTMLElement | null {
  const host = machine.host;
  const list = globalMcpList(host);
  if (!list) return null;
  // isMine reads only optional mine; host has no such field, so weak-type check needs the cast.
  const editable = !!(host && host.connector && isMine((host as Parameters<typeof isMine>[0])));
  const readAt = mcpListReadAt(host);
  return h('div', { class: 'ml-roots-block' },
    h('h3', { class: 'ml-sub-heading', text: tp('machines.mcp_list_title') }),
    h('p', { class: 'ml-muted', text: tp(list.auditKey) }),
    readAt ? h('p', { class: 'ml-muted', text: tp('machines.mcp_list_read_at', { date: formatDateTime(readAt) }) }) : null,
    h('div', { class: 'ml-sub-list' }, list.rows.map((row) => allowlistRow(machine.id, row, editable, reload))));
}
