import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const I = await import(STATIC + 'js/i18n/i18n-pure.ts');
await Promise.all([I.loadLanguage('fr'), I.loadLanguage('en')]);
const P = await import(STATIC + 'js/network/network-structure-layer-pure.ts');
const U = await import(STATIC + 'js/core/unread-pure.ts');

function memoryStorage(initial = {}) {
  const map = new Map(Object.entries(initial));
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => { map.set(k, String(v)); },
    removeItem: (k) => { map.delete(k); },
    has: (k) => map.has(k),
  };
}

test('structure layer pure defaults, normalization, storage and phone guard', () => {
  assert.equal(P.DEFAULT_STRUCTURE_LAYER, false);
  assert.equal(P.normalizeStructureLayer(undefined), false);
  assert.equal(P.normalizeStructureLayer(null), false);
  assert.equal(P.normalizeStructureLayer(false), false);
  assert.equal(P.normalizeStructureLayer('0'), false);
  assert.equal(P.normalizeStructureLayer('false'), false);
  assert.equal(P.normalizeStructureLayer('yes'), false);
  assert.equal(P.normalizeStructureLayer(true), true);
  assert.equal(P.normalizeStructureLayer('1'), true);
  assert.equal(P.normalizeStructureLayer('true'), true);

  const store = memoryStorage();
  assert.equal(P.readStructureLayer(null), false);
  assert.equal(P.readStructureLayer(store), false);
  assert.equal(P.writeStructureLayer(store, true), true);
  assert.equal(store.getItem(P.STRUCTURE_LAYER_KEY), '1');
  assert.equal(P.readStructureLayer(store), true);
  assert.equal(P.writeStructureLayer(store, false), true);
  assert.equal(store.has(P.STRUCTURE_LAYER_KEY), false);
  assert.equal(P.readStructureLayer(store), false);

  const broken = {
    getItem() { throw new Error('blocked'); },
    setItem() { throw new Error('blocked'); },
    removeItem() { throw new Error('blocked'); },
  };
  assert.equal(P.readStructureLayer(broken), false);
  assert.equal(P.writeStructureLayer(broken, true), false);
  assert.equal(P.writeStructureLayer(null, true), false);

  assert.equal(P.structureLayerShown(false, false), false);
  assert.equal(P.structureLayerShown(true, false), true);
  assert.equal(P.structureLayerShown(true, true), false);
  assert.equal(P.structureLayerShown(false, true), false);

  const thread = { crew: { crew_id: 1, crew_name: 'Support', structure_id: 2, structure_name: 'Support Org' } };
  const session = { structure_seat: { key: 'lead', name: 'Lead' } };
  assert.equal(P.crewNameOf(thread), 'Support Org');
  assert.equal(P.crewNameOf({}), '');
  assert.equal(P.seatNameOf(session), 'Lead');
  assert.equal(P.seatNameOf({}), '');
  assert.equal(P.shownCrewName(thread, false), '');
  assert.equal(P.shownCrewName(thread, true), 'Support Org');
  assert.equal(P.shownSeatName(session, false), '');
  assert.equal(P.shownSeatName(session, true), 'Lead');
});

test('unread sentence names structure_crews in French and English', () => {
  assert.match(U.unreadSentence(['structure_crews'], 'en'), /structures/);
  assert.doesNotMatch(U.unreadSentence(['structure_crews'], 'en'), /part of the answer/);
  assert.match(U.unreadSentence(['structure_crews'], 'fr'), /structures/);
  assert.doesNotMatch(U.unreadSentence(['structure_crews'], 'fr'), /une partie de la réponse/);
});

test('structure layer control, labels, hover details and phone exclusion', async () => {
  const env = installFakeDom();
  let phoneMatches = false;
  globalThis.window.matchMedia = (q) => ({
    matches: q.includes('899px') ? phoneMatches : false,
    addEventListener() {},
    removeEventListener() {},
  });
  try {
    env.mountNetworkDom();
    const { isStructureLayerOn, setStructureLayer, structureLayerActive, structureLayerControl } =
      await import(STATIC + 'js/network/network-structure-sign.ts');
    const { sessionTag } = await import(STATIC + 'js/network/network-tags.ts');
    const { threadTag } = await import(STATIC + 'js/network/network-names.ts');
    const { showTipNode } = await import(STATIC + 'js/network/network-tips.ts');
    const { graph } = await import(STATIC + 'js/network/network-graph.ts');

    graph.curvesRead = { readAt: Date.now(), inFlight: false };
    graph.dayCurvesRead = { readAt: Date.now(), inFlight: false };
    I.setAppLanguage('en');
    setStructureLayer(false);

    const seatedSession = {
      session_id: 21,
      code: 's21',
      role: 'Planner',
      agent_handle: 'odea-claude@host',
      agent_type: 'claude-code',
      state: 'listening',
      messages: 4,
      recent: 1,
      threads: [10],
      structure_seat: { key: 'lead', name: 'Lead Reviewer' },
    };
    const plainSession = {
      ...seatedSession,
      session_id: 22,
      code: 's22',
      structure_seat: undefined,
    };
    const crewThread = {
      id: 10,
      subject: 'Release triage',
      state: 'open',
      messages: 8,
      messages_total: 8,
      recent: 2,
      last_activity_at: new Date().toISOString(),
      crew: { crew_id: 3, crew_name: 'Support', structure_id: 2, structure_name: 'Support Desk' },
    };
    const plainThread = { ...crewThread, id: 11, crew: undefined };

    assert.equal(isStructureLayerOn(), false);
    assert.equal(structureLayerActive(), false);

    const control = structureLayerControl();
    const buttons = [...control.querySelectorAll('[data-structures-choice]')];
    assert.equal(buttons.length, 2);
    assert.equal(buttons[0].getAttribute('aria-checked'), 'true');
    assert.equal(buttons[1].getAttribute('aria-checked'), 'false');

    const card = env.doc.createElement('div');
    sessionTag(card, seatedSession);
    assert.equal(card.querySelector('.gl-structure'), null);
    assert.equal(card.querySelector('.gl-more .tt-structure'), null);

    const tEl = env.doc.createElement('span');
    threadTag(tEl, crewThread);
    assert.equal(tEl.querySelector('.gl-structure'), null);
    assert.equal(tEl.classList.contains('held'), false);

    const tip = env.doc.querySelector('#gtip');
    showTipNode({ id: 't:10', fil: crewThread }, false);
    assert.equal(tip.querySelector('.tt-structure'), null);

    setStructureLayer(true);
    assert.equal(isStructureLayerOn(), true);
    assert.equal(structureLayerActive(), true);
    assert.equal(buttons[0].getAttribute('aria-checked'), 'false');
    assert.equal(buttons[1].getAttribute('aria-checked'), 'true');

    sessionTag(card, seatedSession);
    const cardSign = card.querySelector('.gl-l1 .gl-structure');
    assert.ok(cardSign, 'seated session gets corner structure sign in .gl-l1');
    assert.equal(cardSign.title, 'Lead Reviewer');
    const cardSeat = card.querySelector('.gl-more .tt-structure');
    assert.ok(cardSeat, 'hovered card details show seat name');
    assert.equal(cardSeat.textContent, 'Lead Reviewer');
    assert.doesNotMatch(cardSeat.textContent, /Support Desk/);

    const plainCard = env.doc.createElement('div');
    sessionTag(plainCard, plainSession);
    assert.equal(plainCard.querySelector('.gl-structure'), null);
    assert.equal(plainCard.querySelector('.gl-more .tt-structure'), null);

    threadTag(tEl, crewThread);
    const tSign = tEl.querySelector('.gl-structure');
    assert.ok(tSign, 'crew thread gets structure sign');
    assert.equal(tSign.title, 'Support Desk');
    assert.equal(tEl.classList.contains('held'), true);

    const plainTEl = env.doc.createElement('span');
    threadTag(plainTEl, plainThread);
    assert.equal(plainTEl.querySelector('.gl-structure'), null);
    assert.equal(plainTEl.classList.contains('held'), false);

    showTipNode({ id: 't:10', fil: crewThread }, false);
    const tTip = tip.querySelector('.tt-structure');
    assert.ok(tTip, 'thread hover shows structure name');
    assert.equal(tTip.textContent, 'Structure Support Desk');

    phoneMatches = true;
    assert.equal(structureLayerActive(), false);
    sessionTag(card, seatedSession);
    assert.equal(card.querySelector('.gl-structure'), null);
    assert.equal(card.querySelector('.gl-more .tt-structure'), null);
    threadTag(tEl, crewThread);
    assert.equal(tEl.querySelector('.gl-structure'), null);
    assert.equal(tEl.classList.contains('held'), false);
    showTipNode({ id: 't:10', fil: crewThread }, false);
    assert.equal(tip.querySelector('.tt-structure'), null);
    showTipNode({ id: 's:s21', sess: seatedSession }, true);
    assert.equal(tip.querySelector('.tt-structure'), null);

    phoneMatches = false;
    setStructureLayer(false);
    sessionTag(card, seatedSession);
    threadTag(tEl, crewThread);
    assert.equal(card.querySelector('.gl-structure'), null);
    assert.equal(card.querySelector('.gl-more .tt-structure'), null);
    assert.equal(tEl.querySelector('.gl-structure'), null);
    assert.equal(tEl.classList.contains('held'), false);
  } finally {
    env.restore();
  }
});
