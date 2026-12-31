import { touchedField } from '../core/core-pure.ts';
import { formatHourMinute } from '../core/formats-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { DomainAccountKind } from '../../../tests/front/types/api.generated.js';

export const POLL_MS = 20000;

export const appEl = (typeof document !== 'undefined' ? document.querySelector('#app') : null) as HTMLElement;

export type CurrentUser = {
  id: number | null;
  login: string | null;
  display_name: string | null;
};

export type DocRef = { fil: number | string | null; doc: number };

export let current: string | null = null;
export let threadId: number | null = null;
export let docRef: DocRef | null = null;

export function setCurrent(v: string | null): void { current = v; }
export function setThreadId(v: number | null): void { threadId = v; }
export function setDocRef(v: DocRef | null): void { docRef = v; }

let platformAdmin = true;
let currentUser: CurrentUser | null = null;

export function isPlatformAdmin(): boolean { return platformAdmin; }
export function setPlatformAdmin(v: unknown): void { platformAdmin = !!v; }

let accountKind: DomainAccountKind | null = null;

export function getAccountKind(): DomainAccountKind { return accountKind || 'person'; }
export function switchesAccountKind(kind: DomainAccountKind): boolean { return accountKind !== null && accountKind !== kind; }
export function setAccountKind(kind: DomainAccountKind): void { accountKind = kind; }

export function getCurrentUser(): CurrentUser | null { return currentUser; }
export function setCurrentUser(user: { id?: number | null; user_id?: number | null; login?: string | null; display_name?: string | null } | null | undefined): void {
  if (!user) { currentUser = null; return; }
  currentUser = {
    id: user.id != null ? user.id : (user.user_id != null ? user.user_id : null),
    login: user.login || null,
    display_name: user.display_name || null,
  };
}

export function lockVisible(): boolean {
  const el = (typeof document !== 'undefined' ? document.querySelector('#lock') : null) as HTMLElement | null;
  return !!(el && !el.hidden);
}

let lockHandler: ((message?: string) => void) | null = null;

/** Registers the lock screen callback owned by app.ts. */
export function registerLockHandler(fn: (message?: string) => void): void { lockHandler = fn; }

/** Opens the lock screen with an optional status message. */
export function showLock(message?: string): void {
  if (lockHandler) lockHandler(message);
}

export function setBadge(n: number): void {
  if (typeof document === 'undefined') return;
  (document.querySelectorAll('[data-badge]') as NodeListOf<HTMLElement>).forEach((b) => {
    b.textContent = String(n);
    b.hidden = !n;
  });
}

export function busy(viewEl: HTMLElement | null | undefined): boolean {
  if (!viewEl) return false;
  if (viewEl.querySelector('.confirm:not([hidden])')) return true;
  // data-poll-free marks list filters restored by the view so focus/input never stalls polling.
  const free = (i: Element) => i.hasAttribute('data-poll-free');
  if (Array.from(viewEl.querySelectorAll('input')).some((i) => !free(i) && touchedField(i))) return true;
  const a = document.activeElement;
  return !!(a && viewEl.contains(a) && !free(a) && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA'));
}

export function stamp(): string {
  return tp('network.updated', { heure: formatHourMinute(new Date()) });
}

const pulseClock: { windowS: number; expireH: number; byType: Record<string, number> } = { windowS: 45, expireH: 72, byType: {} };

export function notePulseClock(page: { window_s?: number; expire_after_h?: number; sessions_by_type?: Record<string, number> } | null | undefined): void {
  if (!page) return;
  if (page.window_s) pulseClock.windowS = page.window_s;
  if (page.expire_after_h) pulseClock.expireH = page.expire_after_h;
  if (page.sessions_by_type) pulseClock.byType = page.sessions_by_type;
}
