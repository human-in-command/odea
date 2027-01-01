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
  const key = `${ref.structure_id}:${ref.version}`;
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

export async function attachStructurePlans(cards: StructureRequestCard[] | null | undefined): Promise<void> {
  await Promise.all((cards || []).map(async (card) => {
    const [before, after, repository] = await Promise.all([withinPatience(versionAt(card.before)),
      withinPatience(versionAt(card.after)), withinPatience(repositoryName(card.setup?.repository_id))]);
    if (repository) card.repository = repository;
    card.plans = { ...(before ? { before } : {}), ...(after ? { after } : {}) };
  }));
}
