/*
 * Odea v2 — machines-cells-drawer.js:
 * The inline detail drawer of a machine: its tabs and its menu.
 *
 * Native ES module, no build tool; imported by machines-cells.js.
 */

import { h, navigate, tag, toolName } from '../core/core.js';
import { toolVersionNote } from './machines-tool-version-pure.js';
import { machineAdmin } from '../admin/admin.js';
import { toggleReconnect } from './machine-connect.js';
import { canReconnect } from './machine-connect-pure.js';
import { launchConsentBlock } from './launch-consent.js';
import { awaitsConsent } from './launch-consent-pure.js';
import { connectableTools } from '../core/tools.js';
import { doOpenMenu } from '../sessions/session-actions.js';
import { machineLentSummaryLine } from '../core/layouts.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { mergeCandidates } from './machines-pure.js';
import { machineSessionsPath } from '../sessions/sessions-pure.js';
import { filterItems, filterVisible, unreadAt } from './machines-view-pure.js';
import { ignoredRepos } from './machines-board-pure.js';
import { mcpAllowlist, mcpLine } from './machines-mcp.js';
import { accountsLines, action, connectorFacts, contextBadge, groupInv, lineSystem, scopeFacts, unreadLine, machineFlow, machineTools, rootBlocks, sectionIgnores, tagConnector } from './machines-inventory.js';
import { message, pairProvider, projectHref, safeSubRow, tabLabel, toolConnectionNodes, toolTitle, unreadTab } from './machines-cells-parts.js';
import { createRightCells, createToolCells } from './machines-cells-switches.js';
/** @typedef {import('./machines-cells-parts.js').BoardColumn} BoardColumn */
/** @typedef {import('./machines-cells-parts.js').BoardToolRow} BoardToolRow */
/** @typedef {import('./machines-cells-parts.js').CellsContext} CellsContext */
/** @typedef {import('./machines-cells-parts.js').ScreenModel} ScreenModel */

/**
 * What the Tools tab says about the installed version: "newer than tested" (faint) or "too
 * old, update it" (warning), with the tested range in the tip. Nothing for a tested or
 * unknown version: the normal case stays quiet. It informs and never blocks a launch (#1723).
 * @param {import('./machines-inventory.js').ToolRow} o
 * @returns {HTMLElement | null}
 */
function versionNote(o) {
  const note = toolVersionNote({ status: o.compat, version: o.version, min: o.testedMin, max: o.testedMax });
  if (!note) return null;
  const tip = tp(note.tipKey, note.tipArgs);
  return note.kind === 'older'
    ? tag(tp(note.labelKey), 'warn', tip)
    : h('span', { class: 'faint', text: tp(note.labelKey), title: tip });
}

/**
 * The tabs of the inline detail drawer: tools, rights and advanced.
 * @param {CellsContext} ctx
 */
export function createTabCells(ctx) {
  const { toolCell } = createToolCells(ctx);
  const { launchCell } = createRightCells(ctx);
  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function detailTools(c, m) {
    const list = c.host ? machineTools(c.host).filter((o) => o.etat !== 'absent') : [];
    const allowlist = mcpAllowlist(c, ctx.reload);
    if (!list.length) return h('div', null, h('p', { class: 'ml-empty', text: tp('machines.no_tool', { tools: connectableTools().join(', ') }) }), allowlist);
    const byTool = new Map(m.tools.map((r) => [r.tool, r]));
    return h('div', null, h('div', { class: 'ml-sub-list' }, list.map((o) => {
      const fallbackState = o.etat === 'excluded' ? 'off' : o.etat === 'detected' ? 'new' : 'on';
      /** @type {BoardToolRow} */
      const row = byTool.get(o.outil) || {
        tool: o.outil, deprecated: !!o.deprecie,
        cells: new Map([[c.id, { state: fallbackState, version: o.version, fixed: !o.etat, account: o.account }]]),
      };
      const msg = message();
      const prov = pairProvider(o.outil, o.account, m.accountsById);
      const stateKey = o.etat === 'excluded' ? 'machines.ignored' : o.etat === 'detected' ? 'machines.inv_to_confirm' : 'machines.used';
      const line = safeSubRow(h('div', { class: 'ml-sub-main' },
        toolTitle(o.outil, !!o.deprecie), o.version ? h('span', { class: 'mono ml-muted', text: o.version }) : null,
        versionNote(o), prov ? h('span', { class: 'ml-muted', text: `· ${prov}` }) : null, ...toolConnectionNodes(o),
        h('span', { class: `ml-chip-state ${o.etat || 'confirmed'}`, text: tp(stateKey) })), h('div', { class: 'ml-sub-right' }, toolCell(c, row, msg)), msg, mcpLine(o.mcp));
      if (awaitsConsent(o)) {
        line.appendChild(launchConsentBlock({ machineId: c.id, machine: c.name || '', toolId: o.outil,
          tool: toolName(o.outil), kind: o.consent?.kind || '', request: o.consentRequest, mine: c.mine }, ctx.reload));
      }
      return line;
    })), allowlist);
  }


  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function detailRights(c, m) {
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


  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function detailAdvanced(c, m) {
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

/**
 * The projects tab of the inline detail drawer.
 * @param {CellsContext} ctx
 */
export function createProjectTabCells(ctx) {
  const { projectToggle } = createRightCells(ctx);
  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function detailProjects(c, m) {
    const allRepos = (c.host && c.host.repositories) || [];
    const active = allRepos.filter((d) => !(d.ignored && !d.checked));
    const ignored = c.host ? ignoredRepos(c.host) : [];
    if (!active.length && !ignored.length) return h('p', { class: 'ml-empty', text: tp('machines.no_depot_declared') });
    const box = h('div', { class: 'ml-sub-list' });
    /** @param {string} q */
    const renderRows = (q) => {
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
    /** @type {HTMLInputElement | null} */
    let filter = null;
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

/**
 * The inline detail drawer of a machine and its menu.
 * @param {CellsContext} ctx
 */
export function createDrawerCells(ctx) {
  const { detailTools, detailRights, detailAdvanced } = createTabCells(ctx);
  const { detailProjects } = createProjectTabCells(ctx);
  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @param {{ tools: number, totalTools: number, projects: number, totalProjects: number, sessions: number }} counts
   * @returns {HTMLElement}
   */
  function machineDetailDrawer(c, m, counts) {
    const activeTab = ctx.getView().openTab || 'tools';
    const tabs = [
      ['tools', tabLabel('tools', counts.totalTools, c)],
      ['projects', tabLabel('projects', counts.totalProjects, c)],
      ['rights', tp('machines.tab_rights_folders')],
      ['advanced', tp('machines.tab_advanced')],
    ];
    /** @type {Map<string, (c: BoardColumn, m: ScreenModel) => HTMLElement>} */
    const drawers = new Map([['tools', detailTools], ['projects', detailProjects], ['rights', detailRights]]);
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


  /**
   * @param {BoardColumn} c
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function machineMenu(c, m) {
    const b = h('button', { class: 'ml-menu-btn', type: 'button', text: '···', 'aria-haspopup': 'menu', 'aria-expanded': 'false',
      'aria-label': tp('machines.menu_of', { machine: c.name }), dataset: { key: `menu|${c.id}` } });
    const items = () => {
      /** @type {Array<'-' | import('../core/menu-pure.js').MenuItemSpec>} */
      const out = [];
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
      // The menu shows a title only when it is truthy: an absent name reads as no title.
      return { title: c.name || undefined, items: out };
    };
    b.addEventListener('click', (/** @type {MouseEvent} */ ev) => { ev.stopPropagation(); doOpenMenu(b, items); });
    return b;
  }

  return { machineDetailDrawer, machineMenu };
}
