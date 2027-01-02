import { unfilteredPath } from '../core/context-filter-pure.ts';
import { api } from '../core/core.ts';
import type { ReadOptions } from '../core/core-pure.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';
import { graph } from './network-graph.ts';
import {
  CREW_CACHE_TTL_MS,
  crewCacheDecision,
  extractCrewsFromStructure,
  parseSeatSpecs,
} from './network-circuit-crews-pure.ts';
import type {
  CrewCacheState,
  CrewRecord,
  CrewSeatSpec,
  ProjectIndexEntry,
  RawStructureDetailLike,
} from './network-circuit-crews-pure.ts';

export interface CircuitCrewsSnapshot {
  crews: readonly CrewRecord[];
  projects: readonly ProjectIndexEntry[];
  version: number;
}

const cacheState: CrewCacheState = {
  fetchedAtMs: null,
  dirty: true,
  inFlight: false,
};

let snapshot: CircuitCrewsSnapshot = {
  crews: [],
  projects: [],
  version: 0,
};

let snapshotSig = '';
let fetchSeq = 0;

function signatureOf(crews: readonly CrewRecord[], projects: readonly ProjectIndexEntry[]): string {
  const crewPart = crews.map((c) => {
    const seats = c.seats.map((s) => `${s.key}:${s.name}:${s.above ?? ''}:${s.heldBy}`).join(',');
    const seated = Object.entries(c.seated)
      .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
      .map(([k, list]) => `${k}=${list.map((e) => e.id).join(',')}`)
      .join(';');
    const holders = Object.entries(c.holders)
      .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
      .map(([k, n]) => `${k}:${n}`)
      .join(',');
    return `${c.crewId}|${c.version}|${c.repositoryId ?? ''}|${seats}|${seated}|${holders}`;
  }).join('||');
  const projPart = projects.map((p) => `${p.id}:${p.canonicalKey}:${p.displayName}:${p.keyAliases.join(',')}`).join('|');
  return `${crewPart}###${projPart}`;
}

export function currentCircuitCrews(): CircuitCrewsSnapshot {
  return snapshot;
}

export function invalidateCircuitCrews(): void {
  cacheState.dirty = true;
}

async function loadStructureCrews(opts?: ReadOptions): Promise<{ crews: CrewRecord[]; projects: ProjectIndexEntry[] }> {
  const list: Reply<'GET /api/v3/ui/structures'> = await api('GET', '/api/v3/ui/structures', undefined, opts);
  const lines = (list.structures || []).filter((line) => line && !line.archived_at);
  if (!lines.length) return { crews: [], projects: [] };

  const detailsSettled = await Promise.allSettled(
    lines.map(async (line) => {
      const detail: Reply<'GET /api/v3/ui/structures/{structure_id}'> = await api('GET', `/api/v3/ui/structures/${line.id}`, undefined, opts);
      return detail;
    }),
  );

  const details: RawStructureDetailLike[] = [];
  for (const res of detailsSettled) {
    if (res.status !== 'fulfilled' || !res.value || res.value.archived_at) continue;
    if (!res.value.crews || !res.value.crews.length) continue;
    details.push(res.value as unknown as RawStructureDetailLike);
  }
  if (!details.length) return { crews: [], projects: [] };

  const versionRequests: Array<{ structureId: number; version: number }> = [];
  const seenVersions = new Set<string>();
  for (const detail of details) {
    for (const crew of detail.crews || []) {
      if (crew.version === detail.version) continue;
      const key = `${detail.id}:${crew.version}`;
      if (seenVersions.has(key)) continue;
      seenVersions.add(key);
      versionRequests.push({ structureId: detail.id, version: crew.version });
    }
  }

  const versionSeatsByStructure = new Map<number, Map<number, readonly CrewSeatSpec[]>>();
  if (versionRequests.length) {
    const verSettled = await Promise.allSettled(
      versionRequests.map(async ({ structureId, version }) => {
        const ver: Reply<'GET /api/v3/ui/structures/{structure_id}/versions/{number}'> = await api(
          'GET',
          `/api/v3/ui/structures/${structureId}/versions/${version}`,
          undefined,
          opts,
        );
        return { structureId, version, ver };
      }),
    );
    for (const res of verSettled) {
      if (res.status !== 'fulfilled' || !res.value.ver) continue;
      const { structureId, version, ver } = res.value;
      const raw = ver as unknown as RawStructureDetailLike;
      let byVer = versionSeatsByStructure.get(structureId);
      if (!byVer) versionSeatsByStructure.set(structureId, byVer = new Map());
      byVer.set(version, parseSeatSpecs(raw.structure?.plan?.seats));
    }
  }

  const crews: CrewRecord[] = [];
  for (const detail of details) {
    const versionMap = versionSeatsByStructure.get(detail.id) || new Map<number, readonly CrewSeatSpec[]>();
    crews.push(...extractCrewsFromStructure(detail, versionMap));
  }
  if (!crews.length) return { crews: [], projects: [] };

  let projects: ProjectIndexEntry[] = [];
  try {
    const projReply: Reply<'GET /api/v3/ui/projects'> = await api('GET', unfilteredPath('/api/v3/ui/projects'), undefined, opts);
    projects = (projReply.items || []).map((p) => ({
      id: p.id,
      canonicalKey: p.canonical_key || '',
      displayName: p.display_name || '',
      keyAliases: Array.isArray(p.key_aliases) ? p.key_aliases : [],
    }));
  } catch {
    projects = [];
  }
  return { crews, projects };
}

export async function refreshCircuitCrews(opts?: ReadOptions): Promise<void> {
  if (crewCacheDecision(cacheState, Date.now(), CREW_CACHE_TTL_MS) === 'skip') return;
  const seq = ++fetchSeq;
  cacheState.inFlight = true;
  cacheState.dirty = false;
  try {
    const next = await loadStructureCrews(opts);
    if (seq !== fetchSeq) return;
    cacheState.fetchedAtMs = Date.now();
    const sig = signatureOf(next.crews, next.projects);
    if (sig !== snapshotSig) {
      snapshotSig = sig;
      snapshot = {
        crews: next.crews,
        projects: next.projects,
        version: snapshot.version + 1,
      };
      graph.boucle?.reveiller();
    }
  } catch {
    // Keep last valid snapshot if structures endpoint fails or is unreachable.
  } finally {
    cacheState.inFlight = false;
    if (cacheState.dirty && seq === fetchSeq) {
      void refreshCircuitCrews(opts);
    }
  }
}
