// @ts-check

/**
 * @param {{
 *   active: boolean,
 *   open: boolean,
 *   tab: string,
 *   layers: unknown,
 *   threads: Array<{ id: number, subject: string, visibility?: string | null, teamLabel?: string | null }>,
 *   lang: string
 * }} p
 * @returns {string}
 */
export function sharingDockSig(p) {
  if (!p.active) return 'hidden';
  return JSON.stringify([
    !!p.open,
    p.tab,
    p.layers,
    p.threads.map((th) => [th.id, th.subject, th.visibility ?? null, th.teamLabel ?? null]),
    p.lang,
  ]);
}

/**
 * @param {{
 *   lang: string,
 *   period: string,
 *   recentMin: number,
 *   subText: string,
 *   max: number,
 *   hidden: number,
 *   endedShown: boolean,
 *   humans: unknown[],
 *   sessions: unknown[]
 * }} p
 * @returns {string}
 */
export function sessionsPanelSig(p) {
  return JSON.stringify([
    p.lang,
    p.period,
    p.recentMin,
    p.subText,
    p.max,
    p.hidden,
    !!p.endedShown,
    p.humans,
    p.sessions,
  ]);
}

/**
 * @param {'session' | 'thread' | 'list'} mode
 * @param {unknown} payload
 * @returns {string}
 */
export function threadsPanelSig(mode, payload) {
  return JSON.stringify([mode, payload]);
}

/**
 * @param {unknown[]} parts
 * @returns {string}
 */
export function countsBarSig(parts) {
  return JSON.stringify(parts);
}

/**
 * @param {{
 *   series: readonly number[],
 *   tokens: readonly number[],
 *   tmax: number,
 *   startLabel: string,
 *   buckets: number,
 *   title: string
 * }} p
 * @returns {{ barresSig: string, tokensSig: string, metaSig: string }}
 */
export function timelineRenderSigs(p) {
  return {
    barresSig: p.series.join(','),
    tokensSig: p.tmax > 0 ? p.tokens.join(',') : '',
    metaSig: JSON.stringify([p.startLabel, Math.max(0, p.buckets - 1), p.title]),
  };
}

/**
 * @param {{
 *   cut: number | null,
 *   view: string,
 *   entries: Array<[number | string, boolean]>
 * }} p
 * @returns {string}
 */
export function g5ActivitySig(p) {
  if (p.cut !== null) return `replay:${p.view}`;
  const sorted = p.entries
    .slice()
    .sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0))
    .map(([id, works]) => `${id}:${works ? 1 : 0}`);
  return `${p.view}|${sorted.join(',')}`;
}
