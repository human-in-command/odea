/*
 * Odea v2 — the user's interface, for-you-fit.js:
 * the height of the top card of the "For You" pile. Measured once placed, and again whenever the
 * card's content changes, whatever drew it: the options, a refusal, a deck's choices loaded
 * after the card. A phone card taller than the screen takes its height; its body folds.
 *
 * Imports `for-you-shared.js` and `for-you-pure.js`; never imports `for-you-stack.js`.
 */

import { $ } from '../core/core.js';
import { bodyMode, cardIsTall, overflowsBox } from './for-you-pure.js';
import { PHONE, ptState } from './for-you-shared.js';

/** The observer of the scene of the top card: one at a time, replaced on each draw. @type {MutationObserver | null} */
let fitWatch = null;
let fitPending = false;

/**
 * Asks for a measure of the top card on the next frame; several changes in one frame measure once.
 * @param {HTMLElement} zone
 */
export function fitLater(zone) {
  if (fitPending) return;
  fitPending = true;
  requestAnimationFrame(() => fitAbove(zone));
}

/**
 * Watches the scene of the top card: any change of its content (nodes or text, whatever drew
 * it) measures the card again. Classes and the `hidden` flag are not watched: the measure
 * writes them, and must not call itself.
 * @param {HTMLElement} scene
 * @param {HTMLElement} zone
 */
export function watchFit(scene, zone) {
  if (typeof MutationObserver === 'undefined') return;
  if (fitWatch) fitWatch.disconnect();
  fitWatch = new MutationObserver(() => fitLater(zone));
  fitWatch.observe(scene, { childList: true, characterData: true, subtree: true });
}

/**
 * Measures the top card as it is now. The card is read without `tall` first: once it takes its
 * height it never overflows, so the flag has to be taken off to see the real size. On phones, a
 * card taller than the screen takes its height; its body folds if it exceeds, unless unfolded.
 * @param {HTMLElement} zone
 */
function fitAbove(zone) {
  fitPending = false;
  const above = $('.pt-card.above', zone);
  if (!above) return;
  // Taking `tall` off shrinks the card for a moment: the page (`main`) shortens, and the browser
  // moves its scroll up. The position is kept and put back once the layout is settled.
  const page = above.closest('main');
  const scrolled = page ? page.scrollTop : 0;
  const tel = PHONE.matches;
  above.classList.remove('tall');
  above.classList.toggle('tall', cardIsTall(tel, above.scrollHeight, above.clientHeight));
  const c = $('.pt-cbody', above);
  if (c) {
    const expanded = ptState.expanded.has(Number(above.dataset.rid));
    const mode = bodyMode(tel, expanded, overflowsBox(c.scrollHeight, c.clientHeight));
    c.classList.toggle('entier', mode === 'entier');
    const read = $('.pt-read', above);
    if (read) read.hidden = mode === 'entier';
  }
  if (page) page.scrollTop = scrolled;
}
