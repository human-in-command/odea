// @ts-check

import { levelOf } from './network-forest-camera-pure.js';
import { PICK_RADIUS } from './network-forest-look-pure.js';
import { answeringHeads, frameOfDiscussion, frameOfSession, linksOf } from './network-forest-choice-pure.js';
import { nameBoxes } from './network-forest-names.js';
import { pickTarget } from './network-forest-pick-pure.js';
import { archPoints, MINUTE_MS as MINUTE } from './network-forest-messages-pure.js';
import { lifeAt } from './network-forest-columns-pure.js';
import { hasKeptParticipant, isColumnKept } from './network-forest-filter-pure.js';

const HEAD_LIFT = 12;

/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @param {number} z
 * @returns {{ x: number, y: number }} the screen place of a point, in pixels
 */
export function screenOf(v, x, y, z) {
  const p = new v.THREE.Vector3(x, y, z).project(v.camera);
  return { x: (p.x + 1) / 2 * v.width, y: (1 - p.y) / 2 * v.height };
}
/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @returns {string | null} what a click picks: a name, then a line of a discussion, then the nearest column; a project name keeps the choice
 */
export function pickAt(v, x, y) {
  const r = v.root.getBoundingClientRect(), at = levelOf(v.state.at);
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE, atMs = minute + v.state.at * MINUTE;
  const keptColumns = v.keptColumns ?? null;
  /** @type {{ id: string, points: { x: number, y: number }[] }[]} */
  const lines = [];
  const links = v.currentChoice ? linksOf(v.currentChoice, v.msg ? v.msg.threads : [], atMs) : null;
  const linked = links ? links.threads : null;
  for (const t of v.msg ? v.msg.threads : []) {
    const web = t.webs.find((/** @type {any} */ w) => atMs >= w.y0Ms && atMs < w.y1Ms);
    if (!web || (linked && !linked.has(t.thread)) || !hasKeptParticipant(web.people, keptColumns)) continue;
    for (const root of web.people) {
      const place = (v.shownPlaces ?? v.places).get(root);
      if (place) lines.push({ id: `thread:${t.thread}`, points: archPoints(place, web.node, web.h).map(([px, py, pz]) => screenOf(v, px, py + at, pz)) });
    }
  }
  const keptCols = v.columns.filter((/** @type {{ chain: any[] }} */ column) => isColumnKept(column.chain[0].code, keptColumns));
  const columns = /** @type {{ id: string, x: number, y: number }[]} */ (answeringHeads(keptCols.map((/** @type {{ chain: any[], place: { x: number, z: number } }} */ column) =>
    ({ id: column.chain[0].code, ...screenOf(v, column.place.x, at, column.place.z) })), links));
  const heads = /** @type {{ id: string, x: number, y: number }[]} */ (answeringHeads(keptCols.filter((/** @type {any} */ column) => lifeAt(column.chain, atMs))
    .map((/** @type {{ chain: any[], place: { x: number, z: number } }} */ column) => {
      const p = screenOf(v, column.place.x, at + 2, column.place.z);
      return { id: column.chain[0].code, x: p.x, y: p.y - HEAD_LIFT };
    }), links));
  const names = nameBoxes(v.names, (/** @type {number} */ px, /** @type {number} */ py, /** @type {number} */ pz) => projectOf(v, px, py, pz));
  const hit = pickTarget({ names, heads, lines, columns }, x - r.left, y - r.top, PICK_RADIUS);
  if (!hit) return null;
  if (hit.kind === 'name' && hit.id === null) return v.state.pick ?? null;
  return hit.id;
}

/**
 * @param {any} v
 * @param {number} x
 * @param {number} y
 * @param {number} z
 * @returns {{ x: number, y: number, z: number }} the view pixel and the depth of a point of the scene
 */
export function projectOf(v, x, y, z) {
  const p = new v.THREE.Vector3(x, y, z).project(v.camera);
  return { x: (p.x + 1) / 2 * v.width, y: (1 - p.y) / 2 * v.height, z: p.z };
}

/**
 * @param {any} v
 * @param {string} key the chosen object: a session's lineage, or `thread:<id>`
 * @returns {{ x: number, y: number, z: number, d: number } | null} the view of the chosen discussion or session, as the page frames it
 */
export function frameOfChoice(v, key) {
  const minute = Math.floor(Date.now() / MINUTE) * MINUTE;
  const at = levelOf(v.state.at);
  const yOf = (/** @type {number} */ ms) => levelOf((ms - minute) / MINUTE);
  const placeOf = (/** @type {string} */ root) => (v.shownPlaces ?? v.places).get(root);
  if (key.startsWith('thread:')) {
    const t = v.msg ? v.msg.threads.find((/** @type {any} */ item) => item.thread === Number(key.slice(7))) : null;
    if (!t || t.curves.length === 0) return null;
    const atMs = minute + v.state.at * MINUTE;
    const people = [...new Set(t.curves.flatMap((/** @type {any} */ c) => c.people))];
    const nodes = t.curves.filter((/** @type {any} */ c) => c.node && c.atMs <= atMs);
    const places = [...people.map(placeOf), ...nodes.map((/** @type {any} */ c) => c.node)]
      .filter((/** @type {{ x: number, z: number } | undefined} */ p) => !!p);
    return frameOfDiscussion(places, at, yOf(t.curves[0].atMs));
  }
  const column = v.columns.find((/** @type {any} */ c) => c.chain[0].code === key);
  if (!column) return null;
  const kin = (v.births || []).filter((/** @type {any} */ b) => b.launcher === key || b.child === key);
  const places = [placeOf(key), ...kin.map((/** @type {any} */ b) => placeOf(b.launcher === key ? b.child : b.launcher))]
    .filter((/** @type {{ x: number, z: number } | undefined} */ p) => !!p);
  const endMs = column.chain[column.chain.length - 1].endMs;
  return frameOfSession(places, at, yOf(endMs), Math.min(Infinity, ...kin.map((/** @type {any} */ b) => yOf(b.startMs))));
}
