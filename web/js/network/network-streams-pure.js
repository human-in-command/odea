// @ts-check
/*
 * Odea v2 — network-streams-pure.js: the topology of a repository island: which sessions are launcher roots, transversal bridges or stream members, and where each stream sits in a radial sector. It reads closed properties only (the spawn parent code, the members of each thread): never a role, a tool or a session name.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * @typedef {{ id: number, code?: string|null, spawnParentCode?: string|null }} StreamSession
 * @typedef {{ id: number|string, memberIds: number[] }} StreamThread
 * @typedef {'launcher_root'|'transversal_bridge'|'stream_member'} TopologicalRole
 * @typedef {{ a: number, b: number, w: number }} Tie
 * @typedef {{
 *   roots: number[], bridges: number[], streams: number[][],
 *   roleOf: Map<number, TopologicalRole>, streamIndexOf: Map<number, number>,
 *   ties: Map<string, Tie>,
 * }} Topology
 * @typedef {{ id: string, a0: number, a1: number, members: number[], solo: boolean, side: 'left'|'right' }} Sector
 * @typedef {{ lx: number, lz: number, sectorId: string }} Slot
 */

/** The weight of the tight ties that decide which sessions form a stream. */
const TIGHT = { pair: 1, small: 0.5, wide: 0.08, smallMax: 4 };
/** The tie a spawned session keeps with the session that launched it. */
const SPAWN_TIE = 0.5;
/** The gain under which two communities stay apart. */
const MERGE_EPSILON = 1e-7;

/**
 * @param {number} a
 * @param {number} b
 * @returns {number}
 */
function cmp(a, b) {
  return a < b ? -1 : a > b ? 1 : 0;
}

/**
 * The key of an unordered pair of sessions.
 * @param {number} a
 * @param {number} b
 * @returns {string}
 */
export function pairKey(a, b) {
  return a < b ? a + '|' + b : b + '|' + a;
}

/**
 * @param {Map<string, Tie>} ties
 * @param {number} a
 * @param {number} b
 * @param {number} w
 */
function addTie(ties, a, b, w) {
  if (a === b) return;
  const key = pairKey(a, b);
  const tie = ties.get(key);
  if (tie) tie.w += w;
  else ties.set(key, { a: Math.min(a, b), b: Math.max(a, b), w });
}

/**
 * The tie between two sessions, 0 when they share nothing.
 * @param {Topology} topology
 * @param {number} a
 * @param {number} b
 * @returns {number}
 */
export function tieBetween(topology, a, b) {
  const tie = topology.ties.get(pairKey(a, b));
  return tie ? tie.w : 0;
}

/**
 * The sessions that launched at least two others: the launcher roots. With none, the session that launched the most (at least one) is the root.
 * @param {StreamSession[]} sessions
 * @param {Map<string, StreamSession>} byCode
 * @returns {Set<number>}
 */
function launcherRoots(sessions, byCode) {
  /** @type {Map<number, number>} */
  const children = new Map();
  for (const s of sessions) {
    const parent = s.spawnParentCode ? byCode.get(s.spawnParentCode) : undefined;
    if (parent) children.set(parent.id, (children.get(parent.id) || 0) + 1);
  }
  const roots = new Set([...children].filter(([, n]) => n >= 2).map(([id]) => id));
  if (roots.size) return roots;
  let best = null, bestN = 0;
  for (const s of [...sessions].sort((a, b) => cmp(a.id, b.id))) {
    const n = children.get(s.id) || 0;
    if (n > bestN) { bestN = n; best = s.id; }
  }
  return best === null ? roots : new Set([best]);
}

/**
 * The distinct members of a thread that are on this island.
 * @param {StreamThread} thread
 * @param {Map<number, StreamSession>} byId
 * @returns {number[]}
 */
function membersOf(thread, byId) {
  return [...new Set(thread.memberIds || [])].filter((id) => byId.has(id));
}

/**
 * Merges the communities of the tight ties greedily while the modularity gain stays positive.
 * @param {StreamSession[]} nonRoots
 * @param {Map<string, Tie>} tight
 * @returns {Map<number, number>} session id to community
 */
function communities(nonRoots, tight) {
  const comm = new Map(nonRoots.map((s, i) => [s.id, i]));
  let total = 0;
  /** @type {Map<number, number>} */
  const degree = new Map(nonRoots.map((s) => [s.id, 0]));
  for (const { a, b, w } of tight.values()) {
    total += w;
    degree.set(a, (degree.get(a) || 0) + w);
    degree.set(b, (degree.get(b) || 0) + w);
  }
  if (total <= 1e-9) return comm;
  for (;;) {
    const ids = [...new Set(comm.values())].sort(cmp);
    /** @type {Map<number, number>} */
    const sumDeg = new Map(ids.map((c) => [c, 0]));
    for (const s of nonRoots) {
      const c = /** @type {number} */ (comm.get(s.id));
      sumDeg.set(c, (sumDeg.get(c) || 0) + (degree.get(s.id) || 0));
    }
    // the weight between each pair of communities, in one pass over the ties
    /** @type {Map<string, number>} */
    const between = new Map();
    for (const { a, b, w } of tight.values()) {
      const ca = /** @type {number} */ (comm.get(a)), cb = /** @type {number} */ (comm.get(b));
      if (ca === cb) continue;
      const key = pairKey(ca, cb);
      between.set(key, (between.get(key) || 0) + w);
    }
    let bestGain = MERGE_EPSILON, best = null;
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const eij = between.get(pairKey(ids[i], ids[j])) || 0;
        if (eij <= 0) continue;
        const gain = eij / total - ((sumDeg.get(ids[i]) || 0) * (sumDeg.get(ids[j]) || 0)) / (2 * total * total);
        if (gain > bestGain) { bestGain = gain; best = [ids[i], ids[j]]; }
      }
    }
    if (!best) return comm;
    for (const [id, c] of comm) if (c === best[1]) comm.set(id, best[0]);
  }
}

/**
 * Classifies the sessions of an island into launcher roots, transversal bridges and stream members, from the spawn parent code and the inverse-cardinality affinity of the shared threads (a thread of k members weighs 1/(k-1) between each pair).
 * @param {StreamSession[]} sessions
 * @param {StreamThread[]} threads
 * @returns {Topology}
 */
export function classifyTopology(sessions, threads) {
  const byId = new Map(sessions.map((s) => [s.id, s]));
  const byCode = new Map(sessions.filter((s) => s.code).map((s) => [/** @type {string} */ (s.code), s]));
  const roots = launcherRoots(sessions, byCode);
  const nonRoots = sessions.filter((s) => !roots.has(s.id)).sort((a, b) => cmp(a.id, b.id));

  /** @type {Map<string, Tie>} */
  const ties = new Map();
  /** @type {Map<string, Tie>} */
  const tight = new Map();
  /** @type {Map<number, number>} */
  const pairThreads = new Map(nonRoots.map((s) => [s.id, 0]));
  for (const f of threads) {
    const all = membersOf(f, byId);
    const k = all.length;
    if (k < 2) continue;
    const free = all.filter((id) => !roots.has(id));
    if (k === 2 && free.length === 2) for (const id of free) pairThreads.set(id, (pairThreads.get(id) || 0) + 1);
    const hasRoot = free.length < k;
    const wTight = k === 2 && !hasRoot ? TIGHT.pair : !hasRoot && k <= TIGHT.smallMax ? TIGHT.small / (k - 1) : TIGHT.wide / (k - 1);
    for (let i = 0; i < free.length; i++) {
      for (let j = i + 1; j < free.length; j++) {
        addTie(ties, free[i], free[j], 1 / (k - 1));
        addTie(tight, free[i], free[j], wTight);
      }
    }
  }
  for (const s of nonRoots) {
    const parent = s.spawnParentCode ? byCode.get(s.spawnParentCode) : undefined;
    if (parent && !roots.has(parent.id)) addTie(ties, s.id, parent.id, SPAWN_TIE);
  }

  const comm = communities(nonRoots, tight);
  /** @type {Map<number, number[]>} */
  const groups = new Map();
  for (const s of nonRoots) {
    const c = /** @type {number} */ (comm.get(s.id));
    groups.set(c, [...(groups.get(c) || []), s.id]);
  }
  /** @type {number[][]} */
  const core = [];
  /** @type {number[]} */
  const peripheral = [];
  for (const members of groups.values()) {
    members.sort(cmp);
    if (members.length >= 2 && members.some((id) => (pairThreads.get(id) || 0) >= 1)) core.push(members);
    else peripheral.push(...members);
  }
  core.sort((a, b) => cmp(a[0], b[0]));
  /** @type {Map<number, number>} */
  const streamOf = new Map();
  core.forEach((members, i) => members.forEach((id) => streamOf.set(id, i)));

  const bridges = new Set();
  /** @type {number[]} */
  const solos = [];
  for (const id of peripheral.sort(cmp)) {
    const touched = new Set();
    let reachesRoot = false, inter = 0;
    for (const f of threads) {
      const ms = membersOf(f, byId);
      if (!ms.includes(id)) continue;
      if (ms.length >= 2) inter++;
      for (const other of ms) {
        if (other === id) continue;
        if (roots.has(other)) reachesRoot = true;
        const si = streamOf.get(other);
        if (si !== undefined) touched.add(si);
      }
    }
    // a bridge links two streams, or a stream and the root; a session that speaks only with the
    // root or with others outside any stream links nothing: it is a stream of its own
    if (touched.size >= 2 || (touched.size === 1 && reachesRoot)) bridges.add(id);
    else if (touched.size === 1 && inter >= 1) {
      const target = [...touched][0];
      core[target].push(id);
      core[target].sort(cmp);
      streamOf.set(id, target);
    } else solos.push(id);
  }

  // a member with no pair thread whose threads reach two streams links them: a bridge, not a member
  for (const members of core) {
    for (const id of [...members]) {
      if (members.length <= 2 || (pairThreads.get(id) || 0) > 0) continue;
      const reached = new Set();
      for (const f of threads) {
        const ms = membersOf(f, byId);
        if (!ms.includes(id)) continue;
        for (const other of ms) if (other !== id && streamOf.has(other)) reached.add(streamOf.get(other));
      }
      if (reached.size < 2) continue;
      members.splice(members.indexOf(id), 1);
      streamOf.delete(id);
      bridges.add(id);
    }
  }

  const streams = [...core.map((m) => m.slice()), ...solos.map((id) => [id])];
  /** @type {Map<number, TopologicalRole>} */
  const roleOf = new Map();
  /** @type {Map<number, number>} */
  const streamIndexOf = new Map();
  for (const id of roots) roleOf.set(id, 'launcher_root');
  for (const id of bridges) roleOf.set(id, 'transversal_bridge');
  streams.forEach((members, i) => members.forEach((id) => { roleOf.set(id, 'stream_member'); streamIndexOf.set(id, i); }));
  return { roots: [...roots].sort(cmp), bridges: [...bridges].sort(cmp), streams, roleOf, streamIndexOf, ties };
}

/**
 * The radial sectors of the streams with several sessions, in an order that never flips when a stream grows: the streams seen before keep their rank, the new ones come after by their earliest member. Streams of a single session sit in front, outside the sectors.
 * @param {number[][]} streams
 * @param {number[]} [previousOrder] the earliest member of each stream, as last laid out
 * @returns {{ sectors: Sector[], order: number[] }}
 */
export function radialSectors(streams, previousOrder = []) {
  const indexed = streams.map((members, idx) => ({ idx, members, key: members[0] }));
  const multi = indexed.filter((s) => s.members.length > 1);
  const solo = indexed.filter((s) => s.members.length === 1);
  const rank = (/** @type {{members: number[]}} */ s) => previousOrder.findIndex((k) => s.members.includes(k));
  multi.sort((a, b) => {
    const ra = rank(a), rb = rank(b);
    if (ra !== -1 && rb !== -1) return ra - rb;
    if (ra !== -1) return -1;
    if (rb !== -1) return 1;
    return cmp(a.key, b.key);
  });
  /** @type {Sector[]} */
  const sectors = [];
  const pi = Math.PI;
  if (multi.length === 1) {
    sectors.push({ id: 'stream:' + multi[0].idx, a0: 0.64 * pi, a1: 0.96 * pi, members: multi[0].members, solo: false, side: 'left' });
  } else if (multi.length === 2) {
    sectors.push({ id: 'stream:' + multi[0].idx, a0: 0.62 * pi, a1: 0.98 * pi, members: multi[0].members, solo: false, side: 'left' });
    sectors.push({ id: 'stream:' + multi[1].idx, a0: 0.02 * pi, a1: 0.38 * pi, members: multi[1].members, solo: false, side: 'right' });
  } else if (multi.length > 2) {
    // the gaps take at most a quarter of the arc, so the sectors keep a positive span
    const gap = Math.min(0.16, (0.92 * pi * 0.25) / (multi.length - 1)), span = (0.92 * pi - gap * (multi.length - 1)) / multi.length;
    let cursor = 0.04 * pi;
    for (const s of multi) {
      sectors.push({ id: 'stream:' + s.idx, a0: cursor, a1: cursor + span, members: s.members, solo: false, side: cursor + span / 2 > pi / 2 ? 'left' : 'right' });
      cursor += span + gap;
    }
  }
  solo.forEach((s, i) => {
    const a = 0.46 * pi + (i - (solo.length - 1) / 2) * 0.16;
    sectors.push({ id: 'stream:' + s.idx, a0: a - 0.1, a1: a + 0.1, members: s.members, solo: true, side: a > pi / 2 ? 'left' : 'right' });
  });
  return { sectors, order: multi.map((s) => s.key) };
}

/**
 * The comfortable radius of an island of n sessions, never shrinking below the previous radius so arrivals do not pull it in.
 * @param {number} n
 * @param {number} [previous]
 * @param {number} [minRadius]
 * @returns {number}
 */
export function islandRadius(n, previous = 0, minRadius = 44) {
  const target = Math.max(minRadius, 52 + Math.sqrt(Math.max(1, n)) * 39);
  return Math.max(target, previous || 0);
}

/**
 * The slots of the launcher roots: on the apex, fanned slightly aside the axis of the human sphere.
 * @param {number[]} roots
 * @param {number} radius
 * @returns {Map<number, Slot>}
 */
export function apexSlots(roots, radius) {
  /** @type {Map<number, Slot>} */
  const out = new Map();
  roots.forEach((id, i) => {
    const a = -Math.PI / 2 + (i - (roots.length - 1) / 2) * 0.28 + (roots.length === 1 ? 0.05 : 0);
    out.set(id, { lx: Math.cos(a) * radius * 0.9, lz: Math.sin(a) * radius * 0.9, sectorId: 'apex' });
  });
  return out;
}

/**
 * The slots of the members of one stream sector: the hub (most tied to the stream) near the focal point, the others along the arc, the ones pulled outside the stream on the side of the border.
 * @param {Sector} sector
 * @param {Topology} topology
 * @param {StreamThread[]} threads
 * @param {number} radius
 * @returns {Map<number, Slot>}
 */
export function sectorSlots(sector, topology, threads, radius) {
  /** @type {Map<number, Slot>} */
  const out = new Map();
  const { members } = sector;
  if (sector.solo) {
    const a = (sector.a0 + sector.a1) / 2;
    out.set(members[0], { lx: Math.cos(a) * radius * 0.78, lz: Math.sin(a) * radius * 0.78, sectorId: sector.id });
    return out;
  }
  const inner = new Map(members.map((id) => [id, members.reduce((sum, o) => sum + (o === id ? 0 : tieBetween(topology, id, o)), 0)]));
  const sorted = [...members].sort((a, b) => (inner.get(b) || 0) - (inner.get(a) || 0) || cmp(a, b));
  const hub = sorted[0], outer = sorted.slice(1);
  const mid = (sector.a0 + sector.a1) / 2;
  out.set(hub, { lx: Math.cos(mid) * radius * 0.4, lz: Math.sin(mid) * radius * 0.4, sectorId: sector.id });
  const pull = new Map(outer.map((id) => {
    let ext = 0;
    for (const f of threads) {
      const ms = f.memberIds || [];
      if (ms.includes(id) && ms.some((m) => !members.includes(m))) ext += 1 / Math.max(1, ms.length - 1);
    }
    return [id, ext];
  }));
  outer.sort((a, b) => (sector.side === 'left' ? (pull.get(a) || 0) - (pull.get(b) || 0) : (pull.get(b) || 0) - (pull.get(a) || 0)) || cmp(a, b));
  outer.forEach((id, i) => {
    const t = outer.length === 1 ? 0.5 : i / (outer.length - 1);
    const a = sector.a0 + t * (sector.a1 - sector.a0);
    const rad = outer.length >= 4 && i % 2 === 1 ? radius * 0.85 : radius * 0.77;
    out.set(id, { lx: Math.cos(a) * rad, lz: Math.sin(a) * rad, sectorId: sector.id });
  });
  return out;
}

/**
 * The slots of the transversal bridges: on the dedicated border, on the side of the streams each one is tied to.
 * @param {Topology} topology
 * @param {Map<number, Slot>} placed the slots already given (roots and streams)
 * @param {number} radius
 * @returns {Map<number, Slot>}
 */
export function borderSlots(topology, placed, radius) {
  const entries = topology.bridges.map((id) => {
    let wx = 0, ws = 0;
    for (const [other, slot] of placed) {
      const w = tieBetween(topology, id, other);
      if (w > 0) { wx += slot.lx * w; ws += w; }
    }
    return { id, pullX: ws > 0 ? wx / ws : 0 };
  }).sort((a, b) => a.pullX - b.pullX || cmp(a.id, b.id));
  const west = entries.filter((b, i) => (entries.length === 2 ? i === 0 : b.pullX <= 0));
  const east = entries.filter((b) => !west.includes(b));
  /** @type {Map<number, Slot>} */
  const out = new Map();
  west.forEach((b, i) => {
    const a = -0.82 * Math.PI + i * 0.14;
    out.set(b.id, { lx: Math.cos(a) * radius * 0.76, lz: Math.sin(a) * radius * 0.76, sectorId: 'border-w' });
  });
  east.forEach((b, i) => {
    const a = -0.18 * Math.PI - i * 0.14;
    out.set(b.id, { lx: Math.cos(a) * radius * 0.76, lz: Math.sin(a) * radius * 0.76, sectorId: 'border-e' });
  });
  return out;
}

/**
 * The whole placement of an island: roots on the apex, streams in their sectors, bridges on the border.
 * @param {StreamSession[]} sessions
 * @param {StreamThread[]} threads
 * @param {{ previousOrder?: number[], previousRadius?: number }} [memory]
 * @returns {{ topology: Topology, slots: Map<number, Slot>, sectors: Sector[], order: number[], radius: number }}
 */
export function placeIsland(sessions, threads, memory = {}) {
  const topology = classifyTopology(sessions, threads);
  const radius = islandRadius(sessions.length, memory.previousRadius);
  const { sectors, order } = radialSectors(topology.streams, memory.previousOrder);
  /** @type {Map<number, Slot>} */
  const slots = apexSlots(topology.roots, radius);
  for (const sector of sectors) for (const [id, slot] of sectorSlots(sector, topology, threads, radius)) slots.set(id, slot);
  for (const [id, slot] of borderSlots(topology, slots, radius)) slots.set(id, slot);
  return { topology, slots, sectors, order, radius };
}
