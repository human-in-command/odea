export interface FilterDimension<R extends object = object> {
  key: string;
  label: string;
  of: (row: R) => string | string[] | null;
  name: (value: string) => string;
  inline?: boolean;
}

export type FilterState = Record<string, string[]>;

function valuesOf<R extends object>(dim: FilterDimension<R>, row: R): string[] {
  const v = dim.of(row);
  const all: string[] = Array.isArray(v) ? v : v == null ? [] : [v];
  return all.filter((x) => x != null && x !== '');
}

export function toggleValue(state: FilterState | null, key: string, value: string): FilterState {
  const held = (state && state[key]) || [];
  const next = held.includes(value) ? held.filter((v) => v !== value) : [...held, value];
  return withValues(state, key, next);
}

export function withValues(state: FilterState | null, key: string, values?: string[] | null): FilterState {
  const out = { ...(state || {}) };
  if (values && values.length) out[key] = [...values];
  else delete out[key];
  return out;
}

export function hasFilters(state: FilterState | null): boolean {
  return Object.values(state || {}).some((values) => values.length > 0);
}

export function applyFilters<R extends object>(rows: R[] | null, dims: FilterDimension<R>[] | null, state: FilterState | null, except: string | null = null): R[] {
  const on = (dims || []).filter((d) => d.key !== except && state && (state[d.key] || []).length);
  if (!on.length || !state) return [...(rows || [])];
  return (rows || []).filter((row) => on.every((d) => valuesOf(d, row).some((v) => state[d.key].includes(v))));
}

export function facetOptions<R extends object>(rows: R[] | null, dims: FilterDimension<R>[] | null, state: FilterState | null, key: string, weightOf: (row: R) => number = () => 1): { value: string; label: string; count: number; weight: number; on: boolean }[] {
  const dim = (dims || []).find((d) => d.key === key);
  if (!dim) return [];
  const held = (state && state[key]) || [];
  const byValue = new Map(held.map((v) => [v, { count: 0, weight: 0 }]));
  for (const row of applyFilters(rows, dims, state, key)) {
    for (const value of valuesOf(dim, row)) {
      const entry = byValue.get(value) || { count: 0, weight: 0 };
      entry.count += 1;
      entry.weight += weightOf(row) || 0;
      byValue.set(value, entry);
    }
  }
  return [...byValue.entries()]
    .map(([value, e]) => ({ value, label: dim.name(value), ...e, on: held.includes(value) }))
    .sort((a, b) => b.weight - a.weight || b.count - a.count || String(a.label).localeCompare(String(b.label)));
}

export function canNarrow(options: { count: number; on: boolean }[], total: number): boolean {
  return options.some((o) => o.on || o.count < total);
}

export function pillText<R extends object>(dim: FilterDimension<R>, state: FilterState | null): { label: string; choice: string | null } {
  const held = (state && state[dim.key]) || [];
  if (!held.length) return { label: dim.label, choice: null };
  return { label: dim.label, choice: held.length === 1 ? dim.name(held[0]) : String(held.length) };
}

const flat = (s: unknown) => String(s || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

export function holdsWords(text: string | null | undefined, query: string): boolean {
  const words = flat(query).split(/\s+/).filter(Boolean);
  if (!words.length) return true;
  const where = flat(text);
  return words.every((w) => where.includes(w));
}

export function searchOptions<T extends { label: string }>(options: T[], query: string): T[] {
  return options.filter((o) => holdsWords(o.label, query));
}

export function pruneFilters<R extends object>(rows: R[] | null, dims: FilterDimension<R>[] | null, state: FilterState | null): FilterState {
  let out = state || {};
  for (const d of dims || []) {
    const held = out[d.key] || [];
    if (!held.length) continue;
    const present = new Set((rows || []).flatMap((row) => valuesOf(d, row)));
    const kept = held.filter((v) => present.has(v));
    if (kept.length !== held.length) out = withValues(out, d.key, kept);
  }
  return out;
}
