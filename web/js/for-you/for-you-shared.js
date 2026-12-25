/*
 * Odea v2 — the user's interface, for-you-shared.js:
 * shared mutable view state, localStorage draft and "later" queue helpers, badge updater,
 * space corner badges, SVG line icons, toast helper, age formatters, and author headers
 * shared across the "For You" modules (`for-you.js`, `for-you-questions.js`,
 * `for-you-threads.js`, `for-you-stack.js`, `for-you-ops.js`, `for-you-governance.js`).
 *
 * Leaf module: never imports `for-you.js` or any sibling `for-you-*.js` module.
 */

import { $, $$, h, doSessionName, span, now } from '../core/core.js';
import { tp, tn } from '../i18n/i18n-pure.js';
import {
  ageMinute, cardHead, smallLine, forYouParts, disconnectionsTitle,
  unapprovedRepositoriesTitle, unapprovedRepositoriesHero,
  waitingQuestionCount,
} from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { deckEntries } from './for-you-deck-pure.js';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView } from '../core/context-filter-pure.js';

export const PT_STORE = 'odea.pt.'; // prefix of the drafts, followed by request_id
// outside the draft prefix (`ptCollect` does not see them)
const PT_LATER = 'odea.pt-tard'; // request_ids put "later", from oldest gesture to most recent
export const PHONE = window.matchMedia('(max-width: 640px)');

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */
/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {import('./for-you-sections-pure.js').ForYouThread} ForYouThread */
/** @typedef {NonNullable<ForYouThread['excerpts']>[number]} Excerpt */
/** @typedef {Parameters<typeof import('../core/formats-pure.js').formatHourMinute>[0]} Time */
/**
 * @typedef {{placeholder?: string, rows?: string, inThread?: boolean}} QuestionSettings
 */
/**
 * The functions for-you.js wires, so that the sub-modules never import it.
 * @typedef {object} ForYouCallbacks
 * @property {typeof import('./for-you.js').refreshForYou} refreshForYou
 * @property {(rid: number, doneKey?: string) => void} ptWithdrawnHere
 * @property {() => void} ptUpdateOnPlace
 * @property {(force: boolean) => void} redrawThreads
 * @property {typeof import('./for-you-questions.js').ptQuestion} ptQuestion
 * @property {typeof import('./for-you-post.js').ptPost} ptPost
 * @property {() => void} redraw draws the screen again, drafts kept
 * @property {() => void} stackDrawn the pile was redrawn
 * @property {(after: () => void) => void} travelPile
 * @property {typeof import('./for-you-frieze.js').followingRow} followingRow
 * @property {typeof import('./for-you-frieze.js').leaveFor} leaveFor
 */

export const ptState = {
  current: /** @type {number | null} */ (null), // request_id of the top card
  order: /** @type {number[]} */ ([]), // request_ids to decide, in the order of the displayed pile
  peek: /** @type {number | null} */ (null), // a question put later, shown while pointed at
  seq: 0,               // a more recent read cancels the rendering of the old one
  data: /** @type {ForYouData | null} */ (null), // last successful read
  readAt: /** @type {Date | null} */ (null), // when `data` was read
  stale: false,         // the Work / Personal filter changed since that read
  // last read error (the displayed data stays)
  err: /** @type {Parameters<typeof import('../core/core.js').errorBox>[0] | null} */ (null),
  seen: /** @type {Set<number>} */ (new Set()),      // request_ids already seen: the notification rings only once
  first: true,          // the next read does not notify (returning to the interface, filter change)
  // request_ids answered or closed here: no longer displayed in this session
  done: /** @type {Set<number | string>} */ (new Set()), // and the deck deliveries answered here
  sends: /** @type {Set<string>} */ (new Set()), // sends in progress
  inFlight: /** @type {Set<number>} */ (new Set()), // request_ids being sent: their drafts stay
  failed: /** @type {Map<number, import('./for-you-send-pure.js').Failed>} */ (new Map()),
  permSettled: /** @type {Set<string>} */ (new Set()),
  // displayed parts (forYouParts)
  sigRendered: /** @type {{top: string, threads: string} | null} */ (null),
  alertPills: /** @type {HTMLElement[]} */ ([]), // alert pills of the "Next up" row
  alertsInHero: false, // with nothing to decide, alerts fit in the header line
  expanded: /** @type {Set<number>} */ (new Set()), // request_ids unfolded (phones)
  multi: /** @type {Set<number>} */ (new Set()), // request_ids in "several choices"
  press: false,         // a finger or a mouse button is pressed on the view
  pressEnd: /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined),
  // request_id -> pending write of the draft
  timers: /** @type {Map<number, ReturnType<typeof setTimeout>>} */ (new Map()),
  // thread_id -> { sig, el }
  threadsEls: /** @type {Map<number, {sig: string, el: HTMLElement}>} */ (new Map()),
  // wired by for-you.js (filled at load, before any use) to avoid cyclic imports
  callbacks: /** @type {ForYouCallbacks} */ ({}),
};

export const ptDone = ptState.done;

/**
 * Space badge for scoped "For You" cards (3B): resolved label or dashed "Tous"/"All".
 * @param {{spaces?: string[] | null, all_spaces?: boolean}} item
 */
export function forYouSpaceBadge(item) {
  const badge = spaceBadgeView(item, 'for-you', currentSpaces());
  if (!badge) return null;
  return h('span', {
    class: 'pt-space-badge' + (badge.isAll ? ' is-all' : ''),
    title: badge.tooltip,
    dataset: {
      spaceKeys: Array.isArray(item.spaces) ? item.spaces.join(',') : '',
      allSpaces: item.all_spaces === true ? '1' : '',
    },
    text: badge.label,
  });
}

/**
 * Top-right corner group (3B): space badge right before the card's age/status node.
 * @param {Parameters<typeof forYouSpaceBadge>[0]} item
 * @param {Node | null} trailing
 */
export function forYouCorner(item, trailing) {
  const badge = forYouSpaceBadge(item);
  if (!badge) return trailing;
  return h('span', { class: 'pt-corner' }, badge, trailing);
}

/** @param {number} id */
function doPtKey(id) { return PT_STORE + id; }

/** @typedef {{o?: number[], t?: string}} Draft the checked options and the typed text */

/**
 * @param {number} id
 * @returns {Draft | null}
 */
export function ptReadDraft(id) {
  try { return JSON.parse(localStorage.getItem(doPtKey(id)) || 'null'); } catch (e) { return null; }
}

/**
 * @param {number} id
 * @param {Draft} d
 */
function ptWriteDraft(id, d) {
  try { localStorage.setItem(doPtKey(id), JSON.stringify(d)); } catch (e) { /* refused: the draft lives in memory */ }
}

/**
 * @param {number} id
 */
export function ptEraseDraft(id) {
  try { localStorage.removeItem(doPtKey(id)); } catch (e) { /* same */ }
}

export function readLater() {
  try {
    const v = JSON.parse(localStorage.getItem(PT_LATER) || '[]');
    return Array.isArray(v) ? v.filter(Number.isFinite) : [];
  } catch (e) { return []; }
}

/**
 * @param {number[]} ids
 */
export function writeLater(ids) {
  try {
    if (ids.length) localStorage.setItem(PT_LATER, JSON.stringify(ids));
    else localStorage.removeItem(PT_LATER);
  } catch (e) { /* refused: the pile forgets "later" at reload */ }
}

/**
 * The state of a question as written in the DOM -> draft (key removed if everything is
 * empty: an unchecked box and an empty text leave no trace).
 * @param {number} rid
 * @param {HTMLElement} qEl
 */
export function ptSave(rid, qEl) {
  const o = $$('.pt-opt input', qEl).map((b, i) => (b.checked ? i : -1)).filter((i) => i >= 0);
  const tVal = $('.pt-text', qEl).value;
  if (o.length || tVal) ptWriteDraft(rid, { o, t: tVal });
  else ptEraseDraft(rid);
  delete qEl.dataset.dirty;
  const tm = ptState.timers.get(rid);
  if (tm) { clearTimeout(tm); ptState.timers.delete(rid); }
}

/**
 * Typing marks the question "dirty": the refresh does not rewrite underneath; the draft
 * leaves after a short rest (and on change).
 * @param {number} rid
 * @param {HTMLElement} qEl
 */
export function ptKey(rid, qEl) {
  qEl.dataset.dirty = '1';
  clearTimeout(ptState.timers.get(rid));
  ptState.timers.set(rid, setTimeout(() => ptSave(rid, qEl), 200));
}

/**
 * The questions still open according to the last read and the sends from here: the local
 * badge, between two server reads.
 */
export function ptRemaining() {
  return waitingQuestionCount(ptState.data && ptState.data.questions, ptState.done);
}

/**
 * What the view displays, in two parts (`haut`, `fils`), without ages, without badge (it
 * lives in the tab) and without error (shown in place); a question answered here no longer
 * counts.
 */
export function ptParts() {
  return forYouParts(ptState.data, ptState.done);
}

/**
 * Badge of the "For You" tab and page title.
 * @param {number} n
 */
export function updateForYouBadge(n) {
  const count = Math.max(0, Number(n) || 0);
  $$('[data-qt-badge]').forEach((b) => {
    if (b.textContent !== String(count)) b.textContent = String(count);
    if (b.hidden !== (count === 0)) b.hidden = count === 0;
    if (b.hasAttribute('title')) b.removeAttribute('title');
    if (!count) { if (b.hasAttribute('aria-label')) b.removeAttribute('aria-label'); }
    else if (b.getAttribute('aria-label') !== String(count)) b.setAttribute('aria-label', String(count));
  });
  const pageTitle = count ? tp('pt.doc_title', { n: count }) : 'Odea';
  if (document.title !== pageTitle) document.title = pageTitle;
}

const NS_SVG = 'http://www.w3.org/2000/svg';
/** @type {Record<string, [string, Record<string, number | string>][]>} */
const ICONS = {
  tard: [['circle', { cx: 12, cy: 13, r: 8 }], ['path', { d: 'M12 9v4l2.5 2M9 2h6' }]],
  fil: [['path', { d: 'M5 5h14v10H9l-4 4z' }]],
  suiv: [['path', { d: 'M12 19V5M6 11l6-6 6 6' }]],
  coche: [['path', { d: 'm5 12 5 5 9-10' }]],
  // the bell of "Remind me"
  rappel: [['path', { d: 'M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9' }], ['path', { d: 'M13.7 21a2 2 0 0 1-3.4 0' }]],
  // the alert as a line icon (instead of the ⚠ character, read as an emoji)
  alerte: [['path', { d: 'M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z' }],
    ['path', { d: 'M12 9v4' }], ['path', { d: 'M12 17h.01' }]],
};

/**
 * @param {keyof typeof ICONS} name
 */
export function doIcon(name) {
  const svg = document.createElementNS(NS_SVG, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', 'pt-icon');
  svg.setAttribute('aria-hidden', 'true');
  for (const [tag, attrs] of ICONS[name]) {
    const el = document.createElementNS(NS_SVG, tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v));
    svg.appendChild(el);
  }
  return svg;
}

/**
 * @param {string} text
 */
export function showForYouToast(text) {
  for (const x of document.querySelectorAll('.copy-notice')) x.remove();
  const el = h('div', { class: 'copy-notice', role: 'status', text });
  document.body.appendChild(el);
  setTimeout(() => el.remove(), 2600);
}

/**
 * @param {Parameters<typeof doSessionName>[0]} x
 */
export function measuredSessionName(x) {
  return doSessionName(x);   // a single name, everywhere
}

/**
 * The age of a question: in whole minutes, from the timestamp to the server clock (the
 * server `age_min` is no longer sent, it prevented the 304 of the poll); else "—".
 * @param {Pick<Question, 'created_at'>} q
 */
export function ageQuestion(q) {
  const m = ageMinute(q.created_at, now());
  return m != null ? t('time.ago', { span: span(m * 60) }) : '—';
}

/**
 * the age on a card, short ("3 min")
 * @param {Pick<Question, 'created_at'>} q
 */
export function shortAge(q) {
  const m = ageMinute(q.created_at, now());
  return m != null ? span(m * 60) : '—';
}

/**
 * The age of a thread excerpt, at the top of a card ("· 12 min ago").
 * @param {Excerpt} e
 */
export function excerptAge(e) {
  const m = ageMinute(e.created_at, now());
  return m != null ? ` · ${t('time.ago', { span: span(m * 60) })}` : '';
}

/**
 * The access alerts the badge counts (sign-ins from a new address, changed sign-in methods,
 * machines to enroll).
 */
function accessAlerts() {
  const d = /** @type {Partial<ForYouData>} */ (ptState.data || {});
  return (d.new_logins || []).length + (d.factor_changes || []).length
    + (d.enrollments || []).length;
}

/**
 * The set goal of a thread (or null) from the last read.
 * @param {number} tid
 */
export function goalOf(tid) {
  const f = ((ptState.data && ptState.data.threads) || []).find((x) => x.thread_id === tid);
  return (f && f.goal) || null;
}

/**
 * The thread tooltip of a card: open it, and its goal if set.
 * @param {number} tid
 */
export function threadBut(tid) {
  const goal = goalOf(tid);
  return goal ? tp('pt.open_thread_goal', { but: goal }) : tp('pt.open_thread');
}

/**
 * At the top of a card, the session name highlighted then the repository; the full address
 * in a tooltip.
 * @param {string | null | undefined} name
 * @param {Parameters<typeof cardHead>[1]} a
 * @param {string} [title]
 */
export function authorHeader(name, a, title) {
  const head = cardHead(name, a);
  return h('div', { class: 'pt-qauthor', title: title || '' },
    h('span', { class: 'pt-qauthor-name', text: head.name }),
    head.repo ? h('span', { class: 'pt-qauthor-repo', text: head.repo }) : null);
}

/**
 * Under the name, the address `agent@machine#code` and the repository in small.
 * @param {Parameters<typeof smallLine>[0]} a
 */
export function authorSmall(a) {
  const txt = smallLine(a);
  return txt ? h('div', { class: 'pt-qaddr', text: txt }) : null;
}

/**
 * @param {Question} q
 */
export function questionAuthor(q) {
  return {
    handle: q.author_external ? null : q.author_handle,
    name: q.author_external ? q.author_handle : undefined,
    agent_type: q.author_agent_type,
    session_code: q.author_session_code,
    session_role: q.author_session_role,
    external: !!q.author_external,
    public_name_source: q.author_public_name_source,
    owner_display_name: q.author_owner_display_name,
    ref: q.author_ref,
  };
}

/**
 * @param {Question} q
 */
export function doQuestionAuthor(q) {
  if (!q.author_handle && !q.author_external) return tp('pt.an_agent');
  return doSessionName(questionAuthor(q));   // a single name, everywhere
}

/**
 * The author of a "For You" excerpt, for `sessionName`.
 * @param {Excerpt} e
 */
export function excerptAuthor(e) {
  return {
    handle: e.external ? null : e.author,
    name: e.external ? e.author : undefined,
    agent_type: e.author_type,
    session_code: e.author_session_code,
    session_role: e.author_session_role,
    external: !!e.external,
    public_name_source: e.public_name_source,
    // The repository of the author session ("repository · code" while it has no role);
    // absent from an older server: the code alone.
    repo: e.external ? null : e.author_repo,
  };
}

/**
 * The title of "For You": decisions first; without a decision, decks to decide, sessions to
 * compact; else "Nothing is waiting for you".
 * @param {number} nq
 * @param {number} nc
 * @param {number} not
 * @param {number} [notAvailable]
 * @param {number} [np]
 * @param {Parameters<typeof disconnectionsTitle>[0]} [deco]
 * @param {number} [npa]
 * @param {number} [npi]
 * @param {number} [ngp]
 * @param {number} [nur]
 */
export function forYouTitle(nq, nc, not, notAvailable = 0, np = 0, deco = [], npa = 0, npi = 0, ngp = 0, nur = 0, nlc = 0) {
  if (npi) return npi === 1 ? t('pt.pending_invite_one') : t('pt.pending_invite_many', { n: npi });
  if (ngp) return ngp === 1 ? t('pt.gw_prop_one') : t('pt.gw_prop_many', { n: ngp });
  if (nur) return unapprovedRepositoriesTitle(nur);
  if (nq) return nq === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n: nq });
  if (deco.length) return disconnectionsTitle(deco);
  if (np) return np === 1 ? t('pt.one_perm') : t('pt.n_perms', { n: np });
  if (nlc) return tn('consent.n_waiting', nlc);
  if (notAvailable) return t('pt.n_decks', { n: notAvailable });
  if (npa) return t('pt.n_project_alerts', { n: npa });
  if (nc) return t('pt.n_compact', { n: nc });
  if (not) return t('pt.n_join', { n: not });
  const nx = accessAlerts();
  if (nx) return nx === 1 ? t('pt.one_alert') : t('pt.n_alerts', { n: nx });
  return t('pt.nothing');
}

/** who is waiting, in one sentence, under the title */
function forYouContext() {
  const qs = ((ptState.data && ptState.data.questions) || []).filter((q) => !ptState.done.has(q.request_id));
  /** @type {string[]} */
  const names = [];
  const deckAuthors = deckEntries(ptState.data).map((e) => e.deck.author);
  for (const n of [...qs.map(doQuestionAuthor), ...deckAuthors]) if (n && !names.includes(n)) names.push(n);
  if (!names.length) return '';
  const list = names.length === 1 ? names[0]
    : names.length === 2 ? `${names[0]}${t('pt.and')}${names[1]}`
      : `${names.slice(0, 2).join(', ')}${t('pt.and')}${names.length === 3 ? names[2] : tp('pt.n_others', { n: names.length - 2 })}`;
  return t(names.length > 1 ? 'pt.await_many' : 'pt.await_one', { liste: list });
}

/**
 * The sentence of the header line: who is waiting when a decision is there; with nothing to
 * decide, what the page is for; the things to type yourself already have their title.
 * @param {number} nq
 * @param {number} nc
 * @param {number} not
 * @param {number} [notAvailable]
 * @param {number} [np]
 * @param {Parameters<typeof disconnectionsTitle>[0]} [deco]
 * @param {number} [npa]
 * @param {number} [npi]
 * @param {number} [ngp]
 * @param {number} [nur]
 */
export function heroSentence(nq, nc, not, notAvailable = 0, np = 0, deco = [], npa = 0, npi = 0, ngp = 0, nur = 0, nlc = 0) {
  if (npi) return t('pt.hero_pending_invite');
  if (ngp) return t('pt.hero_gw_prop');
  if (nur) return unapprovedRepositoriesHero();
  if (nq) return forYouContext();
  if (deco.length) return t('pt.hero_deco');
  if (np) return t('pt.hero_perm');
  if (nlc) return t('pt.hero_consent');
  if (notAvailable) return t('pt.hero_deck');
  if (npa) return t('pt.hero_project_alert');
  if (!nc && !not) return accessAlerts() ? t('pt.hero_alert') : t('pt.hero_empty');
  return '';
}
