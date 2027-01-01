import test from 'node:test';
import assert from 'node:assert/strict';

import {
  addDraftStep,
  buildStepsHeaderModel,
  draftsFromSteps,
  hasThreadSteps,
  moveDraftStep,
  removeDraftStep,
  setDraftStatus,
  stepsLineSig,
  stepStatusLabelKey,
  stepStatusSymbol,
  THREAD_STEP_BODY_MAX,
  THREAD_STEPS_MAX,
  validateStepDrafts,
} from '../../../web/js/threads/steps-pure.ts';
import * as I from '../../../web/js/i18n/i18n-pure.ts';

const withLang = (lang, f) => {
  const prev = I.currentAppLanguage();
  I.setAppLanguage(lang);
  try { return f(); } finally { I.setAppLanguage(prev); }
};

const step = (id, status, body, extra = {}) => ({
  id,
  status,
  body,
  added_at: '2026-12-30T08:00:00Z',
  added_by: 'alice@odea',
  status_at: null,
  updated_at: '2026-12-30T08:00:00Z',
  ...extra,
});

const stepsObj = (items, extra = {}) => ({
  items,
  visible: items,
  hidden_done: 0,
  stale: false,
  updated_at: '2026-12-30T08:10:00Z',
  version: 'v1',
  ...extra,
});

class MockNode {}

class MockEl extends MockNode {
  constructor(tag) {
    super();
    this.tagName = tag.toUpperCase();
    this.nodeType = 1;
    this.children = [];
    this.dataset = {};
    this.style = { setProperty() {}, removeProperty() {} };
    this.hidden = false;
    this.disabled = false;
    this.value = '';
    this.selected = false;
    this._text = '';
    this._attrs = new Map();
    this._listeners = new Map();
    this._classes = new Set();
    this.classList = {
      add: (...cs) => cs.forEach((c) => this._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => this._classes.delete(c)),
      toggle: (c, on) => {
        if (on === undefined) { if (this._classes.has(c)) this._classes.delete(c); else this._classes.add(c); }
        else if (on) this._classes.add(c); else this._classes.delete(c);
      },
      contains: (c) => this._classes.has(c),
    };
  }
  get className() { return [...this._classes].join(' '); }
  set className(v) {
    this._classes.clear();
    for (const c of String(v).split(/\s+/).filter(Boolean)) this._classes.add(c);
  }
  get textContent() {
    if (this.children.length) return this.children.map((c) => c.textContent || '').join('');
    return this._text;
  }
  set textContent(v) { this._text = String(v); this.children = []; }
  get firstChild() { return this.children[0] || null; }
  appendChild(c) { this.children.push(c); return c; }
  append(...cs) { cs.forEach((c) => this.children.push(c)); }
  removeChild(c) { this.children = this.children.filter((x) => x !== c); return c; }
  setAttribute(k, v) {
    this._attrs.set(k, String(v));
    if (k === 'class') this.className = v;
    if (k === 'value') this.value = String(v);
  }
  getAttribute(k) { return this._attrs.get(k) ?? null; }
  addEventListener(type, fn) {
    if (!this._listeners.has(type)) this._listeners.set(type, []);
    this._listeners.get(type).push(fn);
  }
  dispatch(type, ev = {}) {
    for (const fn of this._listeners.get(type) || []) fn({ target: this, preventDefault() {}, ...ev });
  }
  click() { if (this.disabled || this.getAttribute?.('disabled') != null) return; this.dispatch('click'); }
  querySelectorAll(sel) {
    const parts = sel.split(',').map((s) => s.trim()).filter(Boolean);
    const out = [];
    const matches = (c) => parts.some((p) => {
      if (p.startsWith('.')) return c.classList.contains(p.slice(1));
      return c.tagName === p.toUpperCase();
    });
    const walk = (n) => {
      for (const c of n.children || []) {
        if (c.nodeType === 1 && matches(c)) out.push(c);
        walk(c);
      }
    };
    walk(this);
    return out;
  }
  contains(target) {
    if (!target) return false;
    if (target === this) return true;
    return (this.children || []).some((c) => typeof c.contains === 'function' && c.contains(target));
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

function makeEl(tag) { return new MockEl(tag); }

function withDom(fetchImpl, fn) {
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevFetch = globalThis.fetch;
  const prevAddEvent = globalThis.addEventListener;
  const prevLang = I.currentAppLanguage();

  globalThis.Node = MockNode;
  globalThis.addEventListener = () => {};
  globalThis.window = {
    addEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {} }),
    location: { pathname: '/', search: '' },
  };
  globalThis.document = {
    activeElement: null,
    createElement: (tag) => makeEl(tag),
    createTextNode: (t) => ({ nodeType: 3, textContent: String(t), children: [] }),
    addEventListener: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  globalThis.fetch = fetchImpl;

  return Promise.resolve()
    .then(fn)
    .finally(() => {
      globalThis.document = prevDoc;
      globalThis.window = prevWin;
      globalThis.Node = prevNode;
      globalThis.fetch = prevFetch;
      globalThis.addEventListener = prevAddEvent;
      I.setAppLanguage(prevLang);
    });
}

test('hasThreadSteps is false when empty or missing', () => {
  assert.equal(hasThreadSteps(null), false);
  assert.equal(hasThreadSteps(undefined), false);
  assert.equal(hasThreadSteps(stepsObj([], { visible: [], hidden_done: 0 })), false);
  assert.equal(hasThreadSteps(stepsObj([step(1, 'to_discuss', 'First')])), true);
});

test('buildStepsHeaderModel formats symbols, labels, hidden_done, updated_at and stale in EN and FR', () => {
  const s = stepsObj(
    [
      step(2, 'done', 'Spec approved'),
      step(3, 'in_progress', 'Implement header'),
      step(4, 'to_discuss', 'Review'),
    ],
    { hidden_done: 2, stale: true },
  );

  withLang('en', () => {
    const model = buildStepsHeaderModel(s, () => '12 min ago');
    assert.ok(model);
    assert.equal(model.items.length, 3);
    assert.deepEqual(model.items.map((i) => [i.symbol, i.status, i.statusLabel]), [
      ['✓', 'done', 'done'],
      ['▸', 'in_progress', 'in progress'],
      ['○', 'to_discuss', 'to discuss'],
    ]);
    assert.equal(model.hiddenDoneLabel, '+2 done');
    assert.equal(model.updatedLabel, 'updated 12 min ago');
    assert.equal(model.stale, true);
    assert.equal(model.totalCount, 3);
  });

  withLang('fr', () => {
    const model = buildStepsHeaderModel(s, () => 'il y a 12 min');
    assert.ok(model);
    assert.equal(model.hiddenDoneLabel, '+2 terminées');
    assert.equal(model.updatedLabel, 'mis à jour il y a 12 min');
    assert.equal(model.items[1].statusLabel, 'en cours');
  });
});

test('distinct non-color symbols exist for every status', () => {
  const symbols = new Set([
    stepStatusSymbol('done'),
    stepStatusSymbol('in_progress'),
    stepStatusSymbol('to_discuss'),
  ]);
  assert.equal(symbols.size, 3);
  assert.equal(stepStatusLabelKey('done'), 'ev.step_state_done');
  assert.equal(stepStatusLabelKey('in_progress'), 'ev.step_state_in_progress');
  assert.equal(stepStatusLabelKey('to_discuss'), 'ev.step_state_to_discuss');
});

test('stepsLineSig changes when steps or thread state change', () => {
  const a = stepsObj([step(1, 'to_discuss', 'Plan')]);
  const b = stepsObj([step(1, 'in_progress', 'Plan')]);
  assert.equal(stepsLineSig(a, 'open'), stepsLineSig(a, 'open'));
  assert.notEqual(stepsLineSig(a, 'open'), stepsLineSig(b, 'open'));
  assert.notEqual(stepsLineSig(a, 'open'), stepsLineSig(a, 'closed'));
  assert.equal(stepsLineSig(null, 'open'), 'none|open');
});

test('draft editing helpers keep at most one in_progress and respect bounds', () => {
  const initial = draftsFromSteps(stepsObj([
    step(10, 'in_progress', 'Step A'),
    step(11, 'to_discuss', 'Step B'),
  ]));
  const switched = setDraftStatus(initial, 1, 'in_progress');
  assert.deepEqual(switched.map((d) => d.status), ['to_discuss', 'in_progress']);

  const added = addDraftStep(switched, 'Step C', 'in_progress');
  assert.deepEqual(added.map((d) => [d.body, d.status]), [
    ['Step A', 'to_discuss'],
    ['Step B', 'to_discuss'],
    ['Step C', 'in_progress'],
  ]);

  const moved = moveDraftStep(added, 2, -1);
  assert.deepEqual(moved.map((d) => d.body), ['Step A', 'Step C', 'Step B']);

  const removed = removeDraftStep(moved, 0);
  assert.deepEqual(removed.map((d) => d.body), ['Step C', 'Step B']);

  let full = [];
  for (let i = 0; i < THREAD_STEPS_MAX + 3; i += 1) {
    full = addDraftStep(full, `Step ${i}`);
  }
  assert.equal(full.length, THREAD_STEPS_MAX);
});

test('validateStepDrafts validates empty body, Unicode rune max length, and single in_progress', () => {
  assert.deepEqual(validateStepDrafts([{ body: '   ', status: 'to_discuss' }]), {
    ok: false,
    errorKey: 'fil.steps_empty_body',
  });
  const okRunes = validateStepDrafts([{ body: '😀'.repeat(THREAD_STEP_BODY_MAX), status: 'to_discuss' }]);
  assert.equal(okRunes.ok, true);
  assert.deepEqual(
    validateStepDrafts([{ body: '😀'.repeat(THREAD_STEP_BODY_MAX + 1), status: 'to_discuss' }]),
    { ok: false, errorKey: 'fil.steps_too_long', vars: { max: THREAD_STEP_BODY_MAX } },
  );
  assert.deepEqual(
    validateStepDrafts([
      { body: 'One', status: 'in_progress' },
      { body: 'Two', status: 'in_progress' },
    ]),
    { ok: false, errorKey: 'fil.steps_one_in_progress' },
  );
  const valid = validateStepDrafts([
    { id: 5, body: '  First step  ', status: 'done' },
    { body: 'Second step', status: 'in_progress' },
  ]);
  assert.deepEqual(valid, {
    ok: true,
    payload: [
      { id: 5, body: 'First step', status: 'done' },
      { body: 'Second step', status: 'in_progress' },
    ],
  });
});

test('threadStepsZone hides empty thread, keeps editVersion on refresh, and keeps typed text on 409', async () => {
  const sent = [];
  const fetch409 = async (url, init) => {
    sent.push({ url, body: JSON.parse(init?.body || '{}') });
    return {
      ok: false,
      status: 409,
      headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
      text: async () => JSON.stringify({ error: 'stale_version', why: 'Steps changed on server.' }),
      json: async () => ({ error: 'stale_version', why: 'Steps changed on server.' }),
    };
  };

  await withDom(fetch409, async () => {
    I.setAppLanguage('en');
    const { threadStepsZone, updateThreadSteps } = await import('../../../web/js/threads/thread-steps.ts');

    const emptyZone = threadStepsZone({ id: 7, state: 'open', scope: 'team', me_participant: true, steps: stepsObj([], { visible: [] }) });
    assert.equal(emptyZone.hidden, true);
    assert.equal(emptyZone.children.length, 0);

    const t1 = {
      id: 42,
      state: 'open',
      scope: 'team',
      me_participant: true,
      steps: stepsObj([step(1, 'in_progress', 'Initial step')], { version: 'v1' }),
    };
    const zone = threadStepsZone(t1);
    assert.equal(zone.hidden, false);

    zone.querySelector('.th-steps-bar').click();
    const rowInput = zone.querySelector('.th-step-input');
    rowInput.value = 'Edited by human';
    rowInput.dispatch('input');

    const addInput = zone.querySelector('.th-step-add-input');
    addInput.value = 'Unsaved new step';
    addInput.dispatch('input');

    updateThreadSteps(zone, {
      id: 42,
      state: 'open',
      scope: 'team',
      me_participant: true,
      steps: stepsObj([step(1, 'done', 'Agent finished')], { version: 'v2' }),
    });
    assert.equal(zone.querySelector('.th-step-input').value, 'Edited by human');
    assert.equal(zone.querySelector('.th-step-add-input').value, 'Unsaved new step');

    zone.querySelector('.primary').click();
    await new Promise((r) => setTimeout(r, 20));

    assert.equal(sent.length, 1);
    assert.equal(sent[0].body.version, 'v1');
    assert.deepEqual(sent[0].body.steps.map((s) => s.body), ['Edited by human', 'Unsaved new step']);
    assert.ok(zone.querySelector('.error-line'), '409 error must be shown');
    assert.equal(zone.querySelector('.th-step-input').value, 'Edited by human');
    assert.equal(zone.querySelector('.th-step-add-input').value, 'Unsaved new step');
  });
});

test('threadStepsZone allows open non-participant threads, handles 409 Reload / Save anyway, saving guard, relative time and focus', async () => {
  let resolvePut = null;
  let mode = '409';
  const sent = [];
  const fetchMock = async (url, init) => {
    sent.push({ url, body: JSON.parse(init?.body || '{}') });
    if (mode === 'pending') {
      return new Promise((r) => { resolvePut = r; });
    }
    if (mode === '409') {
      return {
        ok: false,
        status: 409,
        headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
        text: async () => JSON.stringify({
          error: 'stale_version',
          why: 'Steps changed on server.',
          details: {
            current_version: 'v9',
            steps: [step(1, 'done', 'Server step')],
          },
        }),
        json: async () => ({
          error: 'stale_version',
          why: 'Steps changed on server.',
          details: {
            current_version: 'v9',
            steps: [step(1, 'done', 'Server step')],
          },
        }),
      };
    }
    return {
      ok: true,
      status: 200,
      headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
      text: async () => JSON.stringify({
        thread_id: 55,
        system_message_ids: [10],
        steps: stepsObj([step(1, 'done', 'Server step')], { version: 'v10' }),
      }),
      json: async () => ({
        thread_id: 55,
        system_message_ids: [10],
        steps: stepsObj([step(1, 'done', 'Server step')], { version: 'v10' }),
      }),
    };
  };

  await withDom(fetchMock, async () => {
    I.setAppLanguage('en');
    const { refreshThreadStepsLang, threadStepsZone, updateThreadSteps } = await import('../../../web/js/threads/thread-steps.ts');
    const initial = {
      id: 55,
      state: 'open',
      scope: 'personal',
      me_participant: false,
      participants: [],
      steps: stepsObj([step(1, 'in_progress', 'Work')], { version: 'v1', updated_at: '2026-12-30T08:00:00Z' }),
    };
    const zone = threadStepsZone(initial);
    const updatedNode = zone.querySelector('.th-steps-updated');
    const initialUpdatedText = updatedNode.textContent;

    updateThreadSteps(zone, initial);
    assert.equal(zone.querySelector('.th-steps-updated'), updatedNode);
    assert.equal(updatedNode.textContent, initialUpdatedText);

    zone.querySelector('.th-steps-bar').click();
    const rowInput = zone.querySelector('.th-step-input');
    assert.ok(rowInput, 'open non-participant thread must be editable');

    globalThis.document.activeElement = rowInput;
    updateThreadSteps(zone, {
      ...initial,
      steps: stepsObj([step(1, 'done', 'Other')], { version: 'v2' }),
    });
    assert.equal(zone.querySelector('.th-step-input'), rowInput);
    globalThis.document.activeElement = null;

    rowInput.value = 'Human edit';
    rowInput.dispatch('input');

    mode = 'pending';
    zone.querySelector('.primary').click();
    assert.equal(zone.querySelector('.th-steps-bar').disabled, true);
    zone.querySelector('.th-steps-bar').click();
    assert.ok(zone.querySelector('.th-steps-panel'), 'bar click during saving must not collapse or rebuild');

    mode = '409';
    resolvePut({
      ok: false,
      status: 409,
      headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
      text: async () => JSON.stringify({
        error: 'stale_version',
        why: 'Steps changed on server.',
        details: { current_version: 'v9', steps: [step(1, 'done', 'Server step')] },
      }),
      json: async () => ({
        error: 'stale_version',
        why: 'Steps changed on server.',
        details: { current_version: 'v9', steps: [step(1, 'done', 'Server step')] },
      }),
    });
    await new Promise((r) => setTimeout(r, 20));

    assert.ok(zone.querySelector('.th-steps-reload'));
    assert.ok(zone.querySelector('.th-steps-force'));

    mode = 'ok';
    zone.querySelector('.th-steps-force').click();
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(sent[sent.length - 1].body.version, 'v9');
    assert.equal(sent[sent.length - 1].body.steps[0].body, 'Human edit');

    mode = '409';
    zone.querySelector('.th-steps-bar').click();
    const row2 = zone.querySelector('.th-step-input');
    row2.value = 'Discard me';
    row2.dispatch('input');
    zone.querySelector('.primary').click();
    await new Promise((r) => setTimeout(r, 20));
    zone.querySelector('.th-steps-reload').click();
    assert.equal(zone.querySelector('.th-step-input').value, 'Server step');

    zone.querySelector('.th-steps-bar').click();
    I.setAppLanguage('fr');
    refreshThreadStepsLang(zone);
    assert.ok(zone.querySelector('.th-steps-updated').textContent.startsWith('mis à jour '));
  });
});
