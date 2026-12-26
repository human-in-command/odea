// @ts-check

import { DISTANCE, HOME, HOME_MIN_D, clamp } from './network-forest-camera-pure.js';
import { LAYER_STEP_MS, heightOf, lifeAt } from './network-forest-columns-pure.js';
import { MINUTE_MS } from './network-forest-messages-pure.js';

/** @typedef {'exchanges' | 'open' | 'hover'} ThreadsDisplayMode */
/** @typedef {'handoff' | 'spawn'} BifurcationKind */
/** @typedef {import('./network-forest-columns-pure.js').Life} Life */
/** @typedef {{ x: number, z: number }} Place */
/** @typedef {{ chain: Life[], place: Place }} NeuralColumn */
/** @typedef {{ launcher: string, child: string, startMs: number }} Birth */
/** @typedef {{ subject: string, open: boolean, hasHuman: boolean, openedAtMs: number | null, closedAtMs: number | null }} ThreadMeta */

export const THREADS_MODE_KEY = 'odea_forest_threads_mode_v2';
/** @type {readonly ThreadsDisplayMode[]} */
export const THREAD_MODES = Object.freeze(['exchanges', 'open', 'hover']);
/** @type {ThreadsDisplayMode} */
export const DEFAULT_THREAD_MODE = 'exchanges';

export const BIFURCATION = Object.freeze({
  handoff: /** @type {BifurcationKind} */ ('handoff'),
  spawn: /** @type {BifurcationKind} */ ('spawn'),
});

export const FOREST_STYLE = Object.freeze({
  baseRadius: 5.6,
  swellScale: 64.4,
  swellPower: 1.55,
  restAlpha: 0.24,
  hoverDim: 0.09,
  overexposeBoost: 1.15,
});

export const FOREST_COLUMN_GAP = 168;
export const FOREST_ISLAND_MARGIN = 480;
const ISLAND_CORRIDOR_RATIO = 0.34;
const ISLAND_PACK_SCALE = 0.72;
const CONTEXT_REF_TOKENS = 240000;
const COMPACTION_DROP_TOKENS = 35000;
export const CLEARING_RING_UV = 0.88;
const CLEARING_RING_PAD = 96;
const CLEARING_MIN_RADIUS = 136;
const CLEARING_RING_HALF_WIDTH = 6.5;
export const HUMAN_ORB_CLEARANCE = 280;
export const HUMAN_ORB_LIFT = 12;

/** @param {number} islR @returns {{ ringR: number, planeHalf: number, ringSharp: number }} */
export function clearingLayout(islR) {
  const ringR = Math.max(CLEARING_MIN_RADIUS, (Number(islR) || 0) + CLEARING_RING_PAD);
  const planeHalf = ringR / CLEARING_RING_UV;
  const ringSharp = planeHalf / CLEARING_RING_HALF_WIDTH;
  return { ringR, planeHalf, ringSharp };
}

/** @param {number} islR @returns {number} */
export function clearingRadius(islR) {
  return clearingLayout(islR).ringR;
}

/** @param {{ id: string, x: number, z: number }[]} items @param {number} minGap */
function compactIntraProject(items, minGap) {
  if (items.length < 2 || !(minGap > 0)) return;
  const cx = items.reduce((s, p) => s + p.x, 0) / items.length;
  const cz = items.reduce((s, p) => s + p.z, 0) / items.length;
  const rawR = Math.max(0, ...items.map((p) => Math.hypot(p.x - cx, p.z - cz)));
  const maxSpread = Math.max(minGap * 1.15, Math.sqrt(items.length) * minGap * ISLAND_PACK_SCALE);
  if (!(rawR > maxSpread)) return;
  const k = maxSpread / rawR;
  for (const p of items) {
    p.x = cx + (p.x - cx) * k;
    p.z = cz + (p.z - cz) * k;
  }
}

/** @param {{ id: string, x: number, z: number }[]} items @param {number} minGap */
function relaxIntraProject(items, minGap) {
  if (items.length < 2 || !(minGap > 0)) return;
  for (let iter = 0; iter < 96; iter++) {
    let moved = false;
    for (let i = 0; i < items.length; i++) {
      for (let j = i + 1; j < items.length; j++) {
        const a = items[i], b = items[j];
        let dx = b.x - a.x, dz = b.z - a.z, dist = Math.hypot(dx, dz);
        if (dist >= minGap) continue;
        moved = true;
        if (dist < 1e-4) {
          const ang = ((i * 5 + j * 11) % 24) * (Math.PI / 12);
          dx = Math.cos(ang); dz = Math.sin(ang); dist = 1;
        }
        const half = (minGap - dist + 0.25) * 0.5;
        const ux = dx / dist, uz = dz / dist;
        a.x -= ux * half; a.z -= uz * half;
        b.x += ux * half; b.z += uz * half;
      }
    }
    if (!moved) break;
  }
}

/** @param {Map<string, Place>} places @param {Map<string, string>} repoByRoot @param {{ minColumnGap?: number, islandMargin?: number }} [opts] @returns {Map<string, Place>} */
export function separateProjectIslands(places, repoByRoot, opts = {}) {
  const minGap = opts.minColumnGap ?? FOREST_COLUMN_GAP;
  const margin = opts.islandMargin ?? FOREST_ISLAND_MARGIN;
  /** @type {Map<string, { id: string, x: number, z: number }[]>} */
  const groups = new Map();
  /** @type {Map<string, Place>} */
  const out = new Map();
  for (const [id, p] of places) {
    const repo = repoByRoot.get(id);
    if (!repo) { out.set(id, { x: p.x, z: p.z }); continue; }
    let list = groups.get(repo);
    if (!list) { list = []; groups.set(repo, list); }
    list.push({ id, x: p.x, z: p.z });
  }
  const discs = [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0])).map(([repo, items]) => {
    compactIntraProject(items, minGap);
    relaxIntraProject(items, minGap);
    const cx = items.reduce((s, p) => s + p.x, 0) / items.length;
    const cz = items.reduce((s, p) => s + p.z, 0) / items.length;
    const R = Math.max(40, ...items.map((p) => Math.hypot(p.x - cx, p.z - cz)));
    return { repo, origX: cx, origZ: cz, x: cx, z: cz, R, ringR: clearingRadius(R), items };
  });
  for (let iter = 0; iter < 480; iter++) {
    let moved = false;
    for (let i = 0; i < discs.length; i++) {
      for (let j = i + 1; j < discs.length; j++) {
        const a = discs[i], b = discs[j];
        const gap = Math.max(margin, (a.ringR + b.ringR) * ISLAND_CORRIDOR_RATIO);
        const minDist = a.ringR + b.ringR + gap;
        let dx = b.x - a.x, dz = b.z - a.z, dist = Math.hypot(dx, dz);
        if (dist >= minDist) continue;
        moved = true;
        if (dist < 1e-4) {
          const ang = ((i * 7 + j * 13) % 24) * (Math.PI / 12);
          dx = Math.cos(ang); dz = Math.sin(ang); dist = 1;
        }
        const push = minDist - dist + 0.5;
        const wA = b.ringR / (a.ringR + b.ringR), wB = a.ringR / (a.ringR + b.ringR);
        const ux = dx / dist, uz = dz / dist;
        a.x -= ux * push * wA; a.z -= uz * push * wA;
        b.x += ux * push * wB; b.z += uz * push * wB;
      }
    }
    if (!moved) break;
  }
  if (discs.length === 0) return out;
  let minX = Infinity, maxX = -Infinity, minZ = Infinity, maxZ = -Infinity;
  for (const d of discs) {
    minX = Math.min(minX, d.x - d.ringR); maxX = Math.max(maxX, d.x + d.ringR);
    minZ = Math.min(minZ, d.z - d.ringR); maxZ = Math.max(maxZ, d.z + d.ringR);
  }
  const offX = (minX + maxX) * 0.5, offZ = (minZ + maxZ) * 0.5;
  for (const d of discs) {
    const tx = d.x - d.origX - offX, tz = d.z - d.origZ - offZ;
    for (const p of d.items) out.set(p.id, { x: p.x + tx, z: p.z + tz });
  }
  return out;
}

/** @param {{ x: number, z: number, R: number }[]} islands @returns {Place} */
export function humanPlaceOf(islands) {
  if (!islands || islands.length === 0) return { x: 0, z: 0 };
  const discs = islands.map((i) => ({ x: i.x, z: i.z, r: Math.max(clearingLayout(i.R).planeHalf, clearingRadius(i.R)) + HUMAN_ORB_CLEARANCE }));
  const isFree = (/** @type {number} */ x, /** @type {number} */ z) => discs.every((d) => Math.hypot(x - d.x, z - d.z) >= d.r);
  if (isFree(0, 0)) return { x: 0, z: 0 };
  /** @type {Place | null} */
  let best = null;
  let bestScore = Infinity;
  const radii = [180, 320, 480, 660, 860, 1080, 1340, 1640, 1980, 2400, 2900, 3500];
  for (const rad of radii) {
    for (let k = 0; k < 24; k++) {
      const a = (k / 24) * Math.PI * 2;
      const x = Math.cos(a) * rad, z = Math.sin(a) * rad;
      if (!isFree(x, z)) continue;
      const score = rad - (z > 0 ? Math.min(80, z * 0.12) : 0);
      if (score < bestScore) { bestScore = score; best = { x, z }; }
    }
    if (best) return best;
  }
  const maxR = Math.max(0, ...discs.map((d) => Math.hypot(d.x, d.z) + d.r));
  return { x: 0, z: maxR };
}

/** @param {{ x: number, z: number, R: number }[]} islands @param {Iterable<Place>} places @param {Place | null} [extraPlace] @returns {number} */
export function forestSpanOf(islands, places, extraPlace) {
  let maxR = extraPlace ? Math.hypot(extraPlace.x, extraPlace.z) + 120 : 0;
  for (const isl of islands || []) maxR = Math.max(maxR, Math.hypot(isl.x, isl.z) + clearingRadius(isl.R));
  if (maxR > 0) return maxR;
  for (const p of places || []) maxR = Math.max(maxR, Math.hypot(p.x, p.z));
  return maxR;
}

/** @param {number} spanR @returns {number} */
export function forestHomeDistance(spanR) {
  if (!(spanR > 0)) return HOME.d;
  return clamp(spanR * 2.05, HOME_MIN_D, Math.round(DISTANCE.max * 0.80));
}

/** @param {{ el: number, d: number, x?: number, z?: number }} camera @param {number} focusY @param {number} spanR @param {number} homeDistance @returns {{ el: number, d: number, x?: number, z?: number, y: number }} */
export function forestSkyTarget(camera, focusY, spanR, homeDistance) {
  if (camera.el < 60) {
    if (!(spanR > 0)) return { el: 80, d: Math.max(camera.d, 2600), y: focusY };
    const topD = spanR * 3.55;
    return { el: 80, d: clamp(Math.max(camera.d, topD), 2600, DISTANCE.max), x: 0, z: 0, y: focusY };
  }
  const d = homeDistance || HOME.d;
  return { el: HOME.el, d, x: 0, z: 0, y: focusY - Math.min(1100, d * 0.16) };
}

/** @param {unknown} raw @returns {ThreadsDisplayMode} */
export function parseThreadsMode(raw) {
  return raw === 'exchanges' || raw === 'open' || raw === 'hover' ? raw : DEFAULT_THREAD_MODE;
}

/** @param {string} text @returns {number} */
export function phaseOfCode(text) {
  let h = 2166136261;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return ((h >>> 0) % 6283) / 1000;
}

/** @typedef {{ root: string, parentRoot: string | null, spawnMs: number | null, children: { childRoot: string, spawnMs: number }[], handoffs: { fromCode: string, toCode: string, atMs: number }[] }} LineageNode */

/** @param {Life[][]} chains @param {Birth[]} births @returns {{ byRoot: Map<string, LineageNode>, births: Birth[] }} */
export function buildGenealogy(chains, births) {
  /** @type {Map<string, LineageNode>} */
  const byRoot = new Map();
  for (const chain of chains) {
    if (!chain.length) continue;
    const root = chain[0].code;
    /** @type {{ fromCode: string, toCode: string, atMs: number }[]} */
    const handoffs = [];
    for (let i = 0; i + 1 < chain.length; i++) {
      handoffs.push({ fromCode: chain[i].code, toCode: chain[i + 1].code, atMs: chain[i + 1].startMs });
    }
    byRoot.set(root, { root, parentRoot: null, spawnMs: null, children: [], handoffs });
  }
  /** @type {Birth[]} */
  const validBirths = [];
  for (const b of births) {
    const parent = byRoot.get(b.launcher);
    const child = byRoot.get(b.child);
    if (!parent || !child || b.launcher === b.child) continue;
    child.parentRoot = b.launcher;
    child.spawnMs = b.startMs;
    parent.children.push({ childRoot: b.child, spawnMs: b.startMs });
    validBirths.push(b);
  }
  return { byRoot, births: validBirths };
}

/** @param {string} root @param {Map<string, LineageNode>} byRoot @returns {string[]} */
export function ancestorsOf(root, byRoot) {
  /** @type {string[]} */
  const out = [];
  const seen = new Set([root]);
  let cur = byRoot.get(root)?.parentRoot ?? null;
  while (cur && !seen.has(cur)) {
    seen.add(cur);
    out.push(cur);
    cur = byRoot.get(cur)?.parentRoot ?? null;
  }
  return out;
}

/** @param {string} root @param {Map<string, LineageNode>} byRoot @returns {string[]} */
export function descendantsOf(root, byRoot) {
  /** @type {string[]} */
  const out = [];
  const seen = new Set([root]);
  const queue = [root];
  while (queue.length > 0) {
    const id = /** @type {string} */ (queue.shift());
    const node = byRoot.get(id);
    if (!node) continue;
    for (const c of node.children) {
      if (seen.has(c.childRoot)) continue;
      seen.add(c.childRoot);
      out.push(c.childRoot);
      queue.push(c.childRoot);
    }
  }
  return out;
}

/** @param {{ thread: number | null, root: string | null }} choice @param {{ thread: number, curves: { atMs: number, people: string[] }[], webs: { y0Ms: number, y1Ms: number, people: string[] }[] }[]} threads @param {Map<string, LineageNode>} byRoot @param {number} atMs @returns {{ people: Map<string, number>, threads: Set<number>, forks: Set<string> }} */
export function neuralFocusLinks(choice, threads, byRoot, atMs) {
  /** @type {Map<string, number>} */
  const people = new Map();
  /** @type {Set<number>} */
  const linkedThreads = new Set();
  /** @type {Set<string>} */
  const forks = new Set();

  if (choice.thread !== null) {
    const t = threads.find((item) => item.thread === choice.thread);
    if (t) {
      linkedThreads.add(t.thread);
      const activeWeb = t.webs.find((w) => atMs >= w.y0Ms && atMs < w.y1Ms);
      const members = activeWeb ? activeWeb.people : [...new Set(t.curves.filter((c) => c.atMs <= atMs).flatMap((c) => c.people))];
      for (const p of members) people.set(p, 1);
      for (const p of members) {
        const par = byRoot.get(p)?.parentRoot;
        if (par && people.has(par)) forks.add(`${par}->${p}`);
      }
    }
    return { people, threads: linkedThreads, forks };
  }

  if (choice.root !== null) {
    const root = choice.root;
    people.set(root, 1);
    let prev = root;
    for (const anc of ancestorsOf(root, byRoot)) {
      people.set(anc, 0.92);
      forks.add(`${anc}->${prev}`);
      prev = anc;
    }
    for (const desc of descendantsOf(root, byRoot)) {
      people.set(desc, 0.92);
      const par = byRoot.get(desc)?.parentRoot;
      if (par) forks.add(`${par}->${desc}`);
    }
    for (const t of threads) {
      const hasOpen = t.webs.some((w) => atMs >= w.y0Ms && atMs < w.y1Ms && w.people.includes(root));
      const matchedCurve = t.curves.some((c) => c.atMs <= atMs && c.people.includes(root));
      if (!hasOpen && !matchedCurve) continue;
      linkedThreads.add(t.thread);
      for (const c of t.curves) {
        if (c.atMs > atMs || !c.people.includes(root)) continue;
        for (const p of c.people) if (!people.has(p)) people.set(p, 0.72);
      }
    }
  }
  return { people, threads: linkedThreads, forks };
}

/** @param {Life} life @param {number} atMs @returns {number | null} */
export function contextFactorAt(life, atMs) {
  const series = life.context;
  if (!Array.isArray(series) || series.length === 0) return null;
  let lo = 0, hi = series.length - 1, found = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (series[mid][0] <= atMs) { found = mid; lo = mid + 1; } else hi = mid - 1;
  }
  if (found < 0) return 0.02;
  const tokens = Math.max(0, Number(series[found][1]) || 0);
  return clamp(tokens / CONTEXT_REF_TOKENS, 0.02, 1.0);
}

/** @param {Life} life @param {number} atMs @param {number} nowMs @returns {number} */
export function activityIntensityAt(life, atMs, nowMs) {
  if (life.hibernatedMs !== null && atMs >= life.hibernatedMs && (life.wokenMs === null || atMs < life.wokenMs)) {
    return 0.06;
  }
  const nearNow = Math.abs(nowMs - atMs) <= 18 * MINUTE_MS && life.endMs > nowMs - MINUTE_MS;
  if (nearNow && life.working) return 0.96;

  if (life.activity.length > 0) {
    const slot = Math.floor(atMs / LAYER_STEP_MS) * LAYER_STEP_MS;
    let best = 0;
    let found = false;
    for (let i = 0; i < life.activity.length; i++) {
      const dt = Math.abs(life.activity[i][0] - slot);
      if (dt <= LAYER_STEP_MS) {
        found = true;
        const w = dt === 0 ? 1 : 0.45;
        best = Math.max(best, life.activity[i][1] * w);
      }
    }
    if (found) {
      const norm = best > 0 ? Math.log(1 + best) / Math.log(1 + 12) : 0;
      return clamp(0.10 + norm * 0.90, 0.08, 1.0);
    }
  }

  const whh = life.sess?.work_half_hours;
  if (Array.isArray(whh) && whh.length > 0) {
    const agoHalfH = Math.floor((nowMs - atMs) / (30 * MINUTE_MS));
    const idx = whh.length - 1 - agoHalfH;
    if (idx >= 0 && idx < whh.length) {
      const v = Number(whh[idx]) || 0;
      return clamp(0.12 + Math.min(1, v / 3) * 0.84, 0.10, 0.96);
    }
  }
  return nearNow ? 0.30 : 0.16;
}

/** @param {number | null} ctxFactor @returns {number} */
export function trunkRadiusAt(ctxFactor) {
  const c = ctxFactor === null ? 0.02 : clamp(ctxFactor, 0, 1);
  return FOREST_STYLE.baseRadius + Math.pow(c, FOREST_STYLE.swellPower) * FOREST_STYLE.swellScale;
}

/** @param {number} threadId @param {Map<number, ThreadMeta> | null | undefined} metaMap @param {Map<number, { opened: number, closed: number }> | null | undefined} openedMap @param {number} atMs @param {number} nowMs @returns {boolean} */
export function isThreadOpenAt(threadId, metaMap, openedMap, atMs, nowMs) {
  const span = openedMap?.get(threadId);
  if (span && Number.isFinite(span.opened)) {
    return atMs >= span.opened - MINUTE_MS && atMs < span.closed;
  }
  const meta = metaMap?.get(threadId);
  if (meta) {
    if (meta.openedAtMs !== null && atMs < meta.openedAtMs - MINUTE_MS) return false;
    if (meta.closedAtMs !== null && atMs >= meta.closedAtMs) return false;
    if (Math.abs(nowMs - atMs) <= 2 * MINUTE_MS) return meta.open;
    return meta.open || meta.closedAtMs === null;
  }
  return false;
}

/** @param {{ thread: number, curves: { human: boolean }[] }} thread @param {Map<number, ThreadMeta> | null | undefined} metaMap @returns {boolean} */
export function isHumanThread(thread, metaMap) {
  if (metaMap?.get(thread.thread)?.hasHuman) return true;
  return thread.curves.some((c) => c.human);
}

/** @typedef {{ parentRoot: string, childRoot: string, parentPlace: Place, childPlace: Place, y: number, atMs: number, rgb: [number, number, number] }} BirthArc */
/** @typedef {{ root: string, col: number, x: number, y: number, z: number, atMs: number, rgb: [number, number, number] }} RelayMarker */

/** @param {number} startMs @param {number} endMs @param {number} spanY @param {{ atMs: number }[]} handoffs @param {Life[]} chain @returns {{ tMs: number, seam: number, beforeSeam: boolean }[]} */
function sampleTrunkTimes(startMs, endMs, spanY, handoffs, chain) {
  const baseCount = clamp(Math.round(16 + spanY / 100), 16, 30);
  /** @type {{ tMs: number, seam: number, beforeSeam: boolean }[]} */
  const pts = [];
  for (let i = 0; i < baseCount; i++) {
    const f = i / (baseCount - 1);
    pts.push({ tMs: startMs + (endMs - startMs) * f, seam: 0, beforeSeam: false });
  }
  for (const h of handoffs) {
    if (h.atMs <= startMs + MINUTE_MS || h.atMs >= endMs - MINUTE_MS) continue;
    pts.push(
      { tMs: Math.max(startMs, h.atMs - 3.2 * MINUTE_MS), seam: 0, beforeSeam: true },
      { tMs: Math.max(startMs, h.atMs - 1.3 * MINUTE_MS), seam: 0, beforeSeam: true },
      { tMs: h.atMs, seam: 1, beforeSeam: false },
      { tMs: Math.min(endMs, h.atMs + 1.3 * MINUTE_MS), seam: 0, beforeSeam: false },
      { tMs: Math.min(endMs, h.atMs + 4.5 * MINUTE_MS), seam: 0, beforeSeam: false },
    );
  }
  for (const life of chain) {
    const ctx = life.context;
    if (!Array.isArray(ctx) || ctx.length < 2) continue;
    for (let i = 1; i < ctx.length; i++) {
      if ((Number(ctx[i - 1][1]) || 0) - (Number(ctx[i][1]) || 0) < COMPACTION_DROP_TOKENS) continue;
      const at = ctx[i][0];
      if (at <= startMs + MINUTE_MS || at >= endMs - MINUTE_MS) continue;
      pts.push({ tMs: Math.max(startMs, at - MINUTE_MS), seam: 0, beforeSeam: true }, { tMs: at, seam: 0, beforeSeam: false });
    }
  }
  pts.sort((a, b) => a.tMs - b.tMs || b.seam - a.seam);
  /** @type {{ tMs: number, seam: number, beforeSeam: boolean }[]} */
  const out = [];
  for (const p of pts) {
    const prev = out[out.length - 1];
    if (prev && Math.abs(p.tMs - prev.tMs) < 12000) {
      if (p.seam > prev.seam) out[out.length - 1] = p;
      continue;
    }
    out.push(p);
  }
  return out;
}

/** @param {{ positions: number[], normals: number[], colors: number[], activities: number[], colIndices: number[], timeYs: number[], seeds: number[], seams: number[], indices: number[] }} out @param {{ x: number, y: number, z: number, act: number, r: number, seam: number }[]} rings @param {[number, number, number]} rgb @param {number} cIdx @param {number} phase @param {number} vOffset @returns {number} */
function appendTrunkRings(out, rings, rgb, cIdx, phase, vOffset) {
  const radialSegs = 12;
  for (let i = 0; i < rings.length; i++) {
    const cur = rings[i];
    for (let j = 0; j < radialSegs; j++) {
      const a = (j / radialSegs) * Math.PI * 2;
      const nx = Math.cos(a), nz = Math.sin(a);
      out.positions.push(cur.x + nx * cur.r, cur.y, cur.z + nz * cur.r);
      out.normals.push(nx, 0, nz);
      out.colors.push(rgb[0], rgb[1], rgb[2]);
      out.activities.push(cur.act);
      out.colIndices.push(cIdx);
      out.timeYs.push(cur.y);
      out.seeds.push(phase);
      out.seams.push(cur.seam);
    }
  }
  for (let i = 0; i < rings.length - 1; i++) {
    for (let j = 0; j < radialSegs; j++) {
      const nj = (j + 1) % radialSegs;
      const a = vOffset + i * radialSegs + j;
      const b = vOffset + i * radialSegs + nj;
      const c = vOffset + (i + 1) * radialSegs + nj;
      const d = vOffset + (i + 1) * radialSegs + j;
      out.indices.push(a, b, c, a, c, d);
    }
  }
  return vOffset + rings.length * radialSegs;
}

/** @param {NeuralColumn[]} columns @param {{ byRoot: Map<string, LineageNode> }} genealogy @param {{ nowMs: number, from: number, rgbOf: (code: string) => [number, number, number] | null, placeOf: (root: string) => Place | undefined }} input */
export function buildNeuralTrunksMesh(columns, genealogy, input) {
  const out = {
    positions: /** @type {number[]} */ ([]),
    normals: /** @type {number[]} */ ([]),
    colors: /** @type {number[]} */ ([]),
    activities: /** @type {number[]} */ ([]),
    colIndices: /** @type {number[]} */ ([]),
    timeYs: /** @type {number[]} */ ([]),
    seeds: /** @type {number[]} */ ([]),
    seams: /** @type {number[]} */ ([]),
    indices: /** @type {number[]} */ ([]),
  };
  /** @type {BirthArc[]} */
  const birthArcs = [];
  /** @type {RelayMarker[]} */
  const relayMarkers = [];

  let vOffset = 0;

  columns.forEach((col, cIdx) => {
    const { chain, place } = col;
    const root = chain[0].code;
    const rgb = input.rgbOf(root);
    if (!rgb) return;
    const startMs = Math.max(chain[0].startMs, input.from);
    const endMs = Math.min(Math.max(...chain.map((l) => l.endMs)), input.nowMs);
    if (endMs <= startMs + 1000) return;

    const gNode = genealogy.byRoot.get(root);
    const parentPlace = gNode?.parentRoot ? input.placeOf(gNode.parentRoot) : undefined;
    const spawnMs = gNode?.spawnMs ?? null;
    if (parentPlace && gNode?.parentRoot && spawnMs !== null && spawnMs >= input.from - 30 * MINUTE_MS && spawnMs <= endMs) {
      birthArcs.push({
        parentRoot: gNode.parentRoot,
        childRoot: root,
        parentPlace,
        childPlace: place,
        y: heightOf(Math.max(spawnMs, input.from), input.nowMs),
        atMs: spawnMs,
        rgb,
      });
    }

    const yBot = heightOf(startMs, input.nowMs);
    const yTop = heightOf(endMs, input.nowMs);
    const spanY = Math.max(12, yTop - yBot);
    const phase = phaseOfCode(root);
    const samples = sampleTrunkTimes(startMs, endMs, spanY, gNode?.handoffs || [], chain);
    const rings = samples.map((s) => {
      const y = heightOf(s.tMs, input.nowMs);
      const queryMs = s.beforeSeam ? Math.max(startMs, s.tMs - 5000) : Math.min(s.tMs, endMs - 1);
      const life = lifeAt(chain, queryMs) || chain[chain.length - 1];
      const ctx = contextFactorAt(life, queryMs);
      const act = activityIntensityAt(life, queryMs, input.nowMs);
      const seamBoost = s.seam > 0.5 ? 1.12 : 1.0;
      const r = trunkRadiusAt(ctx) * seamBoost;
      return { x: place.x, y, z: place.z, act, r, seam: s.seam };
    });

    for (const h of gNode?.handoffs || []) {
      if (h.atMs < startMs || h.atMs > endMs) continue;
      relayMarkers.push({ root, col: cIdx, x: place.x, y: heightOf(h.atMs, input.nowMs), z: place.z, atMs: h.atMs, rgb });
    }
    vOffset = appendTrunkRings(out, rings, rgb, cIdx, phase, vOffset);
  });

  return {
    positions: new Float32Array(out.positions),
    normals: new Float32Array(out.normals),
    colors: new Float32Array(out.colors),
    activities: new Float32Array(out.activities),
    colIndices: new Float32Array(out.colIndices),
    timeYs: new Float32Array(out.timeYs),
    seeds: new Float32Array(out.seeds),
    seams: new Float32Array(out.seams),
    indices: new Uint32Array(out.indices),
    birthArcs,
    relayMarkers,
  };
}
