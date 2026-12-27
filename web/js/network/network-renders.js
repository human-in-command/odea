
import { CIRCUIT, CITY, FOREST, PARTITION } from './network-render-views.js';
import { circuitOffered, keepRendering, keptRendering } from './network-rendering-choice.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * Base signatures stay widened until network-render-views.js and network-loop.js are typed (#1758).
 * @typedef {Omit<typeof import('./network-render-views.js').CITY, 'fil'|'peindreHumain'|'peindreSession'|'agent'> & {
 *   fil: (n: import('./network-facts.js').SceneNode) => ReturnType<(typeof import('./network-render-views.js').CITY)['fil']>,
 *   peindreHumain: (v: unknown, t?: number) => ReturnType<(typeof import('./network-render-views.js').CITY)['peindreHumain']>,
 *   peindreSession: (v: unknown, state: string, t?: number) => ReturnType<(typeof import('./network-render-views.js').CITY)['peindreSession']>,
 *   anime?: any,
 *   agent: (n: unknown, r: number, col: string) => ReturnType<(typeof import('./network-render-views.js').CITY)['agent']> & {socle?: unknown},
 *   forest?: boolean,
 *   circuit?: boolean,
 *   partition?: boolean,
 * }} RenderDef
 */

/** @type {Record<string, RenderDef>} */
export const RENDERS = {
  city: CITY,
  circuit: CIRCUIT,
  forest: FOREST,
  partition: PARTITION,
};
export const OFFERED_RENDERS = [circuitOffered() ? 'circuit' : 'city', 'partition'];
let nameRendered = keptRendering(OFFERED_RENDERS);
export function rendered() { return RENDERS[nameRendered] || RENDERS.city; }

export function renderedName() { return nameRendered; }

/**
 * @param {string} name
 * @param {{ keep?: boolean }} [opts]
 */
export function selectRendered(name, { keep = true } = {}) {
  if (!RENDERS[name]) return false;
  nameRendered = name;
  if (keep) keepRendering(name);
  return true;
}
