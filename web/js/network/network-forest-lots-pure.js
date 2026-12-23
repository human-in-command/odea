// @ts-check
/*
 * Odea v2 — network-forest-lots-pure.js: what the forest of time is made of, from where each
 * column of the city stands: the segments of the stems, the branches, the heads of the ended,
 * the lights and the glows at the foot; the points its framing holds and the hours of its scale.
 *
 * Pure logic: neither DOM nor network.
 */

import { FOREST_SCALE_ROOM, forestBranch, forestRise, forestStem } from './network-forest-pure.js';
import { CITY_WIDTHS } from './network-city-places-pure.js';

/** The width of a stem, in city column widths: at rest, and what a full half hour adds. */
const REST = 0.22, WORK = 0.9;
/** The width at rest of the trunk of who launched a team, and of who launched leads. */
const TRUNKS = [REST, 0.5, 0.62];
/** How far the glow at the foot of a tree reaches, by the same ranks. */
const FEET = [45, 120, 170];
/** The height of the flat head of an ended stem. */
const HEAD = 6;

/**
 * @typedef {{r: number, g: number, b: number, clone: () => Color,
 *   lerp: (to: Color, share: number) => Color}} Color
 * @typedef {{id: string, sess: any, x: number, z: number, rank: number, top: number,
 *   color: Color, fade: number, works: boolean}} Column
 * @typedef {{x: number, z: number, R: number}} Island
 */

/** When a session ended, or Infinity while it has not. */
export const endOf = (/** @type {any} */ sess) =>
  (sess.state === 'ended' && sess.ended_at ? Date.parse(sess.ended_at) : Infinity);

/**
 * The copies of the stems and the places of the lights, heads and glows.
 *
 * @param {Column[]} columns @param {number} nowMs @param {number} atMs the instant at the top
 * @param {Color} ink what a head stands out toward: white on a dark ground, black on a light one
 */
export function forestLots(columns, nowMs, atMs, ink) {
  /** @type {any[]} */ const copies = [];
  /** @type {any[]} */ const lights = [];
  /** @type {any[]} */ const heads = [];
  /** @type {any[]} */ const feet = [];
  const stems = new Map();
  for (const column of columns) {
    const { sess, x, z, rank, top, color, fade, works } = column;
    const ended = endOf(sess), wide = CITY_WIDTHS[rank];
    const stem = forestStem(sess.work_half_hours, Date.parse(sess.started_at), nowMs, atMs, ended);
    stems.set(sess.code, { ...column, stem });
    const rest = TRUNKS[rank];
    const width = (/** @type {number} */ share) => wide * (rest + (REST + WORK - rest) * Math.sqrt(share));
    for (const s of stem) {
      copies.push({ x, y: s.to * top, z, w: width(s.below), wTop: width(s.above),
        h: (s.to - s.from) * top, color, opacity: (s.lit ? 0.85 : 0.5) * fade, shaded: true });
    }
    const last = stem[stem.length - 1];
    if (!last) continue;
    if (ended < atMs) heads.push({ x, y: last.to * top + HEAD, z, w: wide * 1.1, h: HEAD,
      color: color.clone().lerp(ink, 0.55), opacity: 0.9 * fade });
    else if (works && fade > 0.5) lights.push({ x, y: last.to * top, z, color });
  }
  for (const { sess, x, z, rank, top, color, fade, stem } of stems.values()) {
    const from = stems.get(sess.live_launcher_code);
    const climb = from && forestBranch(stem, from.stem, forestRise(sess.work_half_hours?.length || 0, nowMs));
    if (climb) {
      copies.push({ x, y: climb.to * top, z, w: CITY_WIDTHS[rank] * REST, h: (climb.to - climb.from) * top,
        bx: from.x - x, bz: from.z - z, color, opacity: 0.6 * Math.min(fade, from.fade) });
    } else if (stem.length && (stem[0].from < 0.002 || rank)) {
      // planted: a glow at its foot, fainter when the stem starts above the ground
      feet.push({ x, z, size: FEET[rank], color,
        strength: (rank ? 0.5 : 0.3) * fade * (stem[0].from < 0.002 ? 1 : 0.45) });
    }
  }
  return { copies, lights, heads, feet };
}

/**
 * How far the projects reach left of the middle, `right` being the way to the right on the
 * ground.
 *
 * @param {Island[]} islands @param {{x: number, z: number}} right
 */
export function leftReach(islands, right) {
  let far = 0;
  for (const i of islands) far = Math.max(far, i.R - (i.x * right.x + i.z * right.z));
  return far;
}

/**
 * The points the framing of the forest holds: the ground of each project and its ring, and the
 * room of the hour scale. The guests and the teams around are left out.
 *
 * @param {Island[]} islands @param {{x: number, z: number}} right @param {number} height
 */
export function forestPoints(islands, right, height) {
  /** @type {{x: number, y: number, z: number}[]} */ const out = [];
  const far = leftReach(islands, right) + FOREST_SCALE_ROOM;
  for (const y of [0, height]) {
    for (const i of islands) {
      for (let k = 0; k < 24; k++) {
        const a = k / 24 * Math.PI * 2;
        out.push({ x: i.x + Math.cos(a) * i.R, y, z: i.z + Math.sin(a) * i.R });
      }
    }
    out.push({ x: -right.x * far, y, z: -right.z * far });
  }
  return out;
}

/**
 * The marks of the hour scale: one per round hour of the time shown, at its height, leaving
 * room under the instant written at the top.
 *
 * @param {number} full the height of the forest @param {number} atMs @param {number} span
 */
export function hourMarks(full, atMs, span) {
  /** @type {{at: number, y: number}[]} */ const out = [];
  const hour = new Date(atMs - span);
  hour.setMinutes(0, 0, 0);
  for (let t = hour.getTime() + 36e5; t < atMs - 12e5; t += 36e5) {
    const y = full * (1 - (atMs - t) / span);
    if (y >= 0) out.push({ at: t, y });
  }
  return out;
}
