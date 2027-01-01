import { EXAMPLE } from './structure-example.ts';
import type { Plan, StructureView } from './structure-model-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';

export interface StructureSource {
  load(): Promise<StructureView | null>;
  saveLayout(layout: Required<SheetLayout>): Promise<void>;
  savePlan(plan: Plan): Promise<void>;
  create(view: StructureView): Promise<void>;
}

let shown: StructureView = EXAMPLE;


export const source: StructureSource = {
  load: async () => shown,
  saveLayout: async (layout) => {
    shown = { ...shown, structure: { ...shown.structure, layout } };
  },
  savePlan: async (plan) => {
    shown = { ...shown, structure: { ...shown.structure, plan } };
  },
  create: async (view) => {
    shown = view;
  },
};
