import type {
  StructuresStructureJSON, StructuresStructureListJSON,
} from '../../../tests/front/types/api.generated.js';
import { api } from '../core/core.ts';
import type { Plan, Structure, StructureView } from './structure-model-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';

export interface Flaw { why: string; what_to_do: string; resource?: string; id?: string; code?: string }
export interface Loaded extends StructureView {
  id: number;
  version: number;
  validated_version?: number;
  documents: Record<string, { id: number; title?: string }>;
  missing?: Flaw;
}

export interface StructureSource {
  load(): Promise<Loaded | null>;
  create(structure: Structure): Promise<Loaded>;
  save(view: Loaded): Promise<Loaded>;
  validate(view: Loaded): Promise<Loaded>;
  saveLayout(view: Loaded, layout: Required<SheetLayout>): Promise<void>;
}

const ROOT = '/api/v3/ui/structures';

function read(answer: StructuresStructureJSON): Loaded {
  const crews = answer.crews || [];
  const holders = crews.length === 1 ? crews[0]?.holders : null;
  return {
    id: answer.id,
    version: answer.version,
    state: answer.state,
    structure: answer.structure as unknown as Structure,
    documents: answer.documents || {},
    ...(answer.validated_version ? { validated_version: answer.validated_version } : {}),
    ...(answer.missing ? { missing: answer.missing } : {}),
    ...(holders ? { holders } : {}),
  };
}

function named(plan: Plan, documents: Loaded['documents']): Record<string, number> {
  const keys = new Set([...(plan.threads || []), ...(plan.templates || [])].flatMap((thread) => thread.documents || []));
  return Object.fromEntries(Object.entries(documents).filter(([key]) => keys.has(key)).map(([key, held]) => [key, held.id]));
}

const body = ({ name, purpose, plan }: Structure): Pick<Structure, 'name' | 'purpose' | 'plan'> => ({ name, purpose, plan });

export const source: StructureSource = {
  load: async () => {
    const list: StructuresStructureListJSON = await api('GET', ROOT);
    const first = list.structures?.[0];
    return first ? read(await api('GET', `${ROOT}/${first.id}`)) : null;
  },
  create: async (structure) => read(await api('POST', ROOT, body(structure))),
  save: async (view) => read(await api('POST', `${ROOT}/${view.id}/versions`, {
    ...body(view.structure), base_version: view.version, documents: named(view.structure.plan, view.documents),
  })),
  validate: async (view) => read(await api('POST', `${ROOT}/${view.id}/versions/${view.version}/validate`, {
    validated_version: view.validated_version || 0,
  })),
  saveLayout: async (view, layout) => {
    await api('PUT', `${ROOT}/${view.id}/layout`, layout);
  },
};
