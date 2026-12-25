// @ts-check

/** @typedef {import('./usage-explore-pure.js').ExploreFilterState} ExploreFilterState */

/**
 * Metric and groupBy only format Explorer client-side and never affect the 24h top summary (#1530).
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
 * Every response already includes all five metrics, so switching metric needs no fetch (#1530).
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
 * Pause background refreshes during active interaction or non-default exploration (#1530).
 * @param {ExploreFilterState | null | undefined} filter
 * @param {boolean} interactionActive
 * @returns {boolean}
 */
export function shouldBackgroundRefreshExplore(filter, interactionActive) {
  if (interactionActive) return false;
  return isUnfiltered24hFilter(filter);
}

/**
 * Filtered responses never overwrite the 24h top summary.
 * @param {ExploreFilterState | null | undefined} filter
 * @param {boolean} includeSubscriptions
 * @returns {boolean}
 */
export function shouldUpdateUsageTop(filter, includeSubscriptions) {
  return includeSubscriptions === true && isUnfiltered24hFilter(filter);
}
