import type {
  Apiv3ProjectListResponse, DomainStructureChangeState, Routes, StructuresStructureChangesJSON, StructuresStructureHistoryJSON, StructuresStructureJSON, StructuresStructureListJSON,
} from '../../../tests/front/types/api.generated.js';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { api } from '../core/core.ts';
import { shownStructure } from './structure-catalog-pure.ts';
import type { StructureLine } from './structure-catalog-pure.ts';
import type { Attention } from './structure-attention-pure.ts';
import type { FiguresDays, StructureFigures } from './structure-figures-pure.ts';
import type { FillReport, InstallCrewBody } from './structure-fill-pure.ts';
import { linkApproval } from './structure-link-pure.ts';
import type { LinkCard, OpenThread } from './structure-link-pure.ts';
import type { Crew, VersionEntry } from './structure-lists-pure.ts';
import type { Flaw } from './structure-problem-pure.ts';
import type { CrewRemovalPreview, RemoveCrewBody } from './structure-removal-pure.ts';
import type { Documents, Plan, Structure, StructureView } from './structure-model-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';

export type { Flaw };
export interface Loaded extends StructureView {
  id: number;
  version: number;
  validated_version?: number;
  archived_at?: string;
  documents: Documents;
  missing?: Flaw;
  request?: { state: DomainStructureChangeState; reason?: string } | undefined;
  attention?: readonly Attention[] | undefined;
  crews: Crew[];
}

export interface ReplaceCrewBody { structure_id: number; version: number; reason?: string; apply_now: boolean }

export interface StructureSource {
  load(): Promise<Loaded | null>;
  list(): Promise<StructureLine[]>;
  create(structure: Structure): Promise<Loaded>;
  save(view: Loaded): Promise<Loaded>;
  validate(view: Loaded): Promise<Loaded>;
  applyWaiting(crew: number): Promise<void>;
  saveLayout(view: Loaded, layout: Required<SheetLayout>): Promise<void>;
  version(id: number, number: number): Promise<Loaded>;
  versions(view: Loaded | number): Promise<VersionEntry[]>;
  figures(id: number, days: FiguresDays): Promise<StructureFigures>;
  repositories(): Promise<Record<number, string>>;
  archive(id: number, reason: string, dissolveOnlyCrew?: boolean): Promise<void>;
  restore(id: number): Promise<void>;
  duplicate(id: number, name: string): Promise<Loaded>;
  archiveReason(id: number): Promise<string>;
  library(): Promise<Pinnable[]>;
  running(): Promise<Running[]>;
  place(crew: number, seat: string, session: number): Promise<void>;
  unseat(crew: number, seat: string, session: number): Promise<void>;
  fillCrew(crew: number): Promise<Loaded & { fill?: FillReport }>;
  installCrew(id: number, install: InstallCrewBody): Promise<Loaded & { fill?: FillReport }>;
  replaceCrew(crew: number, body: ReplaceCrewBody): Promise<Loaded>;
  setCrewDocuments(crew: number, documents: Record<string, number>): Promise<Loaded>;
  removalPreview(crew: number): Promise<CrewRemovalPreview>;
  removeCrew(crew: number, body: RemoveCrewBody): Promise<Loaded>;
  cancelWaiting(crew: number): Promise<Loaded>;
  switchMode(crew: number, mode: 'observe' | 'block'): Promise<Loaded>;
  pauseCrew(crew: number): Promise<Loaded>;
  resumeCrew(crew: number, liftAbsence?: boolean): Promise<Loaded>;
  openThreads(): Promise<OpenThread[]>;
  linkCard(crew: number, key: string, thread: number): Promise<LinkCard>;
  linkThread(crew: number, key: string, card: LinkCard): Promise<void>;
}

export interface Running { id: number; name: string; repo: string; machine: string; state: string }

export interface Pinnable { id: number; title: string }

const ROOT = '/api/v3/ui/structures';
const linkRoute = (crew: number, key: string): string => `/api/v3/ui/crews/${crew}/threads/${encodeURIComponent(key)}/link`;

const asked = ({ state, answer }: NonNullable<StructuresStructureJSON['request']>): Loaded['request'] =>
  ({ state, ...(answer?.reason ? { reason: answer.reason } : {}) });

function read(answer: StructuresStructureJSON & { attention?: Attention[] }): Loaded {
  return {
    ...(answer.attention?.length ? { attention: answer.attention } : {}),
    id: answer.id,
    version: answer.version,
    state: answer.state,
    structure: answer.structure as unknown as Structure,
    documents: answer.documents || {},
    ...(answer.validated_version ? { validated_version: answer.validated_version } : {}),
    ...(answer.archived_at ? { archived_at: answer.archived_at } : {}),
    ...(answer.missing ? { missing: answer.missing } : {}),
    ...(answer.request ? { request: asked(answer.request) } : {}),
    crews: answer.crews || [],
  };
}

function named(plan: Plan, documents: Loaded['documents']): Record<string, number> {
  const keys = new Set([...(plan.threads || []), ...(plan.templates || [])].flatMap((thread) => thread.documents || []));
  return Object.fromEntries(Object.entries(documents).filter(([key]) => keys.has(key)).map(([key, held]) => [key, held.id]));
}

const body = ({ name, purpose, plan }: Structure): Pick<Structure, 'name' | 'purpose' | 'plan'> => ({ name, purpose, plan });

export const source: StructureSource = {
  load: async () => {
    const list: StructuresStructureListJSON = await api('GET', `${ROOT}?archived=true`);
    const shown = shownStructure(list.structures);
    return shown ? read(await api('GET', `${ROOT}/${shown.id}`)) : null;
  },
  list: async () => {
    const answer: StructuresStructureListJSON = await api('GET', `${ROOT}?archived=true`);
    return (answer.structures || []).filter((line) => !line.archived_at);
  },
  create: async (structure) => read(await api('POST', ROOT, body(structure))),
  save: async (view) => read(await api('POST', `${ROOT}/${view.id}/versions`, {
    ...body(view.structure), base_version: view.version, documents: named(view.structure.plan, view.documents),
  })),
  validate: async (view) => read(await api('POST', `${ROOT}/${view.id}/versions/${view.version}/validate`, {
    validated_version: view.validated_version || 0,
  })),
  applyWaiting: async (crew) => {
    await api('POST', `/api/v3/ui/crews/${crew}/apply`, {});
  },
  saveLayout: async (view, layout) => {
    await api('PUT', `${ROOT}/${view.id}/layout`, layout);
  },
  version: async (id, number) => read(await api('GET', `${ROOT}/${id}/versions/${number}`)),
  versions: async (view) => {
    const id = typeof view === 'number' ? view : view.id;
    const answer: StructuresStructureHistoryJSON = await api('GET', `${ROOT}/${id}/versions`);
    return answer.versions || [];
  },
  figures: async (id, days) => await api('GET', `${ROOT}/${id}/figures?days=${days}`) as StructureFigures,
  repositories: async () => {
    const answer: Apiv3ProjectListResponse = await api('GET', unfilteredPath('/api/v3/ui/projects'));
    return Object.fromEntries((answer.items || []).map((project) => [project.id, project.display_name]));
  },
  archive: async (id, reason, dissolveOnlyCrew) => {
    await api('POST', `${ROOT}/${id}/archive`, dissolveOnlyCrew ? { reason, dissolve_only_crew: true } : { reason });
  },
  restore: async (id) => {
    await api('POST', `${ROOT}/${id}/restore`, {});
  },
  duplicate: async (id, name) => read(await api('POST', `${ROOT}/${id}/duplicate`, { name })),
  archiveReason: async (id) => {
    const answer: StructuresStructureChangesJSON = await api('GET', `${ROOT}/${id}/changes`);
    return answer.changes?.find((change) => change.gesture === 'archive')?.reason || '';
  },
  library: async () => {
    const answer: Routes['GET /api/v3/ui/documents'] = await api('GET', unfilteredPath('/api/v3/ui/documents?view=all&limit=200'));
    return (answer.items || []).map(({ id, title }) => ({ id, title }));
  },
  running: async () => {
    const answer: Routes['GET /api/v3/ui/sessions'] = await api('GET', unfilteredPath('/api/v3/ui/sessions'));
    return (answer.sessions || []).filter((held) => !held.ended_at && held.state !== 'no_session' && held.state !== 'interface')
      .map((held) => ({ id: held.id, name: held.display_name, repo: held.repo, machine: held.machine, state: held.state }));
  },
  place: async (crew, seat, session) => {
    await api('POST', `/api/v3/ui/crews/${crew}/seats/${encodeURIComponent(seat)}/sessions`, { session_id: session });
  },
  unseat: async (crew, seat, session) => {
    await api('DELETE', `/api/v3/ui/crews/${crew}/seats/${encodeURIComponent(seat)}/sessions/${session}`);
  },
  fillCrew: async (crew) => {
    const answer: StructuresStructureJSON & { attention?: Attention[]; fill?: FillReport } = await api('POST', `/api/v3/ui/crews/${crew}/fill`, {});
    return { ...read(answer), ...(answer.fill ? { fill: answer.fill } : {}) };
  },
  installCrew: async (id, install) => {
    const answer: StructuresStructureJSON & { attention?: Attention[]; fill?: FillReport } = await api('POST', `${ROOT}/${id}/crews`, install);
    return { ...read(answer), ...(answer.fill ? { fill: answer.fill } : {}) };
  },
  replaceCrew: async (crew, replace) => read(await api('POST', `/api/v3/ui/crews/${crew}/replace`, replace)),
  setCrewDocuments: async (crew, documents) => read(await api('PUT', `/api/v3/ui/crews/${crew}/documents`, { documents })),
  removalPreview: async (crew) => await api('GET', `/api/v3/ui/crews/${crew}/removal-preview`) as CrewRemovalPreview,
  removeCrew: async (crew, remove) => read(await api('POST', `/api/v3/ui/crews/${crew}/remove`, remove)),
  cancelWaiting: async (crew) => read(await api('DELETE', `/api/v3/ui/crews/${crew}/waiting`)),
  switchMode: async (crew, mode) => read(await api('POST', `/api/v3/ui/crews/${crew}/mode`, { mode, reason: '' })),
  pauseCrew: async (crew) => read(await api('POST', `/api/v3/ui/crews/${crew}/pause`, {})),
  resumeCrew: async (crew, liftAbsence) => read(await api('POST', `/api/v3/ui/crews/${crew}/resume`, { lift_absence: Boolean(liftAbsence) })),
  openThreads: async () => {
    const answer: Routes['GET /api/v3/ui/threads'] = await api('GET', unfilteredPath('/api/v3/ui/threads?state=open'));
    return answer.items || [];
  },
  linkCard: async (crew, key, thread) => await api('GET', `${linkRoute(crew, key)}?thread_id=${thread}`) as LinkCard,
  linkThread: async (crew, key, card) => {
    await api('POST', linkRoute(crew, key), linkApproval(card));
  },
};
