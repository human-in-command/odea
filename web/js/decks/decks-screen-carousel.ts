import { clear, h } from '../core/core.ts';
import { renderMermaid } from '../messages/messages.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { attachmentKey, isSection } from './decks-pure.ts';
import { carouselProgress, filesToLoad, loadWindow, sectionJumps } from './decks-carousel-pure.ts';
import { arrowRow } from './decks-screen-mobile.ts';
import { ic } from './decks-screen-shared.ts';

export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;
export type DeckBlock = import('./decks-screen-shared.ts').DeckBlock;
export type DeckView = import('./decks-screen-shared.ts').DeckView;

export type CarouselArgs = Pick<DeckDeps, 'state' | 'center' | 'stack' | 'actionsM' | 'mProg' | 'mSom' | 'mSec' | 'filterM' | 'seg' | 'banner' | 'draftBanner' | 'card' | 'header' | 'choose' | 'block' | 'renders' | 'content' | 'sectionAttachment' | 'words'> & {
   turnCard: (direction: number) => void, openAnswers: () => void, answersLabel: () => string,
 };
type CarouselCtx = CarouselArgs & { opened: number | null };

function preload({ state, block, renders, content, sectionAttachment }: CarouselCtx, order: number[]) {
  const panels = loadWindow(order, state.current).map(block).filter((b): b is DeckBlock => !!b);
  for (const b of panels) if (isSection(b)) sectionAttachment(b);
  for (const b of filesToLoad(panels.filter((x) => !isSection(x)))) {
    renders.take(attachmentKey(b), () => content(b, state.mode === 'bureau' ? 'l' : 'm'));
  }
}

function sectionPicker(ctx: CarouselCtx, v: DeckView) {
  const { state, choose } = ctx;
  const jumps = sectionJumps(v.sections, state.current);
  if (jumps.length < 2) return null;
  const select = h('select', { class: 'trv-one-sections', 'aria-label': tp('te.one_section_aria'), dataset: { f: 'one-section' } },
    jumps.map((j) => h('option', { value: String(j.first), selected: j.current, text: j.title || tp('te.one_no_section') })));
  select.addEventListener('change', () => choose(Number(select.value), false));
  return select;
}

function aboutSection(ctx: CarouselCtx, v: DeckView) {
  const { state, header } = ctx;
  const s = v.sections.find((x) => x.blocks.some((b) => b.id === state.current));
  if (!s || !s.head) return null;
  const head = s.head;
  const body = h('div', {});
  const details = h('details', { class: 'trv-one-about', open: ctx.opened === head.id },
    h('summary', { text: s.title }), body);
  const fill = () => { if (!body.firstChild) body.appendChild(header(head, s)); };
  if (ctx.opened === head.id) fill();
  details.addEventListener('toggle', () => {
    ctx.opened = details.open ? head.id : null;
    if (details.open) { fill(); renderMermaid(); }
  });
  return details;
}

function topLine(ctx: CarouselCtx, v: DeckView, order: number[]) {
  const { state, turnCard } = ctx;
  const p = carouselProgress(order, state.current, state.blocks);
  const step = (direction: number, icon: string, title: string, disabled: boolean) => {
    const x = h('button', { class: 'trv-one-step', type: 'button', title, 'aria-label': title, disabled, dataset: { f: `one-step${direction}` } }, ic(icon));
    x.addEventListener('click', () => turnCard(direction));
    return x;
  };
  const desk = state.mode === 'bureau';
  return h('div', { class: 'trv-one-top' },
    desk ? step(-1, 'retour', tp('te.prev_block_tip'), p.position <= 1) : null,
    h('p', { class: 'trv-one-pos', role: 'status' },
      h('strong', { text: tp('te.one_pos', { i: p.position, n: p.total }) }),
      h('span', { text: p.left ? tn('te.one_left', p.left) : tp('te.one_all_decided') })),
    desk ? step(1, 'suivant', tp('te.next_block_tip'), p.position >= p.total) : null,
    sectionPicker(ctx, v));
}

function panelParts(ctx: CarouselCtx, b: DeckBlock) {
  const art = ctx.card(b);
  const dock = h('div', { class: 'trv-one-dock' });
  for (const el of art.querySelectorAll(':scope > .trv-note, :scope > .trv-dec, :scope > .trv-inline-box')) dock.appendChild(el);
  return [h('div', { class: 'trv-one-stage' }, art), dock];
}

function drawOneOf(ctx: CarouselCtx, v: DeckView) {
  const { state, center, stack, actionsM, mProg, mSom, mSec, filterM, seg, banner, draftBanner, block, words, turnCard, openAnswers, answersLabel } = ctx;
  const desk = state.mode === 'bureau';
  const zone = desk ? center : stack;
  const order = v.cards.map((b) => b.id);
  const b = state.current === null ? null : block(state.current);
  const scroll = zone.dataset.one === String(state.current) ? zone.querySelector('.trv-one-stage')?.scrollTop || 0 : 0;
  zone.dataset.one = String(state.current);
  clear(desk ? stack : center);
  for (const el of [mProg, mSom, mSec, filterM]) el.hidden = true;
  const filters = desk && !seg.hidden ? h('div', { class: 'trv-filters-bar' }, seg) : null;
  const parts = b ? [aboutSection(ctx, v), ...panelParts(ctx, b)]
    : [h('p', { class: 'faint trv-empty', text: state.blocks.length ? tp('te.no_block_show') : tp('te.no_blocks_yet', { ce: words().Ce }) })];
  clear(zone).append(...([filters, banner(v), draftBanner(v), b ? topLine(ctx, v, order) : null, ...parts].filter(Boolean) as Node[]));
  const stage = zone.querySelector('.trv-one-stage');
  if (stage) stage.scrollTop = scroll;
  if (!desk) clear(actionsM).append(arrowRow({ turnCard, openAnswers, answersLabel, atEnd: false }).row);
  preload(ctx, order);
  renderMermaid();
}

export function createDeckCarousel({
  state, center, stack, actionsM, mProg, mSom, mSec, filterM, seg, banner, draftBanner, card, header, choose, block, renders, content, sectionAttachment, words, turnCard, openAnswers, answersLabel,
}: CarouselArgs) {
  const ctx: CarouselCtx = {
    state, center, stack, actionsM, mProg, mSom, mSec, filterM, seg, banner, draftBanner, card, header, choose, block, renders, content, sectionAttachment, words, turnCard, openAnswers, answersLabel, opened: null,
  };
  const drawOne = (v: DeckView) => drawOneOf(ctx, v);
  return { drawOne };
}
