
import { api, clear, h } from '../core/core.ts';
import { threadReopenPath } from './decks-pure.ts';
import { versionLine } from './decks-version-pure.ts';
import { readerGesture } from './decks-answer-pure.ts';
import { tp } from '../i18n/i18n-pure.js';

export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;

export type Routes = import('../../../tests/front/types/api.generated.js').Routes;

export type DeckReviewArgs = Pick<DeckDeps, 'state' | 'roundTabsEl' | 'read' | 'local' | 'tid' | 'thread' | 'onThread' | 'lineState' | 'setBanner' | 'drawActions' | 'draw' | 'actionError'>;
export type DeckReviewCtx = DeckReviewArgs & Pick<DeckDeps, 'reopenThread'> & { reopeningThread: boolean,
   drawRoundTabs: (...args: Parameters<(() => void)>) => ReturnType<typeof drawRoundTabsOf> };

function drawRoundTabsOf(ctx: DeckReviewCtx) {
  const { state, roundTabsEl, read } = ctx;
  const line = versionLine({
    shown: state.doc?.round || 1,
    newest: state.latestRound,
    selectedRound: state.selectedRound,
    heldRound: state.heldRound,
    view: state.doc?.version_view,
  });
  roundTabsEl.hidden = !line;
  clear(roundTabsEl);
  if (!line) return;
  const go = (text: string, selected: number | null, release = false) => {
    const b = h('button', { class: 'chip trv-round-tab', type: 'button', text });
    b.addEventListener('click', () => {
      state.selectedRound = selected;
      if (release) {
        state.heldRound = null;
        state.doc = null;
      }
      state.sig = '';
      read();
    });
    return b;
  };
  const say = (text: string) => h('span', { class: 'trv-round-hint faint', text });
  roundTabsEl.append(...[
    line.reading ? say(tp('te.round_past_ro', { n: line.reading })) : null,
    line.previous ? go(tp('te.version_previous'), line.previous) : null,
    line.reading ? go(tp('te.version_back'), null) : null,
    line.newer ? say(tp('te.version_newer')) : null,
    line.newer ? go(tp('te.version_see'), null, true) : null,
    line.removed.length ? say(tp('te.version_removed', { list: line.removed.join(', ') })) : null,
  ].filter((x) => x !== null));
}

async function reopenThreadOf(ctx: DeckReviewCtx, triggerBtn: HTMLButtonElement | null = null) {
  const { state, local, tid, thread, onThread, read, lineState, setBanner, drawActions, draw, actionError } = ctx;
  if (ctx.reopeningThread || local.threadState !== 'closed') return;
  ctx.reopeningThread = true;
  if (triggerBtn) triggerBtn.disabled = true;
  try {
    const updated: Routes['POST /api/v3/admin/threads/{thread_id}/reopen'] = await readerGesture(state, read, () => api('POST', threadReopenPath(tid), { reason: tp('te.reopen_from_doc_reason') }));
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

export function createDeckReview({
  state, roundTabsEl, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError,
}: DeckReviewArgs) {
  const ctx = ({ state, roundTabsEl, read, local, tid, thread, onThread, lineState, setBanner, drawActions, draw, actionError, reopeningThread: false } as DeckReviewCtx);
  const drawRoundTabs: DeckReviewCtx['drawRoundTabs'] = () => drawRoundTabsOf(ctx);
  const reopenThread: DeckDeps['reopenThread'] = (triggerBtn) => reopenThreadOf(ctx, triggerBtn);
  Object.assign(ctx, { drawRoundTabs, reopenThread });

  return { drawRoundTabs, reopenThread };
}
