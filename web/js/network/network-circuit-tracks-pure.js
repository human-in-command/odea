// @ts-check
/*
 * Odea v2 — network-circuit-tracks-pure.js: what the Circuit gives the city's shared functions.
 *
 * Pure logic: neither DOM nor network.
 */

export const CIRCUIT_TRUNK = 0.35;
export const CIRCUIT_SEATING = { crossing: 150, orders: 200 };
export const CIRCUIT_GROUNDS = { clear: 210, behind: 130, plate: 105 };
export const CIRCUIT_HUMAN = 19;

/** @param {number} count of sessions in the project */
export const circuitSpread = (count) => 1.5 - 0.55 * Math.max(0, Math.min(1, (count - 30) / 30));

/** @param {number} who those who take part, the human included */
export const circuitTrackWidth = (who) => 1.2 + Math.min(9, 1.8 + 2.2 * (who - 2));

/** @param {number} messages of the last hour */
export const trackHeat = (messages) => Math.round(Math.min(1, Math.sqrt(Math.max(0, messages) / 30)) * 5) / 5;

/** @param {number} heat @param {boolean} human a thread of the human's @param {boolean} light */
export const trackOpacity = (heat, human, light) => ((human ? 0.6 : 0.34) + (human ? 0.4 : 0.58) * heat) * (light ? 0.95 : 0.85);
