/*
 * Odea v2 — the user's interface, decks-screen-review.js:
 * the review rounds of the deck screen: the tabs of the rounds, and the reopening of a closed thread.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, h } from '../core/core.js';
import { deckRoundTabs, isCard, threadReopenPath } from './decks-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */

/**
 * What `createDeckReview` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'roundTabsEl' | 'isPastRound' | 'read' | 'local' | 'tid' | 'thread' | 'onThread' | 'lineState' | 'setBanner' | 'drawActions' | 'draw' | 'actionError'>} DeckReviewArgs
 * @typedef {DeckReviewArgs & Pick<DeckDeps, 'reopenThread'> & { reopeningThread: boolean,
 *   drawRoundTabs: (...args: Parameters<(() => void)>) => ReturnType<typeof drawRoundTabsOf> }} DeckReviewCtx
 */

/**
 * @param {DeckReviewCtx} ctx
 */
function drawRoundTabsOf(ctx) {
  const { state, roundTabsEl, isPastRound, read } = ctx;
  const tabs = deckRoundTabs(state.doc, state.latestRound, state.allRounds);
  roundTabsEl.hidden = tabs.length <= 1;
  if (roundTabsEl.hidden) { clear(roundTabsEl); return; }
  const activeN = state.selectedRound !== null ? state.selectedRound : state.latestRound;
  const liveBlocks = (state.blocks || []).filter(isCard);
  const liveCount = liveBlocks.length;
  const allImages = liveCount > 0 && liveBlocks.every((b) => b.type === 'attachment' && b.attachment && /^image\//.test(b.attachment.type || ''));
  const hintText = isPastRound()
    ? tp('te.round_past_ro', { n: state.selectedRound })
    : tp('te.round_history_hint', { n: 1 });
  clear(roundTabsEl).append(
    ...tabs.map((tab) => {
      const on = tab.n === activeN;
      const suffix = tab.reviewed
        ? tp('te.round_reviewed')
        : (tab.current ? tn(allImages ? 'docs.images_count' : 'docs.blocks', liveCount) : tp('te.round_open'));
      const btn = h('button', {
        class: `chip trv-round-tab${on ? ' on' : ''}`,
        type: 'button',
        role: 'tab',
        'aria-selected': String(on),
        dataset: { round: String(tab.n) },
        text: `${tp('docs.round_n', { n: tab.n })} · ${suffix}`,
      });
      btn.addEventListener('click', () => {
        const nextRound = tab.current ? null : tab.n;
        if (nextRound === state.selectedRound) return;
        state.selectedRound = nextRound;
        state.sig = '';
        read();
      });
      return btn;
    }),
    h('span', { class: 'trv-round-hint faint', text: hintText }),
  );
  // phones: the rounds scroll on one line, the shown one in sight
  const shownTab = /** @type {HTMLElement | null} */ (roundTabsEl.querySelector('.trv-round-tab.on'));
  if (state.mode === 'mobile' && shownTab) roundTabsEl.scrollLeft = Math.max(0, shownTab.offsetLeft - 12);
}

/**
 * @param {DeckReviewCtx} ctx
 * @param {HTMLButtonElement | null} [triggerBtn]
 */
async function reopenThreadOf(ctx, triggerBtn = null) {
  const { state, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError } = ctx;
  if (ctx.reopeningThread || local.threadState !== 'closed') return;
  ctx.reopeningThread = true;
  if (triggerBtn) triggerBtn.disabled = true;
  try {
    /** @type {Routes['POST /api/v3/admin/threads/{thread_id}/reopen']} */
    const updated = await api('POST', threadReopenPath(tid), { reason: tp('te.reopen_from_doc_reason') });
    if (state.unmounted) return;
    local.threadState = (updated && updated.state) || 'open';
    if (thread) thread.state = local.threadState;
    if (onThread) {
      onThread(updated && updated.id ? updated : (thread ? { ...thread, state: local.threadState } : { id: tid, state: local.threadState }));
    }
    lineState.hidden = true;
    state.sig = '';
    local.actionsSig = '';
    state.composerSig = '';
    setBanner();
    drawActions();
    draw(true);
  } catch (e) {
    if (triggerBtn && triggerBtn.isConnected) triggerBtn.disabled = false;
    actionError(e);
  } finally {
    ctx.reopeningThread = false;
  }
}

/**
 * the review rounds of the deck screen: the tabs of the rounds, and the reopening of a closed thread.
 * @param {DeckReviewArgs} deps
 */
export function createDeckReview({
  state, roundTabsEl, isPastRound, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError,
}) {
  // the methods join just below
  const ctx = /** @type {DeckReviewCtx} */ ({ state, roundTabsEl, isPastRound, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError, reopeningThread: false });
  /** @type {DeckReviewCtx['drawRoundTabs']} */
  const drawRoundTabs = () => drawRoundTabsOf(ctx);
  /** @type {DeckDeps['reopenThread']} */
  const reopenThread = (triggerBtn) => reopenThreadOf(ctx, triggerBtn);
  Object.assign(ctx, { drawRoundTabs, reopenThread });

  return { drawRoundTabs, reopenThread };
}
