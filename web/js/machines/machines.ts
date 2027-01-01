
import { $, api, clear, errorBox, h, toolName } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { setBadge } from '../shell/state.ts';
import { freshAnnouncement, readAdminMachines, readEnrollments,
  removedBlock } from '../admin/admin.ts';
import type { AdminEnrollment } from '../admin/admin.ts';
import { connectButton, connectPanel, reconnectButton, reconnectPanel } from './machine-connect.ts';
import type { View } from './machine-connect.ts';
import { awaitsConsent } from './launch-consent-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { contextMode, unfilteredPath } from '../core/context-filter-pure.ts';
import { currentContextFilter } from '../core/context-filter.ts';
import { readDispositions } from '../core/layouts.ts';
import type { Availability } from '../core/layout-pure.ts';
import { machinesSheet } from './machines-pure.ts';
import { placeRepositories } from '../projects/repositories-machines-pure.ts';
import { missedTick } from '../core/core-pure.ts';
import type { ReadOptions } from '../core/core-pure.ts';
import { pendingActions, pendingUnread, restorable, sameSkip, sameSnapshot, snapshotOf,
  typingSkip, UNREAD_LABELS, unreadAt, unreadParts, unreadPlaces } from './machines-view-pure.ts';
import { anyLaunchRight, boardColumns, ignoredRepos, projectRows, toolRows,
  trustOf } from './machines-board-pure.ts';
import type { BoardColumn, BoardToolRow } from './machines-board-pure.ts';
import { captureView, restoreView, titleOf, typingIn } from './machines-redraw.ts';
import type { SavedState } from './machines-redraw.ts';
import { filterMachineColumns, launchScopeLine, machineCounters, MACHINES_PAGE_SIZE, mergeListViewState,
  paginateMachines, pendingCountByMachine, statusFilterCounts } from './machines-list-pure.ts';
import { commandsWaiting, firstDecisionTab, withCommandDecisions } from './machines-commands-pure.ts';
import { wantCommandFocus } from './machines-commands.ts';
import type { MachineListViewState } from './machines-list-pure.ts';
import { groupPendingByMachine, reconcilePendingView } from './machines-pending-pure.ts';
import type { PendingDecisionItem, PendingGroup, PendingViewState } from './machines-pending-pure.ts';
import { placeToolStrip, toolComparison, toolSheet } from './tool-sheet.ts';
import type { ToolsModel } from './tool-sheet.ts';
import { TOOLS_PATH, toolsTarget } from './tool-sheet-pure.ts';
import { action, groupInv, ignoredLines, machineTools, repoLine, sectionIgnores,
  setDefaultReload, tagConnector } from './machines-inventory.ts';
import type { ProjectIn } from './machines-inventory.ts';
import { createMachineCells, machineState, message } from './machines-cells.ts';
import type { BulkErrorInfo } from './machines-cells-parts.ts';
import { renderDelegationsSection } from './machines-delegations.ts';
import type { MachineRow } from './machine-connect-pure.ts';
import type { MachinesMachineRecordJSON, Reply, SessionCandidatesResponse, UiDecisionDelegationsListJSON } from '../../../tests/front/types/api.generated.js';

export { action, repoLine, sectionIgnores, tagConnector };

export type { MachineListViewState, ProjectIn, BulkErrorInfo, BoardColumn, BoardToolRow, ToolsModel, PendingDecisionItem, PendingGroup, PendingViewState, MachineRow, SavedState };

export type MachinesReply = Reply<'GET /api/v3/machines'>;
export type ProjectsReply = Reply<'GET /api/v3/ui/projects'>;
export type AdminMachinesRead = Awaited<ReturnType<typeof readAdminMachines>>;
export type EnrollmentsRead = Awaited<ReturnType<typeof readEnrollments>>;

export type LoadedScreen = {
  data: MachinesReply,
  availabilities: { items?: Availability[] } | null | undefined,
  directory: ProjectsReply | null,
  tokens: AdminMachinesRead | null,
  enrollments: EnrollmentsRead | null | undefined,
  delegations: UiDecisionDelegationsListJSON | null,
  candidates: SessionCandidatesResponse | null,
  announcement: string | null
};

export type ScreenModel = Omit<ToolsModel, 'machines'> & {
  machines: MachineRow[] | null,
  availabilities: { items?: Availability[] } | null | undefined,
  enrollments: EnrollmentsRead | null | undefined,
  claimed: Map<string, ProjectIn>,
  tokensList: Array<MachinesMachineRecordJSON>,
  codes: Map<string, AdminEnrollment>,
  projects: unknown
};

const VIEW_KEY = 'odea.machines.list.view';
// matchMedia may be absent in embedded environments; fallback carries only matches, narrower than MediaQueryList.
const PHONE = (globalThis.matchMedia ? globalThis.matchMedia('(max-width: 760px)') : { matches: false }) as { matches: boolean, addEventListener?: MediaQueryList['addEventListener'] };

let view: MachineListViewState = readView();
let focusedKey: string | null = null;
let pendingDrawn: PendingDecisionItem[] = [];
let pendingGroups: PendingGroup[] = [];
let pendingState: PendingViewState = reconcilePendingView(null, []);
let asking: string | null = null;
let focusTarget: string | null = null;
const examined: Set<string> = new Set();
const bulkErrors: Map<string, BulkErrorInfo> = new Map();

function readView(): MachineListViewState {
  try { return mergeListViewState(JSON.parse(sessionStorage.getItem(VIEW_KEY) || 'null'), null); } catch (e) { return mergeListViewState(null, null); }
}
function saveView(): void {
  try { sessionStorage.setItem(VIEW_KEY, JSON.stringify(view)); } catch (e) { /* private mode: kept in memory */ }
}

let target: { tool?: string, compare?: boolean } | null = null;
let lit: string | null = null;
let boardScroll = 0;

export function askMachines(segments: string[], shown: boolean): void {
  // toolsTarget returns a wider value than the two fields read here.
  const next = (toolsTarget(segments) as { tool?: string, compare?: boolean } | null);
  const from = target;
  if (JSON.stringify(next) === JSON.stringify(from)) return;
  const page = $('main');
  if (!from && shown) boardScroll = page.scrollTop;
  if (!next) lit = null;
  else if (next.compare) lit = (shown && from && from.tool) || null;
  target = next;
  asking = null;
  if (!lastLoaded || !$('#view-postes .machines-page')) return;
  redraw();
  if (!shown) return;
  page.scrollTop = next ? 0 : boardScroll;
  if (next) $('#view-postes h1').focus({ preventScroll: true });
  else if (from && from.tool) focusOn(`sheet|${from.tool}`);
}

function redraw(): void {
  if (lastLoaded) renderMachineScreen($('#view-postes'), lastLoaded, true);
}

function focusOn(key: string): void {
  const el = $(`#view-postes [data-key="${CSS.escape(key)}"]`);
  if (el) el.focus({ preventScroll: true });
}

function show(change: Partial<MachineListViewState>): void {
  Object.assign(view, change);
  saveView();
  redraw();
}

const CONNECT_VIEW = {
  redraw,
  reload: () => loadMachineScreen(),
  machines: () => (lastLoaded && lastLoaded.data.machines) || [],
};

if (PHONE.addEventListener) {
  PHONE.addEventListener('change', () => {
    const el = $('#view-postes');
    if (el && el.classList.contains('on')) redraw();
  });
}

function openMachineTab(machineId: string | number, tab: string = 'tools', then: string | null = null) {
  show({ openMachine: machineId, openTab: tab });
  const box = document.getElementById(`ml-detail-${machineId}`);
  if (!box) return;
  const b = then ? (box.querySelector(then) as HTMLElement | null) : null;
  if (b) {
    const fold = b.closest('details');
    if (fold) fold.open = true;
    b.click();
  }
  (b || box).scrollIntoView({ block: 'nearest' });
}

const cells = createMachineCells({
  getAsking: () => asking,
  setAsking: (k: string | null) => { asking = k; },
  setFocusTarget: (k: string | null) => { focusTarget = k; },
  getPendingDrawn: () => pendingDrawn,
  getPendingGroups: () => pendingGroups,
  getPendingState: () => pendingState,
  setPendingState: (next: PendingViewState | null) => { pendingState = reconcilePendingView(next, pendingGroups); },
  getBulkError: (k: string) => bulkErrors.get(k) || null,
  setBulkError: (k: string, info: BulkErrorInfo) => { bulkErrors.set(k, info); },
  clearBulkError: (k: string) => { bulkErrors.delete(k); },
  getView: () => view,
  getFocusedKey: () => focusedKey,
  saveView,
  show,
  examined,
  redraw,
  focusOn,
  openMachineTab,
  reload: loadMachineScreen,
  connectView: CONNECT_VIEW,
});

setDefaultReload(loadMachineScreen);

function placeFocusAfterAction(el: HTMLElement) {
  if (!focusTarget) return;
  const focusKey = focusTarget;
  focusTarget = null;
  const keyed: NodeListOf<HTMLElement> = el.querySelectorAll('[data-key]');
  const at = [...keyed].find((x) => x.dataset.key === focusKey);
  const inner = at && !at.matches('button') ? at.querySelector('button:not([aria-disabled="true"])') : null;
  const b = at && at.matches('button') ? at : inner;
  const fallback = b instanceof HTMLElement ? b : titleOf(el);
  if (fallback) fallback.focus({ preventScroll: true });
}

function pageHeader(columns: BoardColumn[], m: ScreenModel) {
  const total = columns.length;
  const live = columns.filter((c) => c.health === 'live').length;
  const pendingN = (m.machines || []).reduce((sum, one) => sum + (one.pending_project_commands || 0), pendingDrawn.length);
  const noneActive = columns.some((c) => c.health === 'unread') ? null : tp('machines.summary_none_active');
  const noPending = columns.some((c) => pendingUnread(c.unread)) ? null : tp('machines.summary_nothing_pending');
  const summaryParts = [
    tn('machines.summary_machines', total),
    live ? tn('machines.summary_active', live) : noneActive,
    pendingN ? tn('machines.to_decide', pendingN) : noPending,
  ].filter(Boolean);
  const hasRights = columns.length >= 2 && (anyLaunchRight(columns, m.machines) || columns.some((c) => trustOf(c.host) || unreadAt('folders', c.unread)));
  return h('header', { class: 'ml-header' },
    h('div', { class: 'ml-header-left' },
      h('div', { class: 'machines-title ml-title-wrap' },
        h('h1', { tabindex: '-1', text: tp('nav.postes') })),
      total ? h('p', { class: 'ml-summary', text: summaryParts.join(' · ') }) : null),
    h('div', { class: 'ml-header-actions' },
      m.tools.length ? h('a', { class: 'btn small ml-tools-btn', href: TOOLS_PATH, dataset: { key: 'tools-compare' },
        text: tp('machines.tools_and_capabilities') }) : null,
      hasRights ? h('button', { class: `btn small ml-rights-btn${view.showRights ? ' on' : ''}`, type: 'button',
        'aria-expanded': String(view.showRights), dataset: { key: 'toggle-rights' },
        text: tp(view.showRights ? 'machines.rights_hide' : 'machines.rights_show'),
        onclick: () => show({ showRights: !view.showRights }) }) : null,
      connectButton(CONNECT_VIEW)));
}

function openPanels(columns: BoardColumn[], m: ScreenModel) {
  const out = [
    connectPanel(CONNECT_VIEW, (p) => machineTools(p).filter((o) => !new Set(['excluded', 'absent', 'removed']).has(o.etat || '')).length),
    ...columns.map((c) => (c.host ? reconnectPanel(c.host, CONNECT_VIEW) : null)),
  ].filter(Boolean);
  return out.length ? h('div', { class: 'ml-panels' }, out) : null;
}

function rightsTable(columns: BoardColumn[], m: ScreenModel) {
  if (!view.showRights || !columns.length) return null;
  const hasLaunch = anyLaunchRight(columns, m.machines);
  const hasTrust = columns.some((c) => trustOf(c.host) || unreadAt('folders', c.unread));
  if (!hasLaunch && !hasTrust) return null;
  return h('section', { class: 'ml-rights-box', 'aria-label': tp('machines.rights') },
    h('div', { class: 'ml-box-head' },
      h('h2', { text: tp('machines.rights_comparative') }),
      h('button', { class: 'btn small', type: 'button', text: tp('common.close'), onclick: () => show({ showRights: false }) })),
    h('div', { class: 'ml-table-scroll' },
      h('table', { class: 'ml-rights-table' },
        h('thead', null, h('tr', null,
          h('th', { text: tp('machines.col_machine') }),
          hasLaunch ? h('th', { text: tp('machines.right_launch') }) : null,
          hasTrust ? h('th', { text: tp('machines.right_trust') }) : null)),
        h('tbody', null, columns.map((c) => {
          const msgL = message();
          const msgT = message();
          return h('tr', null,
            h('td', { class: 'ml-rt-name' },
              h('span', { class: `ml-dot ${c.health}`, 'aria-hidden': 'true' }),
              h('span', { text: c.name })),
            hasLaunch ? h('td', null, cells.launchCell(c, msgL, m.machines) || h('span', { class: 'ml-muted', text: '—' }), msgL) : null,
            hasTrust ? h('td', null, h('div', { class: 'ml-rt-trust' }, cells.trustCell(c, msgT) || h('span', { class: 'ml-muted', text: '—' })), msgT) : null);
        })))));
}

function unreadNotice(columns: { unread: string[] }[]) {
  const places = unreadPlaces(unreadParts(...columns.map((c) => c.unread)));
  return places.length ? h('div', { class: 'error-line', role: 'status',
    text: tp('machines.unread_notice', { parts: places.map((p) => tp(UNREAD_LABELS[p])).join(', ') }) }) : null;
}

function openFirstDecision(c: BoardColumn, machines: MachineRow[] | null): void {
  const waiting = commandsWaiting(machines, c.id);
  if (waiting) wantCommandFocus(c.id);
  const kinds = pendingDrawn.filter((item) => String(item.machineId) === String(c.id)).map((item) => item.kind);
  openMachineTab(c.id, firstDecisionTab(waiting, kinds));
}

function decideButton(c: BoardColumn, count: number, machines: MachineRow[] | null): HTMLElement {
  const label = tn('machines.to_decide', count);
  return h('button', { class: 'ml-gold-pill ml-decide-btn', type: 'button', text: label,
    'aria-label': `${label} · ${c.name}`, dataset: { key: `decide|${c.id}` }, onclick: () => openFirstDecision(c, machines) });
}

function machineRow(c: BoardColumn, m: ScreenModel, pendingCount: number) {
  const isOpen = String(view.openMachine) === String(c.id);
  const counts = machineCounters(c, machineTools);
  const consents = c.host ? machineTools(c.host).filter(awaitsConsent).length : 0;
  const counted = (place: 'tools'|'projects'|'sessions', text: string | null) => (unreadAt(place, c.unread) ? tp('machines.unread_in', { part: tp(UNREAD_LABELS[place]) }) : text);
  const texts = (items: Array<string | null>) => items.filter((text): text is string => !!text).map((text) => h('span', { text }));
  const launch = launchScopeLine(c.host && c.host.launch_state ? { state: c.host.launch_state, launchable: c.host.launchable_projects ?? 0, projects: c.host.counted_projects ?? 0 } : null);
  const launchText = launch ? tp(launch.key, { n: launch.n, m: launch.m }) : null;
  const launchNode = unreadAt('projects', c.unread)
    ? h('span', { text: tp('machines.unread_in', { part: tp(UNREAD_LABELS.projects) }) })
    : launchText
      ? h('button', { class: 'ml-launch-btn', type: 'button', text: launchText, 'aria-label': `${launchText} · ${c.name}`,
          dataset: { key: `launch|${c.id}` }, onclick: (ev: Event) => { ev.stopPropagation(); openMachineTab(c.id, 'rights'); } })
      : null;
  const parts = [
    ...texts([counted('tools', tn('machines.count_tools', counts.tools)), consents ? tn('consent.n_waiting', consents) : null]),
    launchNode,
    ...texts([counted('sessions', counts.sessions ? tn('machines.count_sessions', counts.sessions) : null)]),
  ].filter(Boolean);
  const counters = h('div', { class: 'ml-counters', onclick: () => show({ openMachine: isOpen ? null : c.id }) },
    ...parts.flatMap((part, i) => (i ? [h('span', { text: ' · ' }), part] : [part])));

  return h('div', { class: `ml-item ${c.health}${isOpen ? ' open' : ''}`, dataset: { machine: c.name } },
    h('div', { class: 'ml-row' },
      h('button', { class: 'ml-row-trigger', type: 'button', 'aria-expanded': String(isOpen),
        'aria-controls': `ml-detail-${c.id}`, dataset: { key: `row|${c.id}` },
        onclick: () => show({ openMachine: isOpen ? null : c.id }) },
        h('span', { class: 'ml-chev', 'aria-hidden': 'true', text: isOpen ? '▾' : '▸' }),
        h('span', { class: `ml-dot ${c.health}`, 'aria-hidden': 'true' }),
        h('span', { class: 'ml-name-col' },
          h('span', { class: 'ml-machine-name', text: c.name }),
          c.owner ? h('span', { class: 'ml-owner', text: tp('machines.owned_by', { owner: c.owner }) }) : null),
        machineState(c)),
      counters,
      h('div', { class: 'ml-row-actions' },
        pendingCount ? decideButton(c, pendingCount, m.machines) : null,
        c.health === 'cut' && c.host ? reconnectButton(c.host, CONNECT_VIEW) : null,
        cells.machineMenu(c, m))),
    isOpen ? cells.machineDetailDrawer(c, m, counts) : null);
}

function machinesList(columns: BoardColumn[], m: ScreenModel) {
  const pendingCounts = withCommandDecisions(pendingCountByMachine(pendingDrawn), m.machines);
  const bucket = statusFilterCounts(columns, pendingCounts);
  const listBox = h('div', { class: 'ml-list' });

  const drawRows = () => {
    const filtered = filterMachineColumns(columns, {
      query: view.machineQuery,
      status: view.status,
      pendingCounts,
      toolsOf: machineTools,
    });
    const page = paginateMachines(filtered, view.limit);
    const nodes = page.visible.length
      ? page.visible.map((c) => machineRow(c, m, pendingCounts.get(c.id) || 0))
      : [h('p', { class: 'ml-empty', text: tp('machines.filter_none') })];
    if (page.remaining > 0) {
      nodes.push(h('div', { class: 'ml-pager' },
        h('span', { class: 'ml-muted', text: tp('machines.showing_of', { shown: page.visible.length, total: page.total }) }),
        h('button', { class: 'btn small', type: 'button',
          text: tp('machines.show_more_n', { n: Math.min(MACHINES_PAGE_SIZE, page.remaining) }),
          dataset: { key: 'machines-more' },
          onclick: () => { view.limit += MACHINES_PAGE_SIZE; saveView(); drawRows(); } })));
    }
    listBox.replaceChildren(...nodes);
  };

  let toolbar = null;
  if (columns.length >= 2) {
    const search = h('input', { type: 'search', class: 'mb-filter', value: view.machineQuery,
      placeholder: tp('machines.search_machines'), 'aria-label': tp('machines.search_machines'),
      autocomplete: 'off', spellcheck: 'false', dataset: { key: 'filter|machines', pollFree: '' } });
    search.classList.add('ml-search');
    search.addEventListener('input', () => { view.machineQuery = search.value; saveView(); drawRows(); });

    const pill = (id: string, key: string, n: number) => h('button', {
      class: `ml-pill${view.status === id ? ' on' : ''}`,
      type: 'button',
      'aria-pressed': String(view.status === id),
      dataset: { key: `status|${id}` },
      text: tp(key, { n }),
      onclick: () => show({ status: id }),
    });
    const pills = [
      pill('all', 'machines.filter_all', bucket.total),
      bucket.live && bucket.live < bucket.total ? pill('live', 'machines.filter_live', bucket.live) : null,
      bucket.away ? pill('away', 'machines.filter_away', bucket.away) : null,
      bucket.pending ? pill('pending', 'machines.filter_pending', bucket.pending) : null,
    ].filter(Boolean);
    toolbar = h('div', { class: 'ml-toolbar' }, search,
      pills.length > 1 ? h('div', { class: 'ml-pills', role: 'group', 'aria-label': tp('machines.filter_status_label') }, pills) : null);
  }

  drawRows();
  return h('section', { class: 'ml-section', 'aria-label': tp('machines.list_aria') }, toolbar, listBox);
}

function ignoredSection(columns: BoardColumn[], claimed: Map<string, ProjectIn>) {
  const groups = columns.flatMap((c) => {
    const host = c.host;
    if (!host || !c.mine) return [];
    const l = ignoredRepos(host);
    return l.length ? [{ c, host, l }] : [];
  });
  if (!groups.length) return null;
  return h('details', { class: 'dp-ignores ml-footer-fold', dataset: { key: 'ignored|all' } },
    h('summary', { class: 'dp-under-title', text: tp('machines.ignored_n', { n: groups.reduce((n, g) => n + g.l.length, 0) }) }),
    groups.map(({ c, host, l }) => groupInv(c.name, ignoredLines(host, l, loadMachineScreen, claimed))));
}

let lastSnapshot: string | null = null;
let lastLoaded: LoadedScreen | null = null;
let renderedAt = 0;
let typingSince: number | null = null;

function renderMachineScreen(el: HTMLElement, loaded: LoadedScreen, rendered: boolean) {
  const { data, availabilities, directory, tokens, enrollments, delegations, candidates, announcement } = loaded;
  lastSnapshot = snapshotOf(data, availabilities, directory, tokens, enrollments, delegations, candidates, announcement, contextMode(currentContextFilter()));
  renderedAt = Date.now();
  typingSince = null;
  const kept = rendered ? captureView(el) : null;
  focusedKey = kept ? kept.focus : null;
  const unread = unreadParts(data.unread, tokens && tokens.unread);
  const sheet = machinesSheet(data.machines, tokens && tokens.actives, tokens && tokens.withRetired, unread);
  const columns = boardColumns(sheet.cards, unread);
  view = mergeListViewState(view, columns.map((c) => c.id));
  const accountsById = new Map((data.tool_accounts || []).map((c) => [c.id, c]));
  pendingDrawn = pendingActions(data.machines, accountsById, enrollments, unread);
  const grouped = groupPendingByMachine(pendingDrawn);
  pendingGroups = grouped.groups;
  pendingState = reconcilePendingView(pendingState, pendingGroups);
  const activeGroupKeys = new Set(pendingGroups.map((g) => g.key));
  for (const k of [...bulkErrors.keys()]) {
    if (!activeGroupKeys.has(k)) bulkErrors.delete(k);
  }
  const m = {
    columns, machines: data.machines, accountsById, availabilities, enrollments,
    claimed: placeRepositories((directory && directory.items) || [], data.machines).claimed,
    tokensList: tokens ? tokens.actives : [],
    codes: new Map(((enrollments && enrollments.pending && enrollments.pending.items) || []).map((e) => [e.user_code, e])),
    tools: toolRows(columns, machineTools, toolName), projects: projectRows(columns),
  };
  if (target && columns.length) {
    const options = { phone: PHONE.matches, toolSwitch: cells.toolSwitch, toolCell: (c: BoardColumn, r: BoardToolRow, msg: HTMLElement) => cells.toolCell(c, r, msg), message, redraw, lit, msg: message() };
    el.replaceChildren(h('div', { class: 'machines-page mb-page tool-page' },
      unreadNotice(columns), target.tool ? toolSheet(target.tool, m, options) : toolComparison(m, options)));
    if (kept) restoreView(el, kept);
    placeToolStrip(el);
    placeFocusAfterAction(el);
    return;
  }
  const delegationsBox = renderDelegationsSection({
    delegations: delegations ? (delegations.items || []) : null,
    columns,
    machines: data.machines,
    candidates,
    reload: () => loadMachineScreen(),
    redraw,
  });
  const body = !columns.length
    ? [pageHeader(columns, m), openPanels(columns, m), cells.pendingBox(m, grouped), h('div', { class: 'empty', text: tp('machines.none_yet') }), delegationsBox]
    : [pageHeader(columns, m), openPanels(columns, m), rightsTable(columns, m), cells.pendingBox(m, grouped), machinesList(columns, m), delegationsBox];
  el.replaceChildren(h('div', { class: 'machines-page ml-page' },
    announcement ? h('div', { class: 'ok-line mannouncement', role: 'status', text: announcement }) : null,
    unreadNotice(columns),
    body,
    ignoredSection(columns, m.claimed),
    sheet.quiet.length ? h('div', { class: 'machines-quiet ml-footer-quiet' },
      tn('machines.idle', sheet.quiet.length), ' · ',
      h('span', { class: 'mono', text: sheet.quiet.join(' · ') })) : null,
    tokens ? removedBlock(sheet.removed, m.tokensList, loadMachineScreen, CONNECT_VIEW, unread) : null));
  if (kept) restoreView(el, kept);
  placeFocusAfterAction(el);
}

globalThis.addEventListener('odea:context-filter', () => {
  lastSnapshot = null;
  const el = $('#view-postes');
  if (el && lastLoaded && el.classList.contains('on')) loadMachineScreen();
});

globalThis.addEventListener('odea:lang', () => {
  const el = $('#view-postes');
  if (el && lastLoaded && el.classList.contains('on')) redraw();
});

export async function loadMachineScreen(rawOpts?: unknown) {
  // shell/screens.ts hands over its loader options untyped.
  const opts = (rawOpts as ReadOptions | undefined);
  const el = $('#view-postes');
  const tick = !!(opts && opts.delayMs);
  const now = Date.now();
  if (typingSkip({ tick, typing: typingIn(el), waitingSince: typingSince, now })) {
    if (typingSince == null) typingSince = now;
    return;
  }
  let data: MachinesReply;
  let availabilities: { items?: Availability[] } | null | undefined;
  let directory: ProjectsReply | null = null;
  let tokens: AdminMachinesRead | null = null;
  let enrollments: EnrollmentsRead | null | undefined = null;
  let delegations: UiDecisionDelegationsListJSON | null = null;
  let candidates: SessionCandidatesResponse | null = null;
  const optional = <T>(read: Promise<T>): Promise<T | null> => read.catch((e) => { if (missedTick(e)) throw e; return null; });
  try {
    const machinesRead: Promise<MachinesReply> = api('GET', '/api/v3/machines', undefined, opts);
    const dispositionsRead = readDispositions(opts);
    const projectsRead: Promise<ProjectsReply> = api('GET', '/api/v3/ui/projects', undefined, opts);
    const adminRead = optional(readAdminMachines(opts));
    const enrollmentsRead = optional(readEnrollments(opts));
    const delegationsRead = optional(api('GET', '/api/v3/ui/decision-delegations', undefined, opts));
    const candidatesRead = optional(api('GET', unfilteredPath('/api/v3/ui/candidates'), undefined, opts) as Promise<Reply<'GET /api/v3/ui/candidates'>>);
    [data, availabilities, directory, tokens, enrollments, delegations, candidates] = await Promise.all([
      machinesRead, dispositionsRead, optional(projectsRead), adminRead, enrollmentsRead, delegationsRead, candidatesRead,
    ]);
  } catch (e) {
    if (missedTick(e)) return;
    lastSnapshot = null;
    if (errorStatus(e) !== 401) clear(el).appendChild(errorBox(e));
    return;
  }
  if (enrollments) setBadge(enrollments.pending.items.length);
  const announcement = freshAnnouncement();
  const loaded = { data, availabilities, directory, tokens, enrollments, delegations, candidates, announcement };
  lastLoaded = loaded;
  const snap = snapshotOf(data, availabilities, directory, tokens, enrollments, delegations, candidates, announcement, contextMode(currentContextFilter()));
  const rendered = !!el.querySelector('.machines-page');
  if (sameSkip({ tick, rendered, same: sameSnapshot(lastSnapshot, snap), renderedAt, now: Date.now() })) {
    typingSince = null;
    return;
  }
  renderMachineScreen(el, loaded, rendered);
}
