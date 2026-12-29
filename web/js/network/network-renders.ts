
import { CIRCUIT, CITY, PARTITION } from './network-render-views.ts';
import { circuitOffered, keepRendering, keptRendering } from './network-rendering-choice.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { SceneNode } from './network-facts.ts';

export type RenderDef = Omit<typeof CITY, 'fil' | 'peindreHumain' | 'peindreSession' | 'agent'> & {
  fil: (n: SceneNode) => ReturnType<(typeof CITY)['fil']>;
  peindreHumain: (v: unknown, t?: number) => ReturnType<(typeof CITY)['peindreHumain']>;
  peindreSession: (v: unknown, state: string, t?: number) => ReturnType<(typeof CITY)['peindreSession']>;
  anime?: (...args: unknown[]) => unknown;
  agent: (n: unknown, r: number, col: string) => ReturnType<(typeof CITY)['agent']> & { socle?: unknown };
  circuit?: boolean;
  partition?: boolean;
};

export const RENDERS: Record<string, RenderDef> = {
  city: CITY as unknown as RenderDef,
  circuit: CIRCUIT as unknown as RenderDef,
  partition: PARTITION as unknown as RenderDef,
};
export const OFFERED_RENDERS = [circuitOffered() ? 'circuit' : 'city', 'partition'];
let nameRendered = keptRendering(OFFERED_RENDERS);
export function rendered() { return RENDERS[nameRendered] || RENDERS.city; }

export function renderedName() { return nameRendered; }

export function selectRendered(name: string, { keep = true } = {}) {
  if (!RENDERS[name]) return false;
  nameRendered = name;
  if (keep) keepRendering(name);
  return true;
}
