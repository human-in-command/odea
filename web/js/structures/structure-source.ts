import { EXAMPLE } from './structure-example.ts';
import type { StructureView } from './structure-model-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';

export interface StructureSource {
  load(): Promise<StructureView | null>;
  saveLayout(layout: Required<SheetLayout>): Promise<void>;
}

let shown: StructureView = EXAMPLE;

export const source: StructureSource = {
  load: async () => shown,
  saveLayout: async (layout) => {
    shown = { ...shown, structure: { ...shown.structure, layout } };
  },
};
