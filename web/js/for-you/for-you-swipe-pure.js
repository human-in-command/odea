// @ts-check
/* Odea v2 — for-you-swipe-pure.js: phone swipe rules (pure: no DOM, no network). */

import { CLICK_THRESHOLD, GESTURE_THRESHOLD, classifyGesture } from './for-you-sections-pure.js';

export const LEFT_EDGE_PX = 24;
export const RIGHT_SHIFT_MAX = 8;
export const LATER_REVEAL_PX = 52;

const clamp01 = (/** @type {number} */ v) => Math.max(0, Math.min(1, v));

/**
 * Gestures starting on the left edge belong to the browser back navigation.
 * @param {number} x0
 */
export function isLeftEdgeStart(x0) {
  return x0 <= LEFT_EDGE_PX;
}

/**
 * @param {{ hasRecommended?: boolean, isPermission?: boolean, isMulti?: boolean, isDeck?: boolean, isAnswered?: boolean }} opts
 */
export function canSwipeRight({ hasRecommended = false, isPermission = false, isMulti = false, isDeck = false, isAnswered = false } = {}) {
  return Boolean(hasRecommended && !isPermission && !isMulti && !isDeck && !isAnswered);
}

/**
 * @param {number} dx
 * @param {number} dy
 * @param {number} traveled
 * @returns {'tap' | 'horizontal' | 'vertical'}
 */
export function gestureAxis(dx, dy, traveled) {
  const far = Math.max(traveled || 0, Math.hypot(dx, dy));
  if (far < CLICK_THRESHOLD) return 'tap';
  return Math.abs(dx) > Math.abs(dy) ? 'horizontal' : 'vertical';
}

/**
 * @param {{ dx: number, dy: number, traveled: number, canRight: boolean }} input
 * @returns {{ side: 'left' | 'right' | 'none', progress: number, ready: boolean, showLater: boolean, cardX: number, vers: '' | 'presque-tard' | 'tard' | 'presque-droite' | 'droite' }}
 */
export function swipeFeedback({ dx, dy, traveled, canRight }) {
  const ax = Math.abs(dx), ay = Math.abs(dy);
  if (dx < 0) {
    const progress = clamp01(-dx / GESTURE_THRESHOLD);
    const ready = classifyGesture(dx, dy, traveled) === 'tard';
    return {
      side: 'left',
      progress,
      ready,
      showLater: -dx >= LATER_REVEAL_PX,
      cardX: dx,
      vers: ready ? 'tard' : -dx >= CLICK_THRESHOLD && ax > ay ? 'presque-tard' : '',
    };
  }
  if (dx > 0 && canRight) {
    const progress = clamp01(dx / GESTURE_THRESHOLD);
    const ready = classifyGesture(dx, dy, traveled) === 'reco';
    return {
      side: 'right',
      progress,
      ready,
      showLater: false,
      cardX: Math.min(RIGHT_SHIFT_MAX, (dx * RIGHT_SHIFT_MAX) / GESTURE_THRESHOLD),
      vers: ready ? 'droite' : dx >= CLICK_THRESHOLD && ax > ay ? 'presque-droite' : '',
    };
  }
  return { side: 'none', progress: 0, ready: false, showLater: false, cardX: 0, vers: '' };
}

/**
 * @param {{ dx: number, dy: number, traveled: number, canRight: boolean, cancelled?: boolean }} input
 * @returns {'later' | 'recommended' | 'none'}
 */
export function swipeOutcome({ dx, dy, traveled, canRight, cancelled = false }) {
  if (cancelled) return 'none';
  const gesture = classifyGesture(dx, dy, traveled);
  if (gesture === 'tard') return 'later';
  if (gesture === 'reco' && canRight) return 'recommended';
  return 'none';
}
