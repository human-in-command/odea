// @ts-check

import { FOREST_SCALE_ROOM, forestBranch, forestRise, forestStem } from './network-forest-pure.js';
import { CITY_WIDTHS } from './network-city-places-pure.js';

const REST = 0.22, WORK = 0.9;
const TRUNKS = [REST, 0.5, 0.62];
const FEET = [24, 45, 60];
const SLIM = { alive: 0.9, ended: 0.65 };
const THREAD = { width: 0.07, opacity: 0.16 };
const BRANCH = { works: 0.55, rests: 0.05 };
const GLOW = { lead: 0.28, leaf: 0.18 };
const GROVE = { out: 0.02, lit: 0.07, more: 0.008, most: 0.13 };
const HEAD = 6;
// Bright colors on dark ground dim more than dark colors on light ground.
const ENDED = { dark: 0.22, light: 0.55 };
const HEAD_INK = 0.15, HEAD_OPACITY = { dark: 0.4, light: 0.7 };
// Clearance below top instant label (two half-lines).
const TOP_ROOM = 40;

/**
 * @typedef {{r: number, g: number, b: number, clone: () => Color,
 *   lerp: (to: Color, share: number) => Color}} Color
 * @typedef {{id: string, sess: any, x: number, z: number, rank: number, top: number,
 *   color: Color, fade: number, works: boolean}} Column
 * @typedef {{x: number, z: number, R: number}} Island
 */

export const endOf = (/** @type {any} */ sess) =>
  (sess.state === 'ended' && sess.ended_at ? Date.parse(sess.ended_at) : Infinity);

/**
 * @param {Column[]} columns @param {number} nowMs @param {number} atMs
 * @param {Color} ink
 * @param {boolean} [light]
 */
export function forestLots(columns, nowMs, atMs, ink, light = false) {
  /** @type {any[]} */ const copies = [];
  /** @type {any[]} */ const lights = [];
  /** @type {any[]} */ const heads = [];
  /** @type {any[]} */ const feet = [];
  const stems = new Map();
  for (const column of columns) {
    const { sess, x, z, rank, top, color, fade, works } = column;
    const ended = endOf(sess), wide = CITY_WIDTHS[rank];
    const stem = forestStem(sess.work_half_hours, Date.parse(sess.started_at), nowMs, atMs, ended);
    const dim = ended < atMs ? ENDED[light ? 'light' : 'dark'] : 1;
    stems.set(sess.code, { ...column, stem, dim });
    const rest = TRUNKS[rank];
    const slim = SLIM[ended < atMs ? 'ended' : 'alive'];
    const width = (/** @type {number} */ share) => wide * slim * (rest + (REST + WORK - rest) * Math.sqrt(share));
    for (const s of stem) {
      copies.push({ x, y: s.to * top, z, w: width(s.below), wTop: width(s.above),
        h: (s.to - s.from) * top, color, opacity: (s.lit ? 0.85 : 0.5) * fade * dim, shaded: true });
    }
    const last = stem[stem.length - 1];
    if (!last) continue;
    // Faint thread grounds young living stems starting above t=0.
    if (!(ended < atMs) && stem[0].from > 0.01) copies.push({ x, y: stem[0].from * top, z, w: wide * THREAD.width,
      h: stem[0].from * top, color, opacity: THREAD.opacity * fade });
    if (ended < atMs) heads.push({ x, y: last.to * top + HEAD, z, w: wide * 1.1, h: HEAD,
      color: color.clone().lerp(ink, HEAD_INK), opacity: HEAD_OPACITY[light ? 'light' : 'dark'] * fade });
    else if (works && fade > 0.5) lights.push({ x, y: last.to * top, z, color });
  }
  for (const { sess, x, z, rank, top, color, fade, works, stem, dim } of stems.values()) {
    const from = stems.get(sess.live_launcher_code);
    const climb = from && forestBranch(stem, from.stem, forestRise(sess.work_half_hours?.length || 0, nowMs));
    if (climb) {
      copies.push({ x, y: climb.to * top, z, w: CITY_WIDTHS[rank] * REST, h: (climb.to - climb.from) * top,
        bx: from.x - x, bz: from.z - z, color, opacity: BRANCH[works ? 'works' : 'rests'] * Math.min(fade, from.fade) * dim });
    } else if (stem.length && (stem[0].from < 0.002 || rank)) {
      // Ground glow is fainter when stem starts above t=0.
      feet.push({ x, z, size: FEET[rank], color,
        strength: GLOW[rank ? 'lead' : 'leaf'] * fade * dim * (stem[0].from < 0.002 ? 1 : 0.45) });
    }
  }
  const alive = new Set([...stems.values()].filter((s) => s.stem.length && !(endOf(s.sess) < atMs)).map((s) => s.id));
  return { copies, lights, heads, feet, alive };
}

/**
 * @param {(Island & {repo: string, groves?: {x: number, z: number, r: number, ids: string[]}[]})[]} islands
 * @param {Set<string>} alive
 */
export function groveLights(islands, alive) {
  /** @type {{repo: string, x: number, z: number, r: number, strength: number}[]} */ const out = [];
  for (const island of islands) {
    for (const g of island.groves || []) {
      const living = g.ids.filter((id) => alive.has(id)).length;
      out.push({ repo: island.repo, x: island.x + g.x, z: island.z + g.z, r: g.r,
        strength: living ? Math.min(GROVE.most, GROVE.lit + GROVE.more * living) : GROVE.out });
    }
  }
  return out;
}

/**
 * @param {Island[]} islands @param {{x: number, z: number}} right
 */
export function leftReach(islands, right) {
  let far = 0;
  for (const i of islands) far = Math.max(far, i.R - (i.x * right.x + i.z * right.z));
  return far;
}

/**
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
 * @param {number} full @param {number} atMs @param {number} span
 */
export function hourMarks(full, atMs, span) {
  /** @type {{at: number, y: number}[]} */ const out = [];
  const hour = new Date(atMs - span);
  hour.setMinutes(0, 0, 0);
  for (let t = hour.getTime() + 36e5; t < atMs; t += 36e5) {
    const y = full * (1 - (atMs - t) / span);
    if (y >= 0 && full - y >= TOP_ROOM) out.push({ at: t, y });
  }
  return out;
}
