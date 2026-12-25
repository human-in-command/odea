import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  refusalVerdict, detailVerdict, readErrorVerdict, sendChecked, sendLabel, failureKey,
} from '../../../web/js/for-you/for-you-send-pure.js';

const refusal = (status, error) => ({ status, body: { error } });
const network = { status: 0, body: { error: 'reseau' } };

async function press({ failed = false, post = null, read = { answer: null, removal: null } }) {
  const calls = [];
  const outcome = await sendChecked({
    failed,
    post: async () => { calls.push('post'); if (post) throw post; },
    read: async () => { calls.push('read'); if (read.status !== undefined) throw read; return read; },
  });
  return { outcome, calls };
}

test('a refusal that says the question is over settles it, a 401 locks, anything else is checked', () => {
  for (const code of ['already_resolved', 'thread_closed', 'thread_archived']) {
    assert.equal(refusalVerdict(refusal(409, code)), 'settled', code);
  }
  assert.equal(refusalVerdict(refusal(401, 'unauthorized')), 'locked');
  assert.equal(refusalVerdict(refusal(422, 'invalid_field')), 'check');
  assert.equal(refusalVerdict(network), 'check');
});

test('what the read of the question says', () => {
  assert.equal(detailVerdict({ answer: null, removal: null }), 'waiting');
  assert.equal(detailVerdict({ answer: { body: 'x' }, removal: null }), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: { reason: '' } }), 'settled');
  assert.equal(readErrorVerdict(network), 'unknown');
  assert.equal(readErrorVerdict(refusal(500, 'internal')), 'unknown');
  assert.equal(readErrorVerdict(refusal(404, 'not_found')), 'settled');
  assert.equal(readErrorVerdict(refusal(401, 'unauthorized')), 'locked');
});

test('a send that passes reads nothing', async () => {
  const { outcome, calls } = await press({});
  assert.deepEqual([outcome, calls], [{ state: 'sent' }, ['post']]);
});

test('a lost confirmation: the question already answered moves on', async () => {
  const { outcome } = await press({ post: network, read: { answer: { body: 'x' } } });
  assert.equal(outcome.state, 'settled');
});

test('still waiting: not sent; a refusal keeps the server reason, a network failure none', async () => {
  const lost = await press({ post: network });
  assert.deepEqual(lost.outcome, { state: 'failed', kind: 'not_sent', error: null });
  const long = refusal(422, 'invalid_field');
  const refused = await press({ post: long });
  assert.equal(refused.outcome.error, long);
});

test('the server does not answer: sending not confirmed', async () => {
  const { outcome } = await press({ post: network, read: network });
  assert.deepEqual(outcome, { state: 'failed', kind: 'unconfirmed', error: null });
});

test('a session that ended is neither a failure nor an answer', async () => {
  const { outcome, calls } = await press({ post: refusal(401, 'unauthorized') });
  assert.deepEqual([outcome.state, calls], ['locked', ['post']]);
});

test('"Retry" reads before anything leaves, and never records two answers', async () => {
  const answered = await press({ failed: true, read: { answer: { body: 'x' } } });
  assert.deepEqual([answered.outcome.state, answered.calls], ['settled', ['read']]);
  const silent = await press({ failed: true, read: network });
  assert.deepEqual([silent.outcome.kind, silent.calls], ['unconfirmed', ['read']]);
  const waiting = await press({ failed: true });
  assert.deepEqual([waiting.outcome.state, waiting.calls], ['sent', ['read', 'post']]);
});

test('"Send" says "Retry" only when its own send failed', () => {
  assert.deepEqual(sendLabel(null), { key: 'pt.send' });
  assert.deepEqual(sendLabel(null, 'B'), { key: 'pt.send_letter', values: { l: 'B' } });
  assert.deepEqual(sendLabel({ kind: 'not_sent', error: null }, 'B'), { key: 'pt.retry' });
  assert.deepEqual(sendLabel({ kind: 'not_sent', error: null, fixed: true }), { key: 'pt.send' });
  assert.equal(failureKey('not_sent'), 'pt.not_sent');
  assert.equal(failureKey('unconfirmed'), 'pt.unconfirmed');
});
