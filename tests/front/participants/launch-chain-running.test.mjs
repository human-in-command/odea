import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/participants/participant-picker-pure.ts', import.meta.url)));

const refusal = (status, error) => ({ status, body: { error, why: 'raw', what_to_do: 'raw' } });

test('only a 409 launch_chain_running is a chain refusal', () => {
  assert.equal(P.chainRunningRefusal(refusal(409, 'launch_chain_running')), true);
  assert.equal(P.chainRunningRefusal(refusal(409, 'account_exhausted')), false);
  assert.equal(P.chainRunningRefusal(refusal(500, 'launch_chain_running')), false);
  assert.equal(P.chainRunningRefusal(refusal(401, 'launch_chain_running')), false);
});

test('the retry adds confirm_running and leaves the launch body untouched', () => {
  const body = { machine: 'poste-a', tool: 'claude-code', role: 'Coder', brief: null };
  const retry = P.withChainConfirm(body);
  assert.deepEqual(retry, { ...body, confirm_running: true });
  assert.equal('confirm_running' in body, false);
});

test('a line marked as running keeps the flag when it resumes', () => {
  const line = {
    id: 2, state: 'nouvelle', tool: 'claude-code', machine: 'poste-a', repo: 'depot', role: 'Coder', brief: '',
    chainRunning: true,
  };
  const deps = {
    autoRole: (l) => l.role || 'Auto',
    launchBody: (l) => ({ tool: l.tool, role: l.role || 'Auto', brief: null }),
  };
  const out = P.launchRequest([line], deps);
  assert.equal(out.launches[0].resume.chainRunning, true);
});
