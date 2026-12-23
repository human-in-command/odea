/*
 * Odea v2 — the user's interface, network-renders.js:
 * the table of renderings of the Network scene and the chosen one. Owner of the chosen
 * rendering name; closed list of values = `RENDERS` keys (`city`, `forest`), all
 * offered to the user (`OFFERED_RENDERS`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { CITY, FOREST } from './network-render-views.js';
import { keepRendering, keptRendering } from './network-rendering-choice.js';
import { tp } from '../i18n/i18n-pure.js';

// The city is the default, the forest beside it in the "Rendering" menu. A choice kept from a
// previous visit only brings back one of them.
export const RENDERS = {
  city: CITY,
  forest: FOREST,
};
export const OFFERED_RENDERS = ['city', 'forest'];
let nameRendered = keptRendering(OFFERED_RENDERS);
export function rendered() { return RENDERS[nameRendered] || RENDERS.city; }

/** The name of the chosen rendering. */
export function renderedName() { return nameRendered; }

/** Choose a rendering by name and keep the choice; false when the name is not in the table. */
export function selectRendered(name) {
  if (!RENDERS[name]) return false;
  nameRendered = name;
  keepRendering(name);
  return true;
}
