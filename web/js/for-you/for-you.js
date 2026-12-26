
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
  forYouBadgeCount, newQuestionsToNotify, referenceTexts, followedThread,
  screenData, waitingCounts,
} from './for-you-pure.js';
import { t } from '../i18n/i18n.js';
import { currentSpaces } from '../core/context-filter.js';
import { spaceBadgeView } from '../core/context-filter-pure.js';
import {
  PT_STORE, ptState, ptDone, ptRemaining, ptParts, ptTopPart, ptThreadsPart, updateForYouBadge,
  ageQuestion, shortAge, excerptAge, excerptAuthor,
  forYouTitle, heroSentence,
} from './for-you-shared.js';
import { awaitingClickCount } from '../machines/launch-consent-pure.js';
import { ptPost } from './for-you-post.js';
import { alertsPills, notifyQuestions } from './for-you-alerts.js';
import { autoAnswersBar } from './auto-answers.js';
import { newcomerGuide } from '../threads/newcomer-guide.js';
import { PROGRESS_CHECK, ptQuestion } from './for-you-questions.js';
import { place, ptThreadsReplies } from './for-you-threads.js';
import { createHeldPaint } from './for-you-paint-pure.js';
import { afterCard, drawCard } from './for-you-card.js';
import { followPile, travelPile, followingRow, leaveFor, deferLeave, settleQuestion, offerLaterUndo, forgetFrieze, mountFrieze, refreshFrieze, wholeTitle, move } from './for-you-frieze.js';
import { FRIEZE_QUERY } from './for-you-frieze-pure.js';
import { deckEntries, plainDecks } from './for-you-deck-pure.js';
import {
  ptAlertsContext, updateForYouGauges, ptAssemblages, ptCompactions, ptDisconnections, ptHandoff,
  sessionsSilent, ptLaunchConsents,
} from './for-you-ops.js';
import {
  ptCodeShort, ptEnrollments, ptEntries, ptFactors, ptGatewayProposals,
  ptLogins, ptPendingInvites, ptProjectAlerts, ptUnapprovedRepositories,
} from './for-you-governance.js';

/** @typedef {import('./for-you-sections-pure.js').ForYouData} ForYouData */
/** @typedef {import('./for-you-sections-pure.js').Payload} Payload */
/** @typedef {import('./for-you-sections-pure.js').Question} Question */
/** @typedef {boolean | 'geste' | null | undefined} Navigation */

export let ptData = /** @type {ForYouData | null} */ (null);
export { PROGRESS_CHECK, ptDone, ptPost, ptQuestion, sessionsSilent };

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
 * Do not redraw a view where the user is writing (typing, draft, open confirmation, or send
 * in flight) so clicks and typed input are not lost; badges and notices still update.
 * @param {Navigation} navigation
 * @param {HTMLElement} [root]
 */
function ptBusy(navigation, root) {
  const el = root || $('#view-pourtoi');
  if (!el) return false;
  if (ptState.press && navigation !== 'geste') return true;
  if (!navigation && $$('.pt-q:not(.envoi) .pt-opt input', el).some((b) => b.checked)) return true;
  if ($('.confirm:not([hidden])', el)) return true;
  if ($('.pt-pmenu:not([hidden]), .pt-management:not([hidden]), .pt-more-menu:not([hidden])', el)) return true;
  if ($$('.pt-q[data-dirty]', el).length) return true;
  if ($('.pt-card.swipe', el)) return true;
  if (ptState.sends.size) return true;
  const a = document.activeElement;
  return !!(a && el.contains(a) && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA'));
}

/**
 * @param {number} rid
 * @param {number | string} [doneKey]
 * @param {import('./for-you-shared.js').QuestionSettlement | null} [settlement]
 */
function ptWithdrawnHere(rid, doneKey = rid, settlement = null) {
  const drawn = ptState.sigRendered;
  const aDay = drawn !== null && ptTopPart() === drawn.top;
  const q = ptData?.questions?.find((x) => x.request_id === rid) || null;
  const next = ptState.callbacks.followingRow(rid);
  ptState.done.add(doneKey);
  if (ptData && Array.isArray(ptData.questions)) {
    ptData.questions = ptData.questions.filter((x) => x.request_id !== rid);
    if (Array.isArray(ptData.all_questions)) {
      ptData.all_questions = ptData.all_questions.filter((x) => x.request_id !== rid);
    }
    if (q && !q.auto_departs_at && ptData.badge != null) {
      ptData.badge = Math.max(0, Number(ptData.badge) - 1);
    }
  }
  const settled = settlement && settlement.answered_at && !settlement.answered_by_name
    ? { ...settlement, answered_by_name: getCurrentUser()?.display_name || getCurrentUser()?.login || tp('frise.you') }
    : settlement;
  ptState.callbacks.settleQuestion?.(q, settled);
  if (next) ptState.callbacks.leaveFor(next, 450);
  else afterCard(rid);
  if (aDay) { drawn.top = ptTopPart(); ptUpdateOnPlace(); }
}

/**
 * @param {boolean} [syncFrieze]
 */
function ptUpdateOnPlace(syncFrieze = true) {
  const el = $('#view-pourtoi');
  if (!ptData) return;
  if (syncFrieze) refreshFrieze();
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
  updateThreadAges(el);
}

function updateThreadAges(/** @type {HTMLElement} */ root) {
  if (!ptData) return;
  const cards = new Map($$('.pt-thread[data-tid]', root).map((c) => [c.dataset.tid, c]));
  if (!cards.size) return;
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

// Release arrives after pointerup/blur; 400 ms margin avoids race with click.
(() => {
  const el = $('#view-pourtoi');
  if (!el) return;
  el.addEventListener('pointerdown', () => { clearTimeout(ptState.pressEnd); ptState.press = true; }, true);
  const end = () => { clearTimeout(ptState.pressEnd); ptState.pressEnd = setTimeout(() => { ptState.press = false; }, 400); };
  window.addEventListener('pointerup', end, true);
  window.addEventListener('pointercancel', end, true);
  window.addEventListener('blur', end);
})();

/**
 * @param {Navigation} [navigation]
 * @param {unknown} [options]
 * @param {unknown} [ready]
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
    // Boot and screen registry pass ready untyped.
    data = await (/** @type {Promise<Payload> | undefined} */ (ready) || api('GET', '/api/v3/ui/for-you', undefined, opts));
  } catch (e) {
    if (e.status === 401 || seq !== ptState.seq) return;
    ptState.err = e;
    if (current !== 'pourtoi') return;
    if (ptState.sigRendered !== null && ptData) ptUpdateOnPlace(false);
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
    if (shares.threads !== ptState.sigRendered.threads) redrawThreads(false, shares.threads);
    ptUpdateOnPlace(false);
    return;
  }
  if (!ptBusy(navigation)) renderForYou(navigation === true, shares);
  else ptUpdateOnPlace();
}

// The lock screen does not reload the page: nothing read or drawn here outlives the session.
// A read still in flight is dropped too.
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

/** @type {string | null} */
let pendingThreadsSig = null;

function paintThreads() {
  const bottom = $('#view-pourtoi .pt-bottom');
  if (!bottom || !ptData) return;
  const el = $('#view-pourtoi');
  const anchor = anchorScroll(el, el.closest('main'));
  ptThreadsReplies(bottom, ptData);
  const sig = pendingThreadsSig ?? ptThreadsPart();
  pendingThreadsSig = null;
  if (ptState.sigRendered !== null) ptState.sigRendered.threads = sig;
  if (anchor) anchor();
}

const threadsPaint = createHeldPaint({
  active: () => current === 'pourtoi' && !!ptData,
  busy: () => ptBusy(null, $('#view-pourtoi .pt-bottom')),
  paint: paintThreads,
});

/** @param {boolean} force @param {string} [threadsSig] */
function redrawThreads(force, threadsSig) {
  pendingThreadsSig = threadsSig ?? null;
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

const askedSessions = new Set();

addEventListener('odea:values', (ev) => {
  if (appEl.hidden || !ptData) return;
  const { reread, changed } = applyForYouValues(ptData, /** @type {CustomEvent} */ (ev).detail, askedSessions);
  if (changed) {
    updateForYouGauges(ptData);
    if (ptState.sigRendered !== null) ptState.sigRendered.top = ptTopPart();
  }
  if (reread) forYouGate.request({ threads: false, pourtoi: true, sessions: false, network: false, thread: null, stream: true });
});

/**
 * @param {Question[]} questions
 */
function ptCollect(questions) {
  const aliveOnes = new Set(questions.map((q) => String(q.request_id)));
  const waits = new Set((ptData?.permissions || []).map((p) => `perm-${p.id}`));
  for (const key of ptState.permSettled) if (!waits.has(key)) ptState.permSettled.delete(key);
  for (const rid of ptState.multi) if (!aliveOnes.has(String(rid))) ptState.multi.delete(rid);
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

/** @param {HTMLElement} hero @param {string} heroTitle @param {string} heroLine @param {boolean} hasWaiters */
function updateHeroInPlace(hero, heroTitle, heroLine, hasWaiters) {
  hero.classList.toggle('vide', !hasWaiters);
  const h1 = $('.pt-h1', hero);
  if (h1) write(h1, heroTitle);
  const ctx = $('.pt-ctx', hero);
  if (ctx) write(ctx, heroLine);
  const fr = $('.pt-fresh', hero);
  if (!fr) return;
  fr.classList.toggle('err', !!ptState.err);
  if (ptState.err) { write(fr, t('pt.refresh_failed')); return; }
  const text = t('pt.up_to_date', { heure: fmtHM.format(ptState.readAt || new Date()) });
  const point = $('.pt-empty-point', fr);
  if (point && fr.childNodes.length === 2 && fr.childNodes[1].nodeType === 3) {
    if (fr.childNodes[1].textContent !== text) fr.childNodes[1].textContent = text;
  } else {
    clear(fr).append(h('span', { class: 'pt-empty-point', 'aria-hidden': 'true' }), text);
  }
}

/** @param {ForYouData} data @param {HTMLElement | null} [existingMain] */
function buildMainSections(data, existingMain = null) {
  const { nq, nc, not, notAvailable, np, deco, nd, npa, npi, ngp, nur, nlc: nlcCards } = waitingCounts(data,
    data.questions.filter((q) => !ptState.done.has(q.request_id)).length + deckEntries(data).length);
  const nlc = awaitingClickCount(data.launch_consents || []);
  const alerts = contextAlerts(data.context_sessions);
  const unreadNote = unreadSentence(data.unread);
  const hasWaiters = !!(nq || nc || not || notAvailable || np || nd || npa || npi || ngp || nur || nlcCards);

  let heroTitle = wholeTitle(forYouTitle(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc), nq);
  let heroLine = heroSentence(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc);
  if (data.guide && heroTitle === t('pt.nothing')) {
    heroTitle = tp('guide.title', { nom: welcomeName(getCurrentUser()) });
    heroLine = tp('guide.sub');
  }
  ptState.alertPills = alertsPills(data, alerts);
  const fullEmpty = !hasWaiters;
  const byClass = (/** @type {string} */ cls) => (existingMain
    ? /** @type {HTMLElement | undefined} */ ([...existingMain.children].find((c) => c.classList.contains(cls))) || null : null);
  const oldBar = existingMain ? ($('.pt-hero .aa', existingMain) || byClass('aa')) : null;
  const oldHero = byClass('pt-hero');
  const hero = oldHero && !fullEmpty && !$('.pt-pill', oldHero) ? oldHero
    : h('div', { class: 'pt-hero' },
      h('div', { class: 'pt-hero-t' },
        h('div', { class: 'p2-hero-title' }, h('h1', { class: 'pt-h1' }), h('span', { class: 'p2-queue-pos', hidden: true })),
        h('p', { class: 'pt-ctx' })),
      h('div', { class: 'p2-bar-tools' },
        h('span', { class: 'p2-hist-slot' }),
        oldBar || autoAnswersBar(),
        h('span', { class: 'pt-fresh' })));
  if (hero === oldHero && oldBar && !$('.aa', hero)) {
    const tools = $('.p2-bar-tools', hero);
    const frNode = $('.pt-fresh', hero);
    if (tools && frNode) frNode.before(oldBar);
  }
  updateHeroInPlace(hero, heroTitle, heroLine, hasWaiters);

  // Generated type allows null lists on guide, but server always sends arrays.
  const guide = data.guide ? newcomerGuide(/** @type {Parameters<typeof newcomerGuide>[0]} */ (data.guide), { redraw: () => {}, reload: () => refreshForYou('geste') }) : null;
  const oldErr = byClass('pt-erreur');
  const errBox = oldErr && !ptState.err && !oldErr.firstChild ? oldErr
    : h('div', { class: 'pt-erreur' }, ptState.err ? errorBox(ptState.err) : null);

  const oldThen = byClass('pt-then');
  let then;
  if (oldThen && !ptState.alertPills.length && !oldThen.firstChild) {
    then = oldThen;
    then.hidden = true;
  } else {
    then = h('div', { class: 'pt-then', hidden: fullEmpty || !ptState.alertPills.length });
    for (const a of ptState.alertPills) (fullEmpty ? hero : then).appendChild(a);
  }
  const beforeZone = /** @type {(Node | null)[]} */ ([
    unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
    hero, guide, errBox, then,
    npi ? ptPendingInvites(data.pending_agent_invites) : null,
    ngp ? ptGatewayProposals(data.gateway_proposals) : null,
    nur ? ptUnapprovedRepositories(data.unapproved_repositories) : null,
  ]);

  const hasSteps = !!(nd || nlcCards || npa || nc || not || (data.abandoned_handoffs || []).length);
  const oldSteps = byClass('pt-steps');
  const steps = !hasSteps && oldSteps && !oldSteps.firstChild ? oldSteps : h('div', { class: 'pt-steps' });
  if (hasSteps) {
    if (nd) steps.appendChild(ptDisconnections(deco));
    if (nlcCards) steps.appendChild(ptLaunchConsents(data.launch_consents || []));
    if (npa) steps.appendChild(ptProjectAlerts(data.project_alerts));
    if (nc) steps.appendChild(ptCompactions(data.compactions));
    if (not) steps.appendChild(ptEntries(data.join_requests));
    if ((data.abandoned_handoffs || []).length) steps.appendChild(ptHandoff(data.abandoned_handoffs));
  }

  const unlisted = [data.short_code ? ptCodeShort(data.code_to_set) : null, alerts.length ? ptAlertsContext(alerts) : null];
  const hasSides = !!((data.enrollments || []).length || (data.new_logins || []).length
    || (data.factor_changes || []).length || unlisted.some(Boolean));
  const oldSides = byClass('pt-sides');
  const sides = !hasSides && oldSides && !oldSides.firstChild ? oldSides : h('div', { class: 'pt-sides' });
  if (hasSides) {
    if ((data.enrollments || []).length) sides.appendChild(ptEnrollments(data.enrollments));
    if ((data.new_logins || []).length) sides.appendChild(ptLogins(data.new_logins));
    if ((data.factor_changes || []).length) sides.appendChild(ptFactors(data.factor_changes));
    for (const box of unlisted) {
      if (!box) continue;
      box.classList.add('pt-unlisted');
      sides.appendChild(box);
    }
  }
  return { nq, beforeZone, afterZone: /** @type {(Node | null)[]} */ ([notAvailable ? ptAssemblages(plainDecks(data)) : null, steps, sides]) };
}

/** @param {HTMLElement} zone */
function drawCardForRender(zone) {
  const prevCurrent = ptState.current;
  const savedStackDrawn = ptState.callbacks.stackDrawn;
  ptState.callbacks.stackDrawn = () => { if (ptState.current !== prevCurrent) savedStackDrawn?.(); };
  try { drawCard(zone); } finally { ptState.callbacks.stackDrawn = savedStackDrawn; }
}

function renderForYou(/** @type {boolean} */ navigation, /** @type {{top: string, threads: string} | undefined} */ shares) {
  threadsPaint.cancel();
  const el = $('#view-pourtoi');
  const scrolls = el.closest('main');
  const here = !navigation && scrolls ? scrolls.scrollTop : null;
  const anchor = !navigation ? anchorScroll(el, scrolls) : null;
  const data = ptData || /** @type {ForYouData} */ (/** @type {unknown} */ ({ questions: [], threads: [], badge: 0 }));
  const existingLayout = !navigation ? $('.pt-layout', el) : null;
  const canPatch = !!(existingLayout && existingLayout.classList.contains('pt-p2') && $('.p2-carousel-stage', existingLayout));
  const existingMain = canPatch ? $('.pt-main', existingLayout) : null;
  const existingBottom = canPatch ? $('.pt-bottom', existingLayout) : null;
  const existingZone = canPatch && existingMain ? $('.pt-stack', existingMain) : null;

  if (canPatch && existingMain && existingBottom && existingZone) {
    const byChild = (/** @type {string} */ cls) => /** @type {HTMLElement | undefined} */ (
      [...existingMain.children].find((c) => c.classList.contains(cls))) || null;
    const prevSig = ptState.sigRendered;
    ptState.sigRendered = shares || ptParts();
    const { nq, beforeZone, afterZone } = buildMainSections(data, existingMain);
    existingLayout.classList.toggle('with-q', !!nq);
    existingMain.className = 'pt-main' + (data.guide ? ' welcomed' : '');
    const existingHeadBar = byChild('pt-fr-head-bar');
    const existingStage = byChild('p2-carousel-stage');
    const existingHistory = byChild('p2-history-panel');
    place(existingMain, [...beforeZone, existingHeadBar, existingStage, existingHistory, ...afterZone]);
    drawCardForRender(existingZone);
    if (!prevSig || ptState.sigRendered.threads !== prevSig.threads || !existingBottom.firstChild) {
      if (!ptBusy(null, existingBottom)) ptThreadsReplies(existingBottom, data);
      else {
        const wantedSig = ptState.sigRendered.threads;
        ptState.sigRendered.threads = prevSig ? prevSig.threads : '';
        redrawThreads(false, wantedSig);
      }
    }
    refreshFrieze();
  } else {
    const beforeZone = !navigation ? $('.pt-stack', el) : null;
    if (navigation) ptState.threadsEls.clear();
    clear(el);
    ptState.sigRendered = shares || ptParts();
    const { nq, beforeZone: headNodes, afterZone: tailNodes } = buildMainSections(data);
    const main = h('div', { class: 'pt-main' + (data.guide ? ' welcomed' : '') });
    for (const n of headNodes) if (n) main.appendChild(n);
    const zone = beforeZone || h('section', { class: 'pt-stack', 'aria-label': tp('pt.decisions_aria') });
    main.appendChild(zone);
    for (const n of tailNodes) if (n) main.appendChild(n);
    const bottom = h('div', { class: 'pt-bottom' });
    el.appendChild(h('div', { class: 'pt-layout' + (nq ? ' with-q' : '') }, main, bottom));
    drawCardForRender(zone);
    ptThreadsReplies(bottom, data);
    mountFrieze(/** @type {HTMLElement} */ (main.parentElement), navigation);
  }
  if (here != null && scrolls) scrolls.scrollTop = here;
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
  stepPile: move,
  followingRow,
  leaveFor,
  deferLeave,
  settleQuestion,
  offerLaterUndo,
  redraw: () => renderForYou(false),
});

window.matchMedia(FRIEZE_QUERY).addEventListener('change', () => {
  ptState.threadsEls.clear();
  if (current === 'pourtoi' && ptData) redrawThreads(true);
});

// Keep filter-change reload quiet so switched-in questions do not notify.
addEventListener('odea:context-filter', () => { forgetFrieze(); ptState.sigRendered = null; ptState.first = true; ptState.stale = true; refreshForYou('geste'); });
addEventListener('odea:spaces-loaded', refreshForYouSpaceBadges);
addEventListener('odea:lang', refreshForYouSpaceBadges);
