import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const answers = new Map();
installFakeDom({
  fetchHandler: (url) => new Promise((resolve) => {
    const respond = (body) => resolve({ ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) });
    answers.set(Number(String(url).match(/structures\/(\d+)\//)[1]), respond);
  }),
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
