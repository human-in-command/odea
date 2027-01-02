import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const answers = new Map();
let projects = { items: [] };
installFakeDom({
  fetchHandler: (url) => {
    const text = String(url);
    if (text.includes('/projects')) {
      return Promise.resolve({ ok: true, status: 200, headers: new Headers(), json: async () => projects, text: async () => JSON.stringify(projects) });
    }
    return new Promise((resolve) => {
      const respond = (body) => resolve({ ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) });
      answers.set(Number(text.match(/structures\/(\d+)\//)[1]), respond);
    });
  },
});

const { attachStructurePlans } = await import('../../../web/js/for-you/for-you-structure-plans.ts');

const card = (structure) => ({ id: structure, after: { structure_id: structure, version: 1 } });
const answer = { structure: { name: 'Support', purpose: '', plan: { seats: [], threads: [] } }, documents: {} };
const settle = () => new Promise((resolve) => setTimeout(resolve, 20));

test('nothing waits for a plan, and one not read holds no other card back', async () => {
  const slow = card(1);
  const quick = card(2);
  let completions = 0;
  assert.equal(attachStructurePlans([slow, quick], () => { completions += 1; }), undefined);
  assert.equal(slow.plans, undefined);
  await settle();
  answers.get(2)(answer);
  await settle();
  assert.equal(completions, 1);
  assert.equal(quick.plans.after.name, 'Support');
  assert.equal(slow.plans, undefined);
  answers.get(1)(answer);
  await settle();
  assert.equal(completions, 2);
});

test('a version already read is there as soon as the card is', () => {
  const again = card(2);
  attachStructurePlans([again], () => assert.fail('nothing left to read'));
  assert.equal(again.plans.after.name, 'Support');
});

test('an incomplete read applies at once on the next refresh and retries in the background', async () => {
  const make = () => ({ id: 9, after: { structure_id: 2, version: 1 }, setup: { repository_id: 42 } });
  const first = make();
  let completions = 0;
  attachStructurePlans([first], () => { completions += 1; });
  assert.equal(first.plans, undefined);
  await settle();
  assert.equal(completions, 1);
  assert.equal(first.plans.after.name, 'Support');
  assert.equal(first.repository, undefined);

  const second = make();
  attachStructurePlans([second], () => { completions += 1; });
  assert.equal(second.plans.after.name, 'Support');
  assert.equal(second.repository, undefined);
  await settle();
  assert.equal(completions, 2);

  projects = { items: [{ id: 42, display_name: 'Ledger' }] };
  const third = make();
  attachStructurePlans([third], () => { completions += 1; });
  assert.equal(third.plans.after.name, 'Support');
  await settle();
  assert.equal(third.repository, 'Ledger');
  assert.equal(completions, 3);
});
