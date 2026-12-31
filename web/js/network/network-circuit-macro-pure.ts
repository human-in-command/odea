import { CIRCUIT_GROUNDS } from './network-circuit-tracks-pure.ts';

export type Project = {repo: string, R: number};
export type InterEdge = {a: string, b: string, w: number};
export type Ground = {repo: string, x: number, z: number, R: number};

const TAU = Math.PI * 2;
const EXACT = 8, ITERATIONS = 20, SWAP_ROUNDS = 6;
const CROSS_COST = 260, ARC_COST = 30;
const SPREAD = 1.5, PLAN_AIR = 56, STEP = 6, TILT = 0.045, TILTS = 69, FACING_TILTS = 0, TILT_COST = 8, SIGHT_COST = 0.5, FEW = 6, FEW_SIGHT_COST = 12, LEVEL = 20, GAIN = 1e-6;
const NEARNESS = 0.3, HUMAN_NEARNESS = 2;

const byText = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

function orderCost(order: Int32Array|number[], edges: [number, number, number][], most: number = Infinity) {
  const count = order.length, seat = new Int32Array(count);
  for (let k = 0; k < count; k++) seat[order[k]] = k;
  let cost = 0;
  for (let e = 0; e < edges.length && cost < most; e++) {
    const [a, b, weight] = edges[e], low = Math.min(seat[a], seat[b]), high = Math.max(seat[a], seat[b]);
    cost += ARC_COST * weight * Math.min(high - low, count - high + low);
    for (let f = e + 1; f < edges.length; f++) {
      const [c, d] = edges[f];
      if (c === a || c === b || d === a || d === b) continue;
      const first = seat[c] > low && seat[c] < high, second = seat[d] > low && seat[d] < high;
      if (first !== second) cost += CROSS_COST;
    }
  }
  return cost;
}

function exactOrder(count: number, edges: [number, number, number][]) {
  const order = Int32Array.from({ length: count }, (_, i) => i), used = new Uint8Array(count);
  let best = Array.from(order), least = Infinity;
  const fill = (k: number) => {
    if (k === count) {
      if (count > 2 && order[1] > order[count - 1]) return;
      const cost = orderCost(order, edges, least);
      if (cost < least) { least = cost; best = Array.from(order); }
      return;
    }
    for (let i = 1; i < count; i++) {
      if (used[i]) continue;
      used[i] = 1; order[k] = i;
      fill(k + 1);
      used[i] = 0;
    }
  };
  fill(1);
  return best;
}

function spectralOrder(count: number, edges: [number, number, number][]) {
  const degree = new Float64Array(count);
  for (const [a, b, weight] of edges) { degree[a] += weight; degree[b] += weight; }
  const shift = 2 * Math.max(1, ...degree);
  let vector = Float64Array.from({ length: count }, (_, i) => i - (count - 1) / 2);
  for (let turn = 0; turn < ITERATIONS; turn++) {
    const next = Float64Array.from(vector, (v, i) => (shift - degree[i]) * v);
    for (const [a, b, weight] of edges) { next[a] += weight * vector[b]; next[b] += weight * vector[a]; }
    const mean = next.reduce((sum, v) => sum + v, 0) / count;
    const length = Math.hypot(...next.map((v) => v - mean)) || 1;
    vector = next.map((v) => (v - mean) / length);
  }
  const order = Array.from({ length: count }, (_, i) => i).sort((a, b) => vector[a] - vector[b] || a - b);
  swapWhileBetter(order, edges);
  const start = order.indexOf(0), turned = [...order.slice(start), ...order.slice(0, start)];
  return turned[1] > turned[count - 1] ? [0, ...turned.slice(1).reverse()] : turned;
}

function swapWhileBetter(order: number[], edges: [number, number, number][]) {
  let least = orderCost(order, edges);
  for (let round = 0, better = true; better && round < SWAP_ROUNDS; round++) {
    better = false;
    for (let i = 0; i < order.length; i++) for (let j = i + 1; j < order.length; j++) {
      [order[i], order[j]] = [order[j], order[i]];
      const cost = orderCost(order, edges);
      if (cost < least) { least = cost; better = true; } else [order[i], order[j]] = [order[j], order[i]];
    }
  }
}

export function bestCircularOrder(count: number, edges: [number, number, number][]): number[] {
  if (count < 3) return Array.from({ length: count }, (_, i) => i);
  const key = `${count} ${edges}`;
  if (lastOrder.key !== key) lastOrder = { key, order: count <= EXACT ? exactOrder(count, edges) : spectralOrder(count, edges) };
  return [...lastOrder.order];
}

let lastOrder: {key: string, order: number[]} = { key: '', order: [] };

function anchored(projects: Project[]) {
  const named = [...projects].sort((a, b) => byText(a.repo, b.repo));
  const [anchor] = [...named].sort((a, b) => b.R - a.R || byText(a.repo, b.repo)).slice(0, 2)
    .sort((a, b) => byText(a.repo, b.repo));
  return anchor ? [anchor, ...named.filter((p) => p !== anchor)] : named;
}

function wantedAngles(projects: Project[], interEdges: InterEdge[], air: number, even: boolean): Map<string, number> {
  const named = anchored(projects), index = new Map(named.map((p, i) => [p.repo, i]));
  const edges = interEdges.flatMap((edge) => {
    const a = index.get(edge.a), b = index.get(edge.b);
    return a === undefined || b === undefined || a === b ? [] : [([Math.min(a, b), Math.max(a, b), edge.w] as [number, number, number])];
  }).sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const order = bestCircularOrder(named.length, edges);
  const widths = named.map((p) => p.R + air / 2);
  // #2717: the two largest face each other across the human, the others share the two arcs between them.
  const big = named.map((_, i) => i).sort((a, b) => named[b].R - named[a].R || byText(named[a].repo, named[b].repo))
    .slice(0, 2).find((i) => i > 0);
  const turned = order.slice(order.indexOf(0)).concat(order.slice(0, order.indexOf(0)));
  const cut = turned.indexOf(big ?? -1);
  const angles: Map<string, number> = new Map();
  const arc = (list: number[], from: number) => {
    const whole = list.reduce((sum, i) => sum + widths[i], 0);
    let before = 0;
    for (const i of list) {
      angles.set(named[i].repo, from + Math.PI * (before + widths[i] / 2) / whole);
      before += widths[i];
    }
  };
  if (named.length) angles.set(named[0].repo, Math.PI);
  if (big === undefined) return angles;
  angles.set(named[big].repo, TAU);
  const upper = turned.slice(1, cut), lower = turned.slice(cut + 1);
  if (even) {
    while (upper.length > lower.length + 1) lower.unshift((upper.pop() as number));
    while (lower.length > upper.length + 1) upper.push((lower.shift() as number));
  }
  arc(upper, Math.PI);
  arc(lower, 0);
  return angles;
}

function firstClear(ux: number, uz: number, wide: number, placed: {x: number, z: number, R: number}[], air: number) {
  let far = 0;
  for (let again = true; again;) {
    again = false;
    for (const p of placed) {
      const need = p.R + wide + air, along = p.x * ux + p.z * uz, half = need * need - (p.x * p.x + p.z * p.z - along * along);
      if (half <= 0 || Math.abs(far - along) >= Math.sqrt(half)) continue;
      far = Math.ceil((along + Math.sqrt(half)) / STEP) * STEP;
      again = true;
    }
  }
  return far;
}

function nearestSpot(wanted: number, wide: number, placed: {x: number, z: number, R: number}[], grounds: Ground[], air: number, tilts: number, sight: number, near: number) {
  let least = Infinity, best = { x: 0, z: 0 };
  const span = (axis: 'x'|'z', at: number) => Math.max(at + wide, ...grounds.map((g) => g[axis] + g.R))
    - Math.min(at - wide, ...grounds.map((g) => g[axis] - g.R));
  for (let k = -tilts; k <= tilts; k++) {
    const angle = wanted + k * TILT, ux = Math.cos(angle), uz = Math.sin(angle);
    const far = firstClear(ux, uz, wide, placed, air);
    const x = ux * far, z = uz * far;
    const hidden = grounds.reduce((sum, g) => (Math.abs(g.z - z) > LEVEL ? sum + Math.max(0, g.R + wide - Math.abs(x - g.x)) : sum), 0);
    const cost = Math.max(span('x', x), SPREAD * span('z', z)) + near * Math.hypot(x, z) + Math.abs(k) * TILT_COST + hidden * sight;
    if (cost < least - GAIN) { least = cost; best = { x, z }; }
  }
  return best;
}

export function placeCircuitMacro(projects: Project[], interEdges: InterEdge[], humanWeights: Map<string, number>, { air = PLAN_AIR }: {air?: number} = {}): Map<string, Ground> {
  const first = placeFrom(projects, wantedAngles(projects, interEdges, air, false), humanWeights, air);
  if (!oneSided(first)) return first;
  const even = placeFrom(projects, wantedAngles(projects, interEdges, air, true), humanWeights, air);
  return oneSided(even) ? first : even;
}

function oneSided(grounds: Map<string, Ground>) {
  const turns = [...grounds.values()].map((g) => Math.atan2(g.z, g.x)).sort((a, b) => a - b);
  return turns.some((turn, i) => (turns[i + 1] ?? turns[0] + TAU) - turn >= Math.PI - 1e-9);
}

const aroundHuman = (air: number) => {
  const { clear, behind } = CIRCUIT_GROUNDS;
  return [{ x: 0, z: -40, R: clear - air / 2 }, { x: 0, z: -280, R: behind }, { x: 0, z: -480, R: behind }];
};

function widestOpening(grounds: Ground[]) {
  const turns = grounds.map((g) => Math.atan2(g.z, g.x)).sort((a, b) => a - b);
  let wanted = Math.PI, widest = 0;
  for (const [i, turn] of turns.entries()) {
    const opening = (turns[i + 1] ?? turns[0] + TAU) - turn;
    if (opening > widest + GAIN) { widest = opening; wanted = turn + opening / 2; }
  }
  return wanted;
}

const GROWN_RADIUS = 135;
const INSIDE = { turns: 48, step: 10, outside: 20 };

function spotWithin(limit: number, facing: number, wide: number, placed: Pick<Ground, 'x'|'z'|'R'>[], air: number) {
  let best: { x: number; z: number } | null = null, least = Infinity;
  for (let k = 0; k < INSIDE.turns; k++) for (let far = 0; far < 2 * limit; far += INSIDE.step) {
    const angle = facing + k / INSIDE.turns * TAU, x = Math.cos(angle) * far, z = Math.sin(angle) * far;
    const cost = INSIDE.outside * Math.max(0, far + wide - limit) + far + wide * (1 - Math.cos(angle - facing));
    if (cost < least - GAIN && placed.every((g) => Math.hypot(g.x - x, g.z - z) >= g.R + wide + air)) { least = cost; best = { x, z }; }
  }
  return best;
}

export function placeBeside(R: number, grounds: Ground[], partners: string[], { air = PLAN_AIR, limit }: {air?: number, limit?: number} = {}): {x: number, z: number} {
  const tied = grounds.filter((g) => partners.includes(g.repo));
  const mean = { x: tied.reduce((sum, g) => sum + g.x, 0), z: tied.reduce((sum, g) => sum + g.z, 0) };
  const facing = Math.hypot(mean.x, mean.z) > 1 ? Math.atan2(mean.z, mean.x) : widestOpening(grounds);
  const sight = grounds.length < FEW ? FEW_SIGHT_COST : SIGHT_COST;
  const roomy = Math.max(R, GROWN_RADIUS), taken = [...aroundHuman(air), ...grounds];
  const open = limit ? spotWithin(limit, facing, roomy, taken, air) : null;
  if (limit && open && Math.hypot(open.x, open.z) + roomy <= limit) return open;
  const inside = limit ? spotWithin(limit, facing, R, taken, air) : null;
  if (inside) return inside;
  return nearestSpot(facing, roomy, taken, grounds, air, TILTS, sight, NEARNESS);
}

function placeFrom(projects: Project[], angles: Map<string, number>, humanWeights: Map<string, number>, air: number): Map<string, Ground> {
  const { plate } = CIRCUIT_GROUNDS;
  const placed = aroundHuman(air);
  const grounds: Ground[] = [];
  const close = (p: Project) => humanWeights.get(p.repo) || 0;
  const facing = new Set([...projects].sort((a, b) => b.R - a.R || byText(a.repo, b.repo)).slice(0, 2));
  const first = (p: Project) => (facing.has(p) ? 1 : 0);
  for (const project of [...projects].sort((a, b) => close(b) - close(a) || first(b) - first(a) || b.R - a.R || byText(a.repo, b.repo))) {
    const wide = Math.max(project.R, plate);
    const at = nearestSpot((angles.get(project.repo) as number), wide, placed, grounds, air,
      facing.has(project) ? FACING_TILTS : TILTS,
      // #2717: a few grounds never hide each other; a crowded view trades some of it for a compact one.
      projects.length <= FEW ? FEW_SIGHT_COST : SIGHT_COST, close(project) ? HUMAN_NEARNESS : NEARNESS);
    placed.push({ ...at, R: wide });
    grounds.push({ repo: project.repo, ...at, R: wide });
  }
  return new Map(grounds.map((g) => [g.repo, { ...g, R: (projects.find((p) => p.repo === g.repo) as Project).R }]));
}
