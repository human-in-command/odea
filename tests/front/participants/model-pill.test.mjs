// Pure tests: the writing rule of the "model · effort" pill.
//   node --test tests/front/participants/model-pill.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { baseModel, briefLabel, modelPill, sessionLevelInfo } from '../../../web/js/participants/model-pure.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

function installMinimalDom() {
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
      this.className = '';
      this.textContent = '';
    }
    appendChild(child) {
      if (child) {
        child.parentNode = this;
        this.children.push(child);
      }
      return child;
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
    }
    getAttribute(k) { return this.attributes[k] ?? null; }
  }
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
  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

test('short label: Claude as "Family x.y", others at last segment', () => {
  assert.equal(briefLabel('claude-sonnet-5-5'), 'Sonnet 5.5');
  assert.equal(briefLabel('claude-opus-5-5'), 'Opus 5.5');
  assert.equal(briefLabel('claude-opus-5-5-fast'), 'Opus 5.5 Fast');
  assert.equal(briefLabel('claude-sonnet-4-5-20250929'), 'Sonnet 4.5');
  assert.equal(briefLabel('claude-sonnet-5'), 'Sonnet 5');
  assert.equal(briefLabel('account:zai/GLM-5.3'), 'GLM-5.3');
  assert.equal(briefLabel({ id: 'x/y', libelle: 'Auto' }), 'Auto');
  assert.equal(briefLabel(null), '');
});

test('model with known effort', () => {
  const p = modelPill('claude-sonnet-5-5', { level: 'medium', source: 'metric' });
  assert.equal(p.texte, 'Sonnet 5.5 · medium');
  assert.equal(p.effort, 'medium');
  assert.match(p.titre, /claude-sonnet-5-5/);
  assert.match(p.titre, /lu par le connecteur/);
  assert.match(modelPill('claude-opus-5-5', { level: 'high', source: 'launch' }).titre,
    /demandé au lancement/);
  assert.equal(modelPill('gemini-4-neon-high', { level: 'high', source: 'metric' }).texte, 'Neon 4 · high');
  assert.equal(modelPill('gemini-4-neon-xhigh', { level: 'xhigh', source: 'metric' }).texte, 'Neon 4 · xhigh');
  assert.equal(modelPill('gemini-4-carbon-medium', { level: 'medium', source: 'metric' }).texte, 'Carbon 4 · medium');
});

test('unknown effort: model only, never "tool default"', () => {
  for (const e of [null, undefined, {}, { level: '' }]) {
    const p = modelPill('claude-opus-5-5', e);
    assert.equal(p.texte, 'Opus 5.5');
    assert.equal(p.effort, null);
    assert.doesNotMatch(p.titre + p.texte, /défaut/);
  }
});

test('without model: nothing', () => {
  assert.equal(modelPill(null, { level: 'high' }), null);
  assert.equal(modelPill('', null), null);
});

test('modelLabel (chips, "By model" pie charts) matches the pill', async () => {
  const restore = installMinimalDom();
  try {
    const { modelLabel } = await import('../../../web/js/core/core.js');
    assert.equal(modelLabel('claude-sonnet-5-5'), briefLabel('claude-sonnet-5-5'));
    assert.equal(modelLabel('account:zai/GLM-5.3'), 'GLM-5.3');
    assert.equal(baseModel('claude-sonnet-5-5-medium'), 'claude-sonnet-5-5');
    assert.equal(baseModel('claude-opus-5-5-fast'), 'claude-opus-5-5-fast');
    // catalog entries keep their declared label
    assert.equal(modelLabel({ id: 'claude-sonnet-5-5', libelle: 'Sonnet maison' }), 'Sonnet maison');
  } finally {
    restore();
  }
});

test('resolved Odea level replaces raw model · effort on the pill, keeping details on hover (FR & EN)', () => {
  try {
    setAppLanguage('fr');
    const pFr = modelPill('claude-opus-5-5', { level: 'medium', source: 'metric' }, 'advanced');
    assert.equal(pFr.texte, 'Avancé');
    assert.deepEqual(pFr.niveau, { rank: 30, key: 'advanced', label: 'Avancé' });
    assert.match(pFr.titre, /modèle : claude-opus-5-5/);
    assert.match(pFr.titre, /effort : medium \(servi, lu par le connecteur\)/);
    assert.doesNotMatch(pFr.texte, /Opus|medium/i);

    assert.deepEqual(
      ['basic', 'standard', 'advanced', 'expert', 'max'].map((k) => modelPill('claude-opus-5-5', null, k).texte),
      ['Basique', 'Standard', 'Avancé', 'Expert', 'Ultime'],
    );
    // Level known without model still renders the tier pill with a localized tooltip.
    const onlyLvlFr = modelPill(null, null, 'expert');
    assert.equal(onlyLvlFr.texte, 'Expert');
    assert.equal(onlyLvlFr.titre, 'niveau : Expert');

    setAppLanguage('en');
    const pEn = modelPill('claude-opus-5-5', { level: 'medium', source: 'metric' }, 'advanced');
    assert.equal(pEn.texte, 'Advanced');
    assert.deepEqual(pEn.niveau, { rank: 30, key: 'advanced', label: 'Advanced' });
    assert.match(pEn.titre, /model: claude-opus-5-5/);
    assert.match(pEn.titre, /effort: medium \(served, read by connector\)/);
    assert.deepEqual(
      ['basic', 'standard', 'advanced', 'expert', 'max'].map((k) => modelPill('claude-opus-5-5', null, k).texte),
      ['Basic', 'Standard', 'Advanced', 'Expert', 'Max'],
    );
    const onlyLvlEn = modelPill('', null, 50);
    assert.equal(onlyLvlEn.texte, 'Max');
    assert.equal(onlyLvlEn.titre, 'level: Max');

    // Unknown level falls back to raw model · effort.
    const fallback = modelPill('claude-opus-5-5', { level: 'medium', source: 'metric' }, 'unknown-tier');
    assert.equal(fallback.niveau, null);
    assert.equal(fallback.texte, 'Opus 5.5 · medium');

    // Object references and numeric ranks resolve too.
    assert.equal(sessionLevelInfo({ rank: 20 }).key, 'standard');
    assert.equal(sessionLevelInfo({ key: 'basic' }).rank, 10);
    assert.equal(sessionLevelInfo(null), null);
  } finally {
    setAppLanguage('fr');
  }
});

test('modelBadge renders the resolved Odea tier pill or falls back to model · effort', async () => {
  const restore = installMinimalDom();
  try {
    setAppLanguage('fr');
    const { modelBadge } = await import('../../../web/js/core/core.js');

    const tiered = modelBadge('claude-opus-5-5', { level: 'medium', source: 'metric' }, 'advanced');
    assert.equal(tiered.className, 'tag modele ppl-niveau');
    assert.equal(tiered.textContent, 'Avancé');
    assert.match(tiered.title, /claude-opus-5-5/);
    assert.match(tiered.getAttribute('aria-label'), /medium/);

    const fallback = modelBadge('claude-sonnet-5-5', { level: 'medium', source: 'metric' }, null);
    assert.equal(fallback.className, 'tag modele');
    assert.equal(fallback.children[0].textContent, 'Sonnet 5.5');
    assert.equal(fallback.children[1].className, 'eff');
    assert.equal(fallback.children[1].textContent, ' · medium');

    assert.equal(modelBadge(null, null, null), null);
  } finally {
    setAppLanguage('fr');
    restore();
  }
});

test('requested session level takes precedence over model-derived level and falls back when absent', () => {
  assert.equal(modelPill('claude-opus-5-5', null, { requested_level: 'standard', level: 'basic' }).niveau.key, 'standard');
  assert.equal(modelPill('claude-opus-5-5', null, {
    requested_level: null, level: 'basic', role: 'Ordonnanceur',
  }).niveau.key, 'basic');
  assert.equal(modelPill('claude-opus-5-5', null, {
    requested_level: 'standard', level: 'basic', role: 'Ouvrier',
  }).niveau.key, 'standard');
});
