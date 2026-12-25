/*
 * Odea v2 — the user's interface, for-you.js:
 * "For You", the home screen orchestrator: polling/SSE refresh, partial redraws, browser
 * notifications, badge updates, and screen composition.
 *
 * Sub-modules:
 *  - `for-you-shared.js`: shared state, drafts, badges, icons, titles, and formatters
 *  - `for-you-questions.js`: question forms (`ptQuestion`)
 *  - `for-you-threads.js`: the "Your threads" cards
 *  - `for-you-post.js`: posting a message (`ptPost`)
 *  - `for-you-stack.js`: decision card pile, option selection, pills, and phone swipe
 *  - `for-you-deck.js`: the card of a deck of the pile
 *  - `for-you-ops.js`: silent sessions, compactions, permissions, disconnects, decks, handoffs
 *  - `for-you-governance.js`: project alerts, security/access alerts, repo/invite/gateway approvals
 *  - `for-you-alerts.js`: browser notifications and the alert pills of the header
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, $$, ago, all, api, afterAction, clear, errorBox, fmtHM, h, doSessionName } from '../core/core.js';
import { unreadSentence } from '../core/unread-pure.js';
import { appEl, current, getCurrentUser } from '../shell/state.js';
import { welcomeName } from '../threads/newcomer-guide-pure.js';
import { createRereadGate } from '../core/change-pure.js';
import { applyForYouValues, concerns, forYouSessionIds } from '../core/session-values-pure.js';
import { tracked } from '../threads/thread-cards.js';
import { contextAlerts } from '../sessions/sessions-pure.js';
import { rememberRefs } from '../messages/messages.js';
import { tp } from '../i18n/i18n-pure.js';
import {
  remainderSummary, forYouBadgeCount, newQuestionsToNotify, referenceTexts, followedThread,
  screenData, waitingCounts,
} from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView } from '../core/context-filter-pure.js';
import {
  PT_STORE, ptState, ptDone, ptRemaining, ptParts, updateForYouBadge,
  ageQuestion, shortAge, excerptAge, excerptAuthor,
  forYouTitle, heroSentence,
} from './for-you-shared.js';
import { awaitingClickCount } from '../machines/launch-consent-pure.js';
import { ptPost } from './for-you-post.js';
import { alertsPills, notifyQuestions } from './for-you-alerts.js';
import { autoAnswersBar } from './auto-answers.js';
import { newcomerGuide } from '../threads/newcomer-guide.js';
import { PROGRESS_CHECK, ptQuestion } from './for-you-questions.js';
import { ptThreadsReplies } from './for-you-threads.js';
import { createHeldPaint } from './for-you-paint-pure.js';
import { afterStack, drawStack } from './for-you-stack.js';
import { followPile, travelPile, followingRow, leaveFor, forgetFrieze, mountFrieze, refreshFrieze, wholeTitle, WIDE } from './for-you-frieze.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import {
  ptAlertsContext, updateForYouGauges, ptAssemblages, ptCompactions, ptDisconnections, ptHandoff,
  ptPermissions, sessionsSilent, ptLaunchConsents,
} from './for-you-ops.js';
import {
  ptCodeShort, ptEnrollments, ptEntries, ptFactors, ptGatewayProposals,
  ptLogins, ptPendingInvites, ptProjectAlerts, ptUnapprovedRepositories,
} from './for-you-governance.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {boolean | 'geste' | null | undefined} Navigation */

export let ptData = /** @type {ForYouData | null} */ (null); // last successful read
export { PROGRESS_CHECK, ptDone, ptPost, ptQuestion, sessionsSilent };

/** Updates rendered space badges when /api/v3/ui/spaces finishes loading or language changes. */
function refreshForYouSpaceBadges() {
  if (current !== 'pourtoi' || !ptData) return;
  const el = $('#view-pourtoi');
  if (!el) return;
  if (!ptBusy(true, el)) {
    renderForYou(true);
    return;
  }
  for (const node of $$('.pt-space-badge', el)) {
    const keys = node.dataset.spaceKeys ? node.dataset.spaceKeys.split(',').filter(Boolean) : [];
    const allSpaces = node.dataset.allSpaces === '1';
    const badge = spaceBadgeView({ spaces: keys, all_spaces: allSpaces }, 'for-you', currentSpaces());
    if (!badge) continue;
    node.textContent = badge.label;
    node.title = badge.tooltip;
    node.classList.toggle('is-all', badge.isAll);
  }
}

/**
 * A view where the user is writing (typing in progress, draft not yet set, confirmation
 * open, send in progress) is not redrawn; the badge and notifications always follow.
 * `racine`: the part to redraw, the whole view by default.
 * @param {Navigation} navigation
 * @param {HTMLElement} [root]
 */
function ptBusy(navigation, root) {
  const el = root || $('#view-pourtoi');
  if (!el) return false;
  if (ptState.press && navigation !== 'geste') return true;
  if (!navigation && $$('.pt-q:not(.envoi) .pt-opt input', el).some((b) => b.checked)) return true;
  if ($('.confirm:not([hidden])', el)) return true;
  if ($('.pt-pmenu:not([hidden]), .pt-management:not([hidden])', el)) return true;
  if ($$('.pt-q[data-dirty]', el).length) return true;
  if ($('.pt-card.swipe, .pt-card.sortie', el)) return true;
  if (ptState.sends.size) return true;
  const a = document.activeElement;
  return !!(a && el.contains(a) && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA'));
}

/**
 * A question answered or closed here is already removed from the screen ("Answer sent."); if
 * the screen was up to date, it stays so: the next tick does not rebuild everything, and the
 * page does not jump by the height of the lines gone under the user's fingers.
 * @param {number} rid
 */
function ptWithdrawnHere(rid, /** @type {number | string} */ doneKey = rid) {
  const drawn = ptState.sigRendered;
  const aDay = drawn !== null && ptParts().top === drawn.top;
  const next = ptState.callbacks.followingRow(rid);
  ptState.done.add(doneKey);
  if (next) ptState.callbacks.leaveFor(next, 450);
  if (aDay) { drawn.top = ptParts().top; ptUpdateOnPlace(); }
  if (!next) afterStack(rid);
}

/**
 * With equal data, the view is not rebuilt; only the freshness time, the read error and the
 * ages follow, in place.
 */
function ptUpdateOnPlace() {
  const el = $('#view-pourtoi');
  if (!ptData) return;
  refreshFrieze();
  const fr = $('.pt-fresh', el);
  if (fr) {
    fr.classList.toggle('err', !!ptState.err);
    write(fr, ptState.err ? t('pt.refresh_failed') : t('pt.up_to_date', { heure: fmtHM.format(ptState.readAt || new Date()) }));
  }
  const zoneErr = $('.pt-erreur', el);
  if (zoneErr) {
    if (ptState.err) clear(zoneErr).appendChild(errorBox(ptState.err));
    else if (zoneErr.firstChild) clear(zoneErr);
  }
  const title = $('.pt-h1', el);
  const { nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur } = waitingCounts(ptData,
    ptRemaining() + deckEntries(ptData).length);
  const nlc = awaitingClickCount(ptData.launch_consents || []);
  if (title) write(title, wholeTitle(forYouTitle(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc), nq));
  const ctx = $('.pt-ctx', el);
  if (ctx) write(ctx, heroSentence(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc));
  for (const inv of ptData.pending_agent_invites || []) {
    const a = $(`.pt-pinv-card[data-inv-id="${inv.id}"] .pt-pinv-age`, el);
    if (a) a.textContent = ago(inv.created_at);
  }
  for (const r of ptData.unapproved_repositories || []) {
    if (!r.requested_at) continue;
    const rid = `${r.machine || ''}:${r.key || r.path || ''}`;
    const a = $(`.pt-repo-card[data-repo-id="${CSS.escape(rid)}"] .pt-pinv-age`, el);
    if (a) a.textContent = ago(r.requested_at);
  }
  for (const q of ptData.questions) {
    const m = $(`.pt-q[data-rid="${q.request_id}"] .pt-qmeta`, el);
    if (m) write(m, ageQuestion(q));
    for (const a of $$(`.pt-cage[data-rid="${q.request_id}"]`, el)) write(a, shortAge(q));
  }
  const cards = new Map($$('.pt-thread[data-tid]', el).map((c) => [c.dataset.tid, c]));
  for (const f of ptData.threads) {
    const c = cards.get(String(f.thread_id));
    if (!c) continue;
    const a = $('.pt-fage', c);
    if (a) write(a, (f.followed ? tp('pt.followed_prefix') : '') + ago(f.last_activity_at));
    const latest = (f.excerpts || [])[0];
    const x = $('.pt-xh', c);
    if (x && latest) write(x, doSessionName(excerptAuthor(latest)) + excerptAge(latest));
  }
}

function write(/** @type {HTMLElement} */ node, /** @type {string} */ text) {
  if (node.textContent !== text) node.textContent = text;
}

// the press is followed on the view, the release everywhere (the finger may leave); the
// click arrives just after the release, hence the margin
(() => {
  const el = $('#view-pourtoi');
  if (!el) return;
  el.addEventListener('pointerdown', () => { clearTimeout(ptState.pressEnd); ptState.press = true; }, true);
  const end = () => { clearTimeout(ptState.pressEnd); ptState.pressEnd = setTimeout(() => { ptState.press = false; }, 400); };
  window.addEventListener('pointerup', end, true);
  window.addEventListener('pointercancel', end, true);
  window.addEventListener('blur', end); // released outside the window: never a phantom press
})();

/**
 * Rereads "For You" (badge, title, notifications; the view if displayed). `navigation`: true
 * when arriving on the view (always redraws), 'geste' after a user action (redraws if the
 * data changed, even under the press of the action), else the 5 s heartbeat.
 * @param {Navigation} [navigation]
 * @param {unknown} [options] the options of the read (`ReadOptions`)
 * @param {unknown} [ready] a read already under way (a `Promise<Payload>`)
 */
export async function refreshForYou(navigation, options, ready) {
  const opts = /** @type {import('../core/core-pure.js').ReadOptions | undefined} */ (options);
  if (document.hidden || /** @type {HTMLElement} */ (appEl).hidden) return;
  const seq = ++ptState.seq;
  if (navigation === true && ptData && !ptState.stale && !ptBusy(true)) {
    renderForYou(true);
    navigation = undefined;
  }
  /** @type {Payload & {code_to_set?: string}} */
  let data;
  try {
    // the boot and the screen registry carry the read untyped
    data = await (/** @type {Promise<Payload> | undefined} */ (ready) || api('GET', '/api/v3/ui/for-you', undefined, opts));
  } catch (e) {
    if (e.status === 401 || seq !== ptState.seq) return;
    ptState.err = e;
    if (current !== 'pourtoi') return;
    if (ptState.sigRendered !== null && ptData) ptUpdateOnPlace();
    else if (!ptBusy(navigation)) renderForYou(navigation === true);
    return;
  }
  if (seq !== ptState.seq) return;
  rememberRefs(data && data.refs, referenceTexts((data && data.questions) || []));
  ptState.err = null;
  const questions = (data.questions || []).filter((q) => !ptState.done.has(q.request_id));
  /** @type {import('./for-you-sections-pure.js').ForYouThread[]} */
  let threads = data.threads || [];
  const aFollow = tracked().filter((/** @type {number} */ tid) => !threads.some((f) => f.thread_id === tid));
  if (aFollow.length) {
    try {
      const openList = await all('/api/v3/threads?state=open', opts);
      threads = threads.concat(openList.items
        .filter((/** @type {import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem} */ item) => aFollow.includes(item.id))
        .map(followedThread));
    } catch (e) { /* followed threads will wait for the next read */ }
  }
  if (seq !== ptState.seq) return;
  const newEntries = newQuestionsToNotify(questions, ptState.seen, ptState.first);
  ptState.first = false;
  ptData = screenData(data, questions, threads);
  ptState.data = ptData;
  ptState.readAt = new Date();
  ptState.stale = false;
  updateForYouBadge(forYouBadgeCount(ptData, ptData.questions.length));
  if (newEntries.length) notifyQuestions(newEntries);
  ptCollect(questions);
  window.dispatchEvent(new CustomEvent('odea:pourtoi'));
  if (current !== 'pourtoi') return;
  const shares = ptParts();
  if (navigation !== true && ptState.sigRendered !== null && shares.top === ptState.sigRendered.top) {
    if (shares.threads !== ptState.sigRendered.threads) redrawThreads(false);
    ptUpdateOnPlace();
    return;
  }
  if (!ptBusy(navigation)) renderForYou(navigation === true);
  else ptUpdateOnPlace(); // the list and the count say what arrived while the redraw waits
}

/**
 * The lock screen does not reload the page: nothing read or drawn here outlives the session.
 * A read still in flight is dropped too.
 */
export function forgetForYou() {
  ptState.seq++;
  ptData = null;
  ptState.data = null;
  ptState.readAt = null;
  ptState.sigRendered = null;
  ptState.threadsEls.clear();
  threadsPaint.cancel();
  forgetFrieze();
  clear($('#view-pourtoi'));
}

/**
 * The threads alone, under the decisions: the card is not touched.
 */
function paintThreads() {
  const bottom = $('#view-pourtoi .pt-bottom');
  if (!bottom || !ptData) return;
  const el = $('#view-pourtoi');
  const anchor = anchorScroll(el, el.closest('main'));
  ptThreadsReplies(bottom, ptData);
  if (ptState.sigRendered !== null) ptState.sigRendered.threads = ptParts().threads;
  if (anchor) anchor();
}

const threadsPaint = createHeldPaint({
  active: () => current === 'pourtoi' && !!ptData,
  busy: () => ptBusy(null, $('#view-pourtoi .pt-bottom')),
  paint: paintThreads,
});

/** @param {boolean} force */
function redrawThreads(force) {
  if (!force) {
    threadsPaint.request();
    return;
  }
  threadsPaint.cancel();
  paintThreads();
}

const forYouGate = createRereadGate({ run: () => refreshForYou('geste') });
afterAction('pourtoi', (/** @type {import('../core/change-pure.js').ChangeScope} */ scope) => {
  if (concerns(scope, forYouSessionIds(ptData))) forYouGate.request(scope);
});

/** Sessions beyond the threshold that no card holds: one read each, not one per tick. */
const askedSessions = new Set();

addEventListener('odea:values', (ev) => {
  if (appEl.hidden || !ptData) return;
  const { reread, changed } = applyForYouValues(ptData, /** @type {CustomEvent} */ (ev).detail, askedSessions);
  if (changed) {
    updateForYouGauges(ptData);
    // The next read compares with what is drawn now.
    if (ptState.sigRendered !== null) ptState.sigRendered.top = ptParts().top;
  }
  if (reread) forYouGate.request({ fils: false, pourtoi: true, sessions: false, reseau: false, fil: null, stream: true });
});

/**
 * Drafts of questions that are gone (answered elsewhere, closed by the author, expired) do
 * not accumulate; those in flight stay.
 * @param {Question[]} questions
 */
function ptCollect(questions) {
  const aliveOnes = new Set(questions.map((q) => String(q.request_id)));
  const waits = new Set((ptData?.permissions || []).map((p) => `perm-${p.id}`));
  for (const key of ptState.permSettled) if (!waits.has(key)) ptState.permSettled.delete(key);
  for (const s of [ptState.expanded, ptState.multi]) for (const rid of s) if (!aliveOnes.has(String(rid))) s.delete(rid);
  for (const rid of ptState.failed.keys()) if (!aliveOnes.has(String(rid))) ptState.failed.delete(rid);
  try {
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const k = localStorage.key(i);
      if (!k || !k.startsWith(PT_STORE)) continue;
      const rid = k.slice(PT_STORE.length);
      if (!aliveOnes.has(rid) && !ptState.inFlight.has(Number(rid))) localStorage.removeItem(k);
    }
  } catch (e) { /* storage refused: drafts live in memory */ }
}

// -- rendering of "For You" ----------------------------------------------------------------


function renderForYou(/** @type {boolean} */ navigation) {
  threadsPaint.cancel();
  const el = $('#view-pourtoi');
  const scrolls = el.closest('main');
  const here = !navigation && scrolls ? scrolls.scrollTop : null;
  const anchor = !navigation ? anchorScroll(el, scrolls) : null;
  const beforeZone = !navigation ? $('.pt-stack', el) : null;
  if (navigation) ptState.threadsEls.clear();
  clear(el);
  ptState.sigRendered = ptParts();
  // before the first read (a failed one), only the lists the screen iterates
  const data = ptData || /** @type {ForYouData} */ (/** @type {unknown} */ ({ questions: [], threads: [], badge: 0 }));
  const { nq, nc, not, notAvailable, np, deco, nd, npa, npi, ngp, nur, nlc: nlcCards } = waitingCounts(data,
    data.questions.filter((q) => !ptState.done.has(q.request_id)).length
      + deckEntries(data).length);
  // The title and the sentence count only the consents waiting for a click; the cards are all drawn.
  const nlc = awaitingClickCount(data.launch_consents || []);
  const alerts = contextAlerts(data.context_sessions);

  const main = h('div', { class: 'pt-main' + (data.guide ? ' welcomed' : '') });
  const unreadNote = unreadSentence(data.unread);
  if (unreadNote) main.appendChild(h('div', { class: 'error-line', role: 'status', text: unreadNote }));
  main.appendChild(autoAnswersBar());
  const bottom = h('div', { class: 'pt-bottom' });
  el.appendChild(h('div', { class: 'pt-layout' + (nq ? ' with-q' : '') }, main, bottom));

  // Nothing waits and the guide is open: the welcome takes the place of "Nothing waiting for you".
  let heroTitle = wholeTitle(forYouTitle(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc), nq);
  let heroLine = heroSentence(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc);
  if (data.guide && heroTitle === t('pt.nothing')) {
    heroTitle = tp('guide.title', { nom: welcomeName(getCurrentUser()) });
    heroLine = tp('guide.sub');
  }
  const heroT = h('div', { class: 'pt-hero-t' },
    h('h1', { class: 'pt-h1', text: heroTitle }),
    h('p', { class: 'pt-ctx', text: heroLine }));
  main.appendChild(h('div', { class: 'pt-hero' + (nq || nc || not || notAvailable || np || nd || npa || npi || ngp || nur || nlcCards ? '' : ' vide') }, heroT,
    h('span', { class: 'pt-fresh' + (ptState.err ? ' err' : '') },
      ptState.err ? null : h('span', { class: 'pt-empty-point', 'aria-hidden': 'true' }),
      ptState.err ? t('pt.refresh_failed')
        : t('pt.up_to_date', { heure: fmtHM.format(ptState.readAt || new Date()) }))));
  // cast: the generated type lets the guide's lists be null, the server always sends them
  if (data.guide) main.appendChild(newcomerGuide(/** @type {Parameters<typeof newcomerGuide>[0]} */ (data.guide), { redraw: () => {}, reload: () => refreshForYou('geste') }));
  main.appendChild(h('div', { class: 'pt-erreur' }, ptState.err ? errorBox(ptState.err) : null));

  ptState.alertPills = alertsPills(data, alerts);
  const fullEmpty = !nq && !nc && !not && !notAvailable && !np && !nd && !npa && !npi && !ngp && !nur && !nlcCards;
  ptState.alertsInHero = fullEmpty;
  const then = h('div', { class: 'pt-then' },
    h('span', { class: 'pt-kicker', text: t('pt.next') }),
    h('div', { class: 'pt-then-q' }));
  if (fullEmpty) { then.hidden = true; for (const a of ptState.alertPills) heroT.parentNode.appendChild(a); }
  main.appendChild(then);

  if (npi) main.appendChild(ptPendingInvites(data.pending_agent_invites));
  if (ngp) main.appendChild(ptGatewayProposals(data.gateway_proposals));
  if (nur) main.appendChild(ptUnapprovedRepositories(data.unapproved_repositories));

  const zone = beforeZone || h('section', { class: 'pt-stack', 'aria-label': tp('pt.decisions_aria') });
  main.appendChild(zone);
  if (notAvailable) main.appendChild(ptAssemblages(plainDecks(data)));

  const steps = h('div', { class: 'pt-steps' });
  if (nd) steps.appendChild(ptDisconnections(deco));
  if (np && !WIDE.matches) steps.appendChild(ptPermissions(data.permissions));
  if (nlcCards) steps.appendChild(ptLaunchConsents(data.launch_consents || []));
  if (npa) steps.appendChild(ptProjectAlerts(data.project_alerts));
  if (nc) steps.appendChild(ptCompactions(data.compactions));
  if (not) steps.appendChild(ptEntries(data.join_requests));
  if ((data.abandoned_handoffs || []).length) steps.appendChild(ptHandoff(data.abandoned_handoffs));
  main.appendChild(steps);

  const sides = h('div', { class: 'pt-sides' });
  if ((data.enrollments || []).length) sides.appendChild(ptEnrollments(data.enrollments));
  if ((data.new_logins || []).length) sides.appendChild(ptLogins(data.new_logins));
  if ((data.factor_changes || []).length) sides.appendChild(ptFactors(data.factor_changes));
  if (data.short_code) sides.appendChild(ptCodeShort(data.code_to_set));
  if (alerts.length) sides.appendChild(ptAlertsContext(alerts));
  main.appendChild(sides);

  drawStack(zone);

  const remainder = remainderSummary({
    access: (data.enrollments || []).length + (data.new_logins || []).length + (data.short_code ? 1 : 0)
      + (data.factor_changes || []).length + nlcCards,
    requests: not,
    sessions: nd + nc + (data.abandoned_handoffs || []).length + alerts.length });
  if (remainder && nq) {
    const target = steps.childNodes.length ? steps : sides;
    main.insertBefore(h('button', { class: 'pt-rest', type: 'button',
      onclick: () => target.scrollIntoView({ behavior: 'smooth', block: 'start' }) },
    h('span', { class: 'pt-rest-t' }, h('b', { text: tp('pt.the_rest') }), h('span', { text: remainder })),
    h('span', { class: 'pt-rest-chevron', 'aria-hidden': 'true', text: '›' })), steps);
  }
  ptThreadsReplies(bottom, data);
  mountFrieze(/** @type {HTMLElement} */ (main.parentElement), navigation);
  if (here != null) scrolls.scrollTop = here;
  if (anchor) anchor();
}

function anchorScroll(/** @type {HTMLElement} */ el, /** @type {HTMLElement | null} */ scrolls) {
  if (!scrolls || scrolls.scrollTop <= 0) return null;
  const top = scrolls.getBoundingClientRect().top;
  const view = $$('.pt-card.above, .pt-thread[data-tid]', el).find((c) => c.getBoundingClientRect().bottom > top);
  if (!view) return null;
  const sel = view.dataset.tid ? `.pt-thread[data-tid="${view.dataset.tid}"]` : '.pt-card.above';
  const offset = view.getBoundingClientRect().top - top;
  return () => {
    const after = $(sel, el);
    if (!after) return;
    const gap = after.getBoundingClientRect().top - top - offset;
    if (gap) scrolls.scrollTop += gap;
  };
}

Object.assign(ptState.callbacks, {
  refreshForYou,
  ptWithdrawnHere,
  ptUpdateOnPlace,
  redrawThreads,
  ptQuestion,
  ptPost,
  stackDrawn: followPile,
  travelPile,
  followingRow,
  leaveFor,
  redraw: () => renderForYou(false),
});

// Across the width that fits the frieze, the screen is drawn the other way.
WIDE.addEventListener('change', () => {
  ptState.threadsEls.clear(); if (current === 'pourtoi' && ptData) renderForYou(true); });

// The Work / Personal switches changed: the project alerts are read and filtered again.
// A filter change brings the other context's questions at once: that read stays quiet.
addEventListener('odea:context-filter', () => { forgetFrieze(); ptState.sigRendered = null; ptState.first = true; ptState.stale = true; refreshForYou('geste'); });
addEventListener('odea:spaces-loaded', refreshForYouSpaceBadges);
addEventListener('odea:lang', refreshForYouSpaceBadges);
