import type {
  Apiv3ProjectListResponse, DomainStructureChangeState, Routes, StructuresStructureChangesJSON, StructuresStructureHistoryJSON, StructuresStructureJSON, StructuresStructureListJSON,
} from '../../../tests/front/types/api.generated.js';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { api } from '../core/core.ts';
import { shownStructure } from './structure-catalog-pure.ts';
import type { Attention } from './structure-attention-pure.ts';
import type { Crew, VersionEntry } from './structure-lists-pure.ts';
import type { Flaw } from './structure-problem-pure.ts';
import type { Documents, Plan, Structure, StructureView } from './structure-model-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';

export type { Flaw };
export interface Loaded extends StructureView {
  id: number;
  version: number;
  validated_version?: number;
  documents: Documents;
  missing?: Flaw;
  request?: { state: DomainStructureChangeState; reason?: string } | undefined;
  attention?: readonly Attention[] | undefined;
  crews: Crew[];
}

export interface StructureSource {
  load(): Promise<Loaded | null>;
  create(structure: Structure): Promise<Loaded>;
  save(view: Loaded, confirm?: boolean): Promise<Loaded>;
  validate(view: Loaded, confirm?: boolean): Promise<Loaded>;
  saveLayout(view: Loaded, layout: Required<SheetLayout>): Promise<void>;
  version(id: number, number: number): Promise<Loaded>;
  versions(view: Loaded): Promise<VersionEntry[]>;
  repositories(): Promise<Record<number, string>>;
  archive(id: number, reason: string): Promise<void>;
  restore(id: number): Promise<void>;
  duplicate(id: number, name: string): Promise<Loaded>;
  archiveReason(id: number): Promise<string>;
  library(): Promise<Pinnable[]>;
  running(): Promise<Running[]>;
  place(crew: number, seat: string, session: number): Promise<void>;
}

export interface Running { id: number; name: string; repo: string; machine: string; state: string }

export interface Pinnable { id: number; title: string }

const ROOT = '/api/v3/ui/structures';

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
    ...(answer.missing ? { missing: answer.missing } : {}),
    ...(answer.request ? { request: asked(answer.request) } : {}),
    crews: answer.crews || [],
  };
}

function named(plan: Plan, documents: Loaded['documents']): Record<string, number> {
  const keys = new Set([...(plan.threads || []), ...(plan.templates || [])].flatMap((thread) => thread.documents || []));
  return Object.fromEntries(Object.entries(documents).filter(([key]) => keys.has(key)).map(([key, held]) => [key, held.id]));
}

const confirmation = (confirm?: boolean): { confirm?: boolean } => (confirm ? { confirm: true } : {});

const body = ({ name, purpose, plan }: Structure): Pick<Structure, 'name' | 'purpose' | 'plan'> => ({ name, purpose, plan });

export const source: StructureSource = {
  load: async () => {
    const list: StructuresStructureListJSON = await api('GET', `${ROOT}?archived=true`);
    const shown = shownStructure(list.structures);
    return shown ? read(await api('GET', `${ROOT}/${shown.id}`)) : null;
  },
  create: async (structure) => read(await api('POST', ROOT, body(structure))),
  save: async (view, confirm) => read(await api('POST', `${ROOT}/${view.id}/versions`, {
    ...body(view.structure), base_version: view.version, documents: named(view.structure.plan, view.documents), ...confirmation(confirm),
  })),
  validate: async (view, confirm) => read(await api('POST', `${ROOT}/${view.id}/versions/${view.version}/validate`, {
    validated_version: view.validated_version || 0, ...confirmation(confirm),
  })),
  saveLayout: async (view, layout) => {
    await api('PUT', `${ROOT}/${view.id}/layout`, layout);
  },
  version: async (id, number) => read(await api('GET', `${ROOT}/${id}/versions/${number}`)),
  versions: async (view) => {
    const answer: StructuresStructureHistoryJSON = await api('GET', `${ROOT}/${view.id}/versions`);
    return answer.versions || [];
  },
  repositories: async () => {
    const answer: Apiv3ProjectListResponse = await api('GET', unfilteredPath('/api/v3/ui/projects'));
    return Object.fromEntries((answer.items || []).map((project) => [project.id, project.display_name]));
  },
  archive: async (id, reason) => {
    await api('POST', `${ROOT}/${id}/archive`, { reason });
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
};
