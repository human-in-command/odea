// @ts-check
/*
 * Odea v2 — network-labels-pure.js: the labels of the scene: the armed wake-up of a thread, the placement priority of a G5 label, the permanent tags of a long period and when a repository name shows. It reads nothing: layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * The armed wake-up of a thread (`next_wakeup` with its time set): what the scene shows —
 * the clock and time in its label, its line in the hover tooltip, and the boosted
 * placement of that label when labels are de-overlapped. Null when the thread has none, or
 * its time is unset.
 *
 * @template {{at?: string|null}} W
 * @param {{state?: string, next_wakeup?: W|null}|null|undefined} t a thread
 * @returns {W|null}
 */
export function armedWakeup(t) {
  const pr = t && t.next_wakeup;
  return pr && pr.at ? pr : null;
}

/** The radius of a node on screen, in px, from which the city counts as seen from close. */
export const CITY_CLOSE_PX = 14;

/** The head radius under which a column that was near stops being so: no flicker at the edge. */
const CITY_FAR_PX = CITY_CLOSE_PX - 1.5;
const HEAD_FADE_MS = 200;

/** Coming closer than this share of the framed distance is one notch in: what is near then shows. */
const ZOOM_NOTCH = 0.85;

/**
 * Whether the view was brought closer than its framing: the framing alone never counts as
 * close, however few the sessions it holds.
 *
 * @param {number|undefined} framed distance the framing chose @param {number} distance now
 */
export function zoomedIn(framed, distance) {
  return !framed || distance <= framed * ZOOM_NOTCH;
}

/** The head radius of a session on screen, in px: never under the first, never over the second. */
export const HEAD_PX = { min: 5, max: 24 };

/**
 * What to multiply a head by so that it stays within `HEAD_PX` on screen: its badges and
 * glow follow it, and hide neither columns nor names from close.
 *
 * @param {number} radius of the head on screen at its own size, in px
 * @param {number} [max]
 */
export function headScale(radius, max = HEAD_PX.max) {
  if (radius < HEAD_PX.min) return HEAD_PX.min / radius;
  return radius > max ? max / radius : 1;
}

/**
 * Whether a column is seen from close, given whether it was.
 * @param {boolean} was @param {number} radius of its head on screen
 */
export function headNear(was, radius) {
  return radius >= (was ? CITY_FAR_PX : CITY_CLOSE_PX);
}

/**
 * How present the ornaments of a head are, from 0 to 1, `dt` ms later.
 * @param {number} level @param {number} target @param {number} dt
 */
export function headLevel(level, target, dt) {
  const step = dt / HEAD_FADE_MS;
  return target > level ? Math.min(target, level + step) : Math.max(target, level - step);
}

/**
 * Whether a session or a thread is named in the city. From afar: the sessions that
 * lead, and those that worked most of the hour, so that projects and teams read. From close: every session and
 * thread. From afar, a few threads: those that spoke in the last minutes (`talking`).
 * What the pointer picks, and its neighbors, are always named.
 */
export function cityNamed({ picked = false, thread = false, working = false, leads = false,
  talking = false, busy = false, radius = 0 } = {}) {
  if (picked) return true;
  const close = radius >= CITY_CLOSE_PX;
  return thread ? close || talking : close || (working && busy) || leads;
}

/**
 * How far up each plate goes so that none lies on another or right against it: the lowest on
 * screen, nearest the viewer, keeps its place.
 *
 * @param {{g: number, d: number, h2: number, b: number}[]} plates screen rectangles
 * @returns {number[]} px, in the order given
 */
export function platesLift(plates, gap = 8) {
  const lifts = plates.map(() => 0);
  /** @type {{g: number, d: number, h2: number, b: number}[]} */ const placed = [];
  for (const i of plates.map((_, k) => k).sort((a, b) => plates[b].b - plates[a].b)) {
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

/**
 * Where the name of a team may stand along the outer arc of its quarter, as shares of it: the
 * middle first, then further and further on both sides.
 */
export const TEAM_SPOTS = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.1, 0.9];

/** The stem that ties a name to its column, in px: the gap a session name keeps from its head. */
export const TIE_PX = 12;

/**
 * The stem of a name placed in `slot` of the places around its column (above, right, left,
 * below, upper right, upper left, a row higher): the side of the name it leaves from, and its
 * length in px, to inside the head of `radius`; `height` is that of the name.
 *
 * @param {number} slot @param {number} height @param {number} [radius]
 */
export function tieOf(slot, height, radius = 0) {
  const side = ['down', 'left', 'right', 'up', 'left', 'right', 'down'][slot];
  const length = TIE_PX + Math.round(radius * 0.6);
  return { side, length: slot === 6 ? length + height + 2 : length };
}

/** The room an ordinary name keeps from the others, in px: names in a heap read as none. */
export const NAME_AIR = { x: 12, y: 9 };

/** A screen rectangle. @typedef {{g: number, d: number, h2: number, b: number}} ScreenBox */

/**
 * Whether two boxes touch, or come closer than `air`.
 *
 * @param {ScreenBox} a @param {ScreenBox} b @param {{x: number, y: number}} [air]
 */
export function boxesMeet(a, b, air = { x: 0, y: 0 }) {
  return !(a.d + air.x < b.g || a.g - air.x > b.d || a.b + air.y < b.h2 || a.h2 - air.y > b.b);
}

/**
 * The room a name asks for: none for one that must be read (a lead, a session at work), and
 * half of it for one already on screen, so that it does not blink as the view moves.
 *
 * @param {{first: boolean, shown: boolean}} name
 */
export function airOf({ first, shown }) {
  if (first) return { x: 0, y: 0 };
  return shown ? { x: NAME_AIR.x / 2, y: NAME_AIR.y / 2 } : NAME_AIR;
}

/**
 * Where the stem of a name lies on screen (`tieOf`), for the name in `box`.
 *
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
 * What a tower keeps free of the names of others, on screen: all of it when it is at work,
 * its top when it rests; a name there would read as its own.
 *
 * @param {{x: number, y: number}} head @param {{x: number, y: number}} foot
 * @param {number} half its half width, in px @param {boolean} works
 * @returns {ScreenBox}
 */
export function towerBox(head, foot, half, works) {
  const bottom = works ? foot.y : Math.min(foot.y, head.y + half);
  return { g: Math.min(head.x, foot.x) - half, d: Math.max(head.x, foot.x) + half, h2: head.y - half, b: bottom };
}

/**
 * How far a box must move to stand within `left`..`right` and `top`..`bottom`.
 *
 * @param {{g: number, d: number, h2: number, b: number}} box
 * @param {number} left @param {number} right @param {number} top @param {number} bottom
 */
export function shiftInside(box, left, right, top, bottom) {
  return { dx: Math.max(left - box.g, 0) - Math.max(box.d - right, 0),
    dy: Math.max(top - box.h2, 0) - Math.max(box.b - bottom, 0) };
}

/**
 * The box itself when it is free, else the first free place under or over it, a height at a
 * time, then beside it; unchanged when none is.
 *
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
 * The place a name takes among `count` around its node, or -1. The `rules` are tried from the
 * strictest; under each, the place the name had (`last`) comes first, so that names stay put
 * from one frame to the next.
 *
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

/**
 * The placement priority of a G5 label, lowest first: the guarded (a human, the hovered
 * node), in the city those who lead, working sessions, active threads, then armed wake-ups, other threads, and sessions
 * at rest. An armed wake-up must not lose its label to an idle thread: its clock and time
 * read before them.
 */
export function labelRankG5({ guard = false, leads = false, working = false, active = false,
  armed = false, thread = false } = {}) {
  return guard ? 0 : leads ? 0.5 : working ? 1 : active ? 2 : armed ? 3 : thread ? 4 : 5;
}

/**
 * Labels always shown on a long period: humans, what lives (`vivant`), and the `max` largest
 * (`poids`); others on hover. `noeuds`: `[{id, humain, vivant, poids}]`. Returns a Set of
 * ids.
 *
 * @param {{id: string, humain?: unknown, vivant?: unknown, poids?: number}[]} nodeList
 */
export function permanentTags(nodeList, max = 25) {
  const out = new Set();
  const remainder = [];
  for (const n of nodeList) {
    if (n.humain || n.vivant) out.add(n.id);
    else remainder.push(n);
  }
  remainder.sort((a, b) => (b.poids || 0) - (a.poids || 0)).slice(0, Math.max(0, max)).forEach((n) => out.add(n.id));
  return out;
}

/**
 * The name of a repository above its envelope: on a long period, only from 3 nodes.
 * @param {number} nodeCount @param {boolean} long
 */
export function visibleRepoName(nodeCount, long) {
  return !long || nodeCount >= 3;
}
