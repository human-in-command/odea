// @ts-check

import { waysOf } from './network-city-tracks-pure.ts';
import { lentTeamOf } from './network-g5-perimeter-pure.ts';

/** @template {import('./network-g5-measures-pure.ts').EntrySession & {repo: string, lentTeam?: number|null}} T @param {T[]} sessions @param {import('./network-g5-measures-pure.ts').Sharing|null|undefined} sharing @returns {T[]} */
export function islandSessionsForTidy(sessions, sharing) {
  if (!sharing) return sessions;
  return sessions.filter((s) => {
    if (s.isMine === false) return false;
    const lentTeam = 'lentTeam' in s ? s.lentTeam : lentTeamOf(s, sharing, true);
    return lentTeam == null;
  });
}

export const TIMING = { QUIET: 5000, MOST: 30_000, GLIDE: 7000, STOP: 300, RESUME: 1000, SOFT: 600, FRAME: 100 };
const FADE = { from: 0.35, span: 0.3 }, SAME = 12, SAMPLES = 16, NEAR = 0.6;

/** @typedef {{x: number, z: number}} At */
/** @typedef {import('./network-city-tracks-pure.ts').Laid} Laid */
/** @typedef {import('./network-city-tracks-pure.ts').Board} Board */
/** @typedef {'kept'|'old'|'new'} Phase */
/** @typedef {{id: string, phase: Phase, from: Laid, to: Laid, hubFrom: At, hubTo: At}} Part */
/** @typedef {{sig: string|null, since: number|null, last: number}} Pending */
/** @typedef {{done: number, speed: number, clear: number}} Clock */

/** @returns {Pending} */
export const pending = () => ({ sig: null, since: null, last: 0 });

/**
 * @param {{id: string, repo: string}[]} sessions @param {{ends: string[]}[]} nets
 */
export function sharingOf(sessions, nets) {
  const here = new Set(sessions.map((s) => s.id));
  const shared = nets.map((n) => [...new Set(n.ends)].filter((e) => here.has(e)).sort()).filter((e) => e.length > 1);
  return JSON.stringify([sessions.map((s) => `${s.id} ${s.repo}`).sort(), [...new Set(shared.map(String))].sort()]);
}

/**
 * @param {{id: string, repo: string}[]} sessions @param {{ends: string[]}[]} nets
 * @returns {Map<string, string>}
 */
export function repoSharingMap(sessions, nets) {
  /** @type {Map<string, {id: string, repo: string}[]>} */ const byRepo = new Map();
  for (const s of sessions) {
    let list = byRepo.get(s.repo);
    if (!list) byRepo.set(s.repo, list = []);
    list.push(s);
  }
  /** @type {Map<string, string>} */ const out = new Map();
  for (const [repo, list] of byRepo) {
    const here = new Set(list.map((s) => s.id));
    const touched = nets.map((n) => [...new Set(n.ends)].sort()).filter((e) => e.length > 1 && e.some((id) => here.has(id)));
    out.set(repo, JSON.stringify([list.map((s) => s.id).sort(), [...new Set(touched.map(String))].sort()]));
  }
  return out;
}

/** @param {Pending} p @param {string} sig @param {number} now @returns {boolean} whether it changed */
export function noteSharing(p, sig, now) {
  if (p.sig === sig) return false;
  const first = p.sig === null;
  p.sig = sig;
  if (first) return false;
  p.since ??= now;
  p.last = now;
  return true;
}

/**
 * @param {Map<string, import('./network-city-places-pure.ts').Ground>} grounds
 */
export function driftOf(grounds) {
  const repos = [], told = [];
  for (const [repo, { aim, at, seats }] of grounds) {
    if (!aim) continue;
    const dx = aim.x - (at?.x ?? aim.x), dz = aim.z - (at?.z ?? aim.z);
    const off = [...aim.seats].some(([name, to]) => {
      const from = seats.get(name);
      return !!from && Math.hypot(to.x - from.x + dx, to.z - from.z + dz) > 1;
    });
    if (!off) continue;
    repos.push(repo);
    told.push([repo, Math.round(aim.x), Math.round(aim.z), [...aim.seats].map(([n, p]) => [n, Math.round(p.x), Math.round(p.z)])]);
  }
  return { repos, sig: told.length ? JSON.stringify(told) : '' };
}

/** @param {number|undefined} framed the distance of the overview @param {number} distance now */
export const lookingClose = (framed, distance) => !!framed && distance < framed * NEAR;

/** @param {Pending} p @param {number} now */
export const tidyDue = (p, now) => p.since !== null && (now - p.last >= TIMING.QUIET || now - p.since >= TIMING.MOST);

/** @returns {Clock} */
export const glideClock = () => ({ done: 0, speed: 0, clear: TIMING.RESUME });

/** @param {Clock} c @param {number} dt ms @param {boolean} looked @returns {number} how far the glide is, 0 to 1 */
export function stepClock(c, dt, looked) {
  if (looked) {
    c.clear = 0;
    c.speed = Math.max(0, c.speed - Math.min(dt, TIMING.FRAME) / TIMING.STOP);
  } else {
    c.clear += Math.min(dt, TIMING.FRAME);
    if (c.clear >= TIMING.RESUME) c.speed = Math.min(1, c.speed + Math.min(dt, TIMING.FRAME) / TIMING.SOFT);
  }
  c.done = Math.min(TIMING.GLIDE, c.done + Math.min(dt, TIMING.FRAME) * c.speed);
  return eased(c);
}

/** @param {Clock} c */
export function eased(c) {
  const t = c.done / TIMING.GLIDE;
  return t * t * (3 - 2 * t);
}

/** @param {At} a @param {At} b */
const span = (a, b) => Math.hypot(b.x - a.x, b.z - a.z);

/** @param {At[]} way */
function alongOf(way) {
  const at = [0];
  for (let i = 1; i < way.length; i++) at.push(at[i - 1] + span(way[i - 1], way[i]));
  return at;
}

/**
 * @param {At[]} way @param {At} from how far its start moves @param {At} to and its end
 * @param {number} [whole] the length it is a piece of
 */
export function bent(way, from, to, whole) {
  const along = alongOf(way), total = whole || along[along.length - 1] || 1;
  return way.map((p, i) => {
    const t = Math.min(1, along[i] / total);
    return { x: p.x + from.x + (to.x - from.x) * t, z: p.z + from.z + (to.z - from.z) * t };
  });
}

/** @param {At[]} way */
function sampled(way) {
  const along = alongOf(way), total = along[along.length - 1];
  let i = 1;
  return Array.from({ length: SAMPLES + 1 }, (_, k) => {
    const d = total * k / SAMPLES;
    while (i < way.length - 1 && along[i] < d) i++;
    const a = way[i - 1], b = way[i] || a, long = along[i] - along[i - 1], t = long ? (d - along[i - 1]) / long : 0;
    return { x: a.x + (b.x - a.x) * t, z: a.z + (b.z - a.z) * t };
  });
}

const scaled = (/** @type {At} */ d, /** @type {number} */ k) => ({ x: d.x * k, z: d.z * k });

/** @param {Laid} laid @param {(end: string) => At} move @param {number} k @param {At} pad */
function bentLaid(laid, move, k, pad) {
  const ends = laid.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')));
  const tracks = laid.tracks.map((t) => {
    const from = scaled(move(t.end), k), to = scaled(laid.pad ? pad : move(ends.find((e) => e !== t.end) || ''), k);
    const whole = alongOf(t.points).at(-1);
    return { ...t, points: bent(t.points, from, to), ...(t.drawn && { drawn: bent(t.drawn, from, to, whole) }) };
  });
  return { ...laid, tracks, pad: laid.pad && { x: laid.pad.x + pad.x * k, z: laid.pad.z + pad.z * k } };
}

/** @param {Laid} was @param {Laid} now @param {(end: string) => At} move */
function sameWay(was, now, move) {
  if (!was.pad !== !now.pad || was.tracks.length !== now.tracks.length) return false;
  const pad = padMove(was, now), moved = bentLaid(was, move, 1, pad);
  return now.tracks.every((t) => {
    const old = moved.tracks.find((o) => o.end === t.end);
    if (!old || !old.drawn !== !t.drawn) return false;
    const a = sampled(old.points), b = sampled(t.points);
    return a.every((p, i) => span(p, b[i]) <= SAME);
  });
}

const padMove = (/** @type {Laid} */ was, /** @type {Laid} */ now) => was.pad && now.pad
  ? { x: now.pad.x - was.pad.x, z: now.pad.z - was.pad.z } : { x: 0, z: 0 };

const endsOf = (/** @type {Laid} */ laid) => laid.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')));
const hubOf = (/** @type {Laid} */ laid) => waysOf(laid, endsOf(laid)).hub;

/** @param {number} k how far the glide is, 0 to 1 @returns {number} the share of the new tracks */
export const fadeAt = (k) => Math.max(0, Math.min(1, (k - FADE.from) / FADE.span));

/**
 * @param {Board} was @param {Board} now @param {(end: string) => At} move the whole way of each end
 * @returns {Part[]}
 */
export function glidePlan(was, now, move) {
  return [...now].flatMap(([id, next]) => {
    const old = was.get(id), pad = old ? padMove(old, next) : { x: 0, z: 0 };
    const from = bentLaid(next, move, -1, pad), to = next;
    if (old && sameWay(old, next, move)) return [part(id, 'kept', { ...from, spot: old.spot }, to, hubOf(old), hubOf(to))];
    const came = part(id, 'new', from, to, hubOf(from), hubOf(to));
    if (!old) return [came];
    const gone = bentLaid(old, move, 1, pad);
    return [part(id, 'old', old, gone, hubOf(old), hubOf(gone)), came];
  });
}

/** @returns {Part} */
const part = (/** @type {string} */ id, /** @type {Phase} */ phase, /** @type {Laid} */ from, /** @type {Laid} */ to,
  /** @type {At} */ hubFrom, /** @type {At} */ hubTo) => ({ id, phase, from, to, hubFrom, hubTo });

const between = (/** @type {At} */ a, /** @type {At} */ b, /** @type {number} */ k) => ({ x: a.x + (b.x - a.x) * k, z: a.z + (b.z - a.z) * k });

/** @param {Part} p @param {number} k @returns {Laid} */
function laidAt({ from, to }, k) {
  const tracks = from.tracks.map((t, i) => ({ ...t, points: t.points.map((q, j) => between(q, to.tracks[i].points[j], k)),
    ...(t.drawn && { drawn: t.drawn.map((q, j) => between(q, /** @type {At[]} */ (to.tracks[i].drawn)[j], k)) }) }));
  const spot = from.spot === undefined || to.spot === undefined ? to.spot : from.spot + (to.spot - from.spot) * k;
  return { ...to, tracks, spot, pad: from.pad && to.pad && between(from.pad, to.pad, k) };
}

/** @param {Part[]} plan @param {number} k @returns the scene at that point: a thread that changes its way is its old one until half its fade */
export function glideAt(plan, k) {
  const late = fadeAt(k) >= 0.5;
  /** @type {Board} */ const board = new Map();
  /** @type {Map<string, At>} */ const hubs = new Map();
  /** @type {Map<string, At[]>} */ const ways = new Map();
  const changed = new Set(plan.filter((p) => p.phase === 'old').map((p) => p.id));
  for (const p of plan) {
    if (changed.has(p.id) && p.phase === (late ? 'old' : 'new')) continue;
    const laid = laidAt(p, k);
    board.set(p.id, laid);
    hubs.set(p.id, between(p.hubFrom, p.hubTo, k));
    for (const [end, way] of waysOf(laid, endsOf(laid)).ways) ways.set(`${p.id}|${end}`, way);
  }
  return { board, hubs, ways };
}
