/*
 * Odea v2 — the user's interface, network-renders.js:
 * the table of renderings of the Network scene and the chosen one. Owner of the chosen
 * rendering name; closed list of values = `RENDERS` keys (`city`, `circuit`, `forest`);
 * the user is offered `OFFERED_RENDERS`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { CIRCUIT, CITY, FOREST } from './network-render-views.js';
import { circuitOffered, keepRendering, keptRendering } from './network-rendering-choice.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * A rendering of the table: every rendering extends the same base (`network-render-views.js`),
 * the forest alone adds `forest`. The signatures below stay widened until
 * `network-render-views.js` is typed (#1758) and agrees with its callers: the base declares
 * `fil`, `peindreHumain` and `peindreSession` with fewer parameters than the scene passes
 * (`fil(n)`, `peindreHumain(v, t)`, `peindreSession(v, state, t)`) and the implementations
 * ignore the extra arguments; and `agent`'s return keeps the `socle` plinth
 * `network-viz.js` reads, which no current rendering returns (always null today).
 * `anime` stays `any`: the frame loop (network-loop.js, typed in another lot of #1758)
 * both guards on it and calls it through two separate `rendered()` calls, and no precise
 * signature satisfies both without editing that file; it gets its type when the loop lands.
 * @typedef {Omit<typeof import('./network-render-views.js').CITY, 'fil'|'peindreHumain'|'peindreSession'|'agent'> & {
 *   fil: (n: import('./network-facts.js').SceneNode) => ReturnType<(typeof import('./network-render-views.js').CITY)['fil']>,
 *   peindreHumain: (v: unknown, t?: number) => ReturnType<(typeof import('./network-render-views.js').CITY)['peindreHumain']>,
 *   peindreSession: (v: unknown, state: string, t?: number) => ReturnType<(typeof import('./network-render-views.js').CITY)['peindreSession']>,
 *   anime?: any,
 *   agent: (n: unknown, r: number, col: string) => ReturnType<(typeof import('./network-render-views.js').CITY)['agent']> & {socle?: unknown},
 *   forest?: boolean,
 *   circuit?: boolean,
 * }} RenderDef
 */

// The city is the default, the forest beside it in the "Rendering" menu. A choice kept from a
// previous visit only brings back one of them.
/** @type {Record<string, RenderDef>} */
export const RENDERS = {
  city: CITY,
  circuit: CIRCUIT,
  forest: FOREST,
};
export const OFFERED_RENDERS = circuitOffered() ? ['city', 'circuit', 'forest'] : ['city', 'forest'];
let nameRendered = keptRendering(OFFERED_RENDERS);
export function rendered() { return RENDERS[nameRendered] || RENDERS.city; }

/** The name of the chosen rendering. */
export function renderedName() { return nameRendered; }

/**
 * Choose a rendering by name; the choice is kept unless `keep` is false. False when the name is not in the table.
 * @param {string} name
 * @param {{ keep?: boolean }} [opts]
 */
export function selectRendered(name, { keep = true } = {}) {
  if (!RENDERS[name]) return false;
  nameRendered = name;
  if (keep) keepRendering(name);
  return true;
}
