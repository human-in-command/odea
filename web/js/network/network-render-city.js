/*
 * Odea v2 — the user's interface, network-render-city.js:
 * the "City" rendering: the objects and cards of the plain rendering, with sessions placed
 * around who launched them, columns as tall as the work of the last hour and as wide as their
 * rank, filled and lit at work, outlined at rest.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { PLAIN } from './network-render-plain.js';
import { tp } from '../i18n/i18n-pure.js';

export const CITY = {
  ...PLAIN,
  get nom() { return tp('net.rend_city'); },
  city: true,
  /** @param {any} v the objects of a session @param {string} state */
  peindreSession(v, state) {
    PLAIN.peindreSession(v, state);
    // at rest the shaft leaves only its outline
    if (v.colonne && !v.travaille && !v.dim) v.colonne.material.opacity = 0.05;
  },
};

/** The forest of time: the city's places, each column a stem whose height is time. */
export const FOREST = {
  ...CITY,
  get nom() { return tp('net.rend_forest'); },
  forest: true,
};
