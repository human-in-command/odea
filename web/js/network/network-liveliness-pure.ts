export const LIVELINESS = { actif: 0.66, pause: 0.2 };

export function recency(ageMinutes: number|null|undefined, activeMin: number = 10, pauseMinimum: number = 60): number {
  if (ageMinutes === null || ageMinutes === undefined || !Number.isFinite(ageMinutes)) return 0;
  const a = Math.max(0, ageMinutes);
  if (a >= pauseMinimum) return 0;
  if (a <= activeMin) return 1 - (1 - LIVELINESS.actif) * (a / activeMin);
  return LIVELINESS.actif * (pauseMinimum - a) / (pauseMinimum - activeMin);
}

export function tierAge(threshold: number, activeMin: number = 10, pauseMinimum: number = 60): number {
  if (threshold >= LIVELINESS.actif) return activeMin * (1 - threshold) / (1 - LIVELINESS.actif);
  return pauseMinimum - (threshold / LIVELINESS.actif) * (pauseMinimum - activeMin);
}

export function liveliness(rec: number|null|undefined, heat: number|null|undefined): number {
  const v = Math.max(rec || 0, heat || 0);
  return Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : 0;
}

export function livelinessState(V: number): 'actif'|'pause'|'eteint' {
  return V >= LIVELINESS.actif ? 'actif' : V >= LIVELINESS.pause ? 'pause' : 'eteint';
}

export function recencyAt(series: Array<unknown>|null|undefined, cut: number|null|undefined, bucketMin: number, activeMin: number = 10, pauseMinimum: number = 60): number {
  if (!series || cut === null || cut === undefined) return 0;
  for (let i = Math.min(cut, series.length - 1); i >= 0; i--) {
    if (series[i]) return recency((cut - i) * bucketMin, activeMin, pauseMinimum);
  }
  return 0;
}

export function threadDressing(V: number|null|undefined): { etat: 'actif'|'pause'|'eteint', opE: number, opF: number } {
  const v = liveliness(V, 0);
  const state = livelinessState(v);
  return { etat: state, opE: 0.7 + 0.3 * v, opF: state === 'eteint' ? 0 : 0.16 * v };
}
