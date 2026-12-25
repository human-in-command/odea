import { classifyGesture, CLICK_THRESHOLD } from './for-you-pure.js';
import { PHONE } from './for-you-shared.js';

/**
 * With a finger, on phones: swipe left = later, up = next. As soon as the finger has moved
 * beyond the tap threshold, the following click is swallowed: an option never leaves from a
 * swipe.
 * @param {HTMLElement} card
 * @param {(direction: 'tard' | 'suivante') => void} push
 */
export function armSwipe(card, push) {
  /** @type {number | null} */
  let id = null;
  let x0 = 0, y0 = 0, dx = 0, dy = 0, traveled = 0, swiped = false, swallow = false;
  card.addEventListener('pointerdown', (ev) => {
    swallow = false;
    if (ev.pointerType === 'mouse' || !PHONE.matches || id !== null) return;
    if (/** @type {Element} */ (ev.target).closest('textarea, input, select, .pt-free')) return;
    id = ev.pointerId; x0 = ev.clientX; y0 = ev.clientY; dx = 0; dy = 0; traveled = 0; swiped = false;
  });
  card.addEventListener('pointermove', (ev) => {
    if (ev.pointerId !== id) return;
    dx = ev.clientX - x0; dy = ev.clientY - y0;
    traveled = Math.max(traveled, Math.hypot(dx, dy));
    if (!swiped && traveled >= CLICK_THRESHOLD) {
      swiped = true;
      try { card.setPointerCapture(ev.pointerId); } catch (e) { /* the finger is already gone */ }
      card.classList.add('swipe');
    }
    if (!swiped) return;
    card.style.transform = `translate(${dx}px, ${Math.min(0, dy)}px) rotate(${dx / 16}deg)`;
    const toward = classifyGesture(dx, dy, traveled);
    card.dataset.vers = toward === 'tard' || toward === 'suivante' ? toward
      : dx < -CLICK_THRESHOLD * 4 && -dx > -dy ? 'presque-tard' : dy < -CLICK_THRESHOLD * 4 ? 'presque-suivante' : '';
  });
  const end = (/** @type {PointerEvent} */ ev) => {
    if (ev.pointerId !== id) return;
    id = null;
    if (!swiped) return;
    swallow = true;
    setTimeout(() => { swallow = false; }, 400);
    card.classList.remove('swipe');
    delete card.dataset.vers;
    const g = ev.type === 'pointercancel' ? 'rien' : classifyGesture(dx, dy, traveled);
    if (g === 'tard' || g === 'suivante') push(g);
    else card.style.transform = '';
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
