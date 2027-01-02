import { BLOCK_HEIGHT, circuitRadius } from './network-circuit-size-pure.ts';
import {
  computeBracketBounds,
  findEmptySeatSpot,
} from './network-circuit-crews-geo-pure.ts';
import type {
  ObstacleDisc,
  Point2D,
  ResolvedBracketBounds,
} from './network-circuit-crews-geo-pure.ts';

export type { Point2D, ResolvedBracketBounds };

export const CREW_CACHE_TTL_MS = 30_000;
const MAX_EMPTY_PER_SEAT = 8;
const EMPTY_SEAT_RADIUS = circuitRadius(0);
const EMPTY_SEAT_HEIGHT = BLOCK_HEIGHT;

export interface CrewSeatSpec {
  key: string;
  name: string;
  above: string | null;
  heldBy: number | 'unlimited';
}

export interface CrewSeatedEntry {
  id: number;
  repo?: string | null;
}

export interface CrewRecord {
  crewId: number;
  crewName: string;
  structureId: number;
  structureName: string;
  version: number;
  repositoryId: number | null;
  seats: readonly CrewSeatSpec[];
  seated: Readonly<Record<string, readonly CrewSeatedEntry[]>>;
  holders: Readonly<Record<string, number>>;
}

export interface ProjectIndexEntry {
  id: number;
  canonicalKey: string;
  displayName: string;
  keyAliases: readonly string[];
}

export interface CircuitIslandInput {
  repo: string;
  x: number;
  z: number;
  R: number;
}

export interface CircuitSessionInput {
  nodeId: string;
  sessionId: number;
  repo: string;
  x: number;
  z: number;
  r: number;
  h: number;
  visible: boolean;
}

export interface ResolvedEmptySeat {
  id: string;
  crewId: number;
  seatKey: string;
  seatName: string;
  slotIndex: number;
  x: number;
  z: number;
  r: number;
  h: number;
  aboveKey: string | null;
}

export interface ResolvedLeader {
  id: string;
  crewId: number;
  seatKey: string;
  nodeId: string | null;
  x: number;
  z: number;
  r: number;
  h: number;
  isEmpty: boolean;
}

export interface ResolvedAuthorityLine {
  from: Point2D;
  to: Point2D;
  fromRadius: number;
  toRadius: number;
}

export interface ResolvedCrew {
  crewId: number;
  crewName: string;
  structureName: string;
  repo: string;
  occupiedCount: number;
  totalCount: number;
  bounds: ResolvedBracketBounds;
  badgeAnchor: Point2D;
  leaders: readonly ResolvedLeader[];
  emptySeats: readonly ResolvedEmptySeat[];
  authorityLines: readonly ResolvedAuthorityLine[];
}

export interface CrewOverlayPlan {
  crews: readonly ResolvedCrew[];
}

export interface CrewCacheState {
  fetchedAtMs: number | null;
  dirty: boolean;
  inFlight: boolean;
}

export interface StructureScopeLike {
  threads?: boolean;
  pourtoi?: boolean;
  sessions?: boolean;
  network?: boolean;
  thread?: number | string | null;
  families?: readonly string[] | null;
  only?: readonly number[] | null;
  newMessage?: boolean;
  receiptUpdated?: boolean;
  projectColor?: unknown;
  catchUp?: boolean;
}

export function isStructureRefreshScope(scope: StructureScopeLike | null | undefined): boolean {
  if (!scope) return false;
  if (scope.catchUp) return true;
  if (scope.projectColor) return false;
  if (scope.families && scope.families.length > 0) return false;
  if (scope.only && scope.only.length > 0) return false;
  if (scope.newMessage || scope.receiptUpdated) return false;
  return Boolean(scope.network && scope.threads && scope.thread === '*');
}

export function crewCacheDecision(
  state: CrewCacheState,
  nowMs: number,
  ttlMs = CREW_CACHE_TTL_MS,
): 'fetch' | 'skip' {
  if (state.inFlight) return 'skip';
  if (state.dirty || state.fetchedAtMs === null) return 'fetch';
  return nowMs - state.fetchedAtMs >= ttlMs ? 'fetch' : 'skip';
}

export interface RawSeatLike {
  key: string;
  name: string;
  above?: string | null;
  held_by: number | 'unlimited';
}

export interface RawSeatedSessionLike {
  id: number;
  repo?: string | null;
}

export interface RawCrewLike {
  id: number;
  name: string;
  repository_id?: number | null;
  version: number;
  holders?: Record<string, number> | null;
  seated?: Record<string, readonly RawSeatedSessionLike[] | null> | null;
}

export interface RawStructureDetailLike {
  id: number;
  version: number;
  archived_at?: string | null;
  structure?: {
    name?: string;
    plan?: {
      seats?: readonly RawSeatLike[] | null;
    } | null;
  } | null;
  crews?: readonly RawCrewLike[] | null;
}

export function parseSeatSpecs(rawSeats: readonly RawSeatLike[] | null | undefined): CrewSeatSpec[] {
  if (!Array.isArray(rawSeats)) return [];
  const out: CrewSeatSpec[] = [];
  for (const s of rawSeats) {
    if (!s || typeof s.key !== 'string' || !s.key) continue;
    const heldBy: number | 'unlimited' = s.held_by === 'unlimited'
      ? 'unlimited'
      : Math.max(0, Math.floor(Number(s.held_by) || 0));
    out.push({
      key: s.key,
      name: (typeof s.name === 'string' && s.name.trim()) ? s.name.trim() : s.key,
      above: typeof s.above === 'string' && s.above ? s.above : null,
      heldBy,
    });
  }
  return out;
}

export function extractCrewsFromStructure(
  view: RawStructureDetailLike | null | undefined,
  versionSeats: ReadonlyMap<number, readonly CrewSeatSpec[]> = new Map(),
): CrewRecord[] {
  if (!view || view.archived_at || !Array.isArray(view.crews) || !view.crews.length) return [];
  const defaultSeats = parseSeatSpecs(view.structure?.plan?.seats);
  const structureName = view.structure?.name || '';
  const out: CrewRecord[] = [];
  for (const crew of view.crews) {
    const seats = crew.version !== view.version && versionSeats.has(crew.version)
      ? versionSeats.get(crew.version)!
      : defaultSeats;
    if (!seats.length) continue;
    const seated: Record<string, CrewSeatedEntry[]> = {};
    if (crew.seated) {
      for (const [key, list] of Object.entries(crew.seated)) {
        if (!Array.isArray(list)) continue;
        seated[key] = list
          .filter((entry) => entry && typeof entry.id === 'number')
          .map((entry) => ({ id: entry.id, repo: entry.repo ?? null }));
      }
    }
    const holders: Record<string, number> = {};
    if (crew.holders) {
      for (const [key, count] of Object.entries(crew.holders)) {
        if (typeof count === 'number' && Number.isFinite(count) && count >= 0) holders[key] = count;
      }
    }
    out.push({
      crewId: crew.id,
      crewName: crew.name || structureName,
      structureId: view.id,
      structureName,
      version: crew.version,
      repositoryId: typeof crew.repository_id === 'number' ? crew.repository_id : null,
      seats,
      seated,
      holders,
    });
  }
  return out;
}

function normalizeRepoKey(value: string | null | undefined): string {
  return (value || '').trim().toLowerCase();
}

export function matchCrewRepo(
  crew: CrewRecord,
  sessionRepoById: ReadonlyMap<number, string>,
  projects: readonly ProjectIndexEntry[],
  islandRepos: ReadonlySet<string>,
): string | null {
  const counts = new Map<string, number>();
  for (const entries of Object.values(crew.seated)) {
    for (const entry of entries) {
      const repo = sessionRepoById.get(entry.id);
      if (repo && islandRepos.has(repo)) counts.set(repo, (counts.get(repo) || 0) + 1);
    }
  }
  if (counts.size > 0) {
    let bestRepo: string | null = null;
    let bestCount = -1;
    for (const [repo, count] of counts) {
      if (count > bestCount || (count === bestCount && bestRepo !== null && repo < bestRepo)) {
        bestRepo = repo;
        bestCount = count;
      }
    }
    return bestRepo;
  }
  if (crew.repositoryId === null) return null;
  const project = projects.find((p) => p.id === crew.repositoryId);
  if (!project) return null;
  const candidates = [project.canonicalKey, project.displayName, ...project.keyAliases].filter(Boolean);
  for (const cand of candidates) {
    if (islandRepos.has(cand)) return cand;
  }
  const byLower = new Map<string, string>();
  for (const repo of islandRepos) byLower.set(normalizeRepoKey(repo), repo);
  for (const cand of candidates) {
    const matched = byLower.get(normalizeRepoKey(cand));
    if (matched) return matched;
  }
  return null;
}

export function missingSeatSlots(seat: CrewSeatSpec, seatedCount: number): number {
  const count = Math.max(0, Math.floor(seatedCount));
  if (seat.heldBy === 'unlimited') return count === 0 ? 1 : 0;
  return Math.min(MAX_EMPTY_PER_SEAT, Math.max(0, seat.heldBy - count));
}

interface PlacedSeatTower {
  seatKey: string;
  nodeId: string | null;
  x: number;
  z: number;
  r: number;
  h: number;
  isEmpty: boolean;
}

function seatedCountOf(crew: CrewRecord, seatKey: string): number {
  const entries = crew.seated[seatKey] ?? [];
  return entries.length > 0 ? entries.length : (crew.holders[seatKey] ?? 0);
}

function collectOccupiedSeats(
  crew: CrewRecord,
  sessionById: ReadonlyMap<number, CircuitSessionInput>,
): { towersBySeat: Map<string, PlacedSeatTower[]>; occupiedPoints: Point2D[]; occupiedCount: number; totalCount: number } {
  const towersBySeat = new Map<string, PlacedSeatTower[]>();
  const occupiedPoints: Point2D[] = [];
  let occupiedCount = 0;
  let totalCount = 0;

  for (const seat of crew.seats) {
    const seatedEntries = crew.seated[seat.key] ?? [];
    const seatedCount = seatedCountOf(crew, seat.key);
    occupiedCount += seatedCount;
    totalCount += seat.heldBy === 'unlimited' ? Math.max(1, seatedCount) : seat.heldBy;

    const list: PlacedSeatTower[] = [];
    for (const entry of seatedEntries) {
      const s = sessionById.get(entry.id);
      if (!s) continue;
      list.push({ seatKey: seat.key, nodeId: s.nodeId, x: s.x, z: s.z, r: s.r, h: s.h, isEmpty: false });
      occupiedPoints.push({ x: s.x, z: s.z });
    }
    towersBySeat.set(seat.key, list);
  }
  return { towersBySeat, occupiedPoints, occupiedCount, totalCount };
}

function placeMissingSeats(
  crew: CrewRecord,
  island: CircuitIslandInput,
  obstacles: ObstacleDisc[],
  towersBySeat: Map<string, PlacedSeatTower[]>,
  centroid: Point2D,
): ResolvedEmptySeat[] {
  const emptySeats: ResolvedEmptySeat[] = [];
  const orderedSeats = [...crew.seats].sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0));
  for (const seat of orderedSeats) {
    const missing = missingSeatSlots(seat, seatedCountOf(crew, seat.key));
    if (missing <= 0) continue;

    const parentTowers = seat.above ? towersBySeat.get(seat.above) : undefined;
    const anchor = parentTowers && parentTowers.length ? { x: parentTowers[0].x, z: parentTowers[0].z } : centroid;

    for (let slotIndex = 0; slotIndex < missing; slotIndex++) {
      const spot = findEmptySeatSpot(island, obstacles, anchor, EMPTY_SEAT_RADIUS);
      emptySeats.push({
        id: `crew:${crew.crewId}:empty:${seat.key}:${slotIndex}`,
        crewId: crew.crewId,
        seatKey: seat.key,
        seatName: seat.name,
        slotIndex,
        x: spot.x,
        z: spot.z,
        r: EMPTY_SEAT_RADIUS,
        h: EMPTY_SEAT_HEIGHT,
        aboveKey: seat.above,
      });
      obstacles.push({ x: spot.x, z: spot.z, r: EMPTY_SEAT_RADIUS });
      const list = towersBySeat.get(seat.key) ?? [];
      list.push({
        seatKey: seat.key,
        nodeId: null,
        x: spot.x,
        z: spot.z,
        r: EMPTY_SEAT_RADIUS,
        h: EMPTY_SEAT_HEIGHT,
        isEmpty: true,
      });
      towersBySeat.set(seat.key, list);
    }
  }
  return emptySeats;
}

function buildCrewHierarchy(
  crew: CrewRecord,
  towersBySeat: ReadonlyMap<string, readonly PlacedSeatTower[]>,
): { leaders: ResolvedLeader[]; authorityLines: ResolvedAuthorityLine[] } {
  const leaderKeys = new Set<string>();
  for (const seat of crew.seats) {
    if (seat.above) leaderKeys.add(seat.above);
  }
  const leaders: ResolvedLeader[] = [];
  const authorityLines: ResolvedAuthorityLine[] = [];
  for (const seat of crew.seats) {
    if (!leaderKeys.has(seat.key)) continue;
    const leaderTowers = towersBySeat.get(seat.key) ?? [];
    const directSubs = crew.seats
      .filter((s) => s.above === seat.key)
      .flatMap((s) => towersBySeat.get(s.key) ?? []);

    leaderTowers.forEach((lt, idx) => {
      leaders.push({
        id: `crew:${crew.crewId}:leader:${seat.key}:${lt.nodeId ?? idx}`,
        crewId: crew.crewId,
        seatKey: seat.key,
        nodeId: lt.nodeId,
        x: lt.x,
        z: lt.z,
        r: lt.r,
        h: lt.h,
        isEmpty: lt.isEmpty,
      });
      for (const sub of directSubs) {
        authorityLines.push({
          from: { x: lt.x, z: lt.z },
          to: { x: sub.x, z: sub.z },
          fromRadius: lt.r,
          toRadius: sub.r,
        });
      }
    });
  }
  return { leaders, authorityLines };
}

function resolveSingleCrew(
  crew: CrewRecord,
  repo: string,
  island: CircuitIslandInput,
  obstacles: ObstacleDisc[],
  sessionById: ReadonlyMap<number, CircuitSessionInput>,
): ResolvedCrew | null {
  const { towersBySeat, occupiedPoints, occupiedCount, totalCount } = collectOccupiedSeats(crew, sessionById);
  const centroid: Point2D = occupiedPoints.length
    ? {
      x: occupiedPoints.reduce((sum, p) => sum + p.x, 0) / occupiedPoints.length,
      z: occupiedPoints.reduce((sum, p) => sum + p.z, 0) / occupiedPoints.length,
    }
    : { x: island.x, z: island.z };

  const emptySeats = placeMissingSeats(crew, island, obstacles, towersBySeat, centroid);
  const allMembers: ObstacleDisc[] = [];
  for (const list of towersBySeat.values()) {
    for (const t of list) allMembers.push({ x: t.x, z: t.z, r: t.r });
  }
  if (!allMembers.length) return null;

  const { leaders, authorityLines } = buildCrewHierarchy(crew, towersBySeat);
  const bounds = computeBracketBounds(allMembers);
  const badgeAnchor: Point2D = {
    x: bounds.cx + bounds.rx * Math.cos(bounds.halfSpan),
    z: bounds.cz + bounds.rz * Math.sin(bounds.halfSpan),
  };

  return {
    crewId: crew.crewId,
    crewName: crew.crewName,
    structureName: crew.structureName,
    repo,
    occupiedCount,
    totalCount,
    bounds,
    badgeAnchor,
    leaders,
    emptySeats,
    authorityLines,
  };
}

export function resolveCircuitCrews(
  crews: readonly CrewRecord[],
  islands: readonly CircuitIslandInput[],
  sessions: readonly CircuitSessionInput[],
  projects: readonly ProjectIndexEntry[],
): CrewOverlayPlan {
  if (!crews.length || !islands.length) return { crews: [] };

  const islandByRepo = new Map<string, CircuitIslandInput>();
  for (const island of islands) islandByRepo.set(island.repo, island);
  const islandRepos = new Set(islandByRepo.keys());

  const sessionById = new Map<number, CircuitSessionInput>();
  const sessionRepoById = new Map<number, string>();
  const obstaclesByRepo = new Map<string, ObstacleDisc[]>();
  for (const s of sessions) {
    if (!s.visible || !Number.isFinite(s.x) || !Number.isFinite(s.z)) continue;
    sessionById.set(s.sessionId, s);
    sessionRepoById.set(s.sessionId, s.repo);
    let list = obstaclesByRepo.get(s.repo);
    if (!list) obstaclesByRepo.set(s.repo, list = []);
    list.push({ x: s.x, z: s.z, r: s.r });
  }

  const orderedCrews = [...crews].sort((a, b) => a.crewId - b.crewId);
  const resolvedCrews: ResolvedCrew[] = [];
  for (const crew of orderedCrews) {
    const repo = matchCrewRepo(crew, sessionRepoById, projects, islandRepos);
    if (!repo) continue;
    const island = islandByRepo.get(repo);
    if (!island) continue;
    let obstacles = obstaclesByRepo.get(repo);
    if (!obstacles) obstaclesByRepo.set(repo, obstacles = []);
    const resolved = resolveSingleCrew(crew, repo, island, obstacles, sessionById);
    if (resolved) resolvedCrews.push(resolved);
  }
  return { crews: resolvedCrews };
}
