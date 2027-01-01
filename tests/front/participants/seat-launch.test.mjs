import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const { openSeatLaunch } = await import('../../../web/js/participants/participant-picker.ts');

const ROUTE = '/api/v3/ui/crews/4/seats/billing/launch';
const exhausted = { status: 409, error: 'account_exhausted', why: 'w', details: { tool: 'opencode' } };
const refused = { status: 409, error: 'tool_to_confirm', why: 'w', details: { tool: 'opencode', machine: 'box' } };
const tick = () => new Promise((done) => setTimeout(done, 20));

async function openSeat(answers) {
  const posts = [];
  let launched = 0;
  installFakeDom({
    fetchHandler: async (url, options) => {
      const path = String(url);
      let body = {};
      let status = 200;
      if (options?.method === 'POST') {
        posts.push({ path, body: JSON.parse(options.body) });
        body = answers.shift() || {};
        status = body.status || 200;
      } else if (path.includes('/candidates')) body = { sessions: [], agents: [] };
      else if (path.includes('/launch')) body = { active: true, offers: [{ machine: 'box', tool: 'opencode', repositories: ['app'], efforts: ['low', 'high'], models: [{ id: 'm1', default: true }] }], unavailable: [] };
      return { ok: status < 400, status, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
    },
  });
  const createFake = document.createElement.bind(document);
  document.createElement = (tag) => {
    const el = createFake(tag);
    if (tag === 'select') Object.defineProperty(el, 'options', { get() { return this.children.filter((child) => child.tagName === 'OPTION'); } });
    return el;
  };
  openSeatLaunch({ crew: 4, crewName: 'Shop', seat: 'billing', seatName: 'Billing', repository: 'app' }, () => { launched += 1; });
  await tick();
  const one = (selector) => document.body.querySelector(selector);
  const subject = one('.fp-subject-in');
  subject.value = 'Invoices';
  subject.dispatchEvent({ type: 'input' });
  const go = () => one('.fp-footer-act').querySelectorAll('button').at(-1);
  return { posts, one, go, launched: () => launched };
}

test('the window opened from a seat asks neither a goal nor a team', async () => {
  const { one } = await openSeat([]);
  assert.equal(one('.fp-subject-more'), null);
  assert.equal(one('.fp-options-thread'), null);
  assert.equal(one('.fp-head select'), null);
});

test('a confirmation launches again in the seat, then closes the window', async () => {
  const { posts, one, go, launched } = await openSeat([exhausted, {}]);
  go().dispatchEvent({ type: 'click' });
  await tick();
  document.body.querySelectorAll('.cp-request').find((box) => !box.hidden).querySelector('.primary').click();
  await tick();
  assert.deepEqual(posts.map((post) => post.path), [ROUTE, ROUTE]);
  assert.deepEqual(posts[1].body.new_thread, { subject: 'Invoices' });
  assert.equal(posts[1].body.confirm_exhausted, true);
  assert.equal(launched(), 1);
  assert.equal(Boolean(one('.fp-fen')), false);
});

test('a corrected form launches again after a refusal', async () => {
  const { posts, one, go, launched } = await openSeat([refused, {}]);
  go().dispatchEvent({ type: 'click' });
  await tick();
  const role = one('.fp-role-block input');
  role.value = 'Reviewer';
  role.dispatchEvent({ type: 'input' });
  assert.equal(go().disabled, false);
  go().dispatchEvent({ type: 'click' });
  await tick();
  assert.equal(posts[1].body.role, 'Reviewer');
  assert.equal(launched(), 1);
});

test('editing the form withdraws the question, and Launch sends what is on screen', async () => {
  const { posts, one, go, launched } = await openSeat([exhausted, {}]);
  go().dispatchEvent({ type: 'click' });
  await tick();
  const asked = () => document.body.querySelectorAll('.cp-request').filter((box) => !box.hidden).length;
  assert.equal(asked(), 1);
  const brief = one('.fp-input-grid textarea');
  brief.value = 'Check the totals';
  brief.dispatchEvent({ type: 'input' });
  assert.equal(asked(), 0);
  go().dispatchEvent({ type: 'click' });
  await tick();
  assert.equal(posts[1].body.brief, 'Check the totals');
  assert.equal(posts[1].body.confirm_exhausted, undefined);
  assert.equal(launched(), 1);
});

test('another effort withdraws the question', async () => {
  const { one, go } = await openSeat([exhausted]);
  go().dispatchEvent({ type: 'click' });
  await tick();
  const asked = () => document.body.querySelectorAll('.cp-request').filter((box) => !box.hidden).length;
  assert.equal(asked(), 1);
  one('.fp-effort-seg').querySelectorAll('button').find((button) => button.textContent === 'high').dispatchEvent({ type: 'click' });
  assert.equal(asked(), 0);
});
