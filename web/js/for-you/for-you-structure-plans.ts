import { api } from '../core/core.ts';
import type { StructuresStructureJSON } from '../../../tests/front/types/api.generated.js';
import type { Plan } from '../structures/structure-model-pure.ts';
import type { StructureRequestCard } from './for-you-structure-request-pure.ts';

const held = new Map<string, Plan>();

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
    const [before, after] = await Promise.all([planAt(card.before), planAt(card.after)]);
    card.plans = { ...(before ? { before } : {}), ...(after ? { after } : {}) };
  }));
}
