
import { $, $$, h, doSessionName, span, now } from '../core/core.js';
import { tp, tn } from '../i18n/i18n-pure.js';
import {
  ageMinute, cardHead, smallLine, forYouParts, forYouTopSignature, forYouThreadsSignature,
  disconnectionsTitle, unapprovedRepositoriesTitle, unapprovedRepositoriesHero,
  waitingQuestionCount,
} from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { deckEntries } from './for-you-deck-pure.js';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView } from '../core/context-filter-pure.js';

export const PT_STORE = 'odea.pt.';
// ptCollect only sweeps PT_STORE; PT_LATER stays outside that prefix.
const PT_LATER = 'odea.pt-tard';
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
 * @typedef {{ answer_options?: number[], answer_text?: string, answered_at?: string,
 *   answered_by_name?: string, withdrawn_at?: string, withdrawn_by?: 'author' | 'reader' }} QuestionSettlement
 */
/**
 * @typedef {object} ForYouCallbacks
 * @property {typeof import('./for-you.js').refreshForYou} refreshForYou
 * @property {(rid: number, doneKey?: number | string, settlement?: QuestionSettlement | null) => void} ptWithdrawnHere
 * @property {() => void} ptUpdateOnPlace
 * @property {(force: boolean) => void} redrawThreads
 * @property {typeof import('./for-you-questions.js').ptQuestion} ptQuestion
 * @property {typeof import('./for-you-post.js').ptPost} ptPost
 * @property {() => void} redraw
 * @property {() => void} stackDrawn
 * @property {(after: () => void) => void} travelPile
 * @property {(step: -1 | 1) => void} [stepPile]
 * @property {typeof import('./for-you-frieze.js').followingRow} followingRow
 * @property {typeof import('./for-you-frieze.js').leaveFor} leaveFor
 * @property {(q: Question | null, settlement?: QuestionSettlement | null) => void} [settleQuestion]
 * @property {(wait: number, after: () => void) => void} [deferLeave]
 * @property {(rid: number) => void} [offerLaterUndo]
 */

/**
 * @typedef {{open: boolean, text: string, sending: boolean}} CloseNote
 */

export const ptState = {
  current: /** @type {number | null} */ (null),
  closeNotes: /** @type {Map<number, CloseNote>} */ (new Map()),
  order: /** @type {number[]} */ ([]),
  seq: 0,
  data: /** @type {ForYouData | null} */ (null),
  readAt: /** @type {Date | null} */ (null),
  stale: false,
  err: /** @type {Parameters<typeof import('../core/core.js').errorBox>[0] | null} */ (null),
  seen: /** @type {Set<number>} */ (new Set()),
  first: true,
  done: /** @type {Set<number | string>} */ (new Set()),
  sends: /** @type {Set<string>} */ (new Set()),
  inFlight: /** @type {Set<number>} */ (new Set()),
  failed: /** @type {Map<number, import('./for-you-send-pure.js').Failed>} */ (new Map()),
  sysSettled: /** @type {Set<string>} */ (new Set()),
  openInfo: false,
  sigRendered: /** @type {{top: string, threads: string} | null} */ (null),
  alertPills: /** @type {HTMLElement[]} */ ([]),
  multi: /** @type {Set<number>} */ (new Set()),
  press: false,
  pressEnd: /** @type {ReturnType<typeof setTimeout> | undefined} */ (undefined),
  timers: /** @type {Map<number, ReturnType<typeof setTimeout>>} */ (new Map()),
  threadsEls: /** @type {Map<number, {sig: string, el: HTMLElement}>} */ (new Map()),
  // Wired by for-you.js at load to avoid cyclic imports.
  callbacks: /** @type {ForYouCallbacks} */ ({}),
};

export const ptDone = ptState.done;

/**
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
 * @param {Parameters<typeof forYouSpaceBadge>[0]} item
 * @param {Node | null} trailing
 */
export function forYouCorner(item, trailing) {
  const badge = forYouSpaceBadge(item);
  if (!badge) return trailing;
  return h('span', { class: 'pt-corner' }, badge, trailing);
}

/**
 * @param {number} rid
 * @returns {CloseNote}
 */
export function closeNoteOf(rid) {
  let note = ptState.closeNotes.get(rid);
  if (!note) {
    note = { open: false, text: '', sending: false };
    ptState.closeNotes.set(rid, note);
  }
  return note;
}

/** @param {number} id */
function doPtKey(id) { return PT_STORE + id; }

/** @typedef {{o?: number[], t?: string}} Draft */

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
 * @param {number} rid
 * @param {HTMLElement} qEl
 */
export function ptKey(rid, qEl) {
  qEl.dataset.dirty = '1';
  clearTimeout(ptState.timers.get(rid));
  ptState.timers.set(rid, setTimeout(() => ptSave(rid, qEl), 200));
}

export function ptRemaining() {
  return waitingQuestionCount(ptState.data && ptState.data.questions, ptState.done);
}

export function ptParts() {
  return forYouParts(ptState.data, ptState.done);
}

export function ptTopPart() {
  return forYouTopSignature(ptState.data, ptState.done);
}

export function ptThreadsPart() {
  return forYouThreadsSignature(ptState.data);
}

/**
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
  prec: [['path', { d: 'm15 18-6-6 6-6' }]],
  suiv: [['path', { d: 'M12 19V5M6 11l6-6 6 6' }]],
  coche: [['path', { d: 'm5 12 5 5 9-10' }]],
  rappel: [['path', { d: 'M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9' }], ['path', { d: 'M13.7 21a2 2 0 0 1-3.4 0' }]],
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
  return doSessionName(x);
}

/**
 * Computed client-side from created_at; server omits age_min so 304 ETag works.
 * @param {Pick<Question, 'created_at'>} q
 */
export function ageQuestion(q) {
  const m = ageMinute(q.created_at, now());
  return m != null ? t('time.ago', { span: span(m * 60) }) : '—';
}

/**
 * @param {Pick<Question, 'created_at'>} q
 */
export function shortAge(q) {
  const m = ageMinute(q.created_at, now());
  return m != null ? span(m * 60) : '—';
}

/**
 * @param {Excerpt} e
 */
export function excerptAge(e) {
  const m = ageMinute(e.created_at, now());
  return m != null ? ` · ${t('time.ago', { span: span(m * 60) })}` : '';
}

function accessAlerts() {
  const d = /** @type {Partial<ForYouData>} */ (ptState.data || {});
  return (d.new_logins || []).length + (d.factor_changes || []).length
    + (d.enrollments || []).length;
}

/**
 * @param {number} tid
 */
export function goalOf(tid) {
  const f = ((ptState.data && ptState.data.threads) || []).find((x) => x.thread_id === tid);
  return (f && f.goal) || null;
}

/**
 * @param {number} tid
 */
export function threadBut(tid) {
  const goal = goalOf(tid);
  return goal ? tp('pt.open_thread_goal', { but: goal }) : tp('pt.open_thread');
}

/**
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
  return doSessionName(questionAuthor(q));
}

/**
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
    // author_repo may be absent from older servers.
    repo: e.external ? null : e.author_repo,
  };
}

/**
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
