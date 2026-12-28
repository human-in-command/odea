
export type Apiv3UsageCompare = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare;
export type Apiv3UsageCompareRow = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow;
export type Apiv3UsageFilterAccountOption = import('../../../tests/front/types/api.generated.js').Apiv3UsageFilterAccountOption;
export type Apiv3UsageMeasureTotals = import('../../../tests/front/types/api.generated.js').Apiv3UsageMeasureTotals;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
export type UiUsageResponse = Reply<'GET /api/v3/ui/usage'>;
export type UiUsageSessionItem = NonNullable<UiUsageResponse['sessions']>[number];
export type ExploreFilterState = import('./usage-explore-pure.ts').ExploreFilterState;

export type ExploreFilterOptionsCache = {
  windowKey: string;
  accounts: Map<number, string>;
  projects: Set<string>;
  tools: Set<string>;
};

export type PaginatedExploreSessions = {
  items: UiUsageSessionItem[];
  total: number;
  shown: number;
  remaining: number;
  hasMore: boolean;
};

import { instanceParts } from '../core/formats-pure.ts';
import { toolDisplayName } from '../core/tools.ts';
import {
  buildExploreUrlPath,
  measureFieldValue,
  parseExploreUrlSearch,
} from './usage-explore-pure.ts';

export const EXPLORE_SESSIONS_PAGE_SIZE = 50;

const LOCAL_DT_RE = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/;

/** Slice display only; keep full list intact for `sum(sessions) == compare.total` (#1550). */
export function paginateExploreSessions(sessions: UiUsageSessionItem[] | null | undefined, visibleLimit: number = EXPLORE_SESSIONS_PAGE_SIZE): PaginatedExploreSessions {
  const list = Array.isArray(sessions) ? sessions : [];
  const total = list.length;
  const bound = Number.isFinite(visibleLimit) && visibleLimit > 0
    ? Math.trunc(visibleLimit)
    : EXPLORE_SESSIONS_PAGE_SIZE;
  const shown = Math.min(total, bound);
  const remaining = Math.max(0, total - shown);
  return {
    items: list.slice(0, shown),
    total,
    shown,
    remaining,
    hasMore: remaining > 0,
  };
}

export function nextSessionsVisibleLimit(currentLimit: number, total: number, pageSize: number = EXPLORE_SESSIONS_PAGE_SIZE): number {
  const step = Number.isFinite(pageSize) && pageSize > 0 ? Math.trunc(pageSize) : EXPLORE_SESSIONS_PAGE_SIZE;
  const cur = Number.isFinite(currentLimit) && currentLimit > 0 ? Math.trunc(currentLimit) : step;
  const max = Number.isFinite(total) && total >= 0 ? Math.trunc(total) : cur + step;
  return Math.min(max, cur + step);
}

/** Exact inverse of `toParisDateTimeInput`, independent of browser timezone (#1550). */
export function parseParisDateTimeInput(raw: string | null | undefined): string | null {
  const s = String(raw || '').trim();
  if (!s) return null;
  if (/(?:Z|[+-]\d{2}:?\d{2})$/i.test(s)) {
    const ms = Date.parse(s);
    return Number.isFinite(ms) ? new Date(ms).toISOString() : null;
  }
  const m = LOCAL_DT_RE.exec(s);
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const hour = Number(m[4]);
  const minute = Number(m[5]);
  const second = m[6] ? Number(m[6]) : 0;
  if (month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 || second > 59) {
    return null;
  }
  const targetAsUtc = Date.UTC(year, month - 1, day, hour, minute, second);
  const check = new Date(targetAsUtc);
  if (
    check.getUTCFullYear() !== year
    || check.getUTCMonth() !== month - 1
    || check.getUTCDate() !== day
  ) {
    return null;
  }

  let guess = targetAsUtc;
  for (let i = 0; i < 3; i += 1) {
    const p = instanceParts(new Date(guess));
    const instanceAsUtc = Date.UTC(
      Number(p.year),
      Number(p.month) - 1,
      Number(p.day),
      Number(p.hour),
      Number(p.minute),
      Number(p.second),
    );
    const diff = targetAsUtc - instanceAsUtc;
    if (diff === 0) break;
    guess += diff;
  }
  return Number.isFinite(guess) ? new Date(guess).toISOString() : null;
}

export function validateParisDateTimeRange(fromRaw: string, toRaw: string): { ok: true, from: string, to: string } | { ok: false, from: null, to: null } {
  const from = parseParisDateTimeInput(fromRaw);
  const to = parseParisDateTimeInput(toRaw);
  if (!from || !to) return { ok: false, from: null, to: null };
  const fMs = Date.parse(from);
  const tMs = Date.parse(to);
  if (!Number.isFinite(fMs) || !Number.isFinite(tMs) || fMs >= tMs) {
    return { ok: false, from: null, to: null };
  }
  return { ok: true, from, to };
}

function measureTotalTokens(m: Apiv3UsageMeasureTotals | null | undefined): number {
  if (!m) return 0;
  let total = 0;
  if (m.input != null && Number.isFinite(m.input)) total += m.input;
  if (m.output != null && Number.isFinite(m.output)) total += m.output;
  if (m.cache_read != null && Number.isFinite(m.cache_read)) total += m.cache_read;
  if (m.cache_write != null && Number.isFinite(m.cache_write)) total += m.cache_write;
  return total;
}

/** Parity with `server/internal/domain/usage_screen_engine.go::compareMeasureSort`. */
export function compareMeasureRowsOrder(a: Apiv3UsageMeasureTotals | null | undefined, b: Apiv3UsageMeasureTotals | null | undefined, metric: Apiv3UsageMetric, sessA: number, sessB: number, keyA: string, keyB: string): number {
  const va = measureFieldValue(a, metric).value;
  const vb = measureFieldValue(b, metric).value;
  const aNull = va == null;
  const bNull = vb == null;
  if (aNull !== bNull) return aNull ? 1 : -1;
  if (va != null && vb != null && va !== vb) return vb - va;
  const ta = measureTotalTokens(a);
  const tb = measureTotalTokens(b);
  if (ta !== tb) return tb - ta;
  if (sessA !== sessB) return sessB - sessA;
  if (keyA < keyB) return -1;
  if (keyA > keyB) return 1;
  return 0;
}

/** Parity with `buildUsageCompare` in `server/internal/domain/usage_screen_engine.go`; non-mutating. */
export function recomputeCompareForMetric(compare: Apiv3UsageCompare | null | undefined, metric: Apiv3UsageMetric): Apiv3UsageCompare | null {
  if (!compare) return null;
  const rawRows = Array.isArray(compare.rows) ? compare.rows : [];
  const totalField = measureFieldValue(compare.total, metric);
  const totalVal = totalField.value;
  const canComputeShare = !totalField.partial && totalVal != null && totalVal > 0;

  const rows: Apiv3UsageCompareRow[] = rawRows.map((r) => {
    const rowVal = measureFieldValue(r.measures, metric).value;
    let sharePct: number | null = null;
    if (canComputeShare && rowVal != null && totalVal != null && totalVal > 0) {
      sharePct = Math.round((rowVal * 100 / totalVal) * 10) / 10;
    }
    return { ...r, share_pct: sharePct };
  });

  rows.sort((a, b) => compareMeasureRowsOrder(
    a.measures, b.measures, metric, a.sessions, b.sessions, a.key, b.key,
  ));

  return { ...compare, rows };
}

/** Cache options per time window only so facet filters never hide sibling options (#1550). */
export function exploreWindowCacheKey(filter: ExploreFilterState): string {
  if (filter.window === 'custom') {
    return `custom:${filter.from || ''}:${filter.to || ''}`;
  }
  return `win:${filter.window}`;
}

export function createExploreFilterOptionsCache(windowKey: string = ''): ExploreFilterOptionsCache {
  return {
    windowKey,
    accounts: new Map(),
    projects: new Set(),
    tools: new Set(),
  };
}

function isFallbackAccountLabel(label: string, id: number): boolean {
  return label === `#${id}` || label === `account #${id}`;
}

/** Never overwrite a real label with a `#id` placeholder. */
function putAccountLabel(map: Map<number, string>, id: number | null | undefined, rawLabel: string | null | undefined) {
  if (!id || id <= 0) return;
  const lbl = String(rawLabel || '').trim();
  const next = lbl || `#${id}`;
  const existing = map.get(id);
  if (!existing || (isFallbackAccountLabel(existing, id) && !isFallbackAccountLabel(next, id))) {
    map.set(id, next);
  }
}

export function mergeExploreFilterOptionsCache(prevCache: ExploreFilterOptionsCache | null | undefined, response: UiUsageResponse | null | undefined, filter: ExploreFilterState): ExploreFilterOptionsCache {
  const windowKey = exploreWindowCacheKey(filter);
  const sameWindow = Boolean(prevCache && prevCache.windowKey === windowKey);
  const next: ExploreFilterOptionsCache = {
    windowKey,
    accounts: sameWindow && prevCache ? new Map(prevCache.accounts) : new Map(),
    projects: sameWindow && prevCache ? new Set(prevCache.projects) : new Set(),
    tools: sameWindow && prevCache ? new Set(prevCache.tools) : new Set(),
  };

  // Keep selected account label across window changes so #id never flashes on empty windows.
  if (!sameWindow && prevCache && filter.toolAccountId) {
    const known = prevCache.accounts.get(filter.toolAccountId);
    if (known && !isFallbackAccountLabel(known, filter.toolAccountId)) {
      next.accounts.set(filter.toolAccountId, known);
    }
  }

  if (!response) return next;

  const fo = response.filter_options;
  if (fo) {
    if (Array.isArray(fo.accounts)) {
      for (const a of fo.accounts) {
        if (a && a.id > 0) putAccountLabel(next.accounts, a.id, a.label);
      }
    }
    if (Array.isArray(fo.projects)) {
      for (const p of fo.projects) {
        const clean = String(p || '').trim();
        if (clean) next.projects.add(clean);
      }
    }
    if (Array.isArray(fo.tools)) {
      for (const tl of fo.tools) {
        const clean = String(tl || '').trim().toLowerCase();
        if (clean) next.tools.add(clean);
      }
    }
  }

  const subs = response.subscriptions;
  if (subs) {
    for (const w of Array.isArray(subs.paid) ? subs.paid : []) {
      putAccountLabel(next.accounts, w.tool_account_id, w.account_label || w.provider);
    }
    for (const a of Array.isArray(subs.free) ? subs.free : []) {
      putAccountLabel(next.accounts, a.tool_account_id, a.account_label || a.provider);
    }
    for (const a of Array.isArray(subs.local) ? subs.local : []) {
      putAccountLabel(next.accounts, a.tool_account_id, a.account_label || a.provider);
    }
  }

  for (const s of Array.isArray(response.sessions) ? response.sessions : []) {
    if (s.tool_account_id && s.tool_account_id > 0) {
      putAccountLabel(next.accounts, s.tool_account_id, s.account_label || s.provider);
    }
    if (s.repository && s.repository.trim()) next.projects.add(s.repository.trim());
    if (s.tool && s.tool.trim()) next.tools.add(s.tool.trim().toLowerCase());
  }

  const compareRows = (response.compare && Array.isArray(response.compare.rows)) ? response.compare.rows : [];
  for (const r of compareRows) {
    if (r.tool_account_id && r.tool_account_id > 0) {
      putAccountLabel(next.accounts, r.tool_account_id, r.label);
    }
  }

  for (const repo of Array.isArray(response.repositories) ? response.repositories : []) {
    const name = String(repo && repo.name ? repo.name : '').trim();
    if (name && name !== '?') next.projects.add(name);
  }

  return next;
}

export function resolveExploreFilterOptions(response: UiUsageResponse | null | undefined, filter: ExploreFilterState, cache?: ExploreFilterOptionsCache | null | undefined): { accounts: Apiv3UsageFilterAccountOption[], projects: string[], tools: string[] } {
  const merged = mergeExploreFilterOptionsCache(cache, response, filter);
  if (filter.toolAccountId && !merged.accounts.has(filter.toolAccountId)) {
    merged.accounts.set(filter.toolAccountId, `#${filter.toolAccountId}`);
  }
  if (filter.project && !merged.projects.has(filter.project)) {
    merged.projects.add(filter.project);
  }
  if (filter.tool && !merged.tools.has(filter.tool)) {
    merged.tools.add(filter.tool);
  }

  const accounts = [...merged.accounts.entries()]
    .map(([id, label]) => ({ id, label }))
    .sort((a, b) => a.label.localeCompare(b.label));
  const projects = [...merged.projects].sort((a, b) => a.localeCompare(b));
  const tools = [...merged.tools].sort((a, b) => toolDisplayName(a).localeCompare(toolDisplayName(b)));
  return { accounts, projects, tools };
}

export function resolveExploreNavigationFilter({ currentFilter, locationSearch, isPopState }: {
   currentFilter: ExploreFilterState,
   locationSearch: string,
   isPopState: boolean,
 }): { filter: ExploreFilterState, syncUrlNeeded: boolean } {
  const cleanSearch = String(locationSearch || '').replace(/^\?/, '').trim();
  if (isPopState || cleanSearch !== '') {
    return {
      filter: parseExploreUrlSearch(locationSearch),
      syncUrlNeeded: false,
    };
  }
  const serialized = buildExploreUrlPath('/usage', currentFilter);
  return {
    filter: { ...currentFilter },
    syncUrlNeeded: serialized !== '/usage',
  };
}
