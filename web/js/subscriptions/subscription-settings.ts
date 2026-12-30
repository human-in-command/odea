import type { Reply } from '../../../tests/front/types/api.generated.js';
import type { ReadOptions } from '../core/core-pure.ts';
import type { SubscriptionSettings, WarmHibernateFormDraft } from './subscription-settings-pure.ts';

import { api, appendAll, clear, h } from '../core/core.ts';
import { errorInfo, missedTick } from '../core/core-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import { tp } from '../i18n/i18n-pure.ts';
import {
  validateWarmHibernateForm,
  warmHibernatePayloadDiff,
} from '../sessions/warm-hibernate-pure.ts';
import {
  buildSubscriptionSettingsView,
  formatSubscriptionSettingsError,
} from './subscription-settings-pure.ts';

const PATH = '/api/v3/ui/settings/auto-handoff';

type WarmHibernateInputs = {
  idleInput: HTMLInputElement;
  ctxInput: HTMLInputElement;
  reqInput: HTMLInputElement;
  tokInput: HTMLInputElement;
};

let currentSetting: SubscriptionSettings | null = null;
let loadFailed = false;
let saveError: string | null = null;
let whError: string | null = null;
let whSaved = false;
let whFallbackOpen = false;
let shownDraft: WarmHibernateFormDraft | null = null;
let resetDraft = false;
const DRAFT_FIELDS: [keyof WarmHibernateFormDraft, string][] = [
  ['idleMinutes', 'warm_hibernate_idle_minutes'],
  ['contextMin', 'warm_hibernate_context_min'],
  ['fallbackRequests', 'warm_hibernate_fallback_requests'],
  ['fallbackTokens', 'warm_hibernate_fallback_tokens'],
];
let blockEl: HTMLElement | null = null;
let pendingFocusKey: string | null = null;

function activeBlock(): HTMLElement | null {
  if (blockEl && (typeof Node === 'undefined' || !(blockEl instanceof Node))) {
    blockEl = null;
    shownDraft = null;
    pendingFocusKey = null;
    whFallbackOpen = false;
  }
  return blockEl;
}

function ensureBlock(): HTMLElement {
  const existing = activeBlock();
  if (existing) return existing;
  const created = h('section', {
    class: 'card sp-settings-block',
    role: 'region',
    'aria-label': tp('abonnements.settings_title'),
  });
  blockEl = created;
  return created;
}

function readCurrentDraftFromDom(): WarmHibernateFormDraft | null {
  const box = activeBlock();
  if (!box) return null;
  const inputs = box.querySelectorAll('input') as unknown as Iterable<HTMLInputElement>;
  const map = new Map<string, string>();
  for (const inp of inputs) {
    const key = inp.getAttribute('name') || inp.name;
    if (key) map.set(key, inp.value);
  }
  const idleMinutes = map.get('warm_hibernate_idle_minutes');
  const contextMin = map.get('warm_hibernate_context_min');
  if (idleMinutes === undefined || contextMin === undefined) return null;
  return {
    idleMinutes,
    contextMin,
    fallbackRequests: map.get('warm_hibernate_fallback_requests') ?? '',
    fallbackTokens: map.get('warm_hibernate_fallback_tokens') ?? '',
  };
}

function findFocusTarget(box: HTMLElement, focusKey: string): HTMLElement | null {
  for (const el of box.querySelectorAll('button, summary, input') as unknown as Iterable<HTMLElement>) {
    if (el.getAttribute('data-setting-focus') === focusKey || el.getAttribute('name') === focusKey) {
      return el;
    }
  }
  return null;
}

function inputsByName(): Map<string, HTMLInputElement> {
  const map = new Map<string, HTMLInputElement>();
  const box = activeBlock();
  if (!box) return map;
  for (const inp of box.querySelectorAll('input') as unknown as Iterable<HTMLInputElement>) {
    const key = inp.name || inp.getAttribute('name') || '';
    if (key) map.set(key, inp);
  }
  return map;
}

function dirtyFields(): Partial<WarmHibernateFormDraft> {
  const typed: Partial<WarmHibernateFormDraft> = {};
  if (!activeBlock() || !shownDraft) return typed;
  const current = readCurrentDraftFromDom();
  if (!current) return typed;
  for (const [field] of DRAFT_FIELDS) {
    if (current[field] !== shownDraft[field]) typed[field] = current[field];
  }
  return typed;
}

function refreshUntouchedInputs(): void {
  if (!activeBlock() || !shownDraft || !currentSetting) return;
  const typed = dirtyFields();
  const server = buildSubscriptionSettingsView(currentSetting).draft;
  const byName = inputsByName();
  const next: WarmHibernateFormDraft = { ...shownDraft };
  for (const [field, name] of DRAFT_FIELDS) {
    if (field in typed) continue;
    next[field] = server[field];
    const inp = byName.get(name);
    if (inp) inp.value = server[field];
  }
  shownDraft = next;
}

export function resetSubscriptionSettingsDraft(): void {
  resetDraft = true;
}

export function subscriptionSettingsSnapshot(): { setting: SubscriptionSettings | null; loadFailed: boolean } {
  return { setting: currentSetting, loadFailed };
}

export async function readSubscriptionSettings(opts?: ReadOptions): Promise<void> {
  if (!opts) {
    saveError = null;
    whError = null;
    whSaved = false;
  }
  try {
    currentSetting = (await api('GET', PATH, undefined, opts)) as Reply<'GET /api/v3/ui/settings/auto-handoff'>;
    loadFailed = false;
  } catch (e) {
    if (missedTick(e)) throw e;
    loadFailed = true;
  }
  if (!loadFailed && !resetDraft) refreshUntouchedInputs();
}

async function putSetting(body: object, opts: { whForm?: boolean } = {}) {
  try {
    currentSetting = (await api('PUT', PATH, body)) as Reply<'PUT /api/v3/ui/settings/auto-handoff'>;
    loadFailed = false;
    saveError = null;
    if (opts.whForm) {
      whError = null;
      whSaved = true;
      resetDraft = true;
    }
  } catch (e) {
    const msg = formatSubscriptionSettingsError(errorInfo(e));
    if (opts.whForm) {
      whError = msg;
      whSaved = false;
    } else {
      saveError = msg;
    }
  }
  drawSettingsBlock();
}

function toggleButton(on: boolean, label: string, body: object, focusKey: string): HTMLButtonElement {
  return h('button', {
    class: 'ra-inter' + (on ? ' on' : ''),
    type: 'button',
    role: 'switch',
    'aria-checked': on ? 'true' : 'false',
    'aria-label': label,
    'data-setting-focus': focusKey,
    onclick: () => putSetting(body),
  },
  h('span', { class: 'ra-swipe', 'aria-hidden': 'true' }),
  h('span', { text: on ? tr('ra.running') : tr('ra.stopped') }));
}

function createWarmHibernateInputs(
  view: ReturnType<typeof buildSubscriptionSettingsView>,
  draftOverride: WarmHibernateFormDraft | null,
): WarmHibernateInputs {
  const b = view.bounds;
  const d = draftOverride || view.draft;
  const idleInput: HTMLInputElement = h('input', {
    class: 'wh-input',
    type: 'number',
    inputmode: 'numeric',
    name: 'warm_hibernate_idle_minutes',
    min: String(b.idleMinutes.min),
    max: String(b.idleMinutes.max),
    step: '5',
    value: d.idleMinutes,
    'aria-label': tp('wh.idle_label'),
  });
  const ctxInput: HTMLInputElement = h('input', {
    class: 'wh-input',
    type: 'number',
    inputmode: 'numeric',
    name: 'warm_hibernate_context_min',
    min: String(b.contextMin.min),
    max: String(b.contextMin.max),
    step: '5000',
    value: d.contextMin,
    'aria-label': tp('wh.context_label'),
  });
  const reqInput: HTMLInputElement = h('input', {
    class: 'wh-input',
    type: 'number',
    inputmode: 'numeric',
    name: 'warm_hibernate_fallback_requests',
    min: String(b.fallbackRequests.min),
    max: String(b.fallbackRequests.max),
    step: '1',
    value: d.fallbackRequests,
    placeholder: String(b.fallbackRequests.default),
    'aria-label': tp('wh.fallback_requests_label'),
  });
  const tokInput: HTMLInputElement = h('input', {
    class: 'wh-input',
    type: 'number',
    inputmode: 'numeric',
    name: 'warm_hibernate_fallback_tokens',
    min: String(b.fallbackTokens.min),
    max: String(b.fallbackTokens.max),
    step: '10000',
    value: d.fallbackTokens,
    placeholder: String(b.fallbackTokens.default),
    'aria-label': tp('wh.fallback_tokens_label'),
  });
  return { idleInput, ctxInput, reqInput, tokInput };
}

function submitWarmHibernate(ev: Event, inputs: WarmHibernateInputs, statusEl: HTMLElement) {
  ev.preventDefault();
  const check = validateWarmHibernateForm({
    idleMinutes: inputs.idleInput.value,
    contextMin: inputs.ctxInput.value,
    fallbackRequests: inputs.reqInput.value,
    fallbackTokens: inputs.tokInput.value,
  });
  if (check.ok === false) {
    whError = check.error;
    whSaved = false;
    statusEl.className = 'ra-err wh-status';
    statusEl.setAttribute('role', 'alert');
    statusEl.textContent = check.error;
    statusEl.hidden = false;
    return;
  }
  const diff = warmHibernatePayloadDiff(currentSetting, check.payload);
  if (!diff) {
    whError = null;
    whSaved = true;
    statusEl.className = 'wh-saved wh-status';
    statusEl.setAttribute('role', 'status');
    statusEl.textContent = tp('wh.saved');
    statusEl.hidden = false;
    return;
  }
  putSetting(diff, { whForm: true });
}

function restoreFocus(box: HTMLElement, focusKey: string): void {
  const target = findFocusTarget(box, focusKey);
  if (target) target.focus();
}

function drawSettingsBlock(deferFocus = false): HTMLElement {
  const box = ensureBlock();
  const typed = resetDraft ? {} : dirtyFields();
  resetDraft = false;
  const active = document.activeElement as HTMLElement | null;
  const focusKey = active && box.contains(active)
    ? (active.getAttribute('data-setting-focus') || active.getAttribute('name') || '')
    : '';
  const view = buildSubscriptionSettingsView(currentSetting, {
    loadFailed,
    saveError,
    whError,
    whSaved,
  });
  box.setAttribute('aria-label', view.title);

  if (view.status === 'error' && !currentSetting) {
    appendAll(clear(box), [
      h('div', { class: 'sp-settings-hdr' }, h('b', { text: view.title })),
      h('p', { class: 'ra-err sp-settings-err', role: 'alert', text: view.loadError || '' }),
    ]);
    return box;
  }

  const draftOverride = Object.keys(typed).length > 0 ? { ...view.draft, ...typed } : null;
  const kept: WarmHibernateFormDraft = { ...view.draft };
  for (const [field] of DRAFT_FIELDS) {
    if (field in typed && shownDraft) kept[field] = shownDraft[field];
  }
  shownDraft = kept;
  const inputs = createWarmHibernateInputs(view, draftOverride);
  const { idleInput, ctxInput, reqInput, tokInput } = inputs;
  const statusEl: HTMLElement = h('p', {
    class: view.whError ? 'ra-err wh-status' : 'wh-saved wh-status',
    role: view.whError ? 'alert' : 'status',
    hidden: !view.whError && !view.whSaved,
    text: view.whError || (view.whSaved ? tp('wh.saved') : ''),
  });

  const clearStatus = () => {
    if (whError || whSaved) {
      whError = null;
      whSaved = false;
      statusEl.hidden = true;
      statusEl.textContent = '';
    }
  };
  for (const inp of [idleInput, ctxInput, reqInput, tokInput]) {
    inp.addEventListener('input', clearStatus);
  }

  const fallbackDetails = h('details', { class: 'wh-fallback', open: whFallbackOpen },
    h('summary', { class: 'wh-fallback-sum', 'data-setting-focus': 'wh-fallback-sum', text: tp('wh.fallback_summary') }),
    h('div', { class: 'wh-grid wh-fallback-grid' },
      h('label', { class: 'wh-field' },
        h('span', { class: 'wh-field-lbl', text: tp('wh.fallback_requests_label') }),
        reqInput,
        h('small', { class: 'wh-hint', text: view.fallbackRequestsHint })),
      h('label', { class: 'wh-field' },
        h('span', { class: 'wh-field-lbl', text: tp('wh.fallback_tokens_label') }),
        tokInput,
        h('small', { class: 'wh-hint', text: view.fallbackTokensHint }))));
  fallbackDetails.addEventListener('toggle', () => { whFallbackOpen = fallbackDetails.open; });

  const form = h('form', {
    class: 'wh-form',
    novalidate: true,
    onsubmit: (ev: Event) => submitWarmHibernate(ev, inputs, statusEl),
  },
  h('div', { class: 'wh-grid' },
    h('label', { class: 'wh-field' },
      h('span', { class: 'wh-field-lbl', text: tp('wh.idle_label') }),
      idleInput,
      h('small', { class: 'wh-hint', text: view.idleHint })),
    h('label', { class: 'wh-field' },
      h('span', { class: 'wh-field-lbl', text: tp('wh.context_label') }),
      ctxInput,
      h('small', { class: 'wh-hint', text: view.contextHint }))),
  fallbackDetails,
  h('div', { class: 'wh-actions' },
    h('button', { class: 'btn small wh-save', type: 'submit', 'data-setting-focus': 'wh-save', text: tp('wh.save') }),
    statusEl));

  appendAll(clear(box), [
    view.loadError ? h('p', { class: 'ra-err sp-settings-err', role: 'alert', text: view.loadError }) : null,
    h('div', { class: 'sp-settings-grid' },
      h('div', { class: 'sp-settings-pane' },
        h('div', { class: 'ra-pop-h' },
          h('b', { text: tp('wh.title') }),
          toggleButton(view.warmHibernate.enabled, tp('wh.title'), { warm_hibernate_enabled: !view.warmHibernate.enabled }, 'wh-toggle')),
        h('p', { class: 'ra-expl', text: tp('wh.explain') }),
        form),
      h('div', { class: 'sp-settings-pane sp-settings-pane-sep' },
        h('div', { class: 'ra-pop-h' },
          h('b', { text: view.unavailable.title }),
          toggleButton(view.unavailable.enabled, view.unavailable.title, view.unavailable.nextPayload, 'unavail-toggle')),
        h('p', { class: 'ra-expl', text: view.unavailable.explain }))),
    view.saveError ? h('p', { class: 'ra-err', role: 'alert', text: tp('ra.refused', Object.fromEntries([['erreur', view.saveError]])) }) : null,
  ]);
  if (focusKey) {
    if (deferFocus) pendingFocusKey = focusKey;
    else restoreFocus(box, focusKey);
  }
  return box;
}

export function renderSubscriptionSettingsBlock(): HTMLElement {
  return drawSettingsBlock(true);
}

export function restoreSettingsFocus(): void {
  const key = pendingFocusKey;
  pendingFocusKey = null;
  const box = activeBlock();
  if (key && box) restoreFocus(box, key);
}
