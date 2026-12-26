// @ts-check

/**
 * @template {{at?: string|null}} W
 * @param {{state?: string, next_wakeup?: W|null}|null|undefined} t
 * @returns {W|null}
 */
export function armedWakeup(t) {
  const pr = t && t.next_wakeup;
  return pr && pr.at ? pr : null;
}

export const CITY_CLOSE_PX = 14;

// Hysteresis band prevents close/far label flicker at the threshold.
const CITY_FAR_PX = CITY_CLOSE_PX - 1.5;
const HEAD_FADE_MS = 200;

const ZOOM_NOTCH = 0.85;

/**
 * Initial framing never counts as zoomed-in regardless of session count.
 * @param {number|undefined} framed @param {number} distance
 */
export function zoomedIn(framed, distance) {
  return !framed || distance <= framed * ZOOM_NOTCH;
}

export const HEAD_PX = { min: 5, max: 24 };

/**
 * @param {number} radius
 * @param {number} [max]
 */
export function headScale(radius, max = HEAD_PX.max) {
  if (radius < HEAD_PX.min) return HEAD_PX.min / radius;
  return radius > max ? max / radius : 1;
}

/**
 * @param {boolean} was @param {number} radius
 */
export function headNear(was, radius) {
  return radius >= (was ? CITY_FAR_PX : CITY_CLOSE_PX);
}

/**
 * @param {number} level @param {number} target @param {number} dt
 */
export function headLevel(level, target, dt) {
  const step = dt / HEAD_FADE_MS;
  return target > level ? Math.min(target, level + step) : Math.max(target, level - step);
}

export function cityNamed({ picked = false, thread = false, working = false, leads = false,
  talking = false, busy = false, radius = 0 } = {}) {
  if (picked) return true;
  const close = radius >= CITY_CLOSE_PX;
  return thread ? close || talking : close || (working && busy) || leads;
}

/**
 * Lowest screen plates stay put; higher ones lift above them.
 * Compact plates (`skip[i]`) stay on their ground edge without lifting or stacking into a wall.
 * @param {{g: number, d: number, h2: number, b: number}[]} plates
 * @param {number} [gap]
 * @param {boolean[]|null} [skip]
 * @returns {number[]}
 */
export function platesLift(plates, gap = 8, skip = null) {
  const lifts = plates.map(() => 0);
  /** @type {{g: number, d: number, h2: number, b: number}[]} */ const placed = [];
  for (const i of plates.map((_, k) => k).sort((a, b) => plates[b].b - plates[a].b)) {
    if (skip && skip[i]) continue;
    const r = plates[i];
    let lift = 0, over;
    while ((over = placed.find((o) => !(r.d <= o.g || r.g >= o.d || r.b - lift <= o.h2 - gap + 0.01 || r.h2 - lift >= o.b + gap - 0.01)))) {
      lift = r.b - over.h2 + gap;
    }
    lifts[i] = lift;
    placed.push({ g: r.g, d: r.d, h2: r.h2 - lift, b: r.b - lift });
  }
  return lifts;
}

export const TEAM_SPOTS = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.1, 0.9];

export const TIE_PX = 12;

/**
 * @param {number} slot @param {number} height @param {number} [radius]
 */
export function tieOf(slot, height, radius = 0) {
  const side = ['down', 'left', 'right', 'up', 'left', 'right', 'down'][slot];
  const length = TIE_PX + Math.round(radius * 0.6);
  return { side, length: slot === 6 ? length + height + 2 : length };
}

export const NAME_AIR = { x: 12, y: 9 };

/** Box. @typedef {{g: number, d: number, h2: number, b: number}} ScreenBox */

/**
 * @param {ScreenBox} a @param {ScreenBox} b @param {{x: number, y: number}} [air]
 */
export function boxesMeet(a, b, air = { x: 0, y: 0 }) {
  return !(a.d + air.x < b.g || a.g - air.x > b.d || a.b + air.y < b.h2 || a.h2 - air.y > b.b);
}

/**
 * Shown labels keep half padding to avoid frame-to-frame flicker.
 * @param {{first: boolean, shown: boolean}} name
 */
export function airOf({ first, shown }) {
  if (first) return { x: 0, y: 0 };
  return shown ? { x: NAME_AIR.x / 2, y: NAME_AIR.y / 2 } : NAME_AIR;
}

/**
 * @param {ScreenBox} box @param {{side: string, length: number}} tie
 * @returns {ScreenBox}
 */
export function stemBox(box, { side, length }) {
  const x = (box.g + box.d) / 2, y = (box.h2 + box.b) / 2;
  if (side === 'down') return { g: x, d: x, h2: box.b, b: box.b + length };
  if (side === 'up') return { g: x, d: x, h2: box.h2 - length, b: box.h2 };
  return side === 'left' ? { g: box.g - length, d: box.g, h2: y, b: y } : { g: box.d, d: box.d + length, h2: y, b: y };
}

/**
 * Working towers reserve their full shaft so nearby labels never read as theirs.
 * @param {{x: number, y: number}} head @param {{x: number, y: number}} foot
 * @param {number} half @param {boolean} works
 * @returns {ScreenBox}
 */
export function towerBox(head, foot, half, works) {
  const bottom = works ? foot.y : Math.min(foot.y, head.y + half);
  return { g: Math.min(head.x, foot.x) - half, d: Math.max(head.x, foot.x) + half, h2: head.y - half, b: bottom };
}

/**
 * @param {{g: number, d: number, h2: number, b: number}} box
 * @param {number} left @param {number} right @param {number} top @param {number} bottom
 */
export function shiftInside(box, left, right, top, bottom) {
  return { dx: Math.max(left - box.g, 0) - Math.max(box.d - right, 0),
    dy: Math.max(top - box.h2, 0) - Math.max(box.b - bottom, 0) };
}

/**
 * @template {{g: number, d: number, h2: number, b: number}} T
 * @param {T} box @param {(q: T) => boolean} free
 * @returns {T}
 */
export function stepAside(box, free) {
  const step = box.b - box.h2 + 2;
  for (const k of [0, 1, -1, 2, -2, 3, -3]) {
    const moved = { ...box, h2: box.h2 + k * step, b: box.b + k * step };
    if (free(moved)) return moved;
  }
  const side = box.d - box.g + 4;
  for (const k of [1, -1, 2, -2]) {
    const moved = { ...box, g: box.g + k * side, d: box.d + k * side };
    if (free(moved)) return moved;
  }
  return box;
}

/**
 * Prefer previous slot within each rule tier so labels stay put across frames.
 * @param {number} count @param {number|null|undefined} last
 * @param {((i: number) => boolean)[]} rules
 */
export function citySlot(count, last, rules) {
  for (const allowed of rules) {
    if (last != null && last >= 0 && last < count && allowed(last)) return last;
    for (let i = 0; i < count; i++) if (allowed(i)) return i;
  }
  return -1;
}

// Armed wake-ups rank above idle threads so their clock stays visible.
export function labelRankG5({ guard = false, leads = false, working = false, active = false,
  armed = false, thread = false } = {}) {
  return guard ? 0 : leads ? 0.5 : working ? 1 : active ? 2 : armed ? 3 : thread ? 4 : 5;
}

/**
 * @param {{id: string, human?: unknown, live?: unknown, weight?: number}[]} nodeList
 */
export function permanentTags(nodeList, max = 25) {
  const out = new Set();
  const remainder = [];
  for (const n of nodeList) {
    if (n.human || n.live) out.add(n.id);
    else remainder.push(n);
  }
  remainder.sort((a, b) => (b.weight || 0) - (a.weight || 0)).slice(0, Math.max(0, max)).forEach((n) => out.add(n.id));
  return out;
}

/**
 * @param {number} nodeCount @param {boolean} long
 */
export function visibleRepoName(nodeCount, long) {
  return !long || nodeCount >= 3;
}
