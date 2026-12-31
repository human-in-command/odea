
import { CIRCUIT, PARTITION } from './network-render-views.ts';
import { keepRendering, keptRendering } from './network-rendering-choice.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { SceneNode } from './network-facts.ts';

export type RenderDef = Omit<typeof CIRCUIT, 'fil' | 'peindreHumain' | 'peindreSession' | 'agent'> & {
  fil: (n: SceneNode) => ReturnType<(typeof CIRCUIT)['fil']>;
  peindreHumain: (v: unknown, t?: number) => ReturnType<(typeof CIRCUIT)['peindreHumain']>;
  peindreSession: (v: unknown, state: string, t?: number) => ReturnType<(typeof CIRCUIT)['peindreSession']>;
  anime?: (...args: unknown[]) => unknown;
  agent: (n: unknown, r: number, col: string) => ReturnType<(typeof CIRCUIT)['agent']> & { socle?: unknown };
  partition?: boolean;
};

export const RENDERS: Record<string, RenderDef> = {
  circuit: CIRCUIT as unknown as RenderDef,
  partition: PARTITION as unknown as RenderDef,
};
export const OFFERED_RENDERS = ['circuit', 'partition'];
let nameRendered = keptRendering(OFFERED_RENDERS);
export function rendered() { return RENDERS[nameRendered] || RENDERS.circuit; }

export function renderedName() { return nameRendered; }

export function selectRendered(name: string, { keep = true } = {}) {
  if (!RENDERS[name]) return false;
  nameRendered = name;
  if (keep) keepRendering(name);
  return true;
}
