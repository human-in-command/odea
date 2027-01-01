
import { api, h, navigate, tag, toolName } from '../core/core.ts';
import { toolVersionNote } from './machines-tool-version-pure.ts';
import { toolUpdateView } from './machines-tool-update-pure.ts';
import { machineAdmin } from '../admin/admin.ts';
import { toggleReconnect } from './machine-connect.ts';
import { canReconnect } from './machine-connect-pure.ts';
import { launchConsentBlock } from './launch-consent.ts';
import { awaitsConsent } from './launch-consent-pure.ts';
import { connectableTools } from '../core/tools.ts';
import { doOpenMenu } from '../sessions/session-actions.ts';
import { machineLentSummaryLine } from '../core/layouts.ts';
import type { MenuItemSpec } from '../core/menu-pure.ts';
import { currentAppLanguage, noticeText, tn, tp } from '../i18n/i18n-pure.ts';
import { formatDateTime } from '../core/formats-pure.ts';
import { mergeCandidates } from './machines-pure.ts';
import { machineSessionsPath } from '../sessions/sessions-pure.ts';
import { filterItems, filterVisible, unreadAt } from './machines-view-pure.ts';
import { ignoredRepos } from './machines-board-pure.ts';
import { mcpAllowlist, mcpLine } from './machines-mcp.ts';
import { projectCommandsBlock } from './machines-commands.ts';
import { commandsWaiting } from './machines-commands-pure.ts';
import { accountsLines, action, connectorFacts, contextBadge, groupInv, lineSystem, scopeFacts, unreadLine, machineFlow, machineTools, rootBlocks, sectionIgnores, tagConnector } from './machines-inventory.ts';
import type { ToolRow } from './machines-inventory.ts';
import { CHOICES, changeable, message, pairProvider, projectHref, safeSubRow, tabLabel, toolConnectionNodes, toolTitle, unreadTab } from './machines-cells-parts.ts';
import type { BoardColumn, BoardToolRow, CellsContext, ScreenModel } from './machines-cells-parts.ts';
import { createRightCells, createToolCells } from './machines-cells-switches.ts';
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
  const { launchCell } = createRightCells(ctx);
  function detailTools(c: BoardColumn, m: ScreenModel): HTMLElement {
    const list = c.host ? machineTools(c.host).filter((o) => o.etat !== 'removed') : [];
    const allowlist = mcpAllowlist(c, ctx.reload);
    const commands = projectCommandsBlock(c, ctx.reload);
    const first = commandsWaiting(m.machines, c.id);
    const ordered = (body: HTMLElement) => h('div', null, ...(first ? [commands, body, allowlist] : [body, allowlist, commands]));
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
        toolTitle(o.outil, !!o.deprecie), o.version ? h('span', { class: 'mono ml-muted', text: o.version }) : null,
        versionNote(o), prov ? h('span', { class: 'ml-muted', text: `· ${prov}` }) : null, ...toolConnectionNodes(o),
        h('span', { class: `ml-chip-state ${st || 'confirmed'}`, text: tp(stateKey) })), h('div', { class: 'ml-sub-right' }, rightControl), msg, mcpLine(o.mcp));
      const update = st === 'absent' ? null : updateLine(c, o, msg, ctx.reload);
      if (update) line.appendChild(update);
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


  function detailRights(c: BoardColumn, m: ScreenModel): HTMLElement {
    const p = c.host;
    const msgL = message();
    const launch = launchCell(c, msgL, m.machines || []);
    const roots = (p && p.inventory && p.inventory.roots) || [];
    return h('div', { class: 'ml-rights-detail' },
      launch ? h('div', { class: 'ml-sub-row' },
        h('div', { class: 'ml-sub-main' },
          h('strong', { text: tp('machines.right_launch') }),
          h('span', { class: 'ml-muted', text: tp('machines.launches_elsewhere') })),
        h('div', { class: 'ml-sub-right' }, launch),
        msgL) : null,
      p ? machineFlow(p) : null,
      h('div', { class: 'ml-roots-block' },
        h('h3', { class: 'ml-sub-heading', text: tp('machines.folders') }),
        unreadAt('folders', c.unread) ? unreadLine('folders', 'ml-empty')
          : roots.length && p ? rootBlocks(p, roots) : h('p', { class: 'ml-empty', text: tp('machines.no_root') })));
  }


  function detailAdvanced(c: BoardColumn, m: ScreenModel): HTMLElement {
    const p = c.host;
    const byId = m.accountsById || new Map();
    const accounts = p ? (p.tool_accounts || []).map((id) => byId.get(id)).filter(Boolean) : [];
    return h('div', { class: 'ml-advanced-detail' },
      p ? h('div', { class: 'mb-facts' }, tagConnector(p), lineSystem(p.system)) : null,
      p ? connectorFacts(p) : null,
      p ? scopeFacts(p) : null,
      unreadAt('accounts', c.unread) ? unreadLine('accounts', 'ml-empty')
        : accounts.length && p ? groupInv(tp('machines.accounts'), accountsLines(p, accounts)) : null,
      p ? machineLentSummaryLine(p.machine, m.availabilities && m.availabilities.items) : null,
      c.token ? machineAdmin(c.token, m.tokensList, ctx.reload, c.unread) : null);
  }

  return { detailTools, detailRights, detailAdvanced };
}

export function createProjectTabCells(ctx: CellsContext) {
  const { projectToggle } = createRightCells(ctx);
  function detailProjects(c: BoardColumn, m: ScreenModel): HTMLElement {
    const allRepos = (c.host && c.host.repositories) || [];
    const active = allRepos.filter((d) => !(d.ignored && !d.checked));
    const ignored = c.host ? ignoredRepos(c.host) : [];
    if (!active.length && !ignored.length) return h('p', { class: 'ml-empty', text: tp('machines.no_depot_declared') });
    const box = h('div', { class: 'ml-sub-list' });
    const renderRows = (q: string) => {
      const found = filterItems(active, q, (d) => [d.name, d.path, ...(d.tools || [])]);
      box.replaceChildren(...(found.length ? found.map((d) => {
        const msg = message();
        const toolsTxt = (d.tools || []).map(toolName).join(', ');
        return h('div', { class: `ml-sub-row${d.checked ? '' : ' off'}` },
          h('div', { class: 'ml-sub-main' },
            h('a', { class: 'ml-name-link', href: projectHref(c.name || '', d, m.claimed), text: d.name || d.key }),
            contextBadge(m.claimed.get(`${c.name}|${d.key}`)),
            h('span', { class: 'mono ml-pend-path', text: d.path, title: d.path }),
            toolsTxt ? h('span', { class: 'ml-muted', text: `· ${toolsTxt}` }) : null),
          h('div', { class: 'ml-sub-right' }, projectToggle(c, d, msg)),
          msg);
      }) : [h('p', { class: 'ml-empty', text: tp('machines.filter_none') })]));
    };
    const v = ctx.getView();
    const filterKey = `filter|projects|${c.id}`;
    let filter: HTMLInputElement | null = null;
    if (filterVisible({ n: active.length, query: v.projectQuery, focused: ctx.getFocusedKey() === `field|${filterKey}`, wasShown: v.projectFilterShown })) {
      v.projectFilterShown = true;
      const input = h('input', { type: 'search', class: 'mb-filter', value: v.projectQuery,
        placeholder: tp('machines.search_project'), 'aria-label': tp('machines.search_project'),
        autocomplete: 'off', spellcheck: 'false', dataset: { key: filterKey, pollFree: '' } });
      input.classList.add('ml-search', 'ml-sub-search');
      input.addEventListener('input', () => { v.projectQuery = input.value; ctx.saveView(); renderRows(input.value); });
      filter = input;
    }
    renderRows(v.projectQuery);
    return h('div', { class: 'ml-projects-wrap' },
      filter,
      box,
      ignored.length && c.host ? sectionIgnores(c.host, ignored, ctx.reload, m.claimed) : null);
  }

  return { detailProjects };
}

export function createDrawerCells(ctx: CellsContext) {
  const { detailTools, detailRights, detailAdvanced } = createTabCells(ctx);
  const { detailProjects } = createProjectTabCells(ctx);
  function machineDetailDrawer(c: BoardColumn, m: ScreenModel, counts: { tools: number, totalTools: number, projects: number, totalProjects: number, sessions: number }): HTMLElement {
    const activeTab = ctx.getView().openTab || 'tools';
    const tabs = [
      ['tools', tabLabel('tools', counts.totalTools, c)],
      ['projects', tabLabel('projects', counts.totalProjects, c)],
      ['rights', tp('machines.tab_rights_folders')],
      ['advanced', tp('machines.tab_advanced')],
    ];
    const drawers: Map<string, (c: BoardColumn, m: ScreenModel) => HTMLElement> = new Map([['tools', detailTools], ['projects', detailProjects], ['rights', detailRights]]);
    const detail = drawers.get(activeTab) || detailAdvanced;
    const content = unreadTab(activeTab, c) || detail(c, m);

    return h('div', { class: 'ml-detail', id: `ml-detail-${c.id}` },
      h('div', { class: 'ml-detail-bar' },
        h('div', { class: 'ml-tabs', role: 'tablist', 'aria-label': c.name },
          tabs.map(([id, label]) => h('button', {
            class: `ml-tab${activeTab === id ? ' on' : ''}`,
            type: 'button',
            role: 'tab',
            'aria-selected': String(activeTab === id),
            dataset: { key: `tab|${c.id}|${id}` },
            text: label,
            onclick: () => ctx.show({ openMachine: c.id, openTab: id }),
          }))),
        unreadAt('sessions', c.unread) ? unreadLine('sessions')
          : counts.sessions ? h('a', { class: 'ml-sessions-link', href: machineSessionsPath(c.name || ''),
            text: `${tn('machines.menu_sessions', counts.sessions)} ›` }) : null),
      h('div', { class: 'ml-detail-body' }, content));
  }


  function machineMenu(c: BoardColumn, m: ScreenModel): HTMLElement {
    const b = h('button', { class: 'ml-menu-btn', type: 'button', text: '···', 'aria-haspopup': 'menu', 'aria-expanded': 'false',
      'aria-label': tp('machines.menu_of', { machine: c.name }), dataset: { key: `menu|${c.id}` } });
    const items = () => {
      const out: Array<'-' | MenuItemSpec> = [];
      const n = c.host ? (c.host.sessions || []).length : 0;
      if (n) out.push({ label: tn('machines.menu_sessions', n), action: () => navigate(machineSessionsPath(c.name || '')) });
      out.push({ label: tp('machines.tools'), action: () => ctx.openMachineTab(c.id, 'tools') });
      out.push({ label: tp('machines.repos'), action: () => ctx.openMachineTab(c.id, 'projects') });
      if (c.host) out.push({ label: tp('machines.tab_rights_folders'), action: () => ctx.openMachineTab(c.id, 'rights') });
      out.push({ label: tp('machines.tab_advanced'), action: () => ctx.openMachineTab(c.id, 'advanced') });
      const host = c.host;
      if (host && c.health !== 'cut' && canReconnect(host)) {
        out.push({ label: tp('reconnect.button'), action: () => toggleReconnect(host, ctx.connectView) });
      }
      if (c.token && !c.token.is_operator && c.mine) {
        out.push('-');
        if (mergeCandidates(c.token, m.tokensList).length) {
          out.push({ label: tp('admin.merge_dots'), action: () => ctx.openMachineTab(c.id, 'advanced', '.mmerge-btn') });
        }
        out.push({ label: tp('admin.retire_dots'), action: () => ctx.openMachineTab(c.id, 'advanced', '.mwithdrawal-btn') });
        if (c.token.active_token) {
          out.push({ label: tp('machines.menu_cut'), danger: true, action: () => ctx.openMachineTab(c.id, 'advanced', '.mrevoke-btn') });
        }
      }
      return { title: c.name || undefined, items: out };
    };
    b.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); doOpenMenu(b, items); });
    return b;
  }

  return { machineDetailDrawer, machineMenu };
}
