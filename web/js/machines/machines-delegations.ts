import { api, clear, errorBox, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { getInstanceTimeZone } from '../core/formats-pure.ts';
import { toLocalField } from '../core/layout-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import {
  buildCreateDelegationPayload,
  buildUpdateDelegationPayload,
  canEditDelegation,
  canWithdrawDelegation,
  DELEGATION_PRESET_DAYS,
  delegationAgentOptions,
  delegationCounts,
  delegationExpiryBounds,
  delegationKindLabel,
  delegationMachineOptions,
  delegationStatusLabel,
  formatDelegationTimestamp,
  normalizeMachineIds,
  presetExpiryLocal,
  sortDelegations,
} from './machines-delegations-pure.ts';
import type { DelegationAgentOption, DelegationMachineOption } from './machines-delegations-pure.ts';
import type { BoardColumn } from './machines-board-pure.ts';
import type {
  Apiv3MachineOverview,
  Reply,
  SessionCandidatesResponse,
  UiDecisionDelegationItemJSON,
} from '../../../tests/front/types/api.generated.js';

type GrantDraft = {
  agent: string;
  machineIds: number[];
  expiresLocal: string;
};

type EditDraft = {
  delegationId: number;
  machineIds: number[];
  expiresLocal: string;
};

export type DelegationsSectionOptions = {
  delegations: UiDecisionDelegationItemJSON[] | null;
  columns: BoardColumn[];
  machines: Apiv3MachineOverview[] | null;
  candidates: SessionCandidatesResponse | null;
  reload: () => Promise<void>;
  redraw: () => void;
};

let grantOpen = false;
let grantDraft: GrantDraft | null = null;
let editingId: number | null = null;
let editDraft: EditDraft | null = null;

export function resetDelegationDrafts(): void {
  grantOpen = false;
  grantDraft = null;
  editingId = null;
  editDraft = null;
}

function ensureGrantDraft(agents: DelegationAgentOption[], machines: DelegationMachineOption[], nowMs: number): GrantDraft {
  if (!grantDraft) {
    grantDraft = {
      agent: agents.length ? agents[0].handle : '',
      machineIds: machines.length === 1 ? [machines[0].id] : [],
      expiresLocal: delegationExpiryBounds(nowMs).defaultLocal,
    };
  }
  const availableHandles = new Set(agents.map((a) => a.handle));
  if (grantDraft.agent && !availableHandles.has(grantDraft.agent) && agents.length) {
    grantDraft.agent = agents[0].handle;
  } else if (!grantDraft.agent && agents.length) {
    grantDraft.agent = agents[0].handle;
  }
  const validMachineIds = new Set(machines.map((m) => m.id));
  grantDraft.machineIds = grantDraft.machineIds.filter((id) => validMachineIds.has(id));
  return grantDraft;
}

function ensureEditDraft(item: UiDecisionDelegationItemJSON, machines: DelegationMachineOption[], nowMs: number): EditDraft {
  const validIds = new Set(machines.map((m) => m.id));
  if (!editDraft || editDraft.delegationId !== item.id) {
    const currentIds = normalizeMachineIds((item.machines || []).map((m) => m.id)).filter((id) => validIds.has(id));
    const initialExpiry = item.status === 'expired'
      ? delegationExpiryBounds(nowMs).defaultLocal
      : toLocalField(item.expires_at);
    editDraft = {
      delegationId: item.id,
      machineIds: currentIds,
      expiresLocal: initialExpiry,
    };
  }
  editDraft.machineIds = editDraft.machineIds.filter((id) => validIds.has(id));
  return editDraft;
}

function machineCheckboxes(
  machines: DelegationMachineOption[],
  selectedIds: number[],
  keyPrefix: string,
  onChange: (nextIds: number[]) => void,
): HTMLElement {
  const chosen = new Set(selectedIds);
  if (!machines.length) {
    return h('p', { class: 'ml-muted ml-del-hint', text: tp('machines.delegation_no_machines') });
  }
  return h('div', { class: 'ml-del-machine-grid' }, machines.map((m) => {
    const input = h('input', {
      type: 'checkbox',
      checked: chosen.has(m.id),
      value: String(m.id),
      dataset: { key: `${keyPrefix}|m|${m.id}` },
    });
    input.addEventListener('change', () => {
      if (input.checked) chosen.add(m.id);
      else chosen.delete(m.id);
      onChange(normalizeMachineIds([...chosen]));
    });
    return h('label', { class: 'ml-del-machine-opt' },
      input,
      h('span', { class: `ml-dot ${m.health}`, 'aria-hidden': 'true' }),
      h('span', { text: m.name }));
  }));
}

function expiryField(
  id: string,
  key: string,
  value: string,
  nowMs: number,
  onInput: (nextValue: string) => void,
): HTMLElement {
  const bounds = delegationExpiryBounds(nowMs);
  const input = h('input', {
    id,
    type: 'datetime-local',
    class: 'ml-del-input',
    value,
    min: bounds.minLocal,
    max: bounds.maxLocal,
    required: true,
    dataset: { key, pollFree: '' },
  });
  input.addEventListener('input', () => onInput(input.value));
  const presets = h('div', { class: 'ml-del-presets', role: 'group', 'aria-label': tp('machines.delegation_field_until', { tz: getInstanceTimeZone() }) },
    DELEGATION_PRESET_DAYS.map((days) => h('button', {
      class: 'btn small ml-del-preset',
      type: 'button',
      text: tn('machines.delegation_preset_days', days),
      onclick: () => {
        const nextVal = presetExpiryLocal(Date.now(), days);
        input.value = nextVal;
        onInput(nextVal);
      },
    })));
  return h('div', { class: 'ml-del-field' },
    h('label', { for: id, class: 'ml-del-label', text: tp('machines.delegation_field_until', { tz: getInstanceTimeZone() }) }),
    h('div', { class: 'ml-del-expiry-row' }, input, presets));
}

function grantForm(
  agents: DelegationAgentOption[],
  machines: DelegationMachineOption[],
  opts: DelegationsSectionOptions,
): HTMLElement {
  const nowMs = Date.now();
  const draft = ensureGrantDraft(agents, machines, nowMs);
  const msg = h('div', { class: 'ml-del-msg', role: 'status' });
  let agentControl: HTMLElement;
  if (agents.length) {
    const select = h('select', {
      id: 'ml-del-grant-agent',
      class: 'ml-del-input',
      dataset: { key: 'delegation-grant-agent', pollFree: '' },
    }, agents.map((a) => h('option', { value: a.handle, selected: a.handle === draft.agent, text: a.handle })));
    select.addEventListener('change', () => { draft.agent = select.value; });
    agentControl = select;
  } else {
    agentControl = h('p', { class: 'ml-muted ml-del-hint', text: tp('machines.delegation_no_agents') });
  }
  const submitBtn = h('button', {
    class: 'btn small primary',
    type: 'submit',
    disabled: !agents.length || !machines.length,
    dataset: { key: 'delegation-grant-submit' },
    text: tp('machines.delegation_submit_grant'),
  });
  const cancelBtn = h('button', {
    class: 'btn small',
    type: 'button',
    dataset: { key: 'delegation-grant-cancel' },
    text: tp('common.cancel'),
    onclick: () => { grantOpen = false; grantDraft = null; opts.redraw(); },
  });
  const formEl = h('form', { class: 'ml-del-form', novalidate: true },
    h('div', { class: 'ml-del-field' },
      h('label', { for: 'ml-del-grant-agent', class: 'ml-del-label', text: tp('machines.delegation_field_agent') }),
      agentControl),
    h('div', { class: 'ml-del-field' },
      h('span', { class: 'ml-del-label', text: tp('machines.delegation_field_kind') }),
      h('div', { class: 'ml-del-kind-info' },
        h('span', { class: 'ml-kind-tag', text: delegationKindLabel('accept_free_tool') }),
        h('span', { class: 'ml-muted', text: tp('machines.delegation_kind_accept_free_tool_desc') }))),
    h('fieldset', { class: 'ml-del-fieldset' },
      h('legend', { class: 'ml-del-label', text: tp('machines.delegation_field_machines') }),
      machineCheckboxes(machines, draft.machineIds, 'delegation-grant', (ids) => { draft.machineIds = ids; })),
    expiryField('ml-del-grant-expires', 'delegation-grant-expires', draft.expiresLocal, nowMs, (v) => { draft.expiresLocal = v; }),
    h('div', { class: 'ml-del-form-actions' }, submitBtn, cancelBtn),
    msg);
  formEl.addEventListener('submit', async (ev: Event) => {
    ev.preventDefault();
    clear(msg);
    const built = buildCreateDelegationPayload({
      agent: draft.agent,
      kind: 'accept_free_tool',
      machineIds: draft.machineIds,
      expiresLocal: draft.expiresLocal,
      nowMs: Date.now(),
    });
    if (!built.ok) {
      msg.appendChild(h('div', { class: 'error-line', role: 'alert', text: tp(built.errorKey) }));
      return;
    }
    submitBtn.disabled = true;
    cancelBtn.disabled = true;
    try {
      await (api('POST', '/api/v3/ui/decision-delegations', built.value) as Promise<Reply<'POST /api/v3/ui/decision-delegations'>>);
      grantOpen = false;
      grantDraft = null;
      await opts.reload();
    } catch (e) {
      submitBtn.disabled = false;
      cancelBtn.disabled = false;
      if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
    }
  });
  return formEl;
}

function editForm(
  item: UiDecisionDelegationItemJSON,
  machines: DelegationMachineOption[],
  opts: DelegationsSectionOptions,
): HTMLElement {
  const nowMs = Date.now();
  const draft = ensureEditDraft(item, machines, nowMs);
  const msg = h('div', { class: 'ml-del-msg', role: 'status' });
  const saveBtn = h('button', {
    class: 'btn small primary',
    type: 'submit',
    disabled: !machines.length,
    dataset: { key: `delegation-edit-save|${item.id}` },
    text: tp('common.save'),
  });
  const cancelBtn = h('button', {
    class: 'btn small',
    type: 'button',
    dataset: { key: `delegation-edit-cancel|${item.id}` },
    text: tp('common.cancel'),
    onclick: () => { editingId = null; editDraft = null; opts.redraw(); },
  });
  const formEl = h('form', { class: 'ml-del-edit-form', novalidate: true },
    h('fieldset', { class: 'ml-del-fieldset' },
      h('legend', { class: 'ml-del-label', text: tp('machines.delegation_field_machines') }),
      machineCheckboxes(machines, draft.machineIds, `delegation-edit|${item.id}`, (ids) => { draft.machineIds = ids; })),
    expiryField(`ml-del-edit-expires-${item.id}`, `delegation-edit-expires|${item.id}`, draft.expiresLocal, nowMs, (v) => { draft.expiresLocal = v; }),
    h('div', { class: 'ml-del-form-actions' }, saveBtn, cancelBtn),
    msg);
  formEl.addEventListener('submit', async (ev: Event) => {
    ev.preventDefault();
    clear(msg);
    const built = buildUpdateDelegationPayload(item, {
      machineIds: draft.machineIds,
      expiresLocal: draft.expiresLocal,
      nowMs: Date.now(),
    });
    if (!built.ok) {
      msg.appendChild(h('div', { class: 'error-line', role: 'alert', text: tp(built.errorKey) }));
      return;
    }
    if (!built.changed) {
      editingId = null;
      editDraft = null;
      opts.redraw();
      return;
    }
    saveBtn.disabled = true;
    cancelBtn.disabled = true;
    try {
      await (api('PATCH', `/api/v3/ui/decision-delegations/${item.id}`, built.payload) as Promise<Reply<'PATCH /api/v3/ui/decision-delegations/{delegation_id}'>>);
      editingId = null;
      editDraft = null;
      await opts.reload();
    } catch (e) {
      saveBtn.disabled = false;
      cancelBtn.disabled = false;
      if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
    }
  });
  return formEl;
}

function delegationMetaNodes(item: UiDecisionDelegationItemJSON): HTMLElement[] {
  const machineNames = (item.machines || []).map((m) => m.name).filter(Boolean);
  const expiresText = formatDelegationTimestamp(item.expires_at);
  const grantedText = formatDelegationTimestamp(item.granted_at);
  const updatedText = formatDelegationTimestamp(item.updated_at);
  const withdrawnText = formatDelegationTimestamp(item.withdrawn_at);
  const parts: string[] = [];
  if (expiresText) {
    parts.push(tp(item.status === 'expired' ? 'machines.delegation_ended' : 'machines.delegation_until', { date: expiresText }));
  }
  if (grantedText) parts.push(tp('machines.delegation_granted', { date: grantedText }));
  if (updatedText) parts.push(tp('machines.delegation_updated', { date: updatedText }));
  if (withdrawnText) parts.push(tp('machines.delegation_withdrawn', { date: withdrawnText }));
  const nodes: HTMLElement[] = [];
  if (machineNames.length) {
    nodes.push(h('div', { class: 'ml-del-machines-line', text: tp('machines.delegation_machines_label', { machines: machineNames.join(', ') }) }));
  }
  if (parts.length) {
    nodes.push(h('div', { class: 'ml-del-dates', text: parts.join(' · ') }));
  }
  return nodes;
}

function delegationRow(
  item: UiDecisionDelegationItemJSON,
  machines: DelegationMachineOption[],
  opts: DelegationsSectionOptions,
): HTMLElement {
  const msg = h('div', { class: 'ml-del-msg', role: 'status' });
  const isEditing = editingId === item.id && canEditDelegation(item);
  const buttons: HTMLButtonElement[] = [];
  if (canEditDelegation(item)) {
    const editBtn = h('button', {
      class: `btn small${isEditing ? ' on' : ''}`,
      type: 'button',
      'aria-expanded': String(isEditing),
      dataset: { key: `delegation-edit|${item.id}` },
      text: tp('machines.delegation_edit_btn'),
      onclick: () => {
        if (isEditing) {
          editingId = null;
          editDraft = null;
        } else {
          grantOpen = false;
          editingId = item.id;
          editDraft = null;
        }
        opts.redraw();
      },
    });
    buttons.push(editBtn);
  }
  if (canWithdrawDelegation(item)) {
    const withdrawBtn = h('button', {
      class: 'btn small danger',
      type: 'button',
      dataset: { key: `delegation-withdraw|${item.id}` },
      text: tp('machines.delegation_withdraw_btn'),
    });
    withdrawBtn.addEventListener('click', async () => {
      buttons.forEach((b) => { b.disabled = true; });
      clear(msg);
      try {
        await (api('DELETE', `/api/v3/ui/decision-delegations/${item.id}`) as Promise<Reply<'DELETE /api/v3/ui/decision-delegations/{delegation_id}'>>);
        if (editingId === item.id) {
          editingId = null;
          editDraft = null;
        }
        await opts.reload();
      } catch (e) {
        buttons.forEach((b) => { b.disabled = false; });
        if (errorStatus(e) !== 401) msg.appendChild(errorBox(e));
      }
    });
    buttons.push(withdrawBtn);
  }
  return h('article', { class: `ml-del-row ml-del-${item.status}`, dataset: { delegationId: String(item.id) } },
    h('div', { class: 'ml-del-head' },
      h('div', { class: 'ml-del-main' },
        h('span', { class: 'mono ml-del-agent', text: item.agent.handle }),
        h('span', { class: `ml-del-status ${item.status}`, text: delegationStatusLabel(item.status) }),
        h('span', { class: 'ml-kind-tag', text: delegationKindLabel(item.kind) })),
      buttons.length ? h('div', { class: 'ml-del-actions' }, buttons) : null),
    h('div', { class: 'ml-del-meta' }, delegationMetaNodes(item)),
    msg,
    isEditing ? editForm(item, machines, opts) : null);
}

export function renderDelegationsSection(opts: DelegationsSectionOptions): HTMLElement | null {
  const machines = delegationMachineOptions(opts.columns);
  const items = opts.delegations;
  if (items !== null && !items.length && !machines.length) return null;
  const agents = delegationAgentOptions(opts.candidates, opts.machines, items);
  const counts = delegationCounts(items);
  const sorted = sortDelegations(items);
  const summaryText = items === null ? null
    : counts.active ? tn('machines.delegations_summary_active', counts.active)
      : counts.total ? tp('machines.delegations_summary_none_active') : null;
  const toggleBtn = machines.length ? h('button', {
    class: `btn small${grantOpen ? ' on' : ''}`,
    type: 'button',
    'aria-expanded': String(grantOpen),
    dataset: { key: 'delegation-grant-toggle' },
    text: tp('machines.delegations_grant_btn'),
    onclick: () => {
      grantOpen = !grantOpen;
      if (!grantOpen) grantDraft = null;
      else { editingId = null; editDraft = null; }
      opts.redraw();
    },
  }) : null;
  let listNode: HTMLElement;
  if (items === null) {
    listNode = h('div', { class: 'error-line ml-del-unread', role: 'status', text: tp('machines.delegations_unreadable') });
  } else if (!sorted.length) {
    listNode = h('p', { class: 'ml-empty', text: tp('machines.delegations_empty') });
  } else {
    listNode = h('div', { class: 'ml-del-list' }, sorted.map((d) => delegationRow(d, machines, opts)));
  }
  return h('section', { class: 'ml-delegations', 'aria-label': tp('machines.delegations_aria') },
    h('div', { class: 'ml-del-box-head' },
      h('div', { class: 'ml-del-box-title' },
        h('h2', { text: tp('machines.delegations_title') }),
        summaryText ? h('span', { class: 'ml-muted', text: summaryText }) : null),
      toggleBtn),
    grantOpen ? grantForm(agents, machines, opts) : null,
    listNode);
}
