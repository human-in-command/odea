import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const { createSubmit } = await import('../../../web/js/participants/participant-picker-submit.ts');

const refusals = {
  untested: { status: 409, error: 'untested_major_version', why: 'w', details: { tool: 'opencode', tool_version: '2.7.0' } },
  credit: { status: 409, error: 'account_exhausted', why: 'w', details: { tool: 'opencode' } },
  other: { status: 409, error: 'tool_to_confirm', why: 'w', details: { tool: 'opencode', machine: 'host' } },
};

async function refusedLines(refusal) {
  installFakeDom({
    fetchHandler: async (url) => {
      const launch = String(url).endsWith('/launch');
      const body = launch ? refusal : { id: 5, subject: 'Subject' };
      const status = launch ? refusal.status : 200;
      return { ok: status < 400, status, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
    },
  });
  let refused = [];
  const line = { id: 1, state: 'nouvelle', tool: 'opencode', machine: 'host', repo: 'app', role: 'Coder', brief: '' };
  await createSubmit({
    lines: [line],
    subject: { value: 'Subject' },
    goal: { value: '' },
    status: { textContent: '' },
    go: { disabled: false },
    opts: { afterCreation: (_view, lines) => { refused = lines; } },
    teamZone: () => null,
    why: () => '',
    embeddedDraft: () => false,
    draftAutoRole: (l) => l.role,
    launchBody: (l) => ({ tool: l.tool, machine: l.machine, role: l.role, brief: null }),
    close: () => {},
  }).create();
  return refused;
}

for (const [name, kind] of [['untested', 'untested'], ['credit', 'exhausted']]) {
  test(`a new thread says a ${name} refusal once, in its confirmation box`, async () => {
    const [line] = await refusedLines(refusals[name]);
    assert.equal(line.pending.kind, kind);
    assert.notEqual(line.pending.why, '');
    assert.equal(line.error, '');
  });
}

test('a new thread still shows a refusal that asks no confirmation', async () => {
  const [line] = await refusedLines(refusals.other);
  assert.equal(line.pending, null);
  assert.notEqual(line.error, '');
});
