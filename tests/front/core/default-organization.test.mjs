// the organization the People screen opens without a choice.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { defaultOrganization } = await import(STATIC + 'js/core/core-pure.js');

test('picks the organization where the role grants the most permissions, not the first by name', () => {
  const orgs = [{ id: 2, my_role: 'member' }, { id: 1, my_role: 'owner' }, { id: 3, my_role: 'admin' }];
  assert.equal(defaultOrganization(orgs).id, 1);
  assert.equal(defaultOrganization(orgs.filter((o) => o.id !== 1)).id, 3);
});

test('picks the first organization on a role tie; returns null when empty', () => {
  assert.equal(defaultOrganization([{ id: 5, my_role: 'member' }, { id: 4, my_role: 'member' }]).id, 5);
  assert.equal(defaultOrganization([]), null);
});
