export type SliceOptions = {
  budgetMs: number;
  min: number;
  max: number;
};
type MountSlice = {
  elements: unknown[];
  debut: number;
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
