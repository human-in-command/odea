import { relayBook } from '../sessions/session-relays-pure.ts';

export type StreamSession = { id: number, code?: string|null, spawnParentCode?: string|null, number?: number|null, spawnParentNumber?: number|null };
export type StreamThread = { id: number|string, memberIds: number[] };
export type TopologicalRole = 'launcher_root'|'transversal_bridge'|'stream_member';
export type Tie = { a: number, b: number, w: number };
export type Topology = { roots: number[], bridges: number[], streams: number[][], roleOf: Map<number, TopologicalRole>, streamIndexOf: Map<number, number>, ties: Map<string, Tie>, };
export type Sector = { id: string, a0: number, a1: number, members: number[], solo: boolean, side: 'left'|'right' };
export type Slot = { lx: number, lz: number, sectorId: string };

const TIGHT = { pair: 1, small: 0.5, wide: 0.08, smallMax: 4 };
const SPAWN_TIE = 0.5;
const MERGE_EPSILON = 1e-7;

function cmp(a: number, b: number): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

export function pairKey(a: number, b: number): string {
  return a < b ? a + '|' + b : b + '|' + a;
}

function addTie(ties: Map<string, Tie>, a: number, b: number, w: number) {
  if (a === b) return;
  const key = pairKey(a, b);
  const tie = ties.get(key);
  if (tie) tie.w += w;
  else ties.set(key, { a: Math.min(a, b), b: Math.max(a, b), w });
}

export function tieBetween(topology: Topology, a: number, b: number): number {
  const tie = topology.ties.get(pairKey(a, b));
  return tie ? tie.w : 0;
}

type ParentOf = (session: StreamSession) => StreamSession | undefined;

function launcherRoots(sessions: StreamSession[], parentOf: ParentOf): Set<number> {
    const children: Map<number, number> = new Map();
  for (const s of sessions) {
    const parent = parentOf(s);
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

function membersOf(thread: StreamThread, byId: Map<number, StreamSession>): number[] {
  return [...new Set(thread.memberIds || [])].filter((id) => byId.has(id));
}

function communities(nonRoots: StreamSession[], tight: Map<string, Tie>): Map<number, number> {
  const comm = new Map(nonRoots.map((s, i) => [s.id, i]));
  let total = 0;
    const degree: Map<number, number> = new Map(nonRoots.map((s) => [s.id, 0]));
  for (const { a, b, w } of tight.values()) {
    total += w;
    degree.set(a, (degree.get(a) || 0) + w);
    degree.set(b, (degree.get(b) || 0) + w);
  }
  if (total <= 1e-9) return comm;
  for (;;) {
    const ids = [...new Set(comm.values())].sort(cmp);
        const sumDeg: Map<number, number> = new Map(ids.map((c) => [c, 0]));
    for (const s of nonRoots) {
      const c = (comm.get(s.id) as number);
      sumDeg.set(c, (sumDeg.get(c) || 0) + (degree.get(s.id) || 0));
    }
        const between: Map<string, number> = new Map();
    for (const { a, b, w } of tight.values()) {
      const ca = (comm.get(a) as number), cb = (comm.get(b) as number);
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

export function classifyTopology(sessions: StreamSession[], threads: StreamThread[]): Topology {
  const byId = new Map(sessions.map((s) => [s.id, s]));
  const book = relayBook(sessions, (s) => ({ number: s.number, code: s.code }));
  const parentOf: ParentOf = (s) => (s.spawnParentCode ? book.find(s.spawnParentNumber, s.spawnParentCode) : undefined);
  const roots = launcherRoots(sessions, parentOf);
  const nonRoots = sessions.filter((s) => !roots.has(s.id)).sort((a, b) => cmp(a.id, b.id));

    const ties: Map<string, Tie> = new Map();
    const tight: Map<string, Tie> = new Map();
    const pairThreads: Map<number, number> = new Map(nonRoots.map((s) => [s.id, 0]));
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
    const parent = parentOf(s);
    if (parent && !roots.has(parent.id)) addTie(ties, s.id, parent.id, SPAWN_TIE);
  }

  const comm = communities(nonRoots, tight);
    const groups: Map<number, number[]> = new Map();
  for (const s of nonRoots) {
    const c = (comm.get(s.id) as number);
    groups.set(c, [...(groups.get(c) || []), s.id]);
  }
    const core: number[][] = [];
    const peripheral: number[] = [];
  for (const members of groups.values()) {
    members.sort(cmp);
    if (members.length >= 2 && members.some((id) => (pairThreads.get(id) || 0) >= 1)) core.push(members);
    else peripheral.push(...members);
  }
  core.sort((a, b) => cmp(a[0], b[0]));
    const streamOf: Map<number, number> = new Map();
  core.forEach((members, i) => members.forEach((id) => streamOf.set(id, i)));

  const bridges = new Set<number>();
    const solos: number[] = [];
  for (const id of peripheral.sort(cmp)) {
    const touched = new Set<number>();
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
    // Bridges connect >=2 streams or a stream and a root; isolated peers become solo streams.
    if (touched.size >= 2 || (touched.size === 1 && reachesRoot)) bridges.add(id);
    else if (touched.size === 1 && inter >= 1) {
      const target = [...touched][0];
      core[target].push(id);
      core[target].sort(cmp);
      streamOf.set(id, target);
    } else solos.push(id);
  }

  for (const members of core) {
    for (const id of [...members]) {
      if (members.length <= 2 || (pairThreads.get(id) || 0) > 0) continue;
      const reached = new Set<number>();
      for (const f of threads) {
        const ms = membersOf(f, byId);
        if (!ms.includes(id)) continue;
        for (const other of ms) if (other !== id && streamOf.has(other)) reached.add(streamOf.get(other) as number);
      }
      if (reached.size < 2) continue;
      members.splice(members.indexOf(id), 1);
      streamOf.delete(id);
      bridges.add(id);
    }
  }

  const streams = [...core.map((m) => m.slice()), ...solos.map((id) => [id])];
    const roleOf: Map<number, TopologicalRole> = new Map();
    const streamIndexOf: Map<number, number> = new Map();
  for (const id of roots) roleOf.set(id, 'launcher_root');
  for (const id of bridges) roleOf.set(id, 'transversal_bridge');
  streams.forEach((members, i) => members.forEach((id) => { roleOf.set(id, 'stream_member'); streamIndexOf.set(id, i); }));
  return { roots: [...roots].sort(cmp), bridges: [...bridges].sort(cmp), streams, roleOf, streamIndexOf, ties };
}

export function radialSectors(streams: number[][], previousOrder: number[] = []): { sectors: Sector[], order: number[] } {
  const indexed = streams.map((members, idx) => ({ idx, members, key: members[0] }));
  const multi = indexed.filter((s) => s.members.length > 1);
  const solo = indexed.filter((s) => s.members.length === 1);
  const rank = (s: {members: number[]}) => previousOrder.findIndex((k) => s.members.includes(k));
  multi.sort((a, b) => {
    const ra = rank(a), rb = rank(b);
    if (ra !== -1 && rb !== -1) return ra - rb;
    if (ra !== -1) return -1;
    if (rb !== -1) return 1;
    return cmp(a.key, b.key);
  });
    const sectors: Sector[] = [];
  const pi = Math.PI;
  if (multi.length === 1) {
    sectors.push({ id: 'stream:' + multi[0].idx, a0: 0.64 * pi, a1: 0.96 * pi, members: multi[0].members, solo: false, side: 'left' });
  } else if (multi.length === 2) {
    sectors.push({ id: 'stream:' + multi[0].idx, a0: 0.62 * pi, a1: 0.98 * pi, members: multi[0].members, solo: false, side: 'left' });
    sectors.push({ id: 'stream:' + multi[1].idx, a0: 0.02 * pi, a1: 0.38 * pi, members: multi[1].members, solo: false, side: 'right' });
  } else if (multi.length > 2) {
    // Cap inter-sector gaps at 25% of arc so multi-stream sectors stay positive.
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

export function islandRadius(n: number, previous: number = 0, minRadius: number = 44): number {
  const target = Math.max(minRadius, 52 + Math.sqrt(Math.max(1, n)) * 39);
  return Math.max(target, previous || 0);
}

export function apexSlots(roots: number[], radius: number): Map<number, Slot> {
    const out: Map<number, Slot> = new Map();
  roots.forEach((id, i) => {
    const a = -Math.PI / 2 + (i - (roots.length - 1) / 2) * 0.28 + (roots.length === 1 ? 0.05 : 0);
    out.set(id, { lx: Math.cos(a) * radius * 0.9, lz: Math.sin(a) * radius * 0.9, sectorId: 'apex' });
  });
  return out;
}

export function sectorSlots(sector: Sector, topology: Topology, threads: StreamThread[], radius: number): Map<number, Slot> {
    const out: Map<number, Slot> = new Map();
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

export function borderSlots(topology: Topology, placed: Map<number, Slot>, radius: number): Map<number, Slot> {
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
    const out: Map<number, Slot> = new Map();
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

export function placeIsland(sessions: StreamSession[], threads: StreamThread[], memory: { previousOrder?: number[], previousRadius?: number } = {}): { topology: Topology, slots: Map<number, Slot>, sectors: Sector[], order: number[], radius: number } {
  const topology = classifyTopology(sessions, threads);
  const radius = islandRadius(sessions.length, memory.previousRadius);
  const { sectors, order } = radialSectors(topology.streams, memory.previousOrder);
    const slots: Map<number, Slot> = apexSlots(topology.roots, radius);
  for (const sector of sectors) for (const [id, slot] of sectorSlots(sector, topology, threads, radius)) slots.set(id, slot);
  for (const [id, slot] of borderSlots(topology, slots, radius)) slots.set(id, slot);
  return { topology, slots, sectors, order, radius };
}
