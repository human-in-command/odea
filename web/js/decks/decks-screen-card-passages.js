/*
 * Odea v2 — decks-screen-card-passages.js: text selection, floating "Comment"
 * action, passage quote helpers, and anchored passage highlights inside deck cards,
 * extracted from decks-screen.js.
 */

import { h } from '../core/core.js';
import {
  isSection, remarksLabel, anchorOf, passageMarks, nodeSlice, selectionOffsets,
} from './decks-pure.js';
import { abbreviate } from './decks-screen-shared.js';
import { onlyOpenField } from './decks-fields-pure.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-screen-shared.js').PassageSelection} PassageSelection */

/**
 * What `createCardPassages` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'center' | 'stack' | 'cardFlow' | 'selBar' | 'canWrite' | 'block' | 'readOnlyReasonFor' | 'textModel' | 'openSheet' | 'choose' | 'draw' | 'openBlockModal' | 'showBar'>} CardPassagesArgs
 * @typedef {CardPassagesArgs & Pick<DeckDeps, 'commentPassage' | 'openPassageDiscussion' | 'passageQuote' | 'pendingPassage' | 'paintCardPassages'> & { cardSel: PassageSelection | null, cardSelTimer: ReturnType<typeof setTimeout> | undefined,
 *   cardBody: (...args: Parameters<((a0: Element) => void)>) => ReturnType<typeof cardBodyOf>,
 *   cardSelection: (...args: Parameters<((a0: HTMLElement) => void)>) => ReturnType<typeof cardSelectionOf>,
 *   hideCardFlow: (...args: Parameters<(() => void)>) => ReturnType<typeof hideCardFlowOf>,
 *   updateCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof updateCardSelectionOf>,
 *   onCardScroll: (...args: Parameters<(() => void)>) => ReturnType<typeof onCardScrollOf>,
 *   onCardPress: (...args: Parameters<((a0: Event) => void)>) => ReturnType<typeof onCardPressOf>,
 *   onCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof onCardSelectionOf>,
 *   commentCurrentCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof commentCurrentCardSelectionOf>,
 *   stopCardPassages: (...args: Parameters<(() => void)>) => ReturnType<typeof stopCardPassagesOf> }} CardPassagesCtx
 */

/**
 * The rendered text of a block card, where a passage can be selected.
 * @param {CardPassagesCtx} ctx
 * @param {Element} art
 */
function cardBodyOf(ctx, art) {
  return art.querySelector(':scope > .trv-text > .msg-body');
}

/**
 * The selection, if it fits within the text of one block card that can receive a remark.
 * @param {CardPassagesCtx} ctx
 * @param {HTMLElement} zone
 */
function cardSelectionOf(ctx, zone) {
  const { canWrite, block, readOnlyReasonFor, textModel, cardBody } = ctx;
  const s = getSelection();
  if (!s || s.isCollapsed || !s.rangeCount || !canWrite()) return null;
  const r = s.getRangeAt(0);
  const c = r.commonAncestorContainer;
  const el = /** @type {Element|null} */ (c.nodeType === 1 ? c : c.parentElement);
  const body = el && el.closest('.msg-body');
  const art = /** @type {HTMLElement|null} */ (body && body.closest('.trv-part[data-bloc], .trv-card[data-bloc]'));
  if (!art || !zone.contains(art) || cardBody(art) !== body) return null;
  const b = block(Number(art.dataset.bloc));
  if (!b || b.archived || b.type === 'attachment' || isSection(b) || readOnlyReasonFor(b)) return null;
  const m = textModel(body);
  const off = selectionOffsets(m.nodes.map((n, i) => ({
    start: m.starts[i], length: n.data.length, touched: r.intersectsNode(n),
    from: n === r.startContainer ? r.startOffset : null, to: n === r.endContainer ? r.endOffset : null,
  })));
  if (!off) return null;
  const anchor = anchorOf(m.text, off.start, off.end);
  return anchor ? { block: b.id, anchor, range: r.cloneRange() } : null;
}

/**
 * @param {CardPassagesCtx} ctx
 */
function hideCardFlowOf(ctx) {
  const { cardFlow } = ctx;
  cardFlow.hidden = true; ctx.cardSel = null;
}

/**
 * Desktop: "Comment" above the first line of the selection.
 * @param {CardPassagesCtx} ctx
 */
function updateCardSelectionOf(ctx) {
  const { state, center, cardFlow, cardSelection, hideCardFlow } = ctx;
  if (state.unmounted || state.mode !== 'bureau') return;
  const sel = cardSelection(center);
  const ls = sel ? [...sel.range.getClientRects()].filter((x) => x.width > 1) : [];
  if (!ls.length) { hideCardFlow(); return; }
  ctx.cardSel = sel;
  cardFlow.hidden = false;
  const l = ls[0];
  cardFlow.style.left = `${Math.round(Math.max(8, l.left + l.width / 2 - cardFlow.offsetWidth / 2))}px`;
  cardFlow.style.top = `${Math.round(Math.max(8, l.top - cardFlow.offsetHeight - 10))}px`;
}

// the button is fixed to the screen: any scroll (the column or the page) puts it away
/**
 * @param {CardPassagesCtx} ctx
 */
function onCardScrollOf(ctx) {
  const { cardFlow, hideCardFlow } = ctx;
  if (!cardFlow.hidden) hideCardFlow();
}

/**
 * @param {CardPassagesCtx} ctx
 * @param {Event} ev
 */
function onCardPressOf(ctx, ev) {
  const { cardFlow, hideCardFlow } = ctx;
  if (!cardFlow.hidden && !(/** @type {Element} */ (ev.target).closest && /** @type {Element} */ (ev.target).closest('.trv-flow'))) hideCardFlow();
}

// phones: the selection shows the "Comment" bar
/**
 * @param {CardPassagesCtx} ctx
 */
function onCardSelectionOf(ctx) {
  const { state, stack, selBar, showBar, cardSelection } = ctx;
  if (state.unmounted || state.mode !== 'mobile' || state.sheetOpen) return;
  clearTimeout(ctx.cardSelTimer);
  const sel = cardSelection(stack);
  if (sel) { showBar(sel); return; }
  if (!selBar.hidden) ctx.cardSelTimer = setTimeout(() => showBar(null), 400);
}

/**
 * Opens the input of the block on the selected passage, which it quotes.
 * @param {CardPassagesCtx} ctx
 * @param {PassageSelection | null} sel
 */
function commentPassageOf(ctx, sel) {
  const { state, center, canWrite, openSheet, choose, draw, hideCardFlow } = ctx;
  if (!sel || !canWrite()) return;
  hideCardFlow();
  const s = getSelection();
  if (s) s.removeAllRanges();
  state.cardPassage = { block: sel.block, anchor: sel.anchor };
  if (state.mode === 'mobile') {
    state.target = sel.block;
    state.composerSig = '';
    openSheet(true);
    return;
  }
  state.openInputs = onlyOpenField(sel.block);
  choose(sel.block, false);
  draw(true);
  const ta = /** @type {HTMLElement | null} */ (center.querySelector(`.trv-inline-ta[data-bloc="${sel.block}"]`));
  if (ta) {
    ta.focus({ preventScroll: true });
    (ta.closest('.trv-inline-box') || ta).scrollIntoView({ block: 'nearest' });
  }
}

/**
 * @param {CardPassagesCtx} ctx
 */
function commentCurrentCardSelectionOf(ctx) {
  const { cardFlow, commentPassage } = ctx;
  if (cardFlow.hidden) ctx.updateCardSelection();
  if (!ctx.cardSel || cardFlow.hidden) return false;
  commentPassage(ctx.cardSel);
  return true;
}

/**
 * A highlighted passage opens the discussion of its block.
 * @param {CardPassagesCtx} ctx
 * @param {number} id
 */
function openPassageDiscussionOf(ctx, id) {
  const { state, openSheet, openBlockModal } = ctx;
  if (state.mode === 'bureau') { openBlockModal(id); return; }
  state.cardPassage = null;
  state.target = id;
  state.composerSig = '';
  openSheet(true);
}

/**
 * The quote of a passage, above an input or a remark.
 * @param {CardPassagesCtx} ctx
 * @param {{ quote?: unknown } | null | undefined} anchor
 * @param {number} n
 * @param {string} [cls]
 */
function passageQuoteOf(ctx, anchor, n, cls = 'trv-pc-quoted') {
  return (anchor && anchor.quote
  ? h('div', { class: cls, text: `« ${abbreviate(String(anchor.quote), n)} »` }) : null);
}

/**
 * The passage awaiting its remark on block `id`, if any.
 * @param {CardPassagesCtx} ctx
 * @param {number} id
 */
function pendingPassageOf(ctx, id) {
  const { state } = ctx;
  return (state.cardPassage && state.cardPassage.block === id ? state.cardPassage : null);
}

/**
 * Highlights, in each block card of `zone`, the passages its open remarks are anchored on
 * (decks-pure `passageMarks`); a rendering reuses the bodies, so the old marks go first.
 * @param {CardPassagesCtx} ctx
 * @param {HTMLElement} zone
 */
function paintCardPassagesOf(ctx, zone) {
  const { block, textModel, cardBody } = ctx;
  for (const art of zone.querySelectorAll('.trv-card[data-bloc], .trv-part[data-bloc]')) {
    const body = cardBody(art);
    if (!body) continue;
    const old = body.querySelectorAll('mark.trv-pas');
    if (old.length) {
      for (const mk of old) mk.replaceWith(...mk.childNodes);
      body.normalize();
    }
    const b = block(Number(/** @type {HTMLElement} */ (art).dataset.bloc));
    if (!b || b.type === 'attachment' || isSection(b)) continue;
    // a remark the server lists carries its id
    const rs = /** @type {(import('./decks-blocks-pure.js').BlockRemark & { id: number })[]} */ ((b.remarks || []).filter((r) => r && r.anchor && r.anchor.quote));
    if (!rs.length) continue;
    const m = textModel(body);
    // a server anchor quotes a string, which the block's open remark type does not say
    const marks = passageMarks(m.text, /** @type {Parameters<typeof passageMarks>[1]} */ (rs));
    // from the last passage to the first, and in each from its last node: a cut node keeps
    // its beginning, earlier offsets stay right
    for (let k = marks.length - 1; k >= 0; k--) {
      const p = marks[k];
      for (let i = m.nodes.length - 1; i >= 0; i--) {
        const n = m.nodes[i];
        const cut = nodeSlice(m.starts[i], n.data.length, p.start, p.end);
        if (!cut || !/\S/.test(n.data.slice(cut.from, cut.to))) continue;
        if (cut.to < n.data.length) n.splitText(cut.to);
        const mid = cut.from > 0 ? n.splitText(cut.from) : n;
        const mk = h('mark', { class: 'trv-pas', title: remarksLabel(p.ids.length) });
        // the node was just read inside the block body: it has a parent
        /** @type {ParentNode} */ (mid.parentNode).insertBefore(mk, mid);
        mk.appendChild(mid);
      }
    }
  }
}

/**
 * @param {CardPassagesCtx} ctx
 */
function stopCardPassagesOf(ctx) {
  const { onCardScroll, onCardPress, onCardSelection } = ctx;
  clearTimeout(ctx.cardSelTimer);
  document.removeEventListener('mousedown', onCardPress);
  document.removeEventListener('scroll', onCardScroll, { capture: true });
  document.removeEventListener('selectionchange', onCardSelection);
}

/** @param {CardPassagesArgs} deps */
export function createCardPassages({
  state, center, stack, cardFlow, selBar, canWrite, block, readOnlyReasonFor,
  textModel, openSheet, choose, draw, openBlockModal, showBar,
}) {
  // the methods join just below
  const ctx = /** @type {CardPassagesCtx} */ ({ state, center, stack, cardFlow, selBar, canWrite, block, readOnlyReasonFor, textModel, openSheet, choose, draw, openBlockModal, showBar, cardSel: null, cardSelTimer: undefined });
  /** @type {CardPassagesCtx['cardBody']} */
  const cardBody = (art) => cardBodyOf(ctx, art);
  /** @type {CardPassagesCtx['cardSelection']} */
  const cardSelection = (zone) => cardSelectionOf(ctx, zone);
  /** @type {CardPassagesCtx['hideCardFlow']} */
  const hideCardFlow = () => hideCardFlowOf(ctx);
  /** @type {CardPassagesCtx['updateCardSelection']} */
  const updateCardSelection = () => updateCardSelectionOf(ctx);
  /** @type {CardPassagesCtx['onCardScroll']} */
  const onCardScroll = () => onCardScrollOf(ctx);
  /** @type {CardPassagesCtx['onCardPress']} */
  const onCardPress = (ev) => onCardPressOf(ctx, ev);
  /** @type {CardPassagesCtx['onCardSelection']} */
  const onCardSelection = () => onCardSelectionOf(ctx);
  /** @type {DeckDeps['commentPassage']} */
  const commentPassage = (sel) => commentPassageOf(ctx, sel);
  /** @type {CardPassagesCtx['commentCurrentCardSelection']} */
  const commentCurrentCardSelection = () => commentCurrentCardSelectionOf(ctx);
  /** @type {DeckDeps['openPassageDiscussion']} */
  const openPassageDiscussion = (id) => openPassageDiscussionOf(ctx, id);
  /** @type {DeckDeps['passageQuote']} */
  const passageQuote = (anchor, n, cls) => passageQuoteOf(ctx, anchor, n, cls);
  /** @type {DeckDeps['pendingPassage']} */
  const pendingPassage = (id) => pendingPassageOf(ctx, id);
  /** @type {DeckDeps['paintCardPassages']} */
  const paintCardPassages = (zone) => paintCardPassagesOf(ctx, zone);
  /** @type {CardPassagesCtx['stopCardPassages']} */
  const stopCardPassages = () => stopCardPassagesOf(ctx);
  Object.assign(ctx, { cardBody, cardSelection, hideCardFlow, updateCardSelection, onCardScroll, onCardPress, onCardSelection, commentPassage, commentCurrentCardSelection, openPassageDiscussion, passageQuote, pendingPassage, paintCardPassages, stopCardPassages });



  center.addEventListener('mouseup', () => setTimeout(updateCardSelection, 0));
  center.addEventListener('keyup', (ev) => { if (ev.shiftKey) updateCardSelection(); });
  document.addEventListener('scroll', onCardScroll, { capture: true, passive: true });
  cardFlow.addEventListener('mousedown', (ev) => ev.preventDefault());
  cardFlow.addEventListener('click', () => { if (ctx.cardSel) commentPassage(ctx.cardSel); });
  document.addEventListener('mousedown', onCardPress);
  document.addEventListener('selectionchange', onCardSelection);








  return {
    commentPassage,
    commentCurrentCardSelection,
    openPassageDiscussion,
    passageQuote,
    pendingPassage,
    paintCardPassages,
    stopCardPassages,
  };
}
