export const DEFAULT_VIEWPORT_MARGIN = 8;

export type ClampPopoverParams = {
  left: number;
  right: number;
  viewportWidth: number;
  margin?: number;
};

export function clampPopoverX({ left, right, viewportWidth, margin = DEFAULT_VIEWPORT_MARGIN }: ClampPopoverParams): number {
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

export function clampPopoverTransform(shiftX: number): string {
  return Number.isFinite(shiftX) && shiftX !== 0 ? `translateX(${shiftX}px)` : '';
}

export function shouldClampPopover(position: string, hidden: boolean): boolean {
  return !hidden && position !== 'fixed';
}
