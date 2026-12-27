// @ts-check

import { CLICK_THRESHOLD, GESTURE_THRESHOLD, classifyGesture } from './for-you-sections-pure.js';

export const LEFT_EDGE_PX = 24;
export const RIGHT_SHIFT_MAX = 8;
export const BLOCKED_SHIFT_MAX = 12;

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
 * @param {{ dx: number, dy: number, traveled: number, canRight: boolean, canLeft?: boolean }} input
 * @returns {{ side: 'left' | 'right' | 'none', progress: number, ready: boolean, cardX: number, vers: '' | 'presque-suiv' | 'suiv' | 'presque-droite' | 'droite' }}
 */
export function swipeFeedback({ dx, dy, traveled, canRight, canLeft = true }) {
  const ax = Math.abs(dx), ay = Math.abs(dy);
  if (dx < 0 && !canLeft) {
    return { side: 'left', progress: 0, ready: false, cardX: Math.max(dx / 4, -BLOCKED_SHIFT_MAX), vers: '' };
  }
  if (dx < 0) {
    const progress = clamp01(-dx / GESTURE_THRESHOLD);
    const ready = classifyGesture(dx, dy, traveled) === 'suiv';
    return {
      side: 'left',
      progress,
      ready,
      cardX: dx,
      vers: ready ? 'suiv' : -dx >= CLICK_THRESHOLD && ax > ay ? 'presque-suiv' : '',
    };
  }
  if (dx > 0 && canRight) {
    const progress = clamp01(dx / GESTURE_THRESHOLD);
    const ready = classifyGesture(dx, dy, traveled) === 'reco';
    return {
      side: 'right',
      progress,
      ready,
      cardX: Math.min(RIGHT_SHIFT_MAX, (dx * RIGHT_SHIFT_MAX) / GESTURE_THRESHOLD),
      vers: ready ? 'droite' : dx >= CLICK_THRESHOLD && ax > ay ? 'presque-droite' : '',
    };
  }
  return { side: 'none', progress: 0, ready: false, cardX: 0, vers: '' };
}

/**
 * @param {{ dx: number, dy: number, traveled: number, canRight: boolean, canLeft?: boolean, cancelled?: boolean }} input
 * @returns {'next' | 'recommended' | 'none'}
 */
export function swipeOutcome({ dx, dy, traveled, canRight, canLeft = true, cancelled = false }) {
  if (cancelled) return 'none';
  const gesture = classifyGesture(dx, dy, traveled);
  if (gesture === 'suiv' && canLeft) return 'next';
  if (gesture === 'reco' && canRight) return 'recommended';
  return 'none';
}
