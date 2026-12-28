
import { api, h, sessionState, toolName, when } from '../core/core.ts';
import { TOOLS, providerName } from '../core/tools.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { deprecatedMark } from './machines-pure.ts';
import { toolConnectionStatus } from './machines-tools-pure.ts';
import { projectPath, sheetlessPath } from '../projects/repositories-pure.ts';
import { UNREAD_LABELS, unreadAt } from './machines-view-pure.ts';
import { slicePendingGroups, summarizeBulkResult } from './machines-pending-pure.ts';
import { nonNativeProvider, projectSessions, toolSessions } from './machines-board-pure.ts';
import { toolPath } from './tool-sheet-pure.ts';
import { contextBadge, unreadLine } from './machines-inventory.ts';
import type { BoardColumn, BoardToolRow } from './machines-board-pure.ts';
import type { PendingDecisionItem, PendingViewState, PendingGroup } from './machines-pending-pure.ts';
import type { View } from './machine-connect.ts';
import type { MachineListViewState } from './machines-list-pure.ts';
import type { ProjectIn, ToolRow } from './machines-inventory.ts';
import type { ScreenModel } from './machines.ts';

export const CHOICES = '/api/v3/ui/machines/choices';

export const SAID: Record<string, string> = { on: 'machines.used', off: 'machines.ignored', none: 'machines.not_there' };

export const safeId = (s: unknown): string => String(s).replace(/[^A-Za-z0-9_-]/g, '_');

export const onMachine = (what: string, c: {name?: string | null}): string => tp('machines.on_machine', { quoi: what, machine: c.name });

export const changeable = (c: BoardColumn): boolean => !!(c.host && c.mine && c.host.connector);

export const working = (s: {state?: string | null} | null | undefined): boolean => sessionState(s) === 'occupee';

export const nativeProviderOf = (t: string): string | null => (TOOLS[t] || {}).provider || null;

export const message = (): HTMLElement => h('div', { class: 'inv-msg mb-msg', role: 'status' });

export function toolCost(c: BoardColumn, tool: string): string | null {
  const n = toolSessions(c.host, tool);
  return n ? tn('machines.unuse_tool', n) : null;
}

export function projectCost(c: BoardColumn, name: string): string | null {
  const { n, stopped } = projectSessions(c.host, name);
  if (!n) return null;
  if (!stopped) return tn('machines.unuse_goes_on', n);
  return stopped === n ? tn('machines.unuse_stops', n) : tn('machines.unuse_some', stopped, { total: n });
}

export function toggle(on: boolean, what: string, key: string, msg: HTMLElement, call: ((b: HTMLButtonElement, msg: HTMLElement) => unknown) | null, { title = null, partial = false }: { title?: string | null, partial?: boolean } = {}): HTMLButtonElement {
  const b = h('button', { class: `mb-switch${on ? ' on' : ''}${partial ? ' partial' : ''}`, type: 'button', role: 'switch',
    'aria-checked': String(on), 'aria-label': what, title, disabled: !call, dataset: { key } });
  if (call) b.addEventListener('click', () => call(b, msg));
  return b;
}

export function pairProvider(tool: string, accountId: string | number | null | undefined, accountsById: Map<string | number, {provider?: string | null}> | null | undefined): string | null {
  const provider = accountId != null && accountsById ? (accountsById.get(accountId) || {}).provider : null;
  const p = nonNativeProvider(tool, provider, nativeProviderOf);
  return p ? providerName(p) : null;
}

export const useTool = (c: BoardColumn, tool: string): ((on: boolean) => Promise<unknown>) => (on) => api('POST', CHOICES,
  { machine_id: c.id, kind: 'tool', key: tool, state: on ? 'confirmed' : 'excluded' });

export function projectHref(machine: string, d: {key?: string | null}, claimed: Map<string, ProjectIn>): string {
  const project = claimed.get(`${machine}|${d.key}`);
  return project ? projectPath(project.id) : sheetlessPath(machine, d.key);
}

export function toolTitle(tool: string, deprecated: boolean): HTMLElement {
  return h('a', { class: 'ml-tool-link', href: toolPath(tool), dataset: { key: `sheet|${tool}` } },
    toolName(tool), deprecated ? h('small', { text: ` (${deprecatedMark()})` }) : null);
}

export function pendingItemLabel(x: PendingDecisionItem & {detail?: string | null, tools?: string[] | null}, claimed: Map<string, ProjectIn>): unknown[] {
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

export const noCell = (c: {unread?: string[]}) => (unreadAt('tools', c.unread) ? unreadLine('tools') : h('span', { class: 'ml-cell-none', text: '—' }));

export const unreadTab = (tab: string, c: {unread?: string[]}) => ((tab === 'tools' || tab === 'projects') && unreadAt(tab, c.unread) ? unreadLine(tab, 'ml-empty') : null);

export const tabLabel = (place: 'tools'|'projects', count: number, c: {unread?: string[]}) => `${tp(UNREAD_LABELS[place])}${unreadAt(place, c.unread) ? '' : ` (${count})`}`;

export function machineState(c: BoardColumn): HTMLElement {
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

export function toolConnectionNodes(o: {credentialMissing?: boolean, etat?: string}) {
  const conn = toolConnectionStatus(o);
  if (!conn) return [];
  return [
    h('span', { class: 'ml-chip-state', title: tp(conn.hintKey), text: tp(conn.labelKey) }),
    h('span', { class: 'ml-muted', text: `· ${tp(conn.hintKey)}` }),
  ];
}

export const safeSubRow = (main: HTMLElement, right: HTMLElement, msg: HTMLElement, extra: HTMLElement | null = null): HTMLElement => h('div', { class: 'ml-sub-row' }, main, right, msg, extra);

export type { BoardColumn, BoardToolRow, PendingDecisionItem, PendingViewState, PendingGroup, View, MachineListViewState, ProjectIn, ToolRow, ScreenModel };
export type PendingGroupView = PendingGroup & {
  visibleItems: PendingDecisionItem[],
  hiddenItemsCount: number,
  canFold: boolean,
  expanded: boolean
};
export type BulkErrorInfo = ReturnType<typeof summarizeBulkResult> & { machine: string };
export type CellsContext = {
  getAsking: () => string | null,
  setAsking: (k: string | null) => void,
  setFocusTarget: (k: string | null) => void,
  getPendingDrawn: () => PendingDecisionItem[],
  getPendingGroups: () => PendingGroup[],
  getPendingState: () => PendingViewState,
  setPendingState: (next: PendingViewState) => void,
  getBulkError: (k: string) => BulkErrorInfo | null,
  setBulkError: (k: string, info: BulkErrorInfo) => void,
  clearBulkError: (k: string) => void,
  getView: () => MachineListViewState,
  getFocusedKey: () => string | null,
  saveView: () => void,
  show: (change: Partial<MachineListViewState>) => void,
  examined: Set<string>,
  redraw: () => void,
  focusOn: (key: string) => void,
  openMachineTab: (machineId: string | number, tab?: string, then?: string | null) => void,
  reload: () => Promise<void>,
  connectView: View
};
