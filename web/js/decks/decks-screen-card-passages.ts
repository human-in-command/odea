
import { h } from '../core/core.ts';
import {
  isSection, remarksLabel, anchorOf, passageMarks, nodeSlice, selectionOffsets,
} from './decks-pure.ts';
import { abbreviate } from './decks-screen-shared.ts';
import { onlyOpenField } from './decks-fields-pure.ts';

export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type PassageSelection = import('./decks-screen-shared.ts').PassageSelection;

export type CardPassagesArgs = Pick<DeckDeps, 'state' | 'center' | 'stack' | 'cardFlow' | 'selBar' | 'canWrite' | 'block' | 'readOnlyReasonFor' | 'textModel' | 'openSheet' | 'choose' | 'draw' | 'openBlockModal' | 'showBar'>;
export type CardPassagesCtx = CardPassagesArgs & Pick<DeckDeps, 'commentPassage' | 'openPassageDiscussion' | 'passageQuote' | 'pendingPassage' | 'paintCardPassages'> & { cardSel: PassageSelection | null, cardSelTimer: ReturnType<typeof setTimeout> | undefined,
   cardBody: (...args: Parameters<((a0: Element) => void)>) => ReturnType<typeof cardBodyOf>,
   cardSelection: (...args: Parameters<((a0: HTMLElement) => void)>) => ReturnType<typeof cardSelectionOf>,
   hideCardFlow: (...args: Parameters<(() => void)>) => ReturnType<typeof hideCardFlowOf>,
   updateCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof updateCardSelectionOf>,
   onCardScroll: (...args: Parameters<(() => void)>) => ReturnType<typeof onCardScrollOf>,
   onCardPress: (...args: Parameters<((a0: Event) => void)>) => ReturnType<typeof onCardPressOf>,
   onCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof onCardSelectionOf>,
   commentCurrentCardSelection: (...args: Parameters<(() => void)>) => ReturnType<typeof commentCurrentCardSelectionOf>,
   stopCardPassages: (...args: Parameters<(() => void)>) => ReturnType<typeof stopCardPassagesOf> };

function cardBodyOf(ctx: CardPassagesCtx, art: Element) {
  return art.querySelector(':scope > .trv-text > .msg-body');
}

function cardSelectionOf(ctx: CardPassagesCtx, zone: HTMLElement) {
  const { canWrite, block, readOnlyReasonFor, textModel, cardBody } = ctx;
  const s = getSelection();
  if (!s || s.isCollapsed || !s.rangeCount || !canWrite()) return null;
  const r = s.getRangeAt(0);
  const c = r.commonAncestorContainer;
  const el = ((c.nodeType === 1 ? c : c.parentElement) as Element|null);
  const body = el && el.closest('.msg-body');
  const art = ((body && body.closest('.trv-part[data-bloc], .trv-card[data-bloc]')) as HTMLElement|null);
  if (!art || !zone.contains(art) || cardBody(art) !== body) return null;
  const b = block(Number(art.dataset.bloc));
  if (!b || b.archived || b.type === 'attachment' || isSection(b) || readOnlyReasonFor(b)) return null;
  const m = textModel(body!);
  const off = selectionOffsets(m.nodes.map((n, i) => ({
    start: m.starts[i], length: n.data.length, touched: r.intersectsNode(n),
    from: n === r.startContainer ? r.startOffset : null, to: n === r.endContainer ? r.endOffset : null,
  })));
  if (!off) return null;
  const anchor = anchorOf(m.text, off.start, off.end);
  return anchor ? { block: b.id, anchor, range: r.cloneRange() } : null;
}

function hideCardFlowOf(ctx: CardPassagesCtx) {
  const { cardFlow } = ctx;
  cardFlow.hidden = true; ctx.cardSel = null;
}

function updateCardSelectionOf(ctx: CardPassagesCtx) {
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

// Hide fixed floating comment button on any scroll.
function onCardScrollOf(ctx: CardPassagesCtx) {
  const { cardFlow, hideCardFlow } = ctx;
  if (!cardFlow.hidden) hideCardFlow();
}

function onCardPressOf(ctx: CardPassagesCtx, ev: Event) {
  const { cardFlow, hideCardFlow } = ctx;
  if (!cardFlow.hidden && !((ev.target as Element).closest && (ev.target as Element).closest('.trv-flow'))) hideCardFlow();
}

function onCardSelectionOf(ctx: CardPassagesCtx) {
  const { state, stack, selBar, showBar, cardSelection } = ctx;
  if (state.unmounted || state.mode !== 'mobile' || state.sheetOpen) return;
  clearTimeout(ctx.cardSelTimer);
  const sel = cardSelection(stack);
  if (sel) { showBar(sel); return; }
  if (!selBar.hidden) ctx.cardSelTimer = setTimeout(() => showBar(null), 400);
}

function commentPassageOf(ctx: CardPassagesCtx, sel: PassageSelection | null) {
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
  const ta = (center.querySelector(`.trv-inline-ta[data-bloc="${sel.block}"]`) as HTMLElement | null);
  if (ta) {
    ta.focus({ preventScroll: true });
    (ta.closest('.trv-inline-box') || ta).scrollIntoView({ block: 'nearest' });
  }
}

function commentCurrentCardSelectionOf(ctx: CardPassagesCtx) {
  const { cardFlow, commentPassage } = ctx;
  if (cardFlow.hidden) ctx.updateCardSelection();
  if (!ctx.cardSel || cardFlow.hidden) return false;
  commentPassage(ctx.cardSel);
  return true;
}

function openPassageDiscussionOf(ctx: CardPassagesCtx, id: number) {
  const { state, openSheet, openBlockModal } = ctx;
  if (state.mode === 'bureau') { openBlockModal(id); return; }
  state.cardPassage = null;
  state.target = id;
  state.composerSig = '';
  openSheet(true);
}

function passageQuoteOf(ctx: CardPassagesCtx, anchor: { quote?: unknown } | null | undefined, n: number, cls: string = 'trv-pc-quoted') {
  return (anchor && anchor.quote
  ? h('div', { class: cls, text: `« ${abbreviate(String(anchor.quote), n)} »` }) : null);
}

function pendingPassageOf(ctx: CardPassagesCtx, id: number) {
  const { state } = ctx;
  return (state.cardPassage && state.cardPassage.block === id ? state.cardPassage : null);
}

// Clear previous passage marks before repainting because DOM bodies are reused.
function paintCardPassagesOf(ctx: CardPassagesCtx, zone: HTMLElement) {
  const { block, textModel, cardBody } = ctx;
  for (const art of zone.querySelectorAll('.trv-card[data-bloc], .trv-part[data-bloc]')) {
    const body = cardBody(art);
    if (!body) continue;
    const old = body.querySelectorAll('mark.trv-pas');
    if (old.length) {
      for (const mk of old) mk.replaceWith(...mk.childNodes);
      body.normalize();
    }
    const b = block(Number((art as HTMLElement).dataset.bloc));
    if (!b || b.type === 'attachment' || isSection(b)) continue;
    const rs = ((b.remarks || []).filter((r) => r && r.anchor && r.anchor.quote) as (import('./decks-blocks-pure.ts').BlockRemark & { id: number })[]);
    if (!rs.length) continue;
    const m = textModel(body!);
    const marks = passageMarks(m.text, (rs as Parameters<typeof passageMarks>[1]));
    // Split text nodes right-to-left so earlier character offsets remain valid.
    for (let k = marks.length - 1; k >= 0; k--) {
      const p = marks[k];
      for (let i = m.nodes.length - 1; i >= 0; i--) {
        const n = m.nodes[i];
        const cut = nodeSlice(m.starts[i], n.data.length, p.start, p.end);
        if (!cut || !/\S/.test(n.data.slice(cut.from, cut.to))) continue;
        if (cut.to < n.data.length) n.splitText(cut.to);
        const mid = cut.from > 0 ? n.splitText(cut.from) : n;
        const mk = h('mark', { class: 'trv-pas', title: remarksLabel(p.ids.length) });
        (mid.parentNode as ParentNode).insertBefore(mk, mid);
        mk.appendChild(mid);
      }
    }
  }
}

function stopCardPassagesOf(ctx: CardPassagesCtx) {
  const { onCardScroll, onCardPress, onCardSelection } = ctx;
  clearTimeout(ctx.cardSelTimer);
  document.removeEventListener('mousedown', onCardPress);
  document.removeEventListener('scroll', onCardScroll, { capture: true });
  document.removeEventListener('selectionchange', onCardSelection);
}

export function createCardPassages({
  state, center, stack, cardFlow, selBar, canWrite, block, readOnlyReasonFor,
  textModel, openSheet, choose, draw, openBlockModal, showBar,
}: CardPassagesArgs) {
  const ctx = ({ state, center, stack, cardFlow, selBar, canWrite, block, readOnlyReasonFor, textModel, openSheet, choose, draw, openBlockModal, showBar, cardSel: null, cardSelTimer: undefined } as CardPassagesCtx);
  const cardBody: CardPassagesCtx['cardBody'] = (art) => cardBodyOf(ctx, art);
  const cardSelection: CardPassagesCtx['cardSelection'] = (zone) => cardSelectionOf(ctx, zone);
  const hideCardFlow: CardPassagesCtx['hideCardFlow'] = () => hideCardFlowOf(ctx);
  const updateCardSelection: CardPassagesCtx['updateCardSelection'] = () => updateCardSelectionOf(ctx);
  const onCardScroll: CardPassagesCtx['onCardScroll'] = () => onCardScrollOf(ctx);
  const onCardPress: CardPassagesCtx['onCardPress'] = (ev) => onCardPressOf(ctx, ev);
  const onCardSelection: CardPassagesCtx['onCardSelection'] = () => onCardSelectionOf(ctx);
  const commentPassage: DeckDeps['commentPassage'] = (sel) => commentPassageOf(ctx, sel);
  const commentCurrentCardSelection: CardPassagesCtx['commentCurrentCardSelection'] = () => commentCurrentCardSelectionOf(ctx);
  const openPassageDiscussion: DeckDeps['openPassageDiscussion'] = (id) => openPassageDiscussionOf(ctx, id);
  const passageQuote: DeckDeps['passageQuote'] = (anchor, n, cls) => passageQuoteOf(ctx, anchor, n, cls);
  const pendingPassage: DeckDeps['pendingPassage'] = (id) => pendingPassageOf(ctx, id);
  const paintCardPassages: DeckDeps['paintCardPassages'] = (zone) => paintCardPassagesOf(ctx, zone);
  const stopCardPassages: CardPassagesCtx['stopCardPassages'] = () => stopCardPassagesOf(ctx);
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
