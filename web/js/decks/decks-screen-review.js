/*
 * Odea v2 — the user's interface, decks-screen-review.js:
 * the versions of the deck screen: the line about versions, and the reopening of a closed thread.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, h } from '../core/core.js';
import { threadReopenPath } from './decks-pure.js';
import { versionLine } from './decks-version-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */

/**
 * What `createDeckReview` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'roundTabsEl' | 'read' | 'local' | 'tid' | 'thread' | 'onThread' | 'lineState' | 'setBanner' | 'drawActions' | 'draw' | 'actionError'>} DeckReviewArgs
 * @typedef {DeckReviewArgs & Pick<DeckDeps, 'reopenThread'> & { reopeningThread: boolean,
 *   drawRoundTabs: (...args: Parameters<(() => void)>) => ReturnType<typeof drawRoundTabsOf> }} DeckReviewCtx
 */

/**
 * @param {DeckReviewCtx} ctx
 */
function drawRoundTabsOf(ctx) {
  const { state, roundTabsEl, read } = ctx;
  const line = versionLine({
    shown: state.doc?.round || 1,
    newest: state.latestRound,
    selectedRound: state.selectedRound,
    heldRound: state.heldRound,
    view: /** @type {import('./decks-version-pure.js').VersionView | undefined} */ (/** @type {any} */ (state.doc)?.version_view),
  });
  roundTabsEl.hidden = !line;
  clear(roundTabsEl);
  if (!line) return;
  const go = (/** @type {string} */ text, /** @type {number | null} */ selected) => {
    const b = h('button', { class: 'chip trv-round-tab', type: 'button', text });
    b.addEventListener('click', () => {
      state.selectedRound = selected;
      if (selected === null) {
        state.heldRound = null;
        state.doc = null;
      }
      state.sig = '';
      read();
    });
    return b;
  };
  const say = (/** @type {string} */ text) => h('span', { class: 'trv-round-hint faint', text });
  roundTabsEl.append(...[
    line.reading ? say(tp('te.round_past_ro', { n: line.reading })) : null,
    line.previous ? go(tp('te.version_previous'), line.previous) : null,
    line.reading ? go(tp('te.version_back'), null) : null,
    line.newer ? say(tp('te.version_newer')) : null,
    line.newer ? go(tp('te.version_see'), null) : null,
    line.removed.length ? say(tp('te.version_removed', { list: line.removed.join(', ') })) : null,
  ].filter((x) => x !== null));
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
 * the versions of the deck screen: the line about versions, and the reopening of a closed thread.
 * @param {DeckReviewArgs} deps
 */
export function createDeckReview({
  state, roundTabsEl, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError,
}) {
  // the methods join just below
  const ctx = /** @type {DeckReviewCtx} */ ({ state, roundTabsEl, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError, reopeningThread: false });
  /** @type {DeckReviewCtx['drawRoundTabs']} */
  const drawRoundTabs = () => drawRoundTabsOf(ctx);
  /** @type {DeckDeps['reopenThread']} */
  const reopenThread = (triggerBtn) => reopenThreadOf(ctx, triggerBtn);
  Object.assign(ctx, { drawRoundTabs, reopenThread });

  return { drawRoundTabs, reopenThread };
}
