// @ts-check
/*
 * Odea v2 — usage-explore-view-pure.js: pure client-side view helpers for the
 * Usage exploration screen (#1550): session pagination, instant metric
 * recomputation matching the server domain rules, non-destructive filter option
 * merging (`filter_options` + active-window accumulator), Paris datetime-local
 * parsing, and navigation URL synchronization. Zero DOM, zero browser globals.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare} Apiv3UsageCompare */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageFilterAccountOption} Apiv3UsageFilterAccountOption */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMeasureTotals} Apiv3UsageMeasureTotals */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {Reply<'GET /api/v3/ui/usage'>} UiUsageResponse */
/** @typedef {NonNullable<UiUsageResponse['sessions']>[number]} UiUsageSessionItem */
/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */

/**
 * @typedef {object} ExploreFilterOptionsCache
 * @property {string} windowKey
 * @property {Map<number, string>} accounts
 * @property {Set<string>} projects
 * @property {Set<string>} tools
 */

/**
 * @typedef {object} PaginatedExploreSessions
 * @property {UiUsageSessionItem[]} items
 * @property {number} total
 * @property {number} shown
 * @property {number} remaining
 * @property {boolean} hasMore
 */

import { parisParts } from '../core/formats-pure.js';
import { toolDisplayName } from '../core/outils.js';
import {
  buildExploreUrlPath,
  measureFieldValue,
  parseExploreUrlSearch,
} from './usage-explore-pure.js';

export const EXPLORE_SESSIONS_PAGE_SIZE = 50;

const LOCAL_DT_RE = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/;

/**
 * Slices a session list to `visibleLimit` while keeping total/remaining metadata intact.
 * The full `sessions` list stays untouched so `sum(sessions) == compare.total` holds.
 * @param {UiUsageSessionItem[] | null | undefined} sessions
 * @param {number} [visibleLimit]
 * @returns {PaginatedExploreSessions}
 */
export function paginateExploreSessions(sessions, visibleLimit = EXPLORE_SESSIONS_PAGE_SIZE) {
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

/**
 * Computes the next visible session limit after clicking "Show more".
 * @param {number} currentLimit
 * @param {number} total
 * @param {number} [pageSize]
 * @returns {number}
 */
export function nextSessionsVisibleLimit(currentLimit, total, pageSize = EXPLORE_SESSIONS_PAGE_SIZE) {
  const step = Number.isFinite(pageSize) && pageSize > 0 ? Math.trunc(pageSize) : EXPLORE_SESSIONS_PAGE_SIZE;
  const cur = Number.isFinite(currentLimit) && currentLimit > 0 ? Math.trunc(currentLimit) : step;
  const max = Number.isFinite(total) && total >= 0 ? Math.trunc(total) : cur + step;
  return Math.min(max, cur + step);
}

/**
 * Parses a `datetime-local` input (`YYYY-MM-DDTHH:mm[:ss]`) as `Europe/Paris` wall-clock
 * time and returns its UTC ISO-8601 string. Exact inverse of `toParisDateTimeInput`,
 * independent of the browser/host local timezone. If `raw` already carries a timezone
 * (`Z` or `±HH:MM`), parses it directly as an instant.
 * @param {string | null | undefined} raw
 * @returns {string | null}
 */
export function parseParisDateTimeInput(raw) {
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
    const p = parisParts(new Date(guess));
    const parisAsUtc = Date.UTC(
      Number(p.year),
      Number(p.month) - 1,
      Number(p.day),
      Number(p.hour),
      Number(p.minute),
      Number(p.second),
    );
    const diff = targetAsUtc - parisAsUtc;
    if (diff === 0) break;
    guess += diff;
  }
  return Number.isFinite(guess) ? new Date(guess).toISOString() : null;
}

/**
 * Validates a pair of `datetime-local` inputs in `Europe/Paris` time.
 * @param {string} fromRaw
 * @param {string} toRaw
 * @returns {{ ok: true, from: string, to: string } | { ok: false, from: null, to: null }}
 */
export function validateParisDateTimeRange(fromRaw, toRaw) {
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

/** @param {Apiv3UsageMeasureTotals | null | undefined} m @returns {number} */
function measureTotalTokens(m) {
  if (!m) return 0;
  let total = 0;
  if (m.input != null && Number.isFinite(m.input)) total += m.input;
  if (m.output != null && Number.isFinite(m.output)) total += m.output;
  if (m.cache_read != null && Number.isFinite(m.cache_read)) total += m.cache_read;
  if (m.cache_write != null && Number.isFinite(m.cache_write)) total += m.cache_write;
  return total;
}

/**
 * Compares two measure rows using the exact server domain order
 * (`server/internal/domain/usage_screen_engine.go::compareMeasureSort`):
 * non-null metric first, higher metric value, higher total tokens, higher session count,
 * then ascending key.
 * @param {Apiv3UsageMeasureTotals | null | undefined} a
 * @param {Apiv3UsageMeasureTotals | null | undefined} b
 * @param {Apiv3UsageMetric} metric
 * @param {number} sessA
 * @param {number} sessB
 * @param {string} keyA
 * @param {string} keyB
 * @returns {number}
 */
export function compareMeasureRowsOrder(a, b, metric, sessA, sessB, keyA, keyB) {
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

/**
 * Recomputes Compare row ordering and `share_pct` client-side for `metric`,
 * matching `buildUsageCompare` in `server/internal/domain/usage_screen_engine.go`.
 * Returns a fresh copy without mutating `compare`.
 * @param {Apiv3UsageCompare | null | undefined} compare
 * @param {Apiv3UsageMetric} metric
 * @returns {Apiv3UsageCompare | null}
 */
export function recomputeCompareForMetric(compare, metric) {
  if (!compare) return null;
  const rawRows = Array.isArray(compare.rows) ? compare.rows : [];
  const totalField = measureFieldValue(compare.total, metric);
  const totalVal = totalField.value;
  const canComputeShare = !totalField.partial && totalVal != null && totalVal > 0;

  /** @type {Apiv3UsageCompareRow[]} */
  const rows = rawRows.map((r) => {
    const rowVal = measureFieldValue(r.measures, metric).value;
    /** @type {number | null} */
    let sharePct = null;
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

/**
 * Window identity for non-destructive option caching: depends only on the time window
 * (preset or custom range), never on facet filters, slice, metric, or groupBy.
 * @param {ExploreFilterState} filter
 * @returns {string}
 */
export function exploreWindowCacheKey(filter) {
  if (filter.window === 'custom') {
    return `custom:${filter.from || ''}:${filter.to || ''}`;
  }
  return `win:${filter.window}`;
}

/**
 * Creates an empty filter-options cache for a window.
 * @param {string} [windowKey]
 * @returns {ExploreFilterOptionsCache}
 */
export function createExploreFilterOptionsCache(windowKey = '') {
  return {
    windowKey,
    accounts: new Map(),
    projects: new Set(),
    tools: new Set(),
  };
}

/** @param {string} label @param {number} id @returns {boolean} */
function isFallbackAccountLabel(label, id) {
  return label === `#${id}` || label === `account #${id}`;
}

/**
 * Stores an account label in `map`, never overwriting a real label with a `#id` placeholder.
 * @param {Map<number, string>} map
 * @param {number | null | undefined} id
 * @param {string | null | undefined} rawLabel
 */
function putAccountLabel(map, id, rawLabel) {
  if (!id || id <= 0) return;
  const lbl = String(rawLabel || '').trim();
  const next = lbl || `#${id}`;
  const existing = map.get(id);
  if (!existing || (isFallbackAccountLabel(existing, id) && !isFallbackAccountLabel(next, id))) {
    map.set(id, next);
  }
}

/**
 * Ingests accounts, projects, and tools from `response` (preferring PR 1's
 * `filter_options`, supplemented by subscriptions, repositories, sessions, and compare rows)
 * into a fresh cache snapshot.
 * @param {ExploreFilterOptionsCache | null | undefined} prevCache
 * @param {UiUsageResponse | null | undefined} response
 * @param {ExploreFilterState} filter
 * @returns {ExploreFilterOptionsCache}
 */
export function mergeExploreFilterOptionsCache(prevCache, response, filter) {
  const windowKey = exploreWindowCacheKey(filter);
  const sameWindow = Boolean(prevCache && prevCache.windowKey === windowKey);
  /** @type {ExploreFilterOptionsCache} */
  const next = {
    windowKey,
    accounts: sameWindow && prevCache ? new Map(prevCache.accounts) : new Map(),
    projects: sameWindow && prevCache ? new Set(prevCache.projects) : new Set(),
    tools: sameWindow && prevCache ? new Set(prevCache.tools) : new Set(),
  };

  // Preserve the human label of an actively selected account across window changes so `#id`
  // never flashes when switching to an empty window.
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

/**
 * Resolves sorted non-destructive dropdown options (accounts, projects, tools) for the
 * filter bar without mutating `cache`.
 * @param {UiUsageResponse | null | undefined} response
 * @param {ExploreFilterState} filter
 * @param {ExploreFilterOptionsCache | null | undefined} [cache]
 * @returns {{ accounts: Apiv3UsageFilterAccountOption[], projects: string[], tools: string[] }}
 */
export function resolveExploreFilterOptions(response, filter, cache) {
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

/**
 * Resolves the target filter state and whether the browser URL needs re-syncing when
 * navigating back to `/usage` (tab click, deep link, or browser Back/Forward).
 * @param {{
 *   currentFilter: ExploreFilterState,
 *   locationSearch: string,
 *   isPopState: boolean,
 * }} input
 * @returns {{ filter: ExploreFilterState, syncUrlNeeded: boolean }}
 */
export function resolveExploreNavigationFilter({ currentFilter, locationSearch, isPopState }) {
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
