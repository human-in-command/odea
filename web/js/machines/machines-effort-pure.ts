export const EFFORT_SHAPE = /^[A-Za-z0-9_][A-Za-z0-9_-]{0,39}$/;

export const EFFORT_MAX = 40;

export function effortField(offer: object | null | undefined): { genre: 'liste'; options: string[]; defaut: string } | { genre: 'libre'; defaut: string } | null {
  const o = (offer || {}) as { default_effort?: unknown; efforts?: unknown };
  const raw = typeof o.default_effort === 'string' ? o.default_effort.trim() : '';
  const allowed = (v: unknown): v is string => typeof v === 'string' && EFFORT_SHAPE.test(v);
  const fallback = allowed(raw) ? raw : '';
  if (Array.isArray(o.efforts)) {
    const options: string[] = o.efforts.filter(allowed);
    if (!options.length) return null;
    return { genre: 'liste', options, defaut: options.includes(fallback) ? fallback : '' };
  }
  if (o.efforts === null) return { genre: 'libre', defaut: fallback };
  return null;
}

// Server refuses malformed values (422) and the chip shows it; front end does not guess.
export function bodyEffort(value: unknown): { reasoning?: string } {
  const v = typeof value === 'string' ? value.trim().slice(0, EFFORT_MAX) : '';
  return v ? { reasoning: v } : {};
}
