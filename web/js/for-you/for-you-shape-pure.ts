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

const even = (n: number) => Math.floor(n / 2) * 2;

export function slopeAngle(run: number, rise: number) {
  let angle = 1.3;
  for (let i = 0; i < 60; i++) angle = Math.atan(rise / (run - ROW_RADIUS * Math.tan(angle / 2)));
  return angle;
}

export function stackedLayout(width: number, room: number) {
  const zone = even(Math.max(STACK_LEAST, room));
  const cardWidth = Math.min(STACK_WIDEST, width - 2 * STACK_MARGIN);
  const cardLeft = Math.round((width - cardWidth) / 2);
  const below = zone < STACK_SHORT ? 0 : STACK_BELOW;
  return {
    stacked: (true as const), listLeft: cardLeft, listWidth: cardWidth, gap: 0, cardRight: cardLeft,
    rowHeight: TAB_HEIGHT, textMargin: 16, overlap: 0, zone, cardLeft, cardWidth, narrow: true, angle: TAB_DEGREES * Math.PI / 180,
    answersWidth: cardWidth - 32, bottom: zone - below, stageTop: STACK_TOP, below,
    tab: TAB_HEIGHT, tabWidth: Math.min(STACK_TAB_WIDEST, cardWidth - STACK_TAB_SHY), axis: zone - below,
  };
}

export function shapeLayout(width: number, height: number) {
  const size = width >= LARGE_FROM ? SIZES.large : width < 1280 ? SIZES.medium : SIZES.small;
  const zone = even(height - AROUND_ZONE);
  const cardLeft = size.listLeft + size.listWidth + size.gap;
  const cardWidth = width - size.cardRight - cardLeft;
  const narrow = cardWidth < 1000;
  const rise = (zone - size.rowHeight) / 2;
  const angle = slopeAngle(size.gap + size.overlap, rise);
  return {
    stacked: (false as const), tab: 0, tabWidth: 0, bottom: 0, stageTop: 0, below: 0,
    ...size, zone, axis: AXIS_OFFSET + zone / 2, cardLeft, cardWidth, narrow, angle,
    answersWidth: narrow ? (cardWidth < 700 ? 260 : 326) : 440,
  };
}

export type ShapeLayout = ReturnType<typeof shapeLayout> | ReturnType<typeof stackedLayout>;

export function cardHeight({ stacked, zone, bottom, stageTop }: ShapeLayout, { natural, answers }: { natural: number, answers: number }) {
  if (stacked) return Math.min(bottom - stageTop, Math.ceil(natural / 2) * 2);
  const least = answers >= 3 ? 600 : 452;
  return Math.min(zone, Math.max(least, Math.ceil(natural / 2) * 2));
}

export function isIdleStage({ selected, hasEndCard = false }: { selected: string | null, hasEndCard?: boolean }) {
  return !selected && !hasEndCard;
}

export function titleSize({ stacked, narrow }: ShapeLayout, title: string, body: string) {
  if (stacked) return title.length <= 90 && body.length <= 170 ? 29 : 24;
  if (title.length > 90) return narrow ? 23 : 27;
  if (body.length <= 170) return narrow ? 31 : 38;
  return narrow ? 27 : 31;
}

export function bodySize({ stacked, rowHeight }: ShapeLayout, body: string) {
  if (stacked) return 16;
  if (body.length > 170) return 15;
  return rowHeight === SIZES.large.rowHeight ? 17.5 : 16;
}

const n = (value: number) => +value.toFixed(2);

function goldSheen(from: number, rowEnd: number, to: number) {
  const row = (share: number) => n(share * (rowEnd - from) / (to - from));
  return { goldFrom: from, goldTo: to, goldStops: ([
    [0, 'line'], [row(0.07), 'f1'], [row(0.3), 'f1'], [row(0.56), 'f2'], [row(0.84), 'f1'], [row(1), 'f1'],
    [n(row(1) + (1 - row(1)) * 0.55), 'f1'], [1, 'line']] as [number, 'line' | 'f1' | 'f2'][]) };
}

export function outlinePaths(layout: ShapeLayout, height: number) {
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
  const half = (side: number) => {
    const edge = axis + side * rowHeight / 2;
    const at = (x: number, y: number) => `${n(x0 + x)} ${n(edge + side * y)}`;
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

function tabPaths(layout: ShapeLayout, height: number) {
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
    goldStops: (
      [[0, 'line'], [0.06, 'f1'], [0.35, 'f2'], [0.7, 'f1'], [1, 'line']] as [number, 'line' | 'f1' | 'f2'][]),
  };
}

export const CAROUSEL_PEEK_LIMIT = 5;
export const CAROUSEL_WIDE_PX = 900;
export const CAROUSEL_LARGE_PX = 1200;
export const CAROUSEL_XL_PX = 1520;
export const CAROUSEL_END_KEY = '__p2_end__';
export const CAROUSEL_PAST_SIDE = (-1 as -1 | 1);

export function carouselSideDepth(width: number): 1 | 2 | 3 | 4 | 5 {
  const w = Number(width) || 1440;
  if (w >= 2600) return 5;
  if (w >= 2100) return 4;
  if (w >= 1600) return 3;
  if (w >= 1280) return 2;
  return 1;
}

export function carouselBand(width: number): 'xl' | 'wide' | 'medium' | 'narrow' {
  if (width >= CAROUSEL_XL_PX) return 'xl';
  if (width >= CAROUSEL_LARGE_PX) return 'wide';
  return width >= CAROUSEL_WIDE_PX ? 'medium' : 'narrow';
}

export function isCarouselPendingKind(kind: string): boolean {
  return kind === 'waiting' || kind === 'permission' || kind === 'system';
}

/**
 * Orders navigable pending rows in carousel traversal order: urgent permissions, waiting
 * questions/decks (in priority order, to match openingKey/nextKey), then other system cards.
 */
export function carouselPendingRows<R extends { key: string, kind: string, card?: boolean, asks?: boolean }>(rows: R[]): R[] {
  const list = rows || [];
  const permissions = list.filter((r) => r.kind === 'permission');
  const waiting = list.filter((r) => r.kind === 'waiting').reverse();
  const system = list.filter((r) => r.kind === 'system');
  const requests = system.filter((r) => r.card && r.asks);
  return [...permissions, ...requests, ...waiting,
    ...system.filter((r) => !requests.includes(r))];
}

/** Builds the linear chronological carousel track using pastSide (-1: past on left, +1: past on right). */
export function carouselTrackRows<R extends { key: string, kind: string }>(rows: R[], pastSide: -1 | 1 = CAROUSEL_PAST_SIDE): (R | { key: string, kind: 'end', rid: null, title: string, author: string, subject: string, at: string })[] {
  const list = rows || [];
  const pastNewest = list.filter((r) => r.kind === 'past');
  const pending = carouselPendingRows(list);
  const frontier = pending.length
    ? pending
    : [{ key: CAROUSEL_END_KEY, kind: ('end' as const), rid: null, title: '', author: '', subject: '', at: '' }];
  return pastSide < 0 ? [...pastNewest.slice().reverse(), ...frontier] : [...frontier.slice().reverse(), ...pastNewest];
}

export function carouselInitialKey<R extends { key: string, kind: string }>(trackRows: R[], pastSide: -1 | 1 = CAROUSEL_PAST_SIDE): string | null {
  const list = trackRows || [];
  const present = pastSide < 0
    ? list.find((r) => r.kind !== 'past')
    : [...list].reverse().find((r) => r.kind !== 'past');
  return present ? present.key : (list[0]?.key || null);
}

export function carouselPosition<R extends { key: string }>(pendingRows: R[], currentKey: string | null): { index: number, total: number } {
  const total = (pendingRows || []).length;
  if (!total) return { index: 0, total: 0 };
  const idx = pendingRows.findIndex((r) => r.key === currentKey);
  return { index: (idx >= 0 ? idx : 0) + 1, total };
}

export function carouselBounds<R extends { key: string, kind: string }>(trackRows: R[], currentKey: string | null, pastSide: -1 | 1 = CAROUSEL_PAST_SIDE): { index: number, total: number, hasPrev: boolean, hasNext: boolean, atPast: boolean, awayFromPresent: number, nearPastEdge: boolean, presentKey: string | null } {
  const list = trackRows || [];
  const total = list.length;
  if (!total) {
    return { index: -1, total: 0, hasPrev: false, hasNext: false, atPast: false, awayFromPresent: 0, nearPastEdge: false, presentKey: null };
  }
  const presentIdx = pastSide < 0
    ? list.findIndex((r) => r.kind !== 'past')
    : (list.length - 1 - [...list].reverse().findIndex((r) => r.kind !== 'past'));
  const validPresent = presentIdx >= 0 && list[presentIdx]?.kind !== 'past' ? presentIdx : -1;
  const rawIdx = list.findIndex((r) => r.key === currentKey);
  const index = rawIdx >= 0 ? rawIdx : (validPresent >= 0 ? validPresent : 0);
  const presentKey = validPresent >= 0 ? list[validPresent].key : null;
  const atPast = list[index]?.kind === 'past';
  const awayFromPresent = atPast && validPresent >= 0 ? Math.abs(validPresent - index) : 0;
  const nearPastEdge = pastSide < 0 ? index <= 3 : (total - 1 - index) <= 3;
  return {
    index,
    total,
    hasPrev: index > 0,
    hasNext: index < total - 1,
    atPast,
    awayFromPresent,
    nearPastEdge,
    presentKey,
  };
}

/** Linear carousel step (no circular wrap-around at edges). */
export function carouselStepKey<R extends { key: string, kind?: string }>(trackRows: R[], currentKey: string | null, step: 1 | -1): string | null {
  const list = trackRows || [];
  if (list.length < 2) return null;
  const fallback = list.findIndex((r) => r.kind !== 'past');
  const rawIdx = currentKey == null ? fallback : list.findIndex((r) => r.key === currentKey);
  const from = rawIdx >= 0 ? rawIdx : (fallback >= 0 ? fallback : 0);
  const target = from + (step < 0 ? -1 : 1);
  if (target < 0 || target >= list.length) return null;
  return list[target].key;
}

export function carouselPeekItems<R extends { key: string, kind?: string }>(trackRows: R[], currentKey: string | null, bandOrWidth: 'xl' | 'wide' | 'medium' | 'narrow' | number = 'wide'): { row: R, slot: number, depth: number, side: 'left' | 'right' | 'stack' }[] {
  const list = trackRows || [];
  if (list.length < 2) return [];
  const band = typeof bandOrWidth === 'number'
    ? carouselBand(bandOrWidth)
    : (bandOrWidth === 'xl' || bandOrWidth === 'medium' || bandOrWidth === 'narrow' ? bandOrWidth : 'wide');
  const fallback = list.findIndex((r) => r.kind !== 'past');
  const rawIdx = currentKey == null ? fallback : list.findIndex((r) => r.key === currentKey);
  const idx = rawIdx >= 0 ? rawIdx : (fallback >= 0 ? fallback : 0);
  const depth = typeof bandOrWidth === 'number'
    ? (band === 'narrow' ? 2 : carouselSideDepth(bandOrWidth))
    : (band === 'xl' ? 3 : band === 'wide' ? 2 : band === 'medium' ? 1 : 2);
  const slots: number[] = band === 'narrow'
    ? (idx + 1 < list.length ? [1, 2] : [-1])
    : [...Array.from({ length: depth }, (_, i) => -(depth - i)), ...Array.from({ length: depth }, (_, i) => i + 1)];
  const out: { row: R, slot: number, depth: number, side: 'left' | 'right' | 'stack' }[] = [];
  for (const slot of slots) {
    const target = idx + slot;
    if (target < 0 || target >= list.length) continue;
    out.push({
      row: list[target],
      slot,
      depth: Math.abs(slot),
      side: band === 'narrow' ? 'stack' : (slot < 0 ? 'left' : 'right'),
    });
  }
  return out;
}

export function carouselPeekPose(slot: number, widthOrWide: number | boolean = 1440): { x: number, y: number, scale: number, opacity: number, strip: number, band: 'xl' | 'wide' | 'medium' | 'narrow' } {
  const width = typeof widthOrWide === 'boolean' ? (widthOrWide ? 1440 : 390) : (Number(widthOrWide) || 1440);
  const band = carouselBand(width);
  const d = Math.max(1, Math.min(CAROUSEL_PEEK_LIMIT, Math.abs(slot) || 1));
  if (band === 'narrow') {
    const dn = Math.min(2, d);
    return {
      x: 0,
      y: [0, 10, 18][dn],
      scale: [1, 0.972, 0.944][dn],
      opacity: [1, 0.65, 0.38][dn],
      strip: 0,
      band,
    };
  }
  const sign = slot < 0 ? -1 : 1;
  const stageMax = band === 'xl'
    ? Math.max(920, width - 40)
    : width >= 1440
      ? Math.min(1408, width - 32)
      : Math.min(1380, width - 48);
  if (band === 'medium') {
    const cardW = Math.min(740, width - 220);
    const sideRoom = Math.max(48, (stageMax - cardW) / 2);
    const scale = 0.87;
    const overhang = Math.max(48, sideRoom - 8);
    const x = Math.round((cardW / 2) * (1 - scale) + overhang);
    const strip = Math.max(76, Math.round(overhang / scale) - 12);
    return { x: sign * x, y: 0, scale, opacity: 0.58, strip, band };
  }
  const cardW = band === 'xl' ? Math.min(920, stageMax) : (width >= 1440 ? 900 : Math.min(800, stageMax));
  const sideRoom = Math.max(0, (stageMax - cardW) / 2);
  if (band === 'xl') {
    const sideDepth = carouselSideDepth(width);
    const ds = Math.min(sideDepth, d);
    const scale = [1, 0.87, 0.75, 0.65, 0.56, 0.48][ds];
    const ops = sideDepth >= 5 ? [1, 0.62, 0.45, 0.32, 0.23, 0.16]
      : sideDepth === 4 ? [1, 0.60, 0.42, 0.28, 0.19] : [1, 0.58, 0.32, 0.18];
    const opacity = ops[ds];
    let overhangs;
    if (sideDepth <= 3 && sideRoom < 420) {
      const o3 = Math.max(180, sideRoom - 4);
      overhangs = [0, Math.min(188, Math.round(o3 * 0.5)), Math.min(296, Math.round(o3 * 0.78)), o3];
    } else {
      const maxO = Math.max(180, Math.min(sideRoom - 16, sideDepth * 245));
      overhangs = [0, ...Array.from({ length: sideDepth }, (_, i) => Math.round(maxO * ((i + 1) / sideDepth) ** 0.92))];
    }
    const overhang = overhangs[ds];
    const exposed = ds === 1 ? overhang : Math.max(48, overhang - overhangs[ds - 1]);
    const x = Math.round((cardW / 2) * (1 - scale) + overhang);
    const strip = Math.max(64, Math.round(exposed / scale) - (ds === 1 ? 12 : ds === 2 ? 8 : 6));
    return { x: sign * x, y: 0, scale, opacity, strip, band };
  }
  const dw = Math.min(2, d);
  const overhang2 = Math.max(80, sideRoom - 4);
  const overhang1 = Math.min(188, Math.round(overhang2 * 0.655));
  const scale = dw === 1 ? 0.87 : 0.75;
  const overhang = dw === 1 ? overhang1 : overhang2;
  const x = Math.round((cardW / 2) * (1 - scale) + overhang);
  const exposed = dw === 1 ? overhang1 : Math.max(56, overhang2 - overhang1);
  const strip = Math.max(72, Math.round(exposed / scale) - (dw === 1 ? 12 : 8));
  const opacity = dw === 1 ? 0.58 : 0.32;
  return { x: sign * x, y: 0, scale, opacity, strip, band };
}

/** Computes desktop carousel card height to fill remaining viewport down to ~16px from bottom. */
export function carouselCardHeight(viewportHeight: number, stageTop: number): number {
  const vh = Number(viewportHeight) || 900;
  const top = Math.max(0, Number(stageTop) || 0);
  return Math.round(Math.max(520, Math.min(1200, vh - top - 16)));
}

export function carouselStageRoom({ viewportHeight, viewportWidth, stageTop, stageHidden, barTop = 0 }: { viewportHeight: number, viewportWidth: number, stageTop: number, stageHidden: boolean, barTop?: number }): number | null | undefined {
  if (stageHidden) return null;
  if (!(Number(stageTop) > 0)) return undefined;
  if (Number(viewportWidth) > 760) return carouselCardHeight(viewportHeight, stageTop);
  const floor = Number(barTop) > 0 ? Number(barTop) : Number(viewportHeight);
  return Math.round(Math.max(340, Math.min(760, floor - stageTop - 8)));
}

/** Computes auto-grow height and scroll state for the Piste 2 reply textarea. */
export function textareaAutoHeight({ hasOptions, hasText, scrollHeight }: { hasOptions: boolean, hasText: boolean, scrollHeight: number }): { min: number, max: number, height: number, overflow: boolean } {
  const min = hasOptions ? 44 : 88;
  const max = hasOptions ? 160 : 240;
  const measured = Number(scrollHeight) || 0;
  const raw = hasText ? Math.max(min, measured) : min;
  const height = Math.min(max, Math.max(min, raw));
  return { min, max, height, overflow: hasText && measured > max };
}

/** Respects requestedMode ('decisions' by default, 'history' only when user opens History). */
export function carouselViewMode(requestedMode: 'decisions' | 'history', _pendingCount: number = 0): 'decisions' | 'history' {
  return requestedMode === 'history' ? 'history' : 'decisions';
}

export function carouselHistoryRows<R extends { kind: string }>(rows: R[]): R[] {
  return (rows || []).filter((r) => r.kind === 'past' || r.kind === 'reminded');
}

export type OverviewGroup = 'unanswered' | 'aside' | 'answered';

export const OVERVIEW_GROUPS = (['unanswered', 'aside', 'answered'] as const);

export function overviewRowGroup(row: { kind: string }): OverviewGroup | null {
  if (isCarouselPendingKind(row.kind)) return 'unanswered';
  if (row.kind === 'reminded') return 'aside';
  if (row.kind === 'past') return 'answered';
  return null;
}

/** Groups rows into the three closed overview sections: unanswered, aside, answered. */
export function carouselOverviewGroups<R extends { key: string, kind: string }>(rows: R[]): { unanswered: R[], aside: R[], answered: R[],
  counts: { unanswered: number, aside: number, answered: number } } {
  const list = rows || [];
  const unanswered = carouselPendingRows(list.filter((r) => isCarouselPendingKind(r.kind)));
  const aside = list.filter((r) => r.kind === 'reminded');
  const answered = list.filter((r) => r.kind === 'past');
  return {
    unanswered,
    aside,
    answered,
    counts: {
      unanswered: unanswered.length,
      aside: aside.length,
      answered: answered.length,
    },
  };
}
