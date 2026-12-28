
export type Span = { from: number; to: number };

export function heldAfter(held: Span|null, read: {since: number, until: number, nextUntil: number|null}): Span {
  const got = { from: read.nextUntil ?? read.since, to: read.until };
  if (!held || got.from > held.to || got.to < held.from) return got;
  return { from: Math.min(held.from, got.from), to: Math.max(held.to, got.to) };
}

// Exponential backoff up to 10 min on consecutive read failures.
export const retryDelay = (failures: number) => Math.min(600000, 30000 * 2 ** Math.max(0, failures - 1));
