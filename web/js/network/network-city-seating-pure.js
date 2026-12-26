// @ts-check

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {{id: string, ends: string[]}} Net
 */

const CROSSING = 60, WARM = 60;
const TAU = Math.PI * 2;

// Deterministic PRNG so identical inputs yield identical seating.
function draws(seed = 7) {
  let s = seed;
  return () => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return s / 4294967296; };
}

/**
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
  const costOf = (/** @type {number[]} */ list) => {
    stamp++;
    let sum = 0;
    for (const k of list) {
      mark[k] = stamp; // avoid double-counting pairs within the changed list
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

/** @param {Map<string, At>} from @param {Net[]} nets @param {{R: number, least: number, travel: number, crossing?: number, kin?: [string, string][], radii?: Map<string, number>, gap?: number}} rule @returns {Map<string, At>} */
export function settle(from, nets, { R, least, travel, crossing, kin = [], radii, gap = 0 }) {
  const next = draws(), lines = linesOf(from, nets, crossing), { ids, px, pz, netsOf } = lines;
  const home = ids.map((id) => /** @type {At} */ (from.get(id)));
  const rad = radii ? Float64Array.from(ids, (id) => radii.get(id) ?? 0) : null;
  const need = (/** @type {number} */ i, /** @type {number} */ j) => (rad ? Math.max(least, rad[i] + rad[j] + gap) : least);
  const pairs = kin.flatMap(([a, b]) => {
    const i = lines.index.get(a), j = lines.index.get(b);
    return i === undefined || j === undefined ? [] : [[i, j]];
  });
  /** @type {number[][][]} */ const kinOf = ids.map(() => []);
  for (const pair of pairs) for (const i of pair) kinOf[i].push(pair);
  const talkers = ids.flatMap((_, i) => (netsOf[i].length || kinOf[i].length ? [i] : []));
  const rounds = talkers.length ? Math.min(MOST, TRIED * ids.length) : 0;
  const strayed = (/** @type {number} */ i) => travel * Math.hypot(px[i] - home[i].x, pz[i] - home[i].z);
  const canSwap = (/** @type {number} */ i, /** @type {number} */ j) => {
    if (Math.hypot(px[i] - px[j], pz[i] - pz[j]) < need(i, j)) return false;
    for (let q = 0; q < ids.length; q++) {
      if (q === i || q === j) continue;
      if (Math.hypot(px[j] - px[q], pz[j] - pz[q]) < need(i, q)) return false;
      if (Math.hypot(px[i] - px[q], pz[i] - pz[q]) < need(j, q)) return false;
    }
    return true;
  };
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
    const mate = net[Math.floor(next() * net.length)], a = next() * TAU, r = need(i, mate) * (1 + next());
    const x = px[mate] + Math.cos(a) * r, z = pz[mate] + Math.sin(a) * r;
    let j = -1, close = Infinity;
    for (let q = 0; q < ids.length; q++) {
      const d = Math.hypot(px[q] - x, pz[q] - z);
      if (q !== i && q !== mate && d < close) { close = d; j = q; }
    }
    if (j >= 0 && canSwap(i, j)) attempt([i, j], () => { [px[i], px[j]] = [px[j], px[i]]; [pz[i], pz[j]] = [pz[j], pz[i]]; }, heat);
  }
  return new Map(ids.map((id, i) => [id, { x: px[i], z: pz[i] }]));
}

// Outer fan angle for nested crowns; multi-ring concentric filling starts from 9 leaf children.
const FAN = Math.PI * 1.15;
const ROWS = { from: 9, inner: 1.22, step: 0.96 };
const ORDERS = 60;

/**
 * @typedef {{r: number, count: number, half: number[], step: number}} LeafRow
 * @typedef {{id: string, kids: Branch[], R: number, subR: number, rows: LeafRow[],
 *   subHalf: number[], spanOf: number, wide: number}} Branch
 */

/** @typedef {{b: Branch, r: number, x: number, z: number, turn: number}} Disc */

/** @param {Branch} b @param {Branch[]} leaves @param {number} arcSpan @param {number} room @returns {{rows: LeafRow[], outer: number}} */
function planLeafRings(b, leaves, arcSpan, room) {
  if (!leaves.length) return { rows: [], outer: 0 };
  if (leaves.length < ROWS.from) {
    let R = Math.max(room, ...leaves.map((k) => b.spanOf + k.spanOf));
    const maxSpan = Math.max(...leaves.map((k) => k.spanOf));
    const halfOf = (/** @type {number} */ r) => leaves.map((k) => Math.asin(Math.min(0.95, k.spanOf / r)));
    while (R < maxSpan / 0.95 || halfOf(R).reduce((s, h) => s + 2 * h, 0) > arcSpan) R *= 1.03;
    return { rows: [{ r: R, count: leaves.length, half: halfOf(R), step: 0 }], outer: R + maxSpan };
  }
  /** @type {LeafRow[]} */ const rows = [];
  let r = Math.max(room * ROWS.inner, ...leaves.map((k) => b.spanOf + k.spanOf));
  let idx = 0, prevMax = 0;
  while (idx < leaves.length) {
    const first = leaves[idx];
    if (r < first.spanOf / 0.95) r = first.spanOf / 0.95;
    if (rows.length) r = Math.max(r, rows[rows.length - 1].r + Math.max(room * ROWS.step, prevMax + first.spanOf));
    /** @type {number[]} */ let half = [];
    let used = 0, maxSpan = 0, count = 0;
    while (idx + count < leaves.length) {
      const k = leaves[idx + count];
      if (k.spanOf / r > 0.95 || (rows.length && r < rows[rows.length - 1].r + prevMax + k.spanOf)) {
        if (!count) { r = Math.max(k.spanOf / 0.95, rows.length ? rows[rows.length - 1].r + prevMax + k.spanOf : r); continue; }
        break;
      }
      const h = Math.asin(Math.min(0.95, k.spanOf / r));
      if (count > 0 && used + 2 * h > arcSpan) break;
      half.push(h);
      used += 2 * h;
      maxSpan = Math.max(maxSpan, k.spanOf);
      count++;
    }
    rows.push({ r, count, half, step: 0 });
    prevMax = maxSpan;
    idx += count;
    r += Math.max(room * ROWS.step, prevMax * 2);
  }
  return { rows, outer: rows[rows.length - 1].r + prevMax };
}

/** Size crowns. @param {Branch} b @param {number} room @param {(id: string) => number} spanOf */
function size(b, room, spanOf, root = true) {
  b.spanOf = spanOf(b.id);
  for (const k of b.kids) size(k, room, spanOf, false);
  const leaves = b.kids.filter((k) => !k.kids.length), subs = b.kids.filter((k) => k.kids.length);
  const arcSpan = root ? TAU : FAN;
  const { rows, outer } = planLeafRings(b, leaves, arcSpan, room);
  b.rows = rows;
  let subR = 0;
  if (subs.length) {
    subR = Math.max(room, ...subs.map((k) => b.spanOf + k.spanOf));
    if (outer) subR = Math.max(subR, ...subs.map((k) => outer + Math.max(k.spanOf, k.wide * 0.5)));
    while (subs.reduce((s, k) => s + 2 * Math.atan2(k.wide, subR), 0) > arcSpan) subR *= 1.03;
  }
  b.subR = subR;
  b.subHalf = subs.map((k) => Math.atan2(k.wide, subR || 1));
  b.R = rows.length ? rows[0].r : subR;
  b.wide = Math.max(b.spanOf, outer, ...subs.map((k) => subR + k.wide));
}

function seat(/** @type {Branch} */ b, /** @type {number} */ x, /** @type {number} */ z, /** @type {number} */ out,
  /** @type {Map<string, At>} */ at, root = true) {
  at.set(b.id, { x, z });
  const leaves = b.kids.filter((k) => !k.kids.length), subs = b.kids.filter((k) => k.kids.length);
  let idx = 0;
  b.rows.forEach((row, m) => {
    const need = row.half.reduce((s, h) => s + 2 * h, 0);
    const span = root ? TAU : Math.min(FAN, need * 1.15);
    const air = row.count ? (span - need) / row.count : 0;
    const stagger = root && m % 2 && row.count > 1 ? span / (2 * row.count) : 0;
    let a = out - span / 2 + stagger;
    for (let c = 0; c < row.count; c++, idx++) {
      const mid = a + air / 2 + row.half[c];
      at.set(leaves[idx].id, { x: x + Math.cos(mid) * row.r, z: z + Math.sin(mid) * row.r });
      a += air + 2 * row.half[c];
    }
  });
  if (subs.length === 1) {
    const sub = subs[0], pos = b.kids.indexOf(sub), base = root ? TAU : FAN;
    const mid = b.kids.length === 1 ? out : out - base / 2 + (pos + 0.5) / b.kids.length * base;
    seat(sub, x + Math.cos(mid) * b.subR, z + Math.sin(mid) * b.subR, mid, at, false);
  } else if (subs.length > 1) {
    const subHalf = subs.map((k) => Math.atan2(k.wide, b.subR || 1));
    const need = subHalf.reduce((s, h) => s + 2 * h, 0);
    const span = root ? TAU : Math.min(FAN, need * 1.15), air = (span - need) / subs.length;
    let a = out - span / 2;
    subs.forEach((sub, i) => {
      const mid = a + air / 2 + subHalf[i];
      seat(sub, x + Math.cos(mid) * b.subR, z + Math.sin(mid) * b.subR, mid, at, false);
      a += air + 2 * subHalf[i];
    });
  }
}

function pack(/** @type {{r: number, x: number, z: number}[]} */ discs) {
  const set = /** @type {typeof discs} */ ([]);
  for (const d of [...discs].sort((a, b) => b.r - a.r)) {
    let least = Infinity, best = { x: 0, z: 0 };
    const free = (/** @type {number} */ x, /** @type {number} */ z) => set.every((o) => Math.hypot(o.x - x, o.z - z) >= o.r + d.r - 1e-6);
    // Pack tangent around already-placed discs.
    for (const o of set.length ? set : [{ x: 0, z: 0, r: -d.r }]) for (let k = 0; k < 72; k++) {
      const x = o.x + Math.cos(k / 72 * TAU) * (o.r + d.r), z = o.z + Math.sin(k / 72 * TAU) * (o.r + d.r), far = Math.hypot(x, z) + d.r;
      if (far < least - 1e-6 && free(x, z)) { least = far; best = { x, z }; }
    }
    d.x = best.x; d.z = best.z;
    set.push(d);
  }
}

/**
 * @param {string[]} who @param {Map<string, string>} parent
 * @param {Net[]} nets @param {number} room
 * @param {{crossing?: number, orders?: number, radii?: Map<string, number>, gap?: number}} [search]
 * @returns {{at: Map<string, At>, R: number}}
 */
export function crownPlan(who, parent, nets, room, search = {}) {
  const { radii, gap = 0 } = search;
  const spanOf = (/** @type {string} */ id) => Math.max(room / 2, (radii?.get(id) ?? 0) + gap / 2);
  const branch = new Map(who.map((id) => [id, /** @type {Branch} */ ({
    id, kids: [], R: 0, subR: 0, rows: [], subHalf: [], spanOf: spanOf(id), wide: 0,
  })]));
  /** @type {Branch[]} */ const roots = [];
  for (const [id, b] of branch) {
    const up = branch.get(parent.get(id) || '');
    if (up) up.kids.push(b); else roots.push(b);
  }
  for (const b of roots) size(b, room, spanOf);
  const reach = (/** @type {Branch} */ b) => {
    /** @type {Map<string, At>} */ const own = new Map();
    seat(b, 0, 0, 0, own);
    return Math.max(...[...own].map(([id, p]) => Math.hypot(p.x, p.z) + spanOf(id)));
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
  const at = place(), R = Math.max(room * 0.6, ...[...at].map(([id, p]) => Math.hypot(p.x, p.z) + Math.max(room * 0.45, spanOf(id))));
  return { at, R };
}

function order(/** @type {Disc[]} */ discs, /** @type {Branch[]} */ all, /** @type {Map<string, At>} */ at, /** @type {Net[]} */ nets,
  /** @type {{crossing?: number, orders?: number, radii?: Map<string, number>, gap?: number}} */ { crossing, orders = ORDERS, radii, gap = 0 }) {
  const next = draws(), lines = linesOf(at, nets, crossing), rounds = orders * all.length;
  const indexOf = (/** @type {string} */ id) => /** @type {number} */ (lines.index.get(id));
  /** @type {(b: Branch) => string[]} */ const below = (b) => [b.id, ...b.kids.flatMap(below)];
  const touched = (/** @type {Disc[]} */ of) => [...new Set(of.flatMap((d) => below(d.b)).flatMap((id) => lines.netsOf[indexOf(id)]))];
  const threads = new Map(discs.map((d) => [d, touched([d])]));
  const crowns = discs.flatMap((d) => below(d.b).flatMap((id) => { const b = all.find((k) => k.id === id); return b && b.kids.length > 1 ? [{ d, b }] : []; }));
  const membersOf = new Map(discs.map((d) => [d, below(d.b).map(indexOf)]));
  const needIdx = (/** @type {number} */ p, /** @type {number} */ q) => (radii ? (radii.get(lines.ids[p]) ?? 0) + (radii.get(lines.ids[q]) ?? 0) + gap : 0);
  const canTrade = (/** @type {Disc} */ d, /** @type {number} */ p, /** @type {number} */ q) => {
    if (!radii) return true;
    const { px, pz } = lines, group = membersOf.get(d) || [];
    for (const k of group) {
      if (k === p || k === q) continue;
      if (Math.hypot(px[q] - px[k], pz[q] - pz[k]) < needIdx(p, k)) return false;
      if (Math.hypot(px[p] - px[k], pz[p] - pz[k]) < needIdx(q, k)) return false;
    }
    return true;
  };
  /** @type {Map<string, At>} */ const now = new Map();
  const put = (/** @type {Disc[]} */ of) => {
    now.clear();
    for (const d of of) seat(d.b, d.x, d.z, d.turn, now);
    for (const [id, p] of now) { const i = indexOf(id); lines.px[i] = p.x; lines.pz[i] = p.z; }
  };
  const attempt = (/** @type {Disc[]} */ of, /** @type {() => void} */ change, /** @type {() => void} */ undo, /** @type {number} */ heat) => {
    const list = of.length > 1 ? touched(of) : threads.get(of[0]) || [];
    if (!list.length) return;
    const before = lines.costOf(list);
    change(); put(of); list.forEach(lines.trace);
    const more = lines.costOf(list) - before;
    if (more <= 0 || next() < Math.exp(-more / heat)) return;
    undo(); put(of); list.forEach(lines.trace);
  };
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
      const flip = () => { [b.kids[i], b.kids[j]] = [b.kids[j], b.kids[i]]; };
      if (i === j) continue;
      if (b.kids[i].kids.length || b.kids[j].kids.length) attempt([of], flip, flip, heat);
      else {
        const p = indexOf(b.kids[i].id), q = indexOf(b.kids[j].id);
        if (canTrade(of, p, q)) trade(p, q, flip, heat);
      }
    } else if (what < 0.87) {
      const was = d.turn, turn = next() * TAU;
      attempt([d], () => { d.turn = turn; }, () => { d.turn = was; }, heat);
    } else {
      const same = discs.filter((o) => o !== d && Math.abs(o.r - d.r) < 1), o = same[Math.floor(next() * same.length)];
      const flip = () => { [d.x, o.x] = [o.x, d.x]; [d.z, o.z] = [o.z, d.z]; };
      if (o) attempt([d, o], flip, flip, heat);
    }
  }
}
