import { api, h, navigate, tag, toolName } from '../core/core.ts';
import { toolPermissionNote, toolVersionNote } from './machines-tool-version-pure.ts';
import { toolUpdateView } from './machines-tool-update-pure.ts';
import { toggleReconnect } from './machine-connect.ts';
import { canReconnect } from './machine-connect-pure.ts';
import { launchConsentBlock } from './launch-consent.ts';
import { awaitsConsent } from './launch-consent-pure.ts';
import { connectableTools } from '../core/tools.ts';
import { doOpenMenu } from '../sessions/session-actions.ts';
import type { MenuItemSpec } from '../core/menu-pure.ts';
import { toolIcon } from './tool-icons.ts';
import { currentAppLanguage, noticeText, tn, tp } from '../i18n/i18n-pure.ts';
import { formatDateTime } from '../core/formats-pure.ts';
import { mergeCandidates } from './machines-pure.ts';
import { machineSessionsPath } from '../sessions/sessions-pure.ts';
import { mcpAllowlist, mcpLine } from './machines-mcp.ts';
import { projectCommandsBlock } from './machines-commands.ts';
import { action, machineTools } from './machines-inventory.ts';
import type { ToolRow } from './machines-inventory.ts';
import { CHOICES, changeable, message, pairProvider, safeSubRow, toolConnectionNodes, toolTitle } from './machines-cells-parts.ts';
import type { BoardColumn, BoardToolRow, CellsContext, ScreenModel } from './machines-cells-parts.ts';
import { createToolCells } from './machines-cells-switches.ts';
import { formatToolDecisionTrace } from './machines-delegations-pure.ts';

/**
 * Informs and never blocks a launch (#1723).
 */
function versionNote(o: ToolRow): HTMLElement | null {
  const note = toolVersionNote({ status: o.compat, version: o.version, min: o.testedMin, max: o.testedMax });
  if (!note) return null;
  const tip = tp(note.tipKey, note.tipArgs);
  return note.kind === 'older'
    ? tag(tp(note.labelKey), 'warn', tip)
    : h('span', { class: 'faint', text: tp(note.labelKey), title: tip });
}

function permissionLine(o: ToolRow): HTMLElement | null {
  const note = toolPermissionNote(o.declared);
  return note ? h('div', { class: 'ml-tool-permission', text: tp(note.key, { value: note.value }) }) : null;
}

function updateLine(c: BoardColumn, o: ToolRow, msg: HTMLElement, reload: () => unknown): HTMLElement | null {
  const view = toolUpdateView({ available: o.available, availableCompat: o.availableCompat, testedMin: o.testedMin,
    testedMax: o.testedMax, capable: o.updateCapability?.state === 'yes', mine: !!c.mine, update: o.update });
  if (!view) return null;
  const reason = view.tipKey === 'machines.update_unsupported_tip'
    ? noticeText(o.updateCapability?.reason_code, o.updateCapability?.reason) : '';
  const tip = view.tipKey ? reason || tp(view.tipKey) : null;
  let button: HTMLButtonElement | null = null;
  if (view.button) {
    const b = h('button', { class: 'btn small', type: 'button', text: tp(view.button === 'retry' ? 'machines.update_retry' : 'machines.update_button'),
      dataset: { key: `update|${c.id}|${o.outil}` } });
    b.addEventListener('click', () => action([b], msg,
      () => api('POST', `/api/v3/ui/machines/${c.id}/tools/${encodeURIComponent(o.outil)}/update`), reload));
    button = b;
  }
  return h('div', { class: `ml-tool-update is-${view.tone}`, title: tip },
    view.warning ? h('span', { class: 'ml-tool-update-warn', text: tp(view.warning.labelKey, view.warning.labelArgs) }) : null,
    h('span', { text: tp(view.labelKey, view.labelArgs) }),
    button);
}

export function createTabCells(ctx: CellsContext) {
  const { toolCell } = createToolCells(ctx);
    function detailTools(c: BoardColumn, m: ScreenModel): HTMLElement {
    const list = c.host ? machineTools(c.host).filter((o) => o.etat !== 'removed') : [];
    const allowlist = mcpAllowlist(c, ctx.reload);
    const commands = projectCommandsBlock(c, ctx.reload, true);
    const ordered = (body: HTMLElement) => h('div', null, body, allowlist, commands);
    if (!list.length) return ordered(h('p', { class: 'ml-empty', text: tp('machines.no_tool', { tools: connectableTools().join(', ') }) }));
    const byTool = new Map(m.tools.map((r) => [r.tool, r]));
    return ordered(h('div', { class: 'ml-sub-list' }, list.map((o) => {
      const st = o.etat;
      const fallbackState = st === 'excluded' ? 'off' : st === 'detected' ? 'new' : 'on';
      const row: BoardToolRow = byTool.get(o.outil) || {
        tool: o.outil, deprecated: !!o.deprecie,
        cells: new Map([[c.id, { state: fallbackState, version: o.version, fixed: !st, account: o.account }]]),
      };
      const msg = message();
      const prov = pairProvider(o.outil, o.account, m.accountsById);
      const stateKey = st === 'absent' ? 'machines.inv_gone' : st === 'excluded' ? 'machines.ignored' : st === 'detected' ? 'machines.inv_to_confirm' : 'machines.used';
      let rightControl: HTMLElement | null = null;
      if (st === 'absent') {
        if (changeable(c)) {
          const remBtn = h('button', { class: 'btn small', type: 'button', text: tp('machines.i_removed_it'), title: tp('machines.inv_removed_tip') });
          remBtn.addEventListener('click', () => action([remBtn], msg,
            () => api('POST', CHOICES, { machine_id: c.id, kind: 'tool', key: o.outil, state: 'removed' }), ctx.reload));
          rightControl = remBtn;
        }
      } else {
        rightControl = toolCell(c, row, msg);
      }
      const line = safeSubRow(h('div', { class: 'ml-sub-main' },
        toolIcon(row.tool), toolTitle(o.outil, !!o.deprecie), o.version ? h('span', { class: 'mono ml-muted', text: o.version }) : null,
        versionNote(o), prov ? h('span', { class: 'ml-muted', text: `· ${prov}` }) : null, ...toolConnectionNodes(o),
        h('span', { class: `ml-chip-state ${st || 'confirmed'}`, text: tp(stateKey) })), h('div', { class: 'ml-sub-right' }, rightControl), msg, mcpLine(o.mcp));
      const update = st === 'absent' ? null : updateLine(c, o, msg, ctx.reload);
      if (update) line.appendChild(update);
      const permission = st === 'absent' ? null : permissionLine(o);
      if (permission) line.appendChild(permission);
      const trace = formatToolDecisionTrace({ state: st, decidedBy: o.decidedBy, decidedAt: o.decidedAt });
      if (trace) line.appendChild(h('div', { class: 'ml-tool-trace', text: trace.text }));
      if (o.majorConfirmedBy && o.majorConfirmedAt) {
        line.appendChild(h('div', { class: 'ml-tool-trace', text: tp('machines.major_confirmed', {
          major: o.major || '', who: o.majorConfirmedBy,
          date: formatDateTime(new Date(o.majorConfirmedAt), currentAppLanguage()),
        }) }));
      }
      if (awaitsConsent(o)) {
        line.appendChild(launchConsentBlock({ machineId: c.id, machine: c.name || '', toolId: o.outil,
          tool: toolName(o.outil), kind: o.consent?.kind || '', request: o.consentRequest, mine: c.mine }, ctx.reload));
      }
      return line;
    })));
  }


  return { detailTools };
}

export function createDrawerCells(ctx: CellsContext) {
  const { detailTools } = createTabCells(ctx);
  function machineMenu(c: BoardColumn, m: ScreenModel): HTMLElement {
    const b = h('button', { class: 'ml-menu-btn', type: 'button', text: '···', 'aria-haspopup': 'menu', 'aria-expanded': 'false',
      'aria-label': tp('machines.menu_of', { machine: c.name }), dataset: { key: `menu|${c.id}` } });
    const items = () => {
      const out: Array<'-' | MenuItemSpec> = [];
      const n = c.host ? (c.host.sessions || []).length : 0;
      if (n) out.push({ label: tn('machines.menu_sessions', n), action: () => navigate(machineSessionsPath(c.name || '')) });
      const host = c.host;
      if (host && c.health !== 'cut' && canReconnect(host)) {
        out.push({ label: tp('reconnect.button'), action: () => toggleReconnect(host, ctx.connectView) });
      }
      if (c.token && !c.token.is_operator && c.mine) {
        out.push('-');
        if (mergeCandidates(c.token, m.tokensList).length) {
          out.push({ label: tp('admin.merge_dots'), action: () => ctx.openMachine(c.id, '.mmerge-btn') });
        }
        out.push({ label: tp('admin.retire_dots'), action: () => ctx.openMachine(c.id, '.mwithdrawal-btn') });
        if (c.token.active_token) {
          out.push({ label: tp('machines.menu_cut'), danger: true, action: () => ctx.openMachine(c.id, '.mrevoke-btn') });
        }
      }
      return { title: c.name || undefined, items: out };
    };
    b.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); doOpenMenu(b, items); });
    return b;
  }

  return { detailTools, machineMenu };
}
