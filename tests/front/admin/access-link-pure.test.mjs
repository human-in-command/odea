import assert from 'node:assert/strict';
import { test } from 'node:test';

import { accessLinkAction, accessLinkRefusalText, canWithdrawAdministrator } from '../../../web/js/admin/admin-console-pure.ts';
import { loginLine, accessLinkErrorKey } from '../../../web/js/admin/logins-pure.ts';
import { pathFromHash, accessLinkToken } from '../../../web/js/core/paths-pure.ts';
import { loadLanguage, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const member = { id: 2, login: 'member', state: 'active' };
const link = { id: 7, user_id: 2, state: 'pending', expires_at: '2026-06-02T12:00:00Z' };

test('one pending link per account: create without one, revoke with one', () => {
  assert.deepEqual(accessLinkAction(member, 'root', []), { kind: 'create' });
  assert.deepEqual(accessLinkAction(member, 'root', [{ ...link, state: 'used' }]), { kind: 'create' });
  assert.deepEqual(accessLinkAction(member, 'root', [link]), { kind: 'revoke', linkId: 7, expiresAt: link.expires_at });
});

test('nothing is offered on one\'s own or a suspended account', () => {
  assert.equal(accessLinkAction(member, 'member', []).kind, 'none');
  assert.equal(accessLinkAction(member, 'root', null).kind, 'none');
  assert.equal(accessLinkAction({ ...member, state: 'suspended' }, 'root', []).kind, 'none');
});

test('the code of an access link is read from the fragment only', () => {
  assert.equal(accessLinkToken('#access=abc123'), 'abc123');
  assert.equal(accessLinkToken('#invitation=abc123'), null);
  assert.equal(accessLinkToken(''), null);
  assert.equal(pathFromHash('#access=abc123'), null);
});

test('refusals and log lines have their own words in both languages', async () => {
  for (const lang of ['en', 'fr']) {
    await loadLanguage(lang);
    setAppLanguage(lang);
    for (const code of ['invalid_access_link', 'account_disabled', 'code_too_short', 'locked', 'other']) {
      assert.notEqual(tp(accessLinkErrorKey(code)), accessLinkErrorKey(code), `${lang} ${code}`);
    }
    assert.equal(loginLine({ ok: true, method: 'access_link_created' }).status, tp('connex.access_link_created'));
    const created = loginLine({ ok: true, method: 'access_link_created', ip: '', origin: '', browser: '' });
    assert.deepEqual([created.ip, created.origin, created.browser], ['', '', '']);
    assert.equal(loginLine({ ok: true, method: 'access_link' }).status, tp('connex.access_link'));
    assert.equal(loginLine({ ok: true, method: 'code' }).status, tp('connex.succeeded'));
  }
});

test('a refused own code is said in the language of the screen', async () => {
  for (const lang of ['en', 'fr']) {
    await loadLanguage(lang);
    setAppLanguage(lang);
    assert.equal(accessLinkRefusalText('wrong_interface_code', undefined), tp('lock.wrong_code'));
    assert.equal(accessLinkRefusalText('locked', 90), tp('access.locked', { minutes: 2 }));
    assert.equal(accessLinkRefusalText('invalid_access_link', undefined), null);
  }
});

test('the right is withdrawn from a personal account, by an administration account only', () => {
  const owner = { ...member, platform_admin: true, kind: 'person' };
  assert.equal(canWithdrawAdministrator(owner, 'administration'), true);
  assert.equal(canWithdrawAdministrator(owner, 'person'), false);
  assert.equal(canWithdrawAdministrator({ ...owner, kind: 'administration' }, 'administration'), false);
  assert.equal(canWithdrawAdministrator(member, 'administration'), false);
});
