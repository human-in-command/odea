
// Ground truth: server decides which remarks belong to the round (pending_remark_ids);
// screen only follows its response after each confirmed gesture.
export type RoundDoc = { pending_remark_ids?: number[] | null, pending_remarks?: number, [key: string]: any };

export function pendingRemarkIds(doc: RoundDoc | null | undefined): Set<number> {
  return new Set(Array.isArray(doc?.pending_remark_ids) ? doc.pending_remark_ids : []);
}

export function pendingRemarkCount(doc: RoundDoc | null | undefined): number {
  const n = doc?.pending_remarks;
  return typeof n === 'number' && Number.isFinite(n) && n > 0 ? n : 0;
}

export function roundChanged(before: number | null | undefined, after: number | null | undefined): boolean {
  return before !== null && before !== undefined && after !== null && after !== undefined && before !== after;
}

export function returnAfterRead(parkedAgain: boolean, seen: number | null | undefined, now: number | null | undefined, ok: boolean): 'hold' | 'remount' | 'reveal' {
  if (parkedAgain) return 'hold';
  if (!ok) return 'remount';
  return roundChanged(seen, now) ? 'remount' : 'reveal';
}

export function layerKeysLive(parked: boolean | undefined, revealing: boolean | undefined): boolean {
  return !parked && !revealing;
}

export function roundAfterRemark<T extends RoundDoc>(doc: T, remarkId: number): T {
  const ids = Array.isArray(doc?.pending_remark_ids) ? doc.pending_remark_ids : [];
  if (ids.includes(remarkId)) return doc;
  const next = [...ids, remarkId];
  return { ...doc, pending_remark_ids: next, pending_remarks: next.length };
}

export function roundAfterGesture(doc: RoundDoc): RoundDoc {
  return { ...doc, pending_remark_ids: [], pending_remarks: 0 };
}
