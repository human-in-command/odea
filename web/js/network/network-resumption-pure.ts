import type { UiRecentResponse } from '../../../tests/front/types/api.generated.js';
import { ELECTRONS } from './network-electrons-pure.ts';

export interface ReadingState {
  apres: number | string | null;
  livreLe: string | null;
  lastMs: number | null;
}

export const RESUME_S = 5;
export const MAX_SILENCE_MS = 10000;
const RECEIPT_LAG_MS = 3000; // #2498: stamped before committed


export function createReading(): ReadingState { return { apres: null, livreLe: null, lastMs: null }; }

export function prepareReading(state: ReadingState|null, now: number): { params: string[], reprise: boolean } {
  const s = (state as ReadingState);
  if (s.lastMs !== null && now - s.lastMs > MAX_SILENCE_MS) {
    s.apres = null; s.livreLe = null;
  }
  if (s.apres === null) return { params: [`since_s=${RESUME_S}`], reprise: true };
  const params = [`after=${s.apres}`];
  if (s.livreLe) params.push(`delivered_after=${encodeURIComponent(s.livreLe)}`);
  return { params, reprise: false };
}

export function recordReading(state: ReadingState|null, r: UiRecentResponse|{ last_id: number|string, delivered_at?: string|null }|null|undefined, now: number) {
  const s = (state as ReadingState);
  if (!r || typeof r !== 'object') return;
  s.apres = r.last_id;
  const read = r.delivered_at ? Date.parse(r.delivered_at) : NaN;
  if (r.delivered_at) s.livreLe = Number.isNaN(read) ? r.delivered_at : new Date(read - RECEIPT_LAG_MS).toISOString();
  s.lastMs = now;
}

export function startBase(r: { items: Array<{ id: number }>, last_id: number|string }): number|string {
  return r.items.length ? r.items[0].id - 1 : r.last_id;
}

export function createReread(): { lastMs: number|null } { return { lastMs: null }; }

export function mustReread(state: { lastMs: number|null }, isMissing: boolean, now: number): boolean {
  if (!isMissing) return false;
  if (state.lastMs !== null && now - state.lastMs < ELECTRONS.relectureMs) return false;
  state.lastMs = now;
  return true;
}

export { REREAD_MIN_GAP_MS, REREAD_BUSY_RETRY_MS, rereadDecision } from '../core/change-pure.ts';

export function createWaiter<T>(): { items: Array<{ e: T, expire: number }> } { return { items: [] }; }

export function retain<T>(waiting: { items: Array<{ e: T, expire: number }> }, eventList: T[], now: number) {
  for (const e of eventList) waiting.items.push({ e, expire: now + ELECTRONS.attenteTraitMs });
}

export function takeBack<T>(waiting: { items: Array<{ e: T, expire: number }> }, resolve: (e: T) => string|null, now: number): Array<T & { lien: string }> {
    const ready: Array<T & { lien: string }> = [];
  waiting.items = waiting.items.filter((x) => {
    if (now > x.expire) return false;
    const link = resolve(x.e);
    if (link) { ready.push({ ...x.e, lien: link }); return false; }
    return true;
  });
  return ready;
}
