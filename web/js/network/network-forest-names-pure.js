// @ts-check

import { boxesOverlap, nameMayReturn } from './network-view-names-pure.js';

export const NEAR_DISTANCE = 1700;
export const FAR_DISTANCE = 4600;
export const NARROW_WIDTH = 1000;
export const PROJECT_DISTANCE = 2600;
export const NAME_MARGIN_X = 3;
export const NAME_MARGIN_Y = 2;
export const PLACE_EVERY_MS = 110;
export const LEFT_RESERVE = 90;
export const RIGHT_RESERVE = 8;
export const TOP_RESERVE = 8;
export const BOTTOM_RESERVE = 104;
export const SKY_CORNER = { width: 370, height: 62 };
const THREAD_TEXT_MAX = 34;

/**
 * @typedef {{ x: number, y: number, w: number, h: number }} Box
 * @typedef {{ id: string, kind: 'thread' | 'session' | 'project' | 'human', ax: number, ay: number, w: number, h: number, dy: number,
 *   more: boolean, chosen: boolean, score: number, shown: boolean, leftAt: number | null }} NameInput
 * @typedef {{ id: string, box: Box }} PlacedName
 */

/**
 * @param {number} distance the camera distance
 * @returns {{ threads: number, sessions: number }} how many discussions and sessions may be named at once
 */
export function capsOf(distance, width = Infinity) {
  const caps = {
    threads: distance < NEAR_DISTANCE ? 9 : distance > FAR_DISTANCE ? 6 : 7,
    sessions: distance > FAR_DISTANCE ? 9 : 13,
  };
  if (!(width < NARROW_WIDTH)) return caps;
  return { threads: Math.max(3, Math.floor(caps.threads / 2)), sessions: Math.max(4, Math.floor(caps.sessions / 2)) };
}

/**
 * @param {string} subject the subject of a discussion
 * @returns {string} the text of its name
 */
export function threadText(subject) {
  const cut = subject.length > THREAD_TEXT_MAX ? `${subject.slice(0, THREAD_TEXT_MAX - 1)}…` : subject;
  return `◇ ${cut}`;
}

/**
 * @param {{ distance: number, dist: number, working: boolean, chosen: boolean }} input
 * @returns {number} the rank of a session among the names: the nearest and the working first, the chosen before all
 */
export function sessionScore(input) {
  const near = input.distance < 3000 ? 2.5 * Math.min(1, Math.max(0, 1.6 - input.dist / input.distance)) : 0;
  return (input.chosen ? 50 : 0) + (input.working ? 1.2 : 0) + near;
}

/**
 * @param {{ distance: number, dist: number, members: number, atMs: number, nowMs: number, chosen: boolean, on: boolean }} input
 * @returns {number} the rank of a discussion among the names: the nearest first, far ones pushed back by their people
 */
export function threadScore(input) {
  const units = ((input.nowMs - input.atMs) / 60000) * 5.5;
  const far = input.distance > FAR_DISTANCE ? 420 * input.members - 6 * units : 0;
  return input.dist - far - (input.chosen ? 1e6 : 0) - (input.on ? 400 : 0);
}

/**
 * @param {number} w the width of a name
 * @param {number} h the height of a name
 * @param {boolean} more whether the name may also go beside or above its anchor
 * @param {boolean} thread whether it is the name of a discussion (more places around its node)
 * @returns {{ x: number, y: number }[]} the places a name is tried in, relative to its anchor and its height, in order
 */
export function placesOf(w, h, more, thread) {
  /** @type {{ x: number, y: number }[]} */
  const out = [{ x: 0, y: 0 }];
  if (thread) out.push({ x: 0, y: -20 }, { x: w / 2 + 14, y: h / 2 }, { x: -w / 2 - 14, y: h / 2 }, { x: 0, y: -32 },
    { x: w / 2 - 14, y: -20 }, { x: 14 - w / 2, y: -20 }, { x: w / 2 - 14, y: -34 }, { x: 14 - w / 2, y: -34 });
  if (more) out.push({ x: 0, y: h + 7 }, { x: w / 2 + 16, y: h / 2 - 12 }, { x: -w / 2 - 16, y: h / 2 - 12 });
  return out;
}

/**
 * @param {Box} box
 * @param {{ width: number, height: number }} view the size of the view, in pixels
 * @param {Box | null} corner the sky button's box, which the names keep off
 * @returns {boolean} whether a name box leaves the view or its reserves
 */
export function outside(box, view, corner) {
  if (box.x < LEFT_RESERVE || box.x + box.w > view.width - RIGHT_RESERVE) return true;
  if (box.y < TOP_RESERVE || box.y + box.h > view.height - BOTTOM_RESERVE) return true;
  return boxesOverlap(box, corner || { x: 0, y: 0, w: 0, h: 0 });
}

/**
 * @param {Box} box
 * @returns {Box} the box with the margin kept between two names
 */
export function withMargin(box) {
  return { x: box.x - NAME_MARGIN_X, y: box.y - NAME_MARGIN_Y, w: box.w + 2 * NAME_MARGIN_X, h: box.h + 2 * NAME_MARGIN_Y };
}

/**
 * @param {NameInput[]} inputs the names by rank, the first placed first
 * @param {{ width: number, height: number, distance: number, leftAt: Map<string, number>, nowMs: number, anyChosen: boolean,
 *   reserved: Box[] }} view
 * @returns {PlacedName[]} the names that have a place, with their boxes
 */
export function placeNames(inputs, view) {
  /** @type {Box[]} */
  const used = [...view.reserved];
  const corner = { x: view.width - SKY_CORNER.width, y: 0, w: SKY_CORNER.width, h: SKY_CORNER.height };
  /** @type {PlacedName[]} */
  const out = [];
  const caps = capsOf(view.distance, view.width);
  const counts = { thread: 0, session: 0 };
  for (const item of inputs) {
    if (item.kind !== 'project' && item.kind !== 'human') {
      const cap = item.kind === 'thread' ? caps.threads : caps.sessions;
      if (counts[item.kind] >= cap && !item.chosen) continue;
    }
    const waits = !view.anyChosen && !item.shown && !item.chosen && item.kind !== 'human';
    if (waits && !nameMayReturn(item.leftAt, view.nowMs)) continue;
    const placed = tryPlace(item, used, view, corner);
    if (!placed) continue;
    if (item.kind !== 'project' && item.kind !== 'human') counts[item.kind] += 1;
    used.push(withMargin(placed));
    out.push({ id: item.id, box: placed });
  }
  return out;
}

/**
 * @param {NameInput} item
 * @param {Box[]} used the boxes already taken
 * @param {{ width: number, height: number }} view
 * @param {Box} corner
 * @returns {Box | null} the first free place of the name, or null
 */
function tryPlace(item, used, view, corner) {
  for (const p of placesOf(item.w, item.h, item.more, item.kind === 'thread')) {
    const box = { x: item.ax + p.x - item.w / 2, y: item.ay + item.dy + p.y - item.h, w: item.w, h: item.h };
    if (outside(box, view, corner)) continue;
    if (used.some((b) => boxesOverlap(withMargin(box), b))) continue;
    return box;
  }
  return null;
}
