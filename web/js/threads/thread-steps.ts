import { ago, api, clear, errorBox, h, ifText, signal } from '../core/core.ts';
import { errorInfo } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { Reply, Routes } from '../../../tests/front/types/api.generated.js';
import {
  addDraftStep,
  buildStepsHeaderModel,
  draftsFromSteps,
  hasThreadSteps,
  moveDraftStep,
  removeDraftStep,
  setDraftStatus,
  STEP_STATUS_ORDER,
  stepStatusLabelKey,
  stepStatusSymbol,
  stepsLineSig,
  THREAD_STEP_BODY_MAX,
  THREAD_STEPS_MAX,
  validateStepDrafts,
  type StepDraft,
  type ThreadStep,
  type ThreadStepInput,
  type ThreadSteps,
  type ThreadStepStatus,
} from './steps-pure.ts';
import type { ThreadDetail } from './thread-prefs.ts';

type StepsState = {
  threadId: number;
  threadState: string;
  editable: boolean;
  steps: ThreadSteps | null | undefined;
  editVersion: string;
  expanded: boolean;
  dirty: boolean;
  saving: boolean;
  drafts: StepDraft[];
  newBody: string;
  onSaved?: (steps: ThreadSteps) => void;
};

export type ThreadStepsZone = HTMLElement & {
  __stepsState?: StepsState;
};

function hasUnsavedChanges(st: StepsState): boolean {
  return st.dirty || st.newBody.trim() !== '';
}

function hasFocusInside(zone: HTMLElement): boolean {
  return typeof zone.contains === 'function'
    && typeof document !== 'undefined'
    && !!document.activeElement
    && zone.contains(document.activeElement);
}

function updatedTextFor(steps: ThreadSteps | null | undefined): string {
  const model = buildStepsHeaderModel(steps, ago);
  if (!model || !model.updatedLabel) return '';
  return model.stale ? `${model.updatedLabel} · ${tp('fil.steps_stale')}` : model.updatedLabel;
}

function setSavingControls(zone: ThreadStepsZone, saving: boolean): void {
  for (const el of zone.querySelectorAll('button, input, select')) {
    const ctrl = el as HTMLButtonElement | HTMLInputElement | HTMLSelectElement;
    ctrl.disabled = saving || Boolean(ctrl.dataset.edge);
  }
}

function putThreadSteps(
  tid: number,
  version: string,
  steps: ThreadStepInput[],
): Promise<Reply<'PUT /api/v3/ui/threads/{thread_id}/steps' & keyof Routes>> {
  return api('PUT', `/api/v3/ui/threads/${tid}/steps`, { version, steps }) as Promise<
    Reply<'PUT /api/v3/ui/threads/{thread_id}/steps' & keyof Routes>
  >;
}

function renderSummaryBar(zone: ThreadStepsZone, st: StepsState): HTMLElement | null {
  const model = buildStepsHeaderModel(st.steps, ago);
  if (!model) return null;
  const bar = h('button', {
    class: 'th-steps-bar',
    type: 'button',
    disabled: st.saving,
    'aria-expanded': String(st.expanded),
    title: tp('fil.steps_toggle_tip'),
    onclick: () => {
      if (st.saving) return;
      st.expanded = !st.expanded;
      if (st.expanded && !hasUnsavedChanges(st)) {
        st.editVersion = (st.steps && st.steps.version) || '';
        st.drafts = draftsFromSteps(st.steps);
        st.newBody = '';
      }
      renderZone(zone);
    },
  }) as HTMLButtonElement;

  const chips = h('span', { class: 'th-steps-items' },
    ...model.items.map((item) => h('span', {
      class: `th-step-chip is-${item.status}`,
      title: `${item.statusLabel}: ${item.body}`,
      'aria-label': `${item.statusLabel}: ${item.body}`,
    },
    h('span', { class: 'th-step-mark', 'aria-hidden': 'true', text: item.symbol }),
    h('span', { class: 'th-step-text', text: item.body }))));
  bar.appendChild(chips);

  if (model.hiddenDoneLabel) {
    bar.appendChild(h('span', { class: 'th-steps-more', text: model.hiddenDoneLabel }));
  }
  if (model.updatedLabel) {
    bar.appendChild(h('span', {
      class: 'th-steps-updated' + (model.stale ? ' is-stale' : ''),
      text: updatedTextFor(st.steps),
    }));
  }
  bar.appendChild(h('span', { class: 'th-steps-chev', 'aria-hidden': 'true', text: st.expanded ? '▴' : '▾' }));
  return bar;
}

function renderReadOnlyPanel(st: StepsState): HTMLElement {
  const items = (st.steps && (st.steps.items && st.steps.items.length > 0 ? st.steps.items : st.steps.visible)) || [];
  return h('div', { class: 'th-steps-panel', role: 'region', 'aria-label': tp('fil.steps_aria') },
    h('ul', { class: 'th-steps-ro-list' },
      ...items.map((item) => {
        const label = tp(stepStatusLabelKey(item.status));
        return h('li', { class: `th-steps-ro-row is-${item.status}` },
          h('span', { class: 'th-step-mark', 'aria-hidden': 'true', text: stepStatusSymbol(item.status) }),
          h('span', { class: 'th-step-ro-state', text: label }),
          h('span', { class: 'th-step-ro-body', text: item.body }));
      })));
}

function statusSelect(draft: StepDraft, idx: number, zone: ThreadStepsZone, st: StepsState): HTMLSelectElement {
  const sel = h('select', {
    class: 'th-step-status-sel',
    disabled: st.saving,
    'aria-label': tp('fil.steps_status_aria'),
  }) as HTMLSelectElement;
  for (const s of STEP_STATUS_ORDER) {
    const opt = h('option', {
      value: s,
      text: `${stepStatusSymbol(s)} ${tp(stepStatusLabelKey(s))}`,
    }) as HTMLOptionElement;
    if (s === draft.status) opt.selected = true;
    sel.appendChild(opt);
  }
  sel.addEventListener('change', () => {
    if (st.saving) return;
    st.drafts = setDraftStatus(st.drafts, idx, sel.value as ThreadStepStatus);
    st.dirty = true;
    renderZone(zone);
  });
  return sel;
}

function renderEditRow(draft: StepDraft, idx: number, zone: ThreadStepsZone, st: StepsState): HTMLElement {
  const input = h('input', {
    class: 'th-step-input',
    type: 'text',
    maxlength: String(THREAD_STEP_BODY_MAX),
    value: draft.body,
    disabled: st.saving,
    'aria-label': tp('fil.steps_body_aria'),
  }) as HTMLInputElement;
  input.addEventListener('input', () => {
    if (st.saving) return;
    st.drafts[idx].body = input.value;
    st.dirty = true;
  });
  const atStart = idx === 0;
  const atEnd = idx === st.drafts.length - 1;
  const up = h('button', {
    class: 'btn th-step-act',
    type: 'button',
    text: '↑',
    disabled: st.saving || atStart,
    dataset: atStart ? { edge: '1' } : undefined,
    title: tp('fil.steps_move_up'),
    'aria-label': tp('fil.steps_move_up'),
    onclick: () => {
      if (st.saving) return;
      st.drafts = moveDraftStep(st.drafts, idx, -1);
      st.dirty = true;
      renderZone(zone);
    },
  });
  const down = h('button', {
    class: 'btn th-step-act',
    type: 'button',
    text: '↓',
    disabled: st.saving || atEnd,
    dataset: atEnd ? { edge: '1' } : undefined,
    title: tp('fil.steps_move_down'),
    'aria-label': tp('fil.steps_move_down'),
    onclick: () => {
      if (st.saving) return;
      st.drafts = moveDraftStep(st.drafts, idx, 1);
      st.dirty = true;
      renderZone(zone);
    },
  });
  const del = h('button', {
    class: 'btn th-step-act',
    type: 'button',
    text: '×',
    disabled: st.saving,
    title: tp('fil.steps_remove'),
    'aria-label': tp('fil.steps_remove'),
    onclick: () => {
      if (st.saving) return;
      st.drafts = removeDraftStep(st.drafts, idx);
      st.dirty = true;
      renderZone(zone);
    },
  });
  return h('div', { class: `th-step-edit-row is-${draft.status}` },
    statusSelect(draft, idx, zone, st), input, up, down, del);
}

function renderAddRow(zone: ThreadStepsZone, st: StepsState): HTMLElement {
  const input = h('input', {
    class: 'th-step-add-input',
    type: 'text',
    maxlength: String(THREAD_STEP_BODY_MAX),
    value: st.newBody,
    disabled: st.saving,
    placeholder: tp('fil.steps_add_ph'),
    'aria-label': tp('fil.steps_add_aria'),
  }) as HTMLInputElement;
  input.addEventListener('input', () => {
    if (st.saving) return;
    st.newBody = input.value;
  });
  const addStep = () => {
    if (st.saving) return;
    const val = st.newBody.trim();
    if (!val) return;
    st.drafts = addDraftStep(st.drafts, val, 'to_discuss');
    st.newBody = '';
    st.dirty = true;
    renderZone(zone);
  };
  input.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter') { ev.preventDefault(); addStep(); }
  });
  const addBtn = h('button', {
    class: 'btn th-step-add-btn',
    type: 'button',
    disabled: st.saving,
    text: tp('fil.steps_add_btn'),
    onclick: addStep,
  });
  return h('div', { class: 'th-step-add-row' }, input, addBtn);
}

function appendStaleActions(
  zone: ThreadStepsZone,
  st: StepsState,
  stat: HTMLElement,
  saveBtn: HTMLButtonElement,
  currentVersion: string,
  serverItems: ThreadStep[],
): void {
  const reloadBtn = h('button', {
    class: 'btn th-steps-reload',
    type: 'button',
    text: tp('fil.steps_reload'),
    onclick: () => {
      if (st.saving) return;
      st.editVersion = currentVersion;
      st.drafts = serverItems.map((item) => ({ id: item.id, body: item.body, status: item.status }));
      st.dirty = false;
      st.newBody = '';
      renderZone(zone);
      signal({ thread: st.threadId });
    },
  });
  const forceBtn = h('button', {
    class: 'btn danger th-steps-force',
    type: 'button',
    text: tp('fil.steps_save_anyway'),
    onclick: () => { void saveSteps(zone, st, stat, saveBtn, currentVersion); },
  });
  stat.appendChild(h('div', { class: 'th-steps-conflict-actions' }, reloadBtn, forceBtn));
}

async function saveSteps(
  zone: ThreadStepsZone,
  st: StepsState,
  stat: HTMLElement,
  saveBtn: HTMLButtonElement,
  versionOverride?: string,
): Promise<void> {
  if (st.saving) return;
  const pending = st.newBody.trim();
  const draftsToValidate = pending && st.drafts.length < THREAD_STEPS_MAX
    ? addDraftStep(st.drafts, pending, 'to_discuss')
    : st.drafts;
  const checked = validateStepDrafts(draftsToValidate);
  if (!checked.ok) {
    clear(stat).appendChild(h('div', { class: 'error-line', text: tp(checked.errorKey, checked.vars) }));
    return;
  }
  st.saving = true;
  setSavingControls(zone, true);
  saveBtn.textContent = tp('fil.steps_saving');
  clear(stat);
  try {
    const version = versionOverride !== undefined ? versionOverride : st.editVersion;
    const reply = await putThreadSteps(st.threadId, version, checked.payload);
    st.steps = reply.steps;
    st.editVersion = reply.steps.version;
    st.dirty = false;
    st.newBody = '';
    st.expanded = false;
    st.saving = false;
    st.drafts = draftsFromSteps(reply.steps);
    zone.dataset.sig = stepsLineSig(reply.steps, st.threadState);
    if (st.onSaved) st.onSaved(reply.steps);
    renderZone(zone);
  } catch (e) {
    st.saving = false;
    setSavingControls(zone, false);
    saveBtn.textContent = tp('fil.steps_save');
    const { status, body } = errorInfo(e);
    if (status === 401) return;
    clear(stat).appendChild(errorBox(e));
    if (status === 409 && body && body.error === 'stale_version') {
      const details = body.details as { current_version?: unknown; steps?: unknown } | undefined;
      if (details && typeof details.current_version === 'string' && details.current_version) {
        const serverItems = Array.isArray(details.steps) ? (details.steps as ThreadStep[]) : [];
        appendStaleActions(zone, st, stat, saveBtn, details.current_version, serverItems);
      }
    }
  }
}

function renderEditorPanel(zone: ThreadStepsZone, st: StepsState): HTMLElement {
  const panel = h('div', { class: 'th-steps-panel', role: 'region', 'aria-label': tp('fil.steps_editor_aria') }) as HTMLElement;
  const list = h('div', { class: 'th-steps-edit-list' },
    ...st.drafts.map((draft, idx) => renderEditRow(draft, idx, zone, st)));
  panel.appendChild(list);

  if (st.drafts.length < THREAD_STEPS_MAX) {
    panel.appendChild(renderAddRow(zone, st));
  }

  const stat = h('div', { class: 'th-steps-stat', role: 'status' }) as HTMLElement;
  const cancelBtn = h('button', {
    class: 'btn',
    type: 'button',
    disabled: st.saving,
    text: tp('common.cancel'),
    onclick: () => {
      if (st.saving) return;
      st.expanded = false;
      st.dirty = false;
      st.newBody = '';
      st.editVersion = (st.steps && st.steps.version) || '';
      st.drafts = draftsFromSteps(st.steps);
      renderZone(zone);
    },
  });
  const saveBtn = h('button', {
    class: 'btn primary',
    type: 'button',
    text: st.saving ? tp('fil.steps_saving') : tp('fil.steps_save'),
    disabled: st.saving,
  }) as HTMLButtonElement;
  saveBtn.addEventListener('click', () => { void saveSteps(zone, st, stat, saveBtn); });
  panel.appendChild(h('div', { class: 'th-steps-foot' }, stat, cancelBtn, saveBtn));
  return panel;
}

function renderZone(zone: ThreadStepsZone): void {
  const st = zone.__stepsState;
  if (!st) return;
  clear(zone);
  const show = hasThreadSteps(st.steps) || (st.expanded && hasUnsavedChanges(st));
  zone.hidden = !show;
  if (!show) return;
  const bar = renderSummaryBar(zone, st);
  if (bar) zone.appendChild(bar);
  if (st.expanded) {
    zone.appendChild(st.editable ? renderEditorPanel(zone, st) : renderReadOnlyPanel(st));
  }
}

export function threadStepsZone(t: ThreadDetail, onSaved?: (steps: ThreadSteps) => void): ThreadStepsZone {
  const zone = h('div', { class: 'th-steps', hidden: true, role: 'group', 'aria-label': tp('fil.steps_aria') }) as ThreadStepsZone;
  zone.__stepsState = {
    threadId: t.id,
    threadState: t.state,
    editable: t.state === 'open',
    steps: t.steps,
    editVersion: (t.steps && t.steps.version) || '',
    expanded: false,
    dirty: false,
    saving: false,
    drafts: draftsFromSteps(t.steps),
    newBody: '',
    onSaved,
  };
  zone.dataset.sig = stepsLineSig(t.steps, t.state);
  renderZone(zone);
  return zone;
}

export function updateThreadSteps(zone: ThreadStepsZone | null, t: ThreadDetail): void {
  const st = zone && zone.__stepsState;
  if (!zone || !st) return;
  st.steps = t.steps;
  st.threadState = t.state;
  st.editable = t.state === 'open';
  if ((st.expanded && (hasUnsavedChanges(st) || hasFocusInside(zone))) || st.saving) return;
  const sig = stepsLineSig(t.steps, t.state);
  if (zone.dataset.sig === sig) {
    ifText(zone.querySelector('.th-steps-updated'), updatedTextFor(st.steps));
    return;
  }
  zone.dataset.sig = sig;
  st.editVersion = (t.steps && t.steps.version) || '';
  st.drafts = draftsFromSteps(t.steps);
  st.newBody = '';
  renderZone(zone);
}

export function refreshThreadStepsLang(zone: ThreadStepsZone | null): void {
  const st = zone && zone.__stepsState;
  if (!zone || !st) return;
  if (hasUnsavedChanges(st) || st.saving || (st.expanded && hasFocusInside(zone))) return;
  zone.dataset.sig = stepsLineSig(st.steps, st.threadState);
  renderZone(zone);
}
