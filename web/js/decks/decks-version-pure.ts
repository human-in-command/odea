export type VersionView = { since: number, hidden: number[] | null, removed: { id: number, excerpt: string }[] | null };
export type VersionChoice = { selectedRound: number | null, heldRound: number | null };

export function versionAsked({ selectedRound, heldRound }: VersionChoice): number | null {
  return selectedRound ?? heldRound;
}

export function onVersion(path: string, round: number | null | undefined): string {
  return round ? `${path}?round=${round}` : path;
}

export type HeldVersion = { doc: object | null, sig: string, selectedRound: number | null, heldRound: number | null, toldRound: number | null };

export function sendPath(path: string, round: number | null | undefined, told: number | null | undefined): string {
  return `${onVersion(path, round)}${round && told === round ? '&keep_version=true' : ''}`;
}

export function toldNewer(state: HeldVersion, refusal: unknown): boolean {
  if ((refusal as { body?: { error?: string } | null } | null)?.body?.error !== 'newer_version_ready') return false;
  const round = (state.doc as { round?: number } | null)?.round ?? null;
  state.heldRound = round;
  state.toldRound = round;
  return true;
}

export function releaseHeld(state: object): void {
  Object.assign(state as HeldVersion, { doc: null, sig: '', selectedRound: null, heldRound: null, toldRound: null });
}

export function versionToHold(before: { round?: number } | null, now: { round?: number }, { selectedRound, heldRound, latestRound, reader }: VersionChoice & { latestRound: number, reader?: { state: string } | null }): number | null {
  if (!before?.round || selectedRound !== null || heldRound !== null) return null;
  if (reader?.state === 'answered' || reader?.state === 'filed') return null;
  if (before.round < latestRound) return null;
  return (now.round || 0) > before.round ? before.round : null;
}

export function onScreen<T extends { round?: number, state?: string }>(doc: T, asked: number | null): T {
  if (asked === null) return doc;
  return { ...doc, round: asked, state: doc.state === 'draft' ? 'ready' : doc.state };
}

export function shownBlocks<T extends { id: number }>(blocks: T[], view: VersionView | null | undefined, selected: number | null): T[] {
  if (selected !== null || !view) return blocks;
  const hidden = new Set(view.hidden || []);
  return blocks.filter((b) => !hidden.has(b.id));
}

export function versionLine({ shown, newest, selectedRound, heldRound, view }: VersionChoice & { shown: number, newest: number, view?: VersionView | null }) {
  const past = selectedRound !== null;
  const line = {
    previous: shown > 1 ? shown - 1 : null,
    reading: past ? selectedRound : null,
    newer: !past && heldRound !== null && newest > heldRound,
    removed: past ? [] : (view?.removed || []).map((r) => r.excerpt || `#${r.id}`),
  };
  return line.previous || line.reading || line.newer || line.removed.length ? line : null;
}
