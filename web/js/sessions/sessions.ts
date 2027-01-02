import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';
import type { MenuItemSpec } from '../core/menu-pure.ts';
import type { StripResult, TerminateLine } from './session-actions-core.ts';
import type { SessionActionContext } from './session-actions-pure.ts';
import type { BoardContext, SessionRow, StripElement, SilentOnes } from './sessions-shared.ts';
import type { BoardOrder, BoardSort, BoardView } from './sessions-board-pure.ts';
import type { BoardGestures } from './sessions-board.ts';
import type { DetailGestures } from './sessions-detail.ts';
import type { EndedContext } from './sessions-tables.ts';

import { unreadSentence } from '../core/unread-pure.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { $, api, afterAction, appendAll, modelLabel, clear, errorBox, h, navigate, doSessionName,
  toolName } from '../core/core.ts';
import { choiceChips } from '../core/filter-bar.ts';
import { threadAAddStrip, handoffNoteStrip, handoffStrip, batchHandoffStrip, renameStrip, terminateStrip,
  endEffect, sessionItems, readSessions, readScreenSessions, menuIsOpen, forgetSessions, openThreadWith,
  welcomeStrip, doOpenMenu } from './session-actions.ts';
import { noHandoffCause } from './handoff-pure.ts';
import { counter as autoCounter } from './auto-handoff-pure.ts';
import { isHibernatedSession, splitSessionTabs } from './warm-hibernate-pure.ts';
import { sessionsSilent } from '../for-you/for-you.ts';
import { openNewThread } from '../participants/participants.ts';
import { missedTick } from '../core/core-pure.ts';
import { repoSlots, repoColors, searchSessions, machineFromPath, sessionsRenderSignature } from './sessions-pure.ts';
import { BOARD_SORTS, boardColumns, boardRows, boardSessions, columnOf, orderBoard, parseSort,
  parseView } from './sessions-board-pure.ts';
import { board, columnLabel, counts, createTip, glyph, restText } from './sessions-board.ts';
import { selectionPanel, sessionPanel, summaryPanel } from './sessions-detail.ts';
import { terminatedTable } from './sessions-tables.ts';
import { setSessionPalette, setTints } from './sessions-shared.ts';

export type SessionsReply = Reply<'GET /api/v3/ui/sessions'>;
export type OverviewReply = Reply<'GET /api/v3/ui/overview'>;
const isTerminateLine = (r: unknown): r is TerminateLine => !!r && typeof r === 'object' && 'session_id' in r;
export type ScreenRead = { at: number, data: SessionsReply, parId: Map<number, SessionRow> };

export type Zones = { page: HTMLElement, search: HTMLInputElement, tools: HTMLElement, states: HTMLElement,
  alert: HTMLElement, body: HTMLElement, side: HTMLElement, strip: HTMLElement, content: HTMLElement };

const SORT_STORE = 'odea.sessions.tri';
const VIEW_STORE = 'odea.sessions.vue';
const SORT_LABELS: Record<BoardSort, string> = { activity: 'ss.sort_activity', context: 'ss.sort_ctx', cost: 'ss.sort_cost' };
const ENDED_PAGE = 50;

let ended = false;
let endedPage = 1;
let view: BoardView = parseView(readStore(VIEW_STORE));
let sortBy: BoardSort = parseSort(readStore(SORT_STORE));
let search = '';
let stateShown = '';
let focused: number | null = null;
let order: BoardOrder | null = null;
let pathMachine: string | null = null;
let scrollToRow = false;
const selected: Set<number> = new Set();
const requested: Set<number> = new Set();
const sleepWhenSelected: Map<number, boolean> = new Map();
let stripEl: StripElement | null = null;
let stripSeq = 0;
let last: ScreenRead | null = null;
let setView: OverviewReply | null = null;
let silentOnes: SilentOnes | null = null;
let zones: Zones | null = null;
let lastRenderSig: string | null = null;

function readStore(key: string): string | null { try { return localStorage.getItem(key); } catch (e) { return null; } }
function writeStore(key: string, v: string) {
  try { localStorage.setItem(key, v); } catch (e) {}
}

try { window.matchMedia('(max-width: 640px)').addEventListener('change', () => render()); } catch (e) {}

function host(): HTMLElement | null { return $('#view-sessions'); }
addEventListener('odea:context-filter', async () => {
  if (!last || !host()) return;
  order = null;
  focused = null;
  lastRenderSig = null;
  await loadSessions(true);
});

addEventListener('keydown', (ev: KeyboardEvent) => {
  if (ev.key !== '/' || ev.ctrlKey || ev.metaKey || ev.altKey || !zones || !location.pathname.startsWith('/sessions')) return;
  const at = ev.target as HTMLElement | null;
  if (at && (at.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(at.tagName))) return;
  ev.preventDefault();
  zones.search.focus();
});

// full=false skips redraw while a menu is open during background 20s heartbeats.
export async function loadSessions(full: boolean, opts?: ReadOptions) {
  const el = host();
  if (!el) return;
  if (!full && menuIsOpen()) return;
  const [rs, ov] = await Promise.allSettled([readScreenSessions(opts),
    api('GET', '/api/v3/ui/overview?window_h=3', undefined, opts)]);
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
    if (!last && !missedTick(e)) { clear(el).appendChild(errorBox(e)); zones = null; lastRenderSig = null; return; }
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
  const s = last && last.parId.get(Number(m[1]));
  if (!s) return;
  const first = linkedShown !== m[0];
  if (first) {
    linkedShown = m[0];
    ended = !!s.ended_at && !isHibernatedSession(s);
    focused = ended ? null : s.id;
    search = '';
    stateShown = '';
    render();
  }
  const line = $(`[data-id="${m[1]}"]`, host() || undefined);
  if (!line) return;
  line.classList.add('ss-linked');
  if (first) line.scrollIntoView({ block: 'center' });
}

// Every check redraws at once, so the first draw of a selected row holds what was checked.
function noteSelection(parId: Map<number, SessionRow>) {
  for (const id of [...sleepWhenSelected.keys()]) if (!selected.has(id)) sleepWhenSelected.delete(id);
  for (const id of selected) {
    if (!sleepWhenSelected.has(id)) sleepWhenSelected.set(id, isHibernatedSession(parId.get(id)));
  }
}

function endStrip(lines: SessionRow[]) {
  const asleep = new Set(lines.filter((s) => sleepWhenSelected.get(s.id) ?? isHibernatedSession(s))
    .map((s) => s.id));
  openStrip(terminateStrip(lines, { fermer: closeStrip, apres: afterEnd, asleep }));
}

function checkable(s: SessionRow): boolean {
  if (requested.has(s.id)) return false;
  return endEffect(s).actif || (!s.ended_at && !noHandoffCause(s));
}

function endRequested(s: SessionRow): boolean { return !!s.requested_end || requested.has(s.id); }

const boardCtx: BoardContext = {
  selected,
  checkable,
  endRequested,
  render,
  getSetView: () => setView,
};

const endedCtx: EndedContext = {
  narrowed: () => !!search.trim(),
  nothing: (text: string) => h('div', { class: 'ss-nothing', text }),
  endedPageSize: ENDED_PAGE,
  getEndedPage: () => endedPage,
  onMoreEnded: () => { endedPage += 1; render(); },
  actionsList,
};

function followPath() {
  const now = machineFromPath(location.pathname);
  if (now === pathMachine) return;
  pathMachine = now;
  view = now ? 'machine' : parseView(readStore(VIEW_STORE));
  scrollToRow = !!now;
  order = null;
}

function chooseView(next: BoardView) {
  view = next;
  order = null;
  writeStore(VIEW_STORE, next);
  if (pathMachine) {
    pathMachine = null;
    navigate(`/sessions${location.hash}`, true);
  }
  render();
}

function chooseSort(next: BoardSort) {
  sortBy = next;
  order = null;
  writeStore(SORT_STORE, next);
  render();
}

const matching = (lines: SessionRow[]): SessionRow[] =>
  searchSessions(lines, search, (s) => [toolName(s.tool || s.agent_type), modelLabel(s.model)]);

function focusSession(id: number | null) {
  focused = id;
  render();
}

function onSearchKey(ev: KeyboardEvent) {
  if (ev.key === 'Escape' && search) { ev.preventDefault(); typeSearch(''); }
  if (ev.key !== 'Enter' || ended || !last) return;
  const found = matching(boardSessions(last.data.sessions));
  if (found.length === 1) focusSession(found[0].id);
}

function typeSearch(text: string) {
  search = text;
  endedPage = 1;
  if (zones && zones.search.value !== text) zones.search.value = text;
  render();
}

const boardGestures: BoardGestures = {
  focus: (id) => focusSession(id),
  thread: (s) => openThreadWith(s),
  end: (s) => endStrip([s]),
};

function itemGestures(s: SessionRow): SessionActionContext {
  return {
    openThread: () => openThreadWith(s),
    addToThread: () => openStrip(threadAAddStrip(s, { fermer: closeStrip, apres: reread })),
    relayer: () => openStrip(handoffStrip(s, { fermer: closeStrip, apres: reread })),
    passation: s.handoff ? () => openStrip(handoffNoteStrip(s, { fermer: closeStrip })) : null,
    bienvenue: () => openStrip(welcomeStrip(s, { fermer: closeStrip })),
    apres: reread,
    renommer: s.code ? () => openStrip(renameStrip(s, { fermer: closeStrip, apres: reread })) : null,
    terminer: () => endStrip([s]),
  };
}

const detailGestures: DetailGestures = {
  close: () => { selected.clear(); focusSession(null); },
  deselect: () => { selected.clear(); render(); },
  relayBatch: (lines) => openStrip(batchHandoffStrip(lines, { fermer: closeStrip, apres: afterHandoff })),
  end: (lines) => endStrip(lines),
  items: itemGestures,
};

let tip: ReturnType<typeof createTip> | null = null;

function mountPage(): Zones {
  const zone = (cls: string) => h('div', { class: cls });
  if (!silentOnes) silentOnes = sessionsSilent();
  const input: HTMLInputElement = h('input', { type: 'search', class: 'sb-search', dataset: { fb: 'search' },
    placeholder: tp('sb.search'), 'aria-label': tp('sb.search'), value: search });
  input.addEventListener('input', () => typeSearch(input.value));
  input.addEventListener('keydown', onSearchKey);
  const tools = zone('sb-tools');
  const states = zone('sb-states');
  const alert = zone('ss-off');
  const body = zone('sb-body');
  const strip = zone('sb-strip');
  const content = zone('sb-content');
  const side = h('aside', { class: 'sb-side' }, strip, content);
  tip = createTip(boardCtx, (id) => last?.parId.get(id));
  tip.watch(body);
  const page = h('div', { class: 'sb-page' },
    h('div', { class: 'sb-top' }, h('h1', { text: tp('nav.sessions') }),
      h('label', { class: 'sb-search-box' }, input, h('kbd', { 'aria-hidden': 'true', text: '/' })), tools),
    silentOnes.panel, states, alert, h('div', { class: 'sb-main' }, body, side), tip.el);
  zones = { page, search: input, tools, states, alert, body, side, strip, content };
  lastRenderSig = null;
  return zones;
}

// On a phone the sort and the silent ones share one small button, so no row is added.
function moreButton(): HTMLElement {
  const sorts: MenuItemSpec[] = ended ? [] : BOARD_SORTS.map((id) => ({
    label: `${id === sortBy ? '✓ ' : ''}${tp(SORT_LABELS[id])}`,
    role: 'menuitemradio', checked: id === sortBy, action: () => chooseSort(id) }));
  const silent = { label: tp('pt.silent_btn'), action: () => (silentOnes as SilentOnes).button.click() };
  const button: HTMLButtonElement = h('button', { class: 'btn small sb-more', type: 'button', dataset: { fb: 'more' },
    'aria-haspopup': 'menu', 'aria-label': tp('sb.more_aria'), title: tp('sb.more_aria'), text: '⋯' });
  button.addEventListener('click', (ev) => {
    ev.stopPropagation();
    void doOpenMenu(button, () => Promise.resolve({ title: tp('sb.more_aria'),
      items: sorts.length ? [...sorts, '-' as const, silent] : [silent] }));
  });
  return button;
}

function drawTools(z: Zones) {
  const small = phone();
  appendAll(clear(z.tools), [
    choiceChips([['project', tp('sb.by_project')], ['machine', tp('sb.by_machine')]], view,
      (v: string) => chooseView(parseView(v)), tp('sb.view_aria')),
    ended || small ? null : choiceChips(BOARD_SORTS.map((id): [string, string] => [id, tp(SORT_LABELS[id])]), sortBy,
      (id: string) => chooseSort(parseSort(id)), tp('ss.sort_aria')),
    small ? null : h('span', { class: 'pt-fill' }),
    small ? null : (silentOnes as SilentOnes).button,
    h('button', { class: `btn small sb-ended${ended ? ' on' : ''}`, type: 'button', dataset: { fb: 'ended' },
      'aria-pressed': ended ? 'true' : 'false', text: tp(small ? 'sb.ended_short' : 'sb.ended'),
      onclick: () => { ended = !ended; endedPage = 1; focused = null; selected.clear(); render(); } }),
    small ? moreButton() : null,
    h('button', {
      class: 'btn primary small nf-button ss-nf-btn', type: 'button',
      text: tp(small ? 'sb.new_thread_short' : 'ss.new_thread_btn'), title: tp('ss.new_thread_tip'),
      onclick: () => openNewThread({ initialMachine: pathMachine || '' }),
    }),
  ]);
}

function shortLabel(column: string): string {
  if (!phone()) return columnLabel(column);
  const short: Record<string, string> = { busy: 'sb.col_busy_short', listening: 'sb.col_listening_short',
    hibernated: 'sb.col_hibernated_short' };
  return short[column] ? tp(short[column]) : columnLabel(column);
}

function drawStates(z: Zones, sessions: SessionRow[], columns: string[]) {
  const chip = (id: string, label: string, n: number) => h('button', { class: `fb-chip${stateShown === id ? ' on' : ''}`,
    type: 'button', dataset: { fb: `state:${id}` }, 'aria-pressed': stateShown === id ? 'true' : 'false',
    onclick: () => { stateShown = id; render(); } }, id ? glyph(id) : null, label, h('span', { class: 'fb-n', text: String(n) }));
  const scrolled = z.states.firstElementChild?.scrollLeft || 0;
  appendAll(clear(z.states), ended ? [] : [
    h('div', { class: 'fb-seg', role: 'group', 'aria-label': tp('sb.states_aria') },
      chip('', tp('sb.all'), sessions.length),
      counts(sessions, columns).map(({ column, n }) => chip(column, shortLabel(column), n))),
  ]);
  if (scrolled && z.states.firstElementChild) z.states.firstElementChild.scrollLeft = scrolled;
}

function render() {
  const el = host();
  if (!el || !last) return;
  const z = zones || mountPage();
  if (!z.page.isConnected) {
    clear(el).appendChild(z.page);
    lastRenderSig = null;
  }
  followPath();
  const everyOne = last.data.sessions || [];
  const open = boardSessions(everyOne);
  const columns = boardColumns(open);
  if (stateShown && !columns.includes(stateShown)) stateShown = '';
  if (focused != null && !open.some((s) => s.id === focused)) focused = null;
  const restTexts: Array<[number, string | null]> | undefined = !ended && sortBy === 'activity'
    ? open.filter(isHibernatedSession).map((s) => [s.id, restText(s)])
    : undefined;
  const dayKey = ended ? new Date().toDateString() : undefined;
  const sig = sessionsRenderSignature({
    data: last.data,
    overviewWindow: setView?.window,
    ended,
    endedPage,
    view,
    sortBy,
    search,
    stateShown,
    focused,
    pathMachine,
    selected,
    requested,
    stripId: stripEl ? stripSeq : 0,
    phone: phone(),
    lang: currentAppLanguage(),
    restTexts,
    dayKey,
  });
  if (sig === lastRenderSig && !scrollToRow) return;
  lastRenderSig = sig;
  const focus = z.page.contains(document.activeElement)
    ? (document.activeElement as HTMLElement).dataset.fb : null;
  setTints(last.data.takeovers, last.data.shades);
  noteSelection(last.parId);
  drawTools(z);
  drawStates(z, open, columns);

  const auto = last.data.auto_handoff ? autoCounter(last.data.auto_handoff.today) : null;
  const unread = unreadSentence(last.data.unread);
  appendAll(clear(z.alert), [auto, last.data.active === false ? tp('ss.actions_off') : null, unread]
    .map((text) => (text ? h('div', { class: text === auto ? 'sb-auto' : null, text }) : null)));

  if (ended) {
    const lines = matching(splitSessionTabs(everyOne).ended)
      .sort((a, b) => Date.parse(String(b.ended_at || 0)) - Date.parse(String(a.ended_at || 0)));
    appendAll(clear(z.body), [terminatedTable(endedCtx, lines)]);
  } else {
    order = orderBoard(order, open, view, sortBy);
    const phoneState = phone() ? stateShown : '';
    const shown = matching(open).filter((s) => !phoneState || columnOf(s) === phoneState);
    const searching = !!search.trim();
    const rows = boardRows(order, shown, view).filter((row) => !phoneState || row.sessions.length);
    appendAll(clear(z.body), [
      !open.length ? endedCtx.nothing(tp('ss.empty_open'))
        : !shown.length ? endedCtx.nothing(tp('sb.found_none'))
          : board(boardCtx, { rows, columns, sessions: shown, view, sort: sortBy, focused, searching,
            linkedRow: pathMachine }, boardGestures),
    ]);
    if (scrollToRow) {
      const row = $('.sb-row.is-linked', z.body);
      if (row) { row.scrollIntoView({ block: 'center' }); scrollToRow = false; }
    }
  }
  drawSide(z, open, columns);
  if (focus && !z.page.contains(document.activeElement)) {
    ([...z.page.querySelectorAll('[data-fb]')] as HTMLElement[]).find((n) => n.dataset.fb === focus)?.focus({ preventScroll: true });
  }
}

// The strip node stays put across rereads so what is typed in it survives.
function drawSide(z: Zones, open: SessionRow[], columns: string[]) {
  const parId = (last as ScreenRead).parId;
  const chosen = [...selected].flatMap((id) => {
    const s = parId.get(id);
    return s ? [s] : [];
  });
  if (!stripEl) clear(z.strip);
  else if (z.strip.firstElementChild !== stripEl) clear(z.strip).appendChild(stripEl);
  const single = chosen.length === 1 && !phone() ? chosen[0] : null;
  const one = single || (chosen.length || focused == null ? null : parId.get(focused) || null);
  const panel = stripEl || ended ? null
    : one ? sessionPanel(boardCtx, one, detailGestures)
      : chosen.length ? selectionPanel(chosen, !!stripEl, detailGestures)
        : summaryPanel(open, columns, view);
  appendAll(clear(z.content), [panel]);
  z.side.hidden = !panel && !stripEl;
  z.side.classList.toggle('is-open', !!(stripEl || one || chosen.length));
  z.side.classList.toggle('is-detail', !!(one && !stripEl));
}

// Reread row on open since cached rows can be up to 20s old.
async function actionsList(s0: SessionRow): Promise<{ title: string, items: Array<MenuItemSpec | '-'> }> {
  let s: SessionRow = s0;
  try { s = (await readSessions()).parId.get(s0.id) || s0; } catch (e) { s = s0; }
  return {
    title: isHibernatedSession(s) ? tp('wh.menu_title', { nom: doSessionName(s) })
      : s.ended_at ? tp('ss.menu_ended', { nom: doSessionName(s) }) : tp('ss.menu_open', { nom: doSessionName(s) }),
    items: sessionItems(s, itemGestures(s)),
  };
}

function openStrip(el: StripElement) {
  stripEl = el;
  stripSeq += 1;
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

function afterEnd(results: StripResult | undefined) {
  for (const r of Array.isArray(results) ? results : []) {
    if (!isTerminateLine(r) || !r.ok) continue;
    selected.delete(r.session_id);
    if (r.mode === 'process') requested.add(r.session_id);
  }
  reread();
}

