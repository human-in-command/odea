import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';
import { httpsNeededLine } from '../../../web/js/shell/https-sign-in-pure.ts';
import { tp } from '../../../web/js/i18n/i18n-pure.ts';

const ids = ['app', 'lock', 'lock-form', 'lock-msg', 'lock-code', 'lock-go', 'lock-login', 'lock-other',
  'lock-passkey', 'lock-btn', 'setup-form', 'setup-msg', 'setup-go', 'access-form', 'access-msg', 'access-code',
  'access-code2', 'access-go', 'access-back'];

async function lockMessageAfterStart(protocol, hostname) {
  const { dom, restore } = installDom();
  const saved = { location: globalThis.location, history: globalThis.history, fetch: globalThis.fetch,
    add: globalThis.addEventListener };
  try {
    const els = new Map(ids.map((id) => [`#${id}`, dom.makeEl('div')]));
    els.get('#lock-login').hidden = true;
    document.querySelector = (selector) => els.get(selector) ?? dom.makeEl('div');
    globalThis.location = { protocol, hostname, hash: '', pathname: '/', search: '' };
    globalThis.history = { replaceState() {} };
    globalThis.addEventListener = () => {};
    globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => null },
      json: async () => ({}), text: async () => '{}' });
    const { initAuth } = await import('../../../web/js/shell/app-auth.ts');
    const auth = initAuth({ showApp() {}, stopPolling() {}, stopSse() {}, closeMenu() {} });
    auth.showLock('');
    auth.inviteCode();
    return els.get('#lock-msg').textContent;
  } finally {
    Object.assign(globalThis, { location: saved.location, history: saved.history, fetch: saved.fetch,
      addEventListener: saved.add });
    restore();
  }
}

test('page over plain http on a domain: the code screen keeps the HTTPS notice after load', async () => {
  assert.equal(await lockMessageAfterStart('http:', 'odea.example.com'), httpsNeededLine());
});

test('page over https: the code screen shows the invitation to enter the code', async () => {
  assert.equal(await lockMessageAfterStart('https:', 'odea.example.com'), tp('lock.enter_code'));
});
