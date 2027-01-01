import { api, unfilteredPath } from '../core/core.ts';
import type { Apiv3ProjectListResponse, StructuresStructureJSON } from '../../../tests/front/types/api.generated.js';
import type { Plan } from '../structures/structure-model-pure.ts';
import type { StructureRequestCard } from './for-you-structure-request-pure.ts';

const held = new Map<string, Plan>();
const PATIENCE_MS = 3000;

const withinPatience = <T>(read: Promise<T>): Promise<T | undefined> => Promise.race([
  read, new Promise<undefined>((resolve) => { setTimeout(resolve, PATIENCE_MS); }),
]);

async function repositoryName(id: number | undefined): Promise<string | undefined> {
  if (id === undefined) return undefined;
  try {
    const answer: Apiv3ProjectListResponse = await api('GET', unfilteredPath('/api/v3/ui/projects'));
    return (answer.items || []).find((project) => project.id === id)?.display_name;
  } catch {
    return undefined;
  }
}

async function planAt(ref: { structure_id: number; version: number } | undefined): Promise<Plan | undefined> {
  if (!ref) return undefined;
  const key = `${ref.structure_id}:${ref.version}`;
  const known = held.get(key);
  if (known) return known;
  try {
    const answer: StructuresStructureJSON = await api('GET', `/api/v3/ui/structures/${ref.structure_id}/versions/${ref.version}`);
    const plan = answer.structure.plan as unknown as Plan;
    held.set(key, plan);
    return plan;
  } catch {
    return undefined;
  }
}

export async function attachStructurePlans(cards: StructureRequestCard[] | null | undefined): Promise<void> {
  await Promise.all((cards || []).map(async (card) => {
    const [before, after, repository] = await Promise.all([withinPatience(planAt(card.before)),
      withinPatience(planAt(card.after)), withinPatience(repositoryName(card.setup?.repository_id))]);
    if (repository) card.repository = repository;
    card.plans = { ...(before ? { before } : {}), ...(after ? { after } : {}) };
  }));
}
