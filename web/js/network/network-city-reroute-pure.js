// @ts-check
/*
 * Odea v2 — network-city-reroute-pure.js: once every track of the city is laid, those that cross
 * the most are taken up and laid again, knowing where all the others run; the new way is kept
 * only when it costs less.
 *
 * Pure logic: neither DOM nor network.
 */

/** What a crossing costs, in steps of the grid: in plain sight, or under a tower. */
const CROSSED = { seen: 14, hidden: 3 };
/** The rounds over the tracks that cross, at most. */
const ROUNDS = 3;

/**
 * @typedef {import('./network-city-tracks-pure.js').At} At
 * @typedef {import('./network-city-tracks-pure.js').Laid} Laid
 * @typedef {import('./network-city-tracks-pure.js').Tower} Tower
 * @typedef {{x0: number, x1: number, z0: number, z1: number, points: At[]}} Run a track with its bounds
 */

const side = (/** @type {At} */ a, /** @type {At} */ b, /** @type {At} */ c) => (b.x - a.x) * (c.z - a.z) - (b.z - a.z) * (c.x - a.x);

/** @param {Laid} laid @returns {Run[]} */
const runsOf = (laid) => laid.tracks.map(({ points: whole, drawn }) => {
  const points = drawn || whole;
  const xs = points.map((p) => p.x), zs = points.map((p) => p.z);
  return { points, x0: Math.min(...xs), x1: Math.max(...xs), z0: Math.min(...zs), z1: Math.max(...zs) };
});

/** What the crossings of two threads cost. @param {Run[]} a @param {Run[]} b @param {Tower[]} towers */
function crossed(a, b, towers) {
  let sum = 0;
  for (const s of a) for (const t of b) {
    if (s.x0 > t.x1 || t.x0 > s.x1 || s.z0 > t.z1 || t.z0 > s.z1) continue;
    for (let i = 1; i < s.points.length; i++) {
      const p = s.points[i - 1], q = s.points[i];
      if (Math.max(p.x, q.x) < t.x0 || Math.min(p.x, q.x) > t.x1 || Math.max(p.z, q.z) < t.z0 || Math.min(p.z, q.z) > t.z1) continue;
      for (let j = 1; j < t.points.length; j++) {
        const u = t.points[j - 1], v = t.points[j], f = side(u, v, p), g = side(u, v, q);
        if (f * g >= -1 || side(p, q, u) * side(p, q, v) >= -1) continue;
        const k = f / (f - g), x = p.x + (q.x - p.x) * k, z = p.z + (q.z - p.z) * k;
        sum += towers.some((o) => (o.x - x) ** 2 + (o.z - z) ** 2 < o.r * o.r) ? CROSSED.hidden : CROSSED.seen;
      }
    }
  }
  return sum;
}

/**
 * Takes up the tracks that cross, the worst first, one net at each `step`.
 * @param {Map<string, Laid>} board @param {Tower[]} towers
 * @param {string[]} free the nets that may move: a track laid before keeps its bed
 * @param {{again: (id: string) => Generator<Laid>, set: (id: string, laid: Laid) => void, price: (laid: Laid) => number, rounds?: number}} hands
 *   `again`: other ways for a net, the board free of it; `set`: lays one of them; `price`: what it
 *   costs by itself
 */
export function rerouter(board, towers, free, { again, set, price, rounds = ROUNDS }) {
  const runs = new Map([...board].map(([id, laid]) => [id, runsOf(laid)]));
  const costOf = (/** @type {string} */ id, /** @type {Run[]} */ own) => {
    let sum = 0;
    for (const [other, run] of runs) if (other !== id) sum += crossed(own, run, towers);
    return sum;
  };
  let round = 0, won = false;
  /** @type {string[]} */ let queue = [];
  const fill = () => {
    queue = free.map((id) => ({ id, cost: costOf(id, runs.get(id) || []) })).filter((n) => n.cost > 0)
      .sort((a, b) => a.cost - b.cost || (a.id < b.id ? 1 : -1)).map((n) => n.id);   // the worst last: taken first
    won = false; round++;
  };
  fill();
  /** One net more; true once nothing is left to gain. */
  return function step() {
    const id = queue.pop();
    if (id === undefined) {
      if (!won || round >= rounds) return true;
      fill();
      return !queue.length;
    }
    const was = /** @type {Laid} */ (board.get(id)), crossing = costOf(id, runs.get(id) || []);
    if (!crossing) return false;
    let best = was, least = price(was) + crossing;
    for (const laid of again(id)) {
      const alone = price(laid);
      if (alone >= least) continue;
      const cost = alone + costOf(id, runsOf(laid));
      if (cost < least - 0.01) { least = cost; best = laid; }
    }
    if (best !== was) won = true;
    set(id, best);
    runs.set(id, runsOf(best));
    return false;
  };
}
