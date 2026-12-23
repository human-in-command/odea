/*
 * Odea v2 — the user's interface, network-forest.js:
 * the stems of the forest of time, as copies of the column shape to draw in lots: where each
 * column of the city stands, the hours of its session one above the other, a branch from its
 * launcher's stem, a flat head where it ended, and the light on those at work.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { forestBranch, forestEnd, forestRise, forestSpan, forestStem } from './network-forest-pure.js';
import { CITY_WIDTHS } from './network-city-places-pure.js';
import { shownOf } from './network-sieve.js';
import { replayCut } from './network-timeline.js';
import { replaySlice } from './network-pure.js';
import { paletteScene } from './network-palette.js';
import { graph } from './network-graph.js';

/** The width of a stem, in city column widths: at rest, and what a full half hour adds. */
const REST = 0.22, WORK = 0.9;
/** The width at rest of the trunk of who launched a team, and of who launched leads. */
const TRUNKS = [REST, 0.5, 0.62];
/** How far the glow at the foot of a tree reaches, by the same ranks. */
const FEET = [45, 120, 170];
/** The height of the flat head of an ended stem. */
const HEAD = 6;

/** The project colors of the stems, kept from one frame to the next. */
const tints = new Map();

/** The project color of a session, whatever its state. */
function tint(/** @type {any} */ v) {
  const name = String(v.sph.userData.col);
  let color = tints.get(name);
  if (!color) tints.set(name, color = v.colonne.material.color.clone().set(v.sph.userData.col));
  return color;
}

/** The instant at the top: the replayed one, else now, to the minute. */
function shownAt() {
  const minute = 60000, now = Math.floor(Date.now() / minute) * minute;
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(/** @type {any} */ (graph).dernierOv?.window, replayCut(), now));
  return { now, at: slice ? Math.min(slice.finMs, now) : now };
}

/** When a session ended, or Infinity while it has not. */
const endOf = (/** @type {any} */ sess) => (sess.state === 'ended' && sess.ended_at ? Date.parse(sess.ended_at) : Infinity);

/** Where the stem of a session stops at the instant shown (`forestEnd`). */
export function stemEnd(/** @type {any} */ sess) {
  const { now, at } = shownAt();
  return forestEnd(endOf(sess), at, forestSpan(sess.work_half_hours?.length || 0, now));
}

/** What the stems were last drawn from. */
let drawn = '';

/**
 * The copies of the stems and the places of the lights, or null when they have not changed
 * since the last call.
 *
 * @param {any[]} columns the objects of the sessions, their columns placed and painted
 * @param {boolean} fresh no stem is on screen: give them whatever happened before
 */
export function forestCopies(columns, fresh) {
  const { now, at } = shownAt();
  let key = `${now}|${at}`;
  const shown = [];
  for (const v of columns) {
    const sess = v.n.sess;
    if (!sess || v.veiled || !Number.isFinite(v.n.x)) continue;
    const top = (v.n.y || 0) + v.colonne.position.y, color = tint(v), works = !!v.travaille;
    const fade = shownOf(v.n.id) * (v.dim ? 0.25 : 1);
    const wide = CITY_WIDTHS[v.n.__rank || 0];
    key += `;${v.n.id},${v.n.x.toFixed(1)},${v.n.z.toFixed(1)},${top.toFixed(1)},${color.getHex()},${fade.toFixed(2)},${wide},${works},${sess.ended_at},${sess.work_half_hours}`;
    shown.push({ v, sess, top, color, fade, wide, works });
  }
  // the nodes of ended sessions stand where their stems stop: the hours are read on the tallest
  const full = shown.reduce((most, s) => Math.max(most, s.top), 0);
  for (const s of shown) s.top = full;
  if (!fresh && key === drawn) return null;
  drawn = key;
  /** @type {any[]} */ const copies = [];
  /** @type {any[]} */ const lights = [];
  /** @type {any[]} */ const heads = [];
  /** @type {any[]} */ const feet = [];
  // a head stands out from its stem: toward white on a dark ground, toward black on a light one
  const ground = shown[0]?.color.clone().set(paletteScene().fond);
  const ink = shown[0]?.color.clone().setScalar(ground.r + ground.g + ground.b < 1.5 ? 1 : 0);
  const stems = new Map();
  for (const column of shown) {
    const { v, sess, top, color, fade, wide, works } = column;
    const ended = endOf(sess);
    const stem = forestStem(sess.work_half_hours, Date.parse(sess.started_at), now, at, ended);
    stems.set(sess.code, { ...column, stem });
    const rank = v.n.__rank || 0, rest = TRUNKS[rank];
    const width = (/** @type {number} */ share) => wide * (rest + (REST + WORK - rest) * Math.sqrt(share));
    for (const s of stem) {
      copies.push({ x: v.n.x, y: s.to * top, z: v.n.z, w: width(s.below), wTop: width(s.above),
        h: (s.to - s.from) * top, color, opacity: (s.lit ? 0.85 : 0.5) * fade, shaded: true });
    }
    const last = stem[stem.length - 1];
    if (!last) continue;
    if (ended < at) heads.push({ x: v.n.x, y: last.to * top + HEAD, z: v.n.z, w: wide * 1.1, h: HEAD,
      color: color.clone().lerp(ink, 0.55), opacity: 0.9 * fade });
    else if (works && fade > 0.5) lights.push({ x: v.n.x, y: last.to * top, z: v.n.z, color });
  }
  for (const { v, sess, top, color, fade, wide, stem } of stems.values()) {
    const from = stems.get(sess.live_launcher_code);
    const climb = from && forestBranch(stem, from.stem, forestRise(sess.work_half_hours?.length || 0, now));
    if (!climb) {
      // planted: a glow at its foot, fainter when the stem starts above the ground
      if (stem.length && (stem[0].from < 0.002 || v.n.__rank)) {
        const rank = v.n.__rank || 0;
        feet.push({ x: v.n.x, z: v.n.z, size: FEET[rank], color,
          strength: (rank ? 0.5 : 0.3) * fade * (stem[0].from < 0.002 ? 1 : 0.45) });
      }
      continue;
    }
    copies.push({ x: v.n.x, y: climb.to * top, z: v.n.z, w: wide * REST, h: (climb.to - climb.from) * top,
      bx: from.v.n.x - v.n.x, bz: from.v.n.z - v.n.z, color, opacity: 0.6 * Math.min(fade, from.fade) });
  }
  return { copies, lights, heads, feet, full, at, span: forestSpan(shown[0]?.sess.work_half_hours?.length || 0, now) };
}
