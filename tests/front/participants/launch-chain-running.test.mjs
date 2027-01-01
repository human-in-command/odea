import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/participants/participant-picker-pure.ts', import.meta.url)));

const refusal = (status, error) => ({ status, body: { error, why: 'raw', what_to_do: 'raw' } });

const deps = {
  autoRole: (l) => l.role || 'Auto',
  launchBody: (l) => P.withConfirms({ tool: l.tool, role: l.role || 'Auto', brief: null }, l.confirm || null),
};

const aLine = () => ({
  id: 2, state: 'nouvelle', tool: 'claude-code', machine: 'poste-a', repo: 'depot', role: 'Coder', brief: '',
  pending: { kind: 'running', why: '' }, confirm: null,
});

const serverAnswers = (body) => {
  if (!body.confirm_running) return 'launch_chain_running';
  if (!body.confirm_exhausted) return 'account_exhausted';
  return 'launched';
};

test('only a 409 launch_chain_running is a chain refusal', () => {
  assert.deepEqual(P.confirmableRefusal(refusal(409, 'launch_chain_running')), { kind: 'running', why: '' });
  assert.equal(P.confirmableRefusal(refusal(500, 'launch_chain_running')), null);
  assert.equal(P.confirmableRefusal(refusal(401, 'launch_chain_running')), null);
});

test('both refusals resolve in a row: the confirmations given stay on the line and go together', () => {
  const line = aLine();
  const base = () => deps.launchBody(line);
  const answers = [serverAnswers(base())];
  line.confirm = P.grantConfirm(line.confirm, base(), { running: true });
  answers.push(serverAnswers(base()));
  line.confirm = P.grantConfirm(line.confirm, base(), { exhausted: true });
  answers.push(serverAnswers(base()));
  assert.deepEqual(answers, ['launch_chain_running', 'account_exhausted', 'launched']);
  assert.deepEqual(line.confirm && [line.confirm.exhausted, line.confirm.running], [true, true]);
});

test('a confirmation does not carry over to a launch that changed', () => {
  const line = aLine();
  const body = deps.launchBody(line);
  line.confirm = P.grantConfirm(null, body, { exhausted: true });
  const changed = { ...body, tool: 'other-tool' };
  assert.equal('confirm_exhausted' in P.withConfirms(changed, line.confirm), false);
  assert.equal(P.withConfirms(body, line.confirm).confirm_exhausted, true);
});

test('the request body itself is not mutated by a confirmation', () => {
  const body = { machine: 'poste-a', tool: 'claude-code', role: 'Coder', brief: null };
  const confirm = P.grantConfirm(null, body, { running: true });
  const retry = P.withConfirms(body, confirm);
  assert.equal(retry.confirm_running, true);
  assert.equal('confirm_running' in body, false);
});

test('a line marked as running keeps its flag and its confirmations when it resumes', () => {
  const line = { ...aLine(), confirm: P.grantConfirm(null, deps.launchBody(aLine()), { exhausted: true }) };
  const out = P.launchRequest([line], deps);
  assert.equal(out.launches[0].resume.pending.kind, 'running');
  assert.equal(out.launches[0].resume.confirm.exhausted, true);
  assert.equal(out.launches[0].body.confirm_exhausted, true);
});

test('a launch held by a running chain neither closes the window nor says it awaits approval', () => {
  assert.deepEqual(P.appendOutcome({ refusal: 0, toApprove: 0, chain: 1 }), { close: false, text: '' });
  assert.deepEqual(P.appendOutcome({ refusal: 0, toApprove: 0, chain: 0 }), { close: true, text: '' });
  assert.equal(P.appendOutcome({ refusal: 0, toApprove: 1, chain: 0 }).close, false);
  assert.notEqual(P.appendOutcome({ refusal: 0, toApprove: 1, chain: 0 }).text, '');
});

test('a new major version is confirmed in the same table as the other two, and rides along with them', () => {
  const body = deps.launchBody(aLine());
  const first = P.grantConfirm(null, body, { untested: true });
  const both = P.grantConfirm(first, P.withConfirms(body, first), { running: true });
  const sent = P.withConfirms(body, both);
  assert.deepEqual([sent.confirm_untested_version, sent.confirm_running, 'confirm_exhausted' in sent], [true, true, false]);
});
