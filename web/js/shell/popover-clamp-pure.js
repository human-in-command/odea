// @ts-check

export const DEFAULT_VIEWPORT_MARGIN = 8;

/**
 * @param {{ left: number, right: number, viewportWidth: number, margin?: number }} params
 * @returns {number}
 */
export function clampPopoverX({ left, right, viewportWidth, margin = DEFAULT_VIEWPORT_MARGIN }) {
  if (!Number.isFinite(left) || !Number.isFinite(right) || !Number.isFinite(viewportWidth) || viewportWidth <= 0) {
    return 0;
  }
  const safeMargin = Number.isFinite(margin) && margin > 0 ? margin : 0;
  const minLeft = safeMargin;
  const maxRight = viewportWidth - safeMargin;
  const width = right - left;
  if (!Number.isFinite(width) || width < 0) return 0;

  if (width > maxRight - minLeft) {
    const targetLeft = maxRight > minLeft ? minLeft : 0;
    return targetLeft - left;
  }
  if (left < minLeft) return minLeft - left;
  if (right > maxRight) return maxRight - right;
  return 0;
}

/**
 * @param {number} shiftX
 * @returns {string}
 */
export function clampPopoverTransform(shiftX) {
  return Number.isFinite(shiftX) && shiftX !== 0 ? `translateX(${shiftX}px)` : '';
}

/**
 * @param {string} position
 * @param {boolean} hidden
 * @returns {boolean}
 */
export function shouldClampPopover(position, hidden) {
  return !hidden && position !== 'fixed';
}
