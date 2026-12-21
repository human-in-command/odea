/*
 * Odea — launch-modal-cleanup.test.mjs: guards the progressive disclosure of the
 * "Launch an agent" modal — the compact, deduplicated account chips of the arbitration
 * banner (pure functions of model-selection-pure.js) and, by file reading, the folded
 * manual tool/model override and its FR/EN i18n parity.
 */

import test from 'node:test';
import assert from 'node:assert/strict';

import { compactLaunchAccountSummary, launchAccountChip } from '../../../web/js/participants/model-selection-pure.js';
import { DICT, tp } from '../../../web/js/i18n/i18n-pure.js';

const NOW = Date.parse('2026-11-23T21:00:00Z');

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.dataset = {};
      this.style = {};
      this.hidden = false;
      this.disabled = false;
      this.open = false;
      this.className = '';
      this.textContent = '';
      this.listeners = {};
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const drop = new Set(cls);
          this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
        toggle: (c, force) => {
          const has = this.classList.contains(c);
          const next = force === undefined ? !has : Boolean(force);
          if (next) this.classList.add(c);
          else this.classList.remove(c);
          return next;
        },
      };
    }
    appendChild(child) {
      if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
        for (const grand of child.children) this.appendChild(grand);
        child.children = [];
        return child;
      }
      if (child) { child.parentNode = this; this.children.push(child); }
      return child;
    }
    get firstChild() { return this.children[0] || null; }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx !== -1) { this.children.splice(idx, 1); child.parentNode = null; }
      return child;
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
    }
    getAttribute(k) { return this.attributes[k] ?? null; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    click() {
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this });
    }
  }
  const findAll = (root, pred, out = []) => {
    for (const c of root.children || []) {
      if (pred(c)) out.push(c);
      findAll(c, pred, out);
    }
    return out;
  };
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) { this.type = type; Object.assign(this, opts); }
  };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.document = {
    head: new FakeNode('head'),
    documentElement: new FakeNode('html'),
    createElement: (tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    FakeNode,
    findAll,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

test('compactLaunchAccountSummary deduplicates providers regardless of case', () => {
  const view = {
    tool_accounts: [
      { provider: 'OpenAI', label: 'OpenAI', filling: 100, saturated: true, windows: [] },
      { provider: 'openai', label: 'openai', filling: 80, windows: [] },
      { provider: 'xai', label: 'xAI', windows: [] },
      { provider: 'xAI', label: 'xAI Pro', filling: 40, windows: [] },
    ],
  };
  const chips = compactLaunchAccountSummary(view, NOW);
  // Ascending sort puts "xAI Pro" (40) first; both OpenAI rows carry a reading, and the
  // saturated 100% twin replaces the optimistic 80% one; unmeasured "xai" drops out.
  assert.deepEqual(chips.map((c) => c.libelle), ['xAI Pro', 'OpenAI']);
  assert.equal(chips[1].sature, true);
});

test('compactLaunchAccountSummary drops the chips that carry no signal', () => {
  const view = {
    tool_accounts: [
      { provider: 'zai', label: 'GLM', filling: 30, windows: [] },
      { provider: 'empty1', label: 'Nothing', windows: [] },
      { provider: 'empty2', label: 'Neither', filling: null, windows: [] },
    ],
  };
  const chips = compactLaunchAccountSummary(view, NOW);
  assert.deepEqual(chips.map((c) => c.libelle), ['GLM']);
});

test('compactLaunchAccountSummary keeps saturated and partially saturated chips', () => {
  const view = {
    tool_accounts: [
      { provider: 'google', label: 'Google', filling: null, saturated: true, windows: [] },
      { provider: 'anthropic', label: 'Claude', filling: 10, scopes: {
        fable: { filling: 100, saturated: true }, '': { filling: 10, saturated: false },
      }, windows: [] },
    ],
  };
  const chips = compactLaunchAccountSummary(view, NOW);
  // Ascending sort: "Claude" (10) comes before "Google" (null reading, sorted last).
  assert.deepEqual(chips.map((c) => c.libelle), ['Claude', 'Google']);
  assert.equal(chips[0].partiellement_sature, true);
  assert.equal(chips[1].sature, true);
});

test('launchAccountChip renders a saturated account without a reading', () => {
  const chip = launchAccountChip({ provider: 'google', libelle: 'Google Workspace',
    remplissage: null, sature: true, partiellement_sature: false, manuel_seulement: false });
  assert.equal(chip.nom, 'Google');
  assert.equal(chip.valeur.length > 0, true);
});

test('participant-picker-dom.js folds the manual tool/model picker behind a closed details when levels exist', async () => {
  const dom = installFakeDom();
  try {
    const { buildLaunchPanel } = await import('../../../web/js/participants/participant-picker-dom.js');
    const { renderArbitrationUi } = await import('../../../web/js/participants/participant-picker-launch-ui.js');
    const node = (tag) => new dom.FakeNode(tag);
    const ctx = {
      barPlace: node('div'),
      projectsBlock: node('div'),
      nav: node('div'),
      arbitrationBlock: node('div'),
      toolsGrid: node('div'),
      bModelSel: { el: node('select') },
      zoneEffortPills: node('div'),
      modelDescEl: node('div'),
      roleIn: node('input'),
      quickRoles: node('div'),
      brief: node('textarea'),
      briefWarning: node('div'),
      note: node('div'),
      addOther: node('button'),
      updateSteps: () => {},
      draft: { machine: 'host-a', outil: 'claude-code', modele: '', niveau: 'standard', effort: '' },
      offers: [{ machine: 'host-a', tool: 'claude-code', connected: true, models: ['claude-sonnet-5-5'] }],
      arbitrationView: {
        tool_accounts: [{ provider: 'anthropic', label: 'Claude', filling: 25, windows: [] }],
        levels: {
          20: { rank: 20, role: 'standard', model: 'claude-sonnet-5-5', tool: 'claude-code', tool_account: 'anthropic', filling: 25, saturated: false },
        },
      },
      manualFolded: false,
    };

    const launchPanel = buildLaunchPanel(ctx, false, false);
    const manualOverride = dom.findAll(launchPanel, (n) => n.classList.contains('fp-manual-override'))[0];
    assert.ok(manualOverride);
    assert.equal(manualOverride.tagName, 'DETAILS');
    assert.equal(manualOverride.classList.contains('fp-manual-override'), true);
    const summary = dom.findAll(manualOverride, (n) => n.tagName === 'SUMMARY')[0];
    assert.ok(summary);
    assert.equal(dom.findAll(summary, (n) => n.classList.contains('fp-manual-lbl'))[0].textContent, tp('cp.manual_override'));

    ctx.manualOverride = manualOverride;
    renderArbitrationUi(ctx, () => {});
    assert.equal(manualOverride.open, false);
    assert.ok(launchPanel.children.includes(manualOverride));
  } finally {
    dom.restore();
  }
});

test('participant-picker-launch-ui.js renders compact chips and level card clicks repaint the modal', async () => {
  const dom = installFakeDom();
  try {
    const { renderArbitrationUi } = await import('../../../web/js/participants/participant-picker-launch-ui.js');
    let painted = 0;
    let applied = null;
    const ctx = {
      arbitrationBlock: new dom.FakeNode('div'),
      draft: { machine: 'host-a', outil: 'claude-code', modele: '', niveau: '', effort: '' },
      offers: [{ machine: 'host-a', tool: 'claude-code', connected: true, models: ['claude-sonnet-5-5'] }],
      arbitrationView: {
        tool_accounts: [
          { provider: 'anthropic', label: 'Claude', filling: 25, windows: [] },
          { provider: 'Anthropic', label: 'claude', filling: 100, saturated: true, windows: [] },
        ],
        levels: {
          20: { rank: 20, role: 'standard', model: 'claude-sonnet-5-5', tool: 'claude-code', tool_account: 'anthropic', filling: 25, saturated: false },
        },
      },
      paintAll: () => { painted += 1; },
    };

    renderArbitrationUi(ctx, (c) => { applied = c; });
    const chips = dom.findAll(ctx.arbitrationBlock, (n) => n.classList.contains('fp-arb-cp'));
    assert.equal(chips.length, 1);

    const roleBtn = dom.findAll(ctx.arbitrationBlock, (n) => n.classList.contains('fp-arb-role'))[0];
    assert.ok(roleBtn);
    roleBtn.click();
    assert.ok(applied && applied.slug === 'standard');
    assert.equal(painted, 1);
  } finally {
    dom.restore();
  }
});

test('i18n parity: cp.manual_override exists in both the FR and EN catalogs', () => {
  assert.ok(DICT.fr['cp.manual_override'] && DICT.fr['cp.manual_override'].includes('Choix manuel'), 'FR wording present');
  assert.ok(DICT.en['cp.manual_override'] && DICT.en['cp.manual_override'].includes('Manual tool'), 'EN wording present');
});
