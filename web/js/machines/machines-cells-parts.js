/*
 * Odea v2 — machines-cells-parts.js:
 * Shared helpers and types of the machine controls.
 *
 * Native ES module, no build tool; imported by machines-cells.js.
 */

import { api, h, sessionState, toolName, when } from '../core/core.js';
import { TOOLS, providerName } from '../core/tools.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { deprecatedMark } from './machines-pure.js';
import { toolConnectionStatus } from './machines-tools-pure.js';
import { projectPath, sheetlessPath } from '../projects/repositories-pure.js';
import { UNREAD_LABELS, unreadAt } from './machines-view-pure.js';
import { slicePendingGroups, summarizeBulkResult } from './machines-pending-pure.js';
import { nonNativeProvider, projectSessions, toolSessions } from './machines-board-pure.js';
import { toolPath } from './tool-sheet-pure.js';
import { contextBadge, unreadLine } from './machines-inventory.js';

export const CHOICES = '/api/v3/ui/machines/choices';

/** @type {Record<string, string>} */
export const SAID = { on: 'machines.used', off: 'machines.ignored', none: 'machines.not_there' };

/** @param {unknown} s @returns {string} */
export const safeId = (s) => String(s).replace(/[^A-Za-z0-9_-]/g, '_');

/** @param {string} what @param {{name?: string | null}} c @returns {string} */
export const onMachine = (what, c) => tp('machines.on_machine', { quoi: what, machine: c.name });

/** @param {BoardColumn} c @returns {boolean} */
export const changeable = (c) => !!(c.host && c.mine && c.host.connector);

/** @param {{ state?: string | null } | null | undefined} s @returns {boolean} */
export const working = (s) => sessionState(s) === 'occupee';

/** @param {string} t @returns {string | null} */
export const nativeProviderOf = (t) => (TOOLS[t] || {}).provider || null;

/**
 * Status container for a row.
 * @returns {HTMLElement}
 */
export const message = () => h('div', { class: 'inv-msg mb-msg', role: 'status' });

/** @param {BoardColumn} c @param {string} tool @returns {string | null} */
export function toolCost(c, tool) {
  const n = toolSessions(c.host, tool);
  return n ? tn('machines.unuse_tool', n) : null;
}

/** @param {BoardColumn} c @param {string} name @returns {string | null} */
export function projectCost(c, name) {
  const { n, stopped } = projectSessions(c.host, name);
  if (!n) return null;
  if (!stopped) return tn('machines.unuse_goes_on', n);
  return stopped === n ? tn('machines.unuse_stops', n) : tn('machines.unuse_some', stopped, { total: n });
}

/**
 * A switch button: on or off, partial, bound to a call (`null` when it cannot change).
 * @param {boolean} on
 * @param {string} what
 * @param {string} key
 * @param {HTMLElement} msg
 * @param {((b: HTMLButtonElement, msg: HTMLElement) => unknown) | null} call
 * @param {{ title?: string | null, partial?: boolean }} [opts]
 * @returns {HTMLButtonElement}
 */
export function toggle(on, what, key, msg, call, { title = null, partial = false } = {}) {
  const b = h('button', { class: `mb-switch${on ? ' on' : ''}${partial ? ' partial' : ''}`, type: 'button', role: 'switch',
    'aria-checked': String(on), 'aria-label': what, title, disabled: !call, dataset: { key } });
  if (call) b.addEventListener('click', () => call(b, msg));
  return b;
}

/**
 * Non-native provider label when the linked account differs from the tool's native provider.
 * @param {string} tool
 * @param {string | number | null | undefined} accountId
 * @param {Map<string | number, { provider?: string | null }> | null | undefined} accountsById
 * @returns {string | null}
 */
export function pairProvider(tool, accountId, accountsById) {
  const provider = accountId != null && accountsById ? (accountsById.get(accountId) || {}).provider : null;
  const p = nonNativeProvider(tool, provider, nativeProviderOf);
  return p ? providerName(p) : null;
}

/**
 * The call that sets a tool on a machine.
 * @param {BoardColumn} c
 * @param {string} tool
 * @returns {(on: boolean) => Promise<unknown>}
 */
export const useTool = (c, tool) => (on) => api('POST', CHOICES,
  { machine_id: c.id, kind: 'tool', key: tool, state: on ? 'confirmed' : 'excluded' });

/**
 * Where a project of a machine is on the Projects screen: its sheet, or its entry without.
 * @param {string} machine
 * @param {{ key?: string | null }} d
 * @param {Map<string, ProjectIn>} claimed
 * @returns {string}
 */
export function projectHref(machine, d, claimed) {
  const project = claimed.get(`${machine}|${d.key}`);
  return project ? projectPath(project.id) : sheetlessPath(machine, d.key);
}

/**
 * Plain-text link to a tool's capabilities sheet (no decorative icon).
 * @param {string} tool
 * @param {boolean} deprecated
 * @returns {HTMLElement}
 */
export function toolTitle(tool, deprecated) {
  return h('a', { class: 'ml-tool-link', href: toolPath(tool), dataset: { key: `sheet|${tool}` } },
    toolName(tool), deprecated ? h('small', { text: ` (${deprecatedMark()})` }) : null);
}

/**
 * Label of a pending decision item.
 * @param {PendingDecisionItem & { detail?: string | null, tools?: string[] | null }} x
 * @param {Map<string, ProjectIn>} claimed
 * @returns {unknown[]}
 */
export function pendingItemLabel(x, claimed) {
  const kindTag = h('span', { class: 'ml-kind-tag', text: tp(`machines.kind_short_${x.kind}`) });
  if (x.kind === 'tool') {
    return [kindTag, toolTitle(String(x.key), false), x.detail ? h('span', { class: 'mono ml-muted', text: x.detail }) : null];
  }
  if (x.kind === 'repository') {
    const toolsTxt = (x.tools || []).map(toolName).join(', ');
    return [
      kindTag,
      h('a', { class: 'ml-name-link', href: projectHref(String(x.machine), { key: x.key }, claimed), text: x.label }),
      contextBadge(claimed.get(`${x.machine}|${x.key}`)),
      x.detail ? h('span', { class: 'mono ml-pend-path', text: x.detail, title: x.detail }) : null,
      toolsTxt ? h('span', { class: 'ml-muted', text: `· ${toolsTxt}` }) : null,
    ];
  }
  return [kindTag, h('span', { class: x.kind === 'root' ? 'mono ml-name-link' : 'ml-name-link', text: x.label })];
}

/**
 * A tool a machine has no cell for: not there, or not known.
 * @param {{ unread?: string[] }} c */
export const noCell = (c) => (unreadAt('tools', c.unread) ? unreadLine('tools') : h('span', { class: 'ml-cell-none', text: '—' }));

/**
 * The tools or projects tab of a machine when its content could not be read, else null.
 * @param {string} tab @param {{ unread?: string[] }} c */
export const unreadTab = (tab, c) => ((tab === 'tools' || tab === 'projects') && unreadAt(tab, c.unread) ? unreadLine(tab, 'ml-empty') : null);

/**
 * A tab label with its count, without it when the content could not be read.
 * @param {'tools'|'projects'} place @param {number} count @param {{ unread?: string[] }} c */
export const tabLabel = (place, count, c) => `${tp(UNREAD_LABELS[place])}${unreadAt(place, c.unread) ? '' : ` (${count})`}`;

/**
 * The state of a machine in a few words.
 * @param {BoardColumn} c
 * @returns {HTMLElement}
 */
export function machineState(c) {
  if (c.health === 'unread') return unreadLine('state', 'ml-state');
  if (c.health === 'cut') return h('span', { class: 'ml-state cut', title: tp('machines.access_cut_tip'), text: tp('machines.access_cut') });
  if (c.health === 'live') {
    const sessions = (c.host && c.host.sessions) || [];
    const n = sessions.filter(working).length;
    return h('span', { class: 'ml-state live', text: n ? tn('machines.working', n) : tp('machines.resting') });
  }
  if (c.health === 'away') {
    const seen = c.host && c.host.connector ? c.host.connector.seen_at : null;
    return h('span', { class: 'ml-state away', text: seen ? tp('machines.off_since', { quand: when(seen) }) : tp('machines.off') });
  }
  if (c.health === 'no_service') return h('span', { class: 'ml-state away', title: tp('machines.no_service_tip'), text: tp('machines.no_service_short') });
  return h('span', { class: 'ml-state away', title: tp('machines.nothing_declared'), text: tp('machines.nothing_yet') });
}

/** @param {{credentialMissing?: boolean, etat?: string}} o */
export function toolConnectionNodes(o) {
  const conn = toolConnectionStatus(o);
  if (!conn) return [];
  return [
    h('span', { class: 'ml-chip-state', title: tp(conn.hintKey), text: tp(conn.labelKey) }),
    h('span', { class: 'ml-muted', text: `· ${tp(conn.hintKey)}` }),
  ];
}

/**
 * @param {HTMLElement} main
 * @param {HTMLElement} right
 * @param {HTMLElement} msg
 * @param {HTMLElement | null} [extra]
 * @returns {HTMLElement}
 */
export const safeSubRow = (main, right, msg, extra = null) => h('div', { class: 'ml-sub-row' }, main, right, msg, extra);

/** @typedef {import('./machines-board-pure.js').BoardColumn} BoardColumn */

/** @typedef {import('./machines-board-pure.js').BoardToolRow} BoardToolRow */

/** @typedef {import('./machines-pending-pure.js').PendingDecisionItem} PendingDecisionItem */

/** @typedef {import('./machines-pending-pure.js').PendingViewState} PendingViewState */

/** @typedef {import('./machines-pending-pure.js').PendingGroup} PendingGroup */

/** @typedef {import('./machine-connect.js').View} View */

/** @typedef {import('./machines-list-pure.js').MachineListViewState} MachineListViewState */

/** @typedef {import('./machines-inventory.js').ProjectIn} ProjectIn */

/** @typedef {import('./machines-inventory.js').ToolRow} ToolRow */

/** @typedef {import('./machines.js').ScreenModel} ScreenModel */

/**
 * A pending group as the box draws it: the slice of `slicePendingGroups`.
 * @typedef {import('./machines-pending-pure.js').PendingGroup & {
 *   visibleItems: PendingDecisionItem[],
 *   hiddenItemsCount: number,
 *   canFold: boolean,
 *   expanded: boolean
 * }} PendingGroupView
 */

/**
 * The failed part of a bulk approval, kept under its group key until the next redraw.
 * @typedef {ReturnType<typeof summarizeBulkResult> & { machine: string }} BulkErrorInfo
 */

/**
 * What the controls need from the Machines controller (`cells` in machines.js).
 * @typedef {object} CellsContext
 * @property {() => string | null} getAsking
 * @property {(k: string | null) => void} setAsking
 * @property {(k: string | null) => void} setFocusTarget
 * @property {() => PendingDecisionItem[]} getPendingDrawn
 * @property {() => PendingGroup[]} getPendingGroups
 * @property {() => PendingViewState} getPendingState
 * @property {(next: PendingViewState) => void} setPendingState
 * @property {(k: string) => BulkErrorInfo | null} getBulkError
 * @property {(k: string, info: BulkErrorInfo) => void} setBulkError
 * @property {(k: string) => void} clearBulkError
 * @property {() => MachineListViewState} getView
 * @property {() => string | null} getFocusedKey
 * @property {() => void} saveView
 * @property {(change: Partial<MachineListViewState>) => void} show
 * @property {Set<string>} examined
 * @property {() => void} redraw
 * @property {(key: string) => void} focusOn
 * @property {(machineId: string | number, tab?: string, then?: string | null) => void} openMachineTab
 * @property {() => Promise<void>} reload
 * @property {View} connectView
 */
