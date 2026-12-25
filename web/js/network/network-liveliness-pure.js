// @ts-check

export const LIVELINESS = { actif: 0.66, pause: 0.2 };

/**
 * Piecewise linear through server active/pause thresholds so heat keeps busy threads alive.
 * @param {number|null|undefined} ageMinutes
 * @param {number} [activeMin]
 * @param {number} [pauseMinimum]
 * @returns {number}
 */
export function recency(ageMinutes, activeMin = 10, pauseMinimum = 60) {
  if (ageMinutes === null || ageMinutes === undefined || !Number.isFinite(ageMinutes)) return 0;
  const a = Math.max(0, ageMinutes);
  if (a >= pauseMinimum) return 0;
  if (a <= activeMin) return 1 - (1 - LIVELINESS.actif) * (a / activeMin);
  return LIVELINESS.actif * (pauseMinimum - a) / (pauseMinimum - activeMin);
}

/**
 * @param {number} threshold
 * @param {number} [activeMin]
 * @param {number} [pauseMinimum]
 * @returns {number}
 */
export function tierAge(threshold, activeMin = 10, pauseMinimum = 60) {
  if (threshold >= LIVELINESS.actif) return activeMin * (1 - threshold) / (1 - LIVELINESS.actif);
  return pauseMinimum - (threshold / LIVELINESS.actif) * (pauseMinimum - activeMin);
}

/**
 * @param {number|null|undefined} rec
 * @param {number|null|undefined} heat
 * @returns {number}
 */
export function liveliness(rec, heat) {
  const v = Math.max(rec || 0, heat || 0);
  return Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : 0;
}

/**
 * @param {number} V
 * @returns {'actif'|'pause'|'eteint'}
 */
export function livelinessState(V) {
  return V >= LIVELINESS.actif ? 'actif' : V >= LIVELINESS.pause ? 'pause' : 'eteint';
}

/**
 * @param {Array<unknown>|null|undefined} series
 * @param {number|null|undefined} cut
 * @param {number} bucketMin
 * @param {number} [activeMin]
 * @param {number} [pauseMinimum]
 * @returns {number}
 */
export function recencyAt(series, cut, bucketMin, activeMin = 10, pauseMinimum = 60) {
  if (!series || cut === null || cut === undefined) return 0;
  for (let i = Math.min(cut, series.length - 1); i >= 0; i--) {
    if (series[i]) return recency((cut - i) * bucketMin, activeMin, pauseMinimum);
  }
  return 0;
}

/**
 * @param {number|null|undefined} V
 * @returns {{ etat: 'actif'|'pause'|'eteint', opE: number, opF: number }}
 */
export function threadDressing(V) {
  const v = liveliness(V, 0);
  const state = livelinessState(v);
  return { etat: state, opE: 0.7 + 0.3 * v, opF: state === 'eteint' ? 0 : 0.16 * v };
}
