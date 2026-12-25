// @ts-check
import { h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { PHONE } from './for-you-shared.js';
import { gestureAxis, isLeftEdgeStart, swipeFeedback, swipeOutcome } from './for-you-swipe-pure.js';

const REDUCED = '(prefers-reduced-motion: reduce)';

/**
 * @param {HTMLElement} card
 * @returns {HTMLElement | null}
 */
function laterIndicator(card) {
  const scene = card.parentElement;
  if (!scene) return null;
  const el = /** @type {HTMLElement | null} */ (scene.querySelector(':scope > .pt-swipe-later'));
  if (el) return el;
  const created = /** @type {HTMLElement} */ (h('div', { class: 'pt-swipe-later', 'aria-hidden': 'true' },
    h('span', { class: 'pt-swipe-later-t', text: tp('pt.later') }),
    h('span', { class: 'pt-swipe-later-bar' }, h('i', {}))));
  card.before(created);
  return created;
}

/** @param {HTMLElement} card */
function clearIndicator(card) {
  const el = card.parentElement?.querySelector(':scope > .pt-swipe-later');
  if (el) el.remove();
}

/**
 * Phone swipe: left = later, right = tick recommended; swallows following click.
 * @param {HTMLElement} card
 * @param {{ onLeft: () => void, onRight?: () => void, canRight?: () => boolean }} actions
 */
export function armSwipe(card, { onLeft, onRight, canRight }) {
  /** @type {number | null} */
  let id = null;
  let x0 = 0, y0 = 0, dx = 0, dy = 0, traveled = 0, lastCardX = 0, swallow = false;
  /** @type {'idle' | 'pending' | 'horizontal' | 'vertical'} */
  let phase = 'idle';
  const shapeOf = () => /** @type {HTMLElement | null} */ (card.closest('.pt-frise')?.querySelector(':scope > .pt-os') || null);
  card.addEventListener('pointerdown', (ev) => {
    swallow = false;
    if (ev.pointerType === 'mouse' || !PHONE.matches || id !== null) return;
    if (isLeftEdgeStart(ev.clientX)) return;
    if (/** @type {Element} */ (ev.target).closest('textarea, input, select, .pt-free, .pt-actions, .pt-more-menu, .pt-cwho')) return;
    id = ev.pointerId; x0 = ev.clientX; y0 = ev.clientY; dx = 0; dy = 0; traveled = 0; lastCardX = 0; phase = 'pending';
  });
  card.addEventListener('pointermove', (ev) => {
    if (ev.pointerId !== id || phase === 'vertical') return;
    dx = ev.clientX - x0; dy = ev.clientY - y0;
    traveled = Math.max(traveled, Math.hypot(dx, dy));
    if (phase === 'pending') {
      const axis = gestureAxis(dx, dy, traveled);
      if (axis === 'tap') return;
      if (axis === 'vertical') { phase = 'vertical'; id = null; return; }
      phase = 'horizontal';
      try { card.setPointerCapture(ev.pointerId); } catch (e) { /* the finger is already gone */ }
      card.classList.add('swipe');
      shapeOf()?.classList.add('swipe');
    }
    const fb = swipeFeedback({ dx, dy, traveled, canRight: !!canRight?.() });
    lastCardX = fb.cardX;
    const tx = fb.cardX ? `translate3d(${fb.cardX}px, 0, 0)` : '';
    card.style.transform = tx;
    const shape = shapeOf();
    if (shape) shape.style.transform = tx;
    card.dataset.vers = fb.vers;
    card.style.setProperty('--swipe-p', String(fb.progress));
    if (fb.side === 'left') {
      const ind = laterIndicator(card);
      if (ind) {
        ind.style.setProperty('--swipe-x', `${fb.cardX}px`);
        ind.style.setProperty('--swipe-p', String(fb.progress));
        ind.style.setProperty('--card-h', `${card.offsetHeight || Number(card.dataset.height) || 300}px`);
        ind.dataset.vers = fb.vers;
        ind.dataset.show = fb.showLater ? '1' : '';
      }
    } else clearIndicator(card);
  });
  const resetTransform = (/** @type {HTMLElement | null} */ shape, /** @type {number} */ fromX, /** @type {boolean} */ reduced) => {
    card.style.transform = '';
    if (shape) shape.style.transform = '';
    if (reduced || !fromX || typeof card.animate !== 'function') return;
    const frames = [{ transform: `translate3d(${fromX}px, 0, 0)` }, { transform: 'translate3d(0, 0, 0)' }];
    card.animate(frames, { duration: 180, easing: 'ease-out' });
    shape?.animate(frames, { duration: 180, easing: 'ease-out' });
  };
  const end = (/** @type {PointerEvent} */ ev) => {
    if (ev.pointerId !== id) return;
    id = null;
    if (phase !== 'horizontal') { phase = 'idle'; return; }
    phase = 'idle';
    swallow = true;
    setTimeout(() => { swallow = false; }, 400);
    const shape = shapeOf();
    card.classList.remove('swipe');
    shape?.classList.remove('swipe');
    delete card.dataset.vers;
    card.style.removeProperty?.('--swipe-p');
    clearIndicator(card);
    const outcome = swipeOutcome({ dx, dy, traveled, canRight: !!canRight?.(), cancelled: ev.type === 'pointercancel' });
    const reduced = !!window.matchMedia?.(REDUCED).matches;
    if (outcome === 'later') {
      if (reduced || typeof card.animate !== 'function') {
        resetTransform(shape, 0, true);
        onLeft();
        return;
      }
      const exitX = -Math.max(card.offsetWidth + 32, 380);
      const frames = [{ transform: `translate3d(${lastCardX}px, 0, 0)` }, { transform: `translate3d(${exitX}px, 0, 0)` }];
      const anim = card.animate(frames, { duration: 140, easing: 'ease-in', fill: 'forwards' });
      const shapeAnim = shape?.animate(frames, { duration: 140, easing: 'ease-in', fill: 'forwards' });
      anim.finished.then(() => {
        anim.cancel();
        shapeAnim?.cancel();
        resetTransform(shape, 0, true);
        onLeft();
      }, () => { resetTransform(shape, 0, true); });
      return;
    }
    if (outcome === 'recommended') onRight?.();
    resetTransform(shape, lastCardX, reduced);
  };
  card.addEventListener('pointerup', end);
  card.addEventListener('pointercancel', end);
  card.addEventListener('click', (ev) => {
    if (!swallow) return;
    swallow = false;
    ev.preventDefault();
    ev.stopPropagation();
  }, true);
}
