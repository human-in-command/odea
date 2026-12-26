// @ts-check

const LARGE_FROM = 1600;
const SIZES = {
  large: { listLeft: 40, listWidth: 480, gap: 80, cardRight: 40, rowHeight: 96, textMargin: 40, overlap: 14 },
  small: { listLeft: 28, listWidth: 416, gap: 62, cardRight: 28, rowHeight: 92, textMargin: 28, overlap: 8 },
  medium: { listLeft: 20, listWidth: 320, gap: 42, cardRight: 20, rowHeight: 88, textMargin: 22, overlap: 6 },
};
export const ROW_RADIUS = 38;
export const CARD_RADIUS = 32;
const OUTER_RADIUS = 12;
const AROUND_ZONE = 133;
const AXIS_OFFSET = 20;

export const TAB_HEIGHT = 54;
export const TAB_DEGREES = 68;
const TAB_RADIUS = 16;
const STACK_MARGIN = 8;
const STACK_WIDEST = 720;
const STACK_TAB_WIDEST = 420;
const STACK_TAB_SHY = 72;
export const STACK_TOP = 88;
export const STACK_BELOW = 48;
const STACK_SHORT = 420;
const STACK_LEAST = 200;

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
 * @param {number} room
 */
export function stackedLayout(width, room) {
  const zone = even(Math.max(STACK_LEAST, room));
  const cardWidth = Math.min(STACK_WIDEST, width - 2 * STACK_MARGIN);
  const cardLeft = Math.round((width - cardWidth) / 2);
  const below = zone < STACK_SHORT ? 0 : STACK_BELOW;
  return {
    stacked: /** @type {const} */ (true), listLeft: cardLeft, listWidth: cardWidth, gap: 0, cardRight: cardLeft,
    rowHeight: TAB_HEIGHT, textMargin: 16, overlap: 0, zone, cardLeft, cardWidth, narrow: true, angle: TAB_DEGREES * Math.PI / 180,
    answersWidth: cardWidth - 32, bottom: zone - below, stageTop: STACK_TOP, below,
    tab: TAB_HEIGHT, tabWidth: Math.min(STACK_TAB_WIDEST, cardWidth - STACK_TAB_SHY), axis: zone - below,
  };
}

/**
 * @param {number} width
 * @param {number} height
 */
export function shapeLayout(width, height) {
  const size = width >= LARGE_FROM ? SIZES.large : width < 1280 ? SIZES.medium : SIZES.small;
  const zone = even(height - AROUND_ZONE);
  const cardLeft = size.listLeft + size.listWidth + size.gap;
  const cardWidth = width - size.cardRight - cardLeft;
  const narrow = cardWidth < 1000;
  const rise = (zone - size.rowHeight) / 2;
  const angle = slopeAngle(size.gap + size.overlap, rise);
  return {
    stacked: /** @type {const} */ (false), tab: 0, tabWidth: 0, bottom: 0, stageTop: 0, below: 0,
    ...size, zone, axis: AXIS_OFFSET + zone / 2, cardLeft, cardWidth, narrow, angle,
    answersWidth: narrow ? (cardWidth < 700 ? 260 : 326) : 440,
  };
}

/** @typedef {ReturnType<typeof shapeLayout> | ReturnType<typeof stackedLayout>} ShapeLayout */

/**
 * @param {ShapeLayout} layout
 * @param {{ natural: number, answers: number }} card
 */
export function cardHeight({ stacked, zone, bottom, stageTop }, { natural, answers }) {
  if (stacked) return Math.min(bottom - stageTop, Math.ceil(natural / 2) * 2);
  const least = answers >= 3 ? 600 : 452;
  return Math.min(zone, Math.max(least, Math.ceil(natural / 2) * 2));
}

/**
 * @param {{ selected: string | null, hasEndCard?: boolean }} state
 */
export function isIdleStage({ selected, hasEndCard = false }) {
  return !selected && !hasEndCard;
}

/**
 * @param {ShapeLayout} layout
 * @param {string} title
 * @param {string} body
 */
export function titleSize({ stacked, narrow }, title, body) {
  if (stacked) return title.length <= 90 && body.length <= 170 ? 29 : 24;
  if (title.length > 90) return narrow ? 23 : 27;
  if (body.length <= 170) return narrow ? 31 : 38;
  return narrow ? 27 : 31;
}

/**
 * @param {ShapeLayout} layout
 * @param {string} body
 */
export function bodySize({ stacked, rowHeight }, body) {
  if (stacked) return 16;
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
 * @param {ShapeLayout} layout
 * @param {number} height
 */
export function outlinePaths(layout, height) {
  if (layout.stacked) return tabPaths(layout, height);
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

/**
 * @param {ShapeLayout} layout
 * @param {number} height
 */
function tabPaths(layout, height) {
  const { cardLeft, cardWidth, bottom, tab, tabWidth, angle } = layout;
  const left = cardLeft;
  const right = cardLeft + cardWidth;
  const top = bottom - height;
  const body = top + tab;
  const r = TAB_RADIUS;
  const run = tab / Math.tan(angle);
  const end = left + tabWidth - run;
  const d = tab ? r * Math.tan(angle / 2) : 0;
  const cos = Math.cos(angle);
  const sin = Math.sin(angle);
  const slope = tab ? `L${n(end - d)} ${n(top)}Q${n(end)} ${n(top)} ${n(end + d * cos)} ${n(top + d * sin)}`
    + `L${n(end + run - d * cos)} ${n(body - d * sin)}Q${n(end + run)} ${n(body)} ${n(end + run + d)} ${n(body)}` : '';
  const head = `M${n(left + r)} ${n(top)}`;
  return {
    fill: `${head}${slope}H${n(right - r)}Q${n(right)} ${n(body)} ${n(right)} ${n(body + r)}V${n(bottom - r)}`
      + `Q${n(right)} ${n(bottom)} ${n(right - r)} ${n(bottom)}H${n(left + r)}Q${n(left)} ${n(bottom)} ${n(left)} ${n(bottom - r)}`
      + `V${n(top + r)}Q${n(left)} ${n(top)} ${n(left + r)} ${n(top)}Z`,
    gold: `${head}${slope}H${n(right - r)}`,
    goldFrom: left + r, goldTo: right - r,
    goldStops: /** @type {[number, 'line' | 'f1' | 'f2'][]} */ (
      [[0, 'line'], [0.06, 'f1'], [0.35, 'f2'], [0.7, 'f1'], [1, 'line']]),
  };
}

export const CAROUSEL_PEEK_LIMIT = 3;
export const CAROUSEL_WIDE_PX = 900;

/**
 * @param {string} kind
 * @returns {boolean}
 */
export function isCarouselPendingKind(kind) {
  return kind === 'waiting' || kind === 'permission' || kind === 'system';
}

/**
 * Orders navigable pending rows in carousel traversal order: urgent permissions, waiting
 * questions/decks (oldest first to match openingKey/nextKey), then other system cards.
 * @template {{ key: string, kind: string }} R
 * @param {R[]} rows
 * @returns {R[]}
 */
export function carouselPendingRows(rows) {
  const list = rows || [];
  const permissions = list.filter((r) => r.kind === 'permission');
  const waiting = list.filter((r) => r.kind === 'waiting').reverse();
  const system = list.filter((r) => r.kind === 'system');
  return [...permissions, ...waiting, ...system];
}

/**
 * @template {{ key: string }} R
 * @param {R[]} pendingRows
 * @param {string | null} currentKey
 * @returns {{ index: number, total: number }}
 */
export function carouselPosition(pendingRows, currentKey) {
  const total = (pendingRows || []).length;
  if (!total) return { index: 0, total: 0 };
  const idx = pendingRows.findIndex((r) => r.key === currentKey);
  return { index: (idx >= 0 ? idx : 0) + 1, total };
}

/**
 * @template {{ key: string }} R
 * @param {R[]} pendingRows
 * @param {string | null} currentKey
 * @param {1 | -1} step
 * @returns {string | null}
 */
export function carouselStepKey(pendingRows, currentKey, step) {
  const total = (pendingRows || []).length;
  if (total < 2) return null;
  const idx = pendingRows.findIndex((r) => r.key === currentKey);
  const from = idx >= 0 ? idx : 0;
  return pendingRows[(from + step + total) % total].key;
}

/**
 * @template {{ key: string }} R
 * @param {R[]} pendingRows
 * @param {string | null} currentKey
 * @param {number} [limit]
 * @returns {{ row: R, depth: number }[]}
 */
export function carouselPeekItems(pendingRows, currentKey, limit = CAROUSEL_PEEK_LIMIT) {
  const total = (pendingRows || []).length;
  const count = Math.min(Math.max(0, limit), Math.max(0, total - 1));
  if (!count) return [];
  const idx = pendingRows.findIndex((r) => r.key === currentKey);
  const from = idx >= 0 ? idx : 0;
  /** @type {{ row: R, depth: number }[]} */
  const out = [];
  for (let depth = 1; depth <= count; depth += 1) {
    out.push({ row: pendingRows[(from + depth) % total], depth });
  }
  return out;
}

/**
 * @param {number} depth
 * @param {boolean} wide
 * @returns {{ x: number, y: number, scale: number, opacity: number }}
 */
export function carouselPeekPose(depth, wide) {
  const d = Math.max(1, Math.min(CAROUSEL_PEEK_LIMIT, depth));
  if (wide) {
    return {
      x: [0, 22, 42, 60][d],
      y: [0, 10, 20, 29][d],
      scale: [1, 0.976, 0.952, 0.928][d],
      opacity: [1, 0.82, 0.60, 0.40][d],
    };
  }
  return {
    x: 0,
    y: [0, 10, 19, 27][d],
    scale: [1, 0.972, 0.944, 0.916][d],
    opacity: [1, 0.80, 0.56, 0.35][d],
  };
}

/**
 * @param {'decisions' | 'history'} requestedMode
 * @param {number} pendingCount
 * @returns {'decisions' | 'history'}
 */
export function carouselViewMode(requestedMode, pendingCount) {
  if (pendingCount <= 0) return 'history';
  return requestedMode === 'history' ? 'history' : 'decisions';
}

/**
 * @template {{ kind: string }} R
 * @param {R[]} rows
 * @returns {R[]}
 */
export function carouselHistoryRows(rows) {
  return (rows || []).filter((r) => r.kind === 'past' || r.kind === 'later');
}
