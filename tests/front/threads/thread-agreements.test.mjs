import assert from 'node:assert/strict';
import { after, test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { agreementThreadSignature, pendingThreadAgreements } from '../../../web/js/threads/thread-agreements-pure.ts';

const { restore } = installDom();
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
globalThis.dispatchEvent ??= () => true;
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
const { setAgreementsThread, threadAgreementsZone } = await import('../../../web/js/threads/thread-agreements.ts');
const { threadFacts } = await import('../../../web/js/threads/thread-rail.ts');

setAppLanguage('fr');

const pendingCard = (overrides = {}) => ({
  id: 42,
  crew_id: 5,
  crew_name: 'Équipe A',
  gesture: 'enter_thread',
  structure_id: 3,
  state: 'pending',
  act: 'enter_thread',
  why: 'besoin',
  asked_by: 'alice@odea',
  asker_seat: 'Pilotage',
  approver: 'owner',
  thread_id: 12,
  thread_subject: 'Sujet 12',
  created_at: '2026-12-01T10:00:00Z',
  ...overrides,
});

function descendants(node, out = []) {
  for (const child of node.children || []) {
    out.push(child);
    descendants(child, out);
  }
  return out;
}

test('pendingThreadAgreements filters by threadId and pending state', () => {
  const list = [
    pendingCard({ id: 1, thread_id: 12, state: 'pending' }),
    pendingCard({ id: 2, thread_id: 12, state: 'accepted' }),
    pendingCard({ id: 3, thread_id: 99, state: 'pending' }),
  ];
  assert.deepEqual(pendingThreadAgreements(list, 12).map((a) => a.id), [1]);
  assert.deepEqual(pendingThreadAgreements(null, 12), []);
});

test('agreementThreadSignature changes with language and card fields', () => {
  const a = pendingCard();
  assert.notEqual(agreementThreadSignature(a, 'fr'), agreementThreadSignature(a, 'en'));
  assert.notEqual(agreementThreadSignature(a, 'fr'), agreementThreadSignature(pendingCard({ new_subject: 'X' }), 'fr'));
});

test('threadAgreementsZone stays hidden with no pending agreement and renders when present', () => {
  ptState.data = { agreements: [pendingCard({ thread_id: 99 })] };
  const zone = threadAgreementsZone();
  setAgreementsThread(zone, 12);
  assert.equal(zone.hidden, true);
  assert.equal(zone.children.length, 0);

  ptState.data = { agreements: [pendingCard()] };
  setAgreementsThread(zone, 12);
  assert.equal(zone.hidden, false);
  assert.equal(zone.children.length, 1);
  assert.match(zone.textContent, /Donner ton accord/);
});

test('accept sends POST yes and calls refreshForYou', async () => {
  const calls = [];
  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), method: init?.method, body: JSON.parse(String(init?.body || '{}')) });
    return { ok: true, status: 200, headers: new Map(), json: async () => ({}), text: async () => '{}' };
  };
  let refreshed = null;
  ptState.callbacks.refreshForYou = async (reason) => { refreshed = reason; };
  ptState.data = { agreements: [pendingCard({ id: 51 })] };
  const zone = threadAgreementsZone();
  setAgreementsThread(zone, 12);

  const acceptBtn = descendants(zone).find((el) => el.tagName === 'BUTTON' && el.classList.contains('primary'));
  acceptBtn.dispatchEvent({ type: 'click' });
  await new Promise((r) => setTimeout(r, 10));

  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, '/api/v3/agreements/51/answer');
  assert.deepEqual(calls[0].body, { answer: 'yes' });
  assert.equal(refreshed, 'geste');
  globalThis.fetch = origFetch;
});

test('refuse expands reason input, preserves draft on redraw, and sends POST no with reason', async () => {
  const calls = [];
  const origFetch = globalThis.fetch;
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), method: init?.method, body: JSON.parse(String(init?.body || '{}')) });
    return { ok: true, status: 200, headers: new Map(), json: async () => ({}), text: async () => '{}' };
  };
  ptState.callbacks.refreshForYou = async () => {};
  ptState.data = { agreements: [pendingCard({ id: 62 })] };
  const zone = threadAgreementsZone();
  setAgreementsThread(zone, 12);

  const refuseBtn = descendants(zone).find((el) => el.tagName === 'BUTTON' && el.classList.contains('danger') && el.textContent === 'Refuser');
  refuseBtn.dispatchEvent({ type: 'click' });

  const input = descendants(zone).find((el) => el.tagName === 'INPUT');
  input.value = 'Pas maintenant';
  input.dispatchEvent({ type: 'input' });

  try {
    setAppLanguage('en');
    setAgreementsThread(zone, 12);

    const inputEn = descendants(zone).find((el) => el.tagName === 'INPUT');
    assert.equal(inputEn.value, 'Pas maintenant');

    const sendBtn = descendants(zone).find((el) => el.tagName === 'BUTTON' && el.textContent === 'Send');
    assert.equal(sendBtn.disabled, false);
    sendBtn.dispatchEvent({ type: 'click' });
    await new Promise((r) => setTimeout(r, 10));

    assert.equal(calls.length, 1);
    assert.equal(calls[0].url, '/api/v3/agreements/62/answer');
    assert.deepEqual(calls[0].body, { answer: 'no', reason: 'Pas maintenant' });
  } finally {
    setAppLanguage('fr');
    globalThis.fetch = origFetch;
  }
});

test('threadFacts shows structure_agreements only when non-empty', () => {
  const baseThread = {
    id: 12,
    subject: 'Sujet',
    created_at: '2026-12-01T10:00:00Z',
    last_activity_at: '2026-12-01T10:00:00Z',
    state: 'open',
    access: 'invite',
  };
  const without = threadFacts(baseThread);
  assert.equal(without.textContent.includes('Accords'), false);

  const withAg = threadFacts({
    ...baseThread,
    structure_agreements: [
      { crew_id: 5, structure_id: 3, version: 1, asked_by: 'alice@odea', accepted_by: 'bob@odea', accepted_as: 'owner' },
    ],
  });
  assert.match(withAg.textContent, /Accords/);
  assert.match(withAg.textContent, /demandé par alice, accepté par bob/);
});

after(() => restore());
