export type SliceOptions = {
  budgetMs: number;
  min: number;
  max: number;
};
type MountSlice = {
  elements: unknown[];
  debut: number;
};
type ForwardSlice = {
  elements: unknown[];
  nextStart: number;
};
type AnchorWindowSlice = {
  elements: unknown[];
  beforeEnd: number;
  afterStart: number;
};

// Render bottom-up in 12 ms slices so opening a 50-message thread does not freeze the main thread.
export const SLICE: SliceOptions = { budgetMs: 12, min: 2, max: 12 };
// All at once: a thread opened on a targeted message or reread mid-reading needs its whole height.
export const EVERYTHING: SliceOptions = { budgetMs: Infinity, min: Infinity, max: Infinity };

export function slice(end: number, render: (i: number) => unknown, now: () => number, { budgetMs: timeBudgetMs, min, max }: SliceOptions = SLICE): MountSlice {
  const t0 = now();
  const elementList: unknown[] = [];
  let i = end;
  while (i > 0 && elementList.length < max
      && (elementList.length < min || now() - t0 < timeBudgetMs)) {
    i -= 1;
    elementList.push(render(i));
  }
  elementList.reverse();
  return { elements: elementList, debut: i };
}

export function sliceForward(start: number, end: number, render: (i: number) => unknown, now: () => number, { budgetMs: timeBudgetMs, min, max }: SliceOptions = SLICE): ForwardSlice {
  const t0 = now();
  const elementList: unknown[] = [];
  let i = start;
  while (i < end && elementList.length < max
      && (elementList.length < min || now() - t0 < timeBudgetMs)) {
    elementList.push(render(i));
    i += 1;
  }
  return { elements: elementList, nextStart: i };
}

export function sliceAroundAnchor(total: number, anchorIndex: number, render: (i: number) => unknown, now: () => number, { budgetMs: timeBudgetMs, min, max }: SliceOptions = SLICE): AnchorWindowSlice {
  if (total <= 0 || anchorIndex < 0 || anchorIndex >= total) {
    return { elements: [], beforeEnd: 0, afterStart: Math.max(0, total) };
  }
  const t0 = now();
  const anchorEl = render(anchorIndex);
  const beforeEls: unknown[] = [];
  const afterEls: unknown[] = [];
  let beforeEnd = anchorIndex;
  let afterStart = anchorIndex + 1;
  let count = 1;
  let step = 0;
  while ((beforeEnd > 0 || afterStart < total) && count < max
      && (count < min || now() - t0 < timeBudgetMs)) {
    const preferAfter = (step % 3) !== 2;
    step += 1;
    if (preferAfter && afterStart < total) {
      afterEls.push(render(afterStart));
      afterStart += 1;
      count += 1;
    } else if (beforeEnd > 0) {
      beforeEnd -= 1;
      beforeEls.push(render(beforeEnd));
      count += 1;
    } else if (afterStart < total) {
      afterEls.push(render(afterStart));
      afterStart += 1;
      count += 1;
    }
  }
  beforeEls.reverse();
  return { elements: [...beforeEls, anchorEl, ...afterEls], beforeEnd, afterStart };
}

export function maxElementMessageId(mid: string | undefined, groupIds?: string | undefined, fusedIds?: string | undefined): number {
  let max = Number(mid);
  if (!Number.isFinite(max)) max = 0;
  for (const list of [groupIds, fusedIds]) {
    if (!list) continue;
    for (const part of list.split(',')) {
      const n = Number(part);
      if (Number.isFinite(n) && n > max) max = n;
    }
  }
  return max;
}
