import { carouselInitialKey, carouselStepKey, isCarouselPendingKind } from './for-you-shape-pure.ts';
import { openingKey } from './for-you-frieze-pure.ts';

export type Row = import('./for-you-frieze-pure.ts').Row;

export function nextPendingKey(track: Row[], pending: Row[], key: string): string | null {
  return carouselStepKey(track, key, 1) || pending.find((r) => r.key !== key)?.key || null;
}

export function followingKey(track: Row[], pending: Row[], selected: string | null, rid: number): string | null {
  const current = pending.find((r) => r.key === selected);
  return current?.rid === rid ? nextPendingKey(track, pending, current.key) : null;
}

export function newestWhenAnswered(rows: Row[], selected: string | null, live: { request_id: number }[]): Row | null {
  const open = rows.find((r) => r.key === selected);
  if (open?.kind !== 'waiting' || live.some((q) => q.request_id === open.rid)) return null;
  return rows.find((r) => r.rid === live[0]?.request_id && isCarouselPendingKind(r.kind)) ?? null;
}

export function selectionAfter(rows: Row[], track: Row[], pending: Row[], selected: string | null, kept: boolean): string | null {
  if (kept || track.some((r) => r.key === selected)) return selected;
  const opening = openingKey(rows);
  return opening && pending.some((r) => r.key === opening) ? opening : carouselInitialKey(track);
}

export type Screen = {
  pressed: boolean, checkedOption: boolean, openConfirm: boolean, openMenu: boolean, unsavedText: boolean,
  swiping: boolean, sending: boolean, typing: boolean,
};

export function redrawBlocked(screen: Screen, navigation: boolean | 'geste' | null | undefined): boolean {
  if (screen.pressed && navigation !== 'geste') return true;
  if (!navigation && screen.checkedOption) return true;
  return screen.openConfirm || screen.openMenu || screen.unsavedText || screen.swiping || screen.sending || screen.typing;
}
