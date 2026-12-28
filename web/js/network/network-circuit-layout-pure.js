// @ts-check

import { bestCircularOrder } from './network-circuit-macro-pure.js';
import { circuitRadius } from './network-circuit-size-pure.js';
import { canonicalNets, linesOf } from './network-city-seating-pure.ts';

/**
 * @typedef {{x: number, z: number}} At
 * @typedef {{x: number, z: number, r: number}} Disc
 * @typedef {{id: string, ends: string[]}} Net
 * @typedef {{id: string, chain?: string|null, code?: string|null, handoffCodes?: string[]|null, handoff_codes?: string[]|null,
 *   launcher?: string|null, launcher_code?: string|null, live_launcher_code?: string|null, r?: number}} Member
 * @typedef {{members: Member[], parent: Map<string, string>, children: Map<string, string[]>, roots: string[],
 *   trees: string[][], autonomous: string[]}} Hierarchy
 * @typedef {(id: string) => number} RadiusOf
 * @typedef {{ids: string[], spots: Map<string, At>, R: number}} Unit
 * @typedef {{lists: string[][], arrange: () => Map<string, At>, pockets: Unit[]}} Skeleton
 * @typedef {{beta: number, turn: number, mirror: number}} Facing
 */

export const CIRCUIT_GAP = 38;
export const DISC_PAD = 18;

const TAU = Math.PI * 2;
const LANE = 0.52, SLACK = 1.15, CROWN_MOST = 3;
const CROSSING = 150, TURNS = 18, BEST = 3, PASSES = 6, SPOKES = 24, SHRINKS = 300, CROWDED = 20, NEAR = 12, GAIN = 1e-6;
const BEHIND = 1.25, MANY = 7, ROWS = 4, ROW_STEP = 0.9;

/** @param {Member} m */
const nameOf = (m) => m.chain || m.id;
/** @param {string} a @param {string} b */
const byText = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
/** @param {Member[]} members */
const canonical = (members) => [...members].sort((a, b) => byText(nameOf(a), nameOf(b)) || byText(a.id, b.id));

/** @param {Member[]} members @returns {Hierarchy} */
export function circuitHierarchy(members) {
  const ordered = canonical(members);
  /** @type {Map<string, string>} */ const byCode = new Map();
  for (const m of ordered) {
    for (const code of [m.code, ...(m.handoffCodes || m.handoff_codes || [])]) if (code && !byCode.has(code)) byCode.set(code, m.id);
  }
  /** @type {Map<string, string>} */ const parent = new Map();
  for (const m of ordered) {
    const launcher = m.live_launcher_code || m.launcher_code || m.launcher;
    const lead = launcher ? byCode.get(launcher) : undefined;
    let up = lead;
    while (up && up !== m.id) up = parent.get(up);
    if (lead && !up) parent.set(m.id, lead);
  }
  const children = new Map(ordered.map((m) => [m.id, /** @type {string[]} */ ([])]));
  for (const m of ordered) children.get(parent.get(m.id) || '')?.push(m.id);
  const roots = ordered.flatMap((m) => (parent.has(m.id) ? [] : [m.id]));
  /** @type {(id: string) => string[]} */ const below = (id) => [id, ...(children.get(id) || []).flatMap(below)];
  const trees = roots.filter((id) => children.get(id)?.length).map(below);
  const autonomous = roots.filter((id) => !children.get(id)?.length);
  return { members: ordered, parent, children, roots, trees, autonomous };
}

/** @param {Member[]} members @param {Net[]} nets @returns {Map<string, number>} */
function radiiOf(members, nets) {
  /** @type {Map<string, number>} */ const counts = new Map();
  for (const net of nets) for (const id of new Set(net.ends)) counts.set(id, (counts.get(id) || 0) + 1);
  return new Map(members.map((m) => [m.id, Number.isFinite(m.r) ? /** @type {number} */ (m.r) : circuitRadius(counts.get(m.id) || 0)]));
}

/** @param {Map<string, At>} spots @param {RadiusOf} radius */
const reach = (spots, radius) => [...spots].reduce((most, [id, p]) => Math.max(most, Math.hypot(p.x, p.z) + radius(id)), 0);

/** @param {string[]} ids @param {RadiusOf} radius @param {number} gap */
function crownSpots(ids, radius, gap) {
  if (ids.length < 2) return new Map(ids.map((id) => [id, { x: 0, z: 0 }]));
  const needs = ids.map((id) => 2 * radius(id) + gap), whole = needs.reduce((sum, n) => sum + n, 0);
  const spans = needs.map((n) => TAU * n / whole);
  const ring = Math.max(...needs.map((n, i) => n / (2 * Math.sin(Math.min(spans[i], Math.PI) / 2))));
  let from = Math.PI;
  return new Map(ids.map((id, i) => {
    const mid = from + spans[i] / 2;
    from += spans[i];
    return [id, { x: Math.cos(mid) * ring, z: Math.sin(mid) * ring }];
  }));
}

/**
 * @param {{id: string, mid: number}[]} nodes in angle order @param {number} least @param {number} widest
 * @param {RadiusOf} radius @param {number} gap
 */
function rowsOf(nodes, least, widest, radius, gap) {
  const count = nodes.length, step = ROW_STEP * (2 * widest + gap), radii = nodes.map((n) => radius(n.id));
  let best = { rows: 1, base: Infinity, step };
  for (let rows = 1; rows <= (count < MANY ? 1 : ROWS) && least + (rows - 1) * step < best.base + (best.rows - 1) * step - GAIN; rows++) {
    let base = least;
    for (let i = 0; i < count; i++) for (let k = 1; k <= rows && k < count; k++) {
      const j = (i + k) % count, need = radii[i] + radii[j] + gap;
      const a = i % rows * step, b = j % rows * step, apart = need * need - (a - b) * (a - b);
      if (apart <= 0) continue;
      const product = apart / Math.max(1e-9, 2 * (1 - Math.cos(nodes[j].mid - nodes[i].mid)));
      base = Math.max(base, (Math.sqrt((a - b) * (a - b) + 4 * product) - a - b) / 2);
    }
    if (base + (rows - 1) * step < best.base + (best.rows - 1) * step - GAIN) best = { rows, base, step };
  }
  return best;
}

/** @param {string} root @param {Map<string, string[]>} children @param {RadiusOf} radius @param {number} gap */
function treeSpots(root, children, radius, gap) {
  /** @type {Map<string, number>} */ const weights = new Map();
  const weigh = (/** @type {string} */ id) => {
    const under = (children.get(id) || []).reduce((sum, kid) => sum + weigh(kid), 0);
    const weight = Math.max(2 * radius(id) + gap, under);
    weights.set(id, weight);
    return weight;
  };
  weigh(root);
  /** @type {{id: string, mid: number, span: number}[][]} */ const rings = [];
  const share = (/** @type {string} */ id, /** @type {number} */ from, /** @type {number} */ span, /** @type {number} */ depth) => {
    const kids = children.get(id) || [], whole = kids.reduce((sum, kid) => sum + /** @type {number} */ (weights.get(kid)), 0);
    const used = depth ? Math.min(span, BEHIND * whole / ((depth + 1) * (2 * radius(id) + gap))) : span;
    let at = from + (span - used) / 2;
    for (const kid of kids) {
      const own = used * /** @type {number} */ (weights.get(kid)) / whole;
      (rings[depth] ||= []).push({ id: kid, mid: at + own / 2, span: own });
      share(kid, at, own, depth + 1);
      at += own;
    }
  };
  share(root, LANE / 2, TAU - LANE, 0);
  /** @type {Map<string, At>} */ const spots = new Map();
  let ring = 0, inner = radius(root);
  rings.forEach((nodes, depth) => {
    const widest = Math.max(...nodes.map((n) => radius(n.id)));
    const least = (ring + inner + widest + gap) * (depth ? 1 : SLACK);
    const { rows, base, step } = rowsOf(nodes, least, widest, radius, gap);
    ring = base + (rows - 1) * step;
    inner = widest;
    nodes.forEach((n, i) => spots.set(n.id, { x: Math.cos(n.mid) * (base + i % rows * step), z: Math.sin(n.mid) * (base + i % rows * step) }));
  });
  spots.set(root, { x: 0, z: 0 });
  return spots;
}

/**
 * @param {Map<string, At>} spots @param {RadiusOf} radius
 * @returns {Unit & {x: number, z: number}}
 */
function recenterDisc(spots, radius) {
  const ids = [...spots.keys()], count = ids.length;
  const px = Float64Array.from(spots.values(), (p) => p.x), pz = Float64Array.from(spots.values(), (p) => p.z);
  const around = Float64Array.from(ids, radius);
  let x = px.reduce((sum, v) => sum + v, 0) / (count || 1), z = pz.reduce((sum, v) => sum + v, 0) / (count || 1);
  for (let t = 1; t < SHRINKS && count > 1; t++) {
    let far = -1, toward = 0;
    for (let i = 0; i < count; i++) {
      const dx = px[i] - x, dz = pz[i] - z, d = Math.sqrt(dx * dx + dz * dz) + around[i];
      if (d > far) { far = d; toward = i; }
    }
    x += (px[toward] - x) / (t + 1); z += (pz[toward] - z) / (t + 1);
  }
  const moved = new Map(ids.map((id, i) => [id, { x: px[i] - x + 0, z: pz[i] - z + 0 }]));
  return { ids, spots: moved, R: reach(moved, radius), x, z };
}

/** @param {Map<string, At>} spots @param {RadiusOf} radius @returns {{x: number, z: number, R: number}} */
function middleOf(spots, radius) {
  const { x, z, R } = recenterDisc(spots, radius);
  return { x, z, R };
}

/** @param {string[]} heads @param {Hierarchy} h @param {RadiusOf} radius @param {number} gap */
function peerSpots(heads, h, radius, gap) {
  const trees = heads.map((head) => treeSpots(head, h.children, radius, gap));
  const radii = trees.map((spots) => reach(spots, radius));
  const whole = radii.reduce((sum, r) => sum + 2 * r + gap, 0), spans = radii.map((r) => TAU * (2 * r + gap) / whole);
  const ring = Math.max(...radii.map((r, i) => (r + gap / 2) / Math.sin(Math.min(spans[i], Math.PI) / 2)));
  /** @type {Map<string, At>} */ const out = new Map();
  let from = Math.PI;
  trees.forEach((spots, i) => {
    const mid = from + spans[i] / 2, x = Math.cos(mid) * ring, z = Math.sin(mid) * ring;
    from += spans[i];
    for (const [id, p] of spots) out.set(id, { x: p.x + x, z: p.z + z });
  });
  return out;
}

/** @param {string[][]} trees @param {Net[]} nets */
function orderedHeads(trees, nets) {
  const treeOf = new Map(trees.flatMap((ids, i) => ids.map((id) => /** @type {const} */ ([id, i]))));
  /** @type {Map<string, [number, number, number]>} */ const ties = new Map();
  for (const net of nets) {
    const who = [...new Set(net.ends.flatMap((e) => treeOf.get(e) ?? []))].sort((a, b) => a - b);
    for (let i = 0; i < who.length; i++) for (let j = i + 1; j < who.length; j++) {
      const key = `${who[i]} ${who[j]}`, tie = ties.get(key) || [who[i], who[j], 0];
      tie[2]++;
      ties.set(key, tie);
    }
  }
  return bestCircularOrder(trees.length, [...ties.values()]).map((i) => trees[i][0]);
}

/** @param {Hierarchy} h @param {Net[]} nets @param {RadiusOf} radius @param {number} gap @returns {Skeleton} */
function skeletonOf(h, nets, radius, gap) {
  const all = h.members.map((m) => m.id);
  if (!h.trees.length || all.length <= CROWN_MOST) return { lists: [all], arrange: () => crownSpots(all, radius, gap), pockets: [] };
  const lone = h.autonomous.map((id) => ({ ids: [id], spots: new Map([[id, { x: 0, z: 0 }]]), R: radius(id) }));
  const bySize = [...h.trees].sort((a, b) => b.length - a.length);
  const rest = bySize.slice(1).reduce((sum, t) => sum + t.length, 0);
  const listsOf = (/** @type {string[][]} */ trees) => trees.flat().map((id) => /** @type {string[]} */ (h.children.get(id))).filter((l) => l.length > 1);
  if (bySize[0].length > rest) {
    const [main, ...minor] = bySize;
    const units = minor.map((ids) => recenterDisc(treeSpots(ids[0], h.children, radius, gap), radius));
    return { lists: listsOf([main]), arrange: () => treeSpots(main[0], h.children, radius, gap), pockets: [...units, ...lone] };
  }
  const heads = orderedHeads(h.trees, nets);
  return { lists: [heads, ...listsOf(h.trees)], arrange: () => peerSpots(heads, h, radius, gap), pockets: lone };
}

/** @param {Map<string, At>} local @param {Facing} facing @returns {Map<string, At>} */
function faced(local, { beta, turn, mirror }) {
  const cos = Math.cos(beta + turn), sin = Math.sin(beta + turn);
  return new Map([...local].map(([id, p]) => [id, { x: p.x * cos - p.z * mirror * sin, z: p.x * sin + p.z * mirror * cos }]));
}

/** @param {Disc[]} placed @param {At} wish @param {number} r @param {number} gap */
function tightPocket(placed, wish, r, gap) {
  let block = placed[0];
  const covers = (/** @type {Disc} */ o, /** @type {number} */ x, /** @type {number} */ z) => {
    const need = o.r + r + gap - GAIN;
    return (o.x - x) * (o.x - x) + (o.z - z) * (o.z - z) < need * need;
  };
  const free = (/** @type {number} */ x, /** @type {number} */ z) => {
    if (block && covers(block, x, z)) return false;
    const hit = placed.find((o) => covers(o, x, z));
    block = hit || block;
    return !hit;
  };
  if (free(wish.x, wish.z)) return wish;
  let best = wish, least = Infinity;
  for (const o of placed) for (let k = 0; k < SPOKES && Math.hypot(o.x - wish.x, o.z - wish.z) - o.r - r - gap < least; k++) {
    const x = o.x + Math.cos(k / SPOKES * TAU) * (o.r + r + gap), z = o.z + Math.sin(k / SPOKES * TAU) * (o.r + r + gap);
    const d = Math.hypot(x - wish.x, z - wish.z);
    if (d < least - GAIN && free(x, z)) { least = d; best = { x, z }; }
  }
  return best;
}

/**
 * @param {Map<string, At>} core @param {Unit[]} pockets
 * @param {{nets: Net[], anchors: Map<string, At>, radius: RadiusOf, gap: number, beta: number}} rule
 */
function withPockets(core, pockets, { nets, anchors, radius, gap, beta }) {
  const out = new Map(core), placed = [...core].map(([id, p]) => ({ ...p, r: radius(id) }));
  const matesOf = (/** @type {Unit} */ unit) => nets.filter((n) => n.ends.some((e) => unit.ids.includes(e)))
    .flatMap((n) => n.ends.filter((e) => !unit.ids.includes(e)));
  const middle = core.size ? middleOf(core, radius) : { x: 0, z: 0, R: 0 };
  for (const unit of pockets) {
    const away = middle.R + unit.R + gap;
    // #2717: an outside end gives a side of the disc, never a place hundreds of units away.
    const rim = (/** @type {At|undefined} */ to) => (to
      ? { x: middle.x + to.x * away / (Math.hypot(to.x, to.z) || 1), z: middle.z + to.z * away / (Math.hypot(to.x, to.z) || 1) } : []);
    const mates = matesOf(unit).flatMap((id) => out.get(id) || rim(anchors.get(id)));
    const wish = mates.length
      ? { x: mates.reduce((sum, p) => sum + p.x, 0) / mates.length, z: mates.reduce((sum, p) => sum + p.z, 0) / mates.length }
      : { x: middle.x - Math.cos(beta) * away, z: middle.z - Math.sin(beta) * away };
    const at = tightPocket(placed, wish, unit.R, gap);
    for (const [id, p] of unit.spots) out.set(id, { x: at.x + p.x, z: at.z + p.z });
    placed.push({ ...at, r: unit.R });
  }
  return out;
}

/**
 * @param {Member[]} members @param {Map<string, At>} recorded by name @param {Map<string, At>} target by id
 * @param {RadiusOf} radius @param {boolean} keepAll a replay never takes the place of an absent session
 */
export function holdSeats(members, recorded, target, radius, keepAll, gap = CIRCUIT_GAP) {
  const h = circuitHierarchy(members), small = circuitRadius(0);
  /** @type {Map<string, At>} */ const spots = new Map();
  /** @type {Disc[]} */ const placed = [];
  const put = (/** @type {string} */ id, /** @type {At} */ at) => {
    spots.set(id, at);
    placed.push({ x: at.x, z: at.z, r: radius(id) });
  };
  for (const m of h.members) {
    const at = recorded.get(nameOf(m));
    if (at) put(m.id, at);
  }
  const names = new Set(h.members.map(nameOf)), others = new Map();
  for (const [name, at] of [...recorded].sort((a, b) => byText(a[0], b[0]))) {
    if (names.has(name) || !(keepAll || placed.every((o) => Math.hypot(o.x - at.x, o.z - at.z) >= o.r + small + gap - GAIN))) continue;
    others.set(name, at);
    placed.push({ x: at.x, z: at.z, r: small });
  }
  const middle = { x: 0, z: 0 };
  for (const p of spots.values()) { middle.x += p.x / spots.size; middle.z += p.z / spots.size; }
  /** @type {(id: string) => string[]} */ const below = (id) => [id, ...(h.children.get(id) || []).flatMap(below)];
  for (const id of h.roots.flatMap(below)) {
    if (spots.has(id)) continue;
    const lead = h.parent.get(id), from = lead ? spots.get(lead) : undefined;
    let wish = target.get(id) || { x: 0, z: 0 };
    // #2717: a replay fills the disc, or a project back in numbers stretches to one side.
    if (keepAll && spots.size) {
      const near = from || middle;
      wish = { x: (near.x + middle.x) / 2, z: (near.z + middle.z) / 2 };
    } else if (lead && from) {
      const far = Math.hypot(from.x, from.z), reachOut = radius(lead) + radius(id) + gap;
      wish = { x: from.x * (1 + reachOut / (far || 1)) + (far ? 0 : reachOut), z: from.z * (1 + reachOut / (far || 1)) };
    }
    put(id, tightPocket(placed, wish, radius(id), gap));
  }
  // #2717: the disc is drawn around its towers, which stay where they are.
  const around = middleOf(spots, radius), off = Math.hypot(around.x, around.z) > 1;
  return { spots, others, ...ranksOf(h, spots), center: off ? { x: around.x, z: around.z } : { x: 0, z: 0 },
    R: (off ? around.R : reach(spots, radius)) + DISC_PAD };
}

/** @param {Map<string, At>} spots @param {Map<string, At>} anchors @param {Net[]} nets */
function threadCost(spots, anchors, nets) {
  const lines = linesOf(new Map([...anchors, ...spots]), nets, CROSSING);
  const every = lines.members.map((_, k) => k), whole = () => lines.costOf(every);
  /** @param {Map<string, At>} next */
  const at = (next) => {
    for (const [id, to] of next) {
      const i = lines.index.get(id);
      if (i !== undefined) { lines.px[i] = to.x; lines.pz[i] = to.z; }
    }
    every.forEach(lines.trace);
    return whole();
  };
  /** @param {Map<string, At>} next */
  const tryMove = (next) => {
    /** @type {{i: number, x: number, z: number, to: At}[]} */ const moved = [];
    for (const [id, to] of next) {
      const i = lines.index.get(id);
      if (i !== undefined && Math.hypot(lines.px[i] - to.x, lines.pz[i] - to.z) > GAIN) moved.push({ i, x: lines.px[i], z: lines.pz[i], to });
    }
    const dirty = [...new Set(moved.flatMap((m) => lines.netsOf[m.i]))];
    if (!dirty.length) return false;
    const before = lines.costOf(dirty);
    for (const { i, to } of moved) { lines.px[i] = to.x; lines.pz[i] = to.z; }
    dirty.forEach(lines.trace);
    if (lines.costOf(dirty) < before - GAIN) return true;
    for (const { i, x, z } of moved) { lines.px[i] = x; lines.pz[i] = z; }
    dirty.forEach(lines.trace);
    return false;
  };
  return { at, tryMove };
}

function orient(/** @type {Skeleton} */ skeleton, /** @type {Parameters<typeof withPockets>[2]} */ rule) {
  const { nets, anchors, beta } = rule, local = skeleton.arrange(), first = { beta, turn: 0, mirror: 1 };
  if (!nets.length) return first;
  const facings = [first];
  for (let k = 0; k < TURNS; k++) for (const mirror of [1, -1]) facings.push({ beta, turn: k / TURNS * TAU, mirror });
  const cost = threadCost(faced(local, first), anchors, nets);
  const scored = facings.map((facing, order) => ({ facing, order, cost: cost.at(faced(local, facing)) }))
    .sort((a, b) => (Math.abs(a.cost - b.cost) > GAIN ? a.cost - b.cost : a.order - b.order));
  if (!skeleton.pockets.length) return scored[0].facing;
  const placed = scored.slice(0, BEST).map(({ facing }) => ({ facing, spots: withPockets(faced(local, facing), skeleton.pockets, rule) }));
  const full = threadCost(placed[0].spots, anchors, nets);
  let best = scored[0].facing, least = Infinity;
  for (const { facing, spots } of placed) {
    const cost = full.at(spots);
    if (cost < least - GAIN) { least = cost; best = facing; }
  }
  return best;
}

function barycenter(/** @type {Skeleton} */ skeleton, /** @type {Facing} */ facing, /** @type {Hierarchy} */ h,
  /** @type {Parameters<typeof withPockets>[2]} */ { nets, anchors }, /** @type {ReturnType<typeof threadCost>} */ cost) {
  /** @type {(id: string) => string[]} */ const below = (id) => [id, ...(h.children.get(id) || []).flatMap(below)];
  for (const list of skeleton.lists) {
    const spots = faced(skeleton.arrange(), facing);
    const angleOf = (/** @type {string} */ id) => {
      const family = new Set(below(id));
      const mates = nets.filter((n) => n.ends.some((e) => family.has(e)))
        .flatMap((n) => n.ends.filter((e) => !family.has(e)).flatMap((e) => spots.get(e) || anchors.get(e) || []));
      const at = mates.length
        ? { x: mates.reduce((sum, p) => sum + p.x, 0) / mates.length, z: mates.reduce((sum, p) => sum + p.z, 0) / mates.length }
        : /** @type {At} */ (spots.get(id));
      return ((facing.mirror * (Math.atan2(at.z, at.x) - facing.beta - facing.turn)) % TAU + TAU) % TAU;
    };
    const was = [...list], angles = new Map(list.map((id) => [id, angleOf(id)]));
    list.sort((a, b) => /** @type {number} */ (angles.get(a)) - /** @type {number} */ (angles.get(b)) || was.indexOf(a) - was.indexOf(b));
    if (!cost.tryMove(faced(skeleton.arrange(), facing))) list.splice(0, list.length, ...was);
  }
}

function swapSiblings(/** @type {Skeleton} */ skeleton, /** @type {Facing} */ facing, /** @type {ReturnType<typeof threadCost>} */ cost,
  /** @type {Hierarchy} */ h, /** @type {RadiusOf} */ radius) {
  let now = faced(skeleton.arrange(), facing);
  const alike = (/** @type {string} */ a, /** @type {string} */ b) =>
    !h.children.get(a)?.length && !h.children.get(b)?.length && radius(a) === radius(b);
  const trade = (/** @type {string[]} */ list, /** @type {number} */ i, /** @type {number} */ j) => {
    const a = list[i], b = list[j];
    [list[i], list[j]] = [b, a];
    // #2717: two alike leaves only exchange their places, no need to lay the family out again.
    const next = alike(a, b) ? new Map([[a, /** @type {At} */ (now.get(b))], [b, /** @type {At} */ (now.get(a))]])
      : faced(skeleton.arrange(), facing);
    if (!cost.tryMove(next)) { [list[i], list[j]] = [a, b]; return false; }
    for (const [id, p] of next) now.set(id, p);
    return true;
  };
  for (let pass = 0, better = true; better && pass < PASSES; pass++) {
    better = false;
    for (const list of skeleton.lists) for (let i = 0; i < list.length; i++) for (let j = i + 1; j < list.length; j++) {
      // #2717: a crowded family lays itself out again for close neighbours only, or the screen freezes.
      if ((list.length <= CROWDED || j - i <= NEAR || alike(list[i], list[j])) && trade(list, i, j)) better = true;
    }
  }
}

/** @param {Hierarchy} h @param {Map<string, At>} seats */
export function ranksOf(h, seats) {
  const ranks = new Map(h.members.map((m) => [m.id, 0]));
  for (const lead of h.parent.values()) ranks.set(lead, 1);
  for (const lead of h.parent.values()) {
    const above = h.parent.get(lead);
    if (above) ranks.set(above, 2);
  }
  const far = (/** @type {string} */ id) => { const p = /** @type {At} */ (seats.get(id)); return Math.hypot(p.x, p.z); };
  const [head] = h.members.map((m) => m.id).sort((a, b) => /** @type {number} */ (ranks.get(b)) - /** @type {number} */ (ranks.get(a))
    || far(a) - far(b));
  return { ranks, headId: head ?? null };
}

/** @param {Member[]} members @param {Net[]} [nets] @param {number} [gap] */
export function estimateProjectRadius(members, nets = [], gap = CIRCUIT_GAP) {
  if (!members.length) return 0;
  const radii = radiiOf(members, nets), radius = (/** @type {string} */ id) => /** @type {number} */ (radii.get(id));
  const skeleton = skeletonOf(circuitHierarchy(members), [], radius, gap);
  const all = withPockets(skeleton.arrange(), skeleton.pockets, { nets: [], anchors: new Map(), radius, gap, beta: 0 });
  const xs = [...all.values()].map((p) => p.x), zs = [...all.values()].map((p) => p.z);
  const x = (Math.min(...xs) + Math.max(...xs)) / 2, z = (Math.min(...zs) + Math.max(...zs)) / 2;
  return [...all].reduce((most, [id, p]) => Math.max(most, Math.hypot(p.x - x, p.z - z) + radius(id)), 0) + DISC_PAD;
}

/**
 * @param {At} center @param {Set<string>} own @param {Net[]} nets
 * @param {(id: string) => At|undefined} elsewhere the place of an outside end
 */
export function externalAnchorsOf(center, own, nets, elsewhere) {
  /** @type {Map<string, At>} */ const anchors = new Map();
  for (const net of nets) {
    if (!net.ends.some((e) => own.has(e))) continue;
    for (const end of net.ends) {
      const at = own.has(end) ? undefined : elsewhere(end);
      if (at) anchors.set(end, { x: at.x - center.x, z: at.z - center.z });
    }
  }
  return anchors;
}

/**
 * @param {Member[]} members @param {Net[]} [nets] @param {Map<string, At>} [externalAnchors]
 * @param {{gap?: number, portal?: At, search?: boolean}} [opts]
 */
export function layoutProjectRadial(members, nets = [], externalAnchors = new Map(), { gap = CIRCUIT_GAP, portal = { x: 0, z: 1 }, search = true } = {}) {
  const h = circuitHierarchy(members), radii = radiiOf(members, nets);
  const radius = (/** @type {string} */ id) => /** @type {number} */ (radii.get(id));
  // #2717: a replay reads a recorded project off its record, only the sizes of its towers are wanted.
  if (!members.length || !search) return { seats: new Map(), R: 0, radii, ranks: new Map(), headId: null };
  const anchors = new Map([...externalAnchors].sort((a, b) => byText(a[0], b[0])));
  const known = new Set([...radii.keys(), ...anchors.keys()]);
  const inside = canonicalNets(nets).map((n) => ({ ...n, ends: n.ends.filter((e) => known.has(e)) }))
    .filter((n) => n.ends.length > 1 && n.ends.some((e) => radii.has(e)));
  const beta = portal.x || portal.z ? Math.atan2(portal.z, portal.x) : Math.PI / 2;
  const rule = { nets: inside, anchors, radius, gap, beta };
  const skeleton = skeletonOf(h, inside, radius, gap);
  const facing = orient(skeleton, rule);
  if (inside.length) {
    const cost = threadCost(faced(skeleton.arrange(), facing), anchors, inside);
    barycenter(skeleton, facing, h, rule, cost);
    swapSiblings(skeleton, facing, cost, h, radius);
  }
  const disc = recenterDisc(withPockets(faced(skeleton.arrange(), facing), skeleton.pockets, rule), radius);
  return { seats: disc.spots, R: disc.R + DISC_PAD, radii, ...ranksOf(h, disc.spots) };
}
