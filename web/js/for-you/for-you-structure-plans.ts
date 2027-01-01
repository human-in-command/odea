import { api } from '../core/core.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import type { Apiv3ProjectListResponse, StructuresStructureJSON } from '../../../tests/front/types/api.generated.js';
import type { Plan } from '../structures/structure-model-pure.ts';
import type { StructureRequestCard, Version } from './for-you-structure-request-pure.ts';

const held = new Map<string, Version>();
const repositories = new Map<number, string>();
const PATIENCE_MS = 3000;

const withinPatience = <T>(read: Promise<T>): Promise<T | undefined> => Promise.race([
  read, new Promise<undefined>((resolve) => { setTimeout(resolve, PATIENCE_MS); }),
]);

async function repositoryName(id: number | undefined): Promise<string | undefined> {
  if (id === undefined) return undefined;
  if (repositories.has(id)) return repositories.get(id);
  try {
    const answer: Apiv3ProjectListResponse = await api('GET', unfilteredPath('/api/v3/ui/projects'));
    for (const project of answer.items || []) repositories.set(project.id, project.display_name);
    return repositories.get(id);
  } catch {
    return undefined;
  }
}

async function versionAt(ref: { structure_id: number; version: number } | undefined): Promise<Version | undefined> {
  if (!ref) return undefined;
  const key = versionKey(ref);
  const known = held.get(key);
  if (known) return known;
  try {
    const answer: StructuresStructureJSON = await api('GET', `/api/v3/ui/structures/${ref.structure_id}/versions/${ref.version}`);
    const { name, purpose, plan } = answer.structure;
    const version = { plan: plan as unknown as Plan, name, purpose, documents: answer.documents || {} };
    held.set(key, version);
    return version;
  } catch {
    return undefined;
  }
}

const versionKey = (ref: { structure_id: number; version: number }): string => `${ref.structure_id}:${ref.version}`;

const plansOf = (before: Version | undefined, after: Version | undefined) =>
  ({ ...(before ? { before } : {}), ...(after ? { after } : {}) });

function attachAtHand(card: StructureRequestCard): boolean {
  const before = card.before && held.get(versionKey(card.before));
  const after = card.after && held.get(versionKey(card.after));
  const id = card.setup?.repository_id;
  const repository = id === undefined ? undefined : repositories.get(id);
  if ((card.before && !before) || (card.after && !after) || (id !== undefined && !repository)) return false;
  if (repository) card.repository = repository;
  card.plans = plansOf(before, after);
  return true;
}

async function readPlans(card: StructureRequestCard): Promise<void> {
  const [before, after, repository] = await Promise.all([withinPatience(versionAt(card.before)),
    withinPatience(versionAt(card.after)), withinPatience(repositoryName(card.setup?.repository_id))]);
  if (repository) card.repository = repository;
  card.plans = plansOf(before, after);
}

// Nothing waits for a plan: a card not read yet has no `plans`, and `completed` runs once they are read.
export function attachStructurePlans(cards: StructureRequestCard[] | null | undefined, completed: () => void): void {
  for (const card of cards || []) if (!attachAtHand(card)) void readPlans(card).then(completed);
}
