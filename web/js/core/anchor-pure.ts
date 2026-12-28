export interface AnchorMessage {
  id: number;
  thread_id: number;
}

export interface AnchorPage {
  items?: AnchorMessage[] | null;
  has_more?: boolean;
}

export type AnchorStep = { verdict: 'trouve'; message: AnchorMessage } | { verdict: 'fin' } | { verdict: 'plus'; cursor: number };

export interface SameThreadAnchor {
  inDom: boolean;
  anchor: number;
  oldestLoadedId: number;
  hasMore: boolean;
}

// Guard: 10 pages max (matches core.js all()) to avoid chaining requests on huge threads.
export const PAGES_MAX = 10;

export function anchorFromHash(hash: string | null | undefined): number | null {
  const m = /^#m(\d+)$/.exec(String(hash || ''));
  return m ? Number(m[1]) : null;
}

export function anchorStep(page: AnchorPage | null | undefined, anchor: number, readOnes: number): AnchorStep {
  const items = (page && page.items) || [];
  const message = items.find((x) => x.id === anchor);
  if (message) return { verdict: 'trouve', message };
  if (!items.length || readOnes >= PAGES_MAX) return { verdict: 'fin' };
  const old = items.reduce((a, b) => (a.id < b.id ? a : b));
  // anchor >= old.id is already covered by this page (missing/deleted id) or above the newest message.
  if (anchor >= old.id || !page || !page.has_more) return { verdict: 'fin' };
  return { verdict: 'plus', cursor: old.id };
}

export function sameThreadAnchorAction({ inDom, anchor, oldestLoadedId, hasMore }: SameThreadAnchor): string {
  if (inDom) return 'scroll';
  if (hasMore && oldestLoadedId > 0 && anchor < oldestLoadedId) return 'load_earlier';
  return 'missing';
}

export function shouldRenavigateSamePath(currentPath: string | null | undefined, targetPath: string | null | undefined): boolean {
  if (currentPath !== targetPath || typeof targetPath !== 'string') return false;
  const hashIdx = targetPath.indexOf('#');
  return hashIdx >= 0 && anchorFromHash(targetPath.slice(hashIdx)) !== null;
}

export function isSameThreadPath(currentPath: string | null | undefined, targetPath: string | null | undefined): boolean {
  if (typeof targetPath !== 'string' || currentPath !== targetPath) return false;
  return /^\/threads\/\d+$/.test(targetPath);
}

export function oldestThreadMessageId(messages: Iterable<AnchorMessage> | null | undefined, threadId: number): number {
  let min = 0;
  for (const m of messages || []) {
    if (!m || m.thread_id !== threadId) continue;
    const id = Number(m.id);
    if (id > 0 && (min === 0 || id < min)) min = id;
  }
  return min;
}
