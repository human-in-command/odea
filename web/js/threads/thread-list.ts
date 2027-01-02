
import { $, $$, sessionAddress, ago, all, api, afterAction, clear, errorBox, h, navigate, HUMAN_TYPE, doSessionName, parse, now } from '../core/core.ts';
import { errorStatus, errorWhy } from '../core/core-pure.ts';
import { createListGestures, shownSections } from './thread-list-gestures-pure.ts';
import { createRereadGate } from '../core/change-pure.ts';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.ts';
import { threadId } from '../shell/state.ts';
import { sectionHeader, unreadThread, iTakePart, waitingLine, loadThread, jumpToMessage, scopePill, pin,
  foldedSection, saveFold } from './thread.ts';
import { anchorFromHash } from '../core/anchor-pure.ts';
import { openNewThread } from '../participants/participants.ts';
import { accessLabel, accessTooltip } from './access-pure.ts';
import { isHidden, fileUnderAnnouncement } from './one-to-one-thread-pure.ts';
import { brandOf, sectionHeaderRenderSig, threadItemRenderSig } from './thread-sections-pure.ts';
import { filterThreads, normalizeQuery } from './thread-filter-pure.ts';
import { shouldReloadMountedThread } from './thread-mount-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import { listClock } from '../wakeups/wakeups-display.ts';
import { threadHasWorking, threadHasBackgroundJob, threadBackgroundJobState, setKnownThreads } from '../activity/activity.ts';
import { backgroundJobLabel, threadBackgroundJobInfo } from '../activity/activity-threads-pure.ts';
import { currentSpaces } from '../core/context-filter.ts';
import { spaceBadgeView } from '../core/context-filter-pure.ts';

export type ThreadRow = import('./thread-prefs.ts').ThreadRow;
export type ListedThread = ThreadRow & {nested?: boolean};
export type ThreadListPage = import('../../../tests/front/types/api.generated.js').Routes['GET /api/v3/threads'];
export type ReadOptions = Parameters<typeof all>[1];

let threadThresholds: ThreadListPage['thresholds']|null = null;
let lastUnreadText: string|null = null;
let unreadLineNode: HTMLElement|null = null;

const list = createListGestures<ThreadRow>({
  read: (paths, options) => readThreads(paths, options as ReadOptions),
  markFilter: (filter) => $$('.chip', $('#thread-filters')).forEach((x) => x.classList.toggle('on', x.dataset.filter === filter)),
  markScope: (scope) => $$('.chip', scopeBar).forEach((x) => x.classList.toggle('on', x.dataset.scope === scope)),
  showScopes: (shared) => { scopeBar.hidden = !shared; },
  showError: (error) => { clear($('#thread-list')).appendChild(errorBox(error)); },
  draw: () => keepScroll($('#thread-list'), drawList),
  repaint: () => repaintThreadList(),
  clearSearch: () => { searchField.value = ''; },
  saveFold: (key, folded) => saveFold('fils', key, folded),
  openThread: () => openThread(),
});

$('#thread-filters').addEventListener('click', (ev: Event & {target: HTMLElement}) => {
  const c = (ev.target.closest('.chip') as HTMLElement|null);
  if (c) list.send({ type: 'filter_pressed', filter: c.dataset.filter || '' });
});

const scopeBar = h('div', { class: 'filters scope', id: 'thread-scope', hidden: true },
  ...[['tous', 'threads.scope_all'], ['perso', 'threads.scope_personal'], ['partages', 'threads.scope_shared']].map(([k, l]) =>
    h('button', { class: 'chip' + (k === 'tous' ? ' on' : ''), type: 'button',
      dataset: { scope: k }, text: tp(l) })));
$('#thread-filters').after(scopeBar);
scopeBar.addEventListener('click', (ev: Event & {target: HTMLElement}) => {
  const c = (ev.target.closest('.chip') as HTMLElement|null);
  if (c) list.send({ type: 'scope_pressed', scope: c.dataset.scope || '' });
});

const searchField = ($('#thread-search') as HTMLInputElement);
searchField.addEventListener('input', () => { list.send({ type: 'search_typed', text: searchField.value }); });
searchField.addEventListener('keydown', (ev) => {
  if (ev.key !== 'Escape') return;
  if (searchField.value) ev.preventDefault();
  list.send({ type: 'search_escaped', field: searchField.value });
});
function paintSearchTexts() {
  searchField.placeholder = tp('threads.search_ph');
  searchField.setAttribute('aria-label', tp('threads.search_label'));
}
paintSearchTexts();
addEventListener('odea:lang', paintSearchTexts);

function participantStrings(p: NonNullable<ThreadRow['participants']>[number]): string[] {
  const address = p.agent_type === HUMAN_TYPE ? p.handle : sessionAddress(p);
  return [doSessionName(p), address].map((x) => String(x || ''));
}

function searchActive() { return normalizeQuery(list.state.search) !== ''; }

function visibleThreads() { return filterThreads(list.state.items, list.state.search, participantStrings); }

(() => {
  const side = $('.thread-side', $('#view-threads'));
  const filters = $('#thread-filters');
  if (!side || !filters) return;
  const button = h('button', { class: 'btn primary small nf-button', type: 'button',
    text: tp('threads.new_btn'), title: tp('threads.new_title') });
  button.addEventListener('click', () => {
    openNewThread({ apres: () => { list.send({ type: 'thread_created' }); } });
  });
  const title = $('.section-title', side);
  if (title) title.after(h('div', { class: 'nf-row' }, button));
  else filters.before(button);
})();

export function loadThreads() {
  list.send({ type: 'screen_opened' });
}

export function openThread(previous: { prevView: string|null, prevThreadId: number|null }|null = null) {
  $('#threads-layout').classList.toggle('detail', threadId !== null);
  $$('.thread-item').forEach((b) => b.classList.toggle('sel', b.dataset.id === String(threadId)));
  if (threadId !== null) {
    const reload = shouldReloadMountedThread({
      mountedTid: $('#thread-main').dataset.tid,
      prevView: previous ? previous.prevView : null,
      prevThreadId: previous ? previous.prevThreadId : null,
      nextThreadId: threadId,
    });
    if (reload) {
      loadThread(threadId);
    } else {
      const anchor = anchorFromHash(location.hash);
      if (anchor) jumpToMessage(threadId, anchor);
    }
    return;
  }
  const first = $('#thread-list .thread-item');
  if (first && window.matchMedia('(min-width: 900px)').matches) {
    // replace=true so Back leaves /threads instead of bouncing back to /threads and reopening.
    navigate(`/threads/${first.dataset.id}`, true);
    return;
  }
  const main = $('#thread-main');
  delete main.dataset.tid;
  main.classList.remove('chargement');
  clear(main).appendChild(h('div', { class: 'empty threads-guest',
    text: tp(!first && list.state.filter === 'ouverts' && list.state.scope === 'tous' ? 'pt.no_thread' : 'threads.choose') }));
}

export function refreshThreads(opts?: unknown) {
  // shell/screens.ts passes tick options as unknown.
  list.send({ type: 'read_asked', options: opts });
}

// Coalesce stream signals: at most one read in flight, 5 s between two.
const threadListGate = createRereadGate({ run: () => list.send({ type: 'read_asked' }) });
afterAction('liste', (scope) => threadListGate.request(scope));
addEventListener('odea:context-filter', () => { list.send({ type: 'read_asked' }); });

function redrawThreadListSpaces() {
  if (!list.state.items.length) return;
  const column = $('#thread-list');
  const box = column && $('.fsecs', column);
  if (box) keepScroll(column, () => drawSections(box, visibleThreads()));
}
addEventListener('odea:spaces-loaded', redrawThreadListSpaces);
addEventListener('odea:lang', redrawThreadListSpaces);

function keepScroll(column: HTMLElement, draw: (column: HTMLElement) => void) {
  const scrolls = column.closest('.thread-side');
  const top = scrolls ? scrolls.scrollTop : 0;
  try { draw(column); } finally { if (scrolls) scrolls.scrollTop = top; }
}

function repaintThreadList() {
  if (list.state.items.length) keepScroll($('#thread-list'), paintList);
}

async function readThreads(paths: string[], opts?: ReadOptions) {
  const items: ThreadRow[] = [];
  let total = 0;
  let complete = true;
  const unread: unknown[] = [];
  for (const path of paths) {
    const r = await all(path, opts);
    items.push(...r.items);
    total += r.total != null ? r.total : r.items.length;
    complete = complete && r.complete;
    if (r.page && r.page.thresholds) threadThresholds = r.page.thresholds;
    for (const part of r.unread || []) if (!unread.includes(part)) unread.push(part);
  }
  return { items, total, complete, unread };
}

function drawList(column: HTMLElement) {
  const items = list.state.items;
  $('#threads-count').textContent = tn('threads.count', list.state.total);
  if (!items.length) {
    clear(column);
    const line = unreadListLine();
    if (line) column.appendChild(line);
    const msg: Record<string, string> = { ouverts: tp('threads.none_open'), clos: tp('threads.none_closed'), tous: tp('threads.none') };
    column.appendChild(h('div', { class: 'empty', text: msg[list.state.filter] || tp('threads.none') }));
    return;
  }
  setKnownThreads(items);
  paintList(column);
}

/** Show failed space-read notice so hidden threads are not mistaken for absent. */
function unreadListLine(): HTMLElement|null {
  const text = unreadSentence(list.state.unread as Parameters<typeof unreadSentence>[0]);
  if (text !== lastUnreadText) {
    lastUnreadText = text;
    unreadLineNode = text ? h('div', { class: 'error-line thread-list-unread', role: 'status', text }) : null;
  }
  return unreadLineNode;
}

function reconcileChildren(box: HTMLElement, desired: HTMLElement[]) {
  const keep = new Set(desired);
  for (const child of Array.from(box.children)) {
    if (!keep.has((child as HTMLElement))) child.remove();
  }
  for (let i = 0; i < desired.length; i++) {
    const node = desired[i];
    const current = box.children[i];
    if (current !== node) box.insertBefore(node, current || null);
  }
}

function paintList(column: HTMLElement) {
  const kept = visibleThreads();
  $('#threads-count').textContent = searchActive()
    ? tp('threads.count_match', { n: kept.length, total: list.state.items.length })
    : tn('threads.count', list.state.total);
  const line = unreadListLine();
  if (!kept.length) {
    clear(column);
    if (line) column.appendChild(line);
    if (!list.state.complete) column.appendChild(h('div', { class: 'faint', text: tp('fl.truncated') }));
    column.appendChild(h('div', { class: 'empty', text: tp('threads.none_match') }));
    return;
  }
  const existingBox = ($(':scope > .fsecs', column) as HTMLElement|null);
  for (const child of Array.from(column.children)) {
    if (child !== existingBox) child.remove();
  }
  const box = existingBox || h('div', { class: 'fsecs' });
  if (!existingBox) column.appendChild(box);
  if (!list.state.complete) column.insertBefore(h('div', { class: 'faint', text: tp('fl.truncated') }), box);
  if (line) column.insertBefore(line, column.firstChild);
  drawSections(box, kept);
}

function drawSections(box: HTMLElement, filteredItems: ThreadRow[]) {
  const lang = currentAppLanguage();
  const prevHeaders: Map<string, HTMLElement> = new Map();
  const prevRows: Map<string, HTMLElement> = new Map();
  for (const child of Array.from(box.children)) {
    const el = (child as HTMLElement);
    if (el.classList.contains('fsec') && el.dataset.sec) prevHeaders.set(el.dataset.sec, el);
    else if (el.classList.contains('thread-item') && el.dataset.id) prevRows.set(el.dataset.id, el);
  }
  const unreadById = new Map<number, boolean>();
  const isThreadUnread = (t: ThreadRow): boolean => {
    const cached = unreadById.get(t.id);
    if (cached !== undefined) return cached;
    const value = unreadThread(t.id, t);
    unreadById.set(t.id, value);
    return value;
  };
  const desired: HTMLElement[] = [];
  for (const s of shownSections(filteredItems, { search: list.state.search, nowMs: Date.now(), nameOf: participantStrings,
    takesPart: (t) => iTakePart((t as ThreadRow)),
    isUnread: (t) => isThreadUnread(t as ThreadRow),
    folded: (section) => foldedSection(section, 'fils'),
    filtered: true })) {
    const { folded } = s;
    const secSig = sectionHeaderRenderSig(s, folded, lang);
    const oldHead = prevHeaders.get(s.key);
    const head: HTMLElement = oldHead && oldHead.dataset.sig === secSig
      ? oldHead
      : (() => {
        const el = sectionHeader(s, 'fils', () => {}, { folded,
          press: () => { list.send({ type: 'section_pressed', key: s.key, folded }); } });
        el.dataset.sig = secSig;
        return el;
      })();
    desired.push(head);
    if (folded) continue;
    for (const raw of fileUnderAnnouncement(s.items)) {
      const t = (raw as ListedThread);
      const rendered = threadRowState(t, lang, isThreadUnread(t));
      const oldRow = prevRows.get(String(t.id));
      if (oldRow && oldRow.dataset.sig === rendered.sig) {
        oldRow.classList.toggle('sel', t.id === threadId);
        oldRow.classList.toggle('is-working', rendered.isWorking);
        oldRow.classList.toggle('is-bg-job', rendered.isBgJob);
        (oldRow as any).__participants = t.participants;
        (oldRow as any).__serverWorking = !!t.has_working_agent;
        (oldRow as any).__serverBgJob = rendered.bgInfo.active;
        (oldRow as any).__bgJobLabel = rendered.bgLabel;
        desired.push(oldRow);
      } else {
        const el = threadItem(t, rendered);
        el.dataset.sig = rendered.sig;
        desired.push(el);
      }
    }
  }
  reconcileChildren(box, desired);
}

function threadWhoLine(t: ThreadRow) {
  const shares = (t.participants || [])
    .map((p) => ({ repo: doSessionName(p), adr: p.agent_type === HUMAN_TYPE ? p.handle : sessionAddress(p),
      n: p.messages || 0 }))
    .sort((a, b) => b.n - a.n || a.repo.localeCompare(b.repo));
  const shown = shares.slice(0, 4).map((p) => p.repo);
  const more = shares.length - shown.length;
  return h('span', {
    class: 'twho',
    title: shares.map((p) => `${p.repo} (${p.adr}) · ${tn('fl.msgs', p.n)}`).join('\n') || undefined,
    text: shown.join(' · ') + (more > 0 ? ` · + ${more}` : ''),
  });
}

function mandateBadge(m: ThreadRow['mandate']|null) {
  const x = m && m.holder;
  if (!x) return null;
  return h('span', {
    class: 'mbadge',
    title: tp('fl.mandate_tip', { mode: m.mode, adr: sessionAddress(x) }),
    text: tp('fl.mandate_short', { nom: doSessionName(x) }),
  });
}

function chipJoin(t: ThreadRow) {
  if (t.state !== 'open') return null;
  if (iTakePart(t)) return null;
  const s = h('span', { class: 'tjoin', text: tp('fl.join'),
    title: tp('fl.join_tip') });
  s.addEventListener('click', async (ev: MouseEvent) => {
    ev.stopPropagation();
    if (s.classList.contains('err')) return;
    try {
      await api('POST', `/api/v3/ui/threads/${t.id}/join`);
    } catch (e) {
      if (errorStatus(e) !== 401) {
        s.classList.add('err');
        s.title = errorWhy(e) || tp('fl.join_refused');
        navigate(`/threads/${t.id}`);
      }
    }
  });
  return s;
}

/** Computed locally from server thresholds so thread-list does not pull network.ts into boot graph. */
function threadDiamondState(t: ThreadRow, thr: ThreadListPage['thresholds']|null): 'actif' | 'pause' | 'eteint' {
  const act = (thr && thr.thread_active_min != null) ? thr.thread_active_min * 60 : 1800;
  const idle = (thr && thr.thread_idle_min != null) ? thr.thread_idle_min * 60 : 21600;
  const d = parse(t.last_activity_at);
  const age = d ? Math.max(0, (now() - d.getTime()) / 1000) : null;
  return age === null ? 'eteint' : age <= act ? 'actif' : age <= idle ? 'pause' : 'eteint';
}

function threadDiamond(t: ThreadRow, state: 'actif' | 'pause' | 'eteint') {
  const LABEL = { actif: tp('net.th_active'), pause: tp('ss.paused'), eteint: tp('net.th_idle') };
  const closed = t.state !== 'open';
  return h('span', {
    class: 'dz ' + (state === 'eteint' ? '' : state) + (closed ? ' clos' : ''),
    'aria-hidden': 'true', title: `${LABEL[state]}${closed ? tp('net.th_closed_part') : ''}`
      + ` · ${tp('net.last_msg_ago', { ago: ago(t.last_activity_at) })}` });
}

function threadRowState(t: ListedThread, lang: string, isUnread: boolean) {
  const spaceBadge = spaceBadgeView(t, 'thread-list', currentSpaces());
  const isWorking = threadHasWorking(t.participants, t.id, !!t.has_working_agent);
  const bgInfo = threadBackgroundJobInfo(t);
  const liveBg = threadBackgroundJobState(t.id);
  const isBgJob = !isWorking && threadHasBackgroundJob(t.participants, t.id, bgInfo.active);
  const bgLabel = (liveBg ? backgroundJobLabel(liveBg) : bgInfo.label) || tp('act.thread_bg_job');
  const diamondState = threadDiamondState(t, threadThresholds);
  const ageText = t.state === 'open' ? ago(t.last_activity_at).replace(/^il y a | ago$/, '')
    : tp(t.state === 'archived' ? 'core.thread_archived' : 'core.thread_closed');
  const takesPart = iTakePart(t);
  const sig = threadItemRenderSig(t, {
    selected: t.id === threadId,
    unread: isUnread,
    working: isWorking,
    bgJob: isBgJob,
    bgLabel,
    diamondState,
    ageText,
    spaceLabel: spaceBadge ? `${spaceBadge.label}\0${spaceBadge.tooltip}` : '',
    takesPart,
    lang,
  });
  return { spaceBadge, isWorking, bgInfo, isBgJob, bgLabel, diamondState, ageText, isUnread, sig };
}

function threadItem(t: ListedThread, rendered: ReturnType<typeof threadRowState>) {
  const { spaceBadge, isWorking, bgInfo, isBgJob, bgLabel, diamondState, ageText, isUnread } = rendered;
  const n = tn('fl.msgs', t.messages_count || 0);
  const who = (t.participants || []).map((p) => doSessionName(p)).join(', ');
  const hasParticipants = (t.participants || []).length > 0;
  const el = h('button', {
    class: 'card thread-item' + (t.state !== 'open' ? ' clos' : '')
      + (t.dimmed ? ' attenue' : '')
      + (t.nested ? ' under' : '')
      + (brandOf(t) ? ` mark mq-${brandOf(t)}` : '')
      + (t.id === threadId ? ' sel' : '')
      + (isWorking ? ' is-working' : '')
      + (isBgJob ? ' is-bg-job' : ''),
    type: 'button', dataset: { id: String(t.id) },
    title: [`#${t.id} · ${n}`, who].filter(Boolean).join('\n'),
    onclick: () => { navigate(`/threads/${t.id}`); },
  },
    h('div', { class: 'tl1' },
      threadDiamond(t, diamondState),
      h('span', { class: 'th-bgjob', role: 'img', hidden: !isBgJob,
        'aria-label': bgLabel, title: bgLabel },
        h('i'), h('i'), h('i')),
      h('span', { class: 'tsubj', text: t.subject }),
      listClock(t.next_wakeup),
      scopePill(t) && h('span', { class: 'tscope', title: scopePill(t)?.title,
        text: (t.team && t.team.organization) || tr('threads.tag_team') }),
      isHidden(t) ? h('span', { class: 'tscope cache', text: '1-1',
        title: tp('fl.one_on_one_tip') }) : null,
      t.access === 'free' && accessLabel(t)
        ? h('span', { class: 'tscope cache acces', text: tr('threads.tag_open_access'), title: accessTooltip(t) }) : null,
      isUnread
        ? h('span', { class: 'nouveau', title: tp('fl.unread_tip') }) : null,
      pin(t.id, t),
      h('span', { class: 'tage', text: ageText })),
    waitingLine(t, 'tattente'),
    t.goal ? h('div', { class: 'tgoal', text: t.goal }) : null,
    spaceBadge ? h('div', { class: 'tspace-row', title: spaceBadge.tooltip },
      h('span', { class: 'tspace-dot', 'aria-hidden': 'true' }),
      h('span', { class: 'tspace-label', text: spaceBadge.label })) : null,
    h('div', { class: 'tmeta' },
      spaceBadge ? h('span', { class: 'tspace-meta-wrap', title: spaceBadge.tooltip },
        h('span', { class: 'tspace-meta', text: spaceBadge.label }),
        hasParticipants ? h('span', { class: 'tspace-sep', 'aria-hidden': 'true', text: '·' }) : null) : null,
      threadWhoLine(t),
      h('span', { class: 'tcount', text: n }),
      mandateBadge(t.mandate),
      chipJoin(t)));
  el.__participants = t.participants;
  el.__serverWorking = !!t.has_working_agent;
  el.__serverBgJob = bgInfo.active;
  el.__bgJobLabel = bgLabel;
  return el;
}
