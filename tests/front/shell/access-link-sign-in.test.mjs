import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';

const ids = ['app', 'lock', 'lock-form', 'lock-msg', 'lock-code', 'lock-go', 'lock-login', 'lock-other',
  'lock-passkey', 'lock-btn', 'access-form', 'access-msg', 'access-code', 'access-code2', 'access-go', 'access-back'];

test('once an access link is used, sign-in names the account of the link', async () => {
  const { dom, restore } = installDom();
  const saved = { location: globalThis.location, history: globalThis.history, fetch: globalThis.fetch,
    add: globalThis.addEventListener };
  try {
    const els = new Map(ids.map((id) => [`#${id}`, dom.makeEl('div')]));
    els.get('#lock-login').value = '';
    els.get('#lock-login').hidden = true;
    document.querySelector = (selector) => els.get(selector) ?? null;
    globalThis.location = { hash: '#access=token', pathname: '/', search: '' };
    globalThis.history = { replaceState() {} };
    globalThis.addEventListener = () => {};
    globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => null },
      json: async () => ({ login: 'alice' }), text: async () => '{"login":"alice"}' });
    const { initAuth } = await import('../../../web/js/shell/app-auth.ts');
    const auth = initAuth({ showApp() {}, stopPolling() {}, stopSse() {}, closeMenu() {} });
    assert.equal(auth.openAccessLink(), true);
    els.get('#access-code').value = els.get('#access-code2').value = '48291357';
    els.get('#access-form').dispatchEvent({ type: 'submit', preventDefault() {} });
    for (let turn = 0; turn < 20; turn += 1) await new Promise((done) => setImmediate(done));
    assert.equal(els.get('#lock-login').hidden, false);
    assert.equal(els.get('#lock-login').value, 'alice');
  } finally {
    Object.assign(globalThis, { location: saved.location, history: saved.history, fetch: saved.fetch,
      addEventListener: saved.add });
    restore();
  }
});
