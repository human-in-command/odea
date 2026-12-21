// @ts-check
/*
 * Odea v2 — usage-calls-pure.js: pure request-planning rules for the Usage screen (#1530).
 * Decides when the top summary shares the Explorer's single initial fetch and when an
 * Explorer gesture skips subscription recomputation or skips fetching altogether.
 * Zero DOM, zero browser globals, zero network.
 */

/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */

/**
 * Returns true when `filter` represents the unfiltered 24h window that also
 * satisfies the Usage top summary (points 1–4). Metric and groupBy only
 * reorder/format Explorer panels and do not alter the 24h top summary.
 * @param {ExploreFilterState | null | undefined} filter
 * @returns {boolean}
 */
export function isUnfiltered24hFilter(filter) {
  if (!filter) return true;
  if (filter.window !== '24h') return false;
  if (filter.from || filter.to) return false;
  if (filter.sliceFrom || filter.sliceTo) return false;
  if (filter.billingTier) return false;
  if (filter.toolAccountId && filter.toolAccountId > 0) return false;
  if (filter.project || filter.tool || filter.level) return false;
  return true;
}

/**
 * Returns true when two ExploreFilterState values produce the exact same query.
 * @param {ExploreFilterState | null | undefined} a
 * @param {ExploreFilterState | null | undefined} b
 * @returns {boolean}
 */
export function exploreFilterEquals(a, b) {
  if (a === b) return true;
  if (!a || !b) return false;
  return a.window === b.window
    && (a.from || null) === (b.from || null)
    && (a.to || null) === (b.to || null)
    && (a.sliceFrom || null) === (b.sliceFrom || null)
    && (a.sliceTo || null) === (b.sliceTo || null)
    && (a.billingTier || null) === (b.billingTier || null)
    && (a.toolAccountId || null) === (b.toolAccountId || null)
    && (a.project || null) === (b.project || null)
    && (a.tool || null) === (b.tool || null)
    && (a.level || null) === (b.level || null)
    && a.metric === b.metric
    && a.groupBy === b.groupBy;
}

/**
 * Plans the `GET /api/v3/ui/usage` requests when the Usage screen opens or refreshes.
 * When the Explorer is on the unfiltered 24h view, a single request with subscriptions
 * serves both the top summary and Explorer.
 * @param {ExploreFilterState | null | undefined} filter
 * @returns {{ fetchTopSeparately: boolean, exploreIncludeSubscriptions: boolean }}
 */
export function planUsageOpenRequests(filter) {
  if (isUnfiltered24hFilter(filter)) {
    return { fetchTopSeparately: false, exploreIncludeSubscriptions: true };
  }
  return { fetchTopSeparately: true, exploreIncludeSubscriptions: false };
}

/**
 * Returns true when only `metric` changed between `a` and `b`.
 * Switching metric (`calls`/`input`/`cache_write`/`cache_read`/`output`) is resolved
 * instantaneously client-side because every response already carries all five metrics.
 * @param {ExploreFilterState | null | undefined} a
 * @param {ExploreFilterState | null | undefined} b
 * @returns {boolean}
 */
export function isMetricOnlyChange(a, b) {
  if (!a || !b) return false;
  if (a.metric === b.metric) return false;
  return a.window === b.window
    && (a.from || null) === (b.from || null)
    && (a.to || null) === (b.to || null)
    && (a.sliceFrom || null) === (b.sliceFrom || null)
    && (a.sliceTo || null) === (b.sliceTo || null)
    && (a.billingTier || null) === (b.billingTier || null)
    && (a.toolAccountId || null) === (b.toolAccountId || null)
    && (a.project || null) === (b.project || null)
    && (a.tool || null) === (b.tool || null)
    && (a.level || null) === (b.level || null)
    && a.groupBy === b.groupBy;
}

/**
 * Plans the `GET /api/v3/ui/usage` request(s) for an Explorer click/gesture.
 * No-op clicks and metric-only switches issue zero server requests. When `hasTopData` is
 * false on a changed filter that requires a fetch:
 * - unfiltered 24h clicks fetch once with subscriptions (serving both top and Explorer);
 * - filtered clicks fetch Explorer without subscriptions plus a separate unfiltered 24h top fetch.
 * When `hasTopData` is true, changed filters only fetch Explorer without subscriptions.
 * @param {ExploreFilterState} currentFilter
 * @param {ExploreFilterState} nextFilter
 * @param {boolean} hasTopData
 * @returns {{ shouldFetch: boolean, metricOnly: boolean, includeSubscriptions: boolean, fetchTopSeparately: boolean }}
 */
export function planExplorerGesture(currentFilter, nextFilter, hasTopData) {
  if (exploreFilterEquals(currentFilter, nextFilter)) {
    return { shouldFetch: false, metricOnly: false, includeSubscriptions: false, fetchTopSeparately: false };
  }
  if (isMetricOnlyChange(currentFilter, nextFilter)) {
    return { shouldFetch: false, metricOnly: true, includeSubscriptions: false, fetchTopSeparately: false };
  }
  if (!hasTopData) {
    if (isUnfiltered24hFilter(nextFilter)) {
      return { shouldFetch: true, metricOnly: false, includeSubscriptions: true, fetchTopSeparately: false };
    }
    return { shouldFetch: true, metricOnly: false, includeSubscriptions: false, fetchTopSeparately: true };
  }
  return { shouldFetch: true, metricOnly: false, includeSubscriptions: false, fetchTopSeparately: false };
}

/**
 * Returns true when a background refresh (`odea:change` stream or periodic poll,
 * `full === false`) should fetch Explorer data. Skips refreshes while the user interacts
 * with a control (open `<select>`, custom range popover, chart drag/hover) or while any
 * exploration filter/range/slice is active. Explicit navigation (`full === true`) and
 * stale context-filter returns bypass this guard.
 * @param {ExploreFilterState | null | undefined} filter
 * @param {boolean} interactionActive
 * @returns {boolean}
 */
export function shouldBackgroundRefreshExplore(filter, interactionActive) {
  if (interactionActive) return false;
  return isUnfiltered24hFilter(filter);
}

/**
 * Returns true only for an unfiltered 24h response with subscriptions.
 * A filtered response never updates the top summary.
 * @param {ExploreFilterState | null | undefined} filter
 * @param {boolean} includeSubscriptions
 * @returns {boolean}
 */
export function shouldUpdateUsageTop(filter, includeSubscriptions) {
  return includeSubscriptions === true && isUnfiltered24hFilter(filter);
}
