
export function nextAfter<T>(ids: T[], current: T, departed: T[]): T | null {
  const remainder: (id: T) => boolean = (id) => !departed.includes(id);
  const i = ids.indexOf(current);
  if (i >= 0 && remainder(current)) return current;
  if (i < 0) return ids.find(remainder) ?? null;
  return ids.slice(i + 1).find(remainder) ?? ids.slice(0, i).reverse().find(remainder) ?? null;
}

export function range<T>(ids: T[], de: T, a: T): T[] {
  const i = ids.indexOf(de);
  const j = ids.indexOf(a);
  if (i < 0 || j < 0) return j < 0 ? [] : [a];
  const [lo, hi] = i <= j ? [i, j] : [j, i];
  return ids.slice(lo, hi + 1);
}

export function moveItem<T>(ids: T[], current: T, delta: number): T | null {
  if (!ids.length) return null;
  const i = ids.indexOf(current);
  if (i < 0) return delta < 0 ? ids[ids.length - 1] : ids[0];
  return ids[Math.max(0, Math.min(ids.length - 1, i + delta))];
}

export function shortcut(ev: { key: string, ctrlKey?: boolean, metaKey?: boolean, altKey?: boolean, target?: unknown }) {
  if (!ev || ev.ctrlKey || ev.metaKey || ev.altKey) return null;
  // Cast ev.target to inspect form-field flags without a DOM dependency.
  const target = (ev.target as { tagName?: string, type?: string, isContentEditable?: boolean } | null | undefined);
  const t = target && target.tagName;
  if (t === 'INPUT' && target && target.type !== 'checkbox') return null;
  if (t === 'TEXTAREA' || t === 'SELECT' || (target && target.isContentEditable)) return null;
  return SHORTCUT_KEYS[ev.key] || null;
}

const SHORTCUT_KEYS: Record<string, string> = { j: 'bas', k: 'haut', x: 'cocher', e: 'ranger', Enter: 'ouvrir', Escape: 'vider' };

export function swiped(dx: number, dy: number) {
  return dx <= -SWIPE_PX && Math.abs(dy) < Math.abs(dx) / 2;
}

export const SWIPE_PX = 80;
