// @ts-check

/**
 * @typedef {object} PendingDecisionItem
 * @property {string} id
 * @property {string} kind
 * @property {string | number | null} [machineId]
 * @property {string | undefined} machine
 * @property {string | undefined} label
 * @property {boolean} [enabled]
 * @property {string} [key]
 * @property {string | null} [detail]
 * @property {string | null} [at]
 * @property {string | null} [reason]
 * @property {string[]} [tools]
 * @property {string | null} [root]
 * @property {import('../../../tests/front/types/api.js').MachineChoiceBody|null} [body]
 */

/**
 * @typedef {object} PendingGroup
 * @property {string} key
 * @property {number|null} machineId
 * @property {string} machine
 * @property {PendingDecisionItem[]} items
 * @property {number} total
 * @property {PendingDecisionItem[]} safeItems
 * @property {boolean} canBulkApprove
 */

/**
 * @typedef {object} PendingViewState
 * @property {boolean} showAll
 * @property {boolean} showAllGroups
 * @property {Set.<string> | string[]} expandedGroups
 */

/**
 * @typedef {object} BulkApprovalResult
 * @property {PendingDecisionItem} item
 * @property {boolean} ok
 * @property {unknown} [error]
 */

import { PENDING_KINDS } from './machines-view-pure.js';

export const PENDING_GROUPS_VISIBLE = 2;

export const PENDING_ITEMS_PER_GROUP = 2;

// Enrollments are excluded: every enrollment must be examined individually.
const SAFE_BULK_KINDS = ['tool', 'root', 'repository'];

const PENDING_SUMMARY_KINDS = ['enrollment', 'tool', 'root', 'repository'];

/** @param {unknown} a @param {unknown} b @returns {number} */
const byText = (a, b) => String(a).localeCompare(String(b), 'fr', { sensitivity: 'base' });
/** @param {string} k @returns {number} */
const kindRank = (k) => {
  const i = PENDING_KINDS.indexOf(k);
  return i < 0 ? PENDING_KINDS.length : i;
};

/** @param {PendingDecisionItem|null|undefined} item @returns {item is PendingDecisionItem & {machineId: number}} */
export function isSafeBulkItem(item) {
  return !!item
    && typeof item === 'object'
    && SAFE_BULK_KINDS.includes(item.kind)
    && item.enabled === true
    && item.machineId != null
    && item.body != null
    && typeof item.body === 'object';
}

/**
 * @param {PendingDecisionItem|null|undefined} item
 * @returns {{machine_id: number, state: string, kind?: string, key?: string}|null}
 */
export function bulkApprovePayload(item) {
  if (!isSafeBulkItem(item)) return null;
  return { machine_id: item.machineId, state: 'confirmed', ...item.body };
}

/** @param {PendingDecisionItem[]|null} list @returns {Array.<{kind: string, count: number}>} */
export function pendingKindCounts(list) {
  const tally = new Map();
  for (const item of list || []) {
    if (!item || !item.kind) continue;
    tally.set(item.kind, (tally.get(item.kind) || 0) + 1);
  }
  return PENDING_SUMMARY_KINDS
    .map((kind) => ({ kind, count: tally.get(kind) || 0 }))
    .filter((entry) => entry.count > 0);
}

/**
 * Sorted stably by machine name so approving one item never reorders groups under the cursor.
 * @param {PendingDecisionItem[]|null} list
 * @returns {{enrollments: PendingDecisionItem[], groups: PendingGroup[], total: number}}
 */
export function groupPendingByMachine(list) {
  const enrollments = [];
  const byKey = new Map();
  for (const item of list || []) {
    if (!item) continue;
    if (item.kind === 'enrollment') {
      enrollments.push(item);
      continue;
    }
    const key = item.machineId != null ? String(item.machineId) : `name:${item.machine || ''}`;
    let group = byKey.get(key);
    if (!group) {
      group = { key, machineId: item.machineId ?? null, machine: item.machine || '', items: [] };
      byKey.set(key, group);
    }
    group.items.push(item);
  }
  const groups = [...byKey.values()]
    .sort((a, b) => byText(a.machine, b.machine))
    .map((g) => {
      const items = [...g.items].sort((a, b) => (kindRank(a.kind) - kindRank(b.kind)) || byText(a.label, b.label));
      const safeItems = items.filter(isSafeBulkItem);
      return {
        ...g,
        items,
        total: items.length,
        safeItems,
        canBulkApprove: safeItems.length >= 2,
      };
    });
  return {
    enrollments,
    groups,
    total: enrollments.length + groups.reduce((n, g) => n + g.total, 0),
  };
}

/**
 * @param {PendingViewState|null|undefined} prev
 * @param {PendingGroup[]|null} groups
 * @param {{maxGroups?: number, maxPerGroup?: number}} [opts]
 * @returns {PendingViewState}
 */
export function reconcilePendingView(
  prev,
  groups,
  { maxGroups = PENDING_GROUPS_VISIBLE, maxPerGroup = PENDING_ITEMS_PER_GROUP } = {},
) {
  /** @type {{showAll?: boolean, showAllGroups?: boolean, expandedGroups?: Set<string> | string[]}} */
  const p = prev && typeof prev === 'object' ? prev : {};
  const list = groups || [];
  const foldableKeys = new Set(list.filter((g) => g.items.length > maxPerGroup).map((g) => g.key));
  const rawExpanded = p.expandedGroups instanceof Set ? [...p.expandedGroups] : (Array.isArray(p.expandedGroups) ? p.expandedGroups : []);
  const expandedGroups = new Set(rawExpanded.filter((k) => foldableKeys.has(k)));
  const hasManyGroups = list.length > maxGroups;
  const anyFoldable = hasManyGroups || foldableKeys.size > 0;
  const showAll = anyFoldable && p.showAll === true;
  const showAllGroups = showAll || (hasManyGroups && p.showAllGroups === true);
  return { showAll, showAllGroups, expandedGroups };
}

/**
 * @param {PendingGroup[]|null} groups
 * @param {PendingViewState} [state]
 * @param {{maxGroups?: number, maxPerGroup?: number}} [opts]
 * @returns {{visibleGroups: Array.<PendingGroup & {canFold: boolean, expanded: boolean, visibleItems: PendingDecisionItem[], hiddenItemsCount: number}>, hiddenGroupsCount: number, hiddenGroupsItemsCount: number, anyFoldable: boolean, hasHiddenAnything: boolean, isFullyExpanded: boolean}}
 */
export function slicePendingGroups(
  groups,
  state = /** @type {PendingViewState} */ ({}),
  { maxGroups = PENDING_GROUPS_VISIBLE, maxPerGroup = PENDING_ITEMS_PER_GROUP } = {},
) {
  const list = groups || [];
  const showAll = !!state.showAll;
  const showAllGroups = showAll || !!state.showAllGroups;
  const expandedSet = state.expandedGroups instanceof Set
    ? state.expandedGroups
    : new Set(Array.isArray(state.expandedGroups) ? state.expandedGroups : []);
  const visibleCount = showAllGroups ? list.length : Math.min(list.length, maxGroups);
  const visibleGroups = list.slice(0, visibleCount).map((g) => {
    const canFold = g.items.length > maxPerGroup;
    const expanded = !canFold || showAll || expandedSet.has(g.key);
    const visibleItems = expanded ? g.items : g.items.slice(0, maxPerGroup);
    return {
      ...g,
      canFold,
      expanded,
      visibleItems,
      hiddenItemsCount: Math.max(0, g.items.length - visibleItems.length),
    };
  });
  const hiddenGroupsCount = Math.max(0, list.length - visibleGroups.length);
  const hiddenGroupsItemsCount = list.slice(visibleCount).reduce((sum, g) => sum + g.items.length, 0);
  const anyFoldable = list.length > maxGroups || list.some((g) => g.items.length > maxPerGroup);
  const hasHiddenAnything = hiddenGroupsCount > 0 || visibleGroups.some((g) => g.hiddenItemsCount > 0);
  return {
    visibleGroups,
    hiddenGroupsCount,
    hiddenGroupsItemsCount,
    anyFoldable,
    hasHiddenAnything,
    isFullyExpanded: anyFoldable && !hasHiddenAnything,
  };
}

/**
 * @param {BulkApprovalResult[]|null} results
 * @returns {{total: number, succeeded: number, failed: Array.<{item: PendingDecisionItem, error: unknown}>, firstError: unknown}}
 */
export function summarizeBulkResult(results) {
  const list = results || [];
  let succeeded = 0;
  const failed = [];
  for (const r of list) {
    if (r && r.ok) succeeded += 1;
    else if (r) failed.push({ item: r.item, error: r.error || null });
  }
  return {
    total: list.length,
    succeeded,
    failed,
    firstError: failed.length ? failed[0].error : null,
  };
}

/**
 * @param {PendingGroup[]|null} groups
 * @param {string} groupKey
 * @returns {string}
 */
export function focusAfterGroupBulk(groups, groupKey) {
  const list = groups || [];
  const idx = list.findIndex((g) => g.key === groupKey);
  if (idx < 0) return 'title';
  const next = list[idx + 1] || list[idx - 1] || null;
  if (!next) return 'title';
  if (next.canBulkApprove) return `pending-bulk|${next.key}`;
  return next.items.length ? `pending|${next.items[0].id}` : 'title';
}
