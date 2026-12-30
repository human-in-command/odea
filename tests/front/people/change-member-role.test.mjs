import test from 'node:test';
import assert from 'node:assert/strict';

import { changeableMemberRoles } from '../../../web/js/people/people-pure.ts';
import { TEXTS as EN } from '../../../web/js/i18n/locales/en/people-pure.ts';
import { TEXTS as FR } from '../../../web/js/i18n/locales/fr/people-pure.ts';

const member = (login, role, extra = {}) => ({ login, role, is_me: false, ...extra });
const org = (my_role) => ({ my_role, can_manage: my_role === 'owner' || my_role === 'admin' });

test('an owner offers every other role to a member', () => {
  assert.deepEqual(changeableMemberRoles(org('owner'), member('bob', 'member')), ['owner', 'admin', 'guest']);
  assert.deepEqual(changeableMemberRoles(org('owner'), member('bob', 'guest')), ['owner', 'admin', 'member']);
});

test('an owner may also change another owner', () => {
  assert.deepEqual(changeableMemberRoles(org('owner'), member('ann', 'owner')), ['admin', 'member', 'guest']);
});

test('an admin never offers the owner role', () => {
  assert.deepEqual(changeableMemberRoles(org('admin'), member('bob', 'member')), ['admin', 'guest']);
  assert.deepEqual(changeableMemberRoles(org('admin'), member('cy', 'admin')), ['member', 'guest']);
});

test('an admin offers nothing for an owner', () => {
  assert.deepEqual(changeableMemberRoles(org('admin'), member('ann', 'owner')), []);
});

test('the reader offers nothing for their own row', () => {
  assert.deepEqual(changeableMemberRoles(org('owner'), member('me', 'owner', { is_me: true })), []);
});

test('a reader without management rights offers nothing', () => {
  assert.deepEqual(changeableMemberRoles({ my_role: 'member', can_manage: false }, member('bob', 'member')), []);
  assert.deepEqual(changeableMemberRoles(null, member('bob', 'member')), []);
  assert.deepEqual(changeableMemberRoles(org('owner'), null), []);
});

test('the change role texts exist in both catalogues', () => {
  for (const key of ['people.change_role', 'people.change_role_save', 'people.change_role_text']) {
    assert.ok(EN[key], `en ${key}`);
    assert.ok(FR[key], `fr ${key}`);
  }
});
