// @ts-check
/*
 * Odea v2 — network-city-seating-pure.js: who stands where in the city, from who talks with whom.
 * Each session stands in the middle of the crown of those it launched, and the order around each
 * crown follows the discussions: short, seldom crossing lines between those who share a thread.
 * The same city always gives the same places.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {{id: string, ends: string[]}} Net a thread and those who take part in it
 */

/** What a crossing weighs against length, in scene units; the start of the search, in the same units. */
const CROSSING = 60, WARM = 60;
const TAU = Math.PI * 2;

/** A sequence of draws that is the same every time. */
function draws(seed = 7) {
  let s = seed;
  return () => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return s / 4294967296; };
}

/**
 * The straight lines between those who share a thread, and what they cost. A thread of more than
 * two is a star around the middle of its sessions.
 * @param {Map<string, At>} at @param {Net[]} nets
 */
function linesOf(at, nets, crossing = CROSSING) {
  const ids = [...at.keys()], index = new Map(ids.map((id, i) => [id, i]));
  const px = Float64Array.from(ids, (id) => /** @type {At} */ (at.get(id)).x), pz = Float64Array.from(ids, (id) => /** @type {At} */ (at.get(id)).z);
  /** @type {number[][]} */ const members = [];
  for (const n of nets) {
    const who = [...new Set(n.ends)].flatMap((e) => { const i = index.get(e); return i === undefined ? [] : [i]; });
    if (who.length > 1) members.push(who);
  }
  /** @type {number[][]} */ const netsOf = ids.map(() => []);
  /** @type {number[]} */ const first = [];
  /** @type {number[]} */ const netOf = [];
  members.forEach((who, k) => {
    first.push(netOf.length);
    for (const i of who) netsOf[i].push(k);
    for (let q = 0; q < (who.length === 2 ? 1 : who.length); q++) netOf.push(k);
  });
  first.push(netOf.length);
  const n = netOf.length, ax = new Float64Array(n), az = new Float64Array(n), bx = new Float64Array(n), bz = new Float64Array(n);
  const left = new Float64Array(n), right = new Float64Array(n), low = new Float64Array(n), high = new Float64Array(n);
  const line = (/** @type {number} */ s, /** @type {number} */ x, /** @type {number} */ z, /** @type {number} */ u, /** @type {number} */ v) => {
    ax[s] = x; az[s] = z; bx[s] = u; bz[s] = v;
    left[s] = Math.min(x, u); right[s] = Math.max(x, u); low[s] = Math.min(z, v); high[s] = Math.max(z, v);
  };
  const trace = (/** @type {number} */ k) => {
    const who = members[k];
    if (who.length === 2) {
      const s = first[k], [i, j] = who;
      line(s, px[i], pz[i], px[j], pz[j]);
      return;
    }
    let x = 0, z = 0;
    for (const i of who) { x += px[i] / who.length; z += pz[i] / who.length; }
    who.forEach((i, q) => line(first[k] + q, px[i], pz[i], x, z));
  };
  members.forEach((_, k) => trace(k));
  const cross = (/** @type {number} */ s, /** @type {number} */ t) => {
    const ux = bx[s] - ax[s], uz = bz[s] - az[s], vx = bx[t] - ax[t], vz = bz[t] - az[t];
    return (ux * (az[t] - az[s]) - uz * (ax[t] - ax[s])) * (ux * (bz[t] - az[s]) - uz * (bx[t] - ax[s])) < -1
      && (vx * (az[s] - az[t]) - vz * (ax[s] - ax[t])) * (vx * (bz[s] - az[t]) - vz * (bx[s] - ax[t])) < -1;
  };
  const mark = new Int32Array(members.length);
  let stamp = 0;
  /** What the lines of these threads cost, between them and with all the others. */
  const costOf = (/** @type {number[]} */ list) => {
    stamp++;
    let sum = 0;
    for (const k of list) {
      mark[k] = stamp;   // two threads of the list are counted once
      for (let s = first[k]; s < first[k + 1]; s++) {
        sum += Math.hypot(bx[s] - ax[s], bz[s] - az[s]);
        const x0 = Math.min(ax[s], bx[s]), x1 = Math.max(ax[s], bx[s]), z0 = Math.min(az[s], bz[s]), z1 = Math.max(az[s], bz[s]);
        for (let t = 0; t < n; t++) {
          if (left[t] > x1 || right[t] < x0 || low[t] > z1 || high[t] < z0 || mark[netOf[t]] === stamp) continue;
          if (cross(s, t)) sum += crossing;
        }
      }
    }
    return sum;
  };
  return { ids, index, px, pz, members, netsOf, trace, costOf };
}

/**
 * @param {Map<string, At>} at @param {Net[]} nets @param {number} [crossing]
 */
export function linesCost(at, nets, crossing = CROSSING) {
  const lines = linesOf(at, nets, crossing);
  return lines.costOf(lines.members.map((_, k) => k));
}

const TRIED = 600, MOST = 30000;

/** @param {Map<string, At>} at @param {[string, string][]} kin */
export const kinLength = (at, kin) => kin.reduce((sum, [a, b]) => {
  const p = at.get(a), q = at.get(b);
  return p && q ? sum + Math.hypot(p.x - q.x, p.z - q.z) : sum;
}, 0);

/**
 * @param {Map<string, At>} from @param {Net[]} nets
 * @param {{R: number, least: number, travel: number, crossing?: number, kin?: [string, string][]}} rule `kin`: who launched whom
 * @returns {Map<string, At>}
 */
export function settle(from, nets, { R, least, travel, crossing, kin = [] }) {
  const next = draws(), lines = linesOf(from, nets, crossing), { ids, px, pz, netsOf } = lines;
  const home = ids.map((id) => /** @type {At} */ (from.get(id)));
  const pairs = kin.flatMap(([a, b]) => {
    const i = lines.index.get(a), j = lines.index.get(b);
    return i === undefined || j === undefined ? [] : [[i, j]];
  });
  /** @type {number[][][]} */ const kinOf = ids.map(() => []);
  for (const pair of pairs) for (const i of pair) kinOf[i].push(pair);
  const talkers = ids.flatMap((_, i) => (netsOf[i].length || kinOf[i].length ? [i] : []));
  const rounds = talkers.length ? Math.min(MOST, TRIED * ids.length) : 0;
  const strayed = (/** @type {number} */ i) => travel * Math.hypot(px[i] - home[i].x, pz[i] - home[i].z);
  const free = (/** @type {number} */ i, /** @type {number} */ x, /** @type {number} */ z) => Math.hypot(x, z) <= R
    && ids.every((_, j) => j === i || Math.hypot(px[j] - x, pz[j] - z) >= least);
  const attempt = (/** @type {number[]} */ who, /** @type {() => void} */ change, /** @type {number} */ heat) => {
    const list = [...new Set(who.flatMap((i) => netsOf[i]))];
    const was = who.map((i) => [px[i], pz[i]]);
    const tied = [...new Set(who.flatMap((i) => kinOf[i]))];
    const cost = () => lines.costOf(list) + who.reduce((s, i) => s + strayed(i), 0)
      + tied.reduce((s, [i, j]) => s + Math.hypot(px[i] - px[j], pz[i] - pz[j]), 0);
    const before = cost();
    change(); list.forEach(lines.trace);
    const more = cost() - before;
    if (more <= 0 || next() < Math.exp(-more / heat)) return;
    who.forEach((i, k) => { [px[i], pz[i]] = was[k]; });
    list.forEach(lines.trace);
  };
  for (let k = 0; k < rounds; k++) {
    const heat = WARM * (1 - k / rounds) ** 2 + 0.01, i = talkers[Math.floor(next() * talkers.length)];
    const ties = netsOf[i].length + kinOf[i].length, tie = Math.floor(next() * ties);
    const net = tie < netsOf[i].length ? lines.members[netsOf[i][tie]] : kinOf[i][tie - netsOf[i].length];
    const mate = net[Math.floor(next() * net.length)], a = next() * TAU, r = least * (1 + next());
    const x = px[mate] + Math.cos(a) * r, z = pz[mate] + Math.sin(a) * r;
    if (next() < 0.5) {
      if (mate !== i && free(i, x, z)) attempt([i], () => { px[i] = x; pz[i] = z; }, heat);
    } else {
      let j = -1, close = Infinity;
      for (let q = 0; q < ids.length; q++) {
        const d = Math.hypot(px[q] - x, pz[q] - z);
        if (q !== i && q !== mate && d < close) { close = d; j = q; }
      }
      if (j >= 0) attempt([i, j], () => { [px[i], px[j]] = [px[j], px[i]]; [pz[i], pz[j]] = [pz[j], pz[i]]; }, heat);
    }
  }
  return new Map(ids.map((id, i) => [id, { x: px[i], z: pz[i] }]));
}

/** How far a crown inside another opens: turned outwards, away from the one it belongs to. */
const FAN = Math.PI * 1.15;
/**
 * From how many who launched nobody a crown stands in two rows, one out of two further out; how
 * far, and the half width each takes on it, in rooms between two sessions.
 */
const ROWS = { from: 9, out: 0.86, half: 0.36 };
/** The orders tried around the crowns of a project, per session. */
const ORDERS = 60;

/**
 * @typedef {{id: string, kids: Branch[], R: number, step: number, half: number[], wide: number}} Branch a
 *   session and those it launched; `R`: the radius of its crown; `step`: how much further out its
 *   second row stands, if any; `half`: the half angle of each kid on it; `wide`: how far to its
 *   side it reaches
 */

/** @typedef {{b: Branch, r: number, x: number, z: number, turn: number}} Disc a whole crown and where it stands */

/** Sizes the crowns, the smallest first. @param {Branch} b @param {number} room between two sessions */
function size(b, room, root = true) {
  for (const k of b.kids) size(k, room, false);
  const rows = b.kids.filter((k) => !k.kids.length).length >= ROWS.from;
  b.step = rows ? room * ROWS.out : 0;
  const span = root ? TAU : FAN, half = (/** @type {number} */ R) => b.kids.map((k) => (k.kids.length ? Math.atan2(k.wide, R + b.step) : Math.atan2(rows ? room * ROWS.half : k.wide, R)));
  let R = room;
  while (half(R).reduce((s, h) => s + 2 * h, 0) > span) R *= 1.03;
  b.R = b.kids.length ? R : 0;
  b.half = half(b.R || 1);
  b.wide = Math.max(room / 2, ...b.kids.map((k) => b.R + b.step + k.wide));
}

/** Seats a branch around `x`, `z`, its crown turned towards `out`. */
function seat(/** @type {Branch} */ b, /** @type {number} */ x, /** @type {number} */ z, /** @type {number} */ out,
  /** @type {Map<string, At>} */ at, root = true) {
  at.set(b.id, { x, z });
  const need = b.half.reduce((s, h) => s + 2 * h, 0), span = root ? TAU : Math.min(FAN, need * 1.15), air = b.kids.length ? (span - need) / b.kids.length : 0;
  let a = out - span / 2, row = 0;
  b.kids.forEach((k, i) => {
    const mid = a + air / 2 + b.half[i];
    // those with a crown of their own stand in the outer row
    const R = b.R + (k.kids.length || row++ % 2 ? b.step : 0);
    seat(k, x + Math.cos(mid) * R, z + Math.sin(mid) * R, mid, at, false);
    a += air + 2 * b.half[i];
  });
}

/** Sets the crowns of a project side by side, the largest in the middle, none over another. */
function pack(/** @type {{r: number, x: number, z: number}[]} */ discs) {
  const set = /** @type {typeof discs} */ ([]);
  for (const d of [...discs].sort((a, b) => b.r - a.r)) {
    let least = Infinity, best = { x: 0, z: 0 };
    const free = (/** @type {number} */ x, /** @type {number} */ z) => set.every((o) => Math.hypot(o.x - x, o.z - z) >= o.r + d.r - 1e-6);
    // against one already set, turning around it
    for (const o of set.length ? set : [{ x: 0, z: 0, r: -d.r }]) for (let k = 0; k < 72; k++) {
      const x = o.x + Math.cos(k / 72 * TAU) * (o.r + d.r), z = o.z + Math.sin(k / 72 * TAU) * (o.r + d.r), far = Math.hypot(x, z) + d.r;
      if (far < least - 1e-6 && free(x, z)) { least = far; best = { x, z }; }
    }
    d.x = best.x; d.z = best.z;
    set.push(d);
  }
}

/**
 * The plan of a project as crowns.
 * @param {string[]} who oldest first @param {Map<string, string>} parent the launcher of each
 * @param {Net[]} nets @param {number} room between two sessions
 * @param {{crossing?: number, orders?: number}} [search] what a crossing weighs, and the orders tried per session
 * @returns {{at: Map<string, At>, R: number}} around its middle, and how far it reaches
 */
export function crownPlan(who, parent, nets, room, search = {}) {
  const branch = new Map(who.map((id) => [id, /** @type {Branch} */ ({ id, kids: [], R: 0, step: 0, half: [], wide: 0 })]));
  /** @type {Branch[]} */ const roots = [];
  for (const [id, b] of branch) {
    const up = branch.get(parent.get(id) || '');
    if (up) up.kids.push(b); else roots.push(b);
  }
  for (const b of roots) size(b, room);
  const reach = (/** @type {Branch} */ b) => {
    /** @type {Map<string, At>} */ const own = new Map();
    seat(b, 0, 0, 0, own);
    return Math.max(...[...own.values()].map((p) => Math.hypot(p.x, p.z))) + room / 2;
  };
  const discs = roots.map((b) => ({ b, r: reach(b), x: 0, z: 0, turn: Math.PI / 2 }));
  pack(discs);
  const place = () => {
    /** @type {Map<string, At>} */ const at = new Map();
    for (const d of discs) seat(d.b, d.x, d.z, d.turn, at);
    return at;
  };
  const inside = nets.map((n) => ({ ...n, ends: n.ends.filter((e) => branch.has(e)) })).filter((n) => n.ends.length > 1);
  if (inside.length && who.length > 3) order(discs, [...branch.values()], place(), inside, search);
  const at = place(), R = Math.max(room * 0.6, ...[...at.values()].map((p) => Math.hypot(p.x, p.z) + room * 0.45));
  return { at, R };
}

/** Looks for the order around each crown, and the turn of each, that keep those who talk close. */
function order(/** @type {Disc[]} */ discs, /** @type {Branch[]} */ all, /** @type {Map<string, At>} */ at, /** @type {Net[]} */ nets,
  /** @type {{crossing?: number, orders?: number}} */ { crossing, orders = ORDERS }) {
  const next = draws(), lines = linesOf(at, nets, crossing), rounds = orders * all.length;
  const indexOf = (/** @type {string} */ id) => /** @type {number} */ (lines.index.get(id));
  /** @type {(b: Branch) => string[]} */ const below = (b) => [b.id, ...b.kids.flatMap(below)];
  const touched = (/** @type {Disc[]} */ of) => [...new Set(of.flatMap((d) => below(d.b)).flatMap((id) => lines.netsOf[indexOf(id)]))];
  const threads = new Map(discs.map((d) => [d, touched([d])]));
  const crowns = discs.flatMap((d) => below(d.b).flatMap((id) => { const b = all.find((k) => k.id === id); return b && b.kids.length > 1 ? [{ d, b }] : []; }));
  /** @type {Map<string, At>} */ const now = new Map();
  const put = (/** @type {Disc[]} */ of) => {
    now.clear();
    for (const d of of) seat(d.b, d.x, d.z, d.turn, now);
    for (const [id, p] of now) { const i = indexOf(id); lines.px[i] = p.x; lines.pz[i] = p.z; }
  };
  /** Keeps a change of these crowns if it is worth it, or gives it up. */
  const attempt = (/** @type {Disc[]} */ of, /** @type {() => void} */ change, /** @type {() => void} */ undo, /** @type {number} */ heat) => {
    const list = of.length > 1 ? touched(of) : threads.get(of[0]) || [];
    if (!list.length) return;
    const before = lines.costOf(list);
    change(); put(of); list.forEach(lines.trace);
    const more = lines.costOf(list) - before;
    if (more <= 0 || next() < Math.exp(-more / heat)) return;
    undo(); put(of); list.forEach(lines.trace);
  };
  /** Two that launched nobody trade their places: nothing else moves, only their threads count. */
  const trade = (/** @type {number} */ p, /** @type {number} */ q, /** @type {() => void} */ flip, /** @type {number} */ heat) => {
    const list = [...new Set([...lines.netsOf[p], ...lines.netsOf[q]])], { px, pz } = lines;
    if (!list.length) return;
    const swap = () => { [px[p], px[q]] = [px[q], px[p]]; [pz[p], pz[q]] = [pz[q], pz[p]]; list.forEach(lines.trace); };
    const before = lines.costOf(list);
    swap();
    const more = lines.costOf(list) - before;
    if (more <= 0 || next() < Math.exp(-more / heat)) flip(); else swap();
  };
  for (let k = 0; k < rounds; k++) {
    const heat = WARM * 2 * (1 - k / rounds) ** 2 + 0.01, what = next(), d = discs[Math.floor(next() * discs.length)];
    if (what < 0.75 && crowns.length) {
      const { d: of, b } = crowns[Math.floor(next() * crowns.length)], i = Math.floor(next() * b.kids.length), j = Math.floor(next() * b.kids.length);
      const flip = () => { [b.kids[i], b.kids[j]] = [b.kids[j], b.kids[i]]; [b.half[i], b.half[j]] = [b.half[j], b.half[i]]; };
      if (i === j) continue;
      if (b.kids[i].kids.length || b.kids[j].kids.length) attempt([of], flip, flip, heat);
      else trade(indexOf(b.kids[i].id), indexOf(b.kids[j].id), flip, heat);
    } else if (what < 0.87) {
      const was = d.turn, turn = next() * TAU;
      attempt([d], () => { d.turn = turn; }, () => { d.turn = was; }, heat);
    } else {
      // two crowns of about the same size trade their places
      const same = discs.filter((o) => o !== d && Math.abs(o.r - d.r) < 1), o = same[Math.floor(next() * same.length)];
      const flip = () => { [d.x, o.x] = [o.x, d.x]; [d.z, o.z] = [o.z, d.z]; };
      if (o) attempt([d, o], flip, flip, heat);
    }
  }
}
