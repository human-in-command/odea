// @ts-check
/*
 * Plays the motion between two questions (#2359). Only `transform` and `opacity` move, and
 * nothing of the page is measured while they do: every frame is computed at the start.
 */

import { h } from '../core/core.js';
import { ghostShape } from './for-you-shape.js';
import {
  indexAt, rowPose, cardPose, passPose, plan, positionAfter, waitBeforeStart, wheelStart, wheelSteps,
} from './for-you-motion-pure.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */
/** @typedef {import('./for-you-shape-pure.js').ShapeLayout} ShapeLayout */

/** Where the list starts, as the style sheet places it. */
export const LIST_TOP = 112;

const calm = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

/** @param {number} d @param {ShapeLayout} g @param {string} kind */
function rowStyle(d, g, kind) {
  const p = rowPose(d, { openRow: g.rowHeight, above: g.axis - LIST_TOP, below: g.zone - g.axis, kind });
  return { transform: `translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
    opacity: p.opacity.toFixed(3) };
}

/**
 * Draws the rows around position `s`, and around `from` when a motion starts there.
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
  list.replaceChildren(...nodes);
}

/** @type {{ from: number, to: number, moving: number, clock: Animation, end: () => void } | null} */
let run = null;

export const running = () => !!run;

/** Where the list stands while it moves. */
export const position = () => (run
  ? positionAfter(run.from, run.to, Number(run.clock.currentTime) || 0, run.moving) : null);

/** Ends a motion at once, on its row. */
export function halt() {
  if (!run) return;
  const { end } = run;
  run = null;
  end();
}

/**
 * What leaves: copies of the open card and of its shape, taken before the question changes.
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
  return { card: copy, shape: ghostShape(shape) };
}

/**
 * Plays the way from position `from` to the row `to`.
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
  const cardFrame = (/** @type {number} */ index) => (/** @type {typeof frames[number]} */ f) => {
    const p = cardPose(index - indexAt(middles, f.s));
    return { transform: `${group(f)} perspective(1500px) translate3d(0,${p.y.toFixed(2)}px,${p.z.toFixed(2)}px) rotateX(${p.turn.toFixed(2)}deg)`,
      opacity: p.opacity.toFixed(3) };
  };

  for (const node of /** @type {HTMLElement[]} */ ([...list.children])) {
    const kind = rows.find((r) => r.key === node.dataset.key)?.kind || 'head';
    animate(node, (f) => rowStyle(Number(node.dataset.at) - f.s, g, kind));
  }
  shape.style.transformOrigin = `${g.cardLeft}px ${g.axis}px`;
  const clock = animate(shape, (f) => ({ transform: group(f), opacity: ghost ? f.done : 1 }));
  if (card) animate(card, cardFrame(to));
  if (ghost) {
    ghost.shape.style.transformOrigin = shape.style.transformOrigin;
    shape.before(ghost.shape);
    layout.appendChild(ghost.card);
    added.push(ghost.shape, ghost.card);
    // the old outline stays under the new one until that one is nearly whole
    animate(ghost.shape, (f) => ({ transform: group(f), opacity: Math.min(1, (1 - f.done) / 0.4) }));
    animate(ghost.card, cardFrame(first));
  }
  const height = Number(card?.dataset.height) || g.zone;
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
    for (const a of played) a.cancel();
    for (const node of added) node.remove();
    done();
  } };
  clock.finished.then(() => { if (run === me) halt(); }, () => {});
}

/**
 * The wheel and the touchpad over the list: they move by questions.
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
 * The wheel over the card, title and margins included, scrolls its text and never changes the
 * question; over the answers, and on a card with nothing to scroll, the page moves.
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
    // quick notches add to where the text is going, not to where it is
    aim = Math.max(0, Math.min(room, (aimed === body && ev.timeStamp - at < 600 ? aim : body.scrollTop) + delta));
    aimed = body;
    at = ev.timeStamp;
    body.scrollTo({ top: aim, behavior: 'smooth' });
  }, { passive: false });
}
