import test from 'node:test';
import assert from 'node:assert/strict';
import {
  hasActiveOwner, outsideTeam, toggledOrganization,
} from '../../../web/js/admin/admin-console-organizations-pure.ts';

test('an organization has an owner to act only when one of them is active', () => {
  assert.equal(hasActiveOwner([{ role: 'owner', state: 'active' }]), true);
  assert.equal(hasActiveOwner([{ role: 'owner', state: 'suspended' }, { role: 'admin', state: 'active' }]), false);
  assert.equal(hasActiveOwner([]), false);
  assert.equal(hasActiveOwner(null), false);
});

test('managing an organization again closes it, another one replaces it', () => {
  assert.equal(toggledOrganization(null, 3), 3);
  assert.equal(toggledOrganization(3, 3), null);
  assert.equal(toggledOrganization(3, 4), 4);
});

test('only members outside a team are offered to it', () => {
  const members = [{ login: 'a' }, { login: 'b' }];
  assert.deepEqual(outsideTeam(members, ['a']).map((m) => m.login), ['b']);
  assert.deepEqual(outsideTeam(members, null).map((m) => m.login), ['a', 'b']);
});
