// real-time activity, en_tour alignment and strict ground truth when an electron
// arrives.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { agentState, sessionActivityState, stateLine } from '../../../web/js/activity/activity-pure.js';
import { createIgnition, ELECTRONS, IMPACT_LEAD_MS, recordDeliveryImpact, workingSynced } from '../../../web/js/network/network-pure.js';

test('sessionActivityState and stateLine align Participants and Network on in_turn when activity is unknown', () => {
  const sInconnueEnTour = { id: 42, in_turn: true, activity: { state: 'unknown' } };
  assert.equal(sessionActivityState(sInconnueEnTour), 'working');
  assert.deepEqual(stateLine(sInconnueEnTour, Date.now()), {
    state: 'working',
    label: 'travaille',
    detail: 'tour en cours',
    sinceS: null,
  });
  assert.equal(agentState([sInconnueEnTour]), 'working');

  // But an explicit "inactif" state (e.g. background job) is never overwritten
  const sInactive = { id: 43, in_turn: false, activity: { state: 'idle', detail: 'job de fond' } };
  assert.equal(sessionActivityState(sInactive), 'idle');
});

test('strict ground truth: never light up if the model is not actually working (e.g. exhausted credit)', () => {
  const allumage = createIgnition();
  const t0 = 10_000;
  recordDeliveryImpact(allumage, 's:nexus#sans-credit', t0, ELECTRONS.dureeMs, { dejaAuTravail: false });

  // Neither during the flight, nor at impact, nor after: as long as travailleServeur
  // is false, the column stays off!
  assert.equal(workingSynced(allumage, 's:nexus#sans-credit', false, t0 + 500), false);
  assert.equal(workingSynced(allumage, 's:nexus#sans-credit', false, t0 + ELECTRONS.dureeMs), false);
  assert.equal(workingSynced(allumage, 's:nexus#sans-credit', false, t0 + ELECTRONS.dureeMs + 1500), false);
});

test('if the model is actually working, the column waits for electron flight end then lights up on real confirmation', () => {
  const allumage = createIgnition();
  const t0 = 20_000;
  recordDeliveryImpact(allumage, 's:nexus#nx01', t0, ELECTRONS.dureeMs, { dejaAuTravail: false });

  // The connector confirms travaille=true as soon as t0 + 600 ms: held back until the
  // electron touches the column
  assert.equal(workingSynced(allumage, 's:nexus#nx01', true, t0 + 600), false);

  // At impact, travailleServeur === true: the column lights up and faithfully follows
  // the real state!
  const tImpact = t0 + ELECTRONS.dureeMs - IMPACT_LEAD_MS;
  assert.equal(workingSynced(allumage, 's:nexus#nx01', true, tImpact), true);
  assert.equal(workingSynced(allumage, 's:nexus#nx01', true, tImpact + 8000), true);
  assert.equal(workingSynced(allumage, 's:nexus#nx01', false, tImpact + 8100), false);

  // A session already working does not go off during the flight of a second electron
  recordDeliveryImpact(allumage, 's:nexus#active', t0, ELECTRONS.dureeMs, { dejaAuTravail: true });
  assert.equal(workingSynced(allumage, 's:nexus#active', true, t0 + 300), true);
});

test('activity top-bar popover displays unreadSentence when GET /api/v3/activity returns unread parts', async () => {
  const { installFakeDom } = await import('../network/network-test-helpers.mjs');
  const { unreadSentence } = await import('../../../web/js/core/unread-pure.js');
  installFakeDom({
    fetchHandler: async () => {
      const body = { now: new Date().toISOString(), machines: [], unread: ['project_index'] };
      return { ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
    },
  });
  const { document } = globalThis;
  const wrap = document.createElement('div');
  wrap.id = 'activite';
  const btn = document.createElement('button');
  btn.id = 'activite-btn';
  const pop = document.createElement('div');
  pop.id = 'activite-pop';
  pop.hidden = false;
  wrap.appendChild(btn);
  wrap.appendChild(pop);
  document.body.appendChild(wrap);

  const { readActivity } = await import('../../../web/js/activity/activity.js');
  await readActivity();
  const line = pop.querySelector('.error-line');
  assert.ok(line, 'activity popover unread line rendered');
  assert.equal(line.getAttribute('role'), 'status');
  assert.equal(line.textContent, unreadSentence(['project_index']));
});
