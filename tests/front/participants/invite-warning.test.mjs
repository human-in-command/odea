import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const { createSubmit } = await import('../../../web/js/participants/participant-picker-submit.ts');

async function invite(body) {
  installFakeDom({
    fetchHandler: async () => ({ ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) }),
  });
  const status = { textContent: '' };
  let closed = false;
  await createSubmit({
    lines: [{ id: 1, state: 'existante', ref: 'agent@host' }],
    status,
    go: { disabled: false },
    histo: { checked: true },
    opts: { tid: 5 },
    why: () => '',
    embeddedDraft: () => false,
    withdraw: () => {},
    close: () => { closed = true; },
    updateSentenceAndFooter: () => {},
  }).append();
  return { closed, text: status.textContent };
}

test('an invitation the server warns about leaves its sentence on screen, as sent', async () => {
  const warning = 'This agent is already in the thread and still reads from its entry.';
  assert.deepEqual(await invite({ added: false, warning }), { closed: false, text: warning });
});

test('an invitation with nothing to warn about closes the window', async () => {
  assert.equal((await invite({ added: true })).closed, true);
  assert.equal((await invite({ added: false, pending_invitation: true, warning: 'waiting' })).closed, true);
});
