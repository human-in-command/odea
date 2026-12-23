// @ts-check
/*
 * Odea v2 — network-city-bases-pure.js: the room a tower of the city takes on the ground.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5 } from './network-g5-measures-pure.js';

/** The radius of a tower and the little air around it: what the tracks go around and start from. */
export const footOf = (/** @type {number} */ width) => G5.rayonColonne * width * 1.2;
