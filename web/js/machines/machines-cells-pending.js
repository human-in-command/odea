/*
 * Odea v2 — machines-cells-pending.js:
 * The "To decide" box: its rows, groups and bulk approval.
 *
 * Native ES module, no build tool; imported by machines-cells.js.
 */

import { ago, api, clear, errorBox, h, toolName } from '../core/core.js';
import { enrollCard } from '../admin/admin.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { focusAfter } from './machines-view-pure.js';
import { bulkApprovePayload, focusAfterGroupBulk, PENDING_GROUPS_VISIBLE, pendingKindCounts, slicePendingGroups, summarizeBulkResult } from './machines-pending-pure.js';
import { action, choiceWords } from './machines-inventory.js';
import { CHOICES, message, pendingItemLabel, safeId, toggle } from './machines-cells-parts.js';
/** @typedef {import('./machines-cells-parts.js').BulkErrorInfo} BulkErrorInfo */
/** @typedef {import('./machines-cells-parts.js').CellsContext} CellsContext */
/** @typedef {import('./machines-cells-parts.js').PendingDecisionItem} PendingDecisionItem */
/** @typedef {import('./machines-cells-parts.js').PendingGroup} PendingGroup */
/** @typedef {import('./machines-cells-parts.js').PendingGroupView} PendingGroupView */
/** @typedef {import('./machines-cells-parts.js').PendingViewState} PendingViewState */
/** @typedef {import('./machines-cells-parts.js').ScreenModel} ScreenModel */

/**
 * The decision choices of the "To decide" box: the rows, their buttons and the bulk approval.
 * @param {CellsContext} ctx
 */
export function createRowCells(ctx) {
  /**
   * @param {PendingDecisionItem} x
   * @param {string} text
   * @param {boolean} primary
   * @param {() => Promise<unknown>} call
   * @param {HTMLButtonElement[]} buttons
   * @param {HTMLElement} msg
   * @param {string | null} groupKey
   * @returns {HTMLElement}
   */
  function pendingButton(x, text, primary, call, buttons, msg, groupKey) {
    const b = h('button', { class: `btn small${primary ? ' primary' : ''}`, type: 'button', text,
      'aria-label': `${text} · ${x.kind === 'tool' ? toolName(String(x.label)) : x.label} · ${x.machine}`,
      'aria-disabled': x.enabled ? null : 'true', title: x.enabled ? null : tp(String(x.reason)) });
    b.addEventListener('click', () => {
      if (!x.enabled) return;
      const next = focusAfter(ctx.getPendingDrawn(), x.id);
      action(buttons, msg, async () => {
        await call();
        if (groupKey) ctx.clearBulkError(groupKey);
        ctx.setFocusTarget(next ? `pending|${next}` : 'title');
      });
    });
    buttons.push(b);
    return b;
  }


  /**
   * @param {PendingDecisionItem & { body?: object | null, machineId?: string | number | null }} x
   * @param {HTMLElement} msg
   * @param {string | null} [groupKey]
   * @returns {HTMLElement}
   */
  function pendingChoice(x, msg, groupKey = null) {
    /** @type {HTMLButtonElement[]} */
    const buttons = [];
    /** @param {string} state */
    const choose = (state) => () => api('POST', CHOICES, { machine_id: x.machineId, state, ...x.body });
    const repository = x.kind === 'repository';
    const [yes, no] = repository ? [tp('machines.approve'), tp('machines.ignore')] : choiceWords(x.kind);
    return h('div', { class: 'ml-pend-actions', dataset: { key: `pending|${x.id}` } },
      pendingButton(x, yes, true, choose('confirmed'), buttons, msg, groupKey),
      pendingButton(x, no, false, repository
        ? () => api('POST', '/api/v3/ui/machines/projects/dismiss', { machine_id: x.machineId, key: x.key, ignored: true })
        : choose('excluded'), buttons, msg, groupKey));
  }


  /**
   * @param {PendingDecisionItem & { detail?: string | null, tools?: string[] | null, body?: object | null, machineId?: string | number | null }} x
   * @param {ScreenModel} m
   * @param {string} groupKey
   * @returns {HTMLElement}
   */
  function pendingRow(x, m, groupKey) {
    const msg = message();
    return h('div', { class: 'ml-pend-row' },
      h('div', { class: 'ml-pend-main' }, ...pendingItemLabel(x, m.claimed)),
      pendingChoice(x, msg, groupKey),
      msg);
  }


  /**
   * @param {PendingGroupView} g
   * @param {HTMLElement} groupEl
   * @param {HTMLElement} msg
   */
  async function runBulkApprove(g, groupEl, msg) {
    const safe = g.safeItems || [];
    if (!safe.length) return;
    /** @type {HTMLButtonElement[]} */
    const buttons = [...groupEl.querySelectorAll('button')];
    buttons.forEach((b) => { b.disabled = true; });
    clear(msg);
    /** @type {import('./machines-pending-pure.js').BulkApprovalResult[]} */
    const results = [];
    for (const item of safe) {
      const payload = bulkApprovePayload(item);
      if (!payload) continue;
      try {
        await api('POST', CHOICES, payload);
        results.push({ item, ok: true, error: null });
      } catch (e) {
        if (e.status === 401) {
          buttons.forEach((b) => { b.disabled = false; });
          return;
        }
        results.push({ item, ok: false, error: e });
      }
    }
    const summary = summarizeBulkResult(results);
    if (!summary.failed.length) {
      ctx.clearBulkError(g.key);
      ctx.setFocusTarget(focusAfterGroupBulk(ctx.getPendingGroups(), g.key));
      await ctx.reload();
      return;
    }
    if (summary.succeeded > 0) {
      ctx.setBulkError(g.key, { machine: g.machine, ...summary });
      ctx.setFocusTarget(`pending-bulk|${g.key}`);
      await ctx.reload();
      return;
    }
    buttons.forEach((b) => { b.disabled = false; });
    if (summary.firstError) msg.appendChild(errorBox(summary.firstError));
  }

  return { pendingChoice, pendingRow, runBulkApprove };
}

/**
 * The groups of the "To decide" box and the bulk approval banner.
 * @param {CellsContext} ctx
 */
export function createGroupCells(ctx) {
  const { runBulkApprove, pendingRow } = createRowCells(ctx);
  /**
   * @param {PendingGroupView} g
   * @param {BulkErrorInfo | null} err
   * @returns {HTMLElement | null}
   */
  function bulkErrorBanner(g, err) {
    if (!err) return null;
    return h('div', { class: 'ml-bulk-error', role: 'alert' },
      h('div', { class: 'ml-bulk-error-head' },
        h('span', { text: tp('machines.bulk_partial_error', {
          machine: err.machine || g.machine, ok: err.succeeded, total: err.total, failed: err.failed.length,
        }) }),
        h('button', { class: 'btn small', type: 'button', text: tp('common.close'),
          onclick: () => { ctx.clearBulkError(g.key); ctx.redraw(); } })),
      err.firstError ? errorBox(err.firstError) : null);
  }


  /**
   * @param {PendingGroupView} g
   * @param {ScreenModel} m
   * @param {PendingViewState} state
   * @returns {HTMLElement}
   */
  function pendingGroup(g, m, state) {
    const groupMsg = message();
    const bulkErr = ctx.getBulkError(g.key);
    const groupEl = h('div', { class: 'ml-pend-group', dataset: { machine: g.machine } });
    const bulkBtn = g.canBulkApprove ? h('button', {
      class: 'btn small primary ml-bulk-btn',
      type: 'button',
      text: tp('machines.approve_all_n', { n: g.safeItems.length }),
      'aria-label': tp('machines.approve_all_aria', { n: g.safeItems.length, machine: g.machine }),
      dataset: { key: `pending-bulk|${g.key}` },
      onclick: () => runBulkApprove(g, groupEl, groupMsg),
    }) : null;
    let groupFoot = null;
    if (g.hiddenItemsCount > 0 || (g.canFold && g.expanded && !state.showAll)) {
      groupFoot = h('div', { class: 'ml-pend-group-foot' },
        h('button', {
          class: 'ml-pend-link-btn',
          type: 'button',
          'aria-expanded': String(g.expanded),
          dataset: { key: `pending-group-more|${g.key}` },
          text: g.hiddenItemsCount > 0
            ? tn('machines.pending_group_more', g.hiddenItemsCount, { machine: g.machine })
            : tp('machines.pending_less'),
          onclick: () => {
            const next = new Set(state.expandedGroups);
            if (g.hiddenItemsCount > 0) next.add(g.key);
            else next.delete(g.key);
            ctx.setPendingState({ ...state, expandedGroups: next });
            ctx.redraw();
          },
        }));
    }
    groupEl.replaceChildren(...[
      h('div', { class: 'ml-pend-group-head' },
        h('div', { class: 'ml-pend-group-title' },
          h('span', { class: 'ml-pend-group-name', text: g.machine }),
          h('span', { class: 'ml-pend-group-count', text: String(g.total) })),
        bulkBtn),
      bulkErrorBanner(g, bulkErr),
      groupMsg,
      ...g.visibleItems.map((x) => pendingRow(x, m, g.key)),
      groupFoot,
    ].filter(Boolean));
    return groupEl;
  }

  return { pendingGroup };
}

/**
 * The "To decide" box: the enrollments and the groups.
 * @param {CellsContext} ctx
 */
export function createPendingBoxCells(ctx) {
  const { pendingGroup } = createGroupCells(ctx);
  /**
   * @param {PendingDecisionItem} x
   * @param {ScreenModel} m
   * @returns {HTMLElement}
   */
  function enrollmentRow(x, m) {
    const e = m.codes.get(String(x.key));
    const id = `mb-enroll-${safeId(x.key)}`;
    const open = ctx.examined.has(String(x.key));
    return h('div', { class: 'ml-enroll-row', dataset: { key: `pending|${x.id}` } },
      h('div', { class: 'ml-enroll-head' },
        h('span', { class: 'ml-kind-tag', text: tp('machines.kind_short_enrollment') }),
        h('b', { text: x.label }),
        h('span', { class: 'ml-muted', text: `${tp('machines.enroll_asks', { code: x.key })}${x.at ? ` · ${ago(x.at)}` : ''}` }),
        h('button', { class: 'btn small primary', type: 'button', text: tp('machines.examine'), 'aria-expanded': String(open), 'aria-controls': id,
          onclick: () => { if (open) ctx.examined.delete(String(x.key)); else ctx.examined.add(String(x.key)); ctx.redraw(); } })),
      e && open ? h('div', { id, class: 'ml-enroll-body' }, enrollCard(e, ctx.reload)) : null);
  }


  /**
   * @param {ScreenModel} m
   * @param {{ enrollments: PendingDecisionItem[], groups: PendingGroup[], total: number } | null} grouped
   * @returns {HTMLElement | null}
   */
  function pendingBox(m, grouped) {
    if (!grouped || !grouped.total) return null;
    const state = ctx.getPendingState();
    const slice = slicePendingGroups(grouped.groups, state);
    const breakdown = pendingKindCounts(ctx.getPendingDrawn())
      .map((k) => tn(`machines.pending_count_${k.kind}`, k.count))
      .join(' · ');
    const toggleAllBtn = slice.anyFoldable ? h('button', {
      class: 'btn small ml-pend-toggle-all',
      type: 'button',
      'aria-expanded': String(slice.isFullyExpanded),
      dataset: { key: 'pending-show-all' },
      text: tp(slice.isFullyExpanded ? 'machines.pending_less' : 'machines.pending_show_all'),
      onclick: () => {
        ctx.setPendingState(slice.isFullyExpanded
          ? { showAll: false, showAllGroups: false, expandedGroups: new Set() }
          : { showAll: true, showAllGroups: true, expandedGroups: new Set() });
        ctx.redraw();
      },
    }) : null;
    const showGroupsToggle = slice.hiddenGroupsCount > 0
      || (grouped.groups.length > PENDING_GROUPS_VISIBLE && state.showAllGroups && !state.showAll);
    const groupsFoot = showGroupsToggle ? h('div', { class: 'ml-pending-more-wrap' },
      h('button', {
        class: 'btn small mb-more-rows',
        type: 'button',
        'aria-expanded': String(state.showAllGroups),
        dataset: { key: 'pending-groups-more' },
        text: slice.hiddenGroupsCount > 0
          ? tn('machines.pending_machines_more', slice.hiddenGroupsCount)
          : tp('machines.pending_machines_less'),
        onclick: () => {
          ctx.setPendingState({ ...state, showAllGroups: !state.showAllGroups });
          ctx.redraw();
        },
      })) : null;
    return h('section', { class: 'ml-pending-strip', id: 'ml-pending', 'aria-label': tp('machines.pending_heading') },
      h('div', { class: 'ml-pending-strip-head' },
        h('div', { class: 'ml-pending-head-left' },
          h('h2', { text: tp('machines.pending_heading') }),
          h('span', { class: 'ml-gold-pill', text: String(grouped.total) }),
          breakdown ? h('span', { class: 'ml-pending-breakdown', text: breakdown }) : null),
        toggleAllBtn),
      grouped.enrollments.length ? h('div', { class: 'ml-enroll-list' },
        grouped.enrollments.map((x) => enrollmentRow(x, m))) : null,
      slice.visibleGroups.map((g) => pendingGroup(g, m, state)),
      groupsFoot);
  }

  // -- inline 4-tab progressive disclosure drawer --

  return { pendingBox };
}
