
import { $, $$, sessionAddress, ago, all, api, afterAction, clear, errorBox, h, navigate, HUMAN_TYPE, doSessionName, parse, now } from '../core/core.js';
import { createRereadGate } from '../core/change-pure.js';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.js';
import { threadId } from '../shell/state.js';
import { sectionHeader, unreadThread, iTakePart, waitingLine, loadThread, jumpToMessage, scopePill, pin,
  foldedSection } from './thread.js';
import { anchorFromHash } from '../core/anchor-pure.js';
import { openNewThread } from '../participants/participants.ts';
import { accessLabel, accessTooltip } from './access-pure.js';
import { isHidden, fileUnderAnnouncement } from './one-to-one-thread-pure.js';
import { classifyThreads, brandOf, sectionHeaderRenderSig, threadItemRenderSig } from './thread-sections-pure.js';
import { filterThreads, normalizeQuery } from './thread-filter-pure.js';
import { shouldReloadMountedThread } from './thread-mount-pure.js';
import { missedTick } from '../core/core-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { listClock } from '../wakeups/wakeups-display.ts';
import { threadHasWorking, threadHasBackgroundJob, threadBackgroundJobState, setKnownThreads } from '../activity/activity.ts';
import { backgroundJobLabel, threadBackgroundJobInfo } from '../activity/activity-threads-pure.ts';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView } from '../core/context-filter-pure.js';

/** @typedef {import('./thread-prefs.js').ThreadRow} ThreadRow */
/** @typedef {ThreadRow & {nested?: boolean}} ListedThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').Routes['GET /api/v3/threads']} ThreadListPage */
/** @typedef {Parameters<typeof all>[1]} ReadOptions */

let threadFilter = 'ouverts';
let scopeFilter = 'tous';
/** @type {ThreadListPage['thresholds']|null} */
let threadThresholds = null;
/** @type {ThreadRow[]} */
let itemsLast = [];
let searchText = '';
let lastRead = { total: 0, complete: true };
/** @type {any[]} */
let listUnread = [];
/** @type {string|null} */
let lastUnreadText = null;
/** @type {HTMLElement|null} */
let unreadLineNode = null;

$('#thread-filters').addEventListener('click', (/** @type {Event & {target: HTMLElement}} */ ev) => {
  const c = /** @type {HTMLElement|null} */ (ev.target.closest('.chip'));
  if (!c || c.dataset.filter === threadFilter) return;
  threadFilter = c.dataset.filter || '';
  $$('.chip', $('#thread-filters')).forEach((x) => x.classList.toggle('on', x === c));
  loadThreadList().then(() => openThread());
});

const scopeBar = h('div', { class: 'filters scope', id: 'thread-scope', hidden: true },
  ...[['tous', 'threads.scope_all'], ['perso', 'threads.scope_personal'], ['partages', 'threads.scope_shared']].map(([k, l]) =>
    h('button', { class: 'chip' + (k === scopeFilter ? ' on' : ''), type: 'button',
      dataset: { scope: k }, text: tp(l) })));
$('#thread-filters').after(scopeBar);
scopeBar.addEventListener('click', (/** @type {Event & {target: HTMLElement}} */ ev) => {
  const c = /** @type {HTMLElement|null} */ (ev.target.closest('.chip'));
  if (!c || c.dataset.scope === scopeFilter) return;
  scopeFilter = c.dataset.scope || '';
  $$('.chip', scopeBar).forEach((x) => x.classList.toggle('on', x === c));
  loadThreadList().then(() => openThread());
});

const searchField = /** @type {HTMLInputElement} */ ($('#thread-search'));
searchField.addEventListener('input', () => { searchText = searchField.value; repaintThreadList(); });
searchField.addEventListener('keydown', (ev) => {
  if (ev.key !== 'Escape' || !searchField.value) return;
  ev.preventDefault();
  searchField.value = '';
  searchText = '';
  repaintThreadList();
});
function paintSearchTexts() {
  searchField.placeholder = tp('threads.search_ph');
  searchField.setAttribute('aria-label', tp('threads.search_label'));
}
paintSearchTexts();
addEventListener('odea:lang', paintSearchTexts);

/**
 * @param {NonNullable<ThreadRow['participants']>[number]} p
 * @returns {string[]}
 */
function participantStrings(p) {
  const address = p.agent_type === HUMAN_TYPE ? p.handle : sessionAddress(p);
  return [doSessionName(p), address].map((x) => String(x || ''));
}

function searchActive() { return normalizeQuery(searchText) !== ''; }

function visibleThreads() { return filterThreads(itemsLast, searchText, participantStrings); }

/**
 * @template {{scope?: string}} T
 * @param {T[]} items
 * @param {string} filter
 * @returns {T[]}
 */
export function byScope(items, filter) {
  if (filter === 'perso') return items.filter((t) => t.scope !== 'team');
  if (filter === 'partages') return items.filter((t) => t.scope === 'team');
  return items;
}

(() => {
  const side = $('.thread-side', $('#view-threads'));
  const filters = $('#thread-filters');
  if (!side || !filters) return;
  const button = h('button', { class: 'btn primary small nf-button', type: 'button',
    text: tp('threads.new_btn'), title: tp('threads.new_title') });
  button.addEventListener('click', () => {
    openNewThread({
      apres: () => {
        if (threadFilter !== 'ouverts' && threadFilter !== 'tous') {
          threadFilter = 'ouverts';
          $$('.chip', filters).forEach((x) => x.classList.toggle('on', x.dataset.filter === 'ouverts'));
        }
      },
    });
  });
  const title = $('.section-title', side);
  if (title) title.after(h('div', { class: 'nf-row' }, button));
  else filters.before(button);
})();

export function loadThreads() {
  loadThreadList().then(() => openThread());
}

/** @param {{ prevView: string|null, prevThreadId: number|null }|null} [previous] */
export function openThread(previous = null) {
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
    text: tp(!first && threadFilter === 'ouverts' && scopeFilter === 'tous' ? 'pt.no_thread' : 'threads.choose') }));
}

/**
 * @param {unknown} [opts]
 */
export function refreshThreads(opts) {
  // shell/screens.js passes tick options as unknown.
  loadThreadList(/** @type {ReadOptions} */ (opts));
}

// Coalesce stream signals (agora#94): at most one read in flight, 5 s between two.
const threadListGate = createRereadGate({ run: () => loadThreadList() });
afterAction('liste', (scope) => threadListGate.request(scope));
addEventListener('odea:context-filter', () => { loadThreadList(); });

function redrawThreadListSpaces() {
  if (!itemsLast.length) return;
  const list = $('#thread-list');
  const box = list && $('.fsecs', list);
  if (!box) return;
  const scrolls = list.closest('.thread-side');
  const top = scrolls ? scrolls.scrollTop : 0;
  try { drawSections(box, visibleThreads()); } finally { if (scrolls) scrolls.scrollTop = top; }
}
addEventListener('odea:spaces-loaded', redrawThreadListSpaces);
addEventListener('odea:lang', redrawThreadListSpaces);

function repaintThreadList() {
  if (!itemsLast.length) return;
  const list = $('#thread-list');
  const scrolls = list.closest('.thread-side');
  const top = scrolls ? scrolls.scrollTop : 0;
  try { paintList(list); } finally { if (scrolls) scrolls.scrollTop = top; }
}

function threadFilterPaths() {
  if (threadFilter === 'ouverts') return ['/api/v3/threads?state=open'];
  if (threadFilter === 'clos') return ['/api/v3/threads?state=closed', '/api/v3/threads?state=archived'];
  return ['/api/v3/threads'];
}

let seqList = 0;

/** @param {ReadOptions} [opts] */
async function loadThreadList(opts) {
  const list = $('#thread-list');
  const seq = ++seqList;
  /** @type {ThreadRow[]} */
  let items = [];
  let total = 0;
  let complete = true;
  /** @type {any[]} */
  const unread = [];
  try {
    for (const path of threadFilterPaths()) {
      const r = await all(path, opts);
      items.push(...r.items);
      total += r.total != null ? r.total : r.items.length;
      complete = complete && r.complete;
      if (r.page && r.page.thresholds) threadThresholds = r.page.thresholds;
      for (const part of r.unread || []) if (!unread.includes(part)) unread.push(part);
    }
  } catch (e) {
    if (missedTick(e)) return;
    if (e.status !== 401 && seq === seqList) clear(list).appendChild(errorBox(e));
    return;
  }
  // Race guard: a read started before an action would render the previous state.
  if (seq !== seqList) return;
  listUnread = unread;
  items.sort((a, b) => String(b.last_activity_at || '').localeCompare(String(a.last_activity_at || ''))
    || b.id - a.id);
  const scrolls = list.closest('.thread-side');
  const top = scrolls ? scrolls.scrollTop : 0;
  try { drawList(list, items, total, complete); } finally { if (scrolls) scrolls.scrollTop = top; }
}

/**
 * @param {HTMLElement} list
 * @param {ThreadRow[]} items
 * @param {number} total
 * @param {boolean} complete
 */
function drawList(list, items, total, complete) {
  lastRead = { total, complete };
  // Work/Personal context filter is applied server-side via api().
  $('#threads-count').textContent = tn('threads.count', total);
  const shares = items.some((t) => t.scope === 'team');
  scopeBar.hidden = !shares;
  if (!shares && scopeFilter !== 'tous') {
    scopeFilter = 'tous';
    $$('.chip', scopeBar).forEach((x) => x.classList.toggle('on', x.dataset.scope === 'tous'));
  }
  items = byScope(items, scopeFilter);
  itemsLast = items;
  if (!items.length) {
    clear(list);
    const line = unreadListLine();
    if (line) list.appendChild(line);
    /** @type {Record<string, string>} */
    const msg = { ouverts: tp('threads.none_open'), clos: tp('threads.none_closed'), tous: tp('threads.none') };
    list.appendChild(h('div', { class: 'empty', text: msg[threadFilter] || tp('threads.none') }));
    return;
  }
  setKnownThreads(items);
  paintList(list);
}

/**
 * Show failed space-read notice so hidden threads are not mistaken for absent.
 * @returns {HTMLElement|null}
 */
function unreadListLine() {
  const text = unreadSentence(listUnread);
  if (text !== lastUnreadText) {
    lastUnreadText = text;
    unreadLineNode = text ? h('div', { class: 'error-line thread-list-unread', role: 'status', text }) : null;
  }
  return unreadLineNode;
}

/**
 * @param {HTMLElement} box
 * @param {HTMLElement[]} desired
 */
function reconcileChildren(box, desired) {
  const keep = new Set(desired);
  for (const child of Array.from(box.children)) {
    if (!keep.has(/** @type {HTMLElement} */ (child))) child.remove();
  }
  for (let i = 0; i < desired.length; i++) {
    const node = desired[i];
    const current = box.children[i];
    if (current !== node) box.insertBefore(node, current || null);
  }
}

/** @param {HTMLElement} list */
function paintList(list) {
  const kept = visibleThreads();
  $('#threads-count').textContent = searchActive()
    ? tp('threads.count_match', { n: kept.length, total: itemsLast.length })
    : tn('threads.count', lastRead.total);
  const line = unreadListLine();
  if (!kept.length) {
    clear(list);
    if (line) list.appendChild(line);
    if (!lastRead.complete) list.appendChild(h('div', { class: 'faint', text: tp('fl.truncated') }));
    list.appendChild(h('div', { class: 'empty', text: tp('threads.none_match') }));
    return;
  }
  const existingBox = /** @type {HTMLElement|null} */ ($(':scope > .fsecs', list));
  for (const child of Array.from(list.children)) {
    if (child !== existingBox) child.remove();
  }
  const box = existingBox || h('div', { class: 'fsecs' });
  if (!existingBox) list.appendChild(box);
  if (!lastRead.complete) list.insertBefore(h('div', { class: 'faint', text: tp('fl.truncated') }), box);
  if (line) list.insertBefore(line, list.firstChild);
  drawSections(box, kept);
}

/**
 * @param {HTMLElement} box
 * @param {ThreadRow[]} items
 */
function drawSections(box, items) {
  const filtering = searchActive();
  const lang = currentAppLanguage();
  /** @type {Map<string, HTMLElement>} */
  const prevHeaders = new Map();
  /** @type {Map<string, HTMLElement>} */
  const prevRows = new Map();
  for (const child of Array.from(box.children)) {
    const el = /** @type {HTMLElement} */ (child);
    if (el.classList.contains('fsec') && el.dataset.sec) prevHeaders.set(el.dataset.sec, el);
    else if (el.classList.contains('thread-item') && el.dataset.id) prevRows.set(el.dataset.id, el);
  }
  /** @type {HTMLElement[]} */
  const desired = [];
  for (const s of classifyThreads(items, { nowMs: Date.now(),
    takesPart: (t) => iTakePart(/** @type {ThreadRow} */ (t)),
    isUnread: (t) => unreadThread(/** @type {ThreadRow} */ (t).id, t) })) {
    if (filtering && !(s.items && s.items.length)) continue;
    const folded = !filtering && foldedSection(s, 'fils');
    const secSig = sectionHeaderRenderSig(s, folded, lang);
    const oldHead = prevHeaders.get(s.key);
    /** @type {HTMLElement} */
    const head = oldHead && oldHead.dataset.sig === secSig
      ? oldHead
      : (() => {
        const el = sectionHeader(s, 'fils', () => drawSections(box, visibleThreads()));
        el.dataset.sig = secSig;
        return el;
      })();
    desired.push(head);
    if (folded) continue;
    for (const raw of fileUnderAnnouncement(s.items)) {
      const t = /** @type {ListedThread} */ (raw);
      const rendered = threadRowState(t, lang);
      const oldRow = prevRows.get(String(t.id));
      if (oldRow && oldRow.dataset.sig === rendered.sig) {
        oldRow.classList.toggle('sel', t.id === threadId);
        oldRow.classList.toggle('is-working', rendered.isWorking);
        oldRow.classList.toggle('is-bg-job', rendered.isBgJob);
        /** @type {any} */ (oldRow).__participants = t.participants;
        /** @type {any} */ (oldRow).__serverWorking = !!t.has_working_agent;
        /** @type {any} */ (oldRow).__serverBgJob = rendered.bgInfo.active;
        /** @type {any} */ (oldRow).__bgJobLabel = rendered.bgLabel;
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

/**
 * @param {ThreadRow} t
 */
function threadWhoLine(t) {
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

/**
 * @param {ThreadRow['mandate']|null} m
 */
function mandateBadge(m) {
  const x = m && m.holder;
  if (!x) return null;
  return h('span', {
    class: 'mbadge',
    title: tp('fl.mandate_tip', { mode: m.mode, adr: sessionAddress(x) }),
    text: tp('fl.mandate_short', { nom: doSessionName(x) }),
  });
}

/**
 * @param {ThreadRow} t
 */
function chipJoin(t) {
  if (t.state !== 'open') return null;
  if (iTakePart(t)) return null;
  const s = h('span', { class: 'tjoin', text: tp('fl.join'),
    title: tp('fl.join_tip') });
  s.addEventListener('click', async (/** @type {MouseEvent} */ ev) => {
    ev.stopPropagation();
    if (s.classList.contains('err')) return;
    try {
      await api('POST', `/api/v3/ui/threads/${t.id}/join`);
    } catch (e) {
      if (e.status !== 401) {
        s.classList.add('err');
        s.title = (e.body && e.body.why) || tp('fl.join_refused');
        navigate(`/threads/${t.id}`);
      }
    }
  });
  return s;
}

/**
 * Computed locally from server thresholds so thread-list does not pull network.js into boot graph.
 * @param {ThreadRow} t
 * @param {ThreadListPage['thresholds']|null} thr
 * @returns {'actif' | 'pause' | 'eteint'}
 */
function threadDiamondState(t, thr) {
  const act = (thr && thr.thread_active_min != null) ? thr.thread_active_min * 60 : 1800;
  const idle = (thr && thr.thread_idle_min != null) ? thr.thread_idle_min * 60 : 21600;
  const d = parse(t.last_activity_at);
  const age = d ? Math.max(0, (now() - d.getTime()) / 1000) : null;
  return age === null ? 'eteint' : age <= act ? 'actif' : age <= idle ? 'pause' : 'eteint';
}

/**
 * @param {ThreadRow} t
 * @param {'actif' | 'pause' | 'eteint'} state
 */
function threadDiamond(t, state) {
  const LABEL = { actif: tp('net.th_active'), pause: tp('ss.paused'), eteint: tp('net.th_idle') };
  const closed = t.state !== 'open';
  return h('span', {
    class: 'dz ' + (state === 'eteint' ? '' : state) + (closed ? ' clos' : ''),
    'aria-hidden': 'true', title: `${LABEL[state]}${closed ? tp('net.th_closed_part') : ''}`
      + ` · ${tp('net.last_msg_ago', { ago: ago(t.last_activity_at) })}` });
}

/**
 * @param {ListedThread} t
 * @param {string} lang
 */
function threadRowState(t, lang) {
  const spaceBadge = spaceBadgeView(t, 'thread-list', currentSpaces());
  // activity/ types threadId from null until that folder is typed.
  const threadKeyId = /** @type {null} */ (/** @type {unknown} */ (t.id));
  const isWorking = threadHasWorking(t.participants, threadKeyId, !!t.has_working_agent);
  const bgInfo = threadBackgroundJobInfo(t);
  const liveBg = threadBackgroundJobState(t.id);
  const isBgJob = !isWorking && threadHasBackgroundJob(t.participants, threadKeyId, bgInfo.active);
  const bgLabel = (liveBg ? backgroundJobLabel(liveBg) : bgInfo.label) || tp('act.thread_bg_job');
  const diamondState = threadDiamondState(t, threadThresholds);
  const ageText = t.state === 'open' ? ago(t.last_activity_at).replace(/^il y a | ago$/, '')
    : tp(t.state === 'archived' ? 'core.thread_archived' : 'core.thread_closed');
  const isUnread = unreadThread(t.id, t);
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

/**
 * @param {ListedThread} t
 * @param {ReturnType<typeof threadRowState>} rendered
 */
function threadItem(t, rendered) {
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
