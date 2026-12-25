// @ts-check
// Plays the motion (#2359): every frame is computed at the start, nothing is measured during it.

import { h } from '../core/core.js';
import { haloLayers, morphShape } from './for-you-shape.js';
import {
  indexAt, rowPose, cardPose, cardCut, haloShares, passPose, ease, plan, positionAfter, waitBeforeStart, wheelStart, wheelSteps,
} from './for-you-motion-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-shape-pure.js').ShapeLayout} ShapeLayout */

export const LIST_TOP = 112;

/** The first paint of the cards is long: the clock starts once it is done. */
const afterFirstPaint = (/** @type {Animation[]} */ played, /** @type {() => boolean} */ wanted) => {
  for (const a of played) a.pause();
  requestAnimationFrame(() => requestAnimationFrame(() => { if (wanted()) for (const a of played) a.play(); }));
};

const calm = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

/** @param {number} d @param {ShapeLayout} g @param {string} kind */
function rowStyle(d, g, kind) {
  const p = rowPose(d, { openRow: g.rowHeight, above: g.axis - LIST_TOP, below: g.zone - g.axis, kind });
  return { transform: `translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
    opacity: p.opacity.toFixed(3) };
}

const asked = (/** @type {Row[]} */ rows, /** @type {number[]} */ middles) => middles.filter((_, i) => rows[i].kind !== 'head');

const reelAt = (/** @type {number[]} */ questions, /** @type {number} */ s, /** @type {number} */ step) =>
  `translate3d(0,${(-indexAt(questions, s) * step).toFixed(2)}px,0)`;

/**
 * @param {Row[]} rows
 * @param {number[]} middles
 * @param {{ s: number, from: number, g: ShapeLayout }} at
 * @param {(row: Row, index: number) => HTMLElement} rowNode
 */
function loupeNode(rows, middles, { s, from, g }, rowNode) {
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

/**
 * @param {HTMLElement} list
 * @param {Row[]} rows
 * @param {number[]} middles
 * @param {{ s: number, from?: number, g: ShapeLayout }} at
 * @param {(row: Row, index: number) => HTMLElement} rowNode
 */
export function paintWheel(list, rows, middles, { s, from = s, g }, rowNode) {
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

/** @type {{ from: number, to: number, moving: number, clock: Animation, end: () => void } | null} */
let run = null;

export const running = () => !!run;

export const position = () => (run
  ? positionAfter(run.from, run.to, Number(run.clock.currentTime) || 0, run.moving) : null);

export function halt() {
  if (!run) return;
  const { end } = run;
  run = null;
  end();
}

/**
 * @param {HTMLElement | null} card
 * @param {HTMLElement} shape
 */
export function leaving(card, shape) {
  if (calm() || !card || shape.hidden) return null;
  const copy = /** @type {HTMLElement} */ (card.cloneNode(true));
  copy.classList.remove('above');
  copy.classList.add('pt-fr-ghost');
  copy.removeAttribute('data-rid');
  for (const node of [copy, ...copy.querySelectorAll('[id]')]) node.removeAttribute('id');
  copy.setAttribute('aria-hidden', 'true');
  copy.inert = true;
  return { card: copy, height: Number(shape.dataset.height) || 0 };
}

/**
 * @param {{
 *   layout: HTMLElement, list: HTMLElement, rows: Row[], middles: number[], from: number, to: number,
 *   g: ShapeLayout, card: HTMLElement | null, shape: HTMLElement,
 *   ghost: ReturnType<typeof leaving>, done: () => void,
 * }} way
 */
export function play({ layout, list, rows, middles, from, to, g, card, shape, ghost, done }) {
  halt();
  if (calm() || Math.abs(middles[to] - from) < 1) { done(); return; }
  const { moving, total, frames } = plan(middles, from, to);
  const start = indexAt(middles, from);
  const first = Math.round(start);
  /** @type {Animation[]} */
  const played = [];
  /** @type {Element[]} */
  const added = [];
  const animate = (/** @type {Element} */ node, /** @type {(f: typeof frames[number]) => Keyframe} */ pose) => {
    const anim = node.animate(frames.map((f) => ({ offset: f.offset, ...pose(f) })), { duration: total, fill: 'both' });
    played.push(anim);
    return anim;
  };
  const group = (/** @type {typeof frames[number]} */ f) => `perspective(1700px) translate3d(0,0,${f.z.toFixed(2)}px) rotateX(${f.tilt.toFixed(3)}deg)`;
  const height = Number(card?.dataset.height) || g.zone;
  const before = ghost?.height || height;
  const tall = (/** @type {number} */ done) => before + (height - before) * done;
  const cardFrame = (/** @type {number} */ index, /** @type {number} */ own) => (/** @type {typeof frames[number]} */ f) => {
    const p = cardPose(index - indexAt(middles, f.s));
    const cut = cardCut(own, tall(f.done), p.y);
    return { clipPath: `inset(${cut.top.toFixed(1)}px 0 ${cut.bottom.toFixed(1)}px 0 round 12px)`, transform: `${group(f)} perspective(1500px) translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
      opacity: p.opacity.toFixed(3) };
  };

  const questions = asked(rows, middles);
  const reel = list.querySelector('.pt-fr-reel');
  if (reel) animate(reel, (f) => ({ transform: reelAt(questions, f.s, g.rowHeight) }));
  for (const node of /** @type {HTMLElement[]} */ ([...list.querySelectorAll(':scope > [data-at]')])) {
    const kind = rows.find((r) => r.key === node.dataset.key)?.kind || 'head';
    animate(node, (f) => rowStyle(Number(node.dataset.at) - f.s, g, kind));
  }
  shape.style.transformOrigin = `${g.cardLeft}px ${g.axis}px`;
  const clock = animate(shape, (f) => ({ transform: group(f) }));
  shape.classList.add('pt-fr-moving');
  const loupe = /** @type {HTMLElement | null} */ (list.querySelector('.pt-fr-loupe'));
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

/**
 * @param {HTMLElement} list
 * @param {(steps: number) => void} move
 */
export function wheelList(list, move) {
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
  list.addEventListener('wheel', (/** @type {WheelEvent & { wheelDeltaY?: number }} */ ev) => {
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

/**
 * @param {HTMLElement} layout
 */
export function wheelCard(layout) {
  /** @type {Element | null} */
  let aimed = null;
  let aim = 0;
  let at = 0;
  layout.addEventListener('wheel', (/** @type {WheelEvent & { wheelDeltaY?: number }} */ ev) => {
    const target = /** @type {Element} */ (ev.target);
    const card = target.closest('.pt-oc');
    const body = card && card.querySelector('.pt-oc-text > .pt-cbody');
    if (!body || ev.ctrlKey || target.closest('.pt-cbody, .pt-oc-side, .pt-actions, .pt-autos')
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
