// Plays the motion (#2359): every frame is computed at the start, nothing is measured during it.

import { h } from '../core/core.ts';
import { FRIEZE_QUERY } from './for-you-frieze-pure.ts';
import { haloLayers, morphShape } from './for-you-shape.ts';
import {
  ROW_PX, indexAt, rowPose, cardPose, cardCut, haloShares, passPose, ease, plan, positionAfter, waitBeforeStart, wheelStart, wheelSteps,
} from './for-you-motion-pure.ts';

export type Row = import('./for-you-frieze-pure.ts').Row;
export type ShapeLayout = import('./for-you-shape-pure.ts').ShapeLayout;

export const LIST_TOP = 112;

/** Pause until two rAFs so initial card paint does not eat animation time. */
const afterFirstPaint = (played: Animation[], wanted: () => boolean) => {
  for (const a of played) a.pause();
  requestAnimationFrame(() => requestAnimationFrame(() => { if (wanted()) for (const a of played) a.play(); }));
};

const calm = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

function rowStyle(d: number, g: ShapeLayout, kind: string) {
  const p = rowPose(d, { openRow: g.rowHeight, above: g.axis - LIST_TOP, below: g.zone - g.axis, kind });
  return { transform: `translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
    opacity: p.opacity.toFixed(3) };
}

const asked = (rows: Row[], middles: number[]) => middles.filter((_, i) => rows[i].kind !== 'head');

const reelAt = (questions: number[], s: number, step: number) =>
  `translate3d(0,${(-indexAt(questions, s) * step).toFixed(2)}px,0)`;

function loupeNode(rows: Row[], middles: number[], { s, from, g }: { s: number, from: number, g: ShapeLayout }, rowNode: (row: Row, index: number) => HTMLElement) {
  const questions = asked(rows, middles);
  const ends = [indexAt(questions, s), indexAt(questions, from)];
  const reel = h('div', { class: 'pt-fr-reel' });
  let k = -1;
  rows.forEach((row, i) => {
    if (row.kind === 'head') return;
    k++;
    if (k < Math.min(...ends) - 1.5 || k > Math.max(...ends) + 1.5) return;
    const node = rowNode(row, i);
    for (const name of ['id', 'role', 'aria-selected']) node.removeAttribute(name);
    node.style.top = `${k * g.rowHeight}px`;
    reel.appendChild(node);
  });
  reel.style.transform = reelAt(questions, s, g.rowHeight);
  const loupe = h('div', { class: 'pt-fr-loupe', 'aria-hidden': 'true' }, reel);
  loupe.style.height = `${g.rowHeight}px`;
  return loupe;
}

export function paintWheel(list: HTMLElement, rows: Row[], middles: number[], { s, from = s, g }: { s: number, from?: number, g: ShapeLayout }, rowNode: (row: Row, index: number) => HTMLElement) {
  const low = Math.min(s, from) - g.zone;
  const high = Math.max(s, from) + g.zone;
  const nodes = [];
  for (let i = 0; i < rows.length; i++) {
    if (middles[i] < low || middles[i] > high) continue;
    const node = rowNode(rows[i], i);
    node.dataset.at = String(middles[i]);
    const pose = rowStyle(middles[i] - s, g, rows[i].kind);
    node.style.transform = pose.transform;
    node.style.opacity = pose.opacity;
    nodes.push(node);
  }
  list.replaceChildren(...nodes, loupeNode(rows, middles, { s, from, g }, rowNode));
}

export function paintPlain(list: HTMLElement, rows: Row[], rowNode: (row: Row, index: number) => HTMLElement) {
  list.replaceChildren(...rows.map((row, i) => rowNode(row, i)));
}

let run: { from: number, to: number, moving: number, clock: Animation, end: () => void } | null = null;

export const running = () => !!run;

export const position = () => (run
  ? positionAfter(run.from, run.to, Number(run.clock.currentTime) || 0, run.moving) : null);

export function halt() {
  if (!run) return;
  const { end } = run;
  run = null;
  end();
}

export function leaving(card: HTMLElement | null, shape: HTMLElement) {
  if (calm() || !card || shape.hidden) return null;
  const copy = (card.cloneNode(true) as HTMLElement);
  copy.classList.remove('above');
  copy.classList.add('pt-fr-ghost');
  copy.removeAttribute('data-rid');
  for (const node of [copy, ...copy.querySelectorAll('[id]')]) node.removeAttribute('id');
  copy.setAttribute('aria-hidden', 'true');
  copy.inert = true;
  return { card: copy, height: Number(shape.dataset.height) || 0 };
}

export const stackedRows = (list: HTMLElement) => new Map(
  ([...list.querySelectorAll(':scope > [data-y]')] as HTMLElement[]).map((node) => [node.dataset.key || '', Number(node.dataset.y)]));

export function paintStack(list: HTMLElement, rows: Row[], middles: number[], { at, tabTop, g }: { at: number, tabTop: number, g: ShapeLayout }, rowNode: (row: Row, index: number) => HTMLElement) {
  const nodes = [];
  let older = false;
  for (let i = 0; i < rows.length; i++) {
    if (rows[i].kind === 'head') continue;
    const node = rowNode(rows[i], i);
    if (i === at) {
      node.classList.add('pt-fr-tabbed');
      nodes.push(node);
      continue;
    }
    const gap = middles[i] - (middles[at] ?? 0);
    let y;
    if (i < at) {
      y = tabTop + gap + ROW_PX / 2 - g.stageTop;
      if (y < -ROW_PX / 2) continue;
    } else {
      if (older || !g.below) continue;
      older = true;
      node.classList.add('pt-fr-older');
      y = g.bottom + g.below / 2 - g.stageTop;
    }
    node.dataset.y = String(y);
    node.style.transform = `translate3d(0,${y.toFixed(1)}px,0)`;
    node.style.opacity = i < at ? Math.max(0.45, 0.85 + (i - at + 1) * 0.2).toFixed(2) : '0.6';
    nodes.push(node);
  }
  list.replaceChildren(...nodes);
}

export function dragRows(layout: HTMLElement, move: (steps: number) => void) {
  let id: number | null = null;
  let from = 0;
  let slid = false;
  layout.addEventListener('pointerdown', (ev: PointerEvent) => {
    slid = false;
    const on = (ev.target as Element).closest('.pt-fr-list > .pt-fr-row, .pt-oc > .pt-cwho');
    if (ev.pointerType === 'mouse' || id !== null || !on || !layout.querySelector(':scope > .pt-fr-list > [data-y]')) return;
    id = ev.pointerId;
    from = ev.clientY;
  });
  const follow = (ev: PointerEvent) => {
    if (ev.pointerId !== id) return;
    const steps = Math.trunc((from - ev.clientY) / ROW_PX);
    if (!steps) return;
    slid = true;
    from -= steps * ROW_PX;
    move(steps);
  };
  const end = (ev: PointerEvent) => { if (ev.pointerId === id) id = null; };
  document.addEventListener('pointermove', follow);
  document.addEventListener('pointerup', end);
  document.addEventListener('pointercancel', end);
  layout.addEventListener('click', (ev: MouseEvent) => {
    if (!slid) return;
    slid = false;
    ev.preventDefault();
    ev.stopPropagation();
  }, true);
}

function playStacked({ list, middles, from, to, card, shape, g, was, done }: Way) {
  const { moving, total } = plan(middles, from, to);
  const height = Number(shape.dataset.height) || 0;
  const before = was.height || height;
  const easing = 'cubic-bezier(.34, .02, .12, 1)';
  const played: Animation[] = [];
  const animate = (node: Element, frames: Keyframe[], duration = moving) => {
    const anim = node.animate(frames, { duration, easing, fill: 'backwards' });
    played.push(anim);
    return anim;
  };
  const clock = animate(shape, [{ transform: 'none' }, { transform: 'none' }], total);
  if (card) {
    const rise = height - before;
    const tab = card.querySelector(':scope > .pt-cwho');
    if (tab && rise) animate(tab, [{ translate: `0 ${rise}px` }, { translate: '0 0' }]);
    for (const part of card.querySelectorAll(':scope > .pt-oc-text, :scope > .pt-ctitle, :scope > .pt-oc-side > .pt-copts')) {
      animate(part, [{ opacity: 0, translate: `0 ${Math.sign(from - middles[to]) * -24}px` }, { opacity: 1, translate: '0 0' }]);
    }
  }
  for (const node of ([...list.querySelectorAll(':scope > [data-y]')] as HTMLElement[])) {
    const y = Number(node.dataset.y);
    const old = was.rows?.get(node.dataset.key || '') ?? y + Math.sign(from - middles[to]) * ROW_PX;
    animate(node, [{ transform: `translate3d(0,${old}px,0)` }, { transform: `translate3d(0,${y}px,0)` }]);
  }
  shape.classList.add('pt-fr-moving');
  const me = run = { from, to: middles[to], moving, clock, end: () => {
    if (before !== height) morphShape(shape, g, height);
    shape.classList.remove('pt-fr-moving');
    for (const a of played) a.cancel();
    done();
  } };
  clock.finished.then(() => { if (run === me) halt(); }, () => {});
  const slide = () => {
    if (run !== me) return;
    morphShape(shape, g, before + (height - before) * ease((Number(clock.currentTime) || 0) / moving));
    requestAnimationFrame(slide);
  };
  if (before !== height) slide();
}

export type Way = {
  layout: HTMLElement, list: HTMLElement, rows: Row[], middles: number[], from: number, to: number,
  g: ShapeLayout, card: HTMLElement | null, shape: HTMLElement,
  ghost: ReturnType<typeof leaving>, done: () => void,
  was: { height: number, rows: Map<string, number> | null },
};

export function play(way: Way) {
  const { layout, list, rows, middles, from, to, g, card, shape, ghost, done } = way;
  halt();
  if (calm() || Math.abs(middles[to] - from) < 1) { done(); return; }
  if (g.stacked) { playStacked(way); return; }
  const { moving, total, frames } = plan(middles, from, to);
  const start = indexAt(middles, from);
  const first = Math.round(start);
  const played: Animation[] = [];
  const added: Element[] = [];
  const animate = (node: Element, pose: (f: typeof frames[number]) => Keyframe) => {
    const anim = node.animate(frames.map((f) => ({ offset: f.offset, ...pose(f) })), { duration: total, fill: 'both' });
    played.push(anim);
    return anim;
  };
  const group = (f: typeof frames[number]) => `perspective(1700px) translate3d(0,0,${f.z.toFixed(2)}px) rotateX(${f.tilt.toFixed(3)}deg)`;
  const height = Number(card?.dataset.height) || g.zone;
  const before = ghost?.height || height;
  const tall = (done: number) => before + (height - before) * done;
  const cardFrame = (index: number, own: number) => (f: typeof frames[number]) => {
    const p = cardPose(index - indexAt(middles, f.s));
    const cut = cardCut(own, tall(f.done), p.y);
    return { clipPath: `inset(${cut.top.toFixed(1)}px 0 ${cut.bottom.toFixed(1)}px 0 round 12px)`, transform: `${group(f)} perspective(1500px) translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
      opacity: p.opacity.toFixed(3) };
  };

  const questions = asked(rows, middles);
  const reel = list.querySelector('.pt-fr-reel');
  if (reel) animate(reel, (f) => ({ transform: reelAt(questions, f.s, g.rowHeight) }));
  for (const node of ([...list.querySelectorAll(':scope > [data-at]')] as HTMLElement[])) {
    const kind = rows.find((r) => r.key === node.dataset.key)?.kind || 'head';
    animate(node, (f) => rowStyle(Number(node.dataset.at) - f.s, g, kind));
  }
  shape.style.transformOrigin = `${g.cardLeft}px ${g.axis}px`;
  const clock = animate(shape, (f) => ({ transform: group(f) }));
  shape.classList.add('pt-fr-moving');
  const loupe = (list.querySelector('.pt-fr-loupe') as HTMLElement | null);
  if (loupe) {
    loupe.style.transformOrigin = `${g.cardLeft - g.listLeft}px 50%`;
    animate(loupe, (f) => ({ transform: `scale(${(1700 / (1700 - f.z)).toFixed(4)})` }));
  }
  const colors = rows.filter((r) => r.kind !== 'head').map((r) => r.color);
  const shares = frames.map((f) => haloShares(colors, indexAt(questions, f.s)));
  const halos = haloLayers(shape, new Set(shares.flatMap((s) => [...s.keys()])));
  const still = shape.querySelector('.pt-os-halo');
  if (still) still.setAttribute('visibility', 'hidden');
  for (const [color, layer] of halos) {
    animate(layer, (f) => ({ opacity: shares[frames.indexOf(f)].get(color) || 0 }));
  }
  if (card) animate(card, cardFrame(to, height));
  if (ghost) {
    layout.appendChild(ghost.card);
    added.push(ghost.card);
    animate(ghost.card, cardFrame(first, before));
  }
  for (let i = Math.min(first, to) + 1; i < Math.max(first, to); i++) {
    if (rows[i].kind === 'head') continue;
    const title = h('div', { class: 'pt-fr-pass', 'aria-hidden': 'true' }, h('b', { text: rows[i].title }),
      h('small', { text: rows[i].author }));
    layout.appendChild(title);
    added.push(title);
    animate(title, (f) => {
      const p = passPose({ i, p: indexAt(middles, f.s), from: start, to, height });
      return { transform: `perspective(1500px) translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
        opacity: p.opacity.toFixed(3) };
    });
  }
  const me = run = { from, to: middles[to], moving, clock, end: () => {
    if (before !== height) morphShape(shape, g, height);
    shape.classList.remove('pt-fr-moving');
    still?.removeAttribute('visibility');
    for (const layer of halos.values()) layer.remove();
    for (const a of played) a.cancel();
    for (const node of added) node.remove();
    done();
  } };
  clock.finished.then(() => { if (run === me) halt(); }, () => {});
  afterFirstPaint(played, () => run === me);
  if (before === height) return;
  const slide = () => {
    if (run !== me) return;
    morphShape(shape, g, tall(ease((Number(clock.currentTime) || 0) / moving)));
    requestAnimationFrame(slide);
  };
  slide();
}

export function wheelList(list: HTMLElement, move: (steps: number) => void) {
  let state = wheelStart();
  let pending = 0;
  let last = -1e9;
  let timer = 0;
  const go = () => {
    timer = 0;
    const steps = pending;
    pending = 0;
    if (!steps) return;
    last = performance.now();
    move(steps);
  };
  list.addEventListener('wheel', (ev: WheelEvent & { wheelDeltaY?: number }) => {
    if (list.parentElement?.classList.contains('pt-idle')) return;
    if (ev.ctrlKey || Math.abs(ev.deltaX) > Math.abs(ev.deltaY)) return;
    ev.preventDefault();
    const out = wheelSteps(state, { deltaY: ev.deltaY, deltaMode: ev.deltaMode, wheelDeltaY: ev.wheelDeltaY, time: ev.timeStamp });
    state = out.state;
    if (!out.steps) return;
    pending += out.steps;
    window.clearTimeout(timer);
    const wait = run ? waitBeforeStart(performance.now(), last) : 0;
    if (wait) timer = window.setTimeout(go, wait);
    else go();
  }, { passive: false });
}

export function wheelCard(layout: HTMLElement) {
  let aimed: Element | null = null;
  let aim = 0;
  let at = 0;
  layout.addEventListener('wheel', (ev: WheelEvent & { wheelDeltaY?: number }) => {
    const target = (ev.target as Element);
    const card = target.closest('.pt-oc');
    const stacked = !window.matchMedia(FRIEZE_QUERY).matches;
    const body = card && (stacked ? card.querySelector('.pt-oc-text') || card.querySelector('.pt-oc-text > .pt-cbody')
      : card.querySelector('.pt-oc-text > .pt-cbody'));
    const ownScroll = stacked ? '.pt-oc-text, .pt-oc-side, .pt-actions, .pt-autos' : '.pt-cbody, .pt-oc-side, .pt-actions, .pt-autos';
    if (!body || ev.ctrlKey || target.closest(ownScroll)
      || Math.abs(ev.deltaX) > Math.abs(ev.deltaY)) return;
    const room = body.scrollHeight - body.clientHeight;
    if (room < 1) return;
    ev.preventDefault();
    const delta = ev.deltaMode === 1 ? ev.deltaY * 40 : ev.deltaY;
    const notch = ev.deltaMode === 1 || (Math.abs(ev.wheelDeltaY || 0) >= 120 && Math.abs(ev.wheelDeltaY || 0) % 120 === 0);
    if (!notch || calm()) { aimed = null; body.scrollTop += delta; return; }
    aim = Math.max(0, Math.min(room, (aimed === body && ev.timeStamp - at < 600 ? aim : body.scrollTop) + delta));
    aimed = body;
    at = ev.timeStamp;
    body.scrollTo({ top: aim, behavior: 'smooth' });
  }, { passive: false });
}
