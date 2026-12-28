export function sharingDockSig(p: { active: boolean, open: boolean, tab: string, layers: unknown, threads: Array<{ id: number, subject: string, visibility?: string | null, teamLabel?: string | null }>, lang: string }): string {
  if (!p.active) return 'hidden';
  return JSON.stringify([
    !!p.open,
    p.tab,
    p.layers,
    p.threads.map((th) => [th.id, th.subject, th.visibility ?? null, th.teamLabel ?? null]),
    p.lang,
  ]);
}

export function sessionsPanelSig(p: { lang: string, period: string, recentMin: number, subText: string, max: number, hidden: number, endedShown: boolean, humans: unknown[], sessions: unknown[] }): string {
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

export function threadsPanelSig(mode: 'session' | 'thread' | 'list', payload: unknown): string {
  return JSON.stringify([mode, payload]);
}

export function countsBarSig(parts: unknown[]): string {
  return JSON.stringify(parts);
}

export function timelineRenderSigs(p: { series: readonly number[], tokens: readonly number[], tmax: number, startLabel: string, buckets: number, title: string }): { barresSig: string, tokensSig: string, metaSig: string } {
  return {
    barresSig: p.series.join(','),
    tokensSig: p.tmax > 0 ? p.tokens.join(',') : '',
    metaSig: JSON.stringify([p.startLabel, Math.max(0, p.buckets - 1), p.title]),
  };
}

export function g5ActivitySig(p: { cut: number | null, view: string, entries: Array<[number | string, boolean]> }): string {
  if (p.cut !== null) return `replay:${p.view}`;
  const sorted = p.entries
    .slice()
    .sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0))
    .map(([id, works]) => `${id}:${works ? 1 : 0}`);
  return `${p.view}|${sorted.join(',')}`;
}
