import assert from 'node:assert/strict';
import { test } from 'node:test';

import { accountAction } from '../../../web/js/admin/admin-console-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

test('an active account can be suspended, a suspended one reactivated', () => {
  assert.deepEqual(accountAction({ id: 2, login: 'member', state: 'active' }, 'root'), { next: 'suspended', ownAccount: false });
  assert.deepEqual(accountAction({ id: 2, login: 'member', state: 'suspended' }, 'root'), { next: 'active', ownAccount: false });
});

test('one\'s own account is marked, so the screen offers nothing on it', () => {
  assert.equal(accountAction({ id: 1, login: 'root', state: 'active' }, 'root').ownAccount, true);
  assert.equal(accountAction({ id: 1, login: 'root', state: 'active' }, null).ownAccount, false);
});

test('the suspension labels exist in both languages', () => {
  const keys = ['suspend', 'reactivate', 'suspend_do', 'suspend_cancel', 'suspend_self', 'suspend_confirm'];
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    for (const key of keys) assert.notEqual(tp(`adm.${key}`), `adm.${key}`, `${lang} ${key}`);
  }
});
