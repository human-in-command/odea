// @ts-check

/** Under this width the two columns are tighter. */
const LARGE_FROM = 1600;
const SIZES = {
  large: { listLeft: 40, listWidth: 480, gap: 80, cardRight: 40, rowHeight: 96, textMargin: 40, overlap: 14 },
  small: { listLeft: 28, listWidth: 416, gap: 62, cardRight: 28, rowHeight: 92, textMargin: 28, overlap: 8 },
};
export const ROW_RADIUS = 38;
export const CARD_RADIUS = 32;
const AROUND_ZONE = 133;
const AXIS_OFFSET = 20;

/** @param {number} n */
const even = (n) => Math.floor(n / 2) * 2;

/**
 * The angle of the slope for a rise of `rise` over `run`, once the rounded foot is taken off.
 * @param {number} run
 * @param {number} rise
 */
export function slopeAngle(run, rise) {
  let angle = 1.3;
  for (let i = 0; i < 60; i++) angle = Math.atan(rise / (run - ROW_RADIUS * Math.tan(angle / 2)));
  return angle;
}

/**
 * Every size of the shape for a window. `zone` is the height of the tallest card, `axis` the
 * line the chosen row and every card are centred on, from the top of the view.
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
    intoCard: Math.ceil(size.overlap + CARD_RADIUS * Math.tan(angle / 2)),
  };
}

/** @typedef {ReturnType<typeof shapeLayout>} ShapeLayout */

/**
 * @param {ShapeLayout} layout
 * @param {{ natural: number, answers: number }} card `natural` is the height its content asks for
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

/** @param {number} n */
const n = (n) => +n.toFixed(2);

/**
 * One half of the outline between the chosen row and the card, drawn for the tallest card from
 * the corner of the row (0,0): x towards the card, y away from the axis. `foot` never moves,
 * `corner` slides along the slope to the edge of a shorter card: `shift` pixels of x for each
 * pixel of y. Nothing is stretched.
 * @param {ShapeLayout} layout
 */
export function slopePaths({ angle, gap, overlap, zone, rowHeight }) {
  const run = gap + overlap;
  const rise = (zone - rowHeight) / 2;
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const footTangent = ROW_RADIUS * Math.tan(angle / 2);
  const cornerTangent = CARD_RADIUS * Math.tan(angle / 2);
  /** @param {number} y */
  const xAt = (y) => n(run - (rise - y) / Math.tan(angle));
  const cut = footTangent * sin;
  const bend = `M0 0Q${n(footTangent)} 0 ${xAt(cut)} ${n(cut)}`;
  const cornerStart = `${n(run - cornerTangent * cos)} ${n(rise - cornerTangent * sin)}`;
  const cornerEnd = `Q${n(run)} ${n(rise)} ${n(run + cornerTangent)} ${n(rise)}`;
  return {
    cut, shift: cos / sin, end: run + cornerTangent,
    foot: `${bend}L${xAt(cut + 2)} ${n(cut + 2)}`,
    inside: `${bend}L${xAt(rise + 8)} ${n(rise + 8)}H-2V0Z`,
    outside: `M${cornerStart}${cornerEnd}V${n(rise + 8)}H${n(run - cornerTangent - 30)}Z`,
    corner: `M${xAt(-rise)} ${n(-rise)}L${cornerStart}${cornerEnd}`,
  };
}

/**
 * Where the corner of a card of `height` sits, from the one of the tallest card.
 * @param {ShapeLayout} layout
 * @param {number} height
 */
export function cornerOffset({ zone, angle }, height) {
  const y = (zone - height) / 2;
  return { x: n(-y / Math.tan(angle)), y: n(-y) };
}
