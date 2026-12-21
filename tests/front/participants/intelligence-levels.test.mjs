// Unit tests for the pure cognitive 5-tier scale of model-selection-pure.js: the canonical
// tiers (Basic / Standard / Advanced / Expert / Max, ranks 10–50), the resolution of both
// level vocabularies (current backend role keys and clean pre-1.0 keys), the tier of a
// session with its exact model + effort hover tooltip. The wiring of the participant badge and of the
// plans "Intelligence levels" summary is checked at source level, like i18n.test.mjs does.
//
// COMMAND (from the repository root): node --test tests/front/participants/intelligence-levels.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { COGNITIVE_TIERS, cognitiveTierRank, cognitiveTierOfRank, cognitiveTierForSession } from '../../../web/js/participants/model-selection-pure.js';
import { DICT, setAppLanguage, translate } from '../../../web/js/i18n/i18n-pure.js';

function installFakeDom(fetchHandler) {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    matchMedia: globalThis.matchMedia,
    history: globalThis.history,
    getComputedStyle: globalThis.getComputedStyle,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.dataset = {};
      this.style = { setProperty(k, v) { this[k] = v; } };
      this.hidden = false;
      this.disabled = false;
      this.id = '';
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
      if (child) {
        child.parentNode = this;
        this.children.push(child);
      }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        if (typeof item === 'string' || typeof item === 'number') {
          this.appendChild(globalThis.document.createTextNode(String(item)));
        } else {
          this.appendChild(item);
        }
      }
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
      if (k === 'id') this.id = String(v);
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = String(v);
      }
    }
    getAttribute(k) {
      if (k in this.attributes) return this.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in this.dataset) return String(this.dataset[camel]);
      }
      return null;
    }
    removeAttribute(k) { delete this.attributes[k]; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    click() {
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this });
    }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    focus() {}
    getBoundingClientRect() { return { top: 0, left: 0, right: 100, bottom: 20, width: 100, height: 20 }; }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) { return queryAll(this, sel); }
  }
  function matchesSimple(node, sel) {
    const parts = sel.trim().split(/\s+/);
    if (parts.length > 1) {
      if (!matchesPart(node, parts[parts.length - 1])) return false;
      let cur = node.parentNode;
      for (let i = parts.length - 2; i >= 0; i--) {
        while (cur && !matchesPart(cur, parts[i])) cur = cur.parentNode;
        if (!cur) return false;
        cur = cur.parentNode;
      }
      return true;
    }
    return matchesPart(node, parts[0]);
  }
  function matchesPart(node, part) {
    if (!part || !node || !node.tagName) return false;
    let rest = part;
    const attrMatches = [];
    rest = rest.replace(/\[([^\]]+)\]/g, (_, expr) => { attrMatches.push(expr); return ''; });
    if (rest.startsWith('#')) {
      if (node.id !== rest.slice(1)) return false;
    } else if (rest.includes('.')) {
      const [tag, ...classes] = rest.split('.');
      if (tag && node.tagName !== tag.toUpperCase()) return false;
      for (const c of classes) if (!node.classList.contains(c)) return false;
    } else if (rest && node.tagName !== rest.toUpperCase()) {
      return false;
    }
    for (const expr of attrMatches) {
      const [k, rawVal] = expr.split('=');
      const actual = node.getAttribute(k);
      if (rawVal === undefined) {
        if (actual === null) return false;
      } else {
        const expected = rawVal.replace(/^['"]|['"]$/g, '');
        if (actual !== expected) return false;
      }
    }
    return true;
  }
  function queryAll(root, sel, out = []) {
    for (const child of root.children || []) {
      if (matchesSimple(child, sel)) out.push(child);
      queryAll(child, sel, out);
    }
    return out;
  }

  const body = new FakeNode('body');
  const docEl = new FakeNode('html');
  docEl.appendChild(body);
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) { this.type = type; Object.assign(this, opts); }
  };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.cancelAnimationFrame = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = fetchHandler;
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    body,
    FakeNode,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

// A model-selection view as served by GET /api/v3/ui/model-selection.
const SELECTION = {
  tool_accounts: [
    { provider: 'anthropic', label: 'Claude', filling: 100, saturated: true,
      manual_only: false, windows: [{ window: 'week', utilization: 100, resets_at: '2099-01-08T21:00:00Z' }] },
    { provider: 'google', label: 'Google', filling: 29.6, saturated: false,
      manual_only: false, windows: [] },
    { provider: 'zai', label: 'GLM', filling: 30, saturated: false, manual_only: false },
    { provider: 'cursor', label: 'Acme', filling: 38.2, saturated: false, manual_only: false },
  ],
  levels: {
    10: { rank: 10, role: 'small-hands', model: 'gemini-4-hydrogen-low', tool: 'gemini', tool_account: 'google', filling: 12, saturated: false },
    20: { rank: 20, role: 'agent', model: 'glm-5.3', tool: 'zcode', tool_account: 'zai', filling: 30, saturated: false },
    40: { rank: 40, role: 'expert', model: 'claude-fable-5-2', tool: 'claude-code', tool_account: 'anthropic', filling: 100, saturated: true,
      fallback: { model: 'gemini-4-carbon', tool: 'gemini', tool_account: 'google', provider: 'google', rank: 40, role: 'expert', filling: 29.6 } },
  },
};

test('the 5 cognitive tiers, their ranks and keys', () => {
  assert.deepEqual(COGNITIVE_TIERS.map((t) => t.rank), [10, 20, 30, 40, 50]);
  assert.deepEqual(COGNITIVE_TIERS.map((t) => t.key), ['basic', 'standard', 'advanced', 'expert', 'max']);
  assert.equal(COGNITIVE_TIERS.find((t) => t.defaut).rank, 20);
  assert.equal(cognitiveTierOfRank(30).key, 'advanced');
  assert.equal(cognitiveTierOfRank(55), null);
});

test('tier labels and descriptions read in FR then EN', () => {
  try {
    setAppLanguage('fr');
    assert.deepEqual(COGNITIVE_TIERS.map((t) => t.label), ['Basique', 'Standard', 'Avancé', 'Expert', 'Ultime']);
    assert.equal(COGNITIVE_TIERS[0].help, 'veille, triage, vérifications simples, correction d’un bug identifié, implémentation d’une spec claire et bornée (1–3 fichiers), docs, tests ciblés, audits lecture seule');
    assert.equal(COGNITIVE_TIERS[4].help, 'hors-catégorie');

    setAppLanguage('en');
    assert.deepEqual(COGNITIVE_TIERS.map((t) => t.label), ['Basic', 'Standard', 'Advanced', 'Expert', 'Max']);
    assert.equal(COGNITIVE_TIERS[0].help, 'monitoring, triage, simple checks, fixing an identified bug, implementing a clear and bounded spec (1–3 files), docs, targeted tests, read-only audits');
    assert.equal(COGNITIVE_TIERS[2].help, 'steering, design, UX/UI, demanding creation, complex problems');
    assert.equal(COGNITIVE_TIERS[4].help, 'out-of-category');
  } finally {
    setAppLanguage('fr');
  }
});

test('both level vocabularies and numeric ranks resolve to a cognitive rank', () => {
  // current backend role keys
  assert.equal(cognitiveTierRank('small-hands'), 10);
  assert.equal(cognitiveTierRank('agent'), 20);
  assert.equal(cognitiveTierRank('coordinator'), 30);
  assert.equal(cognitiveTierRank('expert'), 40);
  assert.equal(cognitiveTierRank('no-one-else'), 50);
  // clean pre-1.0 keys
  assert.deepEqual(['basic', 'standard', 'advanced', 'expert', 'max'].map(cognitiveTierRank),
    [10, 20, 30, 40, 50]);
  // case, separators, numeric ranks, level objects
  assert.equal(cognitiveTierRank('Basic'), 10);
  assert.equal(cognitiveTierRank('small_hands'), 10);
  assert.equal(cognitiveTierRank('small hands'), 10);
  assert.equal(cognitiveTierRank(30), 30);
  assert.equal(cognitiveTierRank('40'), 40);
  assert.equal(cognitiveTierRank({ rank: 20 }), 20);
  assert.equal(cognitiveTierRank({ role: 'advanced' }), 30);
  // unknown or malformed: null, never a guess
  assert.equal(cognitiveTierRank('inconnu'), null);
  assert.equal(cognitiveTierRank('15'), null);
  assert.equal(cognitiveTierRank(''), null);
  assert.equal(cognitiveTierRank(null), null);
});

test('a session explicit level wins, with the exact model + effort on hover', () => {
  // level object (rank), tooltip = exact model · effort
  const byLevel = cognitiveTierForSession(
    { level: { rank: 30 }, model: 'gemini-4-neon-high', effort: { level: 'high', source: 'metric' } }, null);
  assert.equal(byLevel.rank, 30);
  assert.equal(byLevel.label, 'Avancé');
  assert.equal(byLevel.tooltip, 'gemini-4-neon-high · high');

  // clean key of the upcoming vocabulary, effort as a plain string
  const byKey = cognitiveTierForSession({ level: 'basic', model: 'gemini-4-hydrogen-low', effort: 'low' }, null);
  assert.equal(byKey.rank, 10);
  assert.equal(byKey.tooltip, 'gemini-4-hydrogen-low · low');

  const requestedWins = cognitiveTierForSession({ requested_level: 'standard', level: 'basic', model: 'x' }, null);
  assert.equal(requestedWins.rank, 20);
  const derivedFallback = cognitiveTierForSession({ requested_level: null, level: 'basic', role: 'Ordonnanceur' }, null);
  assert.equal(derivedFallback.rank, 10);

  // current backend key, no effort: the model alone; no model: no tooltip, the rank stays
  assert.equal(cognitiveTierForSession({ level: 'no-one-else', model: 'claude-fable-5-2' }, null).tooltip, 'claude-fable-5-2');
  const withoutModel = cognitiveTierForSession({ level: 'expert' }, null);
  assert.equal(withoutModel.rank, 40);
  assert.equal(withoutModel.tooltip, null);
});

test('without a level, the model resolves the tier from the arbitration view', () => {
  // exact identifier of a level's winner
  const exact = cognitiveTierForSession({ model: 'glm-5.3' }, SELECTION);
  assert.equal(exact.rank, 20);
  assert.equal(exact.key, 'standard');
  assert.equal(exact.tooltip, 'glm-5.3');

  // effort variant of a level's model: the base key carries the rank
  const variant = cognitiveTierForSession(
    { model: 'gemini-4-hydrogen-xhigh', effort: { level: 'xhigh', source: 'requested' } }, SELECTION);
  assert.equal(variant.rank, 10);
  assert.equal(variant.tooltip, 'gemini-4-hydrogen-xhigh · xhigh');

  // the fallback of a saturated level serves its rank too
  assert.equal(cognitiveTierForSession({ model: 'gemini-4-carbon' }, SELECTION).rank, 40);

  // a non-winning candidate of a level resolves to that level, and effort-qualified models
  // distinguish tiers sharing the same base key
  const withCandidates = {
    levels: {
      20: { rank: 20, role: 'standard', model: 'gemini-4-neon-medium', candidates: [{ model_id: 'gemini-4-neon-medium' }] },
      30: { rank: 30, role: 'advanced', model: 'gemini-4-neon-high', candidates: [{ model_id: 'gemini-4-neon-high' }, { model_id: 'claude-opus-5-5' }] },
      40: { rank: 40, role: 'expert', model: 'gemini-4-neon-xhigh', candidates: [{ model_id: 'gemini-4-neon-xhigh' }] },
    },
  };
  assert.equal(cognitiveTierForSession({ model: 'claude-opus-5-5', effort: { level: 'medium' } }, withCandidates).rank, 30);
  assert.equal(cognitiveTierForSession({ model: 'gemini-4-neon', effort: { level: 'high' } }, withCandidates).rank, 30);
  assert.equal(cognitiveTierForSession({ model: 'gemini-4-neon', effort: { level: 'xhigh' } }, withCandidates).rank, 40);

  // unknown model, no view: nothing invented
  assert.equal(cognitiveTierForSession({ model: 'inconnu-9' }, SELECTION), null);
  assert.equal(cognitiveTierForSession({ model: 'glm-5.3' }, null), null);
  assert.equal(cognitiveTierForSession({}, SELECTION), null);
  assert.equal(cognitiveTierForSession(null, SELECTION), null);
});

test('the new i18n keys hold their EN/FR parity', () => {
  const keys = [
    'tier.10.label', 'tier.10.help', 'tier.20.label', 'tier.20.help', 'tier.30.label', 'tier.30.help',
    'tier.40.label', 'tier.40.help', 'tier.50.label', 'tier.50.help',
    'forfaits.levels_title', 'forfaits.levels_aria', 'forfaits.levels_btn',
    'forfaits.levels_btn_aria',
    'modele.tip_level',
  ];
  for (const k of keys) {
    assert.ok(DICT.fr[k], `missing FR key: ${k}`);
    assert.ok(DICT.en[k], `missing EN key: ${k}`);
    const vars = (s) => [...new Set(s.match(/\{[a-z_]+\}/g) || [])].sort().join(',');
    assert.equal(vars(DICT.en[k]), vars(DICT.fr[k]), `different variables: ${k}`);
  }
  assert.notEqual(translate('fr', 'forfaits.levels_title'), translate('en', 'forfaits.levels_title'));
});

test('the participant card wires the tier badge and its hover tooltip', async () => {
  const calls = [];
  const jsonRes = (data) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => data,
    text: async () => JSON.stringify(data),
  });
  const dom = installFakeDom(async (url) => {
    calls.push(url);
    return jsonRes(String(url).includes('/model-selection') ? SELECTION : {});
  });
  try {
    const { peopleCard } = await import('../../../web/js/participants/participants.js');
    setAppLanguage('fr');
    const card = peopleCard({
      id: 1,
      scope: 'private',
      state: 'open',
      participants: [
        { code: 'z1', agent_type: 'zcode', model: 'glm-5.3', effort: { level: 'medium' }, requested_level: 'standard' },
        { code: 'h1', agent_type: 'gemini', model: 'gemini-4-hydrogen-low', effort: 'low' },
      ],
    }, new Map());
    dom.body.appendChild(card);

    // Wait for the async GET /api/v3/ui/model-selection to settle and patch badges in place.
    await new Promise((r) => setTimeout(r, 10));

    assert.ok(calls.some((u) => String(u).includes('/api/v3/ui/model-selection')));
    const chips = card.querySelectorAll('.ppl');
    assert.equal(chips.length, 2);

    const badge0 = chips[0].querySelector('.ppl-niveau');
    assert.ok(badge0);
    assert.equal(badge0.textContent, 'Standard');
    assert.equal(badge0.getAttribute('title'), 'glm-5.3 · medium');
    assert.equal(badge0.getAttribute('aria-label'), 'glm-5.3 · medium');

    const badge1 = chips[1].querySelector('.ppl-niveau');
    assert.ok(badge1);
    assert.equal(badge1.textContent, 'Basique');
    assert.equal(badge1.title, 'gemini-4-hydrogen-low · low');
    assert.equal(badge1.getAttribute('aria-label'), 'gemini-4-hydrogen-low · low');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('the plans ribbon opens the levels panel', async () => {
  const calls = [];
  const jsonRes = (data) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => data,
    text: async () => JSON.stringify(data),
  });
  const dom = installFakeDom(async (url) => {
    calls.push(String(url));
    const u = String(url);
    if (u.includes('/model-selection/panel')) {
      return jsonRes({ levels: Object.values(SELECTION.levels), tool_accounts: SELECTION.tool_accounts });
    }
    if (u.includes('/model-selection')) {
      return jsonRes(SELECTION);
    }
    return jsonRes({
      tool_accounts: [{
        id: 1,
        provider: 'anthropic',
        label: 'Claude',
        machines: ['host-a'],
        quotas: [{ window: 'week', utilization: 50, resets_at: '2099-01-08T21:00:00Z' }],
      }],
      items: [],
    });
  });
  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.js');
    setAppLanguage('fr');
    await refreshPlans();
    await new Promise((r) => setTimeout(r, 10));

    const btn = host.querySelector('.pl-levels-btn');
    assert.ok(btn, 'levels button is rendered');
    assert.equal(btn.getAttribute('aria-label'), translate('fr', 'forfaits.levels_btn_aria'));

    btn.click();
    await new Promise((r) => setTimeout(r, 10));

    assert.ok(calls.some((u) => u.includes('/api/v3/ui/model-selection/panel')));
    assert.ok(host.querySelector('.pl-levels-pop'), 'levels popover is opened');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
