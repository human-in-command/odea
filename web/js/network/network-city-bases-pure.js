// @ts-check

import { G5 } from './network-g5-measures-pure.js';

// Foot radius includes 20% clearance so city tracks route around towers without touching.
export const footOf = (/** @type {number} */ width) => G5.columnRadius * width * 1.2;
