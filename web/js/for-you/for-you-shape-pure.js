// @ts-check

const LARGE_FROM = 1600;
const SIZES = {
  large: { listLeft: 40, listWidth: 480, gap: 80, cardRight: 40, rowHeight: 96, textMargin: 40, overlap: 14 },
  small: { listLeft: 28, listWidth: 416, gap: 62, cardRight: 28, rowHeight: 92, textMargin: 28, overlap: 8 },
};
export const ROW_RADIUS = 38;
export const CARD_RADIUS = 32;
const OUTER_RADIUS = 12;
const AROUND_ZONE = 133;
const AXIS_OFFSET = 20;

const even = (/** @type {number} */ n) => Math.floor(n / 2) * 2;

/**
 * @param {number} run
 * @param {number} rise
 */
export function slopeAngle(run, rise) {
  let angle = 1.3;
  for (let i = 0; i < 60; i++) angle = Math.atan(rise / (run - ROW_RADIUS * Math.tan(angle / 2)));
  return angle;
}

/**
 * @param {number} width
 * @param {number} height
 */
export function shapeLayout(width, height) {
  const size = width >= LARGE_FROM ? SIZES.large : SIZES.small;
  const zone = even(height - AROUND_ZONE);
  const cardLeft = size.listLeft + size.listWidth + size.gap;
  const cardWidth = width - size.cardRight - cardLeft;
  const narrow = cardWidth < 1000;
  const rise = (zone - size.rowHeight) / 2;
  const angle = slopeAngle(size.gap + size.overlap, rise);
  return {
    ...size, zone, axis: AXIS_OFFSET + zone / 2, cardLeft, cardWidth, narrow, angle,
    answersWidth: narrow ? 326 : 440,
  };
}

/** @typedef {ReturnType<typeof shapeLayout>} ShapeLayout */

/**
 * @param {ShapeLayout} layout
 * @param {{ natural: number, answers: number }} card
 */
export function cardHeight({ zone }, { natural, answers }) {
  const least = answers >= 3 ? 600 : 452;
  return Math.min(zone, Math.max(least, Math.ceil(natural / 2) * 2));
}

/**
 * @param {ShapeLayout} layout
 * @param {string} title
 * @param {string} body
 */
export function titleSize({ narrow }, title, body) {
  if (title.length > 90) return narrow ? 23 : 27;
  if (body.length <= 170) return narrow ? 31 : 38;
  return narrow ? 27 : 31;
}

/**
 * @param {ShapeLayout} layout
 * @param {string} body
 */
export function bodySize({ rowHeight }, body) {
  if (body.length > 170) return 15;
  return rowHeight === SIZES.large.rowHeight ? 17.5 : 16;
}

const n = (/** @type {number} */ value) => +value.toFixed(2);

/**
 * @param {number} from
 * @param {number} rowEnd
 * @param {number} to
 */
function goldSheen(from, rowEnd, to) {
  const row = (/** @type {number} */ share) => n(share * (rowEnd - from) / (to - from));
  return { goldFrom: from, goldTo: to, goldStops: /** @type {[number, 'line' | 'f1' | 'f2'][]} */ ([
    [0, 'line'], [row(0.07), 'f1'], [row(0.3), 'f1'], [row(0.56), 'f2'], [row(0.84), 'f1'], [row(1), 'f1'],
    [n(row(1) + (1 - row(1)) * 0.55), 'f1'], [1, 'line']]) };
}

/**
 * The outline of the chosen row and its card, as one path from the top of the view, and the
 * lower edge that carries the gold. A shorter card keeps the angle of the tallest one: its
 * corner slides along the slope.
 * @param {ShapeLayout} layout
 * @param {number} height of the card
 */
export function outlinePaths(layout, height) {
  const { angle, gap, overlap, zone, rowHeight, axis, listLeft, listWidth, cardLeft, cardWidth } = layout;
  const left = listLeft - 12;
  const x0 = listLeft + listWidth;
  const right = cardLeft + cardWidth;
  const rise = (height - rowHeight) / 2;
  const run = gap + overlap - (zone - height) / 2 / Math.tan(angle);
  const foot = ROW_RADIUS * Math.tan(angle / 2);
  const corner = CARD_RADIUS * Math.tan(angle / 2);
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const bend = { x: foot + foot * cos, y: foot * sin };
  const meet = { x: run - corner * cos, y: rise - corner * sin };
  /** @param {number} side -1 above the row, 1 below */
  const half = (side) => {
    const edge = axis + side * rowHeight / 2;
    const at = (/** @type {number} */ x, /** @type {number} */ y) => `${n(x0 + x)} ${n(edge + side * y)}`;
    return { edge, end: n(x0 + run + corner), out: `Q${at(foot, 0)} ${at(bend.x, bend.y)}L${at(meet.x, meet.y)}Q${at(run, rise)} ${at(run + corner, rise)}`,
      back: `Q${at(run, rise)} ${at(meet.x, meet.y)}L${at(bend.x, bend.y)}Q${at(foot, 0)} ${at(0, 0)}` };
  };
  const top = half(-1);
  const low = half(1);
  const y0 = axis - height / 2;
  const y1 = axis + height / 2;
  const r = OUTER_RADIUS;
  return {
    fill: `M${n(left + OUTER_RADIUS)} ${n(top.edge)}H${x0}${top.out}H${n(right - r)}Q${right} ${n(y0)} ${right} ${n(y0 + r)}`
      + `V${n(y1 - r)}Q${right} ${n(y1)} ${n(right - r)} ${n(y1)}H${low.end}${low.back}H${n(left + OUTER_RADIUS)}`
      + `Q${left} ${n(low.edge)} ${left} ${n(low.edge - OUTER_RADIUS)}V${n(top.edge + OUTER_RADIUS)}Q${left} ${n(top.edge)} ${n(left + OUTER_RADIUS)} ${n(top.edge)}Z`,
    gold: `M${n(left + OUTER_RADIUS)} ${n(low.edge)}H${x0}${low.out}H${n(right - r)}`,
    ...goldSheen(left + OUTER_RADIUS, x0, n(low.end + 190)),
  };
}
