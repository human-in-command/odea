// @ts-check
/*
 * Odea v2 — network-city-tracks-pure.js: the tracks of the city's threads, laid like those of a
 * circuit board. A thread of two is one track between them; a thread of more has a pad where the
 * tracks of all meet. Tracks run straight or at 45 degrees on a fine grid, around the towers and
 * the grounds of other projects, side by side rather than across. A track once laid keeps its bed
 * while its ends stay where they are.
 *
 * Pure logic: neither DOM nor network.
 */

import { rerouter } from './network-city-reroute-pure.js';
import { distanceToSegment } from './network-city-threads-pure.js';

/** The step of the grid: the distance between two tracks side by side, in scene units. */
export const STEP = 11;
/**
 * What a step costs on top of its length, in steps: a turn of 45 degrees, a sharper one, a cell
 * another thread uses, a corner cut through another's, a cell beside another's (less than
 * nothing: corridors), under a tower, on the ground of a project it does not concern.
 */
const COST = { turn: 0.6, sharp: 9, taken: 14, cut: 40, beside: -0.3, tower: 7, foreign: 25 };
/** The room around the towers and the city, in scene units, and how far a pad looks for its own. */
const ROOM = { tower: 5, edge: 120, pad: 16, human: 70 };
/** What the way left is taken to cost for each step: a little more than it does, the search goes straighter and twice as fast. */
const LEFT = 1.15;
const PAD_TRIES = 400;
/** The other spots a pad tries once all is laid, and how far apart. */
const PADS = { tries: 3, apart: STEP * 2 };
/** The radius of the round every thread has on its tracks: what one clicks. */
export const ROUND = 11;
/**
 * Where a round looks for room along a track of two: the shares of its length it stays between,
 * the room it wants around, and how far a tower hides what lies behind it, seen from the front.
 */
const SPOT = { from: 0.12, to: 0.88, tries: 24, room: 26, behind: 170, bite: 2.7 };
const DIRS = [[1, 0], [1, 1], [0, 1], [-1, 1], [-1, 0], [-1, -1], [0, -1], [1, -1]];
const GOLDEN = Math.PI * (3 - Math.sqrt(5));

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {At & {id: string, repo: string, r: number}} Tower
 * @typedef {At & {repo: string, R: number}} Plot
 * @typedef {{id: string, ends: string[]}} Net a thread and those who take part in it
 * @typedef {{net: string, end: string, points: At[], drawn?: At[]}} Track from `end` to the other end or the pad
 * @typedef {{sig: string, tracks: Track[], cells: At[][], pad: At|null, spot?: number}} Laid what is kept of a net from one board
 *   to the next; `spot`: where the round of a thread of two stands, as a share of its track
 * @typedef {Map<string, Laid>} Board by net
 */

/** The binary heap of the search: cells by estimated cost. Emptied, not made again, at each search. */
class Heap {
  keys = new Int32Array(4096);
  costs = new Float64Array(4096);
  size = 0;
  /** @param {number} key @param {number} cost */
  push(key, cost) {
    if (this.size === this.keys.length) {
      const { keys, costs } = this;
      this.keys = new Int32Array(this.size * 2); this.keys.set(keys);
      this.costs = new Float64Array(this.size * 2); this.costs.set(costs);
    }
    const { keys, costs } = this;
    let i = this.size++;
    while (i > 0) {
      const up = (i - 1) >> 1;
      if (costs[up] <= cost) break;
      keys[i] = keys[up]; costs[i] = costs[up]; i = up;
    }
    keys[i] = key; costs[i] = cost;
  }
  pop() {
    const { keys, costs } = this, top = keys[0], n = --this.size, key = keys[n], cost = costs[n];
    let i = 0;
    for (let k = 1; k < n; k = 2 * i + 1) {
      if (k + 1 < n && costs[k + 1] < costs[k]) k++;
      if (costs[k] >= cost) break;
      keys[i] = keys[k]; costs[i] = costs[k]; i = k;
    }
    keys[i] = key; costs[i] = cost;
    return top;
  }
}

/**
 * The grid the tracks run on: what stands on each cell and which net uses it.
 * @param {Tower[]} towers @param {Plot[]} plots
 */
function boardGrid(towers, plots) {
  const all = [...plots.map((p) => ({ x: p.x, z: p.z, r: p.R })), ...towers];
  // the same grid whatever stands on it, so that kept tracks fall on its cells
  const low = (/** @type {number} */ v) => Math.floor((v - ROOM.edge) / STEP) * STEP;
  const x0 = low(Math.min(...all.map((p) => p.x - p.r))), z0 = low(Math.min(...all.map((p) => p.z - p.r)));
  const W = Math.ceil((Math.max(...all.map((p) => p.x + p.r)) + ROOM.edge - x0) / STEP) + 1;
  const H = Math.ceil((Math.max(...all.map((p) => p.z + p.r)) + ROOM.edge - z0) / STEP) + 1;
  const cellOf = (/** @type {At} */ p) => Math.round((p.z - z0) / STEP) * W + Math.round((p.x - x0) / STEP);
  const at = (/** @type {number} */ c) => ({ x: x0 + (c % W) * STEP, z: z0 + Math.floor(c / W) * STEP });
  // which tower and which ground each cell is under, from 1; who uses it, from 1
  const tower = new Int16Array(W * H), plot = new Int16Array(W * H), used = new Int16Array(W * H), near = new Uint16Array(W * H);
  const paint = (/** @type {Int16Array} */ layer, /** @type {At} */ p, /** @type {number} */ r, /** @type {number} */ value) => {
    for (let j = Math.max(0, Math.ceil((p.z - r - z0) / STEP)); j <= Math.min(H - 1, (p.z + r - z0) / STEP); j++) {
      for (let i = Math.max(0, Math.ceil((p.x - r - x0) / STEP)); i <= Math.min(W - 1, (p.x + r - x0) / STEP); i++) {
        if (Math.hypot(x0 + i * STEP - p.x, z0 + j * STEP - p.z) <= r) layer[j * W + i] = value;
      }
    }
  };
  plots.forEach((p, i) => paint(plot, p, p.R, i + 1));
  towers.forEach((t, i) => paint(tower, t, t.r + ROOM.tower, i + 1));
  return { W, H, cellOf, at, tower, plot, used, near };
}

/**
 * The search of the cheapest way over a grid. Nearly all the time of a board is spent here: the
 * loop reads plain arrays and makes no object.
 * @param {ReturnType<typeof boardGrid>} grid @param {number} [trunk] what a step costs on a cell of its own net
 */
function wayFinder({ W, H, tower, plot, used, near }, trunk = 0) {
  const states = W * H * 8, cost = new Float32Array(states), from = new Int32Array(states), stamp = new Int32Array(states), closed = new Int32Array(states);
  const heap = new Heap(), DX = Int32Array.from(DIRS, (d) => d[0]), DZ = Int32Array.from(DIRS, (d) => d[1]);
  let turn = 0;

  /** The cells of the way that ends in a state, from its start. */
  function cellsTo(/** @type {number} */ s) {
    const cells = [];
    for (let q = s; q >= 0; q = from[q]) if (cells[cells.length - 1] !== q >> 3) cells.push(q >> 3);
    return cells.reverse();
  }

  /** What a step of the way costs, into the cell `n`, before what the ground adds. */
  function stepOver(/** @type {number} */ n, /** @type {number} */ net, /** @type {number} */ length, /** @type {boolean} */ over, /** @type {number} */ aside, /** @type {number} */ ahead) {
    let step = length;
    if (over) return step;
    const u = used[n];
    if (trunk && u === net) return step * trunk;
    if (tower[n]) step += COST.tower;
    if (u && u !== net) step += COST.taken;
    else if (!u && near[n]) step *= 1 + COST.beside;
    // two diagonals cross between four cells without sharing one
    if (aside >= 0) {
      const p = used[aside];
      if (p && p === used[ahead] && p !== net) step += COST.cut;
    }
    return step;
  }

  /**
   * The cheapest way from a cell to another. @param {number} a @param {number} b
   * @param {number} net from 1 @param {Set<number>} under the towers of its ends
   * @param {Set<number>} on the grounds of its ends
   */
  return function way(a, b, net, under, on) {
    turn++;
    const bx = b % W, bz = Math.floor(b / W), [t1 = -1, t2 = -1] = under, [g1 = -1, g2 = -1] = on;
    const many = under.size > 2;
    const left = (/** @type {number} */ i, /** @type {number} */ j) => {
      const dx = Math.abs(i - bx), dz = Math.abs(j - bz);
      return (Math.max(dx, dz) + 0.414 * Math.min(dx, dz)) * LEFT;
    };
    heap.size = 0;
    for (let d = 0; d < 8; d++) { const s = a * 8 + d; stamp[s] = turn; cost[s] = 0; from[s] = -1; heap.push(s, left(a % W, Math.floor(a / W))); }
    while (heap.size) {
      const s = heap.pop();
      if (closed[s] === turn) continue;
      closed[s] = turn;
      const c = s >> 3, d = s & 7;
      if (c === b) return cellsTo(s);
      const i = c % W, j = (c - i) / W, so = cost[s];
      for (let k = -2; k <= 2; k++) {
        const e = (d + k + 8) & 7, dx = DX[e], dz = DZ[e], ni = i + dx, nj = j + dz;
        if (ni < 0 || nj < 0 || ni >= W || nj >= H) continue;
        const n = nj * W + ni, m = n * 8 + e;
        if (closed[m] === turn && cost[m] <= so) continue;   // no step is free
        const t = tower[n], g = plot[n], slant = dx !== 0 && dz !== 0;
        const own = t !== 0 && (t === t1 || t === t2 || (many && under.has(t)));
        const length = (slant ? 1.414 : 1) + (k === 0 ? 0 : k === 1 || k === -1 ? COST.turn : COST.sharp);
        let step = stepOver(n, net, length, own, slant ? j * W + ni : -1, nj * W + i);
        if (g !== 0 && g !== g1 && g !== g2) step += COST.foreign;
        const total = so + step;
        if (stamp[m] === turn && cost[m] <= total) continue;
        stamp[m] = turn; cost[m] = total; from[m] = s;
        heap.push(m, total + left(ni, nj));
      }
    }
    return [a, b];
  };
}

/**
 * Who uses each cell of a grid: taken and given back, so that a net can be taken up.
 * @param {ReturnType<typeof boardGrid>} grid
 */
function claims({ W, H, tower, used, near }) {
  /** @type {Map<number, number[]>} */ const more = new Map();   // the other nets of a cell, after the one of `used`
  const inside = (/** @type {number} */ c) => c >= 0 && c < W * H;
  const take = (/** @type {number} */ c, /** @type {number} */ net) => {
    if (!inside(c)) return;
    if (used[c]) more.set(c, [...(more.get(c) || []), used[c]]);
    used[c] = net;
  };
  const give = (/** @type {number} */ c, /** @type {number} */ net) => {
    if (!inside(c)) return;
    const others = more.get(c) || [];
    if (used[c] === net) { used[c] = others.pop() || 0; return; }
    const at = others.lastIndexOf(net);
    if (at >= 0) others.splice(at, 1);
  };
  const around = (/** @type {number} */ c, /** @type {number} */ by) => { for (const [dx, dz] of DIRS) if (inside(c + dz * W + dx)) near[c + dz * W + dx] += by; };
  return {
    /** The cells of a track, but under the towers of its ends. @param {number[]} cells @param {number} net @param {Set<number>} under */
    track(cells, net, under, back = false) {
      for (const c of cells) {
        if (under.has(tower[c])) continue;
        if (back) give(c, net); else take(c, net);
        around(c, back ? -1 : 1);
      }
    },
    /** The cells of a pad and those around it. @param {number} c @param {number} net */
    pad(c, net, back = false) {
      for (const [dx, dz] of [[0, 0], ...DIRS]) (back ? give : take)(c + dz * W + dx, net);
    },
  };
}

/**
 * The nets that can be laid, the shortest first, with what tells whether their ends moved.
 * @param {Tower[]} towers @param {Net[]} nets
 */
function queueOf(towers, nets) {
  const place = new Map(towers.map((t) => [t.id, t]));
  const long = (/** @type {Tower[]} */ e) => Math.max(...e.map((p) => Math.hypot(p.x - e[0].x, p.z - e[0].z)));
  return nets.map((n) => ({ id: n.id, ends: [...new Set(n.ends)].sort().flatMap((id) => { const t = place.get(id); return t ? [t] : []; }) }))
    .filter((n) => n.ends.length > 1)
    .map((n) => ({ ...n, sig: n.ends.map((t) => `${t.id}@${Math.round(t.x)},${Math.round(t.z)}`).join(' ') }))
    .sort((a, b) => long(a.ends) - long(b.ends) || (a.id < b.id ? -1 : 1));
}

/** The corners of a track, its first and last points on the exact ends. @param {number[]} cells @param {At} a @param {At} b @param {(cell: number) => At} at */
function cornersOf(cells, a, b, at) {
  const points = [a];
  for (let i = 1; i < cells.length - 1; i++) if (cells[i] - cells[i - 1] !== cells[i + 1] - cells[i]) points.push(at(cells[i]));
  points.push(b);
  return points;
}

/** @param {number[]} cells @param {Set<number>} had */
function trunkFrom(cells, had) {
  let from = cells.length - 1;
  while (from > 0 && had.has(cells[from - 1]) && had.has(cells[from])) from--;
  return from;
}

/**
 * The router of a city: gives each net its tracks, a few at a time (`lay`), so that a frame never
 * waits for the whole.
 * @param {Tower[]} towers @param {Plot[]} plots @param {Net[]} nets @param {Board} [kept] the last
 *   board: a net whose ends have not moved keeps its tracks
 * @param {{trunk?: number, human?: string, rounds?: number}} [how] `human`: their id among the towers, when they stand on the ground
 */
export function trackRouter(towers, plots, nets, kept = new Map(), { trunk = 0, human, rounds } = {}) {
  const grid = boardGrid(towers, plots), way = wayFinder(grid, trunk), { cellOf, at, plot, used, near } = grid, claim = claims(grid);
  const towerOf = new Map(towers.map((t, i) => [t.id, i + 1])), plotOf = new Map(plots.map((p, i) => [p.repo, i + 1]));
  /** @type {Board} */ const board = new Map();
  const queue = queueOf(towers, nets), netOf = new Map(queue.map((n, i) => [n.id, i + 1]));
  const underOf = (/** @type {Tower} */ t) => towerOf.get(t.id) || -1;

  /** Free spots for the pad of a thread, the nearest to the middle of its ends first. */
  function padsOf(/** @type {Tower[]} */ ends, /** @type {number} */ most) {
    const x = ends.reduce((sum, p) => sum + p.x, 0) / ends.length, z = ends.reduce((sum, p) => sum + p.z, 0) / ends.length;
    /** @type {At[]} */ const out = [];
    for (let k = 0; k < PAD_TRIES && out.length < most; k++) {
      const r = STEP * Math.sqrt(k), c = cellOf({ x: x + Math.cos(k * GOLDEN) * r, z: z + Math.sin(k * GOLDEN) * r }), p = at(c);
      if (used[c] || near[c] || towers.some((t) => Math.hypot(t.x - p.x, t.z - p.z) < t.r + ROOM.pad)) continue;
      if (human !== undefined && Math.hypot(p.x, p.z) < ROOM.human) continue;
      if (out.every((o) => Math.hypot(o.x - p.x, o.z - p.z) > PADS.apart)) out.push(p);
    }
    return out.length ? out : [at(cellOf({ x, z }))];
  }

  /** Takes the cells of a net, or gives them back. */
  function hold(/** @type {Laid} */ laid, /** @type {number} */ net, back = false) {
    const under = new Set(queue[net - 1].ends.map(underOf));
    if (laid.pad) claim.pad(cellOf(laid.pad), net, back);
    for (const cells of laid.cells) claim.track(cells.map(cellOf), net, under, back);
  }

  /** The tracks of the net `net`, from 1, their cells taken; its pad is held already. */
  function connect(/** @type {number} */ net, /** @type {At|null} */ pad) {
    const n = queue[net - 1], far = (/** @type {Tower} */ t) => (pad ? Math.hypot(t.x - pad.x, t.z - pad.z) : 0);
    const legs = pad ? [...n.ends].sort((a, b) => far(a) - far(b)) : [n.ends[0]], ends = new Set(n.ends.map(underOf));
    /** @type {Laid} */ const laid = { sig: n.sig, tracks: [], cells: [], pad };
    for (const a of legs) {
      const b = pad || n.ends[1];
      // towards a pad, only its own ground and the one the pad lies on
      const on = new Set([plotOf.get(a.repo) || 0, pad ? plot[cellOf(pad)] : plotOf.get(n.ends[1].repo) || 0]);
      const cells = way(cellOf(a), cellOf(b), net, pad ? new Set([underOf(a)]) : ends, on);
      claim.track(cells, net, ends);
      const joins = trunk && pad ? trunkFrom(cells, new Set(laid.cells.flat().map(cellOf))) : cells.length - 1;
      laid.tracks.push({ net: n.id, end: a.id, points: cornersOf(cells, a, b, at),
        ...(joins < cells.length - 1 && { drawn: cornersOf(cells.slice(0, joins + 1), a, at(cells[joins]), at) }) });
      laid.cells.push(cells.map(at));
    }
    return laid;
  }

  // what is kept first, then the pads: they are the fixed points of the board
  for (const [i, n] of queue.entries()) {
    const was = kept.get(n.id);
    if (was?.sig === n.sig) { board.set(n.id, was); hold(was, i + 1); }
  }
  /** @type {Map<string, At>} */ const pads = new Map();
  for (const [i, n] of queue.entries()) {
    if (n.ends.length < 3 || board.has(n.id)) continue;
    const [p] = padsOf(n.ends, 1);
    pads.set(n.id, p);
    claim.pad(cellOf(p), i + 1);
  }
  const fresh = queue.filter((n) => !board.has(n.id)).map((n) => n.id);

  /** Other ways for a net, the board free of it. @param {string} id @returns {Generator<Laid>} */
  function* again(id) {
    const net = /** @type {number} */ (netOf.get(id)), was = /** @type {Laid} */ (board.get(id));
    hold(was, net, true);
    for (const pad of was.pad ? [was.pad, ...padsOf(queue[net - 1].ends, PADS.tries)] : [null]) {
      if (pad) claim.pad(cellOf(pad), net);
      const laid = connect(net, pad);
      hold(laid, net, true);
      yield laid;
    }
  }
  const price = (/** @type {Laid} */ laid) => laid.tracks.reduce((sum, t) => sum + lengthOf(t.drawn || t.points) / STEP + (t.points.length - 2) * COST.turn, 0);
  const set = (/** @type {string} */ id, /** @type {Laid} */ laid) => { board.set(id, laid); hold(laid, /** @type {number} */ (netOf.get(id))); };

  /** The rounds that have no place yet find their room among the tracks. True once all have. */
  function round(/** @type {() => boolean} */ enough) {
    for (const { id } of queue) {
      const laid = /** @type {Laid} */ (board.get(id));
      if (laid.pad || laid.spot !== undefined) continue;
      if (enough()) return false;
      laid.spot = clearSpot(laid, board, towers, human);
    }
    return human === undefined || part(board, towers, human, moved, enough);
  }

  /** @type {Set<Laid>} */ const moved = new Set();
  let next = 1, drafted = false;
  /** @type {(() => boolean)|null} */ let reroute = null;
  return {
    board,
    /** How many nets this board lays: the others keep their tracks. */
    fresh: fresh.length,
    /** Whether every net has its tracks and its round: what crosses is still to be laid again. */
    get drafted() { return drafted; },
    /** Lays tracks until `enough` says so. @param {() => boolean} [enough] whether all are laid */
    lay(enough = () => false) {
      for (; next <= queue.length; next++) {
        if (enough()) return false;
        const { id } = queue[next - 1];
        if (!board.has(id)) board.set(id, connect(next, pads.get(id) || null));
      }
      if (!drafted && !round(enough)) return false;
      drafted = true;
      // then those that cross are laid again, and only their rounds move
      if (fresh.length) {
        if (enough()) return false;
        reroute ||= rerouter(board, towers, fresh, { again, set, price, rounds });
        while (!reroute()) if (enough()) return false;
      }
      return round(enough);
    },
  };
}

const hubOf = (/** @type {Laid} */ o) => o.pad || (o.spot === undefined ? null : pointAt(o.tracks[0].points, o.spot));

/**
 * @param {Board} board @param {Tower[]} towers @param {string} human
 * @param {Set<Laid>} moved @param {() => boolean} enough
 */
function part(board, towers, human, moved, enough) {
  for (const laid of board.values()) {
    const at = hubOf(laid);
    if (laid.pad || !at || moved.has(laid)) continue;
    if (![...board.values()].some((o) => { const q = o === laid ? null : hubOf(o); return !!q && Math.hypot(q.x - at.x, q.z - at.z) < 2 * ROUND - 1; })) continue;
    if (enough()) return false;
    moved.add(laid);
    laid.spot = clearSpot(laid, board, towers, human);
  }
  return true;
}

/**
 * The clearest place for the round of a thread of two along its track, as a share of its length:
 * away from towers, from other tracks and rounds, not behind a tower, rather near the middle.
 * @param {Laid} laid @param {Board} board @param {Tower[]} towers
 * @param {string} [human] a thread with them stands near the session, and no two rounds overlap
 */
export function clearSpot(laid, board, towers, human) {
  const [{ points }] = laid.tracks;
  // only what stands around this track counts
  const far = SPOT.room + 2 * ROUND, xs = points.map((p) => p.x), zs = points.map((p) => p.z);
  const x0 = Math.min(...xs) - far, x1 = Math.max(...xs) + far, z0 = Math.min(...zs) - far, z1 = Math.max(...zs) + far;
  const around = (/** @type {At} */ a, /** @type {At} */ b) => Math.max(a.x, b.x) > x0 && Math.min(a.x, b.x) < x1 && Math.max(a.z, b.z) > z0 && Math.min(a.z, b.z) < z1;
  /** @type {At[]} */ const rounds = [];
  /** @type {[At, At][]} */ const lines = [];
  for (const o of board.values()) {
    if (o === laid) continue;
    const hub = hubOf(o);
    if (hub && around(hub, hub)) rounds.push(hub);
    for (const t of o.tracks) for (let i = 1; i < t.points.length; i++) if (around(t.points[i - 1], t.points[i])) lines.push([t.points[i - 1], t.points[i]]);
  }
  const mine = human !== undefined && laid.sig.split(' ').some((s) => s.startsWith(`${human}@`));
  const me = towers.find((t) => t.id === human);
  const want = !mine ? 0.5 : laid.tracks[0].end === human ? 0.82 : 0.18;
  let best = want, most = -Infinity;
  const from = Math.min(SPOT.from, want - 0.1), span = Math.max(SPOT.to, want + 0.1) - from;
  const shares = Array.from({ length: SPOT.tries + 1 }, (_, k) => from + span * k / SPOT.tries);
  if (human !== undefined) for (let k = 0; k <= 4 * SPOT.tries; k++) shares.push(k / (4 * SPOT.tries));
  for (const share of shares) {
    const p = pointAt(points, share);
    let room = SPOT.room, hidden = 0, under = 0;
    for (const t of towers) {
      const clear = Math.hypot(t.x - p.x, t.z - p.z) - t.r - ROUND;
      room = Math.min(room, clear);
      if (human !== undefined) under = Math.max(under, -clear);
      if (Math.abs(t.x - p.x) < t.r && t.z > p.z && t.z - p.z < SPOT.behind) hidden = 1;
    }
    let over = me && !mine && Math.hypot(me.x - p.x, me.z - p.z) < ROOM.human ? 1 : 0;
    for (const q of rounds) {
      const between = Math.hypot(q.x - p.x, q.z - p.z) - 2 * ROUND;
      room = Math.min(room, between);
      if (human !== undefined && between < 0) over = 1;
    }
    for (const [a, b] of lines) room = Math.min(room, distanceToSegment(p.x, p.z, a.x, a.z, b.x, b.z) - ROUND);
    const score = room - hidden * SPOT.room - over * 5000 - (under > 0 ? (under > SPOT.bite ? 6000 : 2000) + under * 100 : 0) - Math.abs(share - want) * (mine ? 60 : 8);
    if (score > most) { most = score; best = share; }
  }
  return best;
}

/** The point of a way at a share of its length. @param {At[]} points @param {number} share */
export const pointAt = (points, share) => { const cut = pieceOf(points, 0, share); return cut[cut.length - 1]; };

/** The length of a way. @param {At[]} points */
export const lengthOf = (points) => points.slice(1).reduce((sum, p, i) => sum + Math.hypot(p.x - points[i].x, p.z - points[i].z), 0);

/**
 * The piece of a way between two shares of its length.
 * @param {At[]} points @param {number} from @param {number} to 0 to 1, after `from`
 */
export function pieceOf(points, from, to) {
  const whole = lengthOf(points), a = Math.max(0, from) * whole, b = Math.min(1, to) * whole;
  /** @type {At[]} */ const out = [];
  let done = 0;
  for (let i = 1; i < points.length; i++) {
    const p = points[i - 1], q = points[i], d = Math.hypot(q.x - p.x, q.z - p.z);
    const cut = (/** @type {number} */ v) => ({ x: p.x + (q.x - p.x) * (v - done) / d, z: p.z + (q.z - p.z) * (v - done) / d });
    if (d > 0 && done + d >= a && done <= b) {
      if (!out.length) out.push(cut(Math.max(a, done)));
      out.push(done + d > b ? cut(b) : q);
    }
    done += d;
  }
  return out;
}

/**
 * The way each participant of a net takes to the point where the thread stands: its pad, or its
 * round on a track between two. By participant, with that point.
 * @param {Laid} laid @param {string[]} ends
 */
export function waysOf(laid, ends) {
  if (laid.pad) return { hub: laid.pad, ways: new Map(laid.tracks.map((t) => [t.end, t.points])) };
  const [track] = laid.tracks, at = laid.spot ?? 0.5, first = pieceOf(track.points, 0, at), second = pieceOf(track.points, at, 1).reverse();
  const other = ends.find((id) => id !== track.end) || '';
  return { hub: first[first.length - 1], ways: new Map([[track.end, first], [other, second]]) };
}

/**
 * The flat triangles of a way, its turns cut square to the bend.
 * @param {At[]} way @param {number} width @param {number} y
 */
export function ribbonOf(way, width, y) {
  if (way.length < 2) return [];
  const heading = way.slice(1).map((b, i) => {
    const a = way[i], d = Math.hypot(b.x - a.x, b.z - a.z) || 1;
    return { x: (b.x - a.x) / d, z: (b.z - a.z) / d };
  });
  const sides = way.map((p, i) => {
    const u = heading[Math.max(0, i - 1)], v = heading[Math.min(heading.length - 1, i)];
    const nx = -(u.z + v.z), nz = u.x + v.x, l = Math.hypot(nx, nz) || 1;
    const k = width / 2 / Math.max(0.5, (nx * -u.z + nz * u.x) / l) / l;
    return [[p.x + nx * k, p.z + nz * k], [p.x - nx * k, p.z - nz * k]];
  });
  return sides.slice(1).flatMap((next, i) => {
    const four = [...sides[i], ...next];
    return [0, 1, 2, 2, 1, 3].flatMap((k) => [four[k][0], y, four[k][1]]);
  });
}

/**
 * The width of a track: between two, what each further one adds, less and less, and the most: two
 * tracks side by side, even at 45 degrees, never touch.
 */
const WIDTH = { two: 2.8, more: 1.9, most: 7 };
/** @param {number} who how many take part in the thread */
export const trackWidth = (who) => Math.min(WIDTH.most, WIDTH.two + WIDTH.more * Math.log(Math.max(1, who - 1)));

const HOUR_MIN = 60;
/**
 * The messages of a thread in the last hour, live or at the replayed slice `cut`.
 * @param {{series?: number[]|null, recent_series?: number[]|null}|null|undefined} thread
 * @param {{bucket_min?: number, recent?: {bucket_min?: number}|null}|null|undefined} w the window read
 * @param {number|null} cut
 */
export function hourMessages(thread, w, cut) {
  const sum = (/** @type {number[]} */ a) => a.reduce((s, v) => s + (Number(v) || 0), 0);
  if (cut === null && thread?.recent_series && w?.recent?.bucket_min) return sum(thread.recent_series.slice(-HOUR_MIN / w.recent.bucket_min));
  if (!thread?.series || !w?.bucket_min) return 0;
  const end = cut === null ? thread.series.length : cut + 1;
  return sum(thread.series.slice(Math.max(0, end - Math.max(1, Math.round(HOUR_MIN / w.bucket_min))), end));
}
