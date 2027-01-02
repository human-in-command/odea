import { api } from '../core/core.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import type { Apiv3ProjectListResponse, StructuresStructureJSON } from '../../../tests/front/types/api.generated.js';
import type { Plan } from '../structures/structure-model-pure.ts';
import type { StructureRequestCard, Version } from './for-you-structure-request-pure.ts';

type Remembered = { before?: Version; after?: Version; repository?: string };

const held = new Map<string, Version>();
const repositories = new Map<number, string>();
const remembered = new Map<string, Remembered>();
const PATIENCE_MS = 3000;

const withinPatience = <T>(read: Promise<T>): Promise<T | undefined> => new Promise((resolve) => {
  const timer = setTimeout(() => resolve(undefined), PATIENCE_MS);
  read.then(
    (value) => { clearTimeout(timer); resolve(value); },
    () => { clearTimeout(timer); resolve(undefined); },
  );
});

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

const cardKey = (card: StructureRequestCard): string =>
  `${card.id}:${card.before ? versionKey(card.before) : ''}:${card.after ? versionKey(card.after) : ''}:${card.setup?.repository_id ?? ''}`;

const plansOf = (before: Version | undefined, after: Version | undefined) =>
  ({ ...(before ? { before } : {}), ...(after ? { after } : {}) });

function apply(card: StructureRequestCard, before: Version | undefined, after: Version | undefined, repository: string | undefined): void {
  if (repository) card.repository = repository;
  card.plans = plansOf(before, after);
}

function attachAtHand(card: StructureRequestCard): boolean {
  const previous = remembered.get(cardKey(card));
  const before = (card.before && held.get(versionKey(card.before))) || previous?.before;
  const after = (card.after && held.get(versionKey(card.after))) || previous?.after;
  const id = card.setup?.repository_id;
  const repository = (id === undefined ? undefined : repositories.get(id)) || previous?.repository;
  const complete = (!card.before || !!before) && (!card.after || !!after) && (id === undefined || !!repository);
  if (complete || previous) apply(card, before, after, repository);
  return complete;
}

async function readPlans(card: StructureRequestCard): Promise<void> {
  const [before, after, repository] = await Promise.all([withinPatience(versionAt(card.before)),
    withinPatience(versionAt(card.after)), withinPatience(repositoryName(card.setup?.repository_id))]);
  apply(card, before, after, repository);
  remembered.set(cardKey(card), {
    ...(before ? { before } : {}),
    ...(after ? { after } : {}),
    ...(repository ? { repository } : {}),
  });
}

export function attachStructurePlans(cards: StructureRequestCard[] | null | undefined, completed: () => void): void {
  for (const card of cards || []) if (!attachAtHand(card)) void readPlans(card).then(completed);
}
