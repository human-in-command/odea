import { tn, tp } from '../i18n/i18n-pure.ts';

export type ThreadStep = import('../../../tests/front/types/api.generated.js').Apiv3ThreadStep;
export type ThreadSteps = import('../../../tests/front/types/api.generated.js').Apiv3ThreadSteps;
export type ThreadStepStatus = import('../../../tests/front/types/api.generated.js').Apiv3ThreadStepStatus;

export type ThreadStepInput = {
  id?: number;
  body: string;
  status: ThreadStepStatus;
};

export type StepDraft = {
  id?: number;
  body: string;
  status: ThreadStepStatus;
};

export type StepHeaderItem = {
  id: number;
  body: string;
  status: ThreadStepStatus;
  symbol: string;
  statusLabel: string;
};

export type StepsHeaderModel = {
  items: StepHeaderItem[];
  hiddenDoneLabel: string | null;
  updatedLabel: string | null;
  stale: boolean;
  totalCount: number;
};

export const THREAD_STEPS_MAX = 20;
export const THREAD_STEP_BODY_MAX = 300;

export const STEP_STATUS_ORDER: readonly ThreadStepStatus[] = ['to_discuss', 'in_progress', 'done'];

const STEP_SYMBOLS: Record<ThreadStepStatus, string> = {
  done: '✓',
  in_progress: '▸',
  to_discuss: '○',
};

const STEP_LABEL_KEYS: Record<ThreadStepStatus, string> = {
  done: 'ev.step_state_done',
  in_progress: 'ev.step_state_in_progress',
  to_discuss: 'ev.step_state_to_discuss',
};

export function stepStatusSymbol(status: ThreadStepStatus): string {
  return STEP_SYMBOLS[status] || STEP_SYMBOLS.to_discuss;
}

export function stepStatusLabelKey(status: ThreadStepStatus): string {
  return STEP_LABEL_KEYS[status] || STEP_LABEL_KEYS.to_discuss;
}

export function hasThreadSteps(steps: ThreadSteps | null | undefined): boolean {
  if (!steps) return false;
  const visible = steps.visible || [];
  const items = steps.items || [];
  return visible.length > 0 || items.length > 0 || (steps.hidden_done || 0) > 0;
}

export function stepsLineSig(steps: ThreadSteps | null | undefined, state?: string | null): string {
  if (!hasThreadSteps(steps)) return `none|${state || ''}`;
  const s = steps as ThreadSteps;
  return JSON.stringify([
    state || '',
    s.version,
    s.updated_at || null,
    Boolean(s.stale),
    s.hidden_done || 0,
    (s.visible || []).map((x) => [x.id, x.status, x.body]),
    (s.items || []).map((x) => [x.id, x.status, x.body]),
  ]);
}

export function buildStepsHeaderModel(
  steps: ThreadSteps | null | undefined,
  agoFn: (iso: string) => string,
): StepsHeaderModel | null {
  if (!hasThreadSteps(steps)) return null;
  const s = steps as ThreadSteps;
  const source = (s.visible && s.visible.length > 0 ? s.visible : s.items) || [];
  const items: StepHeaderItem[] = source.map((item) => ({
    id: item.id,
    body: item.body,
    status: item.status,
    symbol: stepStatusSymbol(item.status),
    statusLabel: tp(stepStatusLabelKey(item.status)),
  }));
  const hiddenDone = s.hidden_done || 0;
  const totalFromItems = (s.items || []).length;
  return {
    items,
    hiddenDoneLabel: hiddenDone > 0 ? tn('fil.steps_hidden_done', hiddenDone) : null,
    updatedLabel: s.updated_at ? tp('fil.steps_updated', { quand: agoFn(s.updated_at) }) : null,
    stale: Boolean(s.stale),
    totalCount: totalFromItems > 0 ? totalFromItems : items.length + hiddenDone,
  };
}

export function draftsFromSteps(steps: ThreadSteps | null | undefined): StepDraft[] {
  if (!steps) return [];
  const source = (steps.items && steps.items.length > 0 ? steps.items : steps.visible) || [];
  return source.map((item) => ({
    id: item.id,
    body: item.body,
    status: item.status,
  }));
}

export function setDraftStatus(drafts: readonly StepDraft[], index: number, nextStatus: ThreadStepStatus): StepDraft[] {
  return drafts.map((d, i) => {
    if (i === index) return { ...d, status: nextStatus };
    if (nextStatus === 'in_progress' && d.status === 'in_progress') {
      return { ...d, status: 'to_discuss' };
    }
    return { ...d };
  });
}

export function addDraftStep(
  drafts: readonly StepDraft[],
  body: string,
  status: ThreadStepStatus = 'to_discuss',
): StepDraft[] {
  if (drafts.length >= THREAD_STEPS_MAX) return drafts.map((d) => ({ ...d }));
  const base = status === 'in_progress'
    ? drafts.map((d) => (d.status === 'in_progress' ? { ...d, status: 'to_discuss' as const } : { ...d }))
    : drafts.map((d) => ({ ...d }));
  base.push({ body, status });
  return base;
}

export function removeDraftStep(drafts: readonly StepDraft[], index: number): StepDraft[] {
  return drafts.filter((_, i) => i !== index).map((d) => ({ ...d }));
}

export function moveDraftStep(drafts: readonly StepDraft[], index: number, delta: -1 | 1): StepDraft[] {
  const target = index + delta;
  if (index < 0 || index >= drafts.length || target < 0 || target >= drafts.length) {
    return drafts.map((d) => ({ ...d }));
  }
  const next = drafts.map((d) => ({ ...d }));
  const tmp = next[index];
  next[index] = next[target];
  next[target] = tmp;
  return next;
}

export type ValidationResult =
  | { ok: true; payload: ThreadStepInput[] }
  | { ok: false; errorKey: string; vars?: Record<string, unknown> };

export function validateStepDrafts(drafts: readonly StepDraft[]): ValidationResult {
  if (drafts.length > THREAD_STEPS_MAX) {
    return { ok: false, errorKey: 'fil.steps_too_many', vars: { max: THREAD_STEPS_MAX } };
  }
  let inProgress = 0;
  const payload: ThreadStepInput[] = [];
  for (const d of drafts) {
    const body = d.body.trim();
    if (!body) return { ok: false, errorKey: 'fil.steps_empty_body' };
    if ([...body].length > THREAD_STEP_BODY_MAX) {
      return { ok: false, errorKey: 'fil.steps_too_long', vars: { max: THREAD_STEP_BODY_MAX } };
    }
    if (d.status === 'in_progress') {
      inProgress += 1;
      if (inProgress > 1) return { ok: false, errorKey: 'fil.steps_one_in_progress' };
    }
    const item: ThreadStepInput = { body, status: d.status };
    if (typeof d.id === 'number' && d.id > 0) item.id = d.id;
    payload.push(item);
  }
  return { ok: true, payload };
}
