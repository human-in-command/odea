import assert from 'node:assert/strict';
import { test } from 'node:test';

import { SLOT_NAMES } from '../../../web/js/core/tints-pure.ts';
import { parseChangeScope } from '../../../web/js/core/sse-pure.ts';
import { TEXTS as en } from '../../../web/js/i18n/locales/en/network-pure.ts';
import { TEXTS as fr } from '../../../web/js/i18n/locales/fr/network-pure.ts';

test('every color name has a label in both catalogs', () => {
  for (const name of SLOT_NAMES) {
    assert.ok(en[`net.color_name.${name}`], name);
    assert.ok(fr[`net.color_name.${name}`], name);
  }
});

test('a color change pushed by the server rereads every view and carries the project', () => {
  const scope = parseChangeScope(JSON.stringify({ type: 'project.color_changed', payload: { repo: 'alpha', slot: 16 } }));
  assert.deepEqual(scope.projectColor, { repo: 'alpha', slot: 16 });
  assert.equal(scope.thread, '*');
  assert.equal(scope.network, true);
});
