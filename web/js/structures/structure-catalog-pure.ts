import type { StructuresStructureLineJSON } from '../../../tests/front/types/api.generated.js';

export type StructureLine = StructuresStructureLineJSON;

let lines: readonly StructureLine[] = [];
let shelved: readonly StructureLine[] = [];
let chosen: number | null = null;

export const structureLines = (): readonly StructureLine[] => lines;

export const archivedLines = (): readonly StructureLine[] => shelved;

export function chooseStructure(id: number): void {
  chosen = id;
}

export function shownStructure(listed: readonly StructureLine[] | null | undefined): StructureLine | undefined {
  lines = (listed || []).filter((line) => !line.archived_at);
  shelved = (listed || []).filter((line) => !!line.archived_at);
  return lines.find((line) => line.id === chosen) || lines[0];
}
