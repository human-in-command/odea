// Unit tests for Team Sharing UX: the Machines read-only loan summary, the loan
// lines of the Teams screen, and participant owner resolution in team threads.
//
// COMMAND (from the repository root):
//   node --test tests/front/people/team-sharing-ux.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import * as L from '../../../web/js/core/layout-pure.js';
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
      this.style = {};
      this.className = '';
      this.textContent = '';
      this.listeners = {};
    }
    appendChild(child) {
      if (child) { child.parentNode = this; this.children.push(child); }
      return child;
    }
    setAttribute(k, v) { this.attributes[k] = String(v); if (k === 'title') this.title = String(v); }
    getAttribute(k) { return this.attributes[k] ?? null; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
  }
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) { this.type = type; Object.assign(this, opts); }
  };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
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

test('machineLentSummary returns null when no active shared agents, else counts and deduplicates teams', () => {
  const avs = [
    { id: 1, agent: { name: 'a1', machine: 'alpha' }, team: { id: 10, name: 'Studio' }, active: true },
    { id: 2, agent: { name: 'a2', machine: 'alpha' }, team: { id: 10, name: 'Studio' }, active: true },
    { id: 3, agent: { name: 'a3', machine: 'alpha' }, team: { id: 11, name: 'Ops' }, active: false },
    { id: 4, agent: { name: 'b1', machine: 'beta' }, team: { id: 10, name: 'Studio' }, active: true },
  ];
  assert.equal(L.machineLentSummary('gamma', avs), null);
  const alpha = L.machineLentSummary('alpha', avs);
  assert.equal(alpha.count, 2);
  assert.deepEqual(alpha.teams, ['Studio']);
});

test('lentAgentLines lists the loans of one team, sorted, with the raw availability', () => {
  const avs = [
    { id: 4, agent: { name: 'zeta', machine: 'alpha' }, team: { id: 10 }, direction: 'both',
      expires_at: '2026-10-31T22:30:00Z', liaison: { open: true } },
    { id: 2, agent: { name: 'beta-bot', machine: 'beta' }, team: { id: 10 }, direction: 'listen',
      expires_at: null, liaison: null },
    { id: 3, agent: { name: 'ops-bot', machine: 'beta' }, team: { id: 11 }, direction: 'listen',
      expires_at: null, liaison: null },
  ];
  const lines = L.lentAgentLines(avs, 10);
  assert.deepEqual(lines.map((x) => [x.id, x.name, x.machine, x.liaisonOpen]), [
    [2, 'beta-bot', 'beta', false],
    [4, 'zeta', 'alpha', true],
  ]);
  assert.equal(lines[1].raw, avs[0]);
  assert.deepEqual(L.lentAgentLines(avs, 12), []);
});

test('canOpenTeamManage admits managers and anyone with a loan in the team', () => {
  assert.equal(L.canOpenTeamManage(true, []), true);
  assert.equal(L.canOpenTeamManage(false, [{ id: 1 }]), true);
  assert.equal(L.canOpenTeamManage(false, []), false);
});

test('hasLoansInTeams keeps a plain member drawer open while a loan lives there', () => {
  assert.equal(L.hasLoansInTeams([{ team: { id: 11 } }], [{ id: 11 }, { id: 12 }]), true);
  assert.equal(L.hasLoansInTeams([{ team: { id: 99 } }], [{ id: 11 }]), false);
  assert.equal(L.hasLoansInTeams([], [{ id: 11 }]), false);
});

test('participantOwnerLabel resolves direct fields and team-agents map fallback', () => {
  const map = new Map([['gemini', 'Owner One']]);
  assert.equal(L.participantOwnerLabel({ owner_display_name: 'Alice' }, map), 'Alice');
  assert.equal(L.participantOwnerLabel({ owner: { display_name: 'Bob', login: 'bob' } }, map), 'Bob');
  assert.equal(L.participantOwnerLabel({ owner: { login: 'carol' } }, map), 'carol');
  assert.equal(L.participantOwnerLabel({ lent_by: 'Dave' }, map), 'Dave');
  assert.equal(L.participantOwnerLabel({ name: 'Gemini' }, map), 'Owner One');
  assert.equal(L.participantOwnerLabel({ handle: 'gemini@alpha' }, map), 'Owner One');
  assert.equal(L.participantOwnerLabel({ handle: 'unknown@alpha' }, map), null);
});

test('groupTeamParticipants separates humans and lent agents cleanly', () => {
  const grouped = L.groupTeamParticipants([
    { handle: 'alice', agent_type: 'human' },
    { handle: 'gemini@alpha', agent_type: 'gemini' },
    { handle: 'bob', agent_type: 'human' },
    { handle: 'codex@alpha', agent_type: 'codex' },
  ], 'human');
  assert.deepEqual(grouped.humans.map((p) => p.handle), ['alice', 'bob']);
  assert.deepEqual(grouped.agents.map((p) => p.handle), ['gemini@alpha', 'codex@alpha']);
});

test('expiryLabel localizes FR and EN no-expiry fallback', () => {
  setAppLanguage('fr');
  assert.equal(L.expiryLabel(null), 'sans échéance');
  setAppLanguage('en');
  assert.equal(L.expiryLabel(null), 'no expiry');
  setAppLanguage('fr');
});

test('machineLentSummaryLine renders a read-only summary line only when the machine has active loans', async () => {
  const restore = installMinimalDom();
  try {
    setAppLanguage('en');
    const { machineLentSummaryLine } = await import('../../../web/js/core/layouts.js');
    const avs = [
      { id: 1, agent: { name: 'a1', machine: 'alpha' }, team: { id: 10, name: 'Studio' }, active: true },
      { id: 2, agent: { name: 'a2', machine: 'alpha' }, team: { id: 10, name: 'Studio' }, active: true },
    ];
    assert.equal(machineLentSummaryLine('gamma', avs), null);

    const line = machineLentSummaryLine('alpha', avs);
    assert.ok(line);
    assert.equal(line.className, 'mc-lent-summary');
    assert.equal(line.children[0].className, 'mc-lent-pill');
    assert.match(line.children[0].textContent, /2/);
    assert.match(line.children[0].textContent, /Studio/);
  } finally {
    setAppLanguage('fr');
    restore();
  }
});
