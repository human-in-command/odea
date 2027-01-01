
import { api, clear, errorBox, h, toolName } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { focusAfter } from './machines-view-pure.ts';
import { bulkApprovePayload, focusAfterGroupBulk, summarizeBulkResult } from './machines-pending-pure.ts';
import type { BulkApprovalResult } from './machines-pending-pure.ts';
import { action, choiceWords } from './machines-inventory.ts';
import { CHOICES } from './machines-cells-parts.ts';
import type { BulkErrorInfo, CellsContext, PendingDecisionItem, PendingGroup } from './machines-cells-parts.ts';

export function createRowCells(ctx: CellsContext) {
  function pendingButton(x: PendingDecisionItem, text: string, primary: boolean, call: () => Promise<unknown>, buttons: HTMLButtonElement[], msg: HTMLElement, groupKey: string | null): HTMLElement {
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


  function pendingChoice(x: PendingDecisionItem & {body?: object | null, machineId?: string | number | null}, msg: HTMLElement, groupKey: string | null = null): HTMLElement {
    const buttons: HTMLButtonElement[] = [];
    const choose = (state: string) => () => api('POST', CHOICES, { machine_id: x.machineId, state, ...x.body });
    const repository = x.kind === 'repository';
    const [yes, no] = repository ? [tp('machines.approve'), tp('machines.ignore')] : choiceWords(x.kind);
    return h('div', { class: 'ml-pend-actions', dataset: { key: `pending|${x.id}` } },
      pendingButton(x, yes, true, choose('confirmed'), buttons, msg, groupKey),
      pendingButton(x, no, false, repository
        ? () => api('POST', '/api/v3/ui/machines/projects/dismiss', { machine_id: x.machineId, key: x.key, ignored: true })
        : choose('excluded'), buttons, msg, groupKey));
  }


  async function runBulkApprove(g: PendingGroup, groupEl: HTMLElement, msg: HTMLElement) {
    const safe = g.safeItems || [];
    if (!safe.length) return;
    const buttons: HTMLButtonElement[] = [...groupEl.querySelectorAll('button')];
    buttons.forEach((b) => { b.disabled = true; });
    clear(msg);
    const results: BulkApprovalResult[] = [];
    for (const item of safe) {
      const payload = bulkApprovePayload(item);
      if (!payload) continue;
      try {
        await api('POST', CHOICES, payload);
        results.push({ item, ok: true, error: null });
      } catch (e) {
        if (errorStatus(e) === 401) {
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

  return { pendingChoice, runBulkApprove };
}

export function bulkErrorBanner(ctx: CellsContext, g: PendingGroup, err: BulkErrorInfo | null): HTMLElement | null {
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
