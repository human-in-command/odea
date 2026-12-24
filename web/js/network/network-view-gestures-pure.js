// @ts-check

export const WHEEL_ZOOM_PER_PX = 0.0018;
export const PINCH_ZOOM = 0.006;
export const ZOOM_EASE_MS = 75;
export const DRAG_TURN_DEG_PER_PX = 0.25;

/**
 * @param {boolean} reduced the reduced-motion preference
 * @param {number} ms the duration of the movement, in milliseconds
 * @returns {number} the duration to play: none when the motion is reduced
 */
export function motionMs(reduced, ms) {
  return reduced ? 0 : ms;
}
