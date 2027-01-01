export const PLATE_LINE = 1.3;
export const PLATE_BASELINE_LIFT = 0.04;
export const PLATE_OVERSHOOT = 0.03;

export function plateBaseHeight(px: number) {
  return Math.ceil(px * PLATE_LINE);
}

export function plateHeadroom(px: number, ascent: number, capAscent: number): number {
  if (!Number.isFinite(ascent) || !Number.isFinite(capAscent)) return 0;
  const excess = ascent - capAscent - PLATE_OVERSHOOT * px;
  return excess > 0 ? Math.ceil(excess) : 0;
}

export function plateLayout(px: number, ascent: number, capAscent: number, descent: number, capDescent: number): {H: number, baseline: number, badgeY: number} {
  const base = plateBaseHeight(px);
  const headroom = plateHeadroom(px, ascent, capAscent);
  return {
    H: base + headroom + plateHeadroom(px, descent, capDescent),
    baseline: base / 2 + px * PLATE_BASELINE_LIFT + headroom,
    badgeY: base / 2 + headroom,
  };
}
