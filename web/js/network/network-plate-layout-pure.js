// @ts-check

export const PLATE_LINE = 1.3;
export const PLATE_BASELINE_LIFT = 0.04;
export const PLATE_OVERSHOOT = 0.03;

/** @param {number} px */
export function plateBaseHeight(px) {
  return Math.ceil(px * PLATE_LINE);
}

/**
 * @param {number} px
 * @param {number} ascent measured text ascent, in the same baseline mode as capAscent
 * @param {number} capAscent measured ascent of a plain capital in the same font
 * @returns {number} whole pixels of room to add above the text, 0 when nothing rises above a plain capital
 */
export function plateHeadroom(px, ascent, capAscent) {
  if (!Number.isFinite(ascent) || !Number.isFinite(capAscent)) return 0;
  const excess = ascent - capAscent - PLATE_OVERSHOOT * px;
  return excess > 0 ? Math.ceil(excess) : 0;
}

/**
 * @param {number} px
 * @param {number} ascent
 * @param {number} capAscent
 * @returns {{H: number, baseline: number, badgeY: number}}
 */
export function plateLayout(px, ascent, capAscent) {
  const base = plateBaseHeight(px);
  const headroom = plateHeadroom(px, ascent, capAscent);
  return {
    H: base + headroom,
    baseline: base / 2 + px * PLATE_BASELINE_LIFT + headroom,
    badgeY: base / 2 + headroom,
  };
}
