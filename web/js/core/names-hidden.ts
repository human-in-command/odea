import { tp } from '../i18n/i18n-pure.ts';
import { viewForPathHead } from '../shell/screens-pure.ts';
import { unfilteredPath } from './context-filter-pure.ts';
import { errorStatus, isAbortError, missedTick } from './core-pure.ts';
import type { ReadOptions } from './core-pure.ts';
import { createNameMask } from './names-hidden-pure.ts';
import type { NameMask } from './names-hidden-pure.ts';
import type { KnownPlaces } from './names-hidden-book-pure.ts';
import { canonicalPath, pathParts } from './paths-pure.ts';
import { TOOLS } from './tools.ts';
import type { Apiv3ModelCatalogResponse } from '../../../tests/front/types/api.generated.js';

type Call = (method: string, path: string, body?: unknown, opts?: ReadOptions) => Promise<any>;
type Refusal = new (status: number, body: unknown) => Error;
interface Held { on: boolean; known: KnownPlaces; view: unknown }

const STORE = 'odea.names_hidden';
const SCREEN = 'reseau';
const CATALOG = '/api/v3/ui/catalog', VERSION = '/api/v3/ui/version';
const MASKED_ROUTES = ['/api/v3/ui/session', '/api/v3/ui/overview', '/api/v3/ui/sessions', '/api/v3/ui/recent',
  '/api/v3/ui/message-history', '/api/v3/activity', '/api/v3/activity/history', '/api/v3/pulse'];
const SIGN_IN = ['/api/v3/ui/login', '/api/v3/ui/login/passkey/options', '/api/v3/ui/login/passkey/verify', '/api/v3/ui/logout'];

export const isNetworkPath = (path: string): boolean => {
  const [head] = pathParts(canonicalPath(path) ?? path);
  return viewForPathHead(head) === SCREEN;
};

function readHeld(): Held | null {
  try {
    const held = JSON.parse(globalThis.sessionStorage?.getItem(STORE) || 'null') as Held | null;
    if (held && isNetworkPath(location.pathname)) return held;
    globalThis.sessionStorage?.removeItem(STORE);
  } catch { return null; }
  return null;
}

const held = readHeld();
const hidden = !!held?.on;
let mask: NameMask | null = null;
let opening: Promise<NameMask> | null = null;
let readCatalog: () => Promise<Apiv3ModelCatalogResponse | null> = async () => null;

if (hidden) document.documentElement.classList.add('names-hidden');

export const namesHidden = (): boolean => hidden;

function keep(next: Held | null) {
  if (!next) { sessionStorage.removeItem(STORE); return; }
  try {
    sessionStorage.setItem(STORE, JSON.stringify(next));
  } catch {
    sessionStorage.setItem(STORE, JSON.stringify({ ...next, view: null }));
  }
}

export function openMask(): Promise<NameMask> {
  opening ||= readCatalog().catch(() => null).then((catalog) => {
    if (!catalog) opening = null;
    const { tools, providers, models } = catalog || {};
    mask = createNameMask({
      tools: [...Object.keys(TOOLS), ...Object.keys(tools || {})],
      toolLabels: [...Object.values(TOOLS), ...Object.values(tools || {})].map((tool) => ('display_name' in tool ? tool.display_name : tool.name)),
      providers: Object.keys(providers || {}),
      models: Object.keys(models || {}),
    }, tp, hidden ? held?.known : undefined);
    return mask;
  });
  return opening;
}

export function takeHeldView(): unknown {
  const view = held?.view ?? null;
  if (held) { held.view = null; keep(hidden ? held : null); }
  return view;
}

export async function hideNames(viewFor: (mask: NameMask) => unknown): Promise<void> {
  const names = await openMask(), view = viewFor(names);
  keep({ on: true, known: names.places(), view });
  location.reload();
}

export function showNames(viewFor?: (mask: NameMask) => unknown): void {
  keep(viewFor && mask ? { on: false, known: {}, view: viewFor(mask) } : null);
  location.reload();
}

const refusal = () => ({ error: 'names_hidden', why: tp('names.refused_why'), what_to_do: tp('names.refused_todo') });

const countOf = (known: KnownPlaces): number => Object.values(known).reduce((sum, names) => sum + names.length, 0);

function shown(names: NameMask, reply: unknown): unknown {
  const out = names.masked(reply), known = names.places();
  if (held && countOf(known) !== countOf(held.known)) { held.known = known; keep(held); }
  return out;
}

export function shieldNames(call: Call, ApiError: Refusal): Call {
  readCatalog = () => call('GET', unfilteredPath(CATALOG));
  if (!hidden) return call;
  return async (method, path, body, opts) => {
    const [route, query] = path.split('?');
    if (method !== 'GET' ? SIGN_IN.includes(route) : route === CATALOG || route === VERSION) return call(method, path, body, opts);
    if (method !== 'GET' || !MASKED_ROUTES.includes(route)) throw new ApiError(403, refusal());
    const names = await openMask(), asked = new URLSearchParams(query), after = asked.get('after');
    if (after) asked.set('after', names.original(after) ?? after);
    try {
      return shown(names, await call(method, after ? `${route}?${asked}` : path, body, opts));
    } catch (e) {
      const status = errorStatus(e);
      if (isAbortError(e) || missedTick(e) || status === undefined) throw e;
      throw new ApiError(status, { error: 'names_hidden_error' });
    }
  };
}

export function refuseWhileHidden(ApiError: Refusal): void {
  if (hidden) throw new ApiError(403, refusal());
}

export function shownLive<T>(value: T): T | null {
  if (!hidden) return value;
  return mask ? mask.masked(value) as T : null;
}
