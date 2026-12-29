import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';
import type { MenuItemSpec } from '../core/menu-pure.ts';
import type { StripResult, TerminateLine } from './session-actions-core.ts';
import type { SessionRow, ViewContext, StripElement, SilentOnes } from './sessions-shared.ts';
import type { SessionLine } from './session-row-pure.ts';

import { unreadSentence } from '../core/unread-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { $, api, afterAction, appendAll, modelLabel, clear, errorBox, h, navigate, doSessionName,
  toolName } from '../core/core.ts';
import { choiceChips, createFilterBar } from '../core/filter-bar.ts';
import { applyFilters, hasFilters, pruneFilters, withValues } from '../core/filter-bar-pure.ts';
import { baseModel } from '../participants/model-pure.ts';
import { threadAAddStrip, handoffNoteStrip, handoffStrip, batchHandoffStrip, renameStrip, terminateStrip,
  endEffect, sessionItems, readSessions, readScreenSessions, menuIsOpen, forgetSessions, openThreadWith,
  welcomeStrip } from './session-actions.ts';
import { noHandoffCause, handoffBatch } from './handoff-pure.ts';
import { counter as autoCounter } from './auto-handoff-pure.ts';
import { isHibernatedSession, splitSessionTabs } from './warm-hibernate-pure.ts';
import { sessionsSilent } from '../for-you/for-you.ts';
import { openNewThread } from '../participants/participants.ts';
import { missedTick } from '../core/core-pure.ts';
import { knownStates, readActivity, workingOnes } from '../activity/activity.ts';
import { withFold, repoSlots, repoColors, searchSessions, filedCounts, countMachines,
  selectionEffect, sessionDims, machineFilter, machineFromPath, writtenFolds, readFolds,
  arrangeSessions, openSummary, sortSessions } from './sessions-pure.ts';
import { endLabel, setSessionPalette, setTints } from './sessions-shared.ts';
import { createSessionCards } from './sessions-cards.ts';
import { createSessionTables } from './sessions-tables.ts';

export type SessionsReply = Reply<'GET /api/v3/ui/sessions'>;
export type OverviewReply = Reply<'GET /api/v3/ui/overview'>;
// A line of an outcome: a strip line carries no session id, a terminate or handoff row does.
const isTerminateLine = (r: unknown): r is TerminateLine => !!r && typeof r === 'object' && 'session_id' in r;
export type ScreenRead = { at: number, data: SessionsReply, parId: Map<number, SessionRow> };

// Filter bar keeps its DOM node across rereads so typed input survives.
export type Zones = { bar: ReturnType<typeof createFilterBar<SessionLine>>, head: HTMLElement, sort: HTMLElement, alert: HTMLElement, body: HTMLElement, dock: HTMLElement, page: HTMLElement };

const SORTS = [['activite', 'ss.sort_activity'], ['contexte', 'ss.sort_ctx'], ['tokens', 'ss.sort_tokens'], ['cost', 'ss.sort_cost']];
const VIEWS = [['colonnes', 'ss.view_cols'], ['liste', 'ss.view_list']];
const STATES = [['', 'ss.all'], ['travail', 'ss.col_work'], ['veille', 'ss.col_idle'], ['nettoyer', 'ss.col_end']];
const FOLDS_STORE = 'odea.sessions.plies';
const SORT_STORE = 'odea.sessions.tri';
const VIEW_STORE = 'odea.sessions.vue';
const columnMax = () => (window.matchMedia('(max-width: 640px)').matches ? 5 : 8);

let tab = 'ouvertes';
const ENDED_PAGE = 50;
let endedPage = 1;
let openView = readStore(VIEW_STORE) === 'liste' ? 'liste' : 'colonnes';
const SORT_MODES = new Set(SORTS.map(([id]) => id));
const storedSort = readStore(SORT_STORE);
let sortBy = storedSort !== null && SORT_MODES.has(storedSort) ? storedSort : 'activite';
let filters: Record<string, string[]> = {};
let search = '';
let oneColumn = '';
let pathMachine: string | null = null;
let manyMachines = false;
const selected: Set<number> = new Set();
const expanded: Set<string> = new Set();
// Track local end requests until the server reread reports requested_end.
const requested: Set<number> = new Set();
let stripEl: StripElement | null = null;
let last: ScreenRead | null = null;
let setView: OverviewReply | null = null;
// Silent-ones button and panel survive screen rereads.
let silentOnes: SilentOnes | null = null;
let folded: Set<string> = readFolds(readStore(FOLDS_STORE));

function readStore(key: string): string | null { try { return localStorage.getItem(key); } catch (e) { return null; } }
function writeStore(key: string, v: string) {
  try { localStorage.setItem(key, v); } catch (e) { /* storage refused: in memory */ }
}

try { window.matchMedia('(max-width: 640px)').addEventListener('change', () => render()); } catch (e) { /* old browser */ }

function view(): HTMLElement | null { return $('#view-sessions'); }
addEventListener('odea:context-filter', async () => {
  if (!last || !view()) return;
  await loadSessions(true);
  const dimsTyped = dims();
  const kept = pruneFilters(last.data.sessions || [], dimsTyped, filters);
  if (kept !== filters) { filters = kept; render(); }
});

// full=false skips redraw while a menu is open during background 20s heartbeats.
export async function loadSessions(full: boolean, opts?: ReadOptions) {
  const el = view();
  if (!el) return;
  if (!full && menuIsOpen()) return;
  const [rs, ov] = await Promise.allSettled([readScreenSessions(opts),
    api('GET', '/api/v3/ui/overview?window_h=3', undefined, opts), readActivity(opts)]);
  if (ov.status === 'fulfilled') {
    setView = ov.value;
    setSessionPalette(
      repoSlots(ov.value.window && ov.value.window.sessions),
      repoColors(ov.value.window && ov.value.window.sessions),
    );
  }
  let r: ScreenRead;
  if (rs.status === 'fulfilled') r = rs.value;
  else {
    const e = rs.reason;
    if (e && e.status === 401) return;
    if (!last && !missedTick(e)) { clear(el).appendChild(errorBox(e)); return; }
    // `last` is null only before any read: the code below then fails, as it always did.
    r = (last as ScreenRead);
  }
  last = r;
  for (const id of [...requested]) {
    const s = r.parId.get(id);
    if (!s || s.ended_at || s.requested_end) requested.delete(id);
  }
  for (const id of [...selected]) {
    const s = r.parId.get(id);
    if (!s || !checkable(s)) selected.delete(id);
  }
  render();
  showLinkedSession();
}

let linkedShown = '';

function showLinkedSession() {
  const m = /^#s(\d+)$/.exec(location.hash);
  if (!m) { linkedShown = ''; return; }
  let line = $(`[data-id="${m[1]}"]`, view() || undefined);
  if (!line) {
    // Target session may be on another tab, filtered out, or collapsed under "+ N others".
    const s = last && last.parId.get(Number(m[1]));
    if (!s || linkedShown === m[0]) return;
    tab = isHibernatedSession(s) ? 'hibernees' : s.ended_at ? 'terminees' : 'ouvertes';
    for (const id of ['nettoyer', 'veille']) expanded.add(id);
    eraseFilters();
    line = $(`[data-id="${m[1]}"]`, view() || undefined);
    if (!line) return;
  }
  line.classList.add('ss-linked');
  if (linkedShown === m[0]) return;
  linkedShown = m[0];
  const group = line.closest('details');
  if (group) group.open = true;
  line.scrollIntoView({ block: 'center' });
}

// Follow server end.mode (hibernated stays endable, finished does not) or handoff-ability.
function checkable(s: SessionRow): boolean {
  if (requested.has(s.id)) return false;
  return endEffect(s).actif || (!s.ended_at && !noHandoffCause(s));
}

function endRequested(s: SessionRow): boolean { return !!s.requested_end || requested.has(s.id); }

function dims() {
  const dimensions = sessionDims(tab === 'terminees', { tool: toolName, model: modelLabel, baseModel: (m: string | null) => baseModel(m || ''), end: endLabel }, Date.now());
  return tab === 'hibernees' ? dimensions.filter((d) => d.key !== 'context' && d.key !== 'end') : dimensions;
}

function followPath() {
  const now = machineFromPath(location.pathname);
  if (now === pathMachine) return;
  filters = withValues(filters, 'machine', machineFilter(filters.machine, pathMachine, now));
  pathMachine = now;
}

function pruneTabFilters(rows: SessionRow[]) {
  const dimsTyped = dims();
  filters = pruneFilters(rows, dimsTyped, filters);
  const valid = new Set(dimsTyped.map((dimension) => dimension.key));
  for (const key of Object.keys(filters)) if (!valid.has(key)) filters = withValues(filters, key, []);
}

function choose(next: Record<string, string[]>) {
  filters = next;
  endedPage = 1;
  if (pathMachine && String(filters.machine || '') !== pathMachine) {
    pathMachine = null;
    navigate(`/sessions${location.hash}`, true);
  }
  render();
}

function eraseFilters() {
  search = '';
  oneColumn = '';
  choose({});
}

function narrowed(): boolean {
  return hasFilters(filters) || !!search.trim() || (tab === 'ouvertes' && !!oneColumn);
}

function nothing(text: string): HTMLElement { return h('div', { class: 'ss-nothing', text }); }

const viewCtx: ViewContext = {
  selected,
  expanded,
  checkable,
  endRequested,
  columnMax,
  narrowed,
  nothing,
  endedPageSize: ENDED_PAGE,
  getOneColumn: () => oneColumn,
  getManyMachines: () => manyMachines,
  getSortBy: () => sortBy,
  getSetView: () => setView,
  // Set by mountPage before any render reads it.
  getSilentOnes: () => (silentOnes as SilentOnes),
  getStripEl: () => stripEl,
  getFolded: () => folded,
  getEndedPage: () => endedPage,
  onToggleFold: (key, open) => {
    folded = withFold(folded, key, open);
    writeStore(FOLDS_STORE, writtenFolds(folded));
  },
  onMoreEnded: () => { endedPage += 1; render(); },
  render,
  actionsList,
  openStrip,
  closeStrip,
  reread,
  afterEnd,
};

const cards = createSessionCards(viewCtx);
const tables = createSessionTables(viewCtx);

let zones: Zones | null = null;

function mountPage(): Zones {
  const zone = (cls: string) => h('div', { class: cls });
  const bar = createFilterBar<SessionLine>({ onChange: choose, onFind: (q: string) => { search = q; endedPage = 1; render(); }, onClear: eraseFilters });
  if (!silentOnes) silentOnes = sessionsSilent();
  const head = zone('ss-top');
  const sort = zone('ss-sort');
  const alert = zone('ss-off');
  const body = zone('ss-body');
  const dock = zone('');
  const page = h('div', { class: 'ss-page' }, head, silentOnes.panel, bar.el, sort, alert, body, dock);
  zones = { bar, head, sort, alert, body, dock, page };
  return zones;
}

function render() {
  const el = view();
  if (!el || !last) return;
  const z = zones || mountPage();
  if (!z.page.isConnected) clear(el).appendChild(z.page);
  const focus = z.page.contains(document.activeElement)
    ? (document.activeElement as HTMLElement).dataset.fb : null;
  followPath();
  const everyOne = last.data.sessions || [];
  setTints(last.data.takeovers, last.data.shades);
  const { open: openOnes, hibernated: hibernatedOnes, ended: endedOnes } = splitSessionTabs(everyOne);
  const inTerminated = tab === 'terminees';
  const inHibernated = tab === 'hibernees';
  const inOpen = !inTerminated && !inHibernated;
  const inTab = inHibernated ? hibernatedOnes : inTerminated ? endedOnes : openOnes;
  manyMachines = countMachines(openOnes).length > 1;
  const now = Date.now();
  const file = (l: SessionRow[]) => arrangeSessions(l, now, workingOnes(), knownStates());
  const only = (l: SessionRow[]) => {
    if (!inOpen || !oneColumn) return l;
    // oneColumn is one of the three column keys of arrangeSessions.
    const ids = new Set(file(l)[(oneColumn as 'nettoyer' | 'travail' | 'veille')].map((x) => ('s' in x ? x.s : x).id));
    return l.filter((s) => ids.has(s.id));
  };
  const found = searchSessions(inTab, search);
  // applyFilters returns the same row objects typed as object[].
  const filtered: SessionRow[] = (applyFilters(found, dims(), filters) as SessionRow[]);
  const lines = !inOpen
    ? filtered.sort((a, b) => Date.parse(String(b.ended_at || b.last_seen_at || 0)) - Date.parse(String(a.ended_at || a.last_seen_at || 0)))
    : only(sortSessions(filtered, sortBy));

  appendAll(clear(z.head), [
    h('div', { class: 'ss-title' }, h('h1', { text: tp('nav.sessions') }), h('span', { class: 'pt-fill' }),
      h('button', {
        class: 'btn primary small nf-button ss-nf-btn', type: 'button',
        text: tp('ss.new_thread_btn'),
        title: tp('ss.new_thread_tip'),
        onclick: () => openNewThread({ initialMachine: (filters.machine || []).length === 1 ? filters.machine[0] : '' }),
      })),
    h('div', { class: 'ss-controls' }, choiceChips([
      ['ouvertes', tp('ss.tab_open'), String(openOnes.length)],
      ['hibernees', tp('wh.tab'), String(hibernatedOnes.length)],
      ['terminees', tp('ss.tab_ended'), String(endedOnes.length)],
    ], tab, (v: string) => {
      const groups = splitSessionTabs((last && last.data.sessions) || []);
      tab = v; endedPage = 1;
      pruneTabFilters(v === 'hibernees' ? groups.hibernated : v === 'terminees' ? groups.ended : groups.open);
      render();
    }, tp('ss.tab_aria')),
    ...(inOpen ? [h('div', { class: 'ss-layout' },
      choiceChips(SORTS.map(([id, k]) => [id, tp(k)]), sortBy, (id: string) => { sortBy = id; writeStore(SORT_STORE, id); render(); }, tp('ss.sort_aria')),
      choiceChips(VIEWS.map(([id, k]) => [id, tp(k)]), openView, (v: string) => { openView = v; if (v === 'colonnes') oneColumn = ''; writeStore(VIEW_STORE, v); render(); }, tp('ss.view_aria')))] : [])),
  ]);

  const counts: Record<string, number> | null = inOpen ? filedCounts(file(filtered)) : null;
  z.bar.update({
    find: search,
    // State chips duplicate the three columns, so show them only in list view.
    lead: counts && openView === 'liste' ? choiceChips(STATES.map(([id, k]) => [id, tp(k), String(counts[id])]), oneColumn,
      (id: string) => { oneColumn = id; render(); }, tp('ss.states_aria')) : null,
    dims: dims(), every: inTab, rows: only(found), state: filters,
    narrowed: !!search.trim() || (inOpen && !!oneColumn),
  });

  drawSort(z, lines, !inOpen);
  const unread = unreadSentence(last.data.unread);
  appendAll(clear(z.alert), [...(last.data.active === false ? [tp('ss.actions_off')] : []), ...(unread ? [unread] : [])].map((text) => h('div', { text })));
  appendAll(clear(z.body), [
    inHibernated ? tables.hibernatedTable(lines)
      : inTerminated ? tables.terminatedTable(lines)
        : !lines.length ? nothing(tp(narrowed() ? 'ss.empty_open_filtered' : 'ss.empty_open'))
          : openView === 'colonnes' ? cards.columns(file(lines)) : tables.openList(lines),
  ]);
  const sb = selectionBar();
  const hasDock = !!(stripEl || sb);
  z.page.classList.toggle('with-dock', hasDock);
  const existingDock = z.dock.firstElementChild;
  if (stripEl && existingDock && existingDock.contains(stripEl)) {
    const oldSelection = existingDock.querySelector('.ss-selbar');
    if (oldSelection) oldSelection.remove();
    if (sb) existingDock.appendChild(sb);
  } else {
    const nextDock = hasDock ? h('div', { class: 'ss-dock' }, stripEl, sb) : null;
    appendAll(clear(z.dock), [nextDock]);
  }
  if (focus && !z.page.contains(document.activeElement)) {
    ([...z.page.querySelectorAll('[data-fb]')] as HTMLElement[]).find((n) => n.dataset.fb === focus)?.focus({ preventScroll: true });
  }
}

function drawSort(z: Zones, lines: SessionRow[], inTerminated: boolean) {
  const top = inTerminated ? null : openSummary(lines).plusHaut;
  const auto = !inTerminated && last && last.data.auto_handoff ? autoCounter(last.data.auto_handoff.today) : null;
  appendAll(clear(z.sort), [
    h('p', { class: `ss-count${narrowed() ? ' is-narrowed' : ''}` }, h('b', { text: tn('ss.n_sessions', lines.length) }),
      top ? h('span', { text: tp('ss.highest_ctx', { n: top.pourcentage, nom: top.nom }) }) : null,
      auto ? h('span', { text: auto }) : null),
  ]);
}

// Reread row on open since cached rows can be up to 20s old.
async function actionsList(s0: SessionRow): Promise<{ title: string, items: Array<MenuItemSpec | '-'> }> {
  let s: SessionRow = s0;
  try { s = (await readSessions()).parId.get(s0.id) || s0; } catch (e) { s = s0; }
  return {
    title: isHibernatedSession(s) ? tp('wh.menu_title', { nom: doSessionName(s) })
      : s.ended_at ? tp('ss.menu_ended', { nom: doSessionName(s) }) : tp('ss.menu_open', { nom: doSessionName(s) }),
    items: sessionItems(s, {
      openThread: () => openThreadWith(s),
      addToThread: () => openStrip(threadAAddStrip(s, { fermer: closeStrip, apres: reread })),
      relayer: () => openStrip(handoffStrip(s, { fermer: closeStrip, apres: reread })),
      passation: s.handoff ? () => openStrip(handoffNoteStrip(s, { fermer: closeStrip })) : null,
      bienvenue: () => openStrip(welcomeStrip(s, { fermer: closeStrip })),
      apres: reread,
      renommer: s.code ? () => openStrip(renameStrip(s, { fermer: closeStrip, apres: reread })) : null,
      terminer: () => openStrip(terminateStrip([s], { fermer: closeStrip, apres: afterEnd })),
    }),
  };
}

function selectionBar(): HTMLElement | null {
  if (!selected.size || !last || tab !== 'ouvertes') return null;
  const parId = last.parId;
  const chosenOnes = [...selected].flatMap((id) => {
    const s = parId.get(id);
    return s ? [s] : [];
  });
  if (!chosenOnes.length) return null;
  const batch = handoffBatch(chosenOnes);
  const terminable = chosenOnes.filter((s) => endEffect(s).actif).length;
  return h('div', { class: 'ss-selbar surface', role: 'region', 'aria-label': tp('ss.selection_aria') },
    h('b', { text: tn('ss.n_selected', chosenOnes.length) }),
    h('span', { class: 'ss-recap', text: tp('ss.end_colon', { long: selectionEffect(chosenOnes.map((s) => endEffect(s).mode)) }) }),
    h('span', { class: 'pt-fill' }),
    h('button', { class: 'btn', type: 'button', text: tp('ss.deselect_all'),
      onclick: () => { selected.clear(); render(); } }),
    h('button', { class: 'btn ss-handoff-batch', type: 'button', text: batch.libelle, title: batch.titre,
      disabled: !!stripEl || batch.desactive,
      onclick: () => openStrip(batchHandoffStrip(chosenOnes, { fermer: closeStrip, apres: afterHandoff })) }),
    h('button', { class: 'btn danger ss-terminate', type: 'button', text: tp('ss.end_selection'),
      disabled: !!stripEl || !terminable,
      title: terminable ? null : tp('ss.sel_none_endable'),
      onclick: () => openStrip(terminateStrip(chosenOnes, { fermer: closeStrip, apres: afterEnd })) }));
}

function openStrip(el: StripElement) {
  stripEl = el;
  render();
  // On phones, focus the action button so the soft keyboard does not cover confirmation.
  const go = phone() && $('.gs-strip-act .btn:last-child', el);
  if (go) go.focus({ preventScroll: true }); else el.focusGeste();
}

function phone(): boolean { return window.matchMedia('(max-width: 640px)').matches; }

function closeStrip() {
  stripEl = null;
  render();
}

function reread() { forgetSessions(); }
afterAction('sessions', () => loadSessions(true));

function afterHandoff(results: StripResult | undefined) {
  for (const r of Array.isArray(results) ? results : []) if (isTerminateLine(r) && r.ok) selected.delete(r.session_id);
  reread();
}

// Keep requested end in requested until server reread reports requested_end or session closes.
function afterEnd(results: StripResult | undefined) {
  for (const r of Array.isArray(results) ? results : []) {
    // Strip-only rows carry no session_id and leave selection unchanged.
    if (!isTerminateLine(r) || !r.ok) continue;
    selected.delete(r.session_id);
    if (r.mode === 'process') requested.add(r.session_id);
  }
  reread();
}
