
import { $, $$, all, api, afterAction, clear, errorBox, fmtHM, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { appEl, current, getCurrentUser } from '../shell/state.ts';
import { welcomeName } from '../threads/newcomer-guide-pure.ts';
import { applyForYouValues, concerns, forYouSessionIds } from '../core/session-values-pure.ts';
import { tracked } from '../threads/thread-cards.ts';
import { contextAlerts } from '../sessions/sessions-pure.ts';
import { rememberRefs } from '../messages/messages.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { newQuestionsToNotify, referenceTexts, followedThread, screenData, waitingCounts } from './for-you-pure.ts';
import { t } from '../i18n/i18n.ts';
import { currentSpaces } from '../core/context-filter.ts';
import { spaceBadgeView } from '../core/context-filter-pure.ts';
import { PT_STORE, ptState, ptDone, ptRemaining, ptParts, ptTopPart, updateForYouBadge, ageQuestion, shortAge, forYouTitle, heroSentence, dropRetiredLater } from './for-you-shared.ts';
import { awaitingClickCount } from '../machines/launch-consent-pure.ts';
import { ptPost } from './for-you-post.ts';
import { alertsPills, notifyQuestions, closeSettledAlerts, forgetAlerts } from './for-you-alerts.ts';
import { stopCountdowns } from './for-you-cadence.ts';
import { autoAnswersBar } from './auto-answers.ts';
import { newcomerGuide } from '../threads/newcomer-guide.ts';
import { PROGRESS_CHECK, ptQuestion } from './for-you-questions.ts';
import { createHeldPaint } from './for-you-paint-pure.ts';
import { createForYouRefreshCoalescer } from './for-you-refresh-pure.ts';
import { afterCard } from './for-you-card.ts';
import { followingRow, leaveFor, deferLeave, settleQuestion, forgetFrieze, mountFrieze, redrawOpen, refreshFrieze, showCurrent, move } from './for-you-frieze.ts';
import { wholeTitle, writeTitle } from './for-you-system-card.ts';
import { restoreSysSections } from './for-you-sys.ts';
import { systemKeys } from './for-you-system-pure.ts';
import { deckEntries, plainDecks } from './for-you-deck-pure.ts';
import { acceptRead, dropCard, forYouStep, startRead, type ForYouEffect } from './for-you-gestures-pure.ts';
import { redrawBlocked } from './for-you-pile-pure.ts';
import { ptAlertsContext, updateForYouGauges, ptAssemblages, sessionsSilent } from './for-you-ops.ts';
import { secretApprovalsBox } from './for-you-secret-approval.ts';
import { sessionEndsBox } from './for-you-session-end.ts';
import { ptCodeShort } from './for-you-governance.ts';

export type ForYouData = import('./for-you-sections-pure.ts').ForYouData;
export type Payload = import('./for-you-sections-pure.ts').Payload;
export type Question = import('./for-you-sections-pure.ts').Question;
export type Navigation = boolean | 'geste' | null | undefined;

export let ptData = (null as ForYouData | null);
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

function place(parent: Element, wanted: (Node | null | undefined)[]) {
  const nodes = (wanted.filter(Boolean) as Node[]);
  const keep = new Set(nodes);
  for (const node of [...parent.childNodes]) if (!keep.has(node)) parent.removeChild(node);
  nodes.forEach((node, i) => {
    if (parent.childNodes[i] !== node) parent.insertBefore(node, parent.childNodes[i] || null);
  });
}

/**
 * Do not redraw a view where the user is writing (typing, draft, open confirmation, or send
 * in flight) so clicks and typed input are not lost; badges and notices still update.
 */
function ptBusy(navigation: Navigation, root?: HTMLElement) {
  const el = root || $('#view-pourtoi');
  if (!el) return false;
  const active = document.activeElement;
  return redrawBlocked({
    pressed: ptState.press,
    checkedOption: $$('.pt-q:not(.envoi) .pt-opt input', el).some((b) => b.checked),
    openConfirm: !!$('.confirm:not([hidden])', el),
    openMenu: !!$('.pt-management:not([hidden]), .pt-more-menu:not([hidden])', el),
    unsavedText: !!$$('.pt-q[data-dirty]', el).length,
    swiping: !!$('.pt-card.swipe', el),
    sending: !!ptState.sends.size,
    typing: !!(active && el.contains(active) && (active.tagName === 'INPUT' || active.tagName === 'TEXTAREA')),
  }, navigation);
}

function applyBadge(count: number) {
  if (ptData) ptData.badge = count;
  updateForYouBadge(count);
}

function showBadge(effects: ForYouEffect[]) {
  for (const effect of effects) if (effect.type === 'badge') applyBadge(effect.count);
}

function forgetCard(rid: number) {
  showBadge(dropCard(ptState, rid));
}

function ptWithdrawnHere(rid: number, doneKey: number | string = rid, settlement: import('./for-you-shared.ts').QuestionSettlement | null = null) {
  const drawn = ptState.sigRendered;
  const aDay = drawn !== null && ptTopPart() === drawn.top;
  const q = ptData?.questions?.find((x) => x.request_id === rid) || null;
  const next = ptState.callbacks.followingRow(rid);
  showBadge(forYouStep(ptState, { type: 'withdrawn', rid, doneKey }));
  const settled = settlement && settlement.answered_at && !settlement.answered_by_name
    ? { ...settlement, answered_by_name: getCurrentUser()?.display_name || getCurrentUser()?.login || tp('frise.you') }
    : settlement;
  ptState.callbacks.settleQuestion?.(q, settled);
  if (next) ptState.callbacks.leaveFor(next, 450);
  else afterCard(rid);
  if (aDay) { drawn.top = ptTopPart(); ptUpdateOnPlace(); }
  window.dispatchEvent?.(new CustomEvent('odea:pourtoi'));
}

function ptUpdateOnPlace(syncFrieze: boolean = true) {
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
  const { nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nse, nsa, nke } = waitingCounts(ptData,
    ptRemaining() + deckEntries(ptData).length);
  const nlc = awaitingClickCount(ptData.launch_consents || []);
  if (title) writeTitle(title, forYouTitle(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc, nse, nsa, nke), nq);
  const ctx = $('.pt-ctx', el);
  if (ctx) write(ctx, heroSentence(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc, nse, nsa, nke));
  for (const q of ptData.questions) {
    const m = $(`.pt-q[data-rid="${q.request_id}"] .pt-qmeta`, el);
    if (m) write(m, ageQuestion(q));
    for (const a of $$(`.pt-cage[data-rid="${q.request_id}"]`, el)) write(a, shortAge(q));
  }
}

function write(node: HTMLElement, text: string) {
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

async function executeRefreshForYou(navigation?: Navigation, options?: unknown, ready?: unknown) {
  const opts = (options as import('../core/core-pure.ts').ReadOptions | undefined);
  if (document.hidden || appEl?.hidden) return;
  const seq = startRead(ptState);
  let data: Payload & {code_to_set?: string};
  try {
    // Boot and screen registry pass ready untyped.
    data = await ((ready as Promise<Payload> | undefined) || api('GET', '/api/v3/ui/for-you', undefined, opts));
  } catch (e) {
    if (errorStatus(e) === 401 || seq !== ptState.seq) return;
    ptState.err = e;
    if (current !== 'pourtoi') return;
    if (ptState.sigRendered !== null && ptData) ptUpdateOnPlace(false);
    else if (!ptBusy(navigation)) renderForYou(navigation === true);
    return;
  }
  if (seq !== ptState.seq) return;
  rememberRefs(data && data.refs, referenceTexts((data && data.questions) || []));
  ptState.err = null;
  let threads: import('./for-you-sections-pure.ts').ForYouThread[] = data.threads || [];
  const aFollow = tracked().filter((tid: number) => !threads.some((f) => f.thread_id === tid));
  if (aFollow.length) {
    try {
      const openList = await all('/api/v3/threads?state=open', opts);
      threads = threads.concat(openList.items
        .filter((item: import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem) => aFollow.includes(item.id))
        .map(followedThread));
    } catch (e) { /* followed threads will wait for the next read */ }
  }
  const left = acceptRead(ptState, seq, data);
  if (!left) return;
  const questions = (left.questions as Question[]);
  const newEntries = newQuestionsToNotify(questions, ptState.seen, ptState.first);
  ptState.first = false;
  ptData = screenData({ ...data, decks: (left.decks as Payload['decks']), badge: (left.badge as number) }, questions, threads);
  ptState.data = ptData;
  ptState.readAt = new Date();
  ptState.stale = false;
  updateForYouBadge(ptData.badge);
  closeSettledAlerts(questions);
  if (newEntries.length) notifyQuestions(newEntries);
  ptCollect(questions);
  window.dispatchEvent(new CustomEvent('odea:pourtoi'));
  if (current !== 'pourtoi') return;
  const shares = ptParts();
  if (navigation !== true && ptState.sigRendered !== null && shares.top === ptState.sigRendered.top) {
    ptUpdateOnPlace(false);
    return;
  }
  if (!ptBusy(navigation)) renderForYou(navigation === true, shares);
  else { ptUpdateOnPlace(); topPaint.request(); }
}

const refreshCoalescer = createForYouRefreshCoalescer({
  run: (navigation, options, ready) => executeRefreshForYou(navigation, options, ready),
  hidden: () => document.hidden || !!appEl?.hidden,
});

dropRetiredLater();

export async function refreshForYou(navigation?: Navigation, options?: unknown, ready?: unknown) {
  if (document.hidden || appEl?.hidden) return;
  if (navigation === true && ptData && !ptState.stale && !ptBusy(true)) {
    renderForYou(true);
    navigation = undefined;
  }
  return refreshCoalescer.request(navigation, options, ready);
}

// The lock screen does not reload the page: nothing read or drawn here outlives the session.
// A read still in flight is dropped too.
export function forgetForYou() {
  ptState.seq++;
  forgetAlerts();
  stopCountdowns();
  ptState.gone.clear();
  refreshCoalescer.reset();
  ptData = null;
  ptState.data = null;
  ptState.readAt = null;
  ptState.sigRendered = null;
  topPaint.cancel();
  forgetFrieze();
  clear($('#view-pourtoi'));
}

const topPaint = createHeldPaint({
  active: () => current === 'pourtoi' && !!ptData,
  busy: () => ptBusy(null),
  paint: () => { if (ptData) renderForYou(false, ptParts()); },
});

afterAction('pourtoi', (scope: import('../core/change-pure.ts').ChangeScope) => {
  if (concerns(scope, forYouSessionIds(ptData))) refreshCoalescer.requestFromChange(scope);
});

const askedSessions = new Set<number>();

addEventListener('odea:decks-gone', (ev) => {
  const sent = ((ev as CustomEvent).detail as import('../core/change-pure.ts').GoneDeck[]);
  let dropped = false;
  for (const { id, thread } of sent) {
    const effects = forYouStep(ptState, { type: 'deck_gone', id, thread });
    showBadge(effects);
    if (effects.some((effect) => effect.type === 'redraw_pile')) dropped = true;
  }
  if (!dropped) return;
  if (ptState.sigRendered) ptState.sigRendered.top = '';
  ptUpdateOnPlace();
  window.dispatchEvent?.(new CustomEvent('odea:pourtoi'));
});

addEventListener('odea:values', (ev) => {
  if (appEl?.hidden || !ptData) return;
  const { reread, changed } = applyForYouValues(ptData, (ev as CustomEvent).detail, askedSessions);
  if (changed) {
    updateForYouGauges(ptData);
    if (ptState.sigRendered !== null) ptState.sigRendered.top = ptTopPart();
  }
  if (reread) refreshCoalescer.requestFromChange({ threads: false, pourtoi: true, sessions: false, network: false, thread: null, stream: true });
});

function ptCollect(questions: Question[]) {
  const aliveOnes = new Set(questions.map((q) => String(q.request_id)));
  const waits = new Set(systemKeys(ptData));
  for (const key of ptState.sysSettled) if (!waits.has(key)) ptState.sysSettled.delete(key);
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

function updateHeroInPlace(hero: HTMLElement, heroTitle: string, decisions: number, heroLine: string, hasWaiters: boolean) {
  hero.classList.toggle('vide', !hasWaiters);
  const h1 = $('.pt-h1', hero);
  if (h1) writeTitle(h1, heroTitle, decisions);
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

function buildMainSections(data: ForYouData, existingMain: HTMLElement | null = null) {
  const { nq, nc, not, notAvailable, np, deco, nd, npa, npi, ngp, nur, nlc: nlcCards, nse, nsa, nke } = waitingCounts(data,
    data.questions.filter((q) => !ptState.done.has(q.request_id)).length + deckEntries(data).length);
  const nlc = awaitingClickCount(data.launch_consents || []);
  const alerts = contextAlerts(data.context_sessions);
  const unreadNote = unreadSentence(data.unread);
  const hasWaiters = !!(nq || nc || not || notAvailable || np || nd || npa || npi || ngp || nur || nlcCards || nse || nsa || nke);

  let heroTitle = forYouTitle(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc, nse, nsa, nke);
  let heroLine = heroSentence(nq, nc, not, notAvailable, np, deco, npa, npi, ngp, nur, nlc, nse, nsa, nke);
  if (data.guide && wholeTitle(heroTitle, nq) === t('pt.nothing')) {
    heroTitle = tp('guide.title', { nom: welcomeName(getCurrentUser()) });
    heroLine = tp('guide.sub');
  }
  ptState.alertPills = alertsPills(data, alerts);
  const fullEmpty = !hasWaiters;
  const byClass = (cls: string) => (existingMain
    ? ([...existingMain.children].find((c) => c.classList.contains(cls)) as HTMLElement | undefined) || null : null);
  const oldBar = existingMain ? ($('.pt-hero .aa', existingMain) || byClass('aa')) : null;
  const oldHero = byClass('pt-hero');
  const hero = oldHero && !fullEmpty && !$('.pt-pill', oldHero) ? oldHero
    : h('div', { class: 'pt-hero' },
      h('div', { class: 'pt-hero-t' },
        h('div', { class: 'p2-hero-title' }, h('h1', { class: 'pt-h1' }), h('button', { class: 'p2-queue-pos', type: 'button', hidden: true })),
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
  updateHeroInPlace(hero, heroTitle, nq, heroLine, hasWaiters);

  // Generated type allows null lists on guide, but server always sends arrays.
  const guide = data.guide ? newcomerGuide((data.guide as Parameters<typeof newcomerGuide>[0]), { redraw: () => {}, reload: () => refreshForYou('geste') }) : null;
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
  const beforeZone = ([
    unreadNote ? h('div', { class: 'error-line', role: 'status', text: unreadNote }) : null,
    hero, guide, errBox, secretApprovalsBox(data.secret_approvals || [], () => refreshForYou('geste')),
    sessionEndsBox(data.session_ends || [], () => refreshForYou('geste')), then,
  ] as (Node | null)[]);

  const unlisted = [data.short_code ? ptCodeShort(data.code_to_set) : null, alerts.length ? ptAlertsContext(alerts) : null];
  const hasSides = unlisted.some(Boolean);
  const oldSides = byClass('pt-sides');
  const sides = !hasSides && oldSides && !oldSides.firstChild ? oldSides : h('div', { class: 'pt-sides' });
  for (const box of unlisted) {
    if (!box) continue;
    box.classList.add('pt-unlisted');
    sides.appendChild(box);
  }
  return { nq, beforeZone, afterZone: ([notAvailable ? ptAssemblages(plainDecks(data)) : null, sides] as (Node | null)[]) };
}

function renderForYou(navigation: boolean, shares?: {top: string, threads: string}) {
  topPaint.cancel();
  const el = $('#view-pourtoi');
  const scrolls = el.closest('main');
  const here = !navigation && scrolls ? scrolls.scrollTop : null;
  const anchor = !navigation ? anchorScroll(el, scrolls) : null;
  const data = ptData || (({ questions: [], threads: [], badge: 0 } as unknown) as ForYouData);
  const existingLayout = !navigation ? $('.pt-layout', el) : null;
  const canPatch = !!(existingLayout && existingLayout.classList.contains('pt-p2') && $('.p2-carousel-stage', existingLayout));
  const existingMain = canPatch ? $('.pt-main', existingLayout) : null;
  const existingZone = canPatch && existingMain ? $('.pt-stack', existingMain) : null;

  if (canPatch && existingMain && existingZone) {
    const byChild = (cls: string) => (
      [...existingMain.children].find((c) => c.classList.contains(cls)) as HTMLElement | undefined) || null;
    ptState.sigRendered = shares || ptParts();
    const existingRibbon = byChild('pt-fr-ribbon');
    const existingHeadBar = byChild('pt-fr-head-bar');
    const existingStage = byChild('p2-carousel-stage');
    const existingHistory = byChild('p2-history-panel');
    restoreSysSections(existingStage);
    const { nq, beforeZone, afterZone } = buildMainSections(data, existingMain);
    existingLayout.classList.toggle('with-q', !!nq);
    existingMain.className = 'pt-main' + (data.guide ? ' welcomed' : '');
    place(existingMain, [...beforeZone, existingRibbon, existingHeadBar, existingStage, existingHistory, ...afterZone]);
    redrawOpen(existingZone);
    refreshFrieze();
  } else {
    const beforeZone = !navigation ? $('.pt-stack', el) : null;
    clear(el);
    ptState.sigRendered = shares || ptParts();
    const { nq, beforeZone: headNodes, afterZone: tailNodes } = buildMainSections(data);
    const main = h('div', { class: 'pt-main' + (data.guide ? ' welcomed' : '') });
    for (const n of headNodes) if (n) main.appendChild(n);
    const zone = beforeZone || h('section', { class: 'pt-stack', 'aria-label': tp('pt.decisions_aria') });
    main.appendChild(zone);
    for (const n of tailNodes) if (n) main.appendChild(n);
    el.appendChild(h('div', { class: 'pt-layout' + (nq ? ' with-q' : '') }, main));
    redrawOpen(zone);
    mountFrieze((main.parentElement as HTMLElement), navigation);
  }
  if (here != null && scrolls) scrolls.scrollTop = here;
  if (anchor) anchor();
}

function anchorScroll(el: HTMLElement, scrolls: HTMLElement | null) {
  if (!scrolls || scrolls.scrollTop <= 0) return null;
  const top = scrolls.getBoundingClientRect().top;
  const view = $$('.pt-card.above', el).find((c) => c.getBoundingClientRect().bottom > top);
  if (!view) return null;
  const offset = view.getBoundingClientRect().top - top;
  return () => {
    const after = $('.pt-card.above', el);
    if (!after) return;
    const gap = after.getBoundingClientRect().top - top - offset;
    if (gap) scrolls.scrollTop += gap;
  };
}

Object.assign(ptState.callbacks, {
  refreshForYou,
  ptWithdrawnHere,
  forgetCard,
  applyBadge,
  ptUpdateOnPlace,
  ptQuestion,
  ptPost,
  redrawOpen,
  showCurrent,
  stepPile: move,
  followingRow,
  leaveFor,
  deferLeave,
  settleQuestion,
  redraw: () => renderForYou(false),
});

// Keep filter-change reload quiet so switched-in questions do not notify.
addEventListener('odea:context-filter', () => { forgetFrieze(); ptState.seq++; ptState.sigRendered = null; ptState.first = true; ptState.stale = true; refreshForYou('geste'); });
addEventListener('odea:spaces-loaded', refreshForYouSpaceBadges);
addEventListener('odea:lang', refreshForYouSpaceBadges);
