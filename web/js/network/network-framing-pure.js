// @ts-check

export const FRAMING = { vise: 0.88, city: 0.97, passes: 10 };

/** @typedef {{ x: number, y: number, r?: number, w?: number, h?: number, etiquette?: boolean, prioritaire?: boolean, d?: number }} FramingElement */
/** @typedef {{ x: number, y: number, w: number, h: number }} FramingName */
/** @typedef {{ x0: number, y0: number, x1: number, y1: number }} ZoneRect */
/** @typedef {{ x0: number, x1: number, y0: number, y1: number, lues: number }} FramingBox */
/** @typedef {{ haut: number, bas: number }} ZoneMargins */

/**
 * @param {readonly FramingElement[] | null | undefined} elementList
 * @param {number} l
 * @param {number} h
 * @param {readonly FramingName[]} [names]
 * @returns {FramingBox | null}
 */
export function framingBox(elementList, l, h, names = []) {
  const els = (elementList || []).filter((e) => e && Number.isFinite(e.x) && Number.isFinite(e.y));
  const nms = (names || []).filter((e) => e && Number.isFinite(e.x) && Number.isFinite(e.y) && e.w > 0 && e.h > 0);
  if (!els.length && !nms.length) return null;
  let x0 = Infinity, x1 = -Infinity, y0 = Infinity, y1 = -Infinity;
  for (const e of els) {
    const r = Math.max(0, e.r || 0);
    x0 = Math.min(x0, e.x - r); x1 = Math.max(x1, e.x + r);
    y0 = Math.min(y0, e.y - r); y1 = Math.max(y1, e.y + r);
  }
  const margin = 4;
  const order = els.filter((e) => e.etiquette && (e.w || 0) > 0 && (e.h || 0) > 0)
    .sort((a, b) => ((b.prioritaire ? 1 : 0) - (a.prioritaire ? 1 : 0)) || ((a.d || 0) - (b.d || 0)));
  /** @type {Array<{ g: number, d: number, h: number, b: number }>} */
  const placed = [];
  let readOnes = 0;
  for (const e of order) {
    const w = e.w || 0, eh = e.h || 0;
    const yb = e.y - Math.max(0, e.r || 0) - 6;
    const cx = w + margin * 2 > l ? l / 2 : Math.min(Math.max(e.x, w / 2 + margin), l - w / 2 - margin);
    const cy = Math.min(Math.max(yb, eh + margin), h - margin);
    const bx = { g: cx - w / 2, d: cx + w / 2, h: cy - eh, b: cy };
    const keyStroke = placed.some((q) => !(bx.d < q.g || bx.g > q.d || bx.b < q.h || bx.h > q.b));
    if (keyStroke && !e.prioritaire) continue;
    placed.push(bx);
    readOnes += 1;
    x0 = Math.min(x0, e.x - w / 2); x1 = Math.max(x1, e.x + w / 2); y0 = Math.min(y0, yb - eh);
  }
  // Clamp envelope names to content bounds so scattered repos do not push the camera out.
  const content = Number.isFinite(y0);
  for (const e of nms) {
    const yb = content ? Math.min(Math.max(e.y, y0), y1) : e.y;
    const xc = content ? Math.min(Math.max(e.x, x0), x1) : e.x;
    x0 = Math.min(x0, xc - e.w / 2); x1 = Math.max(x1, xc + e.w / 2);
    y0 = Math.min(y0, yb - e.h); y1 = Math.max(y1, yb);
  }
  return { x0, x1, y0, y1, lues: readOnes };
}

/**
 * @param {readonly ZoneRect[] | null | undefined} rectList
 * @param {number} l
 * @param {number} h
 * @returns {ZoneMargins}
 */
export function zoneMargins(rectList, l, h) {
  let top = 0, bottom = 0;
  for (const q of rectList || []) {
    if (!q || !(q.x1 > q.x0 && q.y1 > q.y0)) continue;
    if (q.x1 <= 0 || q.x0 >= l || q.y1 <= 0 || q.y0 >= h) continue;
    if ((q.y0 + q.y1) / 2 < h / 2) top = Math.max(top, Math.min(h, q.y1));
    else bottom = Math.max(bottom, h - Math.max(0, q.y0));
  }
  return { haut: top, bas: bottom };
}

/**
 * @param {{ x0: number, x1: number, y0: number, y1: number } | null | undefined} box
 * @param {number} l
 * @param {number} h
 * @param {number} [targeted]
 * @param {Partial<ZoneMargins> | null} [margins]
 * @returns {{ echelle: number, dx: number, dy: number }}
 */
export function framingCorrection(box, l, h, targeted = FRAMING.vise, margins = null) {
  if (!box || !(l > 0 && h > 0)) return { echelle: 1, dx: 0, dy: 0 };
  let top = Math.max(0, (margins && margins.haut) || 0), bottom = Math.max(0, (margins && margins.bas) || 0);
  if (h - top - bottom < h / 3) { const k = (h * 2 / 3) / (top + bottom); top *= k; bottom *= k; }
  const hz = h - top - bottom;
  const lb = Math.max(1, box.x1 - box.x0), hb = Math.max(1, box.y1 - box.y0);
  return { echelle: Math.max(lb / (l * targeted), hb / (hz * targeted)),
    dx: (box.x0 + box.x1) / 2 - l / 2, dy: (box.y0 + box.y1) / 2 - (top + hz / 2) };
}

// Scale FogExp2 density inversely beyond ref distance so zoomed-out graphs stay legible.
export const FOG_DISTANCE_REF = 480;

/**
 * @param {number} base
 * @param {number} distance
 * @returns {number}
 */
export function fogDensity(base, distance) {
  if (!(base > 0)) return 0;
  return distance > FOG_DISTANCE_REF ? base * FOG_DISTANCE_REF / distance : base;
}

/**
 * @param {{ w: number, h: number } | null | undefined} prevSize
 * @param {number} w
 * @param {number} h
 * @param {{ w: number, h: number }} initSize
 * @returns {{ apply: boolean, reframe: boolean, size: { w: number, h: number } | null }}
 */
export function nextHostResize(prevSize, w, h, initSize) {
  if (!w || !h) return { apply: false, reframe: false, size: null };
  if (prevSize && w === prevSize.w && h === prevSize.h) return { apply: false, reframe: false, size: null };
  const firstOne = !prevSize;
  const size = { w, h };
  const reframe = !(firstOne && w === initSize.w && h === initSize.h);
  return { apply: true, reframe, size };
}

export const MOBILE_FRAME_PX = 600;

/**
 * @param {{x: number, z: number, peer: boolean, hasSession: boolean, mineSession: boolean, isThread: boolean, inHome: boolean}} item
 * @param {{myCircleR: number}|null|undefined} b2
 * @param {number} width
 * @param {boolean} city
 * @returns {boolean}
 */
export function mobileB2NodeIncluded(item, b2, width, city) {
  if (!b2 || !city || width >= MOBILE_FRAME_PX) return true;
  if (item.peer) return false;
  if (item.hasSession) return item.mineSession && item.inHome;
  if (item.isThread) return Math.hypot(item.x, item.z) <= b2.myCircleR + 2;
  return true;
}
